//! A second, slow implementation of sections 2 to 7. It follows the sentences and the pseudocode
//! of the specification one by one, on owned data, and shares nothing with the program.

use super::model::*;

pub fn respond(body: &[u8]) -> Vec<u8> {
    if body[0] != 1 {
        return vec![2];
    }
    let Some(request) = decode(body) else { return vec![1] };
    if over_limit(&request) {
        return vec![3];
    }
    if bad_table(&request.table) {
        return vec![4];
    }
    let mut out = vec![0];
    out.extend((request.stages.len() as u16).to_be_bytes());
    for (pos, stage) in request.stages.iter().enumerate() {
        let entry = entry(&request.table, stage, pos);
        let code = CODES.iter().position(|name| *name == entry.code).unwrap();
        out.extend([entry.class, code as u8, entry.detail]);
        out.extend(entry.word.to_be_bytes());
        out.extend((entry.paths.len() as u16).to_be_bytes());
        for (word, offset, flags) in entry.paths {
            out.extend(word.to_be_bytes());
            out.extend(offset.to_be_bytes());
            out.push(flags);
        }
    }
    out
}

// ---- 7.2 and 7.3 ----

struct Input<'a> {
    body: &'a [u8],
    at: usize,
}

impl Input<'_> {
    fn number(&mut self, size: usize) -> Option<usize> {
        let mut number = 0;
        for _ in 0..size {
            number = number * 256 + *self.body.get(self.at)? as usize;
            self.at += 1;
        }
        Some(number)
    }

    fn byte_below(&mut self, end: usize) -> Option<u8> {
        let byte = self.number(1)?;
        if byte < end { Some(byte as u8) } else { None }
    }

    fn string(&mut self) -> Option<Text> {
        let end = self.number(2)? + self.at;
        if end > self.body.len() {
            return None;
        }
        let string = self.body[self.at..end].to_vec();
        self.at = end;
        Some(string)
    }

    fn strings(&mut self) -> Option<Vec<Text>> {
        let mut strings = vec![];
        for _ in 0..self.number(2)? {
            strings.push(self.string()?);
        }
        Some(strings)
    }

    fn arg(&mut self) -> Option<Arg> {
        let kind = self.byte_below(7)?;
        if kind == 0 {
            return None;
        }
        let flags = self.byte_below(2)?;
        Some(Arg { kind, flags, seps: self.string()?, words: self.strings()? })
    }
}

pub fn decode(body: &[u8]) -> Option<Request> {
    let mut input = Input { body, at: 1 };
    let mut request = Request::default();
    request.table.verb_dirs = input.strings()?;
    for _ in 0..input.number(2)? {
        let mut node = Node { path: input.strings()?, ..Node::default() };
        if node.path.is_empty() {
            return None;
        }
        node.kind = input.byte_below(2)?;
        node.effect = input.byte_below(4)?;
        node.flags = input.byte_below(256)?;
        node.min = input.number(2)? as u16;
        node.max = input.number(2)? as u16;
        for _ in 0..input.number(2)? {
            node.slots.push(input.arg()?);
        }
        for _ in 0..input.number(2)? {
            let mut option = Opt { name: input.string()?, ..Opt::default() };
            option.mode = input.byte_below(5)?;
            option.effect = input.byte_below(4)?;
            option.flags = input.byte_below(64)?;
            if option.mode != NONE {
                option.arg = input.arg()?;
            }
            node.options.push(option);
        }
        request.table.nodes.push(node);
    }
    for _ in 0..input.number(2)? {
        let stage = input.strings()?;
        if stage.is_empty() {
            return None;
        }
        request.stages.push(stage);
    }
    if input.at == body.len() { Some(request) } else { None }
}

// ---- 7.4 ----

