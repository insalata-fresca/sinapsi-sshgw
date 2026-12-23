//! Formal definitions of the notions that the specification names in sections
//! 3, 4, 5.2 (PROT), 6.1 and 7: UTF-8, UNITS, LOWER, KEY, blank, MATCH, PROT,
//! LEX and the request encoding. Written from the prose, not from the core.
//!
//! The const parameters only size arrays and loops. Every definition asserts
//! that its input fits, so a size that is too small fails a proof instead of
//! weakening it.

use crate::lower_table::{ROWS, TABLE};

/// `for i in a..b`, spelled as a `while` loop, which is cheaper to unwind.
/// The body has no `continue`.
macro_rules! each {
    ($i:ident in $a:tt..$b:tt $body:block) => {
        let mut $i = $a;
        while $i < $b {
            $body
            $i = $crate::defs::succ($i);
        }
    };
}
pub(crate) use each;

pub fn succ(i: usize) -> usize {
    i + 1
}

/// A byte string: `len` bytes of `buf` from `off`.
#[derive(Clone, Copy)]
pub struct Bytes<'a> {
    pub buf: &'a [u8],
    pub off: usize,
    pub len: usize,
}

impl<'a> Bytes<'a> {
    pub fn all(buf: &'a [u8]) -> Self {
        Bytes { buf, off: 0, len: buf.len() }
    }
    pub fn at(&self, i: usize) -> u8 {
        assert!(i < self.len);
        self.buf[self.off + i]
    }
}

// ---------------------------------------------------------------- section 3

/// The scalar encoded at position `i` of `s` and its length in bytes, or
/// `None` if no well-formed sequence of RFC 3629 starts there.
pub fn scalar_at(s: &Bytes, i: usize) -> Option<(u32, usize)> {
    let b0 = s.at(i) as u32;
    if b0 < 0x80 {
        return Some((b0, 1));
    }
    let (n, lead, min) = if b0 >> 5 == 0b110 {
        (2, b0 & 0x1F, 0x80)
    } else if b0 >> 4 == 0b1110 {
        (3, b0 & 0x0F, 0x800)
    } else if b0 >> 3 == 0b11110 {
        (4, b0 & 0x07, 0x1_0000)
    } else {
        return None;
    };
    if n > s.len - i {
        return None;
    }
    let mut c = lead;
    each!(k in 1..4 {
        if k < n {
            let b = s.at(i + k) as u32;
            if b >> 6 != 0b10 {
                return None;
            }
            c = c << 6 | (b & 0x3F);
        }
    });
    let shortest = c >= min;
    let surrogate = c >= 0xD800 && c <= 0xDFFF;
    if shortest && !surrogate && c <= 0x10_FFFF {
        Some((c, n))
    } else {
        None
    }
}

/// `LOWER(u)`, literally: U+0130 and surrogates are fixed, a listed unit maps
/// to the second column, every other unit is unchanged.
pub fn lower_by_table(u: u16) -> u16 {
    if u == 0x0130 || (u >= 0xD800 && u <= 0xDFFF) {
        return u;
    }
    let mut r = u;
    each!(i in 0..ROWS {
        if TABLE[i].0 == u {
            r = TABLE[i].1;
        }
    });
    r
}

/// `LOWER(u)` in compact form. Harness `lower_is_the_table` proves it equal to
/// `lower_by_table` for all 65,536 units, so the two are interchangeable.
pub fn lower(u: u16) -> u16 {
    crate::lower::lower(u)
}

/// A sequence of at most `U` UTF-16 units.
#[derive(Clone, Copy)]
pub struct Units<const U: usize> {
    pub u: [u16; U],
    pub n: usize,
}

/// `(KEY(s), true)`, or `(_, false)` if `s` is not valid UTF-8. `s` is shorter
/// than `U`. (A pair keeps constant input constant for CBMC; an `Option` does not.)
pub fn key<const U: usize>(s: &Bytes) -> (Units<U>, bool) {
    assert!(s.len < U);
    let mut k = Units { u: [0; U], n: 0 };
    let mut next = 0;
    let mut valid = true;
    each!(i in 0..U {
        if valid && i < s.len && i == next && s.at(i) < 0x80 {
            // The commonest case first: an ASCII byte is a scalar of its own.
            k.u[k.n] = lower(s.at(i) as u16);
            k.n += 1;
            next = i + 1;
        } else if valid && i < s.len && i == next {
            if let Some((c, bytes)) = scalar_at(s, i) {
                next = i + bytes;
                if c <= 0xFFFF {
                    k.u[k.n] = lower(c as u16);
                    k.n += 1;
                } else {
                    // LOWER leaves surrogates unchanged.
                    k.u[k.n] = (0xD800 + ((c - 0x1_0000) >> 10)) as u16;
                    k.u[k.n + 1] = (0xDC00 + ((c - 0x1_0000) & 0x3FF)) as u16;
                    k.n += 2;
                }
            } else {
                valid = false;
            }
        }
    });
    (k, valid)
}

