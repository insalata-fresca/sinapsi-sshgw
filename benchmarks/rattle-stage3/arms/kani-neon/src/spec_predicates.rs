//! Independent formal specification predicates from Sections 3, 4, 5.1, 5.2, and 6.1.
//!
//! This module contains ONLY the primitive predicates named by invariants I1..I4
//! (`UTF-8`, `UNITS`, `LOWER`, `KEY`, `Blank`, `MATCH`, `PROT`, canonicalizer, `LEX`).
//! It contains NO `EVAL` whole-response logic, NO aggregation logic, and NO wire framing.
//! `proofs_l4.rs` depends only on this module (never on `spec_model.rs`).

use crate::unicode_lower::lookup_unicode15_lower;

/// Section 3: Independent single-byte-step RFC 3629 UTF-8 state machine using canonical scalar
/// range validation (shortest form, no surrogates U+D800..U+DFFF, <= U+10FFFF).
struct SpecUtf8State {
    rem: u8,
    seq_len: u8,
    cp: u32,
}

enum SpecUtf8Step {
    More,
    Scalar(u32),
    Err,
}

impl SpecUtf8State {
    fn new() -> Self {
        Self {
            rem: 0,
            seq_len: 0,
            cp: 0,
        }
    }

    fn push(&mut self, b: u8) -> SpecUtf8Step {
        if self.rem == 0 {
            if (b & 0x80) == 0 {
                return SpecUtf8Step::Scalar(b as u32);
            } else if (b & 0xE0) == 0xC0 {
                self.cp = (b & 0x1F) as u32;
                self.rem = 1;
                self.seq_len = 2;
                return SpecUtf8Step::More;
            } else if (b & 0xF0) == 0xE0 {
                self.cp = (b & 0x0F) as u32;
                self.rem = 2;
                self.seq_len = 3;
                return SpecUtf8Step::More;
            } else if (b & 0xF8) == 0xF0 {
                self.cp = (b & 0x07) as u32;
                self.rem = 3;
                self.seq_len = 4;
                return SpecUtf8Step::More;
            } else {
                return SpecUtf8Step::Err;
            }
        }
        if (b & 0xC0) != 0x80 {
            return SpecUtf8Step::Err;
        }
        self.cp = (self.cp << 6) | ((b & 0x3F) as u32);
        self.rem -= 1;
        if self.rem > 0 {
            return SpecUtf8Step::More;
        }
        let valid = match self.seq_len {
            2 => self.cp >= 0x80,
            3 => self.cp >= 0x800 && !(0xD800..=0xDFFF).contains(&self.cp),
            4 => (0x10000..=0x10FFFF).contains(&self.cp),
            _ => false,
        };
        if valid {
            SpecUtf8Step::Scalar(self.cp)
        } else {
            SpecUtf8Step::Err
        }
    }

    fn done(&self) -> bool {
        self.rem == 0
    }
}

/// Section 3: Valid UTF-8 per RFC 3629.
pub fn spec_is_valid_utf8(bytes: &[u8]) -> bool {
    let mut st = SpecUtf8State::new();
    let mut i = 0usize;
    while i < bytes.len() {
        if matches!(st.push(bytes[i]), SpecUtf8Step::Err) {
            return false;
        }
        i += 1;
    }
    st.done()
}

/// Section 3: `LOWER(u)` for one UTF-16 code unit.
pub fn spec_lower(u: u16) -> u16 {
    if u == 0x0130 || (0xD800..=0xDFFF).contains(&u) {
        return u;
    }
    lookup_unicode15_lower(u)
}

/// Section 3: `UNITS(s)` followed by `LOWER` on every UTF-16 code unit (stack-only for Kani).
pub fn spec_key(bytes: &[u8]) -> ([u16; 32], usize) {
    let mut out = [0u16; 32];
    let mut len = 0usize;
    let mut st = SpecUtf8State::new();
    let mut i = 0usize;
    while i < bytes.len() {
        match st.push(bytes[i]) {
            SpecUtf8Step::Scalar(cp) => {
                if cp <= 0xFFFF {
                    out[len] = spec_lower(cp as u16);
                    len += 1;
                } else {
                    let s = cp - 0x10000;
                    out[len] = (0xD800 + (s >> 10)) as u16;
                    out[len + 1] = (0xDC00 + (s & 0x3FF)) as u16;
                    len += 2;
                }
            }
            SpecUtf8Step::More => {}
            SpecUtf8Step::Err => break,
        }
        i += 1;
    }
    (out, len)
}

