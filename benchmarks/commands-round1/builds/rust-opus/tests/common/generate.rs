//! Made inputs from a seed: good tables, stages built from a reading that is known before the
//! words are, and damage to tables, words and bytes.

use super::model::*;
use super::oracle::{self, Reading};

/// xorshift64*
pub struct Rng(u64);

impl Rng {
    pub fn new(seed: u64) -> Rng {
        Rng(seed.wrapping_mul(0x9E37_79B9_7F4A_7C15) | 1)
    }

    pub fn below(&mut self, end: usize) -> usize {
        self.0 ^= self.0 >> 12;
        self.0 ^= self.0 << 25;
        self.0 ^= self.0 >> 27;
        ((self.0.wrapping_mul(0x2545_F491_4F6C_DD1D) >> 33) % end as u64) as usize
    }

    /// True once in `n` times.
    pub fn once_in(&mut self, n: usize) -> bool {
        self.below(n) == 0
    }

    pub fn pick<'a, T>(&mut self, items: &'a [T]) -> &'a T {
        &items[self.below(items.len())]
    }

    fn text(&mut self, items: &[&str]) -> Text {
        self.pick(items).as_bytes().to_vec()
    }

    fn texts(&mut self, count: usize, items: &[&str]) -> Vec<Text> {
        (0..count).map(|_| self.text(items)).collect()
    }

    fn flags(&mut self, bits: u32, n: usize) -> u8 {
        (0..bits).filter(|_| self.once_in(n)).map(|bit| 1 << bit).sum()
    }

    fn effect(&mut self) -> u8 {
        *self.pick(&[0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 2, 3])
    }
}

const DIRS: [&str; 6] = ["/", "/a", "/a/b", "/b", "/...", "/a/a"];
const NAMES: [&str; 5] = ["a", "b", "ab", "A", "a.b"];
const LONG: [&str; 6] = ["--a", "--ab", "--a-b", "--b", "--A", "--9"];
const SHORT: [&str; 6] = ["-a", "-b", "-c", "-A", "-9", "-d"];
const WHOLE: [&str; 5] = ["-ab", "-abc", "-a-b", "-9.", "-ba"];
const WORDS: [&str; 7] = ["a", "ab", "A", "http", "x-1", "-a", "b=c"];
const SEPS: [&str; 7] = ["", "", "=", ":", "@,", "-/", "a=:@"];
const VALUES: [&str; 31] = [
    "", "-", "a", "b", "/a", "/a/b", "a@b", "a=b", "=", "a:", ":a", "a,b@c=d:e", "@@@", "+1", "-1",
    "12", "123456789012345678", "h.a", "[::1]", "::1", "http://a", "HTTP://a/b", "a://b", "ab://",
    "http://a@b:1/x=y", "-a", "--", "--a", "-ab", "\u{e9}",
    "@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@a",
];

fn arg(rng: &mut Rng) -> Arg {
    let kind = *rng.pick(&[PATH, PATH, PATH, NUMBER, WORD, HOST, URL, TEXT, TEXT]);
    let count = if kind == WORD || kind == URL { rng.below(5) } else { 0 };
    Arg {
        kind,
        flags: if kind == PATH { rng.below(2) as u8 } else { 0 },
        seps: rng.text(&SEPS),
        words: rng.texts(count, &WORDS),
    }
}

fn node(rng: &mut Rng, path: Vec<Text>, kind: u8) -> Node {
    let mut node = Node { path, kind, effect: rng.effect(), ..Node::default() };
    node.flags = rng.flags(8, 5) | rng.flags(4, 2);
    let mut names: Vec<&str> = [&LONG[..], &SHORT[..]].concat();
    if node.flags & WORD_STYLE != 0 {
        names.extend(WHOLE);
    }
    names.retain(|_| rng.once_in(2));
    for name in names {
        let mode = *rng.pick(&[NONE, NONE, NONE, ATTACHED, SEPARATE, EITHER, OPTIONAL]);
        node.options.push(Opt {
            name: name.as_bytes().to_vec(),
            mode,
            effect: rng.effect(),
            flags: rng.flags(5, 7),
            arg: if mode == NONE { Arg::default() } else { arg(rng) },
        });
    }
    if kind == LEAF {
        node.slots = (0..rng.below(5)).map(|_| arg(rng)).collect();
        if !node.slots.is_empty() {
            node.max = *rng.pick(&[1, 2, 3, 5, 512]);
            node.min = rng.below(3).min(node.max.into()) as u16;
        }
        if node.slots.len() >= 2 {
            for option in &mut node.options {
                option.flags |= if rng.once_in(5) { FILLS_FIRST } else { 0 };
            }
        }
    }
    node
}