/// `(valid UTF-8, blank)`.
pub fn utf8_and_blank<const M: usize>(s: &Bytes) -> (bool, bool) {
    assert!(s.len <= M);
    let (mut valid, mut blank) = (true, true);
    let mut next = 0;
    each!(i in 0..M {
        if valid && i < s.len && i == next {
            let (c, bytes) = scalar_at(s, i).unwrap_or((0, 0));
            valid = bytes != 0;
            next = i + bytes;
            let white = (c >= 0x0009 && c <= 0x000D)
                || c == 0x0020
                || c == 0x0085
                || c == 0x00A0
                || c == 0x1680
                || (c >= 0x2000 && c <= 0x200A)
                || c == 0x2028
                || c == 0x2029
                || c == 0x202F
                || c == 0x205F
                || c == 0x3000;
            blank = blank && white;
        }
    });
    (valid, blank)
}

// ---------------------------------------------------------------- section 4

const LF: u16 = 0x0A;
const SLASH: u16 = 0x2F;
const STAR: u16 = 0x2A;
const QMARK: u16 = 0x3F;

/// A key `k` with `k.n < U <= 64` and sets of its positions, one bit each.
pub struct Subject<const U: usize> {
    pub k: Units<U>,
    /// `k[j]` exists and is not `/`, respectively not `LF`.
    not_slash: u64,
    not_lf: u64,
    /// Positions `j` where a match may end. Rule 1: `k[j..]` is empty. Rule 2:
    /// `k[j..]` is exactly one `LF`.
    end: u64,
}

pub fn subject<const U: usize>(k: &Units<U>) -> Subject<U> {
    let n = k.n;
    assert!(n < U && U <= 64);
    let mut s = Subject { k: *k, not_slash: 0, not_lf: 0, end: 0 };
    each!(j in 0..U {
        let unit = k.u[j];
        s.not_slash |= ((j < n && unit != SLASH) as u64) << j;
        s.not_lf |= ((j < n && unit != LF) as u64) << j;
        s.end |= ((j == n || (j + 1 == n && unit == LF)) as u64) << j;
    });
    s
}

/// `MATCH` on keys. For each glob position `g`, bit `j` of `row` says: the
/// tokens that TOKENIZE reads from `glob[g..]` on match `k[j..]` up to one final
/// `LF`. The rows are computed from the end of the glob backwards.
pub fn matches<const G: usize, const U: usize>(glob: &Units<G>, s: &Subject<U>) -> bool {
    assert!(glob.n <= G);
    let mut after1 = 0; // the row of g + 1
    let mut after2 = 0; // the row of g + 2
    let mut above = G + 1;
    while above > 0 {
        above -= 1;
        let g = above;
        let mut row = 0;
        if g == glob.n {
            row = s.end;
        } else if g < glob.n && after1 | after2 != 0 {
            // (Where no shorter rest matches, `row` stays empty.)
            let token = glob.u[g];
            let double = token == STAR && g + 1 < glob.n && glob.u[g + 1] == STAR;
            if token == STAR {
                // Any number of passing units, then the rest of the glob.
                let (pass, rest) = if double { (s.not_lf, after2) } else { (s.not_slash, after1) };
                // Closure by doubling: after round `r`, `row` allows up to 2^(r+1) - 1
                // passing units and `run` marks 2^(r+1) passing units in a row.
                row = rest;
                let mut run = pass;
                each!(r in 0..6 {
                    row |= run & (row >> (1 << r));
                    run &= run >> (1 << r);
                });
            } else {
                // One passing unit, then the rest of the glob.
                let mut pass = 0;
                if token == QMARK {
                    pass = s.not_slash;
                } else {
                    each!(j in 0..U {
                        // Only positions where the rest matches behind the unit count.
                        if (after1 >> 1) >> j & 1 == 1 && j < s.k.n && s.k.u[j] == token {
                            pass |= 1 << j;
                        }
                    });
                }
                row = pass & (after1 >> 1);
            }
        }
        after2 = after1;
        after1 = row;
    }
    after1 & 1 == 1
}

