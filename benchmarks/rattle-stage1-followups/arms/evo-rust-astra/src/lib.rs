#![forbid(unsafe_code)]

mod command;
mod path;

const MALFORMED: u8 = 1;
const UNKNOWN_OPCODE: u8 = 2;
const LIMIT: u8 = 3;
const BAD_POLICY: u8 = 4;
const MISMATCH: u8 = 5;
type Response = Result<Vec<u8>, u8>;

struct Reader<'a>(&'a [u8]);

impl<'a> Reader<'a> {
    fn take(&mut self, n: usize) -> Result<&'a [u8], u8> {
        let (bytes, rest) = self.0.split_at_checked(n).ok_or(MALFORMED)?;
        self.0 = rest;
        Ok(bytes)
    }

    fn byte(&mut self) -> Result<u8, u8> {
        Ok(self.take(1)?[0])
    }

    fn count(&mut self) -> Result<usize, u8> {
        let b = self.take(2)?;
        Ok(u16::from_be_bytes([b[0], b[1]]) as usize)
    }

    fn bytes(&mut self) -> Result<&'a [u8], u8> {
        let n = self.count()?;
        self.take(n)
    }

    fn finish(self) -> Result<(), u8> {
        if self.0.is_empty() {
            Ok(())
        } else {
            Err(MALFORMED)
        }
    }
}

fn put(out: &mut Vec<u8>, bytes: &[u8]) {
    out.extend_from_slice(&(bytes.len() as u16).to_be_bytes());
    out.extend_from_slice(bytes);
}

/// One complete frame body in, one response body out. No stream state.
pub fn filter(body: &[u8]) -> Vec<u8> {
    decode(Reader(body)).unwrap_or_else(|status| vec![status])
}

fn decode(mut r: Reader<'_>) -> Response {
    let op = r.byte()?;
    if !(1..=3).contains(&op) {
        return Err(UNKNOWN_OPCODE);
    }
    let input = r.bytes()?;
    if op == 1 {
        // Retain only entries within the caps, but walk all length fields
        // before returning LIMIT. Even an unused rule must validate.
        let mut rules: [Vec<&[u8]>; 6] = Default::default();
        let mut over = input.len() > 4096;
        let mut globs = 0;
        for (i, list) in rules.iter_mut().enumerate() {
            let n = r.count()?;
            if i == 1 {
                over |= n > 32;
            } else {
                globs += n;
                over |= globs > 256;
            }
            for _ in 0..n {
                let item = r.bytes()?;
                over |= item.len() > 256;
                if !over {
                    list.push(item);
                }
            }
        }
        r.finish()?;
        if over {
            return Err(LIMIT);
        }
        return path::evaluate(input, rules);
    }
    let (raw, classes) = if op == 3 {
        let raw = r.byte()?;
        let classes = r.bytes()?;
        if raw > 1 || classes.iter().any(|&v| v > 5) {
            return Err(MALFORMED);
        }
        (raw == 1, classes)
    } else {
        (false, &[][..])
    };
    r.finish()?;
    if input.len() > 24576 || classes.len() > 64 {
        return Err(LIMIT);
    }
    if op == 2 {
        command::tokens(input)
    } else {
        command::aggregate(input, raw, classes)
    }
}
