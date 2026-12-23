//! Core of the filter: a pure function from one frame body to one response
//! body (section 7.1). No I/O, no allocation, no recursion.
#![forbid(unsafe_code)]

mod agg;
mod lex;
mod lower;
mod path;
mod text;

#[cfg(any(kani, test))]
mod defs;
#[cfg(any(kani, test))]
mod examples;
#[cfg(any(kani, test))]
mod lower_table;
#[cfg(any(kani, test))]
mod model;
#[cfg(kani)]
mod proofs_base;
#[cfg(kani)]
mod proofs_l3;
#[cfg(kani)]
mod proofs_l4;
#[cfg(test)]
mod tests;

pub const MAX_BODY: usize = 65_536;
pub const MAX_PATH: usize = 4_096;
pub const MAX_GLOB: usize = 256;
pub const MAX_GLOBS: usize = 256;
pub const MAX_SAFE: usize = 32;
pub const MAX_COMMAND: usize = 24_576;
pub const MAX_SEGMENTS: usize = 64;
pub const MAX_TOKENS: usize = 512;
pub const MAX_CLASSES: usize = 64;

pub const OK: u8 = 0x00;
pub const MALFORMED: u8 = 0x01;
pub const UNKNOWN_OPCODE: u8 = 0x02;
pub const LIMIT_EXCEEDED: u8 = 0x03;
pub const BAD_POLICY: u8 = 0x04;
pub const CLASS_COUNT_MISMATCH: u8 = 0x05;

/// Working memory for opcode `0x01`: the folded keys of the canonical and of
/// the raw path (`MAX_PATH` units each) and one automaton row for each
/// (`MAX_PATH + 1` positions each). Contents on entry do not matter.
pub struct Scratch<'a> {
    pub canonical_key: &'a mut [u16],
    pub raw_key: &'a mut [u16],
    pub canonical_row: &'a mut [bool],
    pub raw_row: &'a mut [bool],
}

/// Answers one frame body. Writes the response body to `out` and returns its
/// length. `out` holds `MAX_BODY` bytes, which no response can exceed.
pub fn respond(body: &[u8], scratch: &mut Scratch, out: &mut [u8]) -> usize {
    if body.is_empty() {
        out[0] = UNKNOWN_OPCODE; // the wrapper never passes an empty body
        return 1;
    }
    let result = match body[0] {
        0x01 => evaluate_path_policy(body, scratch, out),
        0x02 => lex_command(body, out),
        0x03 => aggregate_pipeline_verdict(body, out),
        _ => Err(UNKNOWN_OPCODE),
    };
    match result {
        Ok(len) => {
            out[0] = OK;
            len
        }
        Err(status) => {
            out[0] = status;
            1
        }
    }
}

/// The big-endian `u16` at `at`, if the body is long enough.
fn read16(body: &[u8], at: usize) -> Result<usize, u8> {
    if body.len() >= 2 && at <= body.len() - 2 {
        Ok(u16::from_be_bytes([body[at], body[at + 1]]) as usize)
    } else {
        Err(MALFORMED)
    }
}

/// End of the `bytes` item whose length field is at `at`.
fn item_end(body: &[u8], at: usize) -> Result<usize, u8> {
    let end = at + 2 + read16(body, at)?;
    if end <= body.len() {
        Ok(end)
    } else {
        Err(MALFORMED)
    }
}

