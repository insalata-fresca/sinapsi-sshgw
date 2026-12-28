//! Reads the notation of section 9 out of `commands-spec.md`.

use super::model::*;

const SPEC: &str = include_str!("../../commands-spec.md");

/// The text of the fenced block with this name.
pub fn block(name: &str) -> String {
    let start = format!("\n```{name}\n");
    let (_, rest) = SPEC.split_once(&start).unwrap();
    rest.split_once("\n```").unwrap().0.to_string()
}

/// The rows of a block, without comments, split at `|`.
pub fn rows(name: &str) -> Vec<Vec<&'static str>> {
    let text: &'static str = block(name).leak();
    let rows = text.lines().filter(|line| !line.starts_with('#'));
    // `word,words(a|b)` occurs only in the table, so every `|` here is a separator.
    rows.map(|line| line.split('|').map(str::trim).collect()).collect()
}

pub fn hex(text: &str) -> Text {
    let digits: Vec<u8> = text.bytes().filter(|b| !b.is_ascii_whitespace()).collect();
    let pairs = digits.chunks(2).map(|pair| std::str::from_utf8(pair).unwrap());
    pairs.map(|pair| u8::from_str_radix(pair, 16).unwrap()).collect()
}

/// The words of a stage: `""` is an empty word, `c{N}` repeats the byte `c`.
pub fn words(stage: &str) -> Vec<Text> {
    let expand = |word: &str| {
        let Some((before, rest)) = word.split_once('{') else { return word.as_bytes().to_vec() };
        let (count, after) = rest.split_once('}').unwrap();
        let Ok(count) = count.parse() else { return word.as_bytes().to_vec() };
        let (before, byte) = before.split_at(before.len() - 1);
        format!("{before}{}{after}", byte.repeat(count)).into_bytes()
    };
    stage.split(' ').map(|word| if word == "\"\"" { vec![] } else { expand(word) }).collect()
}

pub fn path(text: &str) -> Vec<Text> {
    text.split('/').map(|word| word.as_bytes().to_vec()).collect()
}

pub fn entry(class: &str, code: &str, detail: &str, word: &str, paths: &str) -> Entry {
    let detail = match detail.as_bytes() {
        [b'\'', byte, b'\''] => *byte,
        _ => detail.parse().unwrap(),
    };
    let one = |path: &str| {
        let recursive = path.ends_with('r');
        let (word, offset) = path.trim_end_matches('r').split_once(':').unwrap();
        (word.parse().unwrap(), offset.parse().unwrap(), u8::from(recursive))
    };
    let paths = match paths.split_once(" to ") {
        _ if paths == "-" => vec![],
        Some((from, to)) => (one(from).1..=one(to).1).map(|at| (one(from).0, at, 0)).collect(),
        None => paths.split(' ').map(one).collect(),
    };
    Entry {
        class: class.parse().unwrap(),
        code: CODES.into_iter().find(|name| *name == code).unwrap(),
        detail,
        word: if word == "-" { NO_WORD } else { word.parse().unwrap() },
        paths,
    }
}

/// The table of section 9.1.
pub fn table() -> Table {
    let mut table = Table::default();
    for line in block("table").lines() {
        let parts: Vec<&str> = line.split_whitespace().collect();
        match parts[0] {
            "verbdirs" => {
                table.verb_dirs = parts[1..].iter().map(|dir| dir.as_bytes().to_vec()).collect()
            }
            "node" => table.nodes.push(node(&parts[1..])),
            _ => table.nodes.last_mut().unwrap().options.push(option(&parts)),
        }
    }
    table
}

fn node(parts: &[&str]) -> Node {
    let mut node = Node { path: path(parts[0]), ..Node::default() };
    for part in &parts[1..] {
        match part.split_once('=').unwrap_or((part, "")) {
            ("leaf", _) => node.kind = LEAF,
            ("group", _) => node.kind = GROUP,
            ("effect", value) => node.effect = value.parse().unwrap(),
            ("min", value) => node.min = value.parse().unwrap(),
            ("max", value) => node.max = value.parse().unwrap(),
            ("slots", value) => node.slots = value.split(';').map(arg).collect(),
            ("dashdash", _) => node.flags |= DASHDASH,
            ("interleave", _) => node.flags |= INTERLEAVE,
            ("word_style", _) => node.flags |= WORD_STYLE,
            ("stdin", _) => node.flags |= STDIN,
            ("sends", _) => node.flags |= NODE_SENDS,
            ("recurses", _) => node.flags |= NODE_RECURSES,
            ("needs_selector", _) => node.flags |= NEEDS_SELECTOR,
            ("pipe_stdin", _) => node.flags |= PIPE_STDIN,
            _ => panic!("{part}"),
        }
    }
    node
}

fn option(parts: &[&str]) -> Opt {
    let mode = ["none", "attached", "separate", "either", "optional"];
    let mode = mode.iter().position(|name| *name == parts[1]).unwrap() as u8;
    let mut option = Opt { name: parts[0].as_bytes().to_vec(), mode, ..Opt::default() };
    let mut rest = &parts[2..];
    if mode != NONE {
        option.arg = arg(rest[0]);
        rest = &rest[1..];
    }
    for part in rest {
        match part.split_once('=').unwrap_or((part, "")) {
            ("effect", value) => option.effect = value.parse().unwrap(),
            ("repeatable", _) => option.flags |= REPEATABLE,
            ("sends", _) => option.flags |= SENDS,
            ("recurses", _) => option.flags |= RECURSES,
            ("follows", _) => option.flags |= FOLLOWS,
            ("selector", _) => option.flags |= SELECTOR,
            ("fills_first", _) => option.flags |= FILLS_FIRST,
            _ => panic!("{part}"),
        }
    }
    option
}

fn arg(text: &str) -> Arg {
    let mut arg = Arg::default();
    for part in text.split(',') {
        match part.trim_end_matches(')').split_once('(').unwrap_or((part, "")) {
            ("path", _) => arg.kind = PATH,
            ("number", _) => arg.kind = NUMBER,
            ("word", _) => arg.kind = WORD,
            ("host", _) => arg.kind = HOST,
            ("url", _) => arg.kind = URL,
            ("text", _) => arg.kind = TEXT,
            ("target", _) => arg.flags = TARGET,
            ("seps", value) => arg.seps = value.as_bytes().to_vec(),
            ("words", value) => {
                arg.words = value.split('|').map(|word| word.as_bytes().to_vec()).collect()
            }
            _ => panic!("{part}"),
        }
    }
    arg
}