/// A good table.
pub fn table(rng: &mut Rng) -> Table {
    let count = rng.below(4);
    let mut table = Table { verb_dirs: rng.texts(count, &DIRS), nodes: vec![] };
    for _ in 0..1 + rng.below(6) {
        let groups: Vec<&Node> =
            table.nodes.iter().filter(|n| n.kind == GROUP && n.path.len() < 4).collect();
        let mut path = match groups.len() {
            0 => vec![],
            _ if rng.once_in(3) => vec![],
            _ => rng.pick(&groups).path.clone(),
        };
        path.push(rng.text(&NAMES));
        if table.nodes.iter().all(|node| node.path != path) {
            let kind = if rng.once_in(3) { GROUP } else { LEAF };
            table.nodes.push(node(rng, path, kind));
        }
    }
    table
}

/// A string that fits, if one is found.
fn value(rng: &mut Rng, arg: &Arg, node: &Node) -> Option<Text> {
    (0..8).find_map(|_| {
        let mut value = rng.text(&VALUES);
        if !arg.words.is_empty() && !rng.once_in(4) {
            value = rng.pick(&arg.words).clone();
            if arg.kind == URL {
                value = [&value, &b"://"[..], &rng.text(&VALUES)].concat();
            }
        }
        oracle::fits(&value, arg, node).then_some(value)
    })
}

fn is_option_like(word: &[u8]) -> bool {
    word.len() >= 2 && word[0] == b'-'
}

/// A stage in the making, together with the reading that its words spell.
struct Builder<'a> {
    rng: &'a mut Rng,
    words: Vec<Text>,
    reading: Reading,
    /// The first option in `reading` that belongs to the current node.
    first_option: usize,
    /// The last word is a cluster that can take another letter.
    open: bool,
}

/// A stage and its reading. `None` when the table or the dice have none.
pub fn stage(rng: &mut Rng, table: &Table) -> Option<(Vec<Text>, Reading)> {
    let verbs: Vec<&Node> = table.nodes.iter().filter(|node| node.path.len() == 1).collect();
    let mut node = *rng.pick(&verbs);
    let mut verb = node.path[0].clone();
    if !table.verb_dirs.is_empty() && rng.once_in(3) {
        let dir = rng.pick(&table.verb_dirs);
        verb = [if dir == b"/" { b"" } else { dir.as_slice() }, b"/", &verb].concat();
    }
    let reading = Reading { nodes: vec![(0, node.clone())], options: vec![], arguments: vec![] };
    let mut builder = Builder { rng, words: vec![verb], reading, first_option: 0, open: false };
    while node.kind == GROUP {
        for _ in 0..builder.rng.below(3) {
            builder.option(node)?;
        }
        let is_child = |n: &&Node| n.path.split_last().unwrap().1 == node.path;
        let children: Vec<&Node> = table.nodes.iter().filter(is_child).collect();
        if children.is_empty() {
            return None;
        }
        node = *builder.rng.pick(&children);
        builder.reading.nodes.push((builder.words.len(), node.clone()));
        builder.first_option = builder.reading.options.len();
        builder.word(node.path.last().unwrap().clone());
    }
    builder.leaf(node)?;
    let Builder { words, mut reading, .. } = builder;
    reading.arguments.sort_by_key(|argument| argument.0);
    Some((words, reading))
}