fn over_limit(request: &Request) -> bool {
    let (mut options, mut strings, mut words, mut bytes) = (0, 0, 0, 0);
    let mut over = request.table.verb_dirs.len() > 8
        || request.table.nodes.len() > 512
        || request.stages.len() > 16;
    for dir in &request.table.verb_dirs {
        over |= dir.len() > 256;
    }
    for node in &request.table.nodes {
        over |= node.path.len() > 4 || node.options.len() > 128 || node.slots.len() > 4;
        for word in &node.path {
            over |= word.len() > 64;
        }
        let mut args = node.slots.clone();
        for option in &node.options {
            options += 1;
            over |= option.name.len() > 64;
            if option.mode != NONE {
                args.push(option.arg.clone());
            }
        }
        for arg in args {
            over |= arg.seps.len() > 4 || arg.words.len() > 64;
            for word in arg.words {
                strings += 1;
                over |= word.len() > 64;
            }
        }
    }
    for stage in &request.stages {
        for word in stage {
            words += 1;
            bytes += word.len();
            over |= word.len() > 4096;
        }
    }
    over || options > 4096 || strings > 2048 || words > 512 || bytes > 24576
}

// ---- 3.1 and 3.2 ----

const LETTERS_AND_DIGITS: &str = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";

fn letter_or_digit(byte: u8) -> bool {
    LETTERS_AND_DIGITS.bytes().any(|b| b == byte)
}

fn printable(string: &Text) -> bool {
    string.iter().all(|&b| 0x21 <= b && b <= 0x7E)
}

fn find(string: &[u8], part: &[u8]) -> Option<usize> {
    (0..string.len()).find(|&at| string[at..].starts_with(part))
}

pub fn fits(v: &Text, arg: &Arg, node: &Node) -> bool {
    match arg.kind {
        PATH => {
            if v.is_empty() {
                false
            } else if v == b"-" {
                node.flags & STDIN != 0
            } else {
                true
            }
        }
        NUMBER => {
            let mut digits = v.clone();
            if v.starts_with(b"+") || v.starts_with(b"-") {
                digits.remove(0);
            }
            digits.iter().all(|&b| 0x30 <= b && b <= 0x39) && 1 <= digits.len() && digits.len() <= 18
        }
        WORD => arg.words.iter().any(|word| word == v),
        HOST => {
            let others = [b'.', b'_', b':', b'-'];
            1 <= v.len()
                && v.len() <= 253
                && v.iter().all(|&b| letter_or_digit(b) || others.contains(&b))
                && (letter_or_digit(v[0]) || v[0] == b':')
        }
        URL => match find(v, b"://") {
            None => false,
            Some(at) => {
                let mut s = v[..at].to_vec();
                for byte in &mut s {
                    if b'A' <= *byte && *byte <= b'Z' {
                        *byte += 32;
                    }
                }
                let r = &v[at + 3..];
                let refused = [b'{', b'}', b'[', b']', b'\\'];
                arg.words.contains(&s)
                    && !r.is_empty()
                    && printable(v)
                    && !v.iter().any(|b| refused.contains(b))
            }
        },
        TEXT => true,
        _ => unreachable!(),
    }
}