/// Section 3: `Blank` predicate over valid UTF-8 scalars.
pub fn spec_is_blank(bytes: &[u8]) -> bool {
    let mut st = SpecUtf8State::new();
    let mut i = 0usize;
    while i < bytes.len() {
        match st.push(bytes[i]) {
            SpecUtf8Step::Scalar(c) => {
                let ws = (0x0009..=0x000D).contains(&c)
                    || c == 0x0020
                    || c == 0x0085
                    || c == 0x00A0
                    || c == 0x1680
                    || (0x2000..=0x200A).contains(&c)
                    || c == 0x2028
                    || c == 0x2029
                    || c == 0x202F
                    || c == 0x205F
                    || c == 0x3000;
                if !ws {
                    return false;
                }
            }
            SpecUtf8Step::More => {}
            SpecUtf8Step::Err => return false,
        }
        i += 1;
    }
    st.done()
}

/// Section 4: Glob tokens.
#[derive(Clone, Copy, PartialEq, Eq)]
pub enum SpecGlobTok {
    Lit(u16),
    QMark,
    Star,
    DStar,
}

/// Section 4: Tokenize `KEY(glob)` left to right (stack-only for Kani).
pub fn spec_tokenize_glob(glob_key: &[u16]) -> ([SpecGlobTok; 32], usize) {
    let mut toks = [SpecGlobTok::QMark; 32];
    let mut len = 0usize;
    let mut i = 0usize;
    while i < glob_key.len() {
        if glob_key[i] == b'*' as u16 {
            if i + 1 < glob_key.len() && glob_key[i + 1] == b'*' as u16 {
                toks[len] = SpecGlobTok::DStar;
                len += 1;
                i += 2;
            } else {
                toks[len] = SpecGlobTok::Star;
                len += 1;
                i += 1;
            }
        } else if glob_key[i] == b'?' as u16 {
            toks[len] = SpecGlobTok::QMark;
            len += 1;
            i += 1;
        } else {
            toks[len] = SpecGlobTok::Lit(glob_key[i]);
            len += 1;
            i += 1;
        }
    }
    (toks, len)
}

/// Section 4 rule 1: inductive suffix concatenation semantics of token languages.
/// `below[kj]` holds iff `text_key[kj..]` belongs to the concatenation of `toks[ti+1..]`.
pub fn spec_match_exact(toks: &[SpecGlobTok], text_key: &[u16]) -> bool {
    let t_len = toks.len();
    let k_len = text_key.len();
    let mut below = [false; 33];
    let mut curr = [false; 33];
    below[k_len] = true;

    let mut ti = t_len;
    while ti > 0 {
        ti -= 1;
        let tok = toks[ti];
        curr[k_len] = matches!(tok, SpecGlobTok::Star | SpecGlobTok::DStar) && below[k_len];
        let mut kj = k_len;
        while kj > 0 {
            kj -= 1;
            let u = text_key[kj];
            curr[kj] = match tok {
                SpecGlobTok::Lit(c) => u == c && below[kj + 1],
                SpecGlobTok::QMark => u != b'/' as u16 && below[kj + 1],
                SpecGlobTok::Star => below[kj] || (u != b'/' as u16 && curr[kj + 1]),
                SpecGlobTok::DStar => below[kj] || (u != 0x000A && curr[kj + 1]),
            };
        }
        let mut ci = 0usize;
        while ci <= k_len {
            below[ci] = curr[ci];
            ci += 1;
        }
    }
    below[0]
}

