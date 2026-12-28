//! Requests as plain owned data that can also hold wrong values, their encoding, and the decoding
//! of responses.

pub type Text = Vec<u8>;

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Request {
    pub table: Table,
    pub stages: Vec<Vec<Text>>,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Table {
    pub verb_dirs: Vec<Text>,
    pub nodes: Vec<Node>,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Node {
    pub path: Vec<Text>,
    pub kind: u8,
    pub effect: u8,
    pub flags: u8,
    pub min: u16,
    pub max: u16,
    pub slots: Vec<Arg>,
    pub options: Vec<Opt>,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Opt {
    pub name: Text,
    pub mode: u8,
    pub effect: u8,
    pub flags: u8,
    /// Encoded only when `mode` is not 0.
    pub arg: Arg,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Arg {
    pub kind: u8,
    pub flags: u8,
    pub seps: Text,
    pub words: Vec<Text>,
}

impl Default for Arg {
    fn default() -> Self {
        Arg { kind: TEXT, flags: 0, seps: vec![], words: vec![] }
    }
}

pub const LEAF: u8 = 0;
pub const GROUP: u8 = 1;

pub const DASHDASH: u8 = 0x01;
pub const INTERLEAVE: u8 = 0x02;
pub const WORD_STYLE: u8 = 0x04;
pub const STDIN: u8 = 0x08;
pub const NODE_SENDS: u8 = 0x10;
pub const NODE_RECURSES: u8 = 0x20;
pub const NEEDS_SELECTOR: u8 = 0x40;
pub const PIPE_STDIN: u8 = 0x80;

pub const REPEATABLE: u8 = 0x01;
pub const SENDS: u8 = 0x02;
pub const RECURSES: u8 = 0x04;
pub const FOLLOWS: u8 = 0x08;
pub const SELECTOR: u8 = 0x10;
pub const FILLS_FIRST: u8 = 0x20;

pub const NONE: u8 = 0;
pub const ATTACHED: u8 = 1;
pub const SEPARATE: u8 = 2;
pub const EITHER: u8 = 3;
pub const OPTIONAL: u8 = 4;

pub const PATH: u8 = 1;
pub const NUMBER: u8 = 2;
pub const WORD: u8 = 3;
pub const HOST: u8 = 4;
pub const URL: u8 = 5;
pub const TEXT: u8 = 6;

pub const TARGET: u8 = 1;

/// The codes of section 6 in order, from `0x00`.
pub const CODES: [&str; 22] = [
    "UNDERSTOOD",
    "UNKNOWN_VERB",
    "VERB_DIRECTORY",
    "UNKNOWN_SUBCOMMAND",
    "MISSING_SUBCOMMAND",
    "UNKNOWN_OPTION",
    "UNEXPECTED_VALUE",
    "MISSING_VALUE",
    "VALUE_FORM",
    "OPTION_LIKE_VALUE",
    "REPEATED_OPTION",
    "DASHDASH_REFUSED",
    "OPTION_AFTER_OPERAND",
    "BAD_ARGUMENT",
    "TOO_FEW_OPERANDS",
    "TOO_MANY_OPERANDS",
    "CANDIDATE_LIMIT",
    "FORBIDDEN_EFFECT",
    "SELECTOR_MISSING",
    "SENDS_AFTER_PIPE",
    "FOLLOWS_LINKS",
    "NO_TARGET",
];

pub const NO_WORD: u16 = 0xFFFF;

#[derive(Clone, Debug, PartialEq)]
pub struct Entry {
    pub class: u8,
    pub code: &'static str,
    pub detail: u8,
    pub word: u16,
    /// Word, offset, flags.
    pub paths: Vec<(u16, u16, u8)>,
}

fn put_list<T>(out: &mut Text, items: &[T], put: impl Fn(&mut Text, &T)) {
    out.extend(u16::try_from(items.len()).unwrap().to_be_bytes());
    items.iter().for_each(|item| put(out, item));
}

fn put_bytes(out: &mut Text, bytes: &Text) {
    put_list(out, bytes, |out, &byte| out.push(byte));
}

fn put_arg(out: &mut Text, arg: &Arg) {
    out.extend([arg.kind, arg.flags]);
    put_bytes(out, &arg.seps);
    put_list(out, &arg.words, put_bytes);
}

fn put_option(out: &mut Text, option: &Opt) {
    put_bytes(out, &option.name);
    out.extend([option.mode, option.effect, option.flags]);
    if option.mode != NONE {
        put_arg(out, &option.arg);
    }
}

fn put_node(out: &mut Text, node: &Node) {
    put_list(out, &node.path, put_bytes);
    out.extend([node.kind, node.effect, node.flags]);
    out.extend(node.min.to_be_bytes());
    out.extend(node.max.to_be_bytes());
    put_list(out, &node.slots, put_arg);
    put_list(out, &node.options, put_option);
}

impl Request {
    pub fn encode(&self) -> Text {
        let mut out = vec![0x01];
        put_list(&mut out, &self.table.verb_dirs, put_bytes);
        put_list(&mut out, &self.table.nodes, put_node);
        put_list(&mut out, &self.stages, |out, stage| put_list(out, stage, put_bytes));
        out
    }

    pub fn answer(&self) -> Vec<Entry> {
        decode_ok(&commands::respond(&self.encode()))
    }
}

/// Decodes a response with status `OK`, down to its last byte.
pub fn decode_ok(response: &[u8]) -> Vec<Entry> {
    let mut at = 0;
    let mut next = |size: usize| {
        at += size;
        response[at - size..at].iter().fold(0u16, |sum, &byte| sum << 8 | u16::from(byte))
    };
    assert_eq!(next(1), 0, "status");
    let entries = (0..next(2))
        .map(|_| Entry {
            class: next(1) as u8,
            code: CODES[usize::from(next(1))],
            detail: next(1) as u8,
            word: next(2),
            paths: (0..next(2)).map(|_| (next(2), next(2), next(1) as u8)).collect(),
        })
        .collect();
    assert_eq!(at, response.len(), "bytes after the response");
    entries
}
