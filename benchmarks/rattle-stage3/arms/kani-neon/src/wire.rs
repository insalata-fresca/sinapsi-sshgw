use crate::aggregate::{aggregate_pipeline_verdict, AggregateResult, CLASS_SECRET};
use crate::lexer::{lex_command, LexOutcome, LEX_OK};
use crate::path_policy::{eval_path_policy, is_valid_safe_entry, Policy};
use crate::utf8::is_valid_utf8;

pub const OPCODE_EVAL_PATH: u8 = 0x01;
pub const OPCODE_LEX_COMMAND: u8 = 0x02;
pub const OPCODE_AGGREGATE: u8 = 0x03;

pub const STATUS_OK: u8 = 0x00;
pub const STATUS_MALFORMED: u8 = 0x01;
pub const STATUS_UNKNOWN_OPCODE: u8 = 0x02;
pub const STATUS_LIMIT_EXCEEDED: u8 = 0x03;
pub const STATUS_BAD_POLICY: u8 = 0x04;
pub const STATUS_CLASS_COUNT_MISMATCH: u8 = 0x05;

pub const MAX_FRAME_BODY: usize = 65_536;
pub const MAX_PATH_LEN: usize = 4_096;
pub const MAX_GLOB_LEN: usize = 256;
pub const MAX_GLOB_TOTAL: usize = 256;
pub const MAX_SAFE_COUNT: usize = 32;
pub const MAX_SAFE_LEN: usize = 256;
pub const MAX_CMD_LEN: usize = 24_576;
pub const MAX_CLASSES: usize = 64;

fn read_u8(buf: &[u8], pos: &mut usize) -> Option<u8> {
    if *pos >= buf.len() {
        return None;
    }
    let v = buf[*pos];
    *pos += 1;
    Some(v)
}

fn read_u16_be(buf: &[u8], pos: &mut usize) -> Option<u16> {
    if buf.len() - *pos < 2 {
        return None;
    }
    let v = u16::from_be_bytes([buf[*pos], buf[*pos + 1]]);
    *pos += 2;
    Some(v)
}

fn read_bytes<'a>(buf: &'a [u8], pos: &mut usize) -> Option<&'a [u8]> {
    let len = read_u16_be(buf, pos)? as usize;
    if buf.len() - *pos < len {
        return None;
    }
    let slice = &buf[*pos..*pos + len];
    *pos += len;
    Some(slice)
}

/// Structurally scan `list(bytes)` without allocating, returning `(count, max_item_len)`.
fn scan_bytes_list(buf: &[u8], pos: &mut usize) -> Option<(usize, usize)> {
    let count = read_u16_be(buf, pos)? as usize;
    if buf.len() - *pos < count.saturating_mul(2) {
        return None;
    }
    let mut max_len = 0usize;
    let mut i = 0usize;
    while i < count {
        let item = read_bytes(buf, pos)?;
        if item.len() > max_len {
            max_len = item.len();
        }
        i += 1;
    }
    Some((count, max_len))
}

/// Decode a previously validated `list(bytes)` of exact known `count` into a `Vec<&[u8]>`.
fn decode_bytes_list<'a>(buf: &'a [u8], pos: &mut usize, count: usize) -> Vec<&'a [u8]> {
    *pos += 2; // skip already-validated count
    let mut out = vec![&buf[0..0]; count];
    let mut i = 0usize;
    while i < count {
        let len = u16::from_be_bytes([buf[*pos], buf[*pos + 1]]) as usize;
        *pos += 2;
        out[i] = &buf[*pos..*pos + len];
        *pos += len;
        i += 1;
    }
    out
}

fn all_valid_utf8(list: &[&[u8]]) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        if !is_valid_utf8(list[i]) {
            return false;
        }
        i += 1;
    }
    true
}

fn all_valid_safe(list: &[&[u8]]) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        if !is_valid_safe_entry(list[i]) {
            return false;
        }
        i += 1;
    }
    true
}

