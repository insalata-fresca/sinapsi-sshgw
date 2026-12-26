// Executable glob matcher (section 4): one pass over the key per token, on a set of reachable prefixes.
use vstd::prelude::*;
use crate::defs::*;
use crate::text::key_of;

verus! {

pub open spec fn vv(v: Seq<Vec<u8>>) -> Seq<Seq<u8>> {
    Seq::new(v.len(), |i: int| v[i]@)
}

pub open spec fn single(t: Tok, u: u16) -> bool {
    match t {
        Tok::Lit(x) => u == x,
        Tok::QMark => u != 0x2F,
        Tok::Star => u != 0x2F,
        Tok::DStar => u != 0x0A,
    }
}

pub open spec fn is_star(t: Tok) -> bool {
    t is Star || t is DStar
}

/// `concat` for one more token, on prefixes of the key.
proof fn concat_push(ts: Seq<Tok>, t: Tok, k: Seq<u16>, i: int)
    requires
        0 <= i <= k.len(),
    ensures
        concat(ts.push(t), k.take(i)) == (
            (is_star(t) && concat(ts, k.take(i)))
            || (i > 0 && single(t, k[i - 1])
                && concat(if is_star(t) { ts.push(t) } else { ts }, k.take(i - 1)))
        ),
{
    assert(ts.push(t).drop_last() =~= ts);
    if i > 0 {
        assert(k.take(i).drop_last() =~= k.take(i - 1));
        assert(k.take(i).last() == k[i - 1]);
    }
}

/// `reach[i]` says that the tokens `ts` match the first `i` units of `k`; hits lie in `lo..=hi`.
spec fn reach_ok(reach: Seq<bool>, lo: int, hi: int, ts: Seq<Tok>, k: Seq<u16>) -> bool {
    &&& reach.len() == k.len() + 1
    &&& hi <= k.len()
    &&& forall|i: int| 0 <= i <= k.len() ==> #[trigger] reach[i] == concat(ts, k.take(i))
    &&& forall|i: int| 0 <= i <= k.len() && #[trigger] reach[i] ==> lo <= i <= hi
}

/// Token `*` or `**`; `stop` is the unit that it does not cross.
fn pass_star(reach: &mut Vec<bool>, lo: usize, hi: usize, k: &Vec<u16>, stop: u16, ts: Ghost<Seq<Tok>>, t: Ghost<Tok>) -> (r: usize)
    requires
        reach_ok(old(reach)@, lo as int, hi as int, ts@, k@),
        (t@ is Star && stop == 0x2F) || (t@ is DStar && stop == 0x0A),
    ensures
        reach_ok(final(reach)@, lo as int, r as int, ts@.push(t@), k@),
{
    let n = k.len();
    let ghost r0 = reach@;
    if lo > hi {
        proof {
            assert forall|i: int| 0 <= i <= n implies !concat(ts@.push(t@), #[trigger] k@.take(i)) by {
                assert(!r0[i]);
                star_empty(ts@, t@, k@, i, r0);
            }
        }
        return hi;
    }
    let m = reach.len();
    let mut i: usize = lo;
    let mut prev = false;
    let mut top: usize = hi;
    proof {
        assert forall|j: int| 0 <= j < lo implies !concat(ts@.push(t@), #[trigger] k@.take(j)) by {
            star_below(ts@, t@, k@, j, lo as int, r0);
        }
    }
    while i < m
        invariant
            n == k@.len(),
            m == n + 1,
            lo <= hi <= n,
            lo <= i <= n + 1,
            hi <= top <= n,
            reach@.len() == n + 1,
            r0.len() == n + 1,
            (t@ is Star && stop == 0x2F) || (t@ is DStar && stop == 0x0A),
            forall|j: int| 0 <= j <= n ==> #[trigger] r0[j] == concat(ts@, k@.take(j)),
            forall|j: int| 0 <= j <= n && #[trigger] r0[j] ==> lo <= j <= hi,
            forall|j: int| i <= j <= n ==> #[trigger] reach@[j] == r0[j],
            forall|j: int| 0 <= j < i ==> #[trigger] reach@[j] == concat(ts@.push(t@), k@.take(j)),
            forall|j: int| 0 <= j < i && #[trigger] reach@[j] ==> lo <= j <= top,
            prev == (i > 0 && concat(ts@.push(t@), k@.take(i - 1))),
        decreases n + 1 - i,
    {
        proof { concat_push(ts@, t@, k@, i as int); }
        assert(reach@[i as int] == r0[i as int]);
        let here = reach[i];
        prev = here || (prev && k[i - 1] != stop);
        if prev {
            reach.set(i, true);
            if i > top { top = i; }
        }
        i = i + 1;
    }
    top
}

proof fn star_below(ts: Seq<Tok>, t: Tok, k: Seq<u16>, j: int, lo: int, r0: Seq<bool>)
    requires
        0 <= j < lo,
        j <= k.len(),
        is_star(t),
        r0.len() == k.len() + 1,
        forall|i: int| 0 <= i <= k.len() ==> #[trigger] r0[i] == concat(ts, k.take(i)),
        forall|i: int| 0 <= i <= k.len() && #[trigger] r0[i] ==> lo <= i,
    ensures
        !concat(ts.push(t), k.take(j)),
    decreases j,
{
    concat_push(ts, t, k, j);
    assert(!r0[j]);
    if j > 0 { star_below(ts, t, k, j - 1, lo, r0); }
}

proof fn star_empty(ts: Seq<Tok>, t: Tok, k: Seq<u16>, j: int, r0: Seq<bool>)
    requires
        0 <= j <= k.len(),
        is_star(t),
        r0.len() == k.len() + 1,
        forall|i: int| 0 <= i <= k.len() ==> #[trigger] r0[i] == concat(ts, k.take(i)),
        forall|i: int| 0 <= i <= k.len() ==> !#[trigger] r0[i],
    ensures
        !concat(ts.push(t), k.take(j)),
    decreases j,
{
    concat_push(ts, t, k, j);
    assert(!r0[j]);
    if j > 0 { star_empty(ts, t, k, j - 1, r0); }
}

/// Token `?` (`lit` is None) or a literal. Returns the new window of hits.
fn pass_single(reach: &mut Vec<bool>, lo: usize, hi: usize, k: &Vec<u16>, lit: Option<u16>, ts: Ghost<Seq<Tok>>, t: Ghost<Tok>) -> (r: (usize, usize))
    requires
        reach_ok(old(reach)@, lo as int, hi as int, ts@, k@),
        t@ == (match lit { Some(u) => Tok::Lit(u), None => Tok::QMark }),
    ensures
        reach_ok(final(reach)@, r.0 as int, r.1 as int, ts@.push(t@), k@),
{
    let n = k.len();
    let ghost r0 = reach@;
    let ghost nts = ts@.push(t@);
    proof {
        assert forall|j: int| 0 <= j <= n implies #[trigger] concat(nts, k@.take(j))
            == (j > 0 && single(t@, k@[j - 1]) && r0[j - 1]) by {
            concat_push(ts@, t@, k@, j);
            if j > 0 { assert(r0[j - 1] == concat(ts@, k@.take(j - 1))); }
        }
    }
    if lo > hi {
        proof {
            assert forall|j: int| 0 <= j <= n implies #[trigger] reach@[j] == concat(nts, k@.take(j)) by {
                assert(!r0[j]);
                if j > 0 { assert(!r0[j - 1]); }
            }
        }
        return (lo, hi);
    }
    // Hits stay inside lo+1..=end; `first` and `last` bound the ones that survive.
    let end = if hi < n { hi + 1 } else { n };
    let mut first: usize = 1;
    let mut last: usize = 0;
    let mut prev = reach[lo];
    reach.set(lo, false);
    let mut i: usize = lo;
    while i < end
        invariant
            n == k@.len(),
            lo <= hi <= n,
            lo <= i <= end <= n,
            end == (if hi < n { hi + 1 } else { n as int }),
            reach@.len() == n + 1,
            r0.len() == n + 1,
            nts == ts@.push(t@),
            t@ == (match lit { Some(u) => Tok::Lit(u), None => Tok::QMark }),
            forall|j: int| 0 <= j <= n && #[trigger] r0[j] ==> lo <= j <= hi,
            forall|j: int| 0 <= j <= n ==> #[trigger] concat(nts, k@.take(j)) == (j > 0 && single(t@, k@[j - 1]) && r0[j - 1]),
            prev == r0[i as int],
            forall|j: int| i < j <= n ==> #[trigger] reach@[j] == r0[j],
            forall|j: int| 0 <= j <= i ==> #[trigger] reach@[j] == concat(nts, k@.take(j)),
            forall|j: int| 0 <= j <= i && #[trigger] reach@[j] ==> first <= j <= last,
            last <= i,
            first > last ==> last == 0,
        decreases end - i,
    {
        let here = reach[i + 1];
        let ok = match lit {
            Some(u) => k[i] == u,
            None => k[i] != 0x2F,
        };
        assert(ok == single(t@, k@[i as int]));
        let hit = prev && ok;
        assert(hit == concat(nts, k@.take(i + 1)));
        reach.set(i + 1, hit);
        prev = here;
        i = i + 1;
        if hit {
            if first > last { first = i; }
            last = i;
        }
    }
    proof {
        assert forall|j: int| end < j <= n implies #[trigger] reach@[j] == concat(nts, k@.take(j)) && !reach@[j] by {
            assert(!r0[j]);
            assert(!r0[j - 1]);
        }
    }
    (first, last)
}