// ---------------------------------------------------------- sections 5 and 7

/// Lists in wire order (section 7.4).
pub const PROTECTED: usize = 0;
pub const SAFE: usize = 1;
pub const GLOBAL_DENY: usize = 2;
pub const GLOBAL_ALLOW_OVERRIDE: usize = 3;
pub const ALLOW: usize = 4;
pub const DENY: usize = 5;

/// A decoded `EvaluatePathPolicy` request with at most `E` list entries.
#[derive(Clone, Copy)]
pub struct Request<'a, const E: usize> {
    pub path: Bytes<'a>,
    /// Declared number of entries of each list.
    pub count: [usize; 6],
    /// List and content of each entry, in wire order.
    pub list: [usize; E],
    pub entry: [Bytes<'a>; E],
    pub entries: usize,
}

fn u16_at(body: &[u8], at: usize) -> Option<usize> {
    if at + 2 <= body.len() {
        Some(256 * body[at] as usize + body[at + 1] as usize)
    } else {
        None
    }
}

/// Decodes the payload of opcode `0x01`; `None` means malformed. The payload
/// is a row of items, each a count or an entry, with at least two bytes each;
/// `T` bounds their number.
pub fn decode_policy<const E: usize, const T: usize>(body: &[u8]) -> Option<Request<'_, E>> {
    let path_len = u16_at(body, 1)?;
    let mut at = 3 + path_len;
    let path = Bytes { buf: body, off: 3, len: path_len };
    let mut r = Request { path, count: [0; 6], list: [0; E], entry: [path; E], entries: 0 };
    let mut lists = 0; // counts read
    let mut left = 0; // entries left in list `lists - 1`
    let mut malformed = false;
    each!(step in 0..T {
        if !malformed && (lists < 6 || left > 0) {
            if let Some(v) = u16_at(body, at) {
                at += 2;
                if left == 0 {
                    r.count[lists] = v;
                    left = v;
                    lists += 1;
                } else if at + v > body.len() {
                    malformed = true;
                } else {
                    if r.entries < E {
                        r.list[r.entries] = lists - 1;
                        r.entry[r.entries] = Bytes { buf: body, off: at, len: v };
                    }
                    r.entries += 1;
                    at += v;
                    left -= 1;
                }
            } else {
                malformed = true;
            }
        }
    });
    if malformed {
        return None;
    }
    assert!(lists == 6 && left == 0); // T is large enough
    if at != body.len() {
        return None;
    }
    assert!(r.entries <= E);
    Some(r)
}

/// The lists of section 5.1 with every entry as units: the key of a glob, the
/// ASCII units of a `safe` entry.
pub struct Policy<const E: usize, const G: usize> {
    pub count: [usize; 6],
    pub list: [usize; E],
    pub units: [Units<G>; E],
    pub entries: usize,
}

impl<const E: usize> Request<'_, E> {
    /// The second value is false for `BAD_POLICY`: a glob that is not valid UTF-8, or a `safe` entry
    /// with a byte outside `0x20..0x7E` or in `A..Z`.
    pub fn policy<const G: usize>(&self) -> (Policy<E, G>, bool) {
        let mut q = Policy {
            count: self.count,
            list: self.list,
            units: [Units { u: [0; G], n: 0 }; E],
            entries: self.entries,
        };
        let mut bad = false;
        each!(i in 0..E {
            let e = self.entry[i];
            if i < self.entries && self.list[i] == SAFE {
                assert!(e.len <= G);
                each!(j in 0..G {
                    if j < e.len {
                        let b = e.at(j);
                        bad = bad || b < 0x20 || b > 0x7E || (b >= b'A' && b <= b'Z');
                        q.units[i].u[j] = b as u16;
                    }
                });
                q.units[i].n = e.len;
            } else if i < self.entries {
                let (k, valid) = key::<G>(&e);
                q.units[i] = k;
                bad = bad || !valid;
            }
        });
        (q, !bad)
    }
}

