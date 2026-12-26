// Validation of the formal definitions: each computable definition is proved equal to the declarative
// sentence of the prose, and the conventions of the model are proved harmless. No claim depends on this file
// except the response size theorem at the end.
use vstd::prelude::*;
use crate::defs::*;
use crate::handle;
use crate::model::*;

verus! {

// ---------------------------------------------------------------- section 4: token languages and concatenation

/// The table "Token languages" of section 4.
pub open spec fn in_language(t: Tok, w: Seq<u16>) -> bool {
    match t {
        Tok::Lit(u) => w.len() == 1 && w[0] == u,
        Tok::QMark => w.len() == 1 && w[0] != 0x2F,
        Tok::Star => forall|i: int| 0 <= i < w.len() ==> #[trigger] w[i] != 0x2F,
        Tok::DStar => forall|i: int| 0 <= i < w.len() ==> #[trigger] w[i] != 0x0A,
    }
}

pub open spec fn flat(parts: Seq<Seq<u16>>) -> Seq<u16>
    decreases parts.len(),
{
    if parts.len() == 0 { Seq::<u16>::empty() } else { flat(parts.drop_last()) + parts.last() }
}

/// `k` is the concatenation of `parts`, one sequence from each token's language, in token order.
pub open spec fn decomposes(ts: Seq<Tok>, k: Seq<u16>, parts: Seq<Seq<u16>>) -> bool {
    &&& parts.len() == ts.len()
    &&& flat(parts) == k
    &&& forall|i: int| 0 <= i < ts.len() ==> in_language(ts[i], #[trigger] parts[i])
}

/// `k` belongs to L(T), word for word.
pub proof fn match_is_concatenation(ts: Seq<Tok>, k: Seq<u16>)
    ensures
        concat(ts, k) <==> exists|parts: Seq<Seq<u16>>| decomposes(ts, k, parts),
{
    if concat(ts, k) {
        let parts = find_parts(ts, k);
        assert(decomposes(ts, k, parts));
    }
    if exists|parts: Seq<Seq<u16>>| decomposes(ts, k, parts) {
        from_parts(ts, k, choose|parts: Seq<Seq<u16>>| decomposes(ts, k, parts));
    }
}

proof fn find_parts(ts: Seq<Tok>, k: Seq<u16>) -> (parts: Seq<Seq<u16>>)
    requires concat(ts, k),
    ensures decomposes(ts, k, parts),
    decreases ts.len(), k.len(),
{
    if ts.len() == 0 {
        assert(k =~= Seq::<u16>::empty());
        Seq::<Seq<u16>>::empty()
    } else {
        let short = ts.drop_last();
        let t = ts.last();
        if (t is Star || t is DStar) && concat(short, k) {
            let p = find_parts(short, k);
            let r = p.push(Seq::<u16>::empty());
            assert(r.drop_last() =~= p);
            assert(flat(r) =~= k);
            r
        } else if t is Star || t is DStar {
            let p = find_parts(ts, k.drop_last());
            let r = p.drop_last().push(p.last().push(k.last()));
            assert(r.drop_last() =~= p.drop_last());
            assert(flat(p) == flat(p.drop_last()) + p.last());
            assert(r.last() == p.last().push(k.last()));
            assert(flat(r) == flat(p.drop_last()) + r.last());
            assert(flat(r) =~= flat(p).push(k.last()));
            assert(k =~= k.drop_last().push(k.last()));
            assert(flat(r) =~= k);
            assert(in_language(t, p[ts.len() - 1]));
            assert forall|i: int| 0 <= i < ts.len() implies in_language(ts[i], #[trigger] r[i]) by {
                if i < ts.len() - 1 { assert(r[i] == p[i]); }
            }
            r
        } else {
            let p = find_parts(short, k.drop_last());
            let r = p.push(seq![k.last()]);
            assert(r.drop_last() =~= p);
            assert(flat(r) =~= k);
            r
        }
    }
}

proof fn from_parts(ts: Seq<Tok>, k: Seq<u16>, parts: Seq<Seq<u16>>)
    requires decomposes(ts, k, parts),
    ensures concat(ts, k),
    decreases ts.len(), k.len(),
{
    if ts.len() > 0 {
        let short = ts.drop_last();
        let t = ts.last();
        let w = parts.last();
        let p = parts.drop_last();
        assert(in_language(t, parts[ts.len() - 1]));
        assert forall|i: int| 0 <= i < short.len() implies in_language(short[i], #[trigger] p[i]) by {
            assert(p[i] == parts[i]);
        }
        if w.len() == 0 {
            assert(flat(p) =~= k);
            from_parts(short, k, p);
        } else if t is Star || t is DStar {
            let r = p.push(w.drop_last());
            assert(r.drop_last() =~= p);
            assert(flat(r) =~= k.drop_last());
            assert(k.last() == w.last());
            assert forall|i: int| 0 <= i < ts.len() implies in_language(ts[i], #[trigger] r[i]) by {
                if i < ts.len() - 1 { assert(r[i] == parts[i]); }
            }
            from_parts(ts, k.drop_last(), r);
        } else {
            assert(flat(p) =~= k.drop_last());
            from_parts(short, k.drop_last(), p);
        }
    }
}

/// `k` belongs to `A(T)`: `L(T)`, joined with `L(U)` when `T = U ++ [LIT(0x002F), DSTAR]` and `U` is not empty.
pub open spec fn in_alternatives(ts: Seq<Tok>, k: Seq<u16>) -> bool {
    ||| exists|parts: Seq<Seq<u16>>| decomposes(ts, k, parts)
    ||| exists|u: Seq<Tok>, parts: Seq<Seq<u16>>|
        u.len() >= 1 && ts == u + seq![Tok::Lit(0x2F), Tok::DStar] && #[trigger] decomposes(u, k, parts)
}

proof fn accepts_is_alternatives(ts: Seq<Tok>, k: Seq<u16>)
    ensures accepts(ts, k) <==> in_alternatives(ts, k),
{
    match_is_concatenation(ts, k);
    let r = subtree_root(ts);
    if has_subtree_root(ts) && concat(r, k) {
        match_is_concatenation(r, k);
        let parts = choose|parts: Seq<Seq<u16>>| decomposes(r, k, parts);
        assert(ts =~= r + seq![Tok::Lit(0x2F), Tok::DStar]);
        assert(decomposes(r, k, parts));
    }
    if exists|u: Seq<Tok>, parts: Seq<Seq<u16>>|
        u.len() >= 1 && ts == u + seq![Tok::Lit(0x2F), Tok::DStar] && #[trigger] decomposes(u, k, parts) {
        let (u, parts) = choose|u: Seq<Tok>, parts: Seq<Seq<u16>>|
            u.len() >= 1 && ts == u + seq![Tok::Lit(0x2F), Tok::DStar] && #[trigger] decomposes(u, k, parts);
        assert(r =~= u);
        match_is_concatenation(u, k);
    }
}

/// MATCH, word for word: KEY(s) belongs to `A(T)` or equals `x ++ [LF]` for some `x` in `A(T)`.
pub proof fn match_is_membership(g: Seq<u16>, k: Seq<u16>)
    ensures
        match_key(g, k) <==> (in_alternatives(tokenize(g), k)
            || exists|x: Seq<u16>| #[trigger] in_alternatives(tokenize(g), x) && k == x.push(0x0A)),
{
    let ts = tokenize(g);
    accepts_is_alternatives(ts, k);
    if k.len() > 0 && k.last() == 0x0A {
        accepts_is_alternatives(ts, k.drop_last());
        assert(k =~= k.drop_last().push(0x0A));
    }
    if exists|x: Seq<u16>| #[trigger] in_alternatives(ts, x) && k == x.push(0x0A) {
        let x = choose|x: Seq<u16>| #[trigger] in_alternatives(ts, x) && k == x.push(0x0A);
        assert(k.drop_last() =~= x);
        accepts_is_alternatives(ts, x);
    }
}

/// ANY(list, s) holds when MATCH(g, s) holds for some g in list.
pub proof fn any_is_exists(l: Seq<Seq<u8>>, s: Seq<u8>)
    ensures any(l, s) <==> exists|i: int| 0 <= i < l.len() && glob_match(#[trigger] l[i], s),
    decreases l.len(),
{
    if l.len() > 0 {
        let d = l.drop_last();
        any_is_exists(d, s);
        if any(d, s) {
            let i = choose|i: int| 0 <= i < d.len() && glob_match(#[trigger] d[i], s);
            assert(l[i] == d[i]);
        }
        if exists|i: int| 0 <= i < l.len() && glob_match(#[trigger] l[i], s) {
            let i = choose|i: int| 0 <= i < l.len() && glob_match(#[trigger] l[i], s);
            if i < d.len() { assert(d[i] == l[i]); }
        }
    }
}

// ---------------------------------------------------------------- sections 3 and 5: pointwise readings

pub proof fn key_is_pointwise(us: Seq<u16>)
    ensures
        lower_all(us).len() == us.len(),
        forall|i: int| 0 <= i < us.len() ==> #[trigger] lower_all(us)[i] == lower(us[i]),
    decreases us.len(),
{
    if us.len() > 0 {
        key_is_pointwise(us.drop_last());
        assert forall|i: int| 0 <= i < us.len() implies #[trigger] lower_all(us)[i] == lower(us[i]) by {
            if i < us.len() - 1 { assert(lower_all(us.drop_last())[i] == lower(us.drop_last()[i])); }
        }
    }
}

pub proof fn blank_is_every(cs: Seq<u32>)
    ensures all_white(cs) <==> forall|i: int| 0 <= i < cs.len() ==> white(#[trigger] cs[i]),
    decreases cs.len(),
{
    if cs.len() > 0 {
        let d = cs.drop_last();
        blank_is_every(d);
        if forall|i: int| 0 <= i < cs.len() ==> white(#[trigger] cs[i]) {
            assert forall|i: int| 0 <= i < d.len() implies white(#[trigger] d[i]) by { assert(d[i] == cs[i]); }
        }
        if all_white(cs) {
            assert forall|i: int| 0 <= i < cs.len() implies white(#[trigger] cs[i]) by {
                if i < d.len() { assert(d[i] == cs[i]); }
            }
        }
    }
}

pub proof fn wildcard_is_some(p: Seq<u8>)
    ensures has_wildcard(p) <==> exists|i: int| 0 <= i < p.len() && wildcard(#[trigger] p[i]),
    decreases p.len(),
{
    if p.len() > 0 {
        let d = p.drop_last();
        wildcard_is_some(d);
        if has_wildcard(d) {
            let i = choose|i: int| 0 <= i < d.len() && wildcard(#[trigger] d[i]);
            assert(p[i] == d[i]);
        }
        if exists|i: int| 0 <= i < p.len() && wildcard(#[trigger] p[i]) {
            let i = choose|i: int| 0 <= i < p.len() && wildcard(#[trigger] p[i]);
            if i < d.len() { assert(d[i] == p[i]); }
        }
    }
}

pub open spec fn no_slash(f: Seq<u8>) -> bool {
    forall|i: int| 0 <= i < f.len() ==> #[trigger] f[i] != 0x2F
}

/// SPLIT is the split on every 0x2F: at least one field, no field holds a slash, and joining gives `p` back.
pub proof fn split_is_split(p: Seq<u8>)
    ensures
        split(p).len() >= 1,
        forall|i: int| 0 <= i < split(p).len() ==> no_slash(#[trigger] split(p)[i]),
        join(split(p)) =~= p,
    decreases p.len(),
{
    if p.len() > 0 {
        let a = split(p.drop_last());
        split_is_split(p.drop_last());
        let s = split(p);
        if p.last() == 0x2F {
            assert(s.drop_last() =~= a);
            assert(join(s) =~= join(a).push(0x2F));
            assert(p =~= p.drop_last().push(0x2F));
        } else {
            assert(s.drop_last() =~= a.drop_last());
            assert(s.last() == a.last().push(p.last()));
            assert(join(s) =~= join(a).push(p.last()));
            assert(p =~= p.drop_last().push(p.last()));
            assert(no_slash(a[a.len() - 1]));
        }
        assert forall|i: int| 0 <= i < s.len() implies no_slash(#[trigger] s[i]) by {
            if i < a.len() { assert(no_slash(a[i])); }
        }
    }
}

// ---------------------------------------------------------------- D4: the final rule of the aggregation

/// `first_secret` is the least index with class SECRET, and 0xFFFF exactly when there is none.
pub proof fn first_secret_is_least(cls: Seq<u8>, k: int)
    requires
        0 <= k <= cls.len() <= 64,
    ensures
        ({
            let d = first_secret(cls, k);
            ||| k <= d < cls.len() && cls[d] == 5 && forall|j: int| k <= j < d ==> #[trigger] cls[j] != 5
            ||| d == 0xFFFF && forall|j: int| k <= j < cls.len() ==> #[trigger] cls[j] != 5
        }),
    decreases cls.len() - k,
{
    if k < cls.len() && cls[k] != 5 { first_secret_is_least(cls, k + 1); }
}

proof fn fold_allows(cls: Seq<u8>, k: int, v: Verdict)
    requires
        0 <= k <= cls.len(),
        forall|j: int| 0 <= j < cls.len() ==> #[trigger] cls[j] <= 5,
    ensures
        fold_classes(cls, k, v).decision == 2 <==> v.decision == 2 && forall|j: int| k <= j < cls.len() ==> #[trigger] cls[j] == 0,
    decreases cls.len() - k,
{
    if k < cls.len() {
        let c = cls[k];
        fold_allows(cls, k + 1, v);
        fold_allows(cls, k + 1, Verdict { decision: 0, tier: 3, deny_kind: 2, cause: 0, lex_code: 0, decisive: k as u16 });
        let t = if v.tier == 2 { 2 } else { c };
        fold_allows(cls, k + 1, Verdict { decision: 1, tier: t, deny_kind: 0, cause: 0, lex_code: 0, decisive: k as u16 });
    }
}

/// ALLOW holds exactly when steps 1 to 4 pass, every class is READ and rawSecretHit is false.
pub proof fn allow_is_exact(cmd: Seq<u8>, raw: bool, cls: Seq<u8>)
    requires
        forall|j: int| 0 <= j < cls.len() ==> #[trigger] cls[j] <= 5,
    ensures
        (aggregate(cmd, raw, cls) matches AggResult::Decided(v) && v.decision == 2)
            <==> (crate::invariants::reaches_step_5(cmd, cls) && crate::invariants::all_read(cls) && !raw),
{
    fold_allows(cls, 0, Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF });
}

// ---------------------------------------------------------------- the canonical path of a valid path is valid
// So the empty key that `key` gives to invalid UTF-8 is never used by `eval`.

proof fn first_is_local(s: Seq<u8>, t: Seq<u8>)
    requires
        utf8_first(s) matches Some((c, w)) && w <= t.len() && w <= s.len() && forall|i: int| 0 <= i < w ==> s[i] == t[i],
    ensures
        utf8_first(t) == utf8_first(s),
{
}

proof fn valid_append(a: Seq<u8>, b: Seq<u8>)
    requires valid_utf8(a), valid_utf8(b),
    ensures valid_utf8(a + b),
    decreases a.len(),
{
    if a.len() == 0 {
        assert(a + b =~= b);
    } else {
        let (_, w) = utf8_first(a)->0;
        first_is_local(a, a + b);
        valid_append(a.skip(w), b);
        assert((a + b).skip(w) =~= a.skip(w) + b);
    }
}

proof fn valid_cut(s: Seq<u8>, i: int)
    requires valid_utf8(s), 0 <= i < s.len(), s[i] == 0x2F,
    ensures valid_utf8(s.take(i)), valid_utf8(s.skip(i + 1)),
    decreases s.len(),
{
    let (_, w) = utf8_first(s)->0;
    if i == 0 {
        assert(s.take(0).len() == 0);
    } else {
        assert(i >= w);
        valid_cut(s.skip(w), i - w);
        assert(s.skip(w).skip(i - w + 1) =~= s.skip(i + 1));
        assert(s.take(i).skip(w) =~= s.skip(w).take(i - w));
        first_is_local(s, s.take(i));
    }
}

proof fn split_at_last(p: Seq<u8>, i: int)
    requires
        0 <= i < p.len(),
        p[i] == 0x2F,
        no_slash(p.skip(i + 1)),
    ensures
        split(p) == split(p.take(i)).push(p.skip(i + 1)),
    decreases p.len(),
{
    let d = p.drop_last();
    if i == p.len() - 1 {
        assert(d =~= p.take(i));
        assert(p.skip(i + 1) =~= Seq::<u8>::empty());
    } else {
        let f = p.skip(i + 1);
        assert(f[f.len() - 1] == p.last());
        assert forall|j: int| 0 <= j < d.skip(i + 1).len() implies #[trigger] d.skip(i + 1)[j] != 0x2F by {
            assert(f[j] == d.skip(i + 1)[j]);
        }
        split_at_last(d, i);
        assert(d.take(i) =~= p.take(i));
        assert(split(d).drop_last() =~= split(p.take(i)));
        assert(d.skip(i + 1).push(p.last()) =~= f);
    }
}

proof fn split_without_slash(p: Seq<u8>)
    requires no_slash(p),
    ensures split(p) =~= seq![p],
    decreases p.len(),
{
    if p.len() > 0 {
        let d = p.drop_last();
        assert forall|j: int| 0 <= j < d.len() implies #[trigger] d[j] != 0x2F by { assert(p[j] == d[j]); }
        split_without_slash(d);
        assert(p[p.len() - 1] != 0x2F);
        assert(d.push(p.last()) =~= p);
    } else {
        assert(p =~= Seq::<u8>::empty());
    }
}

proof fn last_slash(p: Seq<u8>) -> (i: int)
    ensures
        -1 <= i < p.len(),
        i >= 0 ==> p[i] == 0x2F,
        no_slash(p.skip(i + 1)),
    decreases p.len(),
{
    if p.len() == 0 {
        -1
    } else if p.last() == 0x2F {
        p.len() - 1
    } else {
        let d = p.drop_last();
        let i = last_slash(d);
        assert forall|j: int| 0 <= j < p.skip(i + 1).len() implies #[trigger] p.skip(i + 1)[j] != 0x2F by {
            if j < d.skip(i + 1).len() { assert(d.skip(i + 1)[j] == p.skip(i + 1)[j]); }
        }
        i
    }
}

proof fn split_valid(p: Seq<u8>)
    requires valid_utf8(p),
    ensures each_utf8(split(p)),
    decreases p.len(),
{
    let i = last_slash(p);
    if i < 0 {
        assert(p.skip(0) =~= p);
        split_without_slash(p);
    } else {
        split_at_last(p, i);
        valid_cut(p, i);
        split_valid(p.take(i));
    }
}

proof fn walk_valid(segs: Seq<Seq<u8>>)
    requires each_utf8(segs),
    ensures walk(segs) matches Some(st) ==> each_utf8(st),
    decreases segs.len(),
{
    if segs.len() > 0 {
        assert(valid_utf8(segs[segs.len() - 1]));
        assert forall|i: int| 0 <= i < segs.drop_last().len() implies valid_utf8(#[trigger] segs.drop_last()[i]) by {
            assert(segs.drop_last()[i] == segs[i]);
        }
        walk_valid(segs.drop_last());
    }
}

proof fn slash_valid()
    ensures valid_utf8(seq![0x2Fu8]),
{
    let s = seq![0x2Fu8];
    assert(utf8_first(s) == Some((0x2Fu32, 1int)));
    assert(s.skip(1).len() == 0);
    assert(scalars(s.skip(1)) is Some);
}

proof fn join_valid(st: Seq<Seq<u8>>)
    requires each_utf8(st),
    ensures valid_utf8(join(st)),
    decreases st.len(),
{
    if st.len() == 1 {
        assert(valid_utf8(st[0]));
    } else if st.len() > 1 {
        assert forall|i: int| 0 <= i < st.drop_last().len() implies valid_utf8(#[trigger] st.drop_last()[i]) by {
            assert(st.drop_last()[i] == st[i]);
        }
        join_valid(st.drop_last());
        slash_valid();
        valid_append(join(st.drop_last()), seq![0x2Fu8]);
        assert(join(st.drop_last()).push(0x2F) =~= join(st.drop_last()) + seq![0x2Fu8]);
        assert(valid_utf8(st[st.len() - 1]));
        valid_append(join(st.drop_last()).push(0x2F), st.last());
    }
}

pub proof fn canon_is_valid(p: Seq<u8>)
    requires valid_utf8(p),
    ensures canon(p) matches Some(c) ==> valid_utf8(c),
{
    split_valid(p);
    walk_valid(split(p));
    if let Some(st) = walk(split(p)) {
        join_valid(st);
        slash_valid();
        valid_append(seq![0x2Fu8], join(st));
    }
}

// ---------------------------------------------------------------- section 7.1: responses fit in a frame,
// and no 16-bit length or count field is truncated

spec fn weight(st: Seq<Seq<u8>>) -> int
    decreases st.len(),
{
    if st.len() == 0 { 0 } else { weight(st.drop_last()) + st.last().len() + 1 }
}

proof fn weight_nonneg(st: Seq<Seq<u8>>)
    ensures weight(st) >= 0,
    decreases st.len(),
{
    if st.len() > 0 { weight_nonneg(st.drop_last()); }
}

proof fn split_weight(p: Seq<u8>)
    ensures split(p).len() >= 1, weight(split(p)) == p.len() + 1,
    decreases p.len(),
{
    if p.len() == 0 {
        assert(split(p).drop_last().len() == 0);
        assert(weight(split(p).drop_last()) == 0);
        assert(split(p).last().len() == 0);
    } else {
        let a = split(p.drop_last());
        split_weight(p.drop_last());
        if p.last() == 0x2F {
            assert(split(p).drop_last() =~= a);
        } else {
            assert(split(p).drop_last() =~= a.drop_last());
        }
    }
}

proof fn walk_weight(segs: Seq<Seq<u8>>)
    ensures walk(segs) matches Some(st) ==> weight(st) <= weight(segs),
    decreases segs.len(),
{
    if segs.len() > 0 {
        walk_weight(segs.drop_last());
        if let Some(st) = walk(segs.drop_last()) {
            assert(st.push(segs.last()).drop_last() =~= st);
        }
    }
}

proof fn join_weight(st: Seq<Seq<u8>>)
    ensures join(st).len() <= weight(st),
    decreases st.len(),
{
    if st.len() > 0 {
        join_weight(st.drop_last());
        weight_nonneg(st.drop_last());
    }
}

pub proof fn canon_length(p: Seq<u8>)
    ensures canon(p) matches Some(c) ==> c.len() <= p.len() + 2,
{
    split_weight(p);
    walk_weight(split(p));
    if let Some(st) = walk(split(p)) { join_weight(st); }
}

/// Bytes of all tokens of one segment.
pub open spec fn seg_bytes(seg: Seq<Seq<u8>>) -> int
    decreases seg.len(),
{
    if seg.len() == 0 { 0 } else { seg_bytes(seg.drop_last()) + seg.last().len() }
}

pub open spec fn segs_bytes(segs: Seq<Seq<Seq<u8>>>) -> int
    decreases segs.len(),
{
    if segs.len() == 0 { 0 } else { segs_bytes(segs.drop_last()) + seg_bytes(segs.last()) }
}

proof fn seg_push(seg: Seq<Seq<u8>>, t: Seq<u8>)
    ensures seg_bytes(seg.push(t)) == seg_bytes(seg) + t.len(),
{
    assert(seg.push(t).drop_last() =~= seg);
}

proof fn segs_push(segs: Seq<Seq<Seq<u8>>>, s: Seq<Seq<u8>>)
    ensures segs_bytes(segs.push(s)) == segs_bytes(segs) + seg_bytes(s),
{
    assert(segs.push(s).drop_last() =~= segs);
}

/// The lexer never outputs more token bytes than it has read.
proof fn lex_run_bytes(c: Seq<u8>, st: LexState)
    requires
        0 <= st.i <= c.len(),
        segs_bytes(st.segs) + seg_bytes(st.seg) + st.tok.len() <= st.i,
    ensures
        lex_run(c, st) matches LexResult::Lexed(segs) ==> segs_bytes(segs) <= c.len(),
    decreases c.len() - st.i,
{
    let e = end_tok(st);
    seg_push(st.seg, st.tok);
    segs_push(e.segs, e.seg);
    if st.i < c.len() {
        lex_step_progress(c, st);
        match lex_step(c, st) {
            LexStep::Fail(_, _) => {},
            LexStep::Go(next) => {
                assert(segs_bytes(next.segs) + seg_bytes(next.seg) + next.tok.len() <= next.i) by {
                    assert(seg_bytes(Seq::<Seq<u8>>::empty()) == 0);
                }
                lex_run_bytes(c, next);
            },
        }
    }
}

// ---------------------------------------------------------------- D3: no forbidden byte is skipped

pub open spec fn clean(c: Seq<u8>, from: int, to: int) -> bool {
    forall|k: int| from <= k < to ==> !forbidden(#[trigger] c[k])
}

proof fn skip_digits_clean(c: Seq<u8>, j: int)
    requires 0 <= j,
    ensures clean(c, j, skip_digits(c, j)),
    decreases c.len() - j,
{
    if j < c.len() && digit(c[j]) { skip_digits_clean(c, j + 1); }
}

proof fn skip_blanks_clean(c: Seq<u8>, j: int)
    requires 0 <= j,
    ensures clean(c, j, skip_blanks(c, j)),
    decreases c.len() - j,
{
    if j < c.len() && (c[j] == 0x20 || c[j] == 0x09) { skip_blanks_clean(c, j + 1); }
}

proof fn redir_clean(c: Seq<u8>, s: int, allow_fd: bool)
    requires 0 <= s < c.len(), c[s] == 0x3E,
    ensures redir(c, s, allow_fd) matches Some(j) ==> clean(c, s, j),
{
    skip_digits_clean(c, s + 2);
    skip_blanks_clean(c, s + 1);
    skip_blanks_clean(c, s + 2);
    let i2 = if s + 1 < c.len() && c[s + 1] == 0x3E { s + 2 } else { s + 1 };
    let i3 = skip_blanks(c, i2);
    skip_blanks_ge(c, i2);
    if redir(c, s, allow_fd) is Some && !(s + 1 < c.len() && c[s + 1] == 0x26) {
        let w = c.subrange(i3, i3 + 9);
        assert(w =~= dev_null());
        assert forall|k: int| s <= k < i3 + 9 implies !forbidden(#[trigger] c[k]) by {
            if k >= i3 { assert(c[k] == w[k - i3]); assert(!forbidden(dev_null()[k - i3])); }
        }
    }
}

proof fn lex_run_clean(c: Seq<u8>, st: LexState)
    requires 0 <= st.i <= c.len(),
    ensures lex_run(c, st) is Lexed ==> clean(c, st.i, c.len() as int),
    decreases c.len() - st.i,
{
    if st.i < c.len() {
        lex_step_progress(c, st);
        if c[st.i] == 0x3E { redir_clean(c, st.i, true); }
        if st.i + 1 < c.len() && c[st.i + 1] == 0x3E { redir_clean(c, st.i + 1, false); }
        if let LexStep::Go(next) = lex_step(c, st) {
            lex_run_clean(c, next);
            assert(clean(c, st.i, next.i));
        }
    }
}

/// A command with a forbidden byte anywhere is never LEXED; in particular no redirection skips one.
pub proof fn lexed_is_clean(c: Seq<u8>)
    ensures lex(c) is Lexed ==> clean(c, 0, c.len() as int),
{
    lex_run_clean(c, lex_init());
}

proof fn seg_bytes_bounds(seg: Seq<Seq<u8>>)
    ensures
        seg_bytes(seg) >= 0,
        forall|i: int| 0 <= i < seg.len() ==> (#[trigger] seg[i]).len() <= seg_bytes(seg),
        enc_tokens(seg).len() == 2 * seg.len() + seg_bytes(seg),
    decreases seg.len(),
{
    if seg.len() > 0 {
        let d = seg.drop_last();
        seg_bytes_bounds(d);
        assert forall|i: int| 0 <= i < seg.len() implies (#[trigger] seg[i]).len() <= seg_bytes(seg) by {
            if i < d.len() { assert(d[i] == seg[i]); }
        }
    }
}

proof fn segs_bytes_bounds(segs: Seq<Seq<Seq<u8>>>)
    ensures
        segs_bytes(segs) >= 0,
        token_count(segs) >= 0,
        forall|i: int| 0 <= i < segs.len() ==> seg_bytes(#[trigger] segs[i]) <= segs_bytes(segs),
        forall|i: int| 0 <= i < segs.len() ==> (#[trigger] segs[i]).len() <= token_count(segs),
        enc_segments(segs).len() == 2 * segs.len() + 2 * token_count(segs) + segs_bytes(segs),
    decreases segs.len(),
{
    if segs.len() > 0 {
        let d = segs.drop_last();
        segs_bytes_bounds(d);
        seg_bytes_bounds(segs.last());
        assert forall|i: int| 0 <= i < segs.len() implies seg_bytes(#[trigger] segs[i]) <= segs_bytes(segs)
            && segs[i].len() <= token_count(segs) by {
            if i < d.len() { assert(d[i] == segs[i]); }
        }
    }
}

/// Every count and length in a LEXED response fits its 16-bit field.
pub proof fn lex_fields_fit(c: Seq<u8>)
    requires c.len() <= 24576,
    ensures
        lex(c) matches LexResult::Lexed(segs) ==> lex_within_caps(segs) ==> {
            &&& segs.len() <= 0xFFFF
            &&& forall|i: int| 0 <= i < segs.len() ==> (#[trigger] segs[i]).len() <= 0xFFFF
            &&& forall|i: int, j: int| 0 <= i < segs.len() && 0 <= j < segs[i].len() ==> (#[trigger] segs[i][j]).len() <= 0xFFFF
            &&& enc_segments(segs).len() <= 128 + 1024 + 24576
        },
{
    lex_run_bytes(c, lex_init());
    if let LexResult::Lexed(segs) = lex(c) {
        segs_bytes_bounds(segs);
        assert forall|i: int, j: int| 0 <= i < segs.len() && 0 <= j < segs[i].len() implies (#[trigger] segs[i][j]).len() <= c.len() by {
            seg_bytes_bounds(segs[i]);
        }
    }
}

pub proof fn response_fits(b: Seq<u8>)
    ensures 1 <= response(b).len() <= 65536,
{
    if let Some(r) = parse_path(b) { canon_length(r.path); }
    if let Some(cmd) = parse_cmd(b) {
        if cmd.len() <= 24576 { lex_fields_fit(cmd); }
    }
}

/// Every response of the core fits in a frame, so the shim's 32-bit length is exact.
pub proof fn theorem_response_size(body: Vec<u8>, out: Vec<u8>)
    requires call_ensures(handle, (&body,), out),
    ensures 1 <= out@.len() <= 65536,
{
    response_fits(body@);
}

// ---------------------------------------------------------------- the hypotheses of I1, I2 and I4 are satisfiable

pub open spec fn path_a() -> Seq<u8> {
    seq![0x2Fu8, 0x61u8]
}

pub open spec fn two_stages() -> Seq<u8> {
    seq![0x61u8, 0x7Cu8, 0x62u8]
}

pub open spec fn two_segments() -> Seq<Seq<Seq<u8>>> {
    seq![seq![seq![0x61u8]], seq![seq![0x62u8]]]
}

/// Default-mode policy with only a deny list.
pub open spec fn only_deny(deny: Seq<Seq<u8>>) -> Policy {
    let e = Seq::<Seq<u8>>::empty();
    Policy { protected: e, safe: e, global_deny: e, global_allow_override: e, allow: e, deny }
}

/// A frame with path `/a` and protected = ["/a"].
proof fn i1_has_instances()
    ensures
        exists|b: Seq<u8>| b.len() > 0 && b[0] == 0x01
            && (#[trigger] parse_path(b) matches Some(r) && crate::invariants::protected_path(r.path, r.pol)),
{
    let b = seq![1u8, 0, 2, 0x2F, 0x61, 0, 1, 0, 2, 0x2F, 0x61, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0];
    let p = path_a();
    let r = path_instance(b);
    assert(!is_safe(Seq::<Seq<u8>>::empty(), key(p)));
    assert(any(seq![path_a()], path_a())) by (compute_only);
    assert(r.pol.protected =~= seq![p]);
    assert(crate::invariants::protected_path(r.path, r.pol));
}

proof fn path_instance(b: Seq<u8>) -> (r: PathReq)
    requires
        b == seq![1u8, 0, 2, 0x2F, 0x61, 0, 1, 0, 2, 0x2F, 0x61, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0],
    ensures
        parse_path(b) == Some(r),
        r.path == seq![0x2Fu8, 0x61u8],
        r.pol.protected == seq![seq![0x2Fu8, 0x61u8]],
        r.pol.safe.len() == 0,
{
    assert(b.subrange(3, 5) =~= seq![0x2Fu8, 0x61u8]);
    assert(b.subrange(9, 11) =~= seq![0x2Fu8, 0x61u8]);
    assert(rd_items(b, 11, 0) == Some((Seq::<Seq<u8>>::empty(), 11int)));
    let (l, _) = rd_list(b, 5)->0;
    assert(l =~= seq![seq![0x2Fu8, 0x61u8]]);
    parse_path(b)->0
}

/// `a|b` with classes [READ, SECRET].
proof fn i4_has_instances()
    ensures
        exists|b: Seq<u8>| b.len() > 0 && b[0] == 0x03
            && (#[trigger] parse_agg(b) matches Some(r) && agg_req_within_caps(r)
                && crate::invariants::reaches_step_5(r.cmd, r.cls) && crate::invariants::has_secret(r.cls)),
{
    let b = seq![3u8, 0, 3, 0x61, 0x7C, 0x62, 0, 0, 2, 0, 5];
    let cmd = two_stages();
    let segs = two_segments();
    assert(b.subrange(3, 6) =~= cmd);
    assert(b.subrange(9, 11) =~= seq![0u8, 5u8]);
    assert(lex(two_stages()) =~~= LexResult::Lexed(two_segments())) by (compute_only);
    assert(valid_utf8(two_stages()) && !blank(two_stages()) && lex_within_caps(two_segments())) by (compute_only);
    let r = parse_agg(b)->0;
    assert(r.cls[1] == 5);
}

/// Command `\xFF` with rawSecretHit = 1 is answered OK, so part 1 of I4 has instances.
proof fn i4_raw_has_instances()
    ensures
        exists|b: Seq<u8>| b.len() > 0 && b[0] == 0x03
            && (#[trigger] parse_agg(b) matches Some(r) && r.raw_secret_hit) && response(b)[0] == 0x00,
{
    let b = seq![3u8, 0, 1, 0xFF, 1, 0, 0];
    assert(b.subrange(3, 4) =~= seq![0xFFu8]);
    assert(!valid_utf8(seq![0xFFu8])) by (compute_only);
    let r = parse_agg(b)->0;
    assert(r.raw_secret_hit && r.cls.len() == 0);
}

/// The empty policy and its extension by one deny rule both let `/a` through.
proof fn i2_has_instances()
    ensures
        exists|p: Seq<u8>, a: Policy, b: Policy| crate::invariants::extends(a, b) && a != b
            && path_req_within_caps(PathReq { path: p, pol: b }) && policy_ok(b)
            && #[trigger] crate::invariants::no_rule_blocks(p, b) && #[trigger] crate::invariants::no_rule_blocks(p, a),
{
    let p = path_a();
    let g = two_stages();
    let a = only_deny(Seq::<Seq<u8>>::empty());
    let b = only_deny(seq![g]);
    assert(eval(path_a(), only_deny(Seq::<Seq<u8>>::empty())) =~= (0u8, path_a())) by (compute_only);
    assert(eval(path_a(), only_deny(seq![two_stages()])) =~= (0u8, path_a())) by (compute_only);
    assert(valid_utf8(two_stages())) by (compute_only);
    assert(a.deny.len() == 0 && b.deny.len() == 1);
    assert(crate::invariants::no_rule_blocks(p, b));
    assert(crate::invariants::no_rule_blocks(p, a));
}

/// `/a` with deny = ["/a"], overridden globally and not on the allowlist, meets the premise of the second clause of I2.
proof fn i2_server_deny_has_instances()
    ensures
        exists|p: Seq<u8>, a: Policy| path_req_within_caps(PathReq { path: p, pol: a }) && policy_ok(a) && a.allow.len() > 0
            && any(a.global_allow_override, p) && !any(a.allow, p) && #[trigger] crate::invariants::server_denies(p, a),
{
    let p = path_a();
    let a = Policy { global_allow_override: seq![p], allow: seq![two_stages()], ..only_deny(seq![p]) };
    assert(any(seq![path_a()], path_a()) && !any(seq![two_stages()], path_a())) by (compute_only);
    assert(valid_utf8(path_a()) && valid_utf8(two_stages()) && !has_wildcard(path_a())) by (compute_only);
    assert(canon(path_a()) =~~= Some(path_a())) by (compute_only);
    assert(!any(a.protected, p));
    assert(crate::invariants::reaches_step_7(p, a));
    assert(path_req_within_caps(PathReq { path: p, pol: a }) && policy_ok(a));
    assert(any(a.global_allow_override, p) && !any(a.allow, p) && crate::invariants::server_denies(p, a));
}

} // verus!
