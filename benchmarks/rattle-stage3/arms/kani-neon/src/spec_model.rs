//! Formal specification model for L3 functional equivalence (Sections 5, 6.4, 7).
//!
//! Separated from `spec_predicates.rs` so that deleting this module and `proofs_l3.rs`
//! leaves `proofs_l4.rs` completely intact (independence test, Section 3.2 rule 2).

use crate::spec_predicates::{
    spec_any_match, spec_canonicalize, spec_is_blank, spec_is_valid_safe, spec_is_valid_utf8,
    spec_lex, spec_lex_counts, spec_prot, SpecCanonResult, SpecLexCounts, SpecLexResult,
};

fn parse_u16(buf: &[u8], pos: &mut usize) -> Option<u16> {
    if buf.len() - *pos < 2 {
        return None;
    }
    let v = u16::from_be_bytes([buf[*pos], buf[*pos + 1]]);
    *pos += 2;
    Some(v)
}

fn parse_bytes<'a>(buf: &'a [u8], pos: &mut usize) -> Option<&'a [u8]> {
    let n = parse_u16(buf, pos)? as usize;
    if buf.len() - *pos < n {
        return None;
    }
    let s = &buf[*pos..*pos + n];
    *pos += n;
    Some(s)
}

fn parse_list_bytes<'a>(buf: &'a [u8], pos: &mut usize) -> Option<Vec<&'a [u8]>> {
    let count = parse_u16(buf, pos)? as usize;
    // Check structure with pre-sized allocation only if count fits remaining bytes (each item >= 2 bytes)
    if buf.len() - *pos < count.saturating_mul(2) {
        return None;
    }
    let mut out = vec![&buf[0..0]; count];
    let mut i = 0usize;
    while i < count {
        out[i] = parse_bytes(buf, pos)?;
        i += 1;
    }
    Some(out)
}

fn any_len_gt(list: &[&[u8]], cap: usize) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        if list[i].len() > cap {
            return true;
        }
        i += 1;
    }
    false
}

fn all_utf8(list: &[&[u8]]) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        if !spec_is_valid_utf8(list[i]) {
            return false;
        }
        i += 1;
    }
    true
}

fn all_safe(list: &[&[u8]]) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        if !spec_is_valid_safe(list[i]) {
            return false;
        }
        i += 1;
    }
    true
}