/// Section 4: `MATCH(glob, s)` (rule 1 or rule 2 with one trailing `LF`).
pub fn spec_glob_match(glob: &[u8], s: &[u8]) -> bool {
    let (gk_buf, gk_len) = spec_key(glob);
    let (sk_buf, sk_len) = spec_key(s);
    let sk = &sk_buf[..sk_len];
    let (toks_buf, t_len) = spec_tokenize_glob(&gk_buf[..gk_len]);
    let toks = &toks_buf[..t_len];
    if spec_match_exact(toks, sk) {
        return true;
    }
    if sk_len > 0 && sk[sk_len - 1] == 0x000A {
        return spec_match_exact(toks, &sk[..sk_len - 1]);
    }
    false
}

/// Section 4: `ANY(list, s)`.
pub fn spec_any_match(list: &[&[u8]], s: &[u8]) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        if spec_glob_match(list[i], s) {
            return true;
        }
        i += 1;
    }
    false
}

/// Section 5.1: `safe` entry validity (`0x20..=0x7E`, no `A..=Z`).
pub fn spec_is_valid_safe(s: &[u8]) -> bool {
    let mut i = 0usize;
    while i < s.len() {
        let b = s[i];
        if !(0x20..=0x7E).contains(&b) || (b'A'..=b'Z').contains(&b) {
            return false;
        }
        i += 1;
    }
    true
}

/// Section 5.2: `PROT(s)`.
pub fn spec_prot(s: &[u8], protected: &[&[u8]], safe: &[&[u8]]) -> bool {
    let (key_buf, key_len) = spec_key(s);
    let key = &key_buf[..key_len];
    let mut si = 0usize;
    while si < safe.len() {
        let entry = safe[si];
        if key.len() == entry.len() {
            let mut eq = true;
            let mut k = 0usize;
            while k < key.len() {
                if key[k] != entry[k] as u16 {
                    eq = false;
                    break;
                }
                k += 1;
            }
            if eq {
                return false;
            }
        }
        si += 1;
    }
    spec_any_match(protected, s)
}

/// Section 5.2 steps 1-5: independent path validation and stack canonicalization.
#[derive(PartialEq, Eq)]
pub enum SpecCanonResult {
    RefusedRelative,
    RefusedInvalidUtf8,
    RefusedWildcard,
    RefusedEscapesRoot,
    Canonical(Vec<u8>),
}

pub fn spec_canonicalize(p: &[u8]) -> SpecCanonResult {
    if p.is_empty() || p[0] != b'/' {
        return SpecCanonResult::RefusedRelative;
    }
    if !spec_is_valid_utf8(p) {
        return SpecCanonResult::RefusedInvalidUtf8;
    }
    let mut i = 0usize;
    while i < p.len() {
        if matches!(p[i], b'*' | b'?' | b'[' | b']') {
            return SpecCanonResult::RefusedWildcard;
        }
        i += 1;
    }
    let mut stack: Vec<&[u8]> = vec![&p[0..0]; p.len() / 2 + 1];
    let mut sp = 0usize;
    let mut pos = 0usize;
    let n = p.len();
    while pos <= n {
        let mut end = pos;
        while end < n && p[end] != b'/' {
            end += 1;
        }
        let seg = &p[pos..end];
        if seg.is_empty() || seg == b"." {
            // skip
        } else if seg == b".." {
            if sp == 0 {
                return SpecCanonResult::RefusedEscapesRoot;
            }
            sp -= 1;
        } else {
            stack[sp] = seg;
            sp += 1;
        }
        if end == n {
            break;
        }
        pos = end + 1;
    }
    if sp == 0 {
        return SpecCanonResult::Canonical(vec![b'/']);
    }
    let mut total = 0usize;
    let mut k = 0usize;
    while k < sp {
        total += 1 + stack[k].len();
        k += 1;
    }
    let mut c = vec![0u8; total];
    let mut w = 0usize;
    let mut j = 0usize;
    while j < sp {
        c[w] = b'/';
        w += 1;
        let seg = stack[j];
        let mut b = 0usize;
        while b < seg.len() {
            c[w + b] = seg[b];
            b += 1;
        }
        w += seg.len();
        j += 1;
    }
    SpecCanonResult::Canonical(c)
}

