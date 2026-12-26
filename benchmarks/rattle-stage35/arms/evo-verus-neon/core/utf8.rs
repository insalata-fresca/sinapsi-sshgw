use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::unicode_table::{lower_u16, lower_u16_exec};

verus! {

/// Decode one UTF-8 scalar at `i`, matching `utf8_decode_step(s@, i as int)`.
pub fn utf8_decode_step_exec(s: &[u8], i: usize) -> (res: Option<(u32, usize)>)
    requires
        i < s@.len(),
    ensures
        match (res, utf8_decode_step(s@, i as int)) {
            (Some((c1, step1)), Some((c2, step2))) =>
                c1 == c2 && step1 as int == step2
                    && 1 <= step1 && i + step1 <= s@.len()
                    && c1 <= 0x10FFFFu32,
            (None, None) => true,
            _ => false,
        },
{
    let n = s.len();
    let b0 = s[i];
    if b0 <= 0x7Fu8 {
        Some((b0 as u32, 1))
    } else if 0xC2u8 <= b0 && b0 <= 0xDFu8 {
        if n - i >= 2 {
            let b1 = s[i + 1];
            if 0x80u8 <= b1 && b1 <= 0xBFu8 {
                let c: u32 = ((b0 - 0xC0u8) as u32) * 64u32 + ((b1 - 0x80u8) as u32);
                Some((c, 2))
            } else {
                None
            }
        } else {
            None
        }
    } else if b0 == 0xE0u8 {
        if n - i >= 3 {
            let b1 = s[i + 1];
            let b2 = s[i + 2];
            if (0xA0u8 <= b1 && b1 <= 0xBFu8) && (0x80u8 <= b2 && b2 <= 0xBFu8) {
                let c: u32 = ((b1 - 0x80u8) as u32) * 64u32 + ((b2 - 0x80u8) as u32);
                Some((c, 3))
            } else {
                None
            }
        } else {
            None
        }
    } else if (0xE1u8 <= b0 && b0 <= 0xECu8) || (0xEEu8 <= b0 && b0 <= 0xEFu8) {
        if n - i >= 3 {
            let b1 = s[i + 1];
            let b2 = s[i + 2];
            if (0x80u8 <= b1 && b1 <= 0xBFu8) && (0x80u8 <= b2 && b2 <= 0xBFu8) {
                let c: u32 = ((b0 - 0xE0u8) as u32) * 4096u32
                    + ((b1 - 0x80u8) as u32) * 64u32
                    + ((b2 - 0x80u8) as u32);
                Some((c, 3))
            } else {
                None
            }
        } else {
            None
        }
    } else if b0 == 0xEDu8 {
        if n - i >= 3 {
            let b1 = s[i + 1];
            let b2 = s[i + 2];
            if (0x80u8 <= b1 && b1 <= 0x9Fu8) && (0x80u8 <= b2 && b2 <= 0xBFu8) {
                let c: u32 = ((b0 - 0xE0u8) as u32) * 4096u32
                    + ((b1 - 0x80u8) as u32) * 64u32
                    + ((b2 - 0x80u8) as u32);
                Some((c, 3))
            } else {
                None
            }
        } else {
            None
        }
    } else if b0 == 0xF0u8 {
        if n - i >= 4 {
            let b1 = s[i + 1];
            let b2 = s[i + 2];
            let b3 = s[i + 3];
            if (0x90u8 <= b1 && b1 <= 0xBFu8)
                && (0x80u8 <= b2 && b2 <= 0xBFu8)
                && (0x80u8 <= b3 && b3 <= 0xBFu8)
            {
                let c: u32 = ((b1 - 0x80u8) as u32) * 4096u32
                    + ((b2 - 0x80u8) as u32) * 64u32
                    + ((b3 - 0x80u8) as u32);
                Some((c, 4))
            } else {
                None
            }
        } else {
            None
        }
    } else if 0xF1u8 <= b0 && b0 <= 0xF3u8 {
        if n - i >= 4 {
            let b1 = s[i + 1];
            let b2 = s[i + 2];
            let b3 = s[i + 3];
            if (0x80u8 <= b1 && b1 <= 0xBFu8)
                && (0x80u8 <= b2 && b2 <= 0xBFu8)
                && (0x80u8 <= b3 && b3 <= 0xBFu8)
            {
                let c: u32 = ((b0 - 0xF0u8) as u32) * 262144u32
                    + ((b1 - 0x80u8) as u32) * 4096u32
                    + ((b2 - 0x80u8) as u32) * 64u32
                    + ((b3 - 0x80u8) as u32);
                Some((c, 4))
            } else {
                None
            }
        } else {
            None
        }
    } else if b0 == 0xF4u8 {
        if n - i >= 4 {
            let b1 = s[i + 1];
            let b2 = s[i + 2];
            let b3 = s[i + 3];
            if (0x80u8 <= b1 && b1 <= 0x8Fu8)
                && (0x80u8 <= b2 && b2 <= 0xBFu8)
                && (0x80u8 <= b3 && b3 <= 0xBFu8)
            {
                let c: u32 = ((b0 - 0xF0u8) as u32) * 262144u32
                    + ((b1 - 0x80u8) as u32) * 4096u32
                    + ((b2 - 0x80u8) as u32) * 64u32
                    + ((b3 - 0x80u8) as u32);
                Some((c, 4))
            } else {
                None
            }
        } else {
            None
        }
    } else {
        None
    }
}

pub fn is_valid_utf8_exec(s: &[u8]) -> (ok: bool)
    ensures
        ok == is_valid_utf8(s@),
{
    let n = s.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == s@.len(),
            is_valid_utf8(s@) == is_valid_utf8_from(s@, i as int),
        decreases n - i,
    {
        match utf8_decode_step_exec(s, i) {
            Some((_, step)) => {
                i = i + step;
            }
            None => {
                return false;
            }
        }
    }
    true
}

pub proof fn lemma_lower_units_concat(a: Seq<u16>, b: Seq<u16>)
    ensures
        lower_units_spec(a + b) =~= lower_units_spec(a) + lower_units_spec(b),
{
}

pub fn key_exec(s: &[u8]) -> (k: Vec<u16>)
    requires
        is_valid_utf8(s@),
    ensures
        k@ == key_spec(s@),
        k@.len() <= s@.len(),
{
    let n = s.len();
    let mut out: Vec<u16> = Vec::new();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == s@.len(),
            is_valid_utf8_from(s@, i as int),
            out@.len() <= i,
            key_spec(s@) =~= out@ + lower_units_spec(units_from(s@, i as int)),
        decreases n - i,
    {
        let (c, step) = match utf8_decode_step_exec(s, i) {
            Some(pair) => pair,
            None => {
                proof { assert(false); }
                return out;
            }
        };
        let ghost prev_out = out@;
        let ghost rest_units = units_from(s@, (i + step) as int);
        if c <= 0xFFFFu32 {
            let u = lower_u16_exec(c as u16);
            out.push(u);
            proof {
                let su = scalar_to_units(c);
                assert(su =~= seq![c as u16]);
                assert(units_from(s@, i as int) =~= su + rest_units);
                lemma_lower_units_concat(su, rest_units);
                assert(lower_units_spec(su) =~= seq![u]);
                assert(out@ =~= prev_out + seq![u]);
                assert(out@ + lower_units_spec(rest_units) =~= prev_out + lower_units_spec(units_from(s@, i as int)));
            }
        } else {
            let cp = c - 0x10000u32;
            let hi = (0xD800u32 + cp / 1024u32) as u16;
            let lo = (0xDC00u32 + cp % 1024u32) as u16;
            let lhi = lower_u16_exec(hi);
            let llo = lower_u16_exec(lo);
            out.push(lhi);
            out.push(llo);
            proof {
                assert(step == 4);
                let su = scalar_to_units(c);
                assert(su =~= seq![hi, lo]);
                assert(units_from(s@, i as int) =~= su + rest_units);
                lemma_lower_units_concat(su, rest_units);
                assert(lower_units_spec(su) =~= seq![lhi, llo]);
                assert(out@ =~= prev_out + seq![lhi, llo]);
                assert(out@ + lower_units_spec(rest_units) =~= prev_out + lower_units_spec(units_from(s@, i as int)));
            }
        }
        i = i + step;
    }
    proof {
        assert(units_from(s@, n as int) =~= Seq::empty());
        assert(lower_units_spec(Seq::empty()) =~= Seq::empty());
        assert(key_spec(s@) =~= out@);
    }
    out
}

pub fn is_blank_scalar_exec(c: u32) -> (b: bool)
    ensures
        b == is_blank_scalar(c),
{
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

pub fn is_blank_exec(s: &[u8]) -> (b: bool)
    requires
        is_valid_utf8(s@),
    ensures
        b == is_blank_spec(s@),
{
    let n = s.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == s@.len(),
            is_valid_utf8_from(s@, i as int),
            is_blank_spec(s@) == is_blank_from(s@, i as int),
        decreases n - i,
    {
        match utf8_decode_step_exec(s, i) {
            Some((c, step)) => {
                if !is_blank_scalar_exec(c) {
                    return false;
                }
                i = i + step;
            }
            None => {
                proof { assert(false); }
                return false;
            }
        }
    }
    true
}

/// Lemmas showing UTF-8 validity is preserved under splitting at ASCII `/` and concatenating valid UTF-8.
pub proof fn lemma_utf8_concat_from(a: Seq<u8>, b: Seq<u8>, i: int)
    requires
        0 <= i <= a.len(),
        is_valid_utf8_from(a, i),
        is_valid_utf8(b),
    ensures
        is_valid_utf8_from(a + b, i),
    decreases a.len() - i,
{
    let ab = a + b;
    if i == a.len() {
        lemma_utf8_shift(a, b, 0);
    } else {
        match utf8_decode_step(a, i) {
            Some((c, step)) => {
                assert(utf8_decode_step(ab, i) == Some((c, step)));
                lemma_utf8_concat_from(a, b, i + step);
            }
            None => {
                assert(false);
            }
        }
    }
}

proof fn lemma_utf8_shift(a: Seq<u8>, b: Seq<u8>, j: int)
    requires
        0 <= j <= b.len(),
        is_valid_utf8_from(b, j),
    ensures
        is_valid_utf8_from(a + b, a.len() + j),
    decreases b.len() - j,
{
    let ab = a + b;
    if j == b.len() {
    } else {
        match utf8_decode_step(b, j) {
            Some((c, step)) => {
                assert(utf8_decode_step(ab, a.len() + j) == Some((c, step)));
                lemma_utf8_shift(a, b, j + step);
            }
            None => {
                assert(false);
            }
        }
    }
}

pub proof fn lemma_utf8_concat(a: Seq<u8>, b: Seq<u8>)
    requires
        is_valid_utf8(a),
        is_valid_utf8(b),
    ensures
        is_valid_utf8(a + b),
{
    lemma_utf8_concat_from(a, b, 0);
}

pub proof fn lemma_utf8_slash()
    ensures
        is_valid_utf8(seq![b'/']),
{
    let s = seq![b'/'];
    assert(utf8_decode_step(s, 0) == Some((b'/' as u32, 1)));
    assert(is_valid_utf8_from(s, 1));
}

pub proof fn lemma_utf8_empty()
    ensures
        is_valid_utf8(Seq::empty()),
{
}

/// If `is_valid_utf8_from(s, i)` and `s[k] == b'/'` for `i <= k`, then `s.subrange(i, k)` is valid UTF-8
/// and `is_valid_utf8_from(s, k + 1)` holds (because `/` is ASCII 0x2F and cannot appear inside a multi-byte sequence).
pub proof fn lemma_utf8_split_at_slash(s: Seq<u8>, i: int, k: int)
    requires
        0 <= i <= k < s.len(),
        is_valid_utf8_from(s, i),
        s[k] == b'/',
        forall|m: int| i <= m < k ==> s[m] != b'/',
    ensures
        is_valid_utf8(s.subrange(i, k)),
        is_valid_utf8_from(s, k + 1),
    decreases k - i,
{
    let sub = s.subrange(i, k);
    if i == k {
        assert(sub =~= Seq::empty());
        assert(utf8_decode_step(s, k) == Some((b'/' as u32, 1)));
    } else {
        match utf8_decode_step(s, i) {
            Some((c, step)) => {
                // Continuation bytes are in 0x80..=0xBF, never b'/' (0x2F)
                assert(i + step <= k);
                lemma_utf8_split_at_slash(s, i + step, k);
                let head = s.subrange(i, i + step);
                let tail = s.subrange(i + step, k);
                assert(sub =~= head + tail);
                assert(utf8_decode_step(head, 0) == Some((c, step)));
                assert(is_valid_utf8_from(head, step));
                assert(is_valid_utf8(head));
                lemma_utf8_concat(head, tail);
            }
            None => {
                assert(false);
            }
        }
    }
}

pub proof fn lemma_utf8_suffix_valid(s: Seq<u8>, i: int)
    requires
        0 <= i <= s.len(),
        is_valid_utf8_from(s, i),
    ensures
        is_valid_utf8(s.subrange(i, s.len() as int)),
    decreases s.len() - i,
{
    let sub = s.subrange(i, s.len() as int);
    if i == s.len() {
        assert(sub =~= Seq::empty());
    } else {
        match utf8_decode_step(s, i) {
            Some((c, step)) => {
                lemma_utf8_suffix_valid(s, i + step);
                let head = s.subrange(i, i + step);
                let tail = s.subrange(i + step, s.len() as int);
                assert(sub =~= head + tail);
                assert(utf8_decode_step(head, 0) == Some((c, step)));
                assert(is_valid_utf8_from(head, step));
                lemma_utf8_concat(head, tail);
            }
            None => {
                assert(false);
            }
        }
    }
}

} // verus!
