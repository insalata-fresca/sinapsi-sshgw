//! The table (section 3): its types, which strings fit an argument, and which tables are bad.

pub type Bytes<'a> = &'a [u8];

pub struct Table<'a> {
    pub verb_dirs: Vec<Bytes<'a>>,
    pub nodes: Vec<Node<'a>>,
}

pub struct Node<'a> {
    pub path: Vec<Bytes<'a>>,
    pub is_group: bool,
    pub effect: u8,
    pub flags: u8,
    pub min: usize,
    pub max: usize,
    pub slots: Vec<Arg<'a>>,
    pub options: Vec<Opt<'a>>,
}

pub struct Opt<'a> {
    pub name: Bytes<'a>,
    pub effect: u8,
    pub flags: u8,
    /// `None` is the mode `NONE`: the option takes no value.
    pub value: Option<(Mode, Arg<'a>)>,
}

#[derive(Clone, Copy, PartialEq)]
pub enum Mode {
    Attached,
    Separate,
    Either,
    Optional,
}

pub struct Arg<'a> {
    pub kind: Kind,
    pub is_target: bool,
    pub seps: Bytes<'a>,
    pub words: Vec<Bytes<'a>>,
}

#[derive(Clone, Copy, PartialEq)]
pub enum Kind {
    Path,
    Number,
    Word,
    Host,
    Url,
    Text,
}

/// The bits of `Node::flags`.
pub mod node_flag {
    pub const DASHDASH: u8 = 1 << 0;
    pub const INTERLEAVE: u8 = 1 << 1;
    pub const WORD_STYLE: u8 = 1 << 2;
    pub const STDIN: u8 = 1 << 3;
    pub const SENDS: u8 = 1 << 4;
    pub const RECURSES: u8 = 1 << 5;
    pub const NEEDS_SELECTOR: u8 = 1 << 6;
    pub const PIPE_STDIN: u8 = 1 << 7;
}

/// The bits of `Opt::flags`.
pub mod opt_flag {
    pub const REPEATABLE: u8 = 1 << 0;
    pub const SENDS: u8 = 1 << 1;
    pub const RECURSES: u8 = 1 << 2;
    pub const FOLLOWS: u8 = 1 << 3;
    pub const SELECTOR: u8 = 1 << 4;
    pub const FILLS_FIRST: u8 = 1 << 5;
    pub const RESERVED: u8 = 0b1100_0000;
}

impl<'a> Table<'a> {
    /// The node whose path is `parent ++ [word]`.
    pub fn child(&self, parent: &[Bytes], word: Bytes) -> Option<&Node<'a>> {
        self.nodes.iter().find(|node| node.path.split_last() == Some((&word, parent)))
    }

    /// Section 3.2.
    pub fn is_bad(&self) -> bool {
        !self.verb_dirs.iter().all(|dir| is_verb_dir(dir))
            || !self.nodes.iter().all(Node::is_good)
            || has_duplicate(self.nodes.iter().map(|node| &node.path))
    }
}

impl Node<'_> {
    pub fn has(&self, flag: u8) -> bool {
        self.flags & flag != 0
    }

    fn is_good(&self) -> bool {
        let fills_first = self.options.iter().any(|option| option.has(opt_flag::FILLS_FIRST));
        let shape = if self.is_group {
            self.min == 0 && self.max == 0 && self.slots.is_empty() && !fills_first
        } else {
            self.min <= self.max
                && self.max <= 512
                && self.slots.is_empty() == (self.max == 0)
                && !(fills_first && self.slots.len() < 2)
        };
        let word_style = self.has(node_flag::WORD_STYLE);
        let option_args = self.options.iter().filter_map(|option| option.value.as_ref());
        shape
            && self.path.iter().all(|word| is_path_word(word))
            && self.options.iter().all(|option| is_option_name(option.name, word_style))
            && !has_duplicate(self.options.iter().map(|option| option.name))
            && self.slots.iter().chain(option_args.map(|(_, arg)| arg)).all(Arg::is_good)
    }
}

impl Opt<'_> {
    pub fn has(&self, flag: u8) -> bool {
        self.flags & flag != 0
    }
}

impl Arg<'_> {
    fn is_good(&self) -> bool {
        (!self.is_target || self.kind == Kind::Path)
            && (self.words.is_empty() || matches!(self.kind, Kind::Word | Kind::Url))
            && self.words.iter().all(|word| !word.is_empty())
    }

    /// `IN(v, arg, node)` of section 3.1.
    pub fn fits(&self, v: Bytes, node: &Node) -> bool {
        match self.kind {
            Kind::Path => !v.is_empty() && (v != b"-" || node.has(node_flag::STDIN)),
            Kind::Number => {
                let digits = v.strip_prefix(b"+").or(v.strip_prefix(b"-")).unwrap_or(v);
                (1..=18).contains(&digits.len()) && digits.iter().all(u8::is_ascii_digit)
            }
            Kind::Word => self.words.contains(&v),
            Kind::Host => {
                v.len() <= 253
                    && v.first().is_some_and(|&b| b.is_ascii_alphanumeric() || b == b':')
                    && v.iter().all(|&b| b.is_ascii_alphanumeric() || b"._:-".contains(&b))
            }
            Kind::Url => {
                let Some(at) = v.windows(3).position(|w| w == b"://") else { return false };
                let scheme = v[..at].to_ascii_lowercase();
                v.len() > at + 3
                    && self.words.contains(&scheme.as_slice())
                    && v.iter().all(|b| b.is_ascii_graphic() && !br"{}[]\".contains(b))
            }
            Kind::Text => true,
        }
    }
}

fn is_verb_dir(dir: Bytes) -> bool {
    let is_part = |part: Bytes| !part.is_empty() && part != b"." && part != b"..";
    dir == b"/"
        || dir.iter().all(u8::is_ascii_graphic)
            && dir.strip_prefix(b"/").is_some_and(|rest| rest.split(|&b| b == b'/').all(is_part))
}

fn is_path_word(word: Bytes) -> bool {
    word.first().is_some_and(|&b| b != b'-')
        && word.iter().all(|&b| b.is_ascii_graphic() && b != b'/' && b != b'=')
}

fn is_option_name(name: Bytes, word_style: bool) -> bool {
    let is_word = |word: Bytes| {
        (1..=62).contains(&word.len())
            && word.iter().all(|&b| b.is_ascii_alphanumeric() || b"._-".contains(&b))
    };
    match name {
        [b'-', b'-', word @ ..] => is_word(word) && word[0] != b'-',
        [b'-', word @ ..] => {
            is_word(word)
                && word[0].is_ascii_alphanumeric()
                && (word.len() == 1 || word_style)
        }
        _ => false,
    }
}

fn has_duplicate<T: Ord>(items: impl Iterator<Item = T>) -> bool {
    let mut items: Vec<T> = items.collect();
    items.sort_unstable();
    items.windows(2).any(|pair| pair[0] == pair[1])
}
