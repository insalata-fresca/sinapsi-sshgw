use super::{put, Response, LIMIT, MISMATCH};

type Segment = Vec<Vec<u8>>;
type LexError = (u8, u8);
const EXPANSION: u8 = 11;
const LEX_CONTROL_CHAR: u8 = 0x0c;

fn redirect(c: &[u8], start: usize, allow_fd: bool) -> Option<usize> {
    let mut i = start + 1;
    if c.get(i) == Some(&b'&') {
        if !allow_fd {
            return None;
        }
        i += 1;
        let digits = i;
        while c.get(i).is_some_and(u8::is_ascii_digit) {
            i += 1;
        }
        if digits == i {
            return None;
        }
    } else {
        if c.get(i) == Some(&b'>') {
            i += 1;
        }
        while matches!(c.get(i), Some(b' ' | b'\t')) {
            i += 1;
        }
        if !c.get(i..)?.starts_with(b"/dev/null") {
            return None;
        }
        i += b"/dev/null".len();
    }
    matches!(c.get(i), None | Some(b' ' | b'\t' | b'|')).then_some(i)
}

#[derive(Default)]
struct Word {
    bytes: Vec<u8>,
    quoted: bool,
}

impl Word {
    fn active(&self) -> bool {
        self.quoted || !self.bytes.is_empty()
    }

    fn end(&mut self, segment: &mut Segment) {
        if self.active() {
            segment.push(std::mem::take(&mut self.bytes));
            self.quoted = false;
        }
    }
}

fn lex(c: &[u8]) -> Result<Vec<Segment>, LexError> {
    let mut stages = Vec::new();
    let mut segment = Vec::new();
    let mut word = Word::default();
    let mut quote = None;
    let mut expansion = false;
    let mut i = 0;
    while i < c.len() {
        let b = c[i];
        // Check only the current byte so earlier syntax errors keep precedence.
        if matches!(b, 0x00..=0x08 | 0x0b..=0x0c | 0x0e..=0x1f | 0x7f) {
            return Err((LEX_CONTROL_CHAR, b));
        }
        if let Some(q) = quote {
            if q == b'"' && b == b'\\' {
                match c.get(i + 1) {
                    Some(b'"') => return Err((1, 0)),
                    Some(b'\\') => i += 1,
                    _ => (),
                }
            }
            if b == q {
                quote = None;
            } else if q == b'"' && matches!(b, b'$' | b'\x60') {
                return Err((2, b));
            } else {
                word.bytes.push(b);
            }
            i += 1;
            continue;
        }
        match b {
            b'\'' | b'"' => {
                quote = Some(b);
                word.quoted = true;
            }
            b' ' | b'\t' => word.end(&mut segment),
            b'&' => {
                if c.get(i + 1) != Some(&b'>') {
                    return Err((3, 0));
                }
                i = redirect(c, i + 1, false).ok_or((3, 0))?;
                word.end(&mut segment);
                continue;
            }
            b';' => return Err((4, 0)),
            b'|' => {
                word.end(&mut segment);
                if segment.is_empty() {
                    return Err((5, 0));
                }
                stages.push(std::mem::take(&mut segment));
            }
            b'>' => {
                if word.quoted || !word.bytes.iter().all(u8::is_ascii_digit) {
                    return Err((6, 0));
                }
                i = redirect(c, i, true).ok_or((6, 0))?;
                word.bytes.clear();
                continue;
            }
            b'#' if !word.active() => return Err((7, 0)),
            b'<' | b'(' | b')' | b'{' | b'}' | b'\x60' | b'$' | b'\\' | b'\n' | b'\r' => {
                return Err((8, b))
            }
            _ => {
                if matches!(b, b'*' | b'?' | b'[')
                    || (b == b'~' && (!word.active() || c[i - 1] == b'='))
                {
                    expansion = true;
                }
                word.bytes.push(b);
            }
        }
        i += 1;
    }
    if quote.is_some() {
        return Err((9, 0));
    }
    word.end(&mut segment);
    if !segment.is_empty() {
        stages.push(segment);
    } else if !stages.is_empty() {
        return Err((10, 0));
    }
    if expansion {
        return Err((EXPANSION, 0));
    }
    Ok(stages)
}

fn limits(stages: &[Segment]) -> Result<(), u8> {
    if stages.len() > 64 || stages.iter().map(Vec::len).sum::<usize>() > 512 {
        Err(LIMIT)
    } else {
        Ok(())
    }
}

pub(super) fn tokens(c: &[u8]) -> Response {
    let stages = match lex(c) {
        Err((code, detail)) => return Ok(vec![0, code, detail]),
        Ok(stages) => stages,
    };
    limits(&stages)?;
    let mut out = vec![0, 0, 0];
    out.extend_from_slice(&(stages.len() as u16).to_be_bytes());
    for stage in stages {
        out.extend_from_slice(&(stage.len() as u16).to_be_bytes());
        for token in stage {
            put(&mut out, &token);
        }
    }
    Ok(out)
}

fn blank(c: char) -> bool {
    matches!(c as u32, 9..=13 | 32 | 0x85 | 0xa0 | 0x1680 | 0x2000..=0x200a |
        0x2028 | 0x2029 | 0x202f | 0x205f | 0x3000)
}

pub(super) fn aggregate(c: &[u8], raw: bool, classes: &[u8]) -> Response {
    let reject = |cause, code| {
        let kind = if raw || code == EXPANSION { 1 } else { 2 };
        Ok(vec![0, 0, 3, kind, cause, code, 255, 255])
    };
    match std::str::from_utf8(c) {
        Err(_) => return reject(1, 0),
        Ok(s) if s.chars().all(blank) => return reject(2, 0),
        _ => (),
    }
    let stages = match lex(c) {
        Err((code, _)) => return reject(3, code),
        Ok(v) if v.is_empty() => return reject(4, 0),
        Ok(v) => v,
    };
    limits(&stages)?;
    if stages.len() != classes.len() {
        return Err(MISMATCH);
    }
    let (mut decision, mut tier, mut kind, mut decisive) = (2, 0, 0, u16::MAX);
    for (k, &class) in classes.iter().enumerate() {
        match class {
            5 => {
                decision = 0;
                tier = 3;
                kind = 1;
                decisive = k as u16;
                break;
            }
            3 | 4 if decision != 0 => {
                decision = 0;
                tier = 3;
                kind = 2;
                decisive = k as u16;
            }
            1 | 2 if decision != 0 => {
                decision = 1;
                tier = tier.max(class);
                decisive = k as u16;
            }
            _ => (),
        }
    }
    // Only the first SECRET sets kind to SECRET_PATH. A raw hit alone
    // must discard any approval or classification index.
    if raw && kind != 1 {
        return reject(0, 0);
    }
    let [hi, lo] = decisive.to_be_bytes();
    Ok(vec![0, decision, tier, kind, 0, 0, hi, lo])
}