impl Builder<'_> {
    fn word(&mut self, word: Text) {
        self.words.push(word);
        self.open = false;
    }

    fn leaf(&mut self, leaf: &Node) -> Option<()> {
        // Words of the operands, and whether they come after `--`. Their slots are known only when
        // all options are.
        let mut operands: Vec<(usize, bool)> = vec![];
        let mut ended = false;
        for _ in 0..self.rng.below(8) {
            let options = !ended && (operands.is_empty() || leaf.flags & INTERLEAVE != 0);
            if options && self.rng.once_in(2) {
                self.option(leaf)?;
            } else if options && leaf.flags & DASHDASH != 0 && self.rng.once_in(3) {
                self.word(b"--".to_vec());
                ended = true;
            } else if operands.len() < leaf.max.into() {
                operands.push((self.words.len(), ended));
                self.word(vec![]);
            }
        }
        let fills = self.reading.options.iter().any(|(_, o)| o.flags & FILLS_FIRST != 0);
        let filled = operands.len() + usize::from(fills);
        if filled < leaf.min.into() || filled > leaf.max.into() {
            return None;
        }
        let slots = leaf.slots.iter().skip(fills.into()).chain(std::iter::repeat(leaf.slots.last()?));
        for ((word, ended), slot) in operands.into_iter().zip(slots) {
            let value = value(self.rng, slot, leaf)?;
            if !ended && is_option_like(&value) {
                return None;
            }
            self.words[word] = value.clone();
            self.reading.arguments.push((word, 0, value, slot.clone()));
        }
        Some(())
    }

    /// Adds one option of the node and its value.
    fn option(&mut self, node: &Node) -> Option<()> {
        let used = &self.reading.options[self.first_option..];
        let is_free = |o: &&Opt| {
            o.flags & REPEATABLE != 0 || used.iter().all(|(_, other)| other.name != o.name)
        };
        let free: Vec<&Opt> = node.options.iter().filter(is_free).collect();
        if free.is_empty() {
            return Some(());
        }
        let option = *self.rng.pick(&free);
        let is_letter = option.name.len() == 2 && node.flags & WORD_STYLE == 0;
        if is_letter && self.open && !self.rng.once_in(3) {
            self.words.last_mut().unwrap().push(option.name[1]);
        } else {
            self.word(option.name.clone());
        }
        self.open = is_letter && option.mode == NONE;
        let word = self.words.len() - 1;
        self.reading.options.push((word, option.clone()));
        if option.mode == NONE || option.mode == OPTIONAL && self.rng.once_in(2) {
            return Some(());
        }
        let value = value(self.rng, &option.arg, node)?;
        let attach = match option.mode {
            ATTACHED | OPTIONAL => true,
            SEPARATE => false,
            _ => self.rng.once_in(2),
        };
        let start = if !attach {
            if is_option_like(&value) {
                return None;
            }
            self.word(value.clone());
            0
        } else {
            if is_letter && (value.is_empty() || value[0] == b'=') {
                return None;
            }
            let last = self.words.last_mut().unwrap();
            last.extend(if is_letter { &b""[..] } else { b"=" });
            last.extend(&value);
            last.len() - value.len()
        };
        self.reading.arguments.push((self.words.len() - 1, start, value, option.arg.clone()));
        Some(())
    }
}

/// A word that is likely to mean something in this table.
fn vocabulary(rng: &mut Rng, table: &Table) -> Text {
    let node = rng.pick(&table.nodes);
    let mut word = match rng.below(4) {
        0 => rng.pick(&node.path).clone(),
        1 if !node.options.is_empty() => rng.pick(&node.options).name.clone(),
        2 => rng.text(&[&LONG[..], &SHORT[..], &WHOLE[..]].concat()),
        _ => rng.text(&VALUES),
    };
    if rng.once_in(6) {
        word.extend(rng.text(&["=", "=a", "a", "b", "/a", "-"]));
    }
    word
}

/// Changes a few words. What comes out can be anything.
pub fn damage_stage(rng: &mut Rng, table: &Table, words: &mut Vec<Text>) {
    for _ in 0..1 + rng.below(3) {
        let at = rng.below(words.len());
        match rng.below(7) {
            0 if words.len() > 1 => drop(words.remove(at)),
            1 | 2 => words.insert(at + 1, vocabulary(rng, table)),
            3 => words[at] = vocabulary(rng, table),
            4 => {
                let other = rng.below(words.len());
                words.swap(at, other);
            }
            5 => words.insert(at, words[at].clone()),
            _ => damage_bytes(rng, &mut words[at]),
        }
    }
}