/// Section 5.2 + 7.4 formal specification of Opcode 0x01.
pub fn spec_handle_op01(payload: &[u8]) -> Vec<u8> {
    let mut pos = 0usize;
    let path = match parse_bytes(payload, &mut pos) {
        Some(p) => p,
        None => return vec![0x01],
    };
    let protected = match parse_list_bytes(payload, &mut pos) {
        Some(l) => l,
        None => return vec![0x01],
    };
    let safe = match parse_list_bytes(payload, &mut pos) {
        Some(l) => l,
        None => return vec![0x01],
    };
    let global_deny = match parse_list_bytes(payload, &mut pos) {
        Some(l) => l,
        None => return vec![0x01],
    };
    let global_allow_override = match parse_list_bytes(payload, &mut pos) {
        Some(l) => l,
        None => return vec![0x01],
    };
    let allow = match parse_list_bytes(payload, &mut pos) {
        Some(l) => l,
        None => return vec![0x01],
    };
    let deny = match parse_list_bytes(payload, &mut pos) {
        Some(l) => l,
        None => return vec![0x01],
    };
    if pos != payload.len() {
        return vec![0x01];
    }

    // Section 7.3 input caps
    let total_globs =
        protected.len() + global_deny.len() + global_allow_override.len() + allow.len() + deny.len();
    if path.len() > 4096
        || total_globs > 256
        || any_len_gt(&protected, 256)
        || any_len_gt(&global_deny, 256)
        || any_len_gt(&global_allow_override, 256)
        || any_len_gt(&allow, 256)
        || any_len_gt(&deny, 256)
        || safe.len() > 32
        || any_len_gt(&safe, 256)
    {
        return vec![0x03];
    }

    // Section 5.1 BAD_POLICY
    if !all_utf8(&protected)
        || !all_safe(&safe)
        || !all_utf8(&global_deny)
        || !all_utf8(&global_allow_override)
        || !all_utf8(&allow)
        || !all_utf8(&deny)
    {
        return vec![0x04];
    }

    // Section 5.2 EVAL
    let (verdict, canonical) = match spec_canonicalize(path) {
        SpecCanonResult::RefusedRelative => (0x01u8, Vec::new()),
        SpecCanonResult::RefusedInvalidUtf8 => (0x02u8, Vec::new()),
        SpecCanonResult::RefusedWildcard => (0x03u8, Vec::new()),
        SpecCanonResult::RefusedEscapesRoot => (0x04u8, Vec::new()),
        SpecCanonResult::Canonical(c) => {
            if spec_prot(&c, &protected, &safe) || spec_prot(path, &protected, &safe) {
                (0x05u8, c)
            } else if !allow.is_empty() {
                if !spec_any_match(&allow, &c) {
                    (0x06u8, c)
                } else if spec_any_match(&deny, &c) {
                    (0x07u8, c)
                } else {
                    (0x00u8, c)
                }
            } else if (spec_any_match(&global_deny, &c) || spec_any_match(&deny, &c))
                && !spec_any_match(&global_allow_override, &c)
            {
                (0x08u8, c)
            } else {
                (0x00u8, c)
            }
        }
    };

    let cl = canonical.len();
    let mut out = vec![0u8; 4 + cl];
    out[0] = 0x00;
    out[1] = verdict;
    let lb = (cl as u16).to_be_bytes();
    out[2] = lb[0];
    out[3] = lb[1];
    let mut i = 0usize;
    while i < cl {
        out[4 + i] = canonical[i];
        i += 1;
    }
    out
}

