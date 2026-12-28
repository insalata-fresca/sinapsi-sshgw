//! The bytes of a request and of a response (section 7.2), and the limits of section 7.4.

use crate::Refusal;
use crate::effect::Entry;
use crate::table::{Arg, Bytes, Kind, Mode, Node, Opt, Table, opt_flag};

pub struct Request<'a> {
    pub table: Table<'a>,
    pub stages: Vec<Vec<Bytes<'a>>>,
}

/// Decodes the whole body. Only the wire format is checked here.
pub fn decode(body: &[u8]) -> Result<Request<'_>, Refusal> {
    match body.split_first() {
        Some((0x01, payload)) => Cursor(payload).request().ok_or(Refusal::Malformed),
        _ => Err(Refusal::UnknownOpcode),
    }
}

/// What is left of the payload. Every method returns `None` when the payload is malformed.
struct Cursor<'a>(&'a [u8]);

impl<'a> Cursor<'a> {
    fn request(mut self) -> Option<Request<'a>> {
        let verb_dirs = self.list(Self::bytes)?;
        let nodes = self.list(Self::node)?;
        let stages = self.list(Self::words)?;
        self.0.is_empty().then_some(Request { table: Table { verb_dirs, nodes }, stages })
    }

    fn node(&mut self) -> Option<Node<'a>> {
        Some(Node {
            path: self.words()?,
            is_group: self.up_to(1)? == 1,
            effect: self.up_to(3)?,
            flags: self.u8()?,
            min: self.u16()?,
            max: self.u16()?,
            slots: self.list(Self::arg)?,
            options: self.list(Self::option)?,
        })
    }

    fn option(&mut self) -> Option<Opt<'a>> {
        let name = self.bytes()?;
        let mode = match self.u8()? {
            0 => None,
            1 => Some(Mode::Attached),
            2 => Some(Mode::Separate),
            3 => Some(Mode::Either),
            4 => Some(Mode::Optional),
            _ => return None,
        };
        let effect = self.up_to(3)?;
        let flags = self.up_to(!opt_flag::RESERVED)?;
        let value = match mode {
            Some(mode) => Some((mode, self.arg()?)),
            None => None,
        };
        Some(Opt { name, effect, flags, value })
    }

    fn arg(&mut self) -> Option<Arg<'a>> {
        let kind = match self.u8()? {
            1 => Kind::Path,
            2 => Kind::Number,
            3 => Kind::Word,
            4 => Kind::Host,
            5 => Kind::Url,
            6 => Kind::Text,
            _ => return None,
        };
        let is_target = self.up_to(1)? == 1;
        Some(Arg { kind, is_target, seps: self.bytes()?, words: self.list(Self::bytes)? })
    }

    /// A list with at least one string: the path of a node, or a stage.
    fn words(&mut self) -> Option<Vec<Bytes<'a>>> {
        self.list(Self::bytes).filter(|words| !words.is_empty())
    }

    fn list<T>(&mut self, item: impl Fn(&mut Self) -> Option<T>) -> Option<Vec<T>> {
        let count = self.u16()?;
        (0..count).map(|_| item(self)).collect()
    }

    fn bytes(&mut self) -> Option<Bytes<'a>> {
        let len = self.u16()?;
        self.take(len)
    }

    fn u16(&mut self) -> Option<usize> {
        let high = usize::from(self.u8()?);
        Some(high << 8 | usize::from(self.u8()?))
    }

    fn up_to(&mut self, max: u8) -> Option<u8> {
        self.u8().filter(|&value| value <= max)
    }

    fn u8(&mut self) -> Option<u8> {
        self.take(1)?.first().copied()
    }

    fn take(&mut self, len: usize) -> Option<Bytes<'a>> {
        let (taken, rest) = self.0.split_at_checked(len)?;
        self.0 = rest;
        Some(taken)
    }
}

impl Request<'_> {
    /// Section 7.4.
    pub fn exceeds_limits(&self) -> bool {
        let Table { verb_dirs, nodes } = &self.table;
        let options = || nodes.iter().flat_map(|node| &node.options);
        let option_args = options().filter_map(|option| option.value.as_ref()).map(|(_, arg)| arg);
        let args = || nodes.iter().flat_map(|node| &node.slots).chain(option_args.clone());
        let table_words = || args().flat_map(|arg| &arg.words);
        let mut names = nodes
            .iter()
            .flat_map(|node| &node.path)
            .copied()
            .chain(options().map(|option| option.name))
            .chain(table_words().copied());
        let stage_words = || self.stages.iter().flatten();

        verb_dirs.len() > 8
            || verb_dirs.iter().any(|dir| dir.len() > 256)
            || nodes.len() > 512
            || nodes.iter().any(|n| n.path.len() > 4 || n.options.len() > 128 || n.slots.len() > 4)
            || options().count() > 4096
            || names.any(|name| name.len() > 64)
            || args().any(|arg| arg.seps.len() > 4 || arg.words.len() > 64)
            || table_words().count() > 2048
            || self.stages.len() > 16
            || stage_words().count() > 512
            || stage_words().any(|word| word.len() > 4096)
            || stage_words().map(|word| word.len()).sum::<usize>() > 24_576
    }
}

/// The response with status `OK`. All numbers are far below 2^16: section 7.4 bounds the stages
/// and their words, and a possible entry has at most 64 paths.
pub fn encode(entries: impl ExactSizeIterator<Item = Entry>) -> Vec<u8> {
    let u16 = |number: usize| (number as u16).to_be_bytes();
    let mut out = vec![0x00];
    out.extend(u16(entries.len()));
    for entry in entries {
        out.extend([entry.class, entry.code, entry.detail]);
        out.extend(u16(entry.word.unwrap_or(0xFFFF)));
        out.extend(u16(entry.paths.len()));
        for path in entry.paths {
            out.extend(u16(path.word));
            out.extend(u16(path.offset));
            out.push(u8::from(path.recursive));
        }
    }
    out
}