pub fn bad_table(table: &Table) -> bool {
    // 1
    for dir in &table.verb_dirs {
        let text = String::from_utf8_lossy(dir).into_owned();
        let parts: Vec<&str> = text.split('/').collect();
        let shape = text == "/"
            || parts.len() >= 2 && parts[0].is_empty() && !parts[1..].contains(&"");
        if !shape || parts.contains(&".") || parts.contains(&"..") || !printable(dir) {
            return true;
        }
    }
    for (index, node) in table.nodes.iter().enumerate() {
        // 2
        for word in &node.path {
            let refused = word.contains(&b'/') || word.contains(&b'=') || word.starts_with(b"-");
            if word.is_empty() || !printable(word) || refused {
                return true;
            }
        }
        // 3
        if table.nodes[..index].iter().any(|other| other.path == node.path) {
            return true;
        }
        for (index, option) in node.options.iter().enumerate() {
            if node.options[..index].iter().any(|other| other.name == option.name) {
                return true;
            }
            // 4
            if !good_name(&option.name, node.flags & WORD_STYLE != 0) {
                return true;
            }
        }
        // 5 and 6
        let fills_first = node.options.iter().any(|option| option.flags & FILLS_FIRST != 0);
        let (min, max, slots) = (node.min, node.max, node.slots.len());
        if node.kind == LEAF
            && (min > max
                || max > 512
                || slots == 0 && max != 0
                || slots != 0 && max == 0
                || fills_first && slots < 2)
        {
            return true;
        }
        if node.kind == GROUP && (min != 0 || max != 0 || slots != 0 || fills_first) {
            return true;
        }
        // 7
        let mut args: Vec<&Arg> = node.slots.iter().collect();
        args.extend(node.options.iter().filter(|o| o.mode != NONE).map(|o| &o.arg));
        for arg in args {
            if arg.flags & TARGET != 0 && arg.kind != PATH
                || !arg.words.is_empty() && arg.kind != WORD && arg.kind != URL
                || arg.words.iter().any(|word| word.is_empty())
            {
                return true;
            }
        }
    }
    false
}

fn good_name(name: &Text, word_style: bool) -> bool {
    let body = |dashes: usize| {
        let body = &name[dashes..];
        let set = |b: u8| letter_or_digit(b) || b == b'.' || b == b'_' || b == b'-';
        !body.is_empty() && body.len() <= 62 && body.iter().all(|&b| set(b))
    };
    let long = name.starts_with(b"--") && body(2) && name[2] != b'-';
    let short = name.len() == 2 && name[0] == b'-' && letter_or_digit(name[1]);
    let word = word_style && name.starts_with(b"-") && body(1) && letter_or_digit(name[1]);
    long || short || word
}

// ---- 4 ----

/// An argument of a reading: word, first byte, value, and what it was checked against.
pub type Argument = (usize, usize, Text, Arg);

#[derive(Clone, Debug, PartialEq)]
pub struct Reading {
    /// The chain with the word of each node. The last one is the leaf.
    pub nodes: Vec<(usize, Node)>,
    pub options: Vec<(usize, Opt)>,
    /// In word order.
    pub arguments: Vec<Argument>,
}

type Stop = (&'static str, u8, usize);
const NOWHERE: usize = 0xFFFF;

fn stop<T>(code: &'static str, word: usize) -> Result<T, Stop> {
    Err((code, 0, word))
}

fn node_at<'t>(table: &'t Table, path: &[Text]) -> Option<&'t Node> {
    table.nodes.iter().find(|node| node.path == path)
}

