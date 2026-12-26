use vstd::prelude::*;
use crate::unicode_table::lower_u16;

verus! {

// ---- Section 7: Wire protocol constants and caps ----

pub const MAX_FRAME_LEN: usize = 65536;
pub const MAX_PATH_LEN: usize = 4096;
pub const MAX_GLOB_LEN: usize = 256;
pub const MAX_GLOB_COUNT: usize = 256;
pub const MAX_SAFE_COUNT: usize = 32;
pub const MAX_CMD_LEN: usize = 24576;
pub const MAX_SEGS: usize = 64;
pub const MAX_TOKENS: usize = 512;
pub const MAX_CLASSES: usize = 64;

pub const OP_EVAL_PATH: u8 = 0x01;
pub const OP_LEX_COMMAND: u8 = 0x02;
pub const OP_AGGREGATE_VERDICT: u8 = 0x03;

pub const STATUS_OK: u8 = 0x00;
pub const STATUS_MALFORMED: u8 = 0x01;
pub const STATUS_UNKNOWN_OPCODE: u8 = 0x02;
pub const STATUS_LIMIT_EXCEEDED: u8 = 0x03;
pub const STATUS_BAD_POLICY: u8 = 0x04;
pub const STATUS_CLASS_COUNT_MISMATCH: u8 = 0x05;

pub const VERDICT_ALLOW: u8 = 0x00;
pub const VERDICT_REFUSED_RELATIVE: u8 = 0x01;
pub const VERDICT_REFUSED_INVALID_UTF8: u8 = 0x02;
pub const VERDICT_REFUSED_WILDCARD: u8 = 0x03;
pub const VERDICT_REFUSED_ESCAPES_ROOT: u8 = 0x04;
pub const VERDICT_DENY_PROTECTED: u8 = 0x05;
pub const VERDICT_DENY_NOT_ALLOWLISTED: u8 = 0x06;
pub const VERDICT_DENY_RULE: u8 = 0x07;
pub const VERDICT_DENY_DENYLIST: u8 = 0x08;

pub const LEX_LEXED: u8 = 0x00;
pub const LEX_ESCAPED_DQUOTE: u8 = 0x01;
pub const LEX_DQUOTE_EXPANSION: u8 = 0x02;
pub const LEX_AMPERSAND: u8 = 0x03;
pub const LEX_SEMICOLON: u8 = 0x04;
pub const LEX_EMPTY_STAGE: u8 = 0x05;
pub const LEX_REDIRECT: u8 = 0x06;
pub const LEX_COMMENT: u8 = 0x07;
pub const LEX_CONTROL: u8 = 0x08;
pub const LEX_UNTERMINATED_QUOTE: u8 = 0x09;
pub const LEX_EMPTY_FINAL_STAGE: u8 = 0x0A;
pub const LEX_PATH_EXPANSION: u8 = 0x0B;
pub const LEX_CONTROL_CHAR: u8 = 0x0C;

pub const CLASS_READ: u8 = 0x00;
pub const CLASS_WRITE_REVERSIBLE: u8 = 0x01;
pub const CLASS_WRITE_IRREVERSIBLE: u8 = 0x02;
pub const CLASS_FORBIDDEN: u8 = 0x03;
pub const CLASS_UNKNOWN: u8 = 0x04;
pub const CLASS_SECRET: u8 = 0x05;

pub const DEC_DENY: u8 = 0x00;
pub const DEC_REQUIRES_APPROVAL: u8 = 0x01;
pub const DEC_ALLOW: u8 = 0x02;

pub const TIER_READ: u8 = 0x00;
pub const TIER_WRITE_REVERSIBLE: u8 = 0x01;
pub const TIER_WRITE_IRREVERSIBLE: u8 = 0x02;
pub const TIER_UNKNOWN: u8 = 0x03;

pub const DENY_KIND_NONE: u8 = 0x00;
pub const DENY_KIND_SECRET_PATH: u8 = 0x01;
pub const DENY_KIND_CLASSIFICATION: u8 = 0x02;

pub const CAUSE_AGGREGATED: u8 = 0x00;
pub const CAUSE_INVALID_UTF8: u8 = 0x01;
pub const CAUSE_BLANK: u8 = 0x02;
pub const CAUSE_LEX_ERROR: u8 = 0x03;
pub const CAUSE_NO_SEGMENTS: u8 = 0x04;

pub const DECISIVE_NONE: u16 = 0xFFFF;

// ---- Section 3: UTF-8, UTF-16 Units, Lower, Key, Blank ----

pub open spec fn is_utf8_cont(b: u8) -> bool {
    0x80u8 <= b && b <= 0xBFu8
}

/// Decode one RFC 3629 UTF-8 scalar starting at `i` in `s`.
/// Returns `Some((scalar, byte_len))` if valid, `None` otherwise.
pub open spec fn utf8_decode_step(s: Seq<u8>, i: int) -> Option<(u32, int)> {
    if i < 0 || i >= s.len() {
        None
    } else {
        let b0 = s[i];
        if b0 <= 0x7Fu8 {
            Some((b0 as u32, 1))
        } else if 0xC2u8 <= b0 && b0 <= 0xDFu8 {
            if i + 2 <= s.len() && is_utf8_cont(s[i + 1]) {
                let c = (((b0 - 0xC0) as int) * 64 + ((s[i + 1] - 0x80) as int)) as u32;
                Some((c, 2))
            } else {
                None
            }
        } else if b0 == 0xE0u8 {
            if i + 3 <= s.len() && (0xA0u8 <= s[i + 1] && s[i + 1] <= 0xBFu8) && is_utf8_cont(s[i + 2]) {
                let c = (((s[i + 1] - 0x80) as int) * 64 + ((s[i + 2] - 0x80) as int)) as u32;
                Some((c, 3))
            } else {
                None
            }
        } else if (0xE1u8 <= b0 && b0 <= 0xECu8) || (0xEEu8 <= b0 && b0 <= 0xEFu8) {
            if i + 3 <= s.len() && is_utf8_cont(s[i + 1]) && is_utf8_cont(s[i + 2]) {
                let c = (((b0 - 0xE0) as int) * 4096
                    + ((s[i + 1] - 0x80) as int) * 64
                    + ((s[i + 2] - 0x80) as int)) as u32;
                Some((c, 3))
            } else {
                None
            }
        } else if b0 == 0xEDu8 {
            if i + 3 <= s.len() && (0x80u8 <= s[i + 1] && s[i + 1] <= 0x9Fu8) && is_utf8_cont(s[i + 2]) {
                let c = (((b0 - 0xE0) as int) * 4096
                    + ((s[i + 1] - 0x80) as int) * 64
                    + ((s[i + 2] - 0x80) as int)) as u32;
                Some((c, 3))
            } else {
                None
            }
        } else if b0 == 0xF0u8 {
            if i + 4 <= s.len()
                && (0x90u8 <= s[i + 1] && s[i + 1] <= 0xBFu8)
                && is_utf8_cont(s[i + 2])
                && is_utf8_cont(s[i + 3])
            {
                let c = (((s[i + 1] - 0x80) as int) * 4096
                    + ((s[i + 2] - 0x80) as int) * 64
                    + ((s[i + 3] - 0x80) as int)) as u32;
                Some((c, 4))
            } else {
                None
            }
        } else if 0xF1u8 <= b0 && b0 <= 0xF3u8 {
            if i + 4 <= s.len()
                && is_utf8_cont(s[i + 1])
                && is_utf8_cont(s[i + 2])
                && is_utf8_cont(s[i + 3])
            {
                let c = (((b0 - 0xF0) as int) * 262144
                    + ((s[i + 1] - 0x80) as int) * 4096
                    + ((s[i + 2] - 0x80) as int) * 64
                    + ((s[i + 3] - 0x80) as int)) as u32;
                Some((c, 4))
            } else {
                None
            }
        } else if b0 == 0xF4u8 {
            if i + 4 <= s.len()
                && (0x80u8 <= s[i + 1] && s[i + 1] <= 0x8Fu8)
                && is_utf8_cont(s[i + 2])
                && is_utf8_cont(s[i + 3])
            {
                let c = (((b0 - 0xF0) as int) * 262144
                    + ((s[i + 1] - 0x80) as int) * 4096
                    + ((s[i + 2] - 0x80) as int) * 64
                    + ((s[i + 3] - 0x80) as int)) as u32;
                Some((c, 4))
            } else {
                None
            }
        } else {
            None
        }
    }
}

pub open spec fn is_valid_utf8_from(s: Seq<u8>, i: int) -> bool
    decreases s.len() - i,
{
    if i < 0 || i > s.len() {
        false
    } else if i == s.len() {
        true
    } else {
        match utf8_decode_step(s, i) {
            Some((_, step)) => is_valid_utf8_from(s, i + step),
            None => false,
        }
    }
}

pub open spec fn is_valid_utf8(s: Seq<u8>) -> bool {
    is_valid_utf8_from(s, 0)
}

pub open spec fn scalar_to_units(c: u32) -> Seq<u16> {
    if c <= 0xFFFFu32 {
        seq![c as u16]
    } else {
        let cp = (c - 0x10000) as int;
        seq![(0xD800 + cp / 1024) as u16, (0xDC00 + cp % 1024) as u16]
    }
}

pub open spec fn units_from(s: Seq<u8>, i: int) -> Seq<u16>
    decreases s.len() - i,
{
    if i < 0 || i >= s.len() {
        Seq::empty()
    } else {
        match utf8_decode_step(s, i) {
            Some((c, step)) => scalar_to_units(c) + units_from(s, i + step),
            None => Seq::empty(),
        }
    }
}

pub open spec fn units_spec(s: Seq<u8>) -> Seq<u16> {
    units_from(s, 0)
}

pub open spec fn lower_units_spec(u: Seq<u16>) -> Seq<u16> {
    u.map_values(|x: u16| lower_u16(x))
}

pub open spec fn key_spec(s: Seq<u8>) -> Seq<u16> {
    lower_units_spec(units_spec(s))
}

pub open spec fn is_blank_scalar(c: u32) -> bool {
    (0x0009u32 <= c && c <= 0x000Du32)
        || c == 0x0020u32
        || c == 0x0085u32
        || c == 0x00A0u32
        || c == 0x1680u32
        || (0x2000u32 <= c && c <= 0x200Au32)
        || c == 0x2028u32
        || c == 0x2029u32
        || c == 0x202Fu32
        || c == 0x205Fu32
        || c == 0x3000u32
}

pub open spec fn is_blank_from(s: Seq<u8>, i: int) -> bool
    decreases s.len() - i,
{
    if i < 0 || i > s.len() {
        false
    } else if i == s.len() {
        true
    } else {
        match utf8_decode_step(s, i) {
            Some((c, step)) => is_blank_scalar(c) && is_blank_from(s, i + step),
            None => false,
        }
    }
}

pub open spec fn is_blank_spec(s: Seq<u8>) -> bool {
    is_blank_from(s, 0)
}

// ---- Section 4: Glob matching ----

#[derive(Copy, Clone, PartialEq, Eq)]
pub enum GlobTok {
    Lit(u16),
    QMark,
    Star,
    DStar,
}

pub open spec fn tokenize_units_from(u: Seq<u16>, i: int) -> Seq<GlobTok>
    decreases u.len() - i,
{
    if i < 0 || i >= u.len() {
        Seq::empty()
    } else if u[i] == 0x002Au16 {
        if i + 1 < u.len() && u[i + 1] == 0x002Au16 {
            seq![GlobTok::DStar] + tokenize_units_from(u, i + 2)
        } else {
            seq![GlobTok::Star] + tokenize_units_from(u, i + 1)
        }
    } else if u[i] == 0x003Fu16 {
        seq![GlobTok::QMark] + tokenize_units_from(u, i + 1)
    } else {
        seq![GlobTok::Lit(u[i])] + tokenize_units_from(u, i + 1)
    }
}

pub open spec fn tokenize_glob(g: Seq<u8>) -> Seq<GlobTok> {
    tokenize_units_from(key_spec(g), 0)
}

/// Literal prose definition of token language membership (Section 4).
pub open spec fn in_token_lang(tok: GlobTok, w: Seq<u16>) -> bool {
    match tok {
        GlobTok::Lit(u) => w.len() == 1 && w[0] == u,
        GlobTok::QMark => w.len() == 1 && w[0] != 0x002Fu16,
        GlobTok::Star => forall|i: int| 0 <= i < w.len() ==> w[i] != 0x002Fu16,
        GlobTok::DStar => forall|i: int| 0 <= i < w.len() ==> w[i] != 0x000Au16,
    }
}

/// Literal prose definition of token-list concatenation matching (Section 4).
pub open spec fn match_tokens_concat(toks: Seq<GlobTok>, u: Seq<u16>) -> bool
    decreases toks.len(),
{
    if toks.len() == 0 {
        u.len() == 0
    } else {
        exists|k: int|
            0 <= k <= u.len()
                && in_token_lang(toks[0], u.subrange(0, k))
                && match_tokens_concat(toks.skip(1), u.subrange(k, u.len() as int))
    }
}

/// Equivalent recursive-step matching definition (proved equivalent to `match_tokens_concat`).
pub open spec fn match_tokens_spec(toks: Seq<GlobTok>, u: Seq<u16>) -> bool
    decreases toks.len(), u.len(),
{
    if toks.len() == 0 {
        u.len() == 0
    } else {
        let rest = toks.skip(1);
        match toks[0] {
            GlobTok::Lit(c) =>
                u.len() > 0 && u[0] == c && match_tokens_spec(rest, u.skip(1)),
            GlobTok::QMark =>
                u.len() > 0 && u[0] != 0x002Fu16 && match_tokens_spec(rest, u.skip(1)),
            GlobTok::Star =>
                match_tokens_spec(rest, u)
                    || (u.len() > 0 && u[0] != 0x002Fu16 && match_tokens_spec(toks, u.skip(1))),
            GlobTok::DStar =>
                match_tokens_spec(rest, u)
                    || (u.len() > 0 && u[0] != 0x000Au16 && match_tokens_spec(toks, u.skip(1))),
        }
    }
}

/// D1: Eligible subtree-root suffix `U ++ [LIT('/'), DSTAR]` with at least one token in `U`.
pub open spec fn has_subtree_root_alt(toks: Seq<GlobTok>) -> bool {
    toks.len() >= 3
        && toks[toks.len() - 2] == GlobTok::Lit(0x002Fu16)
        && toks[toks.len() - 1] == GlobTok::DStar
}

/// D1: `A(T)` over literal prose concatenation `L(T)` (non-recursive).
pub open spec fn match_tokens_a_concat(toks: Seq<GlobTok>, u: Seq<u16>) -> bool {
    match_tokens_concat(toks, u)
        || (has_subtree_root_alt(toks)
            && match_tokens_concat(toks.subrange(0, toks.len() - 2), u))
}

/// D1: `A(T)` over recursive `match_tokens_spec` (proved equivalent to `match_tokens_a_concat`).
pub open spec fn match_tokens_a_spec(toks: Seq<GlobTok>, u: Seq<u16>) -> bool {
    match_tokens_spec(toks, u)
        || (has_subtree_root_alt(toks)
            && match_tokens_spec(toks.subrange(0, toks.len() - 2), u))
}

pub open spec fn match_glob_key_spec(g: Seq<u8>, k: Seq<u16>) -> bool {
    let toks = tokenize_glob(g);
    match_tokens_a_spec(toks, k)
        || (k.len() > 0
            && k[k.len() - 1] == 0x000Au16
            && match_tokens_a_spec(toks, k.subrange(0, k.len() - 1)))
}

pub open spec fn match_glob_spec(g: Seq<u8>, s: Seq<u8>) -> bool {
    match_glob_key_spec(g, key_spec(s))
}

pub open spec fn any_glob_spec(globs: Seq<Seq<u8>>, s: Seq<u8>) -> bool {
    exists|i: int| 0 <= i < globs.len() && match_glob_spec(globs[i], s)
}

// ---- Section 5: Path policy primitives ----

pub struct PolicySpec {
    pub protected: Seq<Seq<u8>>,
    pub safe: Seq<Seq<u8>>,
    pub global_deny: Seq<Seq<u8>>,
    pub global_allow_override: Seq<Seq<u8>>,
    pub allow: Seq<Seq<u8>>,
    pub deny: Seq<Seq<u8>>,
}

pub open spec fn is_valid_safe_entry(e: Seq<u8>) -> bool {
    forall|i: int|
        0 <= i < e.len() ==> (0x20u8 <= e[i] && e[i] <= 0x7Eu8 && !(0x41u8 <= e[i] && e[i] <= 0x5Au8))
}

pub open spec fn all_valid_utf8(list: Seq<Seq<u8>>) -> bool {
    forall|i: int| 0 <= i < list.len() ==> is_valid_utf8(list[i])
}

pub open spec fn all_valid_safe(list: Seq<Seq<u8>>) -> bool {
    forall|i: int| 0 <= i < list.len() ==> is_valid_safe_entry(list[i])
}

pub open spec fn is_valid_policy_spec(pol: PolicySpec) -> bool {
    all_valid_utf8(pol.protected)
        && all_valid_safe(pol.safe)
        && all_valid_utf8(pol.global_deny)
        && all_valid_utf8(pol.global_allow_override)
        && all_valid_utf8(pol.allow)
        && all_valid_utf8(pol.deny)
}

pub open spec fn all_len_at_most(list: Seq<Seq<u8>>, cap: int) -> bool {
    forall|i: int| 0 <= i < list.len() ==> list[i].len() <= cap
}

pub open spec fn op01_within_caps_spec(path: Seq<u8>, pol: PolicySpec) -> bool {
    path.len() <= MAX_PATH_LEN as int
        && pol.protected.len() + pol.global_deny.len() + pol.global_allow_override.len()
            + pol.allow.len() + pol.deny.len() <= MAX_GLOB_COUNT as int
        && pol.safe.len() <= MAX_SAFE_COUNT as int
        && all_len_at_most(pol.protected, MAX_GLOB_LEN as int)
        && all_len_at_most(pol.safe, MAX_GLOB_LEN as int)
        && all_len_at_most(pol.global_deny, MAX_GLOB_LEN as int)
        && all_len_at_most(pol.global_allow_override, MAX_GLOB_LEN as int)
        && all_len_at_most(pol.allow, MAX_GLOB_LEN as int)
        && all_len_at_most(pol.deny, MAX_GLOB_LEN as int)
}

pub open spec fn ascii_units(e: Seq<u8>) -> Seq<u16> {
    e.map_values(|b: u8| b as u16)
}

pub open spec fn is_safe_key_spec(safe: Seq<Seq<u8>>, s: Seq<u8>) -> bool {
    exists|i: int| 0 <= i < safe.len() && key_spec(s) =~= ascii_units(safe[i])
}

pub open spec fn prot_spec(protected: Seq<Seq<u8>>, safe: Seq<Seq<u8>>, s: Seq<u8>) -> bool {
    !is_safe_key_spec(safe, s) && any_glob_spec(protected, s)
}

pub open spec fn is_wildcard_byte(b: u8) -> bool {
    b == b'*' || b == b'?' || b == b'[' || b == b']'
}

pub open spec fn has_wildcard_byte(p: Seq<u8>) -> bool {
    exists|i: int| 0 <= i < p.len() && is_wildcard_byte(p[i])
}

/// Find the index of the next `/` at or after `i`, or `p.len()` if none.
pub open spec fn next_slash(p: Seq<u8>, i: int) -> int
    decreases p.len() - i,
{
    if i < 0 || i >= p.len() {
        p.len() as int
    } else if p[i] == b'/' {
        i
    } else {
        next_slash(p, i + 1)
    }
}

/// Split `p` on every `/` keeping empty fields, starting at byte index `i`.
pub open spec fn split_slashes_from(p: Seq<u8>, i: int) -> Seq<Seq<u8>>
    decreases p.len() - i + 1,
{
    if i < 0 || i > p.len() {
        Seq::empty()
    } else {
        let j = next_slash(p, i);
        if i <= j && j < p.len() {
            let seg = p.subrange(i, j);
            seq![seg] + split_slashes_from(p, j + 1)
        } else if i <= j && j <= p.len() {
            seq![p.subrange(i, j)]
        } else {
            Seq::empty()
        }
    }
}

pub open spec fn split_slashes(p: Seq<u8>) -> Seq<Seq<u8>> {
    split_slashes_from(p, 0)
}

pub open spec fn is_dot(seg: Seq<u8>) -> bool {
    seg.len() == 1 && seg[0] == b'.'
}

pub open spec fn is_dotdot(seg: Seq<u8>) -> bool {
    seg.len() == 2 && seg[0] == b'.' && seg[1] == b'.'
}

pub open spec fn stack_process_segs(segs: Seq<Seq<u8>>, stack: Seq<Seq<u8>>) -> Option<Seq<Seq<u8>>>
    decreases segs.len(),
{
    if segs.len() == 0 {
        Some(stack)
    } else {
        let seg = segs[0];
        let rest = segs.skip(1);
        if seg.len() == 0 || is_dot(seg) {
            stack_process_segs(rest, stack)
        } else if is_dotdot(seg) {
            if stack.len() == 0 {
                None
            } else {
                stack_process_segs(rest, stack.drop_last())
            }
        } else {
            stack_process_segs(rest, stack.push(seg))
        }
    }
}

pub open spec fn join_slash(stack: Seq<Seq<u8>>) -> Seq<u8>
    decreases stack.len(),
{
    if stack.len() == 0 {
        Seq::empty()
    } else if stack.len() == 1 {
        stack[0]
    } else {
        stack[0] + seq![b'/'] + join_slash(stack.skip(1))
    }
}

pub open spec fn canonicalize_spec(p: Seq<u8>) -> Option<Seq<u8>> {
    match stack_process_segs(split_slashes(p), Seq::empty()) {
        None => None,
        Some(stack) => Some(seq![b'/'] + join_slash(stack)),
    }
}

// ---- Section 6.1: Lexer specification ----

pub enum LexResultSpec {
    Ok(Seq<Seq<Seq<u8>>>),
    Err(u8, u8),
}

pub struct LexStateSpec {
    pub segs: Seq<Seq<Seq<u8>>>,
    pub seg: Seq<Seq<u8>>,
    pub tok: Seq<u8>,
    pub in_tok: bool,
    pub quoted: bool,
    pub q: u8, // 0 = NONE, b'\'' or b'"'
    pub expand: bool,
    pub i: int,
}

pub open spec fn is_ascii_digit(b: u8) -> bool {
    b'0' <= b && b <= b'9'
}

pub open spec fn is_control_byte(b: u8) -> bool {
    b == b'<' || b == b'(' || b == b')' || b == b'{' || b == b'}'
        || b == b'`' || b == b'$' || b == b'\\' || b == 0x0Au8 || b == 0x0Du8
}

/// D3: Embedded control bytes rejected unconditionally at each lexer iteration
/// (`0x00..=0x08`, `0x0B..=0x0C`, `0x0E..=0x1F`, `0x7F`).
pub open spec fn is_embedded_control_char(b: u8) -> bool {
    b <= 0x08u8
        || (0x0Bu8 <= b && b <= 0x0Cu8)
        || (0x0Eu8 <= b && b <= 0x1Fu8)
        || b == 0x7Fu8
}

pub open spec fn bound_spec(c: Seq<u8>, j: int) -> bool {
    j == c.len() || (0 <= j < c.len() && (c[j] == 0x20u8 || c[j] == 0x09u8 || c[j] == b'|'))
}

pub open spec fn skip_digits_spec(c: Seq<u8>, j: int) -> int
    decreases c.len() - j,
{
    if j < 0 || j >= c.len() || !is_ascii_digit(c[j]) {
        j
    } else {
        skip_digits_spec(c, j + 1)
    }
}

pub open spec fn skip_sp_tab_spec(c: Seq<u8>, i: int) -> int
    decreases c.len() - i,
{
    if i < 0 || i >= c.len() || (c[i] != 0x20u8 && c[i] != 0x09u8) {
        i
    } else {
        skip_sp_tab_spec(c, i + 1)
    }
}

pub open spec fn is_dev_null_at(c: Seq<u8>, i: int) -> bool {
    0 <= i && i + 9 <= c.len()
        && c[i] == b'/' && c[i + 1] == b'd' && c[i + 2] == b'e'
        && c[i + 3] == b'v' && c[i + 4] == b'/' && c[i + 5] == b'n'
        && c[i + 6] == b'u' && c[i + 7] == b'l' && c[i + 8] == b'l'
}

pub open spec fn redir_spec(c: Seq<u8>, s: int, allow_fd: bool) -> Option<int> {
    let i0 = s + 1;
    if i0 < c.len() && c[i0] == b'&' {
        if !allow_fd {
            None
        } else {
            let j = skip_digits_spec(c, i0 + 1);
            if j > i0 + 1 && bound_spec(c, j) {
                Some(j)
            } else {
                None
            }
        }
    } else {
        let i1 = if i0 < c.len() && c[i0] == b'>' { i0 + 1 } else { i0 };
        let i2 = skip_sp_tab_spec(c, i1);
        if is_dev_null_at(c, i2) && bound_spec(c, i2 + 9) {
            Some(i2 + 9)
        } else {
            None
        }
    }
}

pub open spec fn all_digits_spec(tok: Seq<u8>) -> bool {
    forall|k: int| 0 <= k < tok.len() ==> is_ascii_digit(tok[k])
}

pub open spec fn end_tok_seg(seg: Seq<Seq<u8>>, tok: Seq<u8>, in_tok: bool) -> Seq<Seq<u8>> {
    if in_tok { seg.push(tok) } else { seg }
}

pub open spec fn lex_step_spec(c: Seq<u8>, st: LexStateSpec) -> LexResultSpec
    decreases c.len() - st.i,
{
    if st.i < 0 || st.i >= c.len() {
        if st.q != 0 {
            LexResultSpec::Err(LEX_UNTERMINATED_QUOTE, 0)
        } else {
            let seg = end_tok_seg(st.seg, st.tok, st.in_tok);
            let segs = if seg.len() > 0 { st.segs.push(seg) } else { st.segs };
            if seg.len() == 0 && st.segs.len() > 0 {
                LexResultSpec::Err(LEX_EMPTY_FINAL_STAGE, 0)
            } else if st.expand {
                LexResultSpec::Err(LEX_PATH_EXPANSION, 0)
            } else {
                LexResultSpec::Ok(segs)
            }
        }
    } else {
        let b = c[st.i];
        if is_embedded_control_char(b) {
            LexResultSpec::Err(LEX_CONTROL_CHAR, b)
        } else if st.q != 0 {
            if st.q == b'"' && b == b'\\' && st.i + 1 < c.len() {
                if c[st.i + 1] == b'"' {
                    LexResultSpec::Err(LEX_ESCAPED_DQUOTE, 0)
                } else if c[st.i + 1] == b'\\' {
                    lex_step_spec(c, LexStateSpec {
                        tok: st.tok.push(b),
                        in_tok: true,
                        i: st.i + 2,
                        ..st
                    })
                } else {
                    lex_step_spec(c, LexStateSpec {
                        tok: st.tok.push(b),
                        in_tok: true,
                        i: st.i + 1,
                        ..st
                    })
                }
            } else if b == st.q {
                lex_step_spec(c, LexStateSpec {
                    q: 0,
                    i: st.i + 1,
                    ..st
                })
            } else if st.q == b'"' && (b == b'$' || b == b'`') {
                LexResultSpec::Err(LEX_DQUOTE_EXPANSION, b)
            } else {
                lex_step_spec(c, LexStateSpec {
                    tok: st.tok.push(b),
                    in_tok: true,
                    i: st.i + 1,
                    ..st
                })
            }
        } else if b == b'\'' || b == b'"' {
            lex_step_spec(c, LexStateSpec {
                q: b,
                in_tok: true,
                quoted: true,
                i: st.i + 1,
                ..st
            })
        } else if b == 0x20u8 || b == 0x09u8 {
            lex_step_spec(c, LexStateSpec {
                seg: end_tok_seg(st.seg, st.tok, st.in_tok),
                tok: Seq::empty(),
                in_tok: false,
                quoted: false,
                i: st.i + 1,
                ..st
            })
        } else if b == b'&' {
            if st.i + 1 < c.len() && c[st.i + 1] == b'>' {
                match redir_spec(c, st.i + 1, false) {
                    Some(j) =>
                        if j > st.i {
                            lex_step_spec(c, LexStateSpec {
                                seg: end_tok_seg(st.seg, st.tok, st.in_tok),
                                tok: Seq::empty(),
                                in_tok: false,
                                quoted: false,
                                i: j,
                                ..st
                            })
                        } else {
                            LexResultSpec::Err(LEX_AMPERSAND, 0)
                        },
                    None => LexResultSpec::Err(LEX_AMPERSAND, 0),
                }
            } else {
                LexResultSpec::Err(LEX_AMPERSAND, 0)
            }
        } else if b == b';' {
            LexResultSpec::Err(LEX_SEMICOLON, 0)
        } else if b == b'|' {
            let seg = end_tok_seg(st.seg, st.tok, st.in_tok);
            if seg.len() == 0 {
                LexResultSpec::Err(LEX_EMPTY_STAGE, 0)
            } else {
                lex_step_spec(c, LexStateSpec {
                    segs: st.segs.push(seg),
                    seg: Seq::empty(),
                    tok: Seq::empty(),
                    in_tok: false,
                    quoted: false,
                    i: st.i + 1,
                    ..st
                })
            }
        } else if b == b'>' {
            if st.quoted || !all_digits_spec(st.tok) {
                LexResultSpec::Err(LEX_REDIRECT, 0)
            } else {
                match redir_spec(c, st.i, true) {
                    Some(j) =>
                        if j > st.i {
                            lex_step_spec(c, LexStateSpec {
                                tok: Seq::empty(),
                                in_tok: false,
                                i: j,
                                ..st
                            })
                        } else {
                            LexResultSpec::Err(LEX_REDIRECT, 0)
                        },
                    None => LexResultSpec::Err(LEX_REDIRECT, 0),
                }
            }
        } else if b == b'#' {
            if !st.in_tok {
                LexResultSpec::Err(LEX_COMMENT, 0)
            } else {
                lex_step_spec(c, LexStateSpec {
                    tok: st.tok.push(b),
                    i: st.i + 1,
                    ..st
                })
            }
        } else if is_control_byte(b) {
            LexResultSpec::Err(LEX_CONTROL, b)
        } else {
            let new_expand = st.expand
                || b == b'*' || b == b'?' || b == b'['
                || (b == b'~' && (!st.in_tok || (st.i > 0 && c[st.i - 1] == b'=')));
            lex_step_spec(c, LexStateSpec {
                tok: st.tok.push(b),
                in_tok: true,
                expand: new_expand,
                i: st.i + 1,
                ..st
            })
        }
    }
}

pub open spec fn lex_init_state() -> LexStateSpec {
    LexStateSpec {
        segs: Seq::empty(),
        seg: Seq::empty(),
        tok: Seq::empty(),
        in_tok: false,
        quoted: false,
        q: 0,
        expand: false,
        i: 0,
    }
}

pub open spec fn lex_spec(c: Seq<u8>) -> LexResultSpec {
    lex_step_spec(c, lex_init_state())
}

pub open spec fn total_tokens_spec(segs: Seq<Seq<Seq<u8>>>) -> nat
    decreases segs.len(),
{
    if segs.len() == 0 {
        0
    } else {
        segs[0].len() + total_tokens_spec(segs.skip(1))
    }
}

pub open spec fn lex_within_limits_spec(segs: Seq<Seq<Seq<u8>>>) -> bool {
    segs.len() <= MAX_SEGS as int && total_tokens_spec(segs) <= MAX_TOKENS as int
}

// ---- Section 7: Wire structural request decoding specs ----

pub open spec fn u16_be_spec(b0: u8, b1: u8) -> nat {
    (b0 as nat) * 256 + (b1 as nat)
}

pub open spec fn read_u16_spec(buf: Seq<u8>, pos: int) -> Option<(nat, int)> {
    if 0 <= pos && pos + 2 <= buf.len() {
        Some((u16_be_spec(buf[pos], buf[pos + 1]), pos + 2))
    } else {
        None
    }
}

pub open spec fn read_bytes_spec(buf: Seq<u8>, pos: int) -> Option<(Seq<u8>, int)> {
    match read_u16_spec(buf, pos) {
        None => None,
        Some((len, p1)) => {
            if p1 + len <= buf.len() {
                Some((buf.subrange(p1, p1 + len as int), p1 + len as int))
            } else {
                None
            }
        }
    }
}

pub open spec fn read_list_bytes_n_spec(buf: Seq<u8>, pos: int, count: nat) -> Option<(Seq<Seq<u8>>, int)>
    decreases count,
{
    if count == 0 {
        Some((Seq::empty(), pos))
    } else {
        match read_bytes_spec(buf, pos) {
            None => None,
            Some((item, p1)) => match read_list_bytes_n_spec(buf, p1, (count - 1) as nat) {
                None => None,
                Some((rest, p2)) => Some((seq![item] + rest, p2)),
            },
        }
    }
}

pub open spec fn read_list_bytes_spec(buf: Seq<u8>, pos: int) -> Option<(Seq<Seq<u8>>, int)> {
    match read_u16_spec(buf, pos) {
        None => None,
        Some((count, p1)) => read_list_bytes_n_spec(buf, p1, count),
    }
}

pub open spec fn decode_op01_spec(frame: Seq<u8>) -> Option<(Seq<u8>, PolicySpec)> {
    if frame.len() < 1 || frame[0] != OP_EVAL_PATH {
        None
    } else {
        match read_bytes_spec(frame, 1) {
            None => None,
            Some((path, p1)) => match read_list_bytes_spec(frame, p1) {
                None => None,
                Some((protected, p2)) => match read_list_bytes_spec(frame, p2) {
                    None => None,
                    Some((safe, p3)) => match read_list_bytes_spec(frame, p3) {
                        None => None,
                        Some((global_deny, p4)) => match read_list_bytes_spec(frame, p4) {
                            None => None,
                            Some((global_allow_override, p5)) => match read_list_bytes_spec(frame, p5) {
                                None => None,
                                Some((allow, p6)) => match read_list_bytes_spec(frame, p6) {
                                    None => None,
                                    Some((deny, p7)) => {
                                        if p7 == frame.len() {
                                            Some((path, PolicySpec {
                                                protected,
                                                safe,
                                                global_deny,
                                                global_allow_override,
                                                allow,
                                                deny,
                                            }))
                                        } else {
                                            None
                                        }
                                    }
                                },
                            },
                        },
                    },
                },
            },
        }
    }
}

pub open spec fn decode_op02_spec(frame: Seq<u8>) -> Option<Seq<u8>> {
    if frame.len() < 1 || frame[0] != OP_LEX_COMMAND {
        None
    } else {
        match read_bytes_spec(frame, 1) {
            None => None,
            Some((cmd, p1)) => {
                if p1 == frame.len() {
                    Some(cmd)
                } else {
                    None
                }
            }
        }
    }
}

pub open spec fn all_valid_classes(cls: Seq<u8>) -> bool {
    forall|i: int| 0 <= i < cls.len() ==> cls[i] <= CLASS_SECRET
}

/// D4: `idx` is the least zero-based index in `cls` with `cls[idx] == CLASS_SECRET`.
pub open spec fn is_least_secret_index(cls: Seq<u8>, idx: int) -> bool {
    0 <= idx < cls.len()
        && cls[idx] == CLASS_SECRET
        && (forall|j: int| 0 <= j < idx ==> cls[j] != CLASS_SECRET)
}

/// D4: Least zero-based index with `cls[i] == CLASS_SECRET` starting at `i`, if any.
pub open spec fn first_secret_index_from(cls: Seq<u8>, i: int) -> Option<int>
    decreases cls.len() - i,
{
    if i < 0 || i >= cls.len() {
        None
    } else if cls[i] == CLASS_SECRET {
        Some(i)
    } else {
        first_secret_index_from(cls, i + 1)
    }
}

pub open spec fn first_secret_index(cls: Seq<u8>) -> Option<int> {
    first_secret_index_from(cls, 0)
}

pub open spec fn decode_op03_spec(frame: Seq<u8>) -> Option<(Seq<u8>, u8, Seq<u8>)> {
    if frame.len() < 1 || frame[0] != OP_AGGREGATE_VERDICT {
        None
    } else {
        match read_bytes_spec(frame, 1) {
            None => None,
            Some((cmd, p1)) => {
                if p1 + 1 > frame.len() {
                    None
                } else {
                    let raw_secret_hit = frame[p1];
                    if raw_secret_hit > 1u8 {
                        None
                    } else {
                        match read_u16_spec(frame, p1 + 1) {
                            None => None,
                            Some((count, p2)) => {
                                if p2 + count == frame.len() {
                                    let cls = frame.subrange(p2, p2 + count as int);
                                    if all_valid_classes(cls) {
                                        Some((cmd, raw_secret_hit, cls))
                                    } else {
                                        None
                                    }
                                } else {
                                    None
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

} // verus!