/// The row of the tokens `ts` accepts: at the full length of `k`, or just before one final LF.
spec fn row_accepts(ts: Seq<Tok>, k: Seq<u16>) -> bool {
    concat(ts, k) || (k.len() > 0 && k.last() == 0x0A && concat(ts, k.drop_last()))
}

fn row_accepts_x(reach: &Vec<bool>, k: &Vec<u16>, lo: Ghost<int>, hi: Ghost<int>, ts: Ghost<Seq<Tok>>) -> (r: bool)
    requires reach_ok(reach@, lo@, hi@, ts@, k@),
    ensures r == row_accepts(ts@, k@),
{
    let n = k.len();
    proof {
        assert(k@.take(n as int) =~= k@);
        if n > 0 { assert(k@.take(n - 1) =~= k@.drop_last()); }
    }
    reach[n] || (n > 0 && k[n - 1] == 0x0A && reach[n - 1])
}

/// Units that tokenize to exactly LIT(0x2F), DSTAR are `/**`.
proof fn subtree_suffix(g: Seq<u16>)
    ensures
        tokenize(g) =~= seq![Tok::Lit(0x2F), Tok::DStar] <==> g =~= seq![0x2Fu16, 0x2Au16, 0x2Au16],
{
    let want = seq![Tok::Lit(0x2F), Tok::DStar];
    if g =~= seq![0x2Fu16, 0x2Au16, 0x2Au16] {
        assert(g.skip(1) =~= seq![0x2Au16, 0x2Au16]);
        assert(g.skip(1).skip(2).len() == 0);
        assert(tokenize(g.skip(1).skip(2)).len() == 0);
        assert(tokenize(g.skip(1)) =~= seq![Tok::DStar]);
        assert(tokenize(g) =~= want);
    }
    if tokenize(g) =~= want {
        assert(tokenize(g).len() == 2 && tokenize(g)[0] == Tok::Lit(0x2F) && tokenize(g)[1] == Tok::DStar);
        assert(g[0] == 0x2F);
        let r = g.skip(1);
        assert(tokenize(g) =~= seq![Tok::Lit(0x2F)] + tokenize(r));
        assert(tokenize(r).len() == 1 && tokenize(r)[0] == tokenize(g)[1]);
        assert(r.len() >= 2 && r[0] == 0x2A && r[1] == 0x2A);
        let e = r.skip(2);
        assert(tokenize(r) =~= seq![Tok::DStar] + tokenize(e));
        assert(tokenize(e).len() == 0);
        assert(e.len() == 0);
        assert(g[1] == r[0] && g[2] == r[1]);
    }
}