fn evaluate_path_policy(body: &[u8], scratch: &mut Scratch, out: &mut [u8]) -> Result<usize, u8> {
    let end = item_end(body, 1)?;
    if body.len() - end < 12 {
        return Err(MALFORMED); // six list counts do not fit
    }
    let path = &body[3..end];
    let (mut refusal, mut raw_units, mut canonical_units, mut len) = (0, 0, 0, 0);
    if path.len() > MAX_PATH || path.is_empty() || path[0] != b'/' {
        refusal = 0x01; // an overlong path is reported below
    } else {
        let raw = text::fold(path, scratch.raw_key);
        if !raw.valid {
            refusal = 0x02;
        } else if raw.wild {
            refusal = 0x03;
        } else if let Some(n) = path::canonicalize(path, &mut out[4..]) {
            len = n;
            raw_units = raw.n;
            canonical_units = text::fold(&out[4..4 + n], scratch.canonical_key).n;
        } else {
            refusal = 0x04;
        }
    }
    // The policy is checked even when the path is refused.
    let hits = path::scan(
        &body[end..],
        &mut path::Subject::new(scratch.canonical_key, scratch.canonical_row, canonical_units),
        &mut path::Subject::new(scratch.raw_key, scratch.raw_row, raw_units),
    );
    if hits.malformed {
        return Err(MALFORMED);
    }
    if hits.over || path.len() > MAX_PATH {
        return Err(LIMIT_EXCEEDED);
    }
    if hits.bad {
        return Err(BAD_POLICY);
    }
    out[1] = if refusal != 0 { refusal } else { hits.verdict() };
    out[2] = (len >> 8) as u8;
    out[3] = len as u8;
    Ok(4 + len)
}

fn lex_command(body: &[u8], out: &mut [u8]) -> Result<usize, u8> {
    let end = item_end(body, 1)?;
    if end != body.len() {
        return Err(MALFORMED);
    }
    if end - 3 > MAX_COMMAND {
        return Err(LIMIT_EXCEEDED);
    }
    let r = lex::lex(&body[3..end], out, 5);
    if r.segments as usize > MAX_SEGMENTS || r.tokens as usize > MAX_TOKENS {
        return Err(LIMIT_EXCEEDED);
    }
    out[1] = r.code;
    out[2] = r.detail;
    if r.code != 0 {
        return Ok(3);
    }
    out[3] = (r.segments >> 8) as u8;
    out[4] = r.segments as u8;
    Ok(r.end as usize)
}

fn aggregate_pipeline_verdict(body: &[u8], out: &mut [u8]) -> Result<usize, u8> {
    let end = item_end(body, 1)?;
    if end >= body.len() || body[end] > 1 {
        return Err(MALFORMED);
    }
    let raw_secret_hit = body[end] == 1;
    let count = read16(body, end + 1)?;
    let classes = &body[end + 3..];
    let mut in_range = true;
    let mut k = 0;
    while k < classes.len() {
        in_range &= classes[k] <= 0x05;
        k += 1;
    }
    if classes.len() != count || !in_range {
        return Err(MALFORMED);
    }
    if end - 3 > MAX_COMMAND || count > MAX_CLASSES {
        return Err(LIMIT_EXCEEDED);
    }
    let command = &body[3..end];
    let deny = |kind| agg::Verdict { decision: agg::DENY, tier: agg::TIER_UNKNOWN, kind, decisive: agg::NONE };
    let (valid, blank) = text::inspect(command);
    let (verdict, cause, code) = if !valid {
        (deny(agg::KIND_CLASSIFICATION), 0x01, 0)
    } else if blank {
        (deny(agg::KIND_CLASSIFICATION), 0x02, 0)
    } else {
        // `out` only serves as working memory for the lexer here.
        let r = lex::lex(command, out, 5);
        if r.code != 0 {
            let secret = raw_secret_hit || r.code == lex::PATH_EXPANSION;
            let kind = if secret { agg::KIND_SECRET_PATH } else { agg::KIND_CLASSIFICATION };
            (deny(kind), 0x03, r.code)
        } else if r.segments == 0 {
            (deny(agg::KIND_CLASSIFICATION), 0x04, 0)
        } else if r.segments as usize > MAX_SEGMENTS || r.tokens as usize > MAX_TOKENS {
            return Err(LIMIT_EXCEEDED);
        } else if r.segments as usize != count {
            return Err(CLASS_COUNT_MISMATCH);
        } else {
            (agg::aggregate(classes), 0x00, 0)
        }
    };
    out[1] = verdict.decision;
    out[2] = verdict.tier;
    out[3] = verdict.kind;
    out[4] = cause;
    out[5] = code;
    out[6] = (verdict.decisive >> 8) as u8;
    out[7] = verdict.decisive as u8;
    Ok(8)
}
