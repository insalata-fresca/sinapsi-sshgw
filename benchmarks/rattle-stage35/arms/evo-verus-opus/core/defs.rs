// Formal vocabulary of the specification: sections 3, 4, 5.1, 5.2 steps 1 to 5, 6.1, 7.2 to 7.6 (requests).
// Everything here is a predicate or function that the text of I1 to I4 names, or the request decoding.
// The formal definition of EVAL, of the aggregation and of the response is in model.rs.
use vstd::prelude::*;
use crate::lower_table::table_lower;

verus! {

// ---------------------------------------------------------------- section 3: UTF-8, UNITS, LOWER, KEY, blank

pub open spec fn cont(b: u8) -> bool {
    0x80 <= b <= 0xBF
}

/// First scalar of `s` and its width in bytes, or None when `s` does not start with a
/// well-formed sequence (shortest form, no surrogate, at most U+10FFFF).
pub open spec fn utf8_first(s: Seq<u8>) -> Option<(u32, int)> {
    if s.len() >= 1 && s[0] <= 0x7F {
        Some((s[0] as u32, 1))
    } else if s.len() >= 2 && 0xC0 <= s[0] <= 0xDF && cont(s[1]) {
        let c = (s[0] - 0xC0) * 0x40 + (s[1] - 0x80);
        if c >= 0x80 { Some((c as u32, 2)) } else { None }
    } else if s.len() >= 3 && 0xE0 <= s[0] <= 0xEF && cont(s[1]) && cont(s[2]) {
        let c = (s[0] - 0xE0) * 0x1000 + (s[1] - 0x80) * 0x40 + (s[2] - 0x80);
        if c >= 0x800 && !(0xD800 <= c <= 0xDFFF) { Some((c as u32, 3)) } else { None }
    } else if s.len() >= 4 && 0xF0 <= s[0] <= 0xF7 && cont(s[1]) && cont(s[2]) && cont(s[3]) {
        let c = (s[0] - 0xF0) * 0x40000 + (s[1] - 0x80) * 0x1000 + (s[2] - 0x80) * 0x40 + (s[3] - 0x80);
        if 0x10000 <= c <= 0x10FFFF { Some((c as u32, 4)) } else { None }
    } else {
        None
    }
}

/// The scalars of `s`, or None when `s` is not valid UTF-8.
pub open spec fn scalars(s: Seq<u8>) -> Option<Seq<u32>>
    decreases s.len(),
{
    if s.len() == 0 {
        Some(Seq::<u32>::empty())
    } else {
        match utf8_first(s) {
            None => None,
            Some((c, w)) => match scalars(s.skip(w)) {
                None => None,
                Some(rest) => Some(seq![c] + rest),
            },
        }
    }
}

pub open spec fn valid_utf8(s: Seq<u8>) -> bool {
    scalars(s) is Some
}

pub open spec fn units_of_scalar(c: u32) -> Seq<u16> {
    if c <= 0xFFFF {
        seq![c as u16]
    } else {
        seq![(0xD800 + (c - 0x10000) / 0x400) as u16, (0xDC00 + (c - 0x10000) % 0x400) as u16]
    }
}

pub open spec fn units(cs: Seq<u32>) -> Seq<u16>
    decreases cs.len(),
{
    if cs.len() == 0 {
        Seq::<u16>::empty()
    } else {
        units(cs.drop_last()) + units_of_scalar(cs.last())
    }
}

pub open spec fn lower(u: u16) -> u16 {
    if u == 0x0130 || 0xD800 <= u <= 0xDFFF { u } else { table_lower(u) }
}

pub open spec fn lower_all(us: Seq<u16>) -> Seq<u16>
    decreases us.len(),
{
    if us.len() == 0 {
        Seq::<u16>::empty()
    } else {
        lower_all(us.drop_last()).push(lower(us.last()))
    }
}

/// KEY(s). The prose defines it for valid UTF-8 only; other strings get the empty key.
pub open spec fn key(s: Seq<u8>) -> Seq<u16> {
    match scalars(s) {
        Some(cs) => lower_all(units(cs)),
        None => Seq::<u16>::empty(),
    }
}

pub open spec fn white(c: u32) -> bool {
    0x0009 <= c <= 0x000D || c == 0x0020 || c == 0x0085 || c == 0x00A0 || c == 0x1680
        || 0x2000 <= c <= 0x200A || c == 0x2028 || c == 0x2029 || c == 0x202F || c == 0x205F
        || c == 0x3000
}

pub open spec fn all_white(cs: Seq<u32>) -> bool
    decreases cs.len(),
{
    cs.len() == 0 || (white(cs.last()) && all_white(cs.drop_last()))
}

pub open spec fn blank(s: Seq<u8>) -> bool {
    match scalars(s) {
        Some(cs) => all_white(cs),
        None => false,
    }
}

// ---------------------------------------------------------------- section 4: globs

pub enum Tok {
    Lit(u16),
    QMark,
    Star,
    DStar,
}

/// Left-to-right scan of KEY(glob). 0x2A is `*`, 0x3F is `?`.
pub open spec fn tokenize(g: Seq<u16>) -> Seq<Tok>
    decreases g.len(),
{
    if g.len() == 0 {
        Seq::<Tok>::empty()
    } else if g[0] == 0x2A && g.len() >= 2 && g[1] == 0x2A {
        seq![Tok::DStar] + tokenize(g.skip(2))
    } else if g[0] == 0x2A {
        seq![Tok::Star] + tokenize(g.skip(1))
    } else if g[0] == 0x3F {
        seq![Tok::QMark] + tokenize(g.skip(1))
    } else {
        seq![Tok::Lit(g[0])] + tokenize(g.skip(1))
    }
}

/// `k` is the concatenation of one sequence from each token's language, in token order,
/// computed from the last token. validate.rs proves the equivalence with that sentence
/// (theorem `match_is_concatenation`).
pub open spec fn concat(ts: Seq<Tok>, k: Seq<u16>) -> bool
    decreases ts.len(), k.len(),
{
    if ts.len() == 0 {
        k.len() == 0
    } else {
        match ts.last() {
            Tok::Lit(u) => k.len() > 0 && k.last() == u && concat(ts.drop_last(), k.drop_last()),
            Tok::QMark => k.len() > 0 && k.last() != 0x2F && concat(ts.drop_last(), k.drop_last()),
            Tok::Star => concat(ts.drop_last(), k) || (k.len() > 0 && k.last() != 0x2F && concat(ts, k.drop_last())),
            Tok::DStar => concat(ts.drop_last(), k) || (k.len() > 0 && k.last() != 0x0A && concat(ts, k.drop_last())),
        }
    }
}

/// `T = U ++ [LIT(0x002F), DSTAR]` with at least one token in `U`.
pub open spec fn has_subtree_root(ts: Seq<Tok>) -> bool {
    ts.len() >= 3 && ts[ts.len() - 2] == Tok::Lit(0x2F) && ts.last() == Tok::DStar
}

/// The `U` of `has_subtree_root`.
pub open spec fn subtree_root(ts: Seq<Tok>) -> Seq<Tok> {
    ts.drop_last().drop_last()
}

/// `k` belongs to `A(T)`: `L(T)`, and `L(U)` when `T` has a subtree root. Not recursive.
pub open spec fn accepts(ts: Seq<Tok>, k: Seq<u16>) -> bool {
    concat(ts, k) || (has_subtree_root(ts) && concat(subtree_root(ts), k))
}

/// MATCH on keys: `k` in `A(T)`, or `k` without one final LF in `A(T)` (validate.rs: `match_is_membership`).
pub open spec fn match_key(g: Seq<u16>, k: Seq<u16>) -> bool {
    accepts(tokenize(g), k) || (k.len() > 0 && k.last() == 0x0A && accepts(tokenize(g), k.drop_last()))
}

pub open spec fn glob_match(g: Seq<u8>, s: Seq<u8>) -> bool {
    match_key(key(g), key(s))
}

/// ANY(list, s): some entry matches (validate.rs: `any_is_exists`).
pub open spec fn any(list: Seq<Seq<u8>>, s: Seq<u8>) -> bool
    decreases list.len(),
{
    list.len() > 0 && (any(list.drop_last(), s) || glob_match(list.last(), s))
}

// ---------------------------------------------------------------- section 5: policy, PROT, canonicalizer

pub struct Policy {
    pub protected: Seq<Seq<u8>>,
    pub safe: Seq<Seq<u8>>,
    pub global_deny: Seq<Seq<u8>>,
    pub global_allow_override: Seq<Seq<u8>>,
    pub allow: Seq<Seq<u8>>,
    pub deny: Seq<Seq<u8>>,
}

/// A `safe` entry read as a sequence of ASCII units.
pub open spec fn widen(e: Seq<u8>) -> Seq<u16>
    decreases e.len(),
{
    if e.len() == 0 { Seq::<u16>::empty() } else { widen(e.drop_last()).push(e.last() as u16) }
}

pub open spec fn is_safe(safe: Seq<Seq<u8>>, k: Seq<u16>) -> bool
    decreases safe.len(),
{
    safe.len() > 0 && (is_safe(safe.drop_last(), k) || k =~= widen(safe.last()))
}

pub open spec fn prot(pol: Policy, s: Seq<u8>) -> bool {
    !is_safe(pol.safe, key(s)) && any(pol.protected, s)
}

pub open spec fn wildcard(b: u8) -> bool {
    b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D
}

pub open spec fn has_wildcard(p: Seq<u8>) -> bool
    decreases p.len(),
{
    p.len() > 0 && (wildcard(p.last()) || has_wildcard(p.drop_last()))
}

/// SPLIT(p, '/'): split on every 0x2F, keep empty fields.
pub open spec fn split(p: Seq<u8>) -> Seq<Seq<u8>>
    decreases p.len(),
{
    if p.len() == 0 {
        seq![Seq::<u8>::empty()]
    } else {
        let before = split(p.drop_last());
        if p.last() == 0x2F {
            before.push(Seq::<u8>::empty())
        } else {
            before.drop_last().push(before.last().push(p.last()))
        }
    }
}

/// One iteration of step 4; None is "escapes root".
pub open spec fn walk_step(stack: Option<Seq<Seq<u8>>>, seg: Seq<u8>) -> Option<Seq<Seq<u8>>> {
    match stack {
        None => None,
        Some(st) => if seg.len() == 0 || seg =~= seq![0x2Eu8] {
            Some(st)
        } else if seg =~= seq![0x2Eu8, 0x2Eu8] {
            if st.len() == 0 { None } else { Some(st.drop_last()) }
        } else {
            Some(st.push(seg))
        },
    }
}

pub open spec fn walk(segs: Seq<Seq<u8>>) -> Option<Seq<Seq<u8>>>
    decreases segs.len(),
{
    if segs.len() == 0 {
        Some(Seq::<Seq<u8>>::empty())
    } else {
        walk_step(walk(segs.drop_last()), segs.last())
    }
}

/// JOIN(stack, "/").
pub open spec fn join(st: Seq<Seq<u8>>) -> Seq<u8>
    decreases st.len(),
{
    if st.len() == 0 {
        Seq::<u8>::empty()
    } else if st.len() == 1 {
        st[0]
    } else {
        join(st.drop_last()).push(0x2F) + st.last()
    }
}

/// Steps 4 and 5: the canonical path `c`, or None when the path escapes the root.
pub open spec fn canon(p: Seq<u8>) -> Option<Seq<u8>> {
    match walk(split(p)) {
        None => None,
        Some(st) => Some(seq![0x2Fu8] + join(st)),
    }
}

// ---------------------------------------------------------------- section 6.1: lexer

pub enum LexResult {
    Lexed(Seq<Seq<Seq<u8>>>),
    Error(u8, u8),
}

pub struct LexState {
    pub i: int,
    pub segs: Seq<Seq<Seq<u8>>>,
    pub seg: Seq<Seq<u8>>,
    pub tok: Seq<u8>,
    pub in_tok: bool,
    pub quoted: bool,
    pub q: Option<u8>,
    pub expand: bool,
}

pub enum LexStep {
    Go(LexState),
    Fail(u8, u8),
}

pub open spec fn digit(b: u8) -> bool {
    0x30 <= b <= 0x39
}

pub open spec fn all_digits(s: Seq<u8>) -> bool
    decreases s.len(),
{
    s.len() == 0 || (digit(s.last()) && all_digits(s.drop_last()))
}

pub open spec fn skip_digits(c: Seq<u8>, j: int) -> int
    decreases c.len() - j,
{
    if 0 <= j < c.len() && digit(c[j]) { skip_digits(c, j + 1) } else { j }
}

pub open spec fn skip_blanks(c: Seq<u8>, j: int) -> int
    decreases c.len() - j,
{
    if 0 <= j < c.len() && (c[j] == 0x20 || c[j] == 0x09) { skip_blanks(c, j + 1) } else { j }
}

pub open spec fn bound(c: Seq<u8>, j: int) -> bool {
    j == c.len() || c[j] == 0x20 || c[j] == 0x09 || c[j] == 0x7C
}

/// "/dev/null"
pub open spec fn dev_null() -> Seq<u8> {
    seq![0x2Fu8, 0x64u8, 0x65u8, 0x76u8, 0x2Fu8, 0x6Eu8, 0x75u8, 0x6Cu8, 0x6Cu8]
}

/// REDIR(c, s, allowFD); None is "fail".
pub open spec fn redir(c: Seq<u8>, s: int, allow_fd: bool) -> Option<int> {
    let i = s + 1;
    if i < c.len() && c[i] == 0x26 {
        let j = skip_digits(c, i + 1);
        if allow_fd && j > i + 1 && bound(c, j) { Some(j) } else { None }
    } else {
        let i2 = if i < c.len() && c[i] == 0x3E { i + 1 } else { i };
        let i3 = skip_blanks(c, i2);
        if c.len() - i3 < 9 || !(c.subrange(i3, i3 + 9) =~= dev_null()) {
            None
        } else if bound(c, i3 + 9) {
            Some(i3 + 9)
        } else {
            None
        }
    }
}

/// END()
pub open spec fn end_tok(st: LexState) -> LexState {
    LexState {
        seg: if st.in_tok { st.seg.push(st.tok) } else { st.seg },
        tok: Seq::<u8>::empty(),
        in_tok: false,
        quoted: false,
        ..st
    }
}

/// `tok ++= b; inTok := true; i := i + w`
pub open spec fn put(st: LexState, b: u8, w: int) -> LexState {
    LexState { tok: st.tok.push(b), in_tok: true, i: st.i + w, ..st }
}

/// Loop body while inside the quote `q`; `b` is `c[i]`.
pub open spec fn step_quoted(c: Seq<u8>, st: LexState, q: u8) -> LexStep {
    let b = c[st.i];
    let pair = q == 0x22 && b == 0x5C && st.i + 1 < c.len();
    if pair && c[st.i + 1] == 0x22 {
        LexStep::Fail(0x01, 0)
    } else if pair && c[st.i + 1] == 0x5C {
        LexStep::Go(put(st, b, 2))
    } else if b == q {
        LexStep::Go(LexState { q: None, i: st.i + 1, ..st })
    } else if q == 0x22 && (b == 0x24 || b == 0x60) {
        LexStep::Fail(0x02, b)
    } else {
        LexStep::Go(put(st, b, 1))
    }
}

pub open spec fn control(b: u8) -> bool {
    b == 0x3C || b == 0x28 || b == 0x29 || b == 0x7B || b == 0x7D || b == 0x60 || b == 0x24
        || b == 0x5C || b == 0x0A || b == 0x0D
}

/// Loop body outside quotes.
pub open spec fn step_plain(c: Seq<u8>, st: LexState) -> LexStep {
    let i = st.i;
    let b = c[i];
    if b == 0x27 || b == 0x22 {
        LexStep::Go(LexState { q: Some(b), in_tok: true, quoted: true, i: i + 1, ..st })
    } else if b == 0x20 || b == 0x09 {
        LexStep::Go(LexState { i: i + 1, ..end_tok(st) })
    } else if b == 0x26 {
        if i + 1 < c.len() && c[i + 1] == 0x3E {
            match redir(c, i + 1, false) {
                Some(j) => LexStep::Go(LexState { i: j, ..end_tok(st) }),
                None => LexStep::Fail(0x03, 0),
            }
        } else {
            LexStep::Fail(0x03, 0)
        }
    } else if b == 0x3B {
        LexStep::Fail(0x04, 0)
    } else if b == 0x7C {
        let e = end_tok(st);
        if e.seg.len() == 0 {
            LexStep::Fail(0x05, 0)
        } else {
            LexStep::Go(LexState { segs: e.segs.push(e.seg), seg: Seq::<Seq<u8>>::empty(), i: i + 1, ..e })
        }
    } else if b == 0x3E {
        if st.quoted || !all_digits(st.tok) {
            LexStep::Fail(0x06, 0)
        } else {
            match redir(c, i, true) {
                Some(j) => LexStep::Go(LexState { tok: Seq::<u8>::empty(), in_tok: false, i: j, ..st }),
                None => LexStep::Fail(0x06, 0),
            }
        }
    } else if b == 0x23 {
        if !st.in_tok { LexStep::Fail(0x07, 0) } else { LexStep::Go(put(st, b, 1)) }
    } else if control(b) {
        LexStep::Fail(0x08, b)
    } else {
        let expands = b == 0x2A || b == 0x3F || b == 0x5B || (b == 0x7E && (!st.in_tok || c[i - 1] == 0x3D));
        LexStep::Go(put(LexState { expand: st.expand || expands, ..st }, b, 1))
    }
}

/// The bytes of LEX_CONTROL_CHAR: control bytes other than TAB, LF and CR.
pub open spec fn forbidden(b: u8) -> bool {
    b <= 0x08 || 0x0B <= b <= 0x0C || 0x0E <= b <= 0x1F || b == 0x7F
}

/// One iteration: the check of `c[i]` comes before every quote and syntax branch.
pub open spec fn lex_step(c: Seq<u8>, st: LexState) -> LexStep {
    if forbidden(c[st.i]) {
        LexStep::Fail(0x0C, c[st.i])
    } else {
        match st.q {
            Some(q) => step_quoted(c, st, q),
            None => step_plain(c, st),
        }
    }
}

/// The checks after the loop.
pub open spec fn lex_finish(st: LexState) -> LexResult {
    let e = end_tok(st);
    if st.q is Some {
        LexResult::Error(0x09, 0)
    } else if e.seg.len() == 0 && e.segs.len() > 0 {
        LexResult::Error(0x0A, 0)
    } else if e.expand {
        LexResult::Error(0x0B, 0)
    } else if e.seg.len() > 0 {
        LexResult::Lexed(e.segs.push(e.seg))
    } else {
        LexResult::Lexed(e.segs)
    }
}

/// The loop, then the checks after it. The test on `next.i` only shows termination to the prover:
/// it always holds (proved below, `lex_step_progress`), so the last branch is never taken.
pub open spec fn lex_run(c: Seq<u8>, st: LexState) -> LexResult
    decreases c.len() - st.i,
{
    if 0 <= st.i < c.len() {
        match lex_step(c, st) {
            LexStep::Fail(e, d) => LexResult::Error(e, d),
            LexStep::Go(next) => if st.i < next.i <= c.len() { lex_run(c, next) } else { LexResult::Error(0xFF, 0) },
        }
    } else {
        lex_finish(st)
    }
}

pub open spec fn lex_init() -> LexState {
    LexState {
        i: 0,
        segs: Seq::<Seq<Seq<u8>>>::empty(),
        seg: Seq::<Seq<u8>>::empty(),
        tok: Seq::<u8>::empty(),
        in_tok: false,
        quoted: false,
        q: None,
        expand: false,
    }
}

/// LEX(c)
pub open spec fn lex(c: Seq<u8>) -> LexResult {
    lex_run(c, lex_init())
}

pub proof fn skip_digits_ge(c: Seq<u8>, j: int)
    ensures
        skip_digits(c, j) >= j,
        0 <= j <= c.len() ==> skip_digits(c, j) <= c.len(),
    decreases c.len() - j,
{
    if 0 <= j < c.len() && digit(c[j]) { skip_digits_ge(c, j + 1); }
}

pub proof fn skip_blanks_ge(c: Seq<u8>, j: int)
    ensures
        skip_blanks(c, j) >= j,
        0 <= j <= c.len() ==> skip_blanks(c, j) <= c.len(),
    decreases c.len() - j,
{
    if 0 <= j < c.len() && (c[j] == 0x20 || c[j] == 0x09) { skip_blanks_ge(c, j + 1); }
}

pub proof fn redir_progress(c: Seq<u8>, s: int, allow_fd: bool)
    requires
        0 <= s < c.len(),
    ensures
        redir(c, s, allow_fd) matches Some(j) ==> s < j <= c.len(),
{
    skip_digits_ge(c, s + 2);
    skip_blanks_ge(c, s + 1);
    skip_blanks_ge(c, s + 2);
}

/// Every iteration of the lexer loop moves forward and stays inside the command.
pub proof fn lex_step_progress(c: Seq<u8>, st: LexState)
    requires
        0 <= st.i < c.len(),
    ensures
        lex_step(c, st) matches LexStep::Go(next) ==> st.i < next.i <= c.len(),
{
    redir_progress(c, st.i, true);
    if st.i + 1 < c.len() { redir_progress(c, st.i + 1, false); }
}

// ---------------------------------------------------------------- section 7.3: caps on a successful lex

pub open spec fn token_count(segs: Seq<Seq<Seq<u8>>>) -> int
    decreases segs.len(),
{
    if segs.len() == 0 { 0 } else { token_count(segs.drop_last()) + segs.last().len() }
}

/// LIMITS(segs)
pub open spec fn lex_within_caps(segs: Seq<Seq<Seq<u8>>>) -> bool {
    segs.len() <= 64 && token_count(segs) <= 512
}

// ---------------------------------------------------------------- section 7: request decoding

pub open spec fn rd_u16(b: Seq<u8>, p: int) -> Option<(int, int)> {
    if p + 2 <= b.len() { Some((b[p] * 256 + b[p + 1], p + 2)) } else { None }
}

pub open spec fn rd_bytes(b: Seq<u8>, p: int) -> Option<(Seq<u8>, int)> {
    match rd_u16(b, p) {
        None => None,
        Some((n, q)) => if q + n <= b.len() { Some((b.subrange(q, q + n), q + n)) } else { None },
    }
}

pub open spec fn rd_items(b: Seq<u8>, p: int, n: int) -> Option<(Seq<Seq<u8>>, int)>
    decreases n,
{
    if n <= 0 {
        Some((Seq::<Seq<u8>>::empty(), p))
    } else {
        match rd_bytes(b, p) {
            None => None,
            Some((x, q)) => match rd_items(b, q, n - 1) {
                None => None,
                Some((rest, e)) => Some((seq![x] + rest, e)),
            },
        }
    }
}

pub open spec fn rd_list(b: Seq<u8>, p: int) -> Option<(Seq<Seq<u8>>, int)> {
    match rd_u16(b, p) {
        None => None,
        Some((n, q)) => rd_items(b, q, n),
    }
}

pub struct PathReq {
    pub path: Seq<u8>,
    pub pol: Policy,
}

/// Payload of opcode 0x01; None is MALFORMED. The payload starts after the opcode byte.
pub open spec fn parse_path(b: Seq<u8>) -> Option<PathReq> {
    match rd_bytes(b, 1) { None => None, Some((path, p1)) =>
    match rd_list(b, p1) { None => None, Some((protected, p2)) =>
    match rd_list(b, p2) { None => None, Some((safe, p3)) =>
    match rd_list(b, p3) { None => None, Some((global_deny, p4)) =>
    match rd_list(b, p4) { None => None, Some((global_allow_override, p5)) =>
    match rd_list(b, p5) { None => None, Some((allow, p6)) =>
    match rd_list(b, p6) { None => None, Some((deny, p7)) =>
        if p7 == b.len() {
            Some(PathReq { path, pol: Policy { protected, safe, global_deny, global_allow_override, allow, deny } })
        } else {
            None
        }
    }}}}}}}
}

/// Payload of opcode 0x02; None is MALFORMED.
pub open spec fn parse_cmd(b: Seq<u8>) -> Option<Seq<u8>> {
    match rd_bytes(b, 1) {
        None => None,
        Some((cmd, p)) => if p == b.len() { Some(cmd) } else { None },
    }
}

pub struct AggReq {
    pub cmd: Seq<u8>,
    pub raw_secret_hit: bool,
    pub cls: Seq<u8>,
}

/// Payload of opcode 0x03; None is MALFORMED.
pub open spec fn parse_agg(b: Seq<u8>) -> Option<AggReq> {
    match rd_bytes(b, 1) {
        None => None,
        Some((cmd, p)) => if p + 3 <= b.len() && b[p] <= 1 {
            let n = b[p + 1] * 256 + b[p + 2];
            let cls = b.subrange(p + 3, b.len() as int);
            if n == cls.len() && (forall|k: int| 0 <= k < cls.len() ==> #[trigger] cls[k] <= 5) {
                Some(AggReq { cmd, raw_secret_hit: b[p] == 1, cls })
            } else {
                None
            }
        } else {
            None
        },
    }
}

pub open spec fn each_at_most_256(l: Seq<Seq<u8>>) -> bool {
    forall|i: int| 0 <= i < l.len() ==> (#[trigger] l[i]).len() <= 256
}

/// Input caps of section 7.3 for opcode 0x01.
pub open spec fn path_req_within_caps(r: PathReq) -> bool {
    &&& r.path.len() <= 4096
    &&& each_at_most_256(r.pol.protected)
    &&& each_at_most_256(r.pol.safe)
    &&& each_at_most_256(r.pol.global_deny)
    &&& each_at_most_256(r.pol.global_allow_override)
    &&& each_at_most_256(r.pol.allow)
    &&& each_at_most_256(r.pol.deny)
    &&& r.pol.protected.len() + r.pol.global_deny.len() + r.pol.global_allow_override.len()
        + r.pol.allow.len() + r.pol.deny.len() <= 256
    &&& r.pol.safe.len() <= 32
}

pub open spec fn agg_req_within_caps(r: AggReq) -> bool {
    r.cmd.len() <= 24576 && r.cls.len() <= 64
}

pub open spec fn each_utf8(l: Seq<Seq<u8>>) -> bool {
    forall|i: int| 0 <= i < l.len() ==> valid_utf8(#[trigger] l[i])
}

/// Bytes 0x20..0x7E only, and no `A..Z`.
pub open spec fn safe_entry_ok(e: Seq<u8>) -> bool {
    forall|i: int| 0 <= i < e.len() ==> 0x20 <= #[trigger] e[i] <= 0x7E && !(0x41 <= e[i] <= 0x5A)
}

/// Section 5.1; the negation is BAD_POLICY.
pub open spec fn policy_ok(pol: Policy) -> bool {
    &&& each_utf8(pol.protected)
    &&& each_utf8(pol.global_deny)
    &&& each_utf8(pol.global_allow_override)
    &&& each_utf8(pol.allow)
    &&& each_utf8(pol.deny)
    &&& forall|i: int| 0 <= i < pol.safe.len() ==> safe_entry_ok(#[trigger] pol.safe[i])
}

/// The seven response fields of opcode 0x03 (section 7.6).
pub struct Verdict {
    pub decision: u8,
    pub tier: u8,
    pub deny_kind: u8,
    pub cause: u8,
    pub lex_code: u8,
    pub decisive: u16,
}

} // verus!