/// MATCH on keys. Accepts on the row of all tokens or, for a glob with a subtree root, on the row two tokens earlier.
fn match_keys(g: &Vec<u16>, k: &Vec<u16>) -> (r: bool)
    ensures r == match_key(g@, k@),
{
    let n = k.len();
    let mut reach: Vec<bool> = Vec::new();
    reach.push(true);
    let mut z: usize = 0;
    while z < n
        invariant
            n == k@.len(),
            z <= n,
            reach@.len() == z + 1,
            reach@[0],
            forall|j: int| 1 <= j <= z ==> !#[trigger] reach@[j],
        decreases n - z,
    {
        reach.push(false);
        z = z + 1;
    }
    let ghost mut ts: Seq<Tok> = Seq::empty();
    let ghost all = tokenize(g@);
    let mut lo: usize = 0;
    let mut hi: usize = 0;
    let mut p: usize = 0;
    assert(g@.skip(0) =~= g@);
    assert(ts + all =~= all);
    while p < g.len()
        invariant
            p <= g@.len(),
            n == k@.len(),
            all == tokenize(g@),
            all == ts + tokenize(g@.skip(p as int)),
            p == 0 <==> ts.len() == 0,
            has_subtree_root(all) && ts.len() > all.len() - 2 ==> !row_accepts(subtree_root(all), k@),
            reach_ok(reach@, lo as int, hi as int, ts, k@),
        decreases g@.len() - p,
    {
        let u = g[p];
        let ghost rest = g@.skip(p as int);
        let ghost t: Tok;
        let ghost old_p = p;
        assert(rest[0] == u);
        proof {
            subtree_suffix(rest);
            if has_subtree_root(all) && ts.len() == all.len() - 2 {
                assert(tokenize(rest)[0] == all[ts.len() as int] && tokenize(rest)[1] == all[ts.len() as int + 1]);
                assert(tokenize(rest) =~= seq![Tok::Lit(0x2F), Tok::DStar]);
                assert(subtree_root(all) =~= ts);
            }
        }
        if p > 0 && g.len() - p == 3 && u == 0x2F && g[p + 1] == 0x2A && g[p + 2] == 0x2A {
            assert(rest =~= seq![0x2Fu16, 0x2Au16, 0x2Au16]);
            assert(all =~= ts + seq![Tok::Lit(0x2F), Tok::DStar]);
            assert(subtree_root(all) =~= ts);
            if row_accepts_x(&reach, k, Ghost(lo as int), Ghost(hi as int), Ghost(ts)) {
                return true;
            }
        }
        if u == 0x2A {
            if p + 1 < g.len() && g[p + 1] == 0x2A {
                proof { t = Tok::DStar; assert(rest[1] == 0x2A); }
                hi = pass_star(&mut reach, lo, hi, k, 0x0A, Ghost(ts), Ghost(t));
                p = p + 2;
            } else {
                proof { t = Tok::Star; }
                hi = pass_star(&mut reach, lo, hi, k, 0x2F, Ghost(ts), Ghost(t));
                p = p + 1;
            }
        } else {
            let lit = if u == 0x3F { None } else { Some(u) };
            proof { t = if u == 0x3F { Tok::QMark } else { Tok::Lit(u) }; }
            let w = pass_single(&mut reach, lo, hi, k, lit, Ghost(ts), Ghost(t));
            lo = w.0;
            hi = w.1;
            p = p + 1;
        }
        proof {
            assert(rest.skip(p - old_p) =~= g@.skip(p as int));
            assert(ts + (seq![t] + tokenize(g@.skip(p as int))) =~= ts.push(t) + tokenize(g@.skip(p as int)));
            ts = ts.push(t);
        }
    }
    proof {
        assert(tokenize(g@.skip(p as int)).len() == 0);
        assert(ts =~= all);
    }
    row_accepts_x(&reach, k, Ghost(lo as int), Ghost(hi as int), Ghost(ts))
}