fn handle_eval_path(payload: &[u8]) -> Vec<u8> {
    // Pass 1: full structural validation before cap checks (Section 7.2 precedence)
    let mut pos = 0usize;
    let path = match read_bytes(payload, &mut pos) {
        Some(p) => p,
        None => return vec![STATUS_MALFORMED],
    };
    let lists_start = pos;

    let (n_prot, max_prot) = match scan_bytes_list(payload, &mut pos) {
        Some(v) => v,
        None => return vec![STATUS_MALFORMED],
    };
    let (n_safe, max_safe) = match scan_bytes_list(payload, &mut pos) {
        Some(v) => v,
        None => return vec![STATUS_MALFORMED],
    };
    let (n_gdeny, max_gdeny) = match scan_bytes_list(payload, &mut pos) {
        Some(v) => v,
        None => return vec![STATUS_MALFORMED],
    };
    let (n_gover, max_gover) = match scan_bytes_list(payload, &mut pos) {
        Some(v) => v,
        None => return vec![STATUS_MALFORMED],
    };
    let (n_allow, max_allow) = match scan_bytes_list(payload, &mut pos) {
        Some(v) => v,
        None => return vec![STATUS_MALFORMED],
    };
    let (n_deny, max_deny) = match scan_bytes_list(payload, &mut pos) {
        Some(v) => v,
        None => return vec![STATUS_MALFORMED],
    };
    if pos != payload.len() {
        return vec![STATUS_MALFORMED];
    }

    // Input cap checks (Section 7.3)
    let total_globs = n_prot + n_gdeny + n_gover + n_allow + n_deny;
    if path.len() > MAX_PATH_LEN
        || total_globs > MAX_GLOB_TOTAL
        || max_prot > MAX_GLOB_LEN
        || max_gdeny > MAX_GLOB_LEN
        || max_gover > MAX_GLOB_LEN
        || max_allow > MAX_GLOB_LEN
        || max_deny > MAX_GLOB_LEN
        || n_safe > MAX_SAFE_COUNT
        || max_safe > MAX_SAFE_LEN
    {
        return vec![STATUS_LIMIT_EXCEEDED];
    }

    // Pass 2: materialize bounded slice lists
    let mut dpos = lists_start;
    let protected = decode_bytes_list(payload, &mut dpos, n_prot);
    let safe = decode_bytes_list(payload, &mut dpos, n_safe);
    let global_deny = decode_bytes_list(payload, &mut dpos, n_gdeny);
    let global_allow_override = decode_bytes_list(payload, &mut dpos, n_gover);
    let allow = decode_bytes_list(payload, &mut dpos, n_allow);
    let deny = decode_bytes_list(payload, &mut dpos, n_deny);

    // Policy validation (Section 5.1 & 7.2 step 4)
    if !all_valid_utf8(&protected)
        || !all_valid_safe(&safe)
        || !all_valid_utf8(&global_deny)
        || !all_valid_utf8(&global_allow_override)
        || !all_valid_utf8(&allow)
        || !all_valid_utf8(&deny)
    {
        return vec![STATUS_BAD_POLICY];
    }

    let policy = Policy {
        protected: &protected,
        safe: &safe,
        global_deny: &global_deny,
        global_allow_override: &global_allow_override,
        allow: &allow,
        deny: &deny,
    };
    let (verdict, canonical) = eval_path_policy(path, &policy);
    let c_len = canonical.len();
    let mut resp = vec![0u8; 4 + c_len];
    resp[0] = STATUS_OK;
    resp[1] = verdict;
    let len_be = (c_len as u16).to_be_bytes();
    resp[2] = len_be[0];
    resp[3] = len_be[1];
    let mut i = 0usize;
    while i < c_len {
        resp[4 + i] = canonical[i];
        i += 1;
    }
    resp
}