pub fn read(table: &Table, t: &[Text]) -> Result<Reading, Stop> {
    // 4.1
    let w = &t[0];
    let mut name = w.clone();
    if w.contains(&b'/') {
        name = w.split(|&b| b == b'/').next_back().unwrap().to_vec();
        let allowed = table.verb_dirs.iter().any(|d| {
            let start = if d == b"/" { b"/".to_vec() } else { [d.as_slice(), b"/"].concat() };
            *w == [start, name.clone()].concat()
        });
        if !allowed {
            return stop("VERB_DIRECTORY", 0);
        }
    }
    let Some(mut node) = node_at(table, &[name]) else { return stop("UNKNOWN_VERB", 0) };

    // 4.2
    let mut reading =
        Reading { nodes: vec![(0, node.clone())], options: vec![], arguments: vec![] };
    let mut on_this_node: Vec<Text> = vec![];
    let mut ended = false;
    let mut ops: Vec<(usize, Text)> = vec![];
    let mut i = 1;
    while i < t.len() {
        let w = &t[i];
        let late = !ops.is_empty() && node.flags & INTERLEAVE == 0;
        if !ended && w == b"--" {
            if late {
                return stop("OPTION_AFTER_OPERAND", i);
            }
            if node.kind == GROUP || node.flags & DASHDASH == 0 {
                return stop("DASHDASH_REFUSED", i);
            }
            ended = true;
            i += 1;
        } else if !ended && w.len() >= 2 && w[0] == b'-' {
            if late {
                return stop("OPTION_AFTER_OPERAND", i);
            }
            i = option(node, t, i, &mut on_this_node, &mut reading)?;
        } else if node.kind == GROUP {
            let mut path = node.path.clone();
            path.push(w.clone());
            match node_at(table, &path) {
                None => return stop("UNKNOWN_SUBCOMMAND", i),
                Some(next) => node = next,
            }
            on_this_node.clear();
            reading.nodes.push((i, node.clone()));
            i += 1;
        } else {
            ops.push((i, w.clone()));
            i += 1;
        }
    }
    if node.kind == GROUP {
        return stop("MISSING_SUBCOMMAND", NOWHERE);
    }

    // 4.4
    let k = ops.len() as i64;
    let s = reading.options.iter().any(|(_, o)| o.flags & FILLS_FIRST != 0) as i64;
    if k + s < node.min as i64 {
        return stop("TOO_FEW_OPERANDS", NOWHERE);
    }
    if k + s > node.max as i64 {
        return stop("TOO_MANY_OPERANDS", ops[(node.max as i64 - s) as usize].0);
    }
    for (x, (word, v)) in ops.into_iter().enumerate() {
        let slot = &node.slots[std::cmp::min(x + s as usize, node.slots.len() - 1)];
        if !fits(&v, slot, node) {
            return stop("BAD_ARGUMENT", word);
        }
        reading.arguments.push((word, 0, v, slot.clone()));
    }
    reading.arguments.sort_by(|a, b| a.0.cmp(&b.0));

    // 4.5
    let count: usize = reading.arguments.iter().map(|argument| candidates(argument).len()).sum();
    if count > 64 {
        return stop("CANDIDATE_LIMIT", NOWHERE);
    }
    Ok(reading)
}

fn option(
    node: &Node,
    t: &[Text],
    i: usize,
    on_this_node: &mut Vec<Text>,
    reading: &mut Reading,
) -> Result<usize, Stop> {
    let w = &t[i];
    let mut find = |name: &[u8], detail: u8| {
        let Some(o) = node.options.iter().find(|o| o.name == name) else {
            return Err(("UNKNOWN_OPTION", detail, i));
        };
        if on_this_node.contains(&o.name) && o.flags & REPEATABLE == 0 {
            return stop("REPEATED_OPTION", i);
        }
        if !on_this_node.contains(&o.name) {
            on_this_node.push(o.name.clone());
        }
        reading.options.push((i, o.clone()));
        Ok(o)
    };
    let o;
    // Where the attached value starts.
    let mut attached = None;
    if w.starts_with(b"--") || node.flags & WORD_STYLE != 0 {
        let equals = find_byte(w, b'=');
        o = find(&w[..equals.unwrap_or(w.len())], 0)?;
        if let Some(at) = equals {
            match o.mode {
                NONE => return stop("UNEXPECTED_VALUE", i),
                SEPARATE => return stop("VALUE_FORM", i),
                _ => attached = Some(at + 1),
            }
        }
    } else {
        let mut j = 1;
        loop {
            if j == w.len() {
                return Ok(i + 1);
            }
            let found = find(&[b'-', w[j]], w[j])?;
            if found.mode != NONE {
                o = found;
                break;
            }
            j += 1;
        }
        let rest = &w[j + 1..];
        if !rest.is_empty() {
            if o.mode == SEPARATE || rest[0] == b'=' {
                return stop("VALUE_FORM", i);
            }
            attached = Some(j + 1);
        }
    }
    let (word, b, next) = match attached {
        Some(b) => (i, b, i + 1),
        None => match o.mode {
            NONE | OPTIONAL => return Ok(i + 1),
            ATTACHED => return stop("MISSING_VALUE", i),
            _ if i + 1 == t.len() => return stop("MISSING_VALUE", i),
            _ if t[i + 1].len() >= 2 && t[i + 1][0] == b'-' => {
                return stop("OPTION_LIKE_VALUE", i + 1);
            }
            _ => (i + 1, 0, i + 2),
        },
    };
    let v = t[word][b..].to_vec();
    if !fits(&v, &o.arg, node) {
        return stop("BAD_ARGUMENT", word);
    }
    reading.arguments.push((word, b, v, o.arg.clone()));
    Ok(next)
}