/// Section 6.1: Counts-only independent spec lexer (zero heap allocations, constant +1 stride)
/// for stating `LEX(cmd)` segment/token counts in Section 6.4 and invariants I3/I4.
pub enum SpecLexCounts {
    Ok { seg_count: usize, total_toks: usize },
    Err(u8, u8),
}

pub fn spec_lex_counts(c: &[u8]) -> SpecLexCounts {
    let n = c.len();
    let mut seg_count = 0usize;
    let mut cur_seg = 0usize;
    let mut total_toks = 0usize;
    let mut in_tok = false;
    let mut quoted = false;
    let mut tok_non_digit = false;
    let mut q: u8 = 0;
    let mut bs = false;
    let mut expand = false;
    let mut prev_eq = false;
    // Redirect sub-state: 0=none, 1=after_amp, 2=after_gt, 3=after_amp_gt,
    // 4=fd_need, 5=fd_digs, 6=ws_gt, 7=ws_amp, 11..=19=devnull_gt, 21..=29=devnull_amp
    let mut rs: u8 = 0;

    let mut i = 0usize;
    while i < n {
        let b = c[i];
        let is_eq = b == b'=';
        let mut end_tok = false;
        let mut end_seg = false;

        if rs != 0 {
            if rs == 1 {
                if b == b'>' { rs = 3; } else { return SpecLexCounts::Err(0x03, 0); }
            } else if rs == 2 || rs == 3 {
                let amp = rs == 3;
                if b == b'&' {
                    if amp { return SpecLexCounts::Err(0x03, 0); }
                    rs = 4;
                } else if b == b'>' || b == b' ' || b == b'\t' {
                    rs = if amp { 7 } else { 6 };
                } else if b == b'/' {
                    rs = if amp { 21 } else { 11 };
                } else {
                    return SpecLexCounts::Err(if amp { 0x03 } else { 0x06 }, 0);
                }
            } else if rs == 4 {
                if b.is_ascii_digit() { rs = 5; } else { return SpecLexCounts::Err(0x06, 0); }
            } else if rs == 5 {
                if b.is_ascii_digit() {
                } else if b == b' ' || b == b'\t' { rs = 0; }
                else if b == b'|' { rs = 0; end_seg = true; }
                else { return SpecLexCounts::Err(0x06, 0); }
            } else if rs == 6 || rs == 7 {
                let amp = rs == 7;
                if b == b' ' || b == b'\t' {
                } else if b == b'/' { rs = if amp { 21 } else { 11 }; }
                else { return SpecLexCounts::Err(if amp { 0x03 } else { 0x06 }, 0); }
            } else if rs == 19 || rs == 29 {
                let amp = rs == 29;
                if b == b' ' || b == b'\t' { rs = 0; }
                else if b == b'|' { rs = 0; end_seg = true; }
                else { return SpecLexCounts::Err(if amp { 0x03 } else { 0x06 }, 0); }
            } else {
                let amp = rs >= 20;
                let k = if amp { rs - 20 } else { rs - 10 };
                let exp_b = match k {
                    1 => b'd', 2 => b'e', 3 => b'v', 4 => b'/',
                    5 => b'n', 6 => b'u', 7 => b'l', _ => b'l',
                };
                if b == exp_b { rs += 1; } else { return SpecLexCounts::Err(if amp { 0x03 } else { 0x06 }, 0); }
            }
        } else if q != 0 {
            let mut done = false;
            if q == b'"' && bs {
                bs = false;
                if b == b'"' { return SpecLexCounts::Err(0x01, 0); }
                if b == b'\\' { tok_non_digit = true; in_tok = true; done = true; }
                else { tok_non_digit = true; in_tok = true; }
            }
            if !done {
                if q == b'"' && b == b'\\' { bs = true; }
                else if b == q { q = 0; }
                else if q == b'"' && (b == b'$' || b == b'`') { return SpecLexCounts::Err(0x02, b); }
                else {
                    if !b.is_ascii_digit() { tok_non_digit = true; }
                    in_tok = true;
                }
            }
        } else if b == b'\'' || b == b'"' {
            q = b;
            in_tok = true;
            quoted = true;
        } else if b == b' ' || b == b'\t' {
            end_tok = true;
        } else if b == b'&' {
            end_tok = true;
            rs = 1;
        } else if b == b';' {
            return SpecLexCounts::Err(0x04, 0);
        } else if b == b'|' {
            end_tok = true;
            end_seg = true;
        } else if b == b'>' {
            if quoted || tok_non_digit { return SpecLexCounts::Err(0x06, 0); }
            tok_non_digit = false;
            in_tok = false;
            rs = 2;
        } else if b == b'#' {
            if !in_tok { return SpecLexCounts::Err(0x07, 0); }
            tok_non_digit = true;
        } else if matches!(b, b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r') {
            return SpecLexCounts::Err(0x08, b);
        } else {
            if matches!(b, b'*' | b'?' | b'[') || (b == b'~' && (!in_tok || prev_eq)) {
                expand = true;
            }
            if !b.is_ascii_digit() { tok_non_digit = true; }
            in_tok = true;
        }

        if end_tok && in_tok {
            total_toks += 1;
            cur_seg += 1;
            tok_non_digit = false;
            in_tok = false;
            quoted = false;
        }
        if end_seg {
            if cur_seg == 0 { return SpecLexCounts::Err(0x05, 0); }
            seg_count += 1;
            cur_seg = 0;
        }
        prev_eq = is_eq;
        i += 1;
    }

    if rs != 0 && rs != 5 && rs != 19 && rs != 29 {
        let code = if rs == 1 || rs == 3 || rs == 7 || rs >= 20 { 0x03 } else { 0x06 };
        return SpecLexCounts::Err(code, 0);
    }
    if q != 0 { return SpecLexCounts::Err(0x09, 0); }
    if in_tok { total_toks += 1; cur_seg += 1; }
    if cur_seg > 0 { seg_count += 1; } else if seg_count > 0 { return SpecLexCounts::Err(0x0A, 0); }
    if expand { return SpecLexCounts::Err(0x0B, 0); }
    SpecLexCounts::Ok { seg_count, total_toks }
}