impl<const E: usize, const G: usize> Policy<E, G> {
    /// `ANY(list, s)` for each list of globs, given `a = KEY(s)`, and
    /// `ANY(protected, t)`, given `b = KEY(t)`.
    pub fn any<const U: usize>(&self, a: &Units<U>, b: &Units<U>) -> ([bool; 6], bool) {
        let (a, b) = (subject(a), subject(b));
        let (mut hit_a, mut hit_b) = ([false; 6], false);
        each!(i in 0..E {
            if i < self.entries && self.list[i] != SAFE {
                hit_a[self.list[i]] |= matches(&self.units[i], &a);
                if self.list[i] == PROTECTED {
                    hit_b |= matches(&self.units[i], &b);
                }
            }
        });
        (hit_a, hit_b)
    }

    /// `KEY(s)` equals some `safe` entry read as ASCII units.
    pub fn is_safe<const U: usize>(&self, k: &Units<U>) -> bool {
        let mut safe = false;
        each!(i in 0..E {
            if i < self.entries && self.list[i] == SAFE && self.units[i].n == k.n {
                let mut equal = true;
                each!(j in 0..U {
                    equal = equal && (j >= k.n || k.u[j] == self.units[i].u[j]);
                });
                safe = safe || equal;
            }
        });
        safe
    }

    /// `PROT(s)`, given `k = KEY(s)` and `any = ANY(protected, s)`.
    pub fn prot<const U: usize>(&self, k: &Units<U>, any: bool) -> bool {
        !self.is_safe(k) && any
    }
}

// -------------------------------------------------------------- section 6.1

pub const LEXED: u8 = 0x00;
pub const PATH_EXPANSION: u8 = 0x0B;

/// Result of `LEX`. On success `text[..bytes]` holds the bytes of all tokens
/// one after the other. Counters are `u8`, which holds for `M < 256`.
#[derive(Clone, Copy)]
pub struct Lex<const M: usize> {
    pub code: u8,
    pub detail: u8,
    pub text: [u8; M],
    pub bytes: u8,
    /// Token of each byte of `text`.
    pub owner: [u8; M],
    /// Start in `text`, length and segment of each token.
    pub start: [u8; M],
    pub len: [u8; M],
    pub seg: [u8; M],
    pub tokens: u8,
    /// Number of tokens and first token of each segment.
    pub size: [u8; M],
    pub first: [u8; M],
    pub segments: u8,
}

/// `BOUND(j)`.
fn bound(c: &Bytes, j: usize) -> bool {
    j == c.len || c.at(j) == b' ' || c.at(j) == b'\t' || c.at(j) == b'|'
}

/// The two scans of `REDIR`, tabulated for every start position `i < n`.
struct Scans<const M: usize> {
    /// End `j` of the run of digits that starts at `i`; 0 if there is no digit
    /// at `i` or `BOUND(j)` fails.
    digits: [u8; M],
    /// Position after blanks and `/dev/null` read from `i`; 0 if the device
    /// path is not there or `BOUND` fails behind it.
    device: [u8; M],
}

fn scans<const M: usize>(c: &Bytes) -> Scans<M> {
    let n = c.len;
    let device = b"/dev/null";
    let digit = |i: usize| c.at(i) >= b'0' && c.at(i) <= b'9';
    let mut t = Scans { digits: [0; M], device: [0; M] };
    let mut above = M;
    while above > 0 {
        above -= 1;
        let i = above;
        if i < n {
            if digit(i) {
                if i + 1 < n && digit(i + 1) {
                    t.digits[i] = t.digits[i + 1];
                } else if bound(c, i + 1) {
                    t.digits[i] = i as u8 + 1;
                }
            }
            if c.at(i) == b' ' || c.at(i) == b'\t' {
                if i + 1 < n {
                    t.device[i] = t.device[i + 1];
                }
            } else if i + 9 <= n {
                let mut same = true;
                each!(x in 0..9 {
                    same = same && c.at(i + x) == device[x];
                });
                if same && bound(c, i + 9) {
                    t.device[i] = i as u8 + 9;
                }
            }
        }
    }
    t
}

/// `REDIR(c, s, allowFD)`: the position after the redirection, or 0 for fail.
fn redir<const M: usize>(c: &Bytes, t: &Scans<M>, s: usize, allow_fd: bool) -> u8 {
    let n = c.len;
    let i = s + 1;
    if i >= n {
        0
    } else if c.at(i) == b'&' {
        if allow_fd && i + 1 < n { t.digits[i + 1] } else { 0 }
    } else if c.at(i) == b'>' {
        if i + 1 < n { t.device[i + 1] } else { 0 }
    } else {
        t.device[i]
    }
}

