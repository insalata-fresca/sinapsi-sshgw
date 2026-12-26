// Executable request decoding and response encoding (section 7).
use vstd::prelude::*;
use crate::defs::*;
use crate::glob::vv;
use crate::path::Rules;
use crate::text::is_valid_utf8;
use crate::lexer::vvv; // [L3]
use crate::model::*; // [L3]

verus! {

fn read_u16(b: &Vec<u8>, p: usize) -> (r: Option<(usize, usize)>)
    requires p <= b@.len(),
    ensures
        match r {
            None => rd_u16(b@, p as int) is None,
            Some((n, q)) => rd_u16(b@, p as int) == Some((n as int, q as int)) && q <= b@.len() && n <= 0xFFFF,
        },
{
    if b.len() - p < 2 {
        return None;
    }
    Some((b[p] as usize * 256 + b[p + 1] as usize, p + 2))
}

fn copy(b: &Vec<u8>, from: usize, to: usize) -> (r: Vec<u8>)
    requires from <= to <= b@.len(),
    ensures r@ == b@.subrange(from as int, to as int),
{
    let mut out: Vec<u8> = Vec::with_capacity(to - from);
    let mut i = from;
    while i < to
        invariant
            from <= i <= to <= b@.len(),
            out@ =~= b@.subrange(from as int, i as int),
        decreases to - i,
    {
        out.push(b[i]);
        i = i + 1;
    }
    out
}

fn read_bytes(b: &Vec<u8>, p: usize) -> (r: Option<(Vec<u8>, usize)>)
    requires p <= b@.len(),
    ensures
        match r {
            None => rd_bytes(b@, p as int) is None,
            Some((x, q)) => rd_bytes(b@, p as int) == Some((x@, q as int)) && q <= b@.len(),
        },
{
    let (n, q) = match read_u16(b, p) {
        None => return None,
        Some(x) => x,
    };
    if b.len() - q < n {
        return None;
    }
    Some((copy(b, q, q + n), q + n))
}

spec fn after<T>(done: Seq<T>, rest: Option<(Seq<T>, int)>) -> Option<(Seq<T>, int)> {
    match rest {
        None => None,
        Some((r, e)) => Some((done + r, e)),
    }
}

fn read_list(b: &Vec<u8>, p: usize) -> (r: Option<(Vec<Vec<u8>>, usize)>)
    requires p <= b@.len(),
    ensures
        match r {
            None => rd_list(b@, p as int) is None,
            Some((l, q)) => rd_list(b@, p as int) == Some((vv(l@), q as int)) && q <= b@.len(),
        },
{
    let (n, start) = match read_u16(b, p) {
        None => return None,
        Some(x) => x,
    };
    let mut out: Vec<Vec<u8>> = Vec::new();
    let mut q = start;
    let mut left = n;
    let ghost whole = rd_items(b@, start as int, n as int);
    proof {
        if let Some((r, e)) = whole { assert(vv(out@) + r =~= r); }
    }
    while left > 0
        invariant
            q <= b@.len(),
            rd_u16(b@, p as int) == Some((n as int, start as int)),
            whole == rd_items(b@, start as int, n as int),
            whole == after(vv(out@), rd_items(b@, q as int, left as int)),
        decreases left,
    {
        let (x, next) = match read_bytes(b, q) {
            None => {
                assert(rd_items(b@, q as int, left as int) is None);
                return None;
            },
            Some(v) => v,
        };
        let ghost before = vv(out@);
        let ghost rest = rd_items(b@, next as int, left - 1);
        out.push(x);
        proof {
            assert(vv(out@) =~= before.push(x@));
            if let Some((r, e)) = rest { assert(before + (seq![x@] + r) =~= before.push(x@) + r); }
        }
        q = next;
        left = left - 1;
    }
    assert(vv(out@) + Seq::<Seq<u8>>::empty() =~= vv(out@));
    Some((out, q))
}

pub fn read_path_req(b: &Vec<u8>) -> (r: Option<(Vec<u8>, Rules)>)
    requires b@.len() > 0,
    ensures
        match r {
            None => parse_path(b@) is None,
            Some((path, pol)) => parse_path(b@) == Some(PathReq { path: path@, pol: pol.view() }),
        },
{
    let (path, p) = match read_bytes(b, 1) { None => return None, Some(v) => v };
    let (protected, p) = match read_list(b, p) { None => return None, Some(v) => v };
    let (safe, p) = match read_list(b, p) { None => return None, Some(v) => v };
    let (global_deny, p) = match read_list(b, p) { None => return None, Some(v) => v };
    let (global_allow_override, p) = match read_list(b, p) { None => return None, Some(v) => v };
    let (allow, p) = match read_list(b, p) { None => return None, Some(v) => v };
    let (deny, p) = match read_list(b, p) { None => return None, Some(v) => v };
    if p != b.len() {
        return None;
    }
    Some((path, Rules { protected, safe, global_deny, global_allow_override, allow, deny }))
}

pub fn read_cmd_req(b: &Vec<u8>) -> (r: Option<Vec<u8>>)
    requires b@.len() > 0,
    ensures
        match r {
            None => parse_cmd(b@) is None,
            Some(cmd) => parse_cmd(b@) == Some(cmd@),
        },
{
    let (cmd, p) = match read_bytes(b, 1) { None => return None, Some(v) => v };
    if p == b.len() { Some(cmd) } else { None }
}

pub fn read_agg_req(b: &Vec<u8>) -> (r: Option<(Vec<u8>, bool, Vec<u8>)>)
    requires b@.len() > 0,
    ensures
        match r {
            None => parse_agg(b@) is None,
            Some((cmd, raw, cls)) => parse_agg(b@) == Some(AggReq { cmd: cmd@, raw_secret_hit: raw, cls: cls@ })
                && forall|k: int| 0 <= k < cls@.len() ==> #[trigger] cls@[k] <= 5,
        },
{
    let (cmd, p) = match read_bytes(b, 1) { None => return None, Some(v) => v };
    if b.len() - p < 3 || b[p] > 1 {
        return None;
    }
    let n = b[p + 1] as usize * 256 + b[p + 2] as usize;
    let cls = copy(b, p + 3, b.len());
    if n != cls.len() {
        return None;
    }
    let mut i: usize = 0;
    while i < cls.len()
        invariant
            i <= cls@.len(),
            p + 3 <= b@.len(),
            rd_bytes(b@, 1) == Some((cmd@, p as int)),
            cls@ == b@.subrange(p + 3, b@.len() as int),
            forall|k: int| 0 <= k < i ==> #[trigger] cls@[k] <= 5,
        decreases cls@.len() - i,
    {
        if cls[i] > 5 {
            return None;
        }
        i = i + 1;
    }
    Some((cmd, b[p] == 1, cls))
}

fn short_entries(l: &Vec<Vec<u8>>) -> (r: bool)
    ensures r == each_at_most_256(vv(l@)),
{
    let mut i: usize = 0;
    while i < l.len()
        invariant
            i <= l@.len(),
            forall|k: int| 0 <= k < i ==> (#[trigger] vv(l@)[k]).len() <= 256,
        decreases l@.len() - i,
    {
        if l[i].len() > 256 {
            assert(vv(l@)[i as int].len() > 256);
            return false;
        }
        i = i + 1;
    }
    true
}

pub fn path_caps_x(path: &Vec<u8>, pol: &Rules) -> (r: bool)
    ensures r == path_req_within_caps(PathReq { path: path@, pol: pol.view() }),
{
    if pol.protected.len() > 256 || pol.global_deny.len() > 256 || pol.global_allow_override.len() > 256
        || pol.allow.len() > 256 || pol.deny.len() > 256 {
        return false;
    }
    path.len() <= 4096
        && short_entries(&pol.protected) && short_entries(&pol.safe) && short_entries(&pol.global_deny)
        && short_entries(&pol.global_allow_override) && short_entries(&pol.allow) && short_entries(&pol.deny)
        && pol.protected.len() + pol.global_deny.len() + pol.global_allow_override.len()
            + pol.allow.len() + pol.deny.len() <= 256
        && pol.safe.len() <= 32
}

fn all_utf8(l: &Vec<Vec<u8>>) -> (r: bool)
    ensures r == each_utf8(vv(l@)),
{
    let mut i: usize = 0;
    while i < l.len()
        invariant
            i <= l@.len(),
            forall|k: int| 0 <= k < i ==> valid_utf8(#[trigger] vv(l@)[k]),
        decreases l@.len() - i,
    {
        if !is_valid_utf8(&l[i]) {
            assert(!valid_utf8(vv(l@)[i as int]));
            return false;
        }
        i = i + 1;
    }
    true
}

fn safe_entry_ok_x(e: &Vec<u8>) -> (r: bool)
    ensures r == safe_entry_ok(e@),
{
    let mut i: usize = 0;
    while i < e.len()
        invariant
            i <= e@.len(),
            forall|k: int| 0 <= k < i ==> 0x20 <= #[trigger] e@[k] <= 0x7E && !(0x41 <= e@[k] <= 0x5A),
        decreases e@.len() - i,
    {
        let b = e[i];
        if b < 0x20 || b > 0x7E || (0x41 <= b && b <= 0x5A) {
            assert(e@[i as int] == b);
            return false;
        }
        i = i + 1;
    }
    true
}

fn all_safe_ok(l: &Vec<Vec<u8>>) -> (r: bool)
    ensures r == (forall|i: int| 0 <= i < vv(l@).len() ==> safe_entry_ok(#[trigger] vv(l@)[i])),
{
    let mut i: usize = 0;
    while i < l.len()
        invariant
            i <= l@.len(),
            forall|k: int| 0 <= k < i ==> safe_entry_ok(#[trigger] vv(l@)[k]),
        decreases l@.len() - i,
    {
        if !safe_entry_ok_x(&l[i]) {
            assert(!safe_entry_ok(vv(l@)[i as int]));
            return false;
        }
        i = i + 1;
    }
    true
}

pub fn policy_ok_x(pol: &Rules) -> (r: bool)
    ensures r == policy_ok(pol.view()),
{
    all_utf8(&pol.protected) && all_utf8(&pol.global_deny) && all_utf8(&pol.global_allow_override)
        && all_utf8(&pol.allow) && all_utf8(&pol.deny) && all_safe_ok(&pol.safe)
}

// ---------------------------------------------------------------- encoding

pub fn put_u16(out: &mut Vec<u8>, n: usize)
    ensures
        final(out)@ == old(out)@ + be16(n as int), // [L3]
        final(out)@.len() == old(out)@.len() + 2,
        n <= 0xFFFF ==> final(out)@[old(out)@.len() as int] * 256 + final(out)@[old(out)@.len() as int + 1] == n,
        forall|i: int| 0 <= i < old(out)@.len() ==> final(out)@[i] == old(out)@[i],
{
    let ghost before = out@;
    out.push(#[verifier::truncate] ((n / 256) as u8));
    out.push((n % 256) as u8);
    assert(out@ =~= before + be16(n as int)); // [L3]
}

pub fn put_bytes(out: &mut Vec<u8>, s: &Vec<u8>)
    ensures
        final(out)@ == old(out)@ + enc_bytes(s@), // [L3]
        final(out)@.len() == old(out)@.len() + 2 + s@.len(),
        forall|i: int| 0 <= i < old(out)@.len() ==> final(out)@[i] == old(out)@[i],
{
    let ghost before = out@;
    put_u16(out, s.len());
    let ghost head = out@;
    let mut i: usize = 0;
    while i < s.len()
        invariant
            i <= s@.len(),
            out@ =~= head + s@.take(i as int),
        decreases s@.len() - i,
    {
        out.push(s[i]);
        i = i + 1;
    }
    assert(s@.take(i as int) =~= s@);
    assert(out@ =~= before + enc_bytes(s@)); // [L3]
}

fn put_tokens(out: &mut Vec<u8>, seg: &Vec<Vec<u8>>)
    ensures // [L3]
        final(out)@ == old(out)@ + enc_tokens(vv(seg@)), // [L3]
{
    let ghost before = out@;
    let mut i: usize = 0;
    assert(before + enc_tokens(vv(seg@).take(0)) =~= before); // [L3]
    while i < seg.len()
        invariant
            i <= seg@.len(),
            out@ == before + enc_tokens(vv(seg@).take(i as int)), // [L3]
        decreases seg@.len() - i,
    {
        let ghost done = vv(seg@).take(i as int);
        assert(vv(seg@).take(i + 1).drop_last() =~= done);
        put_bytes(out, &seg[i]);
        i = i + 1;
        assert(out@ =~= before + enc_tokens(vv(seg@).take(i as int))); // [L3]
    }
    assert(vv(seg@).take(i as int) =~= vv(seg@));
}

pub fn put_segments(out: &mut Vec<u8>, segs: &Vec<Vec<Vec<u8>>>)
    ensures // [L3]
        final(out)@ == old(out)@ + (be16(segs@.len() as int) + enc_segments(vvv(segs@))), // [L3]
{
    let ghost all = vvv(segs@); // [L3]
    put_u16(out, segs.len());
    let ghost before = out@;
    let mut i: usize = 0;
    assert(before + enc_segments(all.take(0)) =~= before); // [L3]
    while i < segs.len()
        invariant
            i <= segs@.len(),
            all == vvv(segs@), // [L3]
            out@ == before + enc_segments(all.take(i as int)), // [L3]
        decreases segs@.len() - i,
    {
        let ghost done = all.take(i as int); // [L3]
        assert(all.take(i + 1).drop_last() =~= done); // [L3]
        assert(all.take(i + 1).last() == vv(segs@[i as int]@)); // [L3]
        put_u16(out, segs[i].len());
        put_tokens(out, &segs[i]);
        i = i + 1;
        assert(out@ =~= before + enc_segments(all.take(i as int))); // [L3]
    }
    assert(all.take(i as int) =~= all); // [L3]
    assert(out@ =~= old(out)@ + (be16(segs@.len() as int) + enc_segments(all))); // [L3]
}

} // verus!