/// Section 6.1 + 7.5 formal specification of Opcode 0x02.
pub fn spec_handle_op02(payload: &[u8]) -> Vec<u8> {
    let mut pos = 0usize;
    let cmd = match parse_bytes(payload, &mut pos) {
        Some(c) => c,
        None => return vec![0x01],
    };
    if pos != payload.len() {
        return vec![0x01];
    }
    if cmd.len() > 24_576 {
        return vec![0x03];
    }
    match spec_lex(cmd) {
        SpecLexResult::Err(code, detail) => vec![0x00, code, detail],
        SpecLexResult::Ok(lexed) => {
            if lexed.seg_count > 64 || lexed.total_toks > 512 {
                return vec![0x03];
            }
            let mut total_bytes = 0usize;
            let mut ti = 0usize;
            while ti < lexed.total_toks {
                let (s, e) = lexed.tok_spans[ti];
                total_bytes += e - s;
                ti += 1;
            }
            let total_len = 5 + lexed.seg_count * 2 + lexed.total_toks * 2 + total_bytes;
            let mut out = vec![0u8; total_len];
            out[0] = 0x00;
            out[1] = 0x00;
            out[2] = 0x00;
            let sc_b = (lexed.seg_count as u16).to_be_bytes();
            out[3] = sc_b[0];
            out[4] = sc_b[1];
            let mut w = 5usize;
            let mut si = 0usize;
            let mut k = 0usize;
            let mut tc = 0usize;
            let mut tok_idx = 0usize;
            let mut bi = 0usize;
            let mut t_start = 0usize;
            let mut t_len = 0usize;
            let mut state: u8 = 0;

            while si < lexed.seg_count {
                if state == 0 {
                    tc = lexed.seg_lens[si];
                    let tc_b = (tc as u16).to_be_bytes();
                    out[w] = tc_b[0];
                    out[w + 1] = tc_b[1];
                    w += 2;
                    k = 0;
                    if tc == 0 {
                        si += 1;
                    } else {
                        state = 1;
                    }
                } else if state == 1 {
                    let (s, e) = lexed.tok_spans[tok_idx];
                    t_start = s;
                    t_len = e - s;
                    let tl_b = (t_len as u16).to_be_bytes();
                    out[w] = tl_b[0];
                    out[w + 1] = tl_b[1];
                    w += 2;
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
                    out[w] = lexed.data[t_start + bi];
                    w += 1;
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
            out
        }
    }
}

/// Section 6.4 + 7.6 formal specification of Opcode 0x03.
pub fn spec_handle_op03(payload: &[u8]) -> Vec<u8> {
    let mut pos = 0usize;
    let cmd = match parse_bytes(payload, &mut pos) {
        Some(c) => c,
        None => return vec![0x01],
    };
    if pos >= payload.len() {
        return vec![0x01];
    }
    let raw_secret_hit = payload[pos];
    pos += 1;
    let cls_count = match parse_u16(payload, &mut pos) {
        Some(n) => n as usize,
        None => return vec![0x01],
    };
    if payload.len() - pos != cls_count {
        return vec![0x01];
    }
    let classes = &payload[pos..];
    if raw_secret_hit > 1 {
        return vec![0x01];
    }
    let mut ci = 0usize;
    while ci < cls_count {
        if classes[ci] > 0x05 {
            return vec![0x01];
        }
        ci += 1;
    }
    if cmd.len() > 24_576 || cls_count > 64 {
        return vec![0x03];
    }

    let enc = |dec: u8, tier: u8, dk: u8, cause: u8, lc: u8, decisive: u16| -> Vec<u8> {
        let d = decisive.to_be_bytes();
        vec![0x00, dec, tier, dk, cause, lc, d[0], d[1]]
    };

    if !spec_is_valid_utf8(cmd) {
        return enc(0x00, 0x03, 0x02, 0x01, 0x00, 0xFFFF);
    }
    if spec_is_blank(cmd) {
        return enc(0x00, 0x03, 0x02, 0x02, 0x00, 0xFFFF);
    }
    let (seg_count, total_toks) = match spec_lex_counts(cmd) {
        SpecLexCounts::Err(0x0B, _) => return enc(0x00, 0x03, 0x01, 0x03, 0x0B, 0xFFFF),
        SpecLexCounts::Err(e, _) => {
            let dk = if raw_secret_hit == 1 { 0x01 } else { 0x02 };
            return enc(0x00, 0x03, dk, 0x03, e, 0xFFFF);
        }
        SpecLexCounts::Ok {
            seg_count,
            total_toks,
        } => (seg_count, total_toks),
    };
    if seg_count == 0 {
        return enc(0x00, 0x03, 0x02, 0x04, 0x00, 0xFFFF);
    }
    if seg_count > 64 || total_toks > 512 {
        return vec![0x03];
    }
    if cls_count != seg_count {
        return vec![0x05];
    }

    let mut dec = 0x02u8;
    let mut tier = 0x00u8;
    let mut dk = 0x00u8;
    let mut decisive = 0xFFFFu16;

    let mut k = 0usize;
    while k < cls_count {
        let cls = classes[k];
        match cls {
            0x05 => return enc(0x00, 0x03, 0x01, 0x00, 0x00, k as u16),
            0x03 | 0x04 => {
                if dec != 0x00 {
                    dec = 0x00;
                    tier = 0x03;
                    dk = 0x02;
                    decisive = k as u16;
                }
            }
            0x01 | 0x02 => {
                if dec != 0x00 {
                    let mut t = if cls == 0x01 { 0x01 } else { 0x02 };
                    if tier == 0x02 {
                        t = 0x02;
                    }
                    dec = 0x01;
                    tier = t;
                    dk = 0x00;
                    decisive = k as u16;
                }
            }
            _ => {}
        }
        k += 1;
    }
    enc(dec, tier, dk, 0x00, 0x00, decisive)
}

/// Complete formal specification of `handle_frame(body)` (Section 7.2).
pub fn spec_handle_frame(body: &[u8]) -> Vec<u8> {
    if body.is_empty() {
        return vec![0x01];
    }
    match body[0] {
        0x01 => spec_handle_op01(&body[1..]),
        0x02 => spec_handle_op02(&body[1..]),
        0x03 => spec_handle_op03(&body[1..]),
        _ => vec![0x02],
    }
}