/// ANY(list, s), with `k` = KEY(s).
pub fn any_match(list: &Vec<Vec<u8>>, k: &Vec<u16>, s: Ghost<Seq<u8>>) -> (r: bool)
    requires
        k@ == key(s@),
    ensures
        r == any(vv(list@), s@),
{
    let mut i: usize = 0;
    while i < list.len()
        invariant
            i <= list@.len(),
            k@ == key(s@),
            !any(vv(list@).take(i as int), s@),
        decreases list@.len() - i,
    {
        let gk = key_of(&list[i]);
        assert(vv(list@).take(i + 1).drop_last() =~= vv(list@).take(i as int));
        if match_keys(&gk, k) {
            proof {
                assert(any(vv(list@).take(i + 1), s@));
                any_prefix(vv(list@), i + 1, s@);
            }
            return true;
        }
        i = i + 1;
    }
    assert(vv(list@).take(i as int) =~= vv(list@));
    false
}

/// A hit in a prefix of a list is a hit in the list.
pub proof fn any_prefix(l: Seq<Seq<u8>>, n: int, s: Seq<u8>)
    requires
        0 <= n <= l.len(),
        any(l.take(n), s),
    ensures
        any(l, s),
    decreases l.len() - n,
{
    if n == l.len() {
        assert(l.take(n) =~= l);
    } else {
        assert(l.take(n + 1).drop_last() =~= l.take(n));
        any_prefix(l, n + 1, s);
    }
}

} // verus!