/// Section 6.1: Independent `LEX(c)` directly following the specification pseudocode,
/// without output-cap short-circuiting (caps are checked by the caller after lexing).
pub struct SpecLexed {
    pub seg_count: usize,
    pub total_toks: usize,
    pub seg_lens: Vec<usize>,
    pub tok_spans: Vec<(usize, usize)>,
    pub data: Vec<u8>,
}

pub enum SpecLexResult {
    Ok(SpecLexed),
    Err(u8, u8),
}

fn spec_bound(c: &[u8], j: usize) -> bool {
    j == c.len() || matches!(c[j], b' ' | b'\t' | b'|')
}

fn spec_redir(c: &[u8], s: usize, allow_fd: bool) -> Option<usize> {
    let n = c.len();
    let mut i = s + 1;
    if i < n && c[i] == b'&' {
        if !allow_fd {
            return None;
        }
        let mut j = i + 1;
        while j < n && c[j].is_ascii_digit() {
            j += 1;
        }
        return if j > i + 1 && spec_bound(c, j) {
            Some(j)
        } else {
            None
        };
    }
    if i < n && c[i] == b'>' {
        i += 1;
    }
    while i < n && matches!(c[i], b' ' | b'\t') {
        i += 1;
    }
    if n - i < 9 {
        return None;
    }
    if c[i] != b'/'
        || c[i + 1] != b'd'
        || c[i + 2] != b'e'
        || c[i + 3] != b'v'
        || c[i + 4] != b'/'
        || c[i + 5] != b'n'
        || c[i + 6] != b'u'
        || c[i + 7] != b'l'
        || c[i + 8] != b'l'
    {
        return None;
    }
    if spec_bound(c, i + 9) {
        Some(i + 9)
    } else {
        None
    }
}

