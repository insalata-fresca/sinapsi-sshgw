//! Reading a stage (section 4): from words to the nodes, the options used and the arguments.

use crate::table::{Arg, Bytes, Mode, Node, Opt, Table, node_flag, opt_flag};

/// The codes of section 6.
#[derive(Clone, Copy, PartialEq, PartialOrd)]
pub enum Code {
    UnknownVerb = 0x01,
    VerbDirectory,
    UnknownSubcommand,
    MissingSubcommand,
    UnknownOption,
    UnexpectedValue,
    MissingValue,
    ValueForm,
    OptionLikeValue,
    RepeatedOption,
    DashdashRefused,
    OptionAfterOperand,
    BadArgument,
    TooFewOperands,
    TooManyOperands,
    CandidateLimit,
    ForbiddenEffect,
    SelectorMissing,
    SendsAfterPipe,
    FollowsLinks,
    NoTarget,
}

/// The first problem of a stage. It ends the stage.
pub struct Stop {
    pub code: Code,
    pub detail: u8,
    pub word: Option<usize>,
}

impl Code {
    pub fn at(self, word: usize) -> Stop {
        Stop { code: self, detail: 0, word: Some(word) }
    }

    pub fn nowhere(self) -> Stop {
        Stop { code: self, detail: 0, word: None }
    }
}

/// An option value or an operand: the bytes of word number `word` from `start` to its end.
pub struct Argument<'a> {
    pub word: usize,
    pub start: usize,
    pub value: Bytes<'a>,
    pub arg: &'a Arg<'a>,
}

/// What a stage says. Nodes and options come with the word that names them.
pub struct Reading<'a> {
    pub leaf: &'a Node<'a>,
    /// The chain of nodes. The last one is `leaf`.
    pub nodes: Vec<(usize, &'a Node<'a>)>,
    pub options: Vec<(usize, &'a Opt<'a>)>,
    /// In word order.
    pub arguments: Vec<Argument<'a>>,
}

pub fn read<'a>(table: &'a Table<'a>, words: &[Bytes<'a>]) -> Result<Reading<'a>, Stop> {
    let verb = verb_name(table, words[0]).ok_or(Code::VerbDirectory.at(0))?;
    let first = table.child(&[], verb).ok_or(Code::UnknownVerb.at(0))?;
    let mut reading =
        Reading { leaf: first, nodes: vec![(0, first)], options: vec![], arguments: vec![] };
    let operands = reading.walk(table, words)?;
    reading.add_operands(&operands)?;
    reading.arguments.sort_by_key(|argument| argument.word);
    Ok(reading)
}

/// Section 4.1. `None` when the word names a directory that isn't a verb directory.
fn verb_name<'a>(table: &Table, word: Bytes<'a>) -> Option<Bytes<'a>> {
    let Some(slash) = word.iter().rposition(|&b| b == b'/') else { return Some(word) };
    let known = match &word[..slash] {
        b"" => table.verb_dirs.contains(&b"/".as_slice()),
        b"/" => false, // "//verb": the entry "/" stands for "/verb" only
        dir => table.verb_dirs.contains(&dir),
    };
    known.then_some(&word[slash + 1..])
}

