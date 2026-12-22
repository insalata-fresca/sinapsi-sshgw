use crate::lexer::{lex_command, total_tokens, LexCode};
use crate::path_policy::{evaluate_path_policy, validate_policy, RawPolicy};
use crate::verdict::{aggregate_pipeline_verdict, AggregateOutcome, SegmentClass};

// Opcodes (Section 7.4 - 7.6)
pub const OP_EVALUATE_PATH_POLICY: u8 = 0x01;
pub const OP_LEX_COMMAND: u8 = 0x02;
pub const OP_AGGREGATE_PIPELINE_VERDICT: u8 = 0x03;

// Status codes (Section 7.2)
pub const STATUS_OK: u8 = 0x00;
pub const STATUS_MALFORMED: u8 = 0x01;
pub const STATUS_UNKNOWN_OPCODE: u8 = 0x02;
pub const STATUS_LIMIT_EXCEEDED: u8 = 0x03;
pub const STATUS_BAD_POLICY: u8 = 0x04;
pub const STATUS_CLASS_COUNT_MISMATCH: u8 = 0x05;

// Caps (Section 7.3)
pub const MAX_FRAME_BODY: usize = 65_536;
pub const MAX_PATH_BYTES: usize = 4_096;
pub const MAX_GLOB_BYTES: usize = 256;
pub const MAX_TOTAL_GLOBS: usize = 256;
pub const MAX_SAFE_ENTRIES: usize = 32;
pub const MAX_SAFE_BYTES: usize = 256;
pub const MAX_COMMAND_BYTES: usize = 24_576;
pub const MAX_SEGMENTS: usize = 64;
pub const MAX_TOKENS: usize = 512;
pub const MAX_CLASSES: usize = 64;

struct Cursor<'a> {
    buf: &'a [u8],
    pos: usize,
}

impl<'a> Cursor<'a> {
    fn new(buf: &'a [u8]) -> Self {
        Self { buf, pos: 0 }
    }

    fn remaining(&self) -> usize {
        self.buf.len().saturating_sub(self.pos)
    }

    fn read_u8(&mut self) -> Result<u8, ()> {
        if self.remaining() < 1 {
            return Err(());
        }
        let b = self.buf[self.pos];
        self.pos += 1;
        Ok(b)
    }

    fn read_u16(&mut self) -> Result<u16, ()> {
        if self.remaining() < 2 {
            return Err(());
        }
        let val = u16::from_be_bytes([self.buf[self.pos], self.buf[self.pos + 1]]);
        self.pos += 2;
        Ok(val)
    }

    fn read_bytes(&mut self) -> Result<&'a [u8], ()> {
        let len = self.read_u16()? as usize;
        if self.remaining() < len {
            return Err(());
        }
        let slice = &self.buf[self.pos..self.pos + len];
        self.pos += len;
        Ok(slice)
    }

    fn read_bytes_list(&mut self) -> Result<Vec<&'a [u8]>, ()> {
        let count = self.read_u16()? as usize;
        // Each item needs at least 2 bytes for its length prefix; prevent bogus preallocation.
        if self.remaining() < count.saturating_mul(2) {
            return Err(());
        }
        let mut items = Vec::with_capacity(count);
        for _ in 0..count {
            items.push(self.read_bytes()?);
        }
        Ok(items)
    }

    fn read_u8_list(&mut self) -> Result<&'a [u8], ()> {
        let count = self.read_u16()? as usize;
        if self.remaining() < count {
            return Err(());
        }
        let slice = &self.buf[self.pos..self.pos + count];
        self.pos += count;
        Ok(slice)
    }

    fn ensure_eof(&self) -> Result<(), ()> {
        if self.pos == self.buf.len() {
            Ok(())
        } else {
            Err(())
        }
    }
}

fn push_u16(out: &mut Vec<u8>, v: u16) {
    out.extend_from_slice(&v.to_be_bytes());
}

fn push_bytes(out: &mut Vec<u8>, data: &[u8]) {
    push_u16(out, data.len() as u16);
    out.extend_from_slice(data);
}

fn handle_evaluate_path_policy(payload: &[u8]) -> Vec<u8> {
    // Precedence 2: MALFORMED (structural validation of entire payload).
    let mut cur = Cursor::new(payload);
    let Ok(path) = cur.read_bytes() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(protected) = cur.read_bytes_list() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(safe) = cur.read_bytes_list() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(global_deny) = cur.read_bytes_list() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(global_allow_override) = cur.read_bytes_list() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(allow) = cur.read_bytes_list() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(deny) = cur.read_bytes_list() else {
        return vec![STATUS_MALFORMED];
    };
    if cur.ensure_eof().is_err() {
        return vec![STATUS_MALFORMED];
    }

    // Precedence 3: LIMIT_EXCEEDED on input caps.
    if path.len() > MAX_PATH_BYTES {
        return vec![STATUS_LIMIT_EXCEEDED];
    }
    let total_globs = protected
        .len()
        .saturating_add(global_deny.len())
        .saturating_add(global_allow_override.len())
        .saturating_add(allow.len())
        .saturating_add(deny.len());
    if total_globs > MAX_TOTAL_GLOBS {
        return vec![STATUS_LIMIT_EXCEEDED];
    }
    if safe.len() > MAX_SAFE_ENTRIES {
        return vec![STATUS_LIMIT_EXCEEDED];
    }
    for list in [&protected, &global_deny, &global_allow_override, &allow, &deny] {
        if list.iter().any(|g| g.len() > MAX_GLOB_BYTES) {
            return vec![STATUS_LIMIT_EXCEEDED];
        }
    }
    if safe.iter().any(|s| s.len() > MAX_SAFE_BYTES) {
        return vec![STATUS_LIMIT_EXCEEDED];
    }

    // Precedence 4: BAD_POLICY.
    let raw_policy = RawPolicy {
        protected,
        safe,
        global_deny,
        global_allow_override,
        allow,
        deny,
    };
    let Ok(policy) = validate_policy(&raw_policy) else {
        return vec![STATUS_BAD_POLICY];
    };

    // Precedence 5: Evaluation.
    let (verdict, canonical) = evaluate_path_policy(path, &policy);
    let mut out = Vec::with_capacity(4 + canonical.len());
    out.push(STATUS_OK);
    out.push(verdict as u8);
    push_bytes(&mut out, &canonical);
    out
}

