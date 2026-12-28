// Byte strings borrow the body. Counts never drive allocation before decoding.
pub type Bytes<'a> = &'a [u8];
pub type Words<'a> = Vec<Bytes<'a>>;

pub const DASHDASH: u8 = 1;
pub const INTERLEAVE: u8 = 2;
pub const WORD_STYLE: u8 = 4;
pub const STDIN: u8 = 8;
pub const SENDS: u8 = 16;
pub const RECURSES: u8 = 32;
pub const NEEDS_SELECTOR: u8 = 64;
pub const PIPE_STDIN: u8 = 128;

pub const REPEATABLE: u8 = 1;
pub const OPT_SENDS: u8 = 2;
pub const OPT_RECURSES: u8 = 4;
pub const FOLLOWS: u8 = 8;
pub const SELECTOR: u8 = 16;
pub const FILLS_FIRST: u8 = 32;

pub const NONE: u8 = 0;
pub const ATTACHED: u8 = 1;
pub const SEPARATE: u8 = 2;
pub const OPTIONAL: u8 = 4;

pub const PATH: u8 = 1;
const NUMBER: u8 = 2;
const WORD: u8 = 3;
const HOST: u8 = 4;
const URL: u8 = 5;
const TEXT: u8 = 6;

pub struct Request<'a> {
    pub dirs: Words<'a>,
    pub nodes: Vec<Node<'a>>,
    pub stages: Vec<Words<'a>>,
}

pub struct Node<'a> {
    pub path: Words<'a>,
    pub group: bool,
    pub effect: u8,
    pub flags: u8,
    pub min: usize,
    pub max: usize,
    pub slots: Vec<Arg<'a>>,
    pub options: Vec<Opt<'a>>,
}

pub struct Opt<'a> {
    pub name: Bytes<'a>,
    pub mode: u8,
    pub effect: u8,
    pub flags: u8,
    pub arg: Option<Arg<'a>>,
}

pub struct Arg<'a> {
    pub kind: u8,
    pub target: bool,
    pub seps: Bytes<'a>,
    words: Words<'a>,
}

fn name_byte(b: u8) -> bool {
    b.is_ascii_alphanumeric() || b"._-".contains(&b)
}

impl Arg<'_> {
    pub fn fits(&self, v: &[u8], node: &Node) -> bool {
        match self.kind {
            PATH => !v.is_empty() && (v != b"-" || node.flags & STDIN != 0),
            NUMBER => {
                let digits = match v {
                    [b'+' | b'-', rest @ ..] => rest,
                    _ => v,
                };
                (1..=18).contains(&digits.len()) && digits.iter().all(u8::is_ascii_digit)
            }
            WORD => self.words.contains(&v),
            HOST => (1..=253).contains(&v.len())
                && (v[0].is_ascii_alphanumeric() || v[0] == b':')
                && v.iter().all(|&b| name_byte(b) || b == b':'),
            URL => v.windows(3).position(|w| w == b"://").is_some_and(|i| {
                i + 3 < v.len() && i <= 64
                    && v.iter().all(|b| b.is_ascii_graphic() && !b"{}[]\\".contains(b))
                    && self.words.contains(&v[..i].to_ascii_lowercase().as_slice())
            }),
            _ => self.kind == TEXT,
        }
    }

    fn valid(&self) -> bool {
        (!self.target || self.kind == PATH)
            && (self.words.is_empty() || matches!(self.kind, WORD | URL))
            && self.words.iter().all(|w| !w.is_empty())
    }
}

fn valid_name(name: &[u8], word_style: bool) -> bool {
    match name {
        [b'-', b'-', tail @ ..] => (1..=62).contains(&tail.len())
            && tail[0] != b'-' && tail.iter().copied().all(name_byte),
        [b'-', first, rest @ ..] => first.is_ascii_alphanumeric()
            && (rest.is_empty() || word_style && rest.len() < 62)
            && rest.iter().copied().all(name_byte),
        _ => false,
    }
}