impl<'a> Reading<'a> {
    /// Section 4.2. Returns the operands with their word numbers.
    fn walk(
        &mut self,
        table: &'a Table<'a>,
        words: &[Bytes<'a>],
    ) -> Result<Vec<(usize, Bytes<'a>)>, Stop> {
        let mut operands = vec![];
        let mut ended = false;
        let mut i = 1;
        while let Some(&word) = words.get(i) {
            let node = self.leaf;
            if !ended && word.len() >= 2 && word[0] == b'-' {
                if !operands.is_empty() && !node.has(node_flag::INTERLEAVE) {
                    return Err(Code::OptionAfterOperand.at(i));
                }
                if word != b"--" {
                    i = self.option_word(node, words, i)?;
                    continue;
                }
                if node.is_group || !node.has(node_flag::DASHDASH) {
                    return Err(Code::DashdashRefused.at(i));
                }
                ended = true;
            } else if node.is_group {
                self.leaf = table.child(&node.path, word).ok_or(Code::UnknownSubcommand.at(i))?;
                self.nodes.push((i, self.leaf));
            } else {
                operands.push((i, word));
            }
            i += 1;
        }
        if self.leaf.is_group {
            return Err(Code::MissingSubcommand.nowhere());
        }
        Ok(operands)
    }

    /// Section 4.3: reads the option or the cluster in word `i`, returns the next index.
    fn option_word(
        &mut self,
        node: &'a Node<'a>,
        words: &[Bytes<'a>],
        i: usize,
    ) -> Result<usize, Stop> {
        let word = words[i];
        if word.starts_with(b"--") || node.has(node_flag::WORD_STYLE) {
            let equals = word.iter().position(|&b| b == b'=');
            let name = &word[..equals.unwrap_or(word.len())];
            let option = self.use_option(node, name, i, Code::UnknownOption.at(i))?;
            return self.option_value(node, option, words, i, equals.map(|at| at + 1));
        }
        for (j, &letter) in word.iter().enumerate().skip(1) {
            let unknown = Stop { detail: letter, ..Code::UnknownOption.at(i) };
            let option = self.use_option(node, &[b'-', letter], i, unknown)?;
            if option.value.is_some() {
                let attached = match word.get(j + 1) {
                    Some(b'=') => return Err(Code::ValueForm.at(i)),
                    next => next.map(|_| j + 1),
                };
                return self.option_value(node, option, words, i, attached);
            }
        }
        Ok(i + 1)
    }

    /// Finds an option by its exact name and records its use. `unknown` is the answer when there is
    /// no such option.
    fn use_option(
        &mut self,
        node: &'a Node<'a>,
        name: Bytes,
        i: usize,
        unknown: Stop,
    ) -> Result<&'a Opt<'a>, Stop> {
        let option = node.options.iter().find(|option| option.name == name).ok_or(unknown)?;
        let is_used = || self.options.iter().any(|&(_, used)| std::ptr::eq(used, option));
        if !option.has(opt_flag::REPEATABLE) && is_used() {
            return Err(Code::RepeatedOption.at(i));
        }
        self.options.push((i, option));
        Ok(option)
    }

    /// Takes the value of an option, if there is one, and returns the next index. `attached` is
    /// where a value inside word `i` starts.
    fn option_value(
        &mut self,
        node: &'a Node<'a>,
        option: &'a Opt<'a>,
        words: &[Bytes<'a>],
        i: usize,
        attached: Option<usize>,
    ) -> Result<usize, Stop> {
        let Some((mode, arg)) = &option.value else {
            return if attached.is_some() { Err(Code::UnexpectedValue.at(i)) } else { Ok(i + 1) };
        };
        let (word, start) = match (attached, mode) {
            (Some(_), Mode::Separate) => return Err(Code::ValueForm.at(i)),
            (Some(start), _) => (i, start),
            (None, Mode::Optional) => return Ok(i + 1),
            (None, Mode::Attached) => return Err(Code::MissingValue.at(i)),
            (None, Mode::Separate | Mode::Either) => match words.get(i + 1) {
                None => return Err(Code::MissingValue.at(i)),
                Some([b'-', _, ..]) => return Err(Code::OptionLikeValue.at(i + 1)),
                Some(_) => (i + 1, 0),
            },
        };
        self.add_argument(node, arg, word, start, &words[word][start..])?;
        Ok(word + 1)
    }

    /// Section 4.4.
    fn add_operands(&mut self, operands: &[(usize, Bytes<'a>)]) -> Result<(), Stop> {
        let leaf = self.leaf;
        let filled = self.options.iter().any(|(_, option)| option.has(opt_flag::FILLS_FIRST));
        let shift = usize::from(filled);
        if operands.len() + shift < leaf.min {
            return Err(Code::TooFewOperands.nowhere());
        }
        // An option that fills the first slot needs two slots, so `max` is at least 1 then.
        if let Some((word, _)) = operands.get(leaf.max - shift) {
            return Err(Code::TooManyOperands.at(*word));
        }
        for (x, &(word, value)) in operands.iter().enumerate() {
            let slot = &leaf.slots[(x + shift).min(leaf.slots.len() - 1)];
            self.add_argument(leaf, slot, word, 0, value)?;
        }
        Ok(())
    }

    fn add_argument(
        &mut self,
        node: &Node,
        arg: &'a Arg<'a>,
        word: usize,
        start: usize,
        value: Bytes<'a>,
    ) -> Result<(), Stop> {
        if !arg.fits(value, node) {
            return Err(Code::BadArgument.at(word));
        }
        self.arguments.push(Argument { word, start, value, arg });
        Ok(())
    }
}