pub fn spec_lex(c: &[u8]) -> SpecLexResult {
    let n = c.len();
    let max_items = n / 2 + 1;
    let mut seg_lens = vec![0usize; max_items];
    let mut tok_spans = vec![(0usize, 0usize); max_items];
    let mut data = vec![0u8; n];
    let mut dlen = 0usize;
    let mut tstart = 0usize;

    let mut seg_count = 0usize;
    let mut cur_seg = 0usize;
    let mut total_toks = 0usize;
    let mut in_tok = false;
    let mut quoted = false;
    let mut q: u8 = 0;
    let mut expand = false;
    let mut i = 0usize;

    while i < n {
        let b = c[i];
        if q != 0 {
            if q == b'"' && b == b'\\' && i + 1 < n {
                if c[i + 1] == b'"' {
                    return SpecLexResult::Err(0x01, 0);
                }
                if c[i + 1] == b'\\' {
                    i += 1;
                }
            }
            if b == q {
                q = 0;
                i += 1;
                continue;
            }
            if q == b'"' && (b == b'$' || b == b'`') {
                return SpecLexResult::Err(0x02, b);
            }
            data[dlen] = b;
            dlen += 1;
            in_tok = true;
            i += 1;
            continue;
        }
        if b == b'\'' || b == b'"' {
            q = b;
            in_tok = true;
            quoted = true;
        } else if b == b' ' || b == b'\t' {
            if in_tok {
                tok_spans[total_toks] = (tstart, dlen);
                total_toks += 1;
                cur_seg += 1;
                tstart = dlen;
                in_tok = false;
                quoted = false;
            }
        } else if b == b'&' {
            if i + 1 < n && c[i + 1] == b'>' {
                if let Some(j) = spec_redir(c, i + 1, false) {
                    if in_tok {
                        tok_spans[total_toks] = (tstart, dlen);
                        total_toks += 1;
                        cur_seg += 1;
                        tstart = dlen;
                        in_tok = false;
                        quoted = false;
                    }
                    i = j;
                    continue;
                }
            }
            return SpecLexResult::Err(0x03, 0);
        } else if b == b';' {
            return SpecLexResult::Err(0x04, 0);
        } else if b == b'|' {
            if in_tok {
                tok_spans[total_toks] = (tstart, dlen);
                total_toks += 1;
                cur_seg += 1;
                tstart = dlen;
                in_tok = false;
                quoted = false;
            }
            if cur_seg == 0 {
                return SpecLexResult::Err(0x05, 0);
            }
            seg_lens[seg_count] = cur_seg;
            seg_count += 1;
            cur_seg = 0;
        } else if b == b'>' {
            let mut non_digit = false;
            let mut k = tstart;
            while k < dlen {
                if !data[k].is_ascii_digit() {
                    non_digit = true;
                    break;
                }
                k += 1;
            }
            if quoted || non_digit {
                return SpecLexResult::Err(0x06, 0);
            }
            match spec_redir(c, i, true) {
                Some(j) => {
                    dlen = tstart;
                    in_tok = false;
                    i = j;
                    continue;
                }
                None => return SpecLexResult::Err(0x06, 0),
            }
        } else if b == b'#' {
            if !in_tok {
                return SpecLexResult::Err(0x07, 0);
            }
            data[dlen] = b;
            dlen += 1;
        } else if matches!(
            b,
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r'
        ) {
            return SpecLexResult::Err(0x08, b);
        } else {
            if matches!(b, b'*' | b'?' | b'[')
                || (b == b'~' && (!in_tok || c[i - 1] == b'='))
            {
                expand = true;
            }
            data[dlen] = b;
            dlen += 1;
            in_tok = true;
        }
        i += 1;
    }

    if q != 0 {
        return SpecLexResult::Err(0x09, 0);
    }
    if in_tok {
        tok_spans[total_toks] = (tstart, dlen);
        total_toks += 1;
        cur_seg += 1;
    }
    if cur_seg > 0 {
        seg_lens[seg_count] = cur_seg;
        seg_count += 1;
    } else if seg_count > 0 {
        return SpecLexResult::Err(0x0A, 0);
    }
    if expand {
        return SpecLexResult::Err(0x0B, 0);
    }
    SpecLexResult::Ok(SpecLexed {
        seg_count,
        total_toks,
        seg_lens,
        tok_spans,
        data,
    })
}
