//! What a stage does: the path candidates (section 4.5) and the checks of section 5.

use crate::reading::{Argument, Code, Reading, Stop, read};
use crate::table::{Bytes, Kind, Table, node_flag, opt_flag};

const FORBIDDEN: u8 = 3;
const UNKNOWN: u8 = 4;
const MAX_CANDIDATES: usize = 64;

/// The answer for one stage (section 2).
pub struct Entry {
    pub class: u8,
    pub code: u8,
    pub detail: u8,
    pub word: Option<usize>,
    pub paths: Vec<Path>,
}

/// The bytes of word number `word` from `offset` to its end are a path.
pub struct Path {
    pub word: usize,
    pub offset: usize,
    pub recursive: bool,
}

pub fn judge(table: &Table, words: &[Bytes], pos: usize) -> Entry {
    match read(table, words).and_then(|reading| check(&reading, pos)) {
        Ok((class, paths)) => Entry { class, code: 0, detail: 0, word: None, paths },
        Err(Stop { code, detail, word }) => {
            let class = if code < Code::ForbiddenEffect { UNKNOWN } else { FORBIDDEN };
            Entry { class, code: code as u8, detail, word, paths: vec![] }
        }
    }
}

/// The class and the paths of a reading.
fn check(reading: &Reading, pos: usize) -> Result<(u8, Vec<Path>), Stop> {
    let any_node = |flag| reading.nodes.iter().any(|(_, node)| node.has(flag));
    let any_option = |flag| reading.options.iter().any(|(_, option)| option.has(flag));
    let recurses = any_node(node_flag::RECURSES) || any_option(opt_flag::RECURSES);

    let mut paths = vec![];
    for argument in &reading.arguments {
        add_candidates(argument, recurses, &mut paths);
    }
    if paths.len() > MAX_CANDIDATES {
        return Err(Code::CandidateLimit.nowhere());
    }

    let node_effects = reading.nodes.iter().map(|&(word, node)| (word, node.effect));
    let option_effects = reading.options.iter().map(|&(word, option)| (word, option.effect));
    let effects = node_effects.chain(option_effects);
    let forbidden = effects.clone().filter(|&(_, effect)| effect == FORBIDDEN);
    if let Some(word) = forbidden.map(|(word, _)| word).min() {
        return Err(Code::ForbiddenEffect.at(word));
    }
    if any_node(node_flag::NEEDS_SELECTOR) && !any_option(opt_flag::SELECTOR) {
        return Err(Code::SelectorMissing.nowhere());
    }
    if pos > 0 && (any_node(node_flag::SENDS) || any_option(opt_flag::SENDS)) {
        return Err(Code::SendsAfterPipe.nowhere());
    }
    let has_target = reading.arguments.iter().any(is_target);
    let reads_pipe = !has_target && pos > 0 && reading.leaf.has(node_flag::PIPE_STDIN);
    if recurses && !reads_pipe {
        if any_option(opt_flag::FOLLOWS) {
            return Err(Code::FollowsLinks.nowhere());
        }
        if !has_target {
            return Err(Code::NoTarget.nowhere());
        }
    }
    let class = effects.map(|(_, effect)| effect).max().unwrap_or(FORBIDDEN);
    Ok((class, paths))
}

fn is_target(argument: &Argument) -> bool {
    argument.arg.is_target && argument.value != b"-"
}

/// Section 4.5. A target is a path, so its first candidate is the whole argument.
fn add_candidates(argument: &Argument, recurses: bool, paths: &mut Vec<Path>) {
    let &Argument { word, start, value, arg } = argument;
    if arg.kind == Kind::Path && value != b"-" {
        paths.push(Path { word, offset: start, recursive: recurses && is_target(argument) });
    }
    for (i, byte) in value.iter().enumerate() {
        if arg.seps.contains(byte) && i + 1 < value.len() {
            paths.push(Path { word, offset: start + i + 1, recursive: false });
        }
    }
}