/// `LEX(c)`, following the pseudocode. The loop visits every position; one
/// that the pseudocode jumps over (`i := j`) lies below `resume`.
pub fn lex<const M: usize>(c: &Bytes) -> Lex<M> {
    let n = c.len;
    assert!(n <= M && M < 256);
    let t = scans::<M>(c);
    let mut o = Lex {
        code: 0,
        detail: 0,
        text: [0; M],
        bytes: 0,
        owner: [0; M],
        start: [0; M],
        len: [0; M],
        seg: [0; M],
        tokens: 0,
        size: [0; M],
        first: [0; M],
        segments: 0,
    };
    // `tok` is text[tok..o.bytes]; `other` says that it has a byte outside
    // '0'..'9'; `seg` has `in_seg` tokens so far.
    let (mut tok, mut other, mut in_seg) = (0u8, false, 0u8);
    let (mut in_tok, mut quoted) = (false, false);
    let mut q = 0u8; // 0 is NONE
    let mut expand = false;
    let mut resume = 0u8;
    macro_rules! end {
        () => {
            if in_tok {
                o.start[o.tokens as usize] = tok;
                o.len[o.tokens as usize] = o.bytes - tok;
                o.seg[o.tokens as usize] = o.segments;
                if in_seg == 0 {
                    o.first[o.segments as usize] = o.tokens;
                }
                o.tokens += 1;
                in_seg += 1;
            }
            tok = o.bytes;
            other = false;
            in_tok = false;
            quoted = false;
        };
    }
    macro_rules! append {
        ($b:expr) => {
            o.text[o.bytes as usize] = $b;
            o.owner[o.bytes as usize] = o.tokens;
            o.bytes += 1;
            other = other || $b < b'0' || $b > b'9';
        };
    }
    each!(i in 0..M {
        // An error ends the loop: later positions are not read.
        if i < n && i >= resume as usize && o.code == 0 {
            let b = c.at(i);
            let next = if i + 1 < n { c.at(i + 1) } else { 0 }; // 0 is no syntax
            if q != 0 {
                if q == b'"' && b == b'\\' && next == b'"' {
                    o.code = 0x01;
                } else if b == q {
                    q = 0;
                } else if q == b'"' && (b == b'$' || b == b'`') {
                    o.code = 0x02;
                    o.detail = b;
                } else {
                    if q == b'"' && b == b'\\' && next == b'\\' {
                        resume = i as u8 + 2; // the pair yields one backslash
                    }
                    append!(b);
                    in_tok = true;
                }
            } else if b == b'\'' || b == b'"' {
                q = b;
                in_tok = true;
                quoted = true;
            } else if b == b' ' || b == b'\t' {
                end!();
            } else if b == b'&' {
                resume = if next == b'>' { redir(c, &t, i + 1, false) } else { 0 };
                if resume != 0 {
                    end!();
                } else {
                    o.code = 0x03;
                }
            } else if b == b';' {
                o.code = 0x04;
            } else if b == b'|' {
                end!();
                if in_seg == 0 {
                    o.code = 0x05;
                } else {
                    o.size[o.segments as usize] = in_seg;
                    o.segments += 1;
                    in_seg = 0;
                }
            } else if b == b'>' {
                resume = if quoted || other { 0 } else { redir(c, &t, i, true) };
                if resume != 0 {
                    o.bytes = tok; // descriptor digits are dropped
                    in_tok = false;
                } else {
                    o.code = 0x06;
                }
            } else if b == b'#' && !in_tok {
                o.code = 0x07;
            } else if b == b'<' || b == b'(' || b == b')' || b == b'{' || b == b'}' || b == b'`'
                || b == b'$' || b == b'\\' || b == b'\n' || b == b'\r'
            {
                o.code = 0x08;
                o.detail = b;
            } else {
                if b == b'*' || b == b'?' || b == b'[' || (b == b'~' && (!in_tok || c.at(i - 1) == b'=')) {
                    expand = true;
                }
                append!(b);
                in_tok = true;
            }
        }
    });
    if o.code == 0 {
        if q != 0 {
            o.code = 0x09;
        } else {
            end!();
            if in_seg > 0 {
                o.size[o.segments as usize] = in_seg;
                o.segments += 1;
            } else if o.segments > 0 {
                o.code = 0x0A;
            }
            if o.code == 0 && expand {
                o.code = PATH_EXPANSION;
            }
        }
    }
    let _ = (tok, other, in_tok, quoted);
    o
}