fn handle_lex_command(payload: &[u8]) -> Vec<u8> {
    // Precedence 2: MALFORMED.
    let mut cur = Cursor::new(payload);
    let Ok(command) = cur.read_bytes() else {
        return vec![STATUS_MALFORMED];
    };
    if cur.ensure_eof().is_err() {
        return vec![STATUS_MALFORMED];
    }

    // Precedence 3: LIMIT_EXCEEDED on input caps.
    if command.len() > MAX_COMMAND_BYTES {
        return vec![STATUS_LIMIT_EXCEEDED];
    }

    // Precedence 5: Evaluation (output caps checked only after a successful lex).
    match lex_command(command) {
        Err(err) => vec![STATUS_OK, err.code as u8, err.detail],
        Ok(segs) => {
            if segs.len() > MAX_SEGMENTS || total_tokens(&segs) > MAX_TOKENS {
                return vec![STATUS_LIMIT_EXCEEDED];
            }
            let mut out = Vec::with_capacity(5 + command.len());
            out.push(STATUS_OK);
            out.push(LexCode::Lexed as u8);
            out.push(0x00);
            push_u16(&mut out, segs.len() as u16);
            for seg in &segs {
                push_u16(&mut out, seg.len() as u16);
                for tok in seg {
                    push_bytes(&mut out, tok);
                }
            }
            out
        }
    }
}

fn handle_aggregate_pipeline_verdict(payload: &[u8]) -> Vec<u8> {
    // Precedence 2: MALFORMED (structural + enum validation of entire payload).
    let mut cur = Cursor::new(payload);
    let Ok(command) = cur.read_bytes() else {
        return vec![STATUS_MALFORMED];
    };
    let Ok(raw_secret_hit_byte) = cur.read_u8() else {
        return vec![STATUS_MALFORMED];
    };
    if raw_secret_hit_byte > 1 {
        return vec![STATUS_MALFORMED];
    }
    let Ok(raw_classes) = cur.read_u8_list() else {
        return vec![STATUS_MALFORMED];
    };
    if cur.ensure_eof().is_err() {
        return vec![STATUS_MALFORMED];
    }

    let mut classes = Vec::with_capacity(raw_classes.len());
    for &b in raw_classes {
        let Some(cls) = SegmentClass::from_u8(b) else {
            return vec![STATUS_MALFORMED];
        };
        classes.push(cls);
    }

    // Precedence 3: LIMIT_EXCEEDED on input caps.
    if command.len() > MAX_COMMAND_BYTES || classes.len() > MAX_CLASSES {
        return vec![STATUS_LIMIT_EXCEEDED];
    }

    // Precedence 5: Evaluation.
    match aggregate_pipeline_verdict(command, raw_secret_hit_byte == 1, &classes) {
        AggregateOutcome::LimitExceeded => vec![STATUS_LIMIT_EXCEEDED],
        AggregateOutcome::ClassCountMismatch => vec![STATUS_CLASS_COUNT_MISMATCH],
        AggregateOutcome::Verdict(v) => {
            let mut out = Vec::with_capacity(8);
            out.push(STATUS_OK);
            out.push(v.decision as u8);
            out.push(v.tier as u8);
            out.push(v.deny_kind as u8);
            out.push(v.cause as u8);
            out.push(v.lex_code);
            push_u16(&mut out, v.decisive);
            out
        }
    }
}

/// Core pure function (Section 7.1): maps one frame body to one response body.
/// Performs no I/O, never panics, and obeys all precedence rules of Section 7.2.
pub fn process_frame(body: &[u8]) -> Vec<u8> {
    if body.is_empty() {
        return vec![STATUS_MALFORMED];
    }
    let opcode = body[0];
    let payload = &body[1..];

    // Precedence 1: UNKNOWN_OPCODE (rest of body is ignored).
    match opcode {
        OP_EVALUATE_PATH_POLICY => handle_evaluate_path_policy(payload),
        OP_LEX_COMMAND => handle_lex_command(payload),
        OP_AGGREGATE_PIPELINE_VERDICT => handle_aggregate_pipeline_verdict(payload),
        _ => vec![STATUS_UNKNOWN_OPCODE],
    }
}