impl Request<'_> {
    // Sorting gives exact lookups and makes duplicates adjacent.
    fn valid(&mut self) -> bool {
        for &dir in &self.dirs {
            if dir != b"/" && (!dir.starts_with(b"/") || !dir.iter().all(u8::is_ascii_graphic)
                || dir[1..].split(|&b| b == b'/').any(|s| matches!(s, b"" | b"." | b".."))) {
                return false;
            }
        }
        self.nodes.sort_unstable_by(|a,b| a.path.cmp(&b.path));
        if self.nodes.windows(2).any(|w| w[0].path == w[1].path) {
            return false;
        }
        for n in &mut self.nodes {
            if n.path.iter().any(|w| w.is_empty() || w.starts_with(b"-")
                || w.iter().any(|b| !b.is_ascii_graphic() || b"/=".contains(b))) {
                return false;
            }
            if n.min > n.max || n.max > 512 || (n.max == 0) != n.slots.is_empty()
                || n.group && n.max != 0 || !n.slots.iter().all(Arg::valid) {
                return false;
            }
            n.options.sort_unstable_by(|a,b| a.name.cmp(b.name));
            if n.options.windows(2).any(|w| w[0].name == w[1].name) {
                return false;
            }
            for o in &n.options {
                if !valid_name(o.name, n.flags & WORD_STYLE != 0)
                    || o.flags & FILLS_FIRST != 0 && n.slots.len() < 2
                    || o.arg.as_ref().is_some_and(|a| !a.valid()) {
                    return false;
                }
            }
        }
        true
    }
}

struct Decoder<'a> {
    rest: Bytes<'a>,
    over: bool,
    options: usize,
    strings: usize,
    words: usize,
    bytes: usize,
}

// None is a structural failure. Delay limit errors until even the tail is checked.
impl<'a> Decoder<'a> {
    fn byte(&mut self, max: u8) -> Option<u8> {
        let (&b, tail) = self.rest.split_first()?;
        self.rest = tail;
        (b <= max).then_some(b)
    }

    fn size(&mut self, max: usize) -> Option<usize> {
        let (raw, tail) = self.rest.split_first_chunk::<2>()?;
        self.rest = tail;
        let n = u16::from_be_bytes(*raw) as usize;
        self.over |= n > max;
        Some(n)
    }

    fn string(&mut self, max: usize) -> Option<Bytes<'a>> {
        let len = self.size(max)?;
        let (s, tail) = self.rest.split_at_checked(len)?;
        self.rest = tail;
        Some(s)
    }

    fn list<T>(&mut self, max: usize, mut read: impl FnMut(&mut Self) -> Option<T>)
        -> Option<Vec<T>>
    {
        let count = self.size(max)?;
        let mut items = Vec::new();
        for _ in 0..count {
            items.push(read(self)?);
        }
        Some(items)
    }

    fn arg(&mut self) -> Option<Arg<'a>> {
        let kind = self.byte(TEXT)?;
        if kind == 0 { return None; }
        let target = self.byte(1)? != 0;
        let seps = self.string(4)?;
        let words = self.list(64, |d| d.string(64))?;
        self.strings += words.len();
        Some(Arg { kind, target, seps, words })
    }

    fn option(&mut self) -> Option<Opt<'a>> {
        let name = self.string(64)?;
        let mode = self.byte(OPTIONAL)?;
        let effect = self.byte(3)?;
        let flags = self.byte(63)?;
        let arg = if mode == NONE { None } else { Some(self.arg()?) };
        Some(Opt { name, mode, effect, flags, arg })
    }

    fn node(&mut self) -> Option<Node<'a>> {
        let path = self.list(4, |d| d.string(64))?;
        if path.is_empty() { return None; }
        let group = self.byte(1)? != 0;
        let effect = self.byte(3)?;
        let flags = self.byte(255)?;
        let min = self.size(usize::MAX)?;
        let max = self.size(usize::MAX)?;
        let slots = self.list(4, Self::arg)?;
        let options = self.list(128, Self::option)?;
        self.options += options.len();
        Some(Node { path, group, effect, flags, min, max, slots, options })
    }

    fn stage(&mut self) -> Option<Words<'a>> {
        let words = self.list(512, |d| d.string(4096))?;
        self.words += words.len();
        self.bytes += words.iter().map(|w| w.len()).sum::<usize>();
        (!words.is_empty()).then_some(words)
    }

    fn payload(&mut self) -> Option<Request<'a>> {
        let dirs = self.list(8, |d| d.string(256))?;
        let nodes = self.list(512, Self::node)?;
        let stages = self.list(16, Self::stage)?;
        self.rest.is_empty().then_some(Request { dirs, nodes, stages })
    }
}

pub fn decode(body: &[u8]) -> Result<Request<'_>, u8> {
    let Some((&1, rest)) = body.split_first() else { return Err(2) };
    let mut d = Decoder { rest, over: false, options: 0, strings: 0, words: 0, bytes: 0 };
    let mut request = d.payload().ok_or(1)?;
    if d.over || d.options > 4096 || d.strings > 2048 || d.words > 512 || d.bytes > 24576 {
        return Err(3);
    }
    if !request.valid() { return Err(4); }
    Ok(request)
}