fn find_byte(string: &[u8], byte: u8) -> Option<usize> {
    find(string, &[byte])
}

/// The offsets of section 4.5.
pub fn candidates((_, b, v, arg): &Argument) -> Vec<usize> {
    let mut offsets = vec![];
    if arg.kind == PATH && v != b"-" {
        offsets.push(*b);
    }
    for i in 0..v.len() {
        if arg.seps.contains(&v[i]) && i + 1 < v.len() {
            offsets.push(b + i + 1);
        }
    }
    offsets
}

// ---- 5 ----

pub fn entry(table: &Table, stage: &[Text], pos: usize) -> Entry {
    match read(table, stage) {
        Ok(reading) => checks(&reading, pos),
        Err((code, detail, word)) => {
            Entry { class: 4, code, detail, word: word as u16, paths: vec![] }
        }
    }
}

pub fn recurses(reading: &Reading) -> bool {
    reading.nodes.iter().any(|(_, n)| n.flags & NODE_RECURSES != 0)
        || reading.options.iter().any(|(_, o)| o.flags & RECURSES != 0)
}

pub fn sends(reading: &Reading) -> bool {
    reading.nodes.iter().any(|(_, n)| n.flags & NODE_SENDS != 0)
        || reading.options.iter().any(|(_, o)| o.flags & SENDS != 0)
}

pub fn targets(reading: &Reading) -> Vec<&Argument> {
    let target = |a: &&Argument| a.3.flags & TARGET != 0 && a.2 != b"-";
    reading.arguments.iter().filter(target).collect()
}

pub fn checks(reading: &Reading, pos: usize) -> Entry {
    let uses = |flag: u8| reading.options.iter().any(|(_, o)| o.flags & flag != 0);
    let refuse = |code, word: usize| Entry {
        class: 3,
        code,
        detail: 0,
        word: word as u16,
        paths: vec![],
    };
    let mut effects: Vec<(usize, u8)> = vec![];
    effects.extend(reading.nodes.iter().map(|(word, node)| (*word, node.effect)));
    effects.extend(reading.options.iter().map(|(word, option)| (*word, option.effect)));
    effects.sort();
    if let Some((word, _)) = effects.iter().find(|(_, effect)| *effect == 3) {
        return refuse("FORBIDDEN_EFFECT", *word);
    }
    if reading.nodes.iter().any(|(_, n)| n.flags & NEEDS_SELECTOR != 0) && !uses(SELECTOR) {
        return refuse("SELECTOR_MISSING", NOWHERE);
    }
    if pos > 0 && sends(reading) {
        return refuse("SENDS_AFTER_PIPE", NOWHERE);
    }
    let targets = targets(reading);
    if recurses(reading) {
        let leaf = &reading.nodes.last().unwrap().1;
        if targets.is_empty() && leaf.flags & PIPE_STDIN != 0 && pos > 0 {
            // passes
        } else if uses(FOLLOWS) {
            return refuse("FOLLOWS_LINKS", NOWHERE);
        } else if targets.is_empty() {
            return refuse("NO_TARGET", NOWHERE);
        }
    }
    let mut paths = vec![];
    for argument in &reading.arguments {
        for (nth, offset) in candidates(argument).into_iter().enumerate() {
            let marked = nth == 0 && recurses(reading) && targets.contains(&argument);
            paths.push((argument.0 as u16, offset as u16, marked as u8));
        }
    }
    let class = effects.iter().map(|(_, effect)| *effect).max().unwrap();
    Entry { class, code: "UNDERSTOOD", detail: 0, word: NO_WORD, paths }
}
