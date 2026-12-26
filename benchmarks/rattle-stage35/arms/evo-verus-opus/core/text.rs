// Executable UTF-8 decoding, KEY and blank (section 3).
use vstd::prelude::*;
use crate::defs::*;
use crate::lower_table::table_lower_x;

verus! {

pub open spec fn prepend<T>(done: Seq<T>, rest: Option<Seq<T>>) -> Option<Seq<T>> {
    match rest {
        None => None,
        Some(r) => Some(done + r),
    }
}

fn is_cont(b: u8) -> (r: bool)
    ensures r == cont(b),
{
    0x80 <= b && b <= 0xBF
}

/// One scalar at `p`; the width is 0 when the bytes are not well-formed.
fn first_scalar(s: &Vec<u8>, p: usize) -> (r: (u32, usize))
    requires
        p < s@.len(),
    ensures
        match utf8_first(s@.skip(p as int)) {
            None => r.1 == 0,
            Some((c, w)) => r.0 == c && r.1 == w && 1 <= w <= s@.len() - p,
        },
{
    let left = s.len() - p;
    let b0 = s[p];
    let ghost t = s@.skip(p as int);
    assert(t.len() == left);
    assert(forall|j: int| 0 <= j < left ==> t[j] == s@[p + j]);
    if b0 <= 0x7F {
        return (b0 as u32, 1);
    }
    if 0xC0 <= b0 && b0 <= 0xDF && left >= 2 && is_cont(s[p + 1]) {
        let c = (b0 as u32 - 0xC0) * 0x40 + (s[p + 1] as u32 - 0x80);
        return if c >= 0x80 { (c, 2) } else { (0, 0) };
    }
    if 0xE0 <= b0 && b0 <= 0xEF && left >= 3 && is_cont(s[p + 1]) && is_cont(s[p + 2]) {
        let c = (b0 as u32 - 0xE0) * 0x1000 + (s[p + 1] as u32 - 0x80) * 0x40 + (s[p + 2] as u32 - 0x80);
        return if c >= 0x800 && !(0xD800 <= c && c <= 0xDFFF) { (c, 3) } else { (0, 0) };
    }
    if 0xF0 <= b0 && b0 <= 0xF7 && left >= 4 && is_cont(s[p + 1]) && is_cont(s[p + 2]) && is_cont(s[p + 3]) {
        let c = (b0 as u32 - 0xF0) * 0x40000 + (s[p + 1] as u32 - 0x80) * 0x1000
            + (s[p + 2] as u32 - 0x80) * 0x40 + (s[p + 3] as u32 - 0x80);
        return if 0x10000 <= c && c <= 0x10FFFF { (c, 4) } else { (0, 0) };
    }
    (0, 0)
}

pub fn decode_utf8(s: &Vec<u8>) -> (r: Option<Vec<u32>>)
    ensures
        match r {
            None => scalars(s@) is None,
            Some(v) => scalars(s@) == Some(v@),
        },
{
    let mut out: Vec<u32> = Vec::new();
    let mut p: usize = 0;
    proof {
        assert(s@.skip(0) =~= s@);
        if let Some(r) = scalars(s@) { assert(out@ + r =~= r); }
    }
    while p < s.len()
        invariant
            p <= s@.len(),
            scalars(s@) == prepend(out@, scalars(s@.skip(p as int))),
        decreases s@.len() - p,
    {
        let (c, w) = first_scalar(s, p);
        if w == 0 {
            return None;
        }
        let ghost before = out@;
        out.push(c);
        proof {
            assert(s@.skip(p as int).skip(w as int) =~= s@.skip(p + w));
            if let Some(r) = scalars(s@.skip(p + w)) {
                assert(before + (seq![c] + r) =~= before.push(c) + r);
            }
        }
        p = p + w;
    }
    assert(s@.skip(p as int).len() == 0);
    assert(out@ + Seq::<u32>::empty() =~= out@);
    Some(out)
}

pub fn is_valid_utf8(s: &Vec<u8>) -> (r: bool)
    ensures r == valid_utf8(s@),
{
    decode_utf8(s).is_some()
}

fn lower_x(u: u16) -> (r: u16)
    ensures r == lower(u),
{
    if u == 0x0130 || (0xD800 <= u && u <= 0xDFFF) { u } else { table_lower_x(u) }
}

proof fn lower_all_push(us: Seq<u16>, u: u16)
    ensures lower_all(us.push(u)) == lower_all(us).push(lower(u)),
{
    assert(us.push(u).drop_last() =~= us);
}

/// KEY as UTF-16 units.
pub fn key_of(s: &Vec<u8>) -> (r: Vec<u16>)
    ensures r@ == key(s@),
{
    let mut out: Vec<u16> = Vec::new();
    let cs = match decode_utf8(s) {
        None => return out,
        Some(cs) => cs,
    };
    let mut i: usize = 0;
    let ghost mut us: Seq<u16> = Seq::empty();
    while i < cs.len()
        invariant
            i <= cs@.len(),
            scalars(s@) == Some(cs@),
            us == units(cs@.take(i as int)),
            out@ == lower_all(us),
        decreases cs@.len() - i,
    {
        let c = cs[i];
        assert(cs@.take(i + 1).drop_last() =~= cs@.take(i as int));
        if c <= 0xFFFF {
            out.push(lower_x(c as u16));
            proof {
                lower_all_push(us, c as u16);
                assert(us + units_of_scalar(c) =~= us.push(c as u16));
            }
        } else {
            let hi = 0xD800 + (c - 0x10000) / 0x400;
            let lo = 0xDC00 + (c - 0x10000) % 0x400;
            proof { scalar_bound(s@, i as int); }
            out.push(lower_x(hi as u16));
            out.push(lower_x(lo as u16));
            proof {
                lower_all_push(us, hi as u16);
                lower_all_push(us.push(hi as u16), lo as u16);
                assert(us + units_of_scalar(c) =~= us.push(hi as u16).push(lo as u16));
            }
        }
        proof { us = us + units_of_scalar(c); }
        i = i + 1;
    }
    assert(cs@.take(i as int) =~= cs@);
    out
}

/// Every decoded scalar is at most U+10FFFF.
pub proof fn scalar_bound(s: Seq<u8>, i: int)
    requires
        scalars(s) matches Some(cs) && 0 <= i < cs.len(),
    ensures
        scalars(s)->0[i] <= 0x10FFFF,
    decreases s.len(),
{
    let (c, w) = utf8_first(s)->0;
    if i > 0 { scalar_bound(s.skip(w), i - 1); }
}

fn is_white(c: u32) -> (r: bool)
    ensures r == white(c),
{
    (0x0009 <= c && c <= 0x000D) || c == 0x0020 || c == 0x0085 || c == 0x00A0 || c == 0x1680
        || (0x2000 <= c && c <= 0x200A) || c == 0x2028 || c == 0x2029 || c == 0x202F || c == 0x205F
        || c == 0x3000
}

pub fn is_blank(cs: &Vec<u32>) -> (r: bool)
    ensures r == all_white(cs@),
{
    let mut i: usize = 0;
    let mut ok = true;
    while i < cs.len()
        invariant
            i <= cs@.len(),
            ok == all_white(cs@.take(i as int)),
        decreases cs@.len() - i,
    {
        assert(cs@.take(i + 1).drop_last() =~= cs@.take(i as int));
        ok = is_white(cs[i]) && ok;
        i = i + 1;
    }
    assert(cs@.take(i as int) =~= cs@);
    ok
}

} // verus!
