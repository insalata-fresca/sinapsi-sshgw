//! The pure core: one request body in, one response body out (section 7).

use crate::aggregate::{aggregate, within_limits, Class, Rejection};
use crate::lex::lex;
use crate::path::{evaluate, is_valid_safe_entry, Policy};

pub const MAX_FRAME: usize = 65_536;
pub const MAX_PATH: usize = 4_096;
pub const MAX_GLOB: usize = 256;
pub const MAX_GLOBS: usize = 256;
pub const MAX_SAFE_ENTRIES: usize = 32;
pub const MAX_SAFE_ENTRY: usize = 256;
pub const MAX_COMMAND: usize = 24_576;
pub const MAX_CLASSES: usize = 64;

const OK: u8 = 0x00;
const NO_SEGMENT: u16 = 0xFFFF;

/// Non-`OK` statuses; their responses carry no payload.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum Status {
    Malformed = 0x01,
    UnknownOpcode = 0x02,
    LimitExceeded = 0x03,
    BadPolicy = 0x04,
    ClassCountMismatch = 0x05,
}

impl From<Rejection> for Status {
    fn from(r: Rejection) -> Status {
        match r {
            Rejection::LimitExceeded => Status::LimitExceeded,
            Rejection::ClassCountMismatch => Status::ClassCountMismatch,
        }
    }
}

/// Answers one frame body. Total: every byte string has a response.
pub fn respond(body: &[u8]) -> Vec<u8> {
    dispatch(body).unwrap_or_else(|status| vec![status as u8])
}

fn dispatch(body: &[u8]) -> Result<Vec<u8>, Status> {
    // The wrapper never passes an empty body: a frame length is at least 1.
    let (&opcode, payload) = body.split_first().ok_or(Status::Malformed)?;
    match opcode {
        0x01 => evaluate_path_policy(payload),
        0x02 => lex_command(payload),
        0x03 => aggregate_pipeline_verdict(payload),
        _ => Err(Status::UnknownOpcode),
    }
}

// Each handler keeps the precedence of section 7.2: decode the whole payload,
// then input caps, then policy validity, then evaluation.

fn evaluate_path_policy(payload: &[u8]) -> Result<Vec<u8>, Status> {
    let mut r = Reader(payload);
    let path = r.bytes()?;
    let protected = r.list()?;
    let safe = r.list()?;
    let global_deny = r.list()?;
    let global_allow_override = r.list()?;
    let allow = r.list()?;
    let deny = r.list()?;
    r.finish()?;

    let glob_lists = [&protected, &global_deny, &global_allow_override, &allow, &deny];
    let too_long = |list: &[&[u8]], cap| list.iter().any(|item| item.len() > cap);
    if path.len() > MAX_PATH
        || glob_lists.iter().map(|l| l.len()).sum::<usize>() > MAX_GLOBS
        || glob_lists.iter().any(|l| too_long(l, MAX_GLOB))
        || safe.len() > MAX_SAFE_ENTRIES
        || too_long(&safe, MAX_SAFE_ENTRY)
    {
        return Err(Status::LimitExceeded);
    }

    if !safe.iter().all(|entry| is_valid_safe_entry(entry)) {
        return Err(Status::BadPolicy);
    }
    let policy = Policy {
        protected: as_text(&protected)?,
        safe: as_text(&safe)?,
        global_deny: as_text(&global_deny)?,
        global_allow_override: as_text(&global_allow_override)?,
        allow: as_text(&allow)?,
        deny: as_text(&deny)?,
    };

    let (verdict, canonical) = evaluate(path, &policy);
    let mut out = vec![OK, verdict as u8];
    put_bytes(&mut out, canonical.as_bytes());
    Ok(out)
}

fn lex_command(payload: &[u8]) -> Result<Vec<u8>, Status> {
    let mut r = Reader(payload);
    let command = r.bytes()?;
    r.finish()?;
    if command.len() > MAX_COMMAND {
        return Err(Status::LimitExceeded);
    }

    let segs = match lex(command) {
        Ok(segs) => segs,
        Err(e) => return Ok(vec![OK, e.code(), e.detail()]),
    };
    if !within_limits(&segs) {
        return Err(Status::LimitExceeded);
    }
    let mut out = vec![OK, 0x00, 0x00];
    put_len(&mut out, segs.len());
    for seg in &segs {
        put_len(&mut out, seg.len());
        for token in seg {
            put_bytes(&mut out, token);
        }
    }
    Ok(out)
}

fn aggregate_pipeline_verdict(payload: &[u8]) -> Result<Vec<u8>, Status> {
    let mut r = Reader(payload);
    let command = r.bytes()?;
    let raw_secret_hit = match r.u8()? {
        0 => false,
        1 => true,
        _ => return Err(Status::Malformed),
    };
    let count = r.u16()?;
    let classes = r
        .take(count)?
        .iter()
        .map(|&b| Class::from_byte(b).ok_or(Status::Malformed))
        .collect::<Result<Vec<_>, _>>()?;
    r.finish()?;
    if command.len() > MAX_COMMAND || classes.len() > MAX_CLASSES {
        return Err(Status::LimitExceeded);
    }

    let v = aggregate(command, raw_secret_hit, &classes)?;
    let mut out = vec![
        OK,
        v.decision as u8,
        v.tier as u8,
        v.deny_kind as u8,
        v.cause as u8,
        v.lex_code,
    ];
    out.extend_from_slice(&v.decisive.unwrap_or(NO_SEGMENT).to_be_bytes());
    Ok(out)
}

fn as_text<'a>(list: &[&'a [u8]]) -> Result<Vec<&'a str>, Status> {
    list.iter().map(|b| std::str::from_utf8(b).map_err(|_| Status::BadPolicy)).collect()
}

/// Consumes a payload front to back; running short is `MALFORMED`.
struct Reader<'a>(&'a [u8]);

impl<'a> Reader<'a> {
    fn take(&mut self, n: usize) -> Result<&'a [u8], Status> {
        let (head, tail) = self.0.split_at_checked(n).ok_or(Status::Malformed)?;
        self.0 = tail;
        Ok(head)
    }

    fn u8(&mut self) -> Result<u8, Status> {
        Ok(self.take(1)?[0])
    }

    fn u16(&mut self) -> Result<usize, Status> {
        let b = self.take(2)?;
        Ok(usize::from(u16::from_be_bytes([b[0], b[1]])))
    }

    fn bytes(&mut self) -> Result<&'a [u8], Status> {
        let n = self.u16()?;
        self.take(n)
    }

    fn list(&mut self) -> Result<Vec<&'a [u8]>, Status> {
        let count = self.u16()?;
        (0..count).map(|_| self.bytes()).collect()
    }

    fn finish(self) -> Result<(), Status> {
        if self.0.is_empty() { Ok(()) } else { Err(Status::Malformed) }
    }
}

/// Lengths and counts written here are bounded by the input caps, all of
/// which are below 65,536.
fn put_len(out: &mut Vec<u8>, n: usize) {
    debug_assert!(n <= usize::from(u16::MAX));
    out.extend_from_slice(&(n as u16).to_be_bytes());
}

fn put_bytes(out: &mut Vec<u8>, b: &[u8]) {
    put_len(out, b.len());
    out.extend_from_slice(b);
}