fn handle_lex_command(payload: &[u8]) -> Vec<u8> {
    let mut pos = 0usize;
    let cmd = match read_bytes(payload, &mut pos) {
        Some(c) => c,
        None => return vec![STATUS_MALFORMED],
    };
    if pos != payload.len() {
        return vec![STATUS_MALFORMED];
    }
    if cmd.len() > MAX_CMD_LEN {
        return vec![STATUS_LIMIT_EXCEEDED];
    }
    match lex_command(cmd) {
        LexOutcome::Error { code, detail } => vec![STATUS_OK, code, detail],
        LexOutcome::Lexed(out) => {
            if out.limit_exceeded {
                return vec![STATUS_LIMIT_EXCEEDED];
            }
            // Compute exact response length
            let mut total_tok_bytes = 0usize;
            let mut ti = 0usize;
            while ti < out.total_tok_count {
                let (s, e) = out.tok_spans[ti];
                total_tok_bytes += e - s;
                ti += 1;
            }
            let resp_len =
                5 + out.seg_count * 2 + out.total_tok_count * 2 + total_tok_bytes;
            let mut resp = vec![0u8; resp_len];
            resp[0] = STATUS_OK;
            resp[1] = LEX_OK;
            resp[2] = 0x00;
            let sc_be = (out.seg_count as u16).to_be_bytes();
            resp[3] = sc_be[0];
            resp[4] = sc_be[1];

            // Single-loop flat encoder (eliminates triple nesting for bounded verification)
            let mut rp = 5usize;
            let mut si = 0usize;
            let mut k = 0usize;
            let mut tc = 0usize;
            let mut tok_idx = 0usize;
            let mut bi = 0usize;
            let mut t_start = 0usize;
            let mut t_len = 0usize;
            // state: 0 = emit segment header, 1 = emit token header, 2 = emit token byte
            let mut state: u8 = 0;

            while si < out.seg_count {
                if state == 0 {
                    tc = out.seg_tok_counts[si];
                    let tc_be = (tc as u16).to_be_bytes();
                    resp[rp] = tc_be[0];
                    resp[rp + 1] = tc_be[1];
                    rp += 2;
                    k = 0;
                    if tc == 0 {
                        si += 1;
                    } else {
                        state = 1;
                    }
                } else if state == 1 {
                    let (s, e) = out.tok_spans[tok_idx];
                    t_start = s;
                    t_len = e - s;
                    let tl_be = (t_len as u16).to_be_bytes();
                    resp[rp] = tl_be[0];
                    resp[rp + 1] = tl_be[1];
                    rp += 2;
                    bi = 0;
                    if t_len == 0 {
                        tok_idx += 1;
                        k += 1;
                        if k == tc {
                            si += 1;
                            state = 0;
                        }
                    } else {
                        state = 2;
                    }
                } else {
                    resp[rp] = out.tok_buf[t_start + bi];
                    rp += 1;
                    bi += 1;
                    if bi == t_len {
                        tok_idx += 1;
                        k += 1;
                        if k == tc {
                            si += 1;
                            state = 0;
                        } else {
                            state = 1;
                        }
                    }
                }
            }
            resp
        }
    }
}

fn handle_aggregate(payload: &[u8]) -> Vec<u8> {
    let mut pos = 0usize;
    let cmd = match read_bytes(payload, &mut pos) {
        Some(c) => c,
        None => return vec![STATUS_MALFORMED],
    };
    let raw_secret_hit = match read_u8(payload, &mut pos) {
        Some(b) => b,
        None => return vec![STATUS_MALFORMED],
    };
    let cls_count = match read_u16_be(payload, &mut pos) {
        Some(n) => n as usize,
        None => return vec![STATUS_MALFORMED],
    };
    if payload.len() - pos != cls_count {
        return vec![STATUS_MALFORMED];
    }
    let classes = &payload[pos..pos + cls_count];

    // Structural & enum validation BEFORE input cap checks (Section 7.2 step 2)
    if raw_secret_hit > 1 {
        return vec![STATUS_MALFORMED];
    }
    let mut ci = 0usize;
    while ci < cls_count {
        if classes[ci] > CLASS_SECRET {
            return vec![STATUS_MALFORMED];
        }
        ci += 1;
    }

    // Input cap checks (Section 7.2 step 3)
    if cmd.len() > MAX_CMD_LEN || cls_count > MAX_CLASSES {
        return vec![STATUS_LIMIT_EXCEEDED];
    }

    match aggregate_pipeline_verdict(cmd, raw_secret_hit != 0, classes) {
        AggregateResult::LimitExceeded => vec![STATUS_LIMIT_EXCEEDED],
        AggregateResult::ClassCountMismatch => vec![STATUS_CLASS_COUNT_MISMATCH],
        AggregateResult::Ok(v) => {
            let dec_be = v.decisive.to_be_bytes();
            vec![
                STATUS_OK,
                v.decision,
                v.tier,
                v.deny_kind,
                v.cause,
                v.lex_code,
                dec_be[0],
                dec_be[1],
            ]
        }
    }
}

/// Core pure entry point: maps one request frame body to one response frame body.
pub fn handle_frame(body: &[u8]) -> Vec<u8> {
    if body.is_empty() {
        return vec![STATUS_MALFORMED];
    }
    match body[0] {
        OPCODE_EVAL_PATH => handle_eval_path(&body[1..]),
        OPCODE_LEX_COMMAND => handle_lex_command(&body[1..]),
        OPCODE_AGGREGATE => handle_aggregate(&body[1..]),
        _ => vec![STATUS_UNKNOWN_OPCODE],
    }
}