/// Changes, inserts or removes one byte.
fn damage_bytes(rng: &mut Rng, bytes: &mut Text) {
    let byte = *rng.pick(&[b'-', b'=', b'/', b'a', b'b', b'1', b'@', 0x00, 0x7F, 0xFF]);
    let at = rng.below(bytes.len() + 1);
    match rng.below(3) {
        0 if at < bytes.len() => drop(bytes.remove(at)),
        1 if at < bytes.len() => bytes[at] = byte,
        _ => bytes.insert(at, byte),
    }
}

/// Changes one thing in a good table that may make it bad.
pub fn damage_table(rng: &mut Rng, table: &mut Table) {
    let at = rng.below(table.nodes.len());
    let copy = rng.pick(&table.nodes).clone();
    let node = &mut table.nodes[at];
    let number = *rng.pick(&[0, 1, 2, 3, 511, 512, 513, 65535]);
    let slots = node.slots.len();
    match rng.below(14) {
        0 => {
            let dir = ["", "a", "/a/", "//a", "//", "/a//b", "/.", "/a/..", "/a/./b", "/a b", "/~"];
            table.verb_dirs.push(rng.text(&dir));
        }
        1 => {
            let at = rng.below(node.path.len());
            damage_bytes(rng, &mut node.path[at]);
        }
        2 => table.nodes.push(copy),
        3 => node.min = number,
        4 => node.max = number,
        5 if slots > 0 => drop(node.slots.pop()),
        6 => node.slots.push(arg(rng)),
        7 => node.kind ^= 1,
        8 => node.flags ^= WORD_STYLE,
        _ if node.options.is_empty() => {}
        9 => {
            let copy = rng.pick(&node.options).clone();
            node.options.push(copy);
        }
        10 => {
            let at = rng.below(node.options.len());
            damage_bytes(rng, &mut node.options[at].name);
        }
        11 => {
            let at = rng.below(node.options.len());
            node.options[at].flags ^= FILLS_FIRST;
        }
        _ => {
            let at = rng.below(node.options.len() + slots);
            let arg = match at.checked_sub(slots) {
                None => &mut node.slots[at],
                Some(at) => &mut node.options[at].arg,
            };
            match rng.below(3) {
                0 => arg.flags ^= TARGET,
                1 => arg.kind = 1 + rng.below(6) as u8,
                _ => arg.words.push(rng.text(&["", "a", "b c"])),
            }
        }
    }
}

/// Removes nodes, options, strings in `words` or verb directories. `None` when nothing is left.
pub fn shrink_table(rng: &mut Rng, table: &Table) -> Option<Table> {
    let mut table = table.clone();
    let n = 2 + rng.below(8);
    table.verb_dirs.retain(|_| !rng.once_in(n));
    table.nodes.retain(|_| !rng.once_in(2 * n));
    for node in &mut table.nodes {
        node.options.retain(|_| !rng.once_in(n));
        for arg in node.slots.iter_mut().chain(node.options.iter_mut().map(|o| &mut o.arg)) {
            arg.words.retain(|_| !rng.once_in(n));
        }
    }
    (!table.nodes.is_empty()).then_some(table)
}

/// Changes the bytes of a body, which keeps at least one.
pub fn damage_body(rng: &mut Rng, body: &mut Text) {
    for _ in 0..1 + rng.below(3) {
        let at = rng.below(body.len());
        match rng.below(6) {
            0 => body.truncate(at + 1),
            1 => body[at] ^= 1 << rng.below(8),
            2 => body[at] = rng.below(256) as u8,
            3 => body[at] = rng.below(8) as u8,
            4 => body.insert(at + 1, rng.below(8) as u8),
            _ if body.len() > 1 => drop(body.remove(at)),
            _ => {}
        }
    }
}
