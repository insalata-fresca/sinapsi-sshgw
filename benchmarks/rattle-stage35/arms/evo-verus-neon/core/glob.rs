use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::utf8::key_exec;

verus! {

/// Equivalence between `match_tokens_spec` and the literal prose concatenation definition
/// `match_tokens_concat` (Section 4).
proof fn lemma_star_prefix_concat(rest: Seq<GlobTok>, u: Seq<u16>, k: int)
    requires
        0 <= k <= u.len(),
        forall|i: int| 0 <= i < k ==> u[i] != 0x002Fu16,
        match_tokens_spec(rest, u.subrange(k, u.len() as int)),
    ensures
        match_tokens_spec(seq![GlobTok::Star] + rest, u),
    decreases k,
{
    let toks = seq![GlobTok::Star] + rest;
    assert(toks[0] == GlobTok::Star);
    assert(toks.skip(1) =~= rest);
    if k == 0 {
        assert(u.subrange(0, u.len() as int) =~= u);
    } else {
        let u1 = u.skip(1);
        assert(u[0] != 0x002Fu16);
        assert(u1.subrange(k - 1, u1.len() as int) =~= u.subrange(k, u.len() as int));
        lemma_star_prefix_concat(rest, u1, k - 1);
    }
}

proof fn lemma_dstar_prefix_concat(rest: Seq<GlobTok>, u: Seq<u16>, k: int)
    requires
        0 <= k <= u.len(),
        forall|i: int| 0 <= i < k ==> u[i] != 0x000Au16,
        match_tokens_spec(rest, u.subrange(k, u.len() as int)),
    ensures
        match_tokens_spec(seq![GlobTok::DStar] + rest, u),
    decreases k,
{
    let toks = seq![GlobTok::DStar] + rest;
    assert(toks[0] == GlobTok::DStar);
    assert(toks.skip(1) =~= rest);
    if k == 0 {
        assert(u.subrange(0, u.len() as int) =~= u);
    } else {
        let u1 = u.skip(1);
        assert(u[0] != 0x000Au16);
        assert(u1.subrange(k - 1, u1.len() as int) =~= u.subrange(k, u.len() as int));
        lemma_dstar_prefix_concat(rest, u1, k - 1);
    }
}

pub proof fn lemma_match_tokens_equiv(toks: Seq<GlobTok>, u: Seq<u16>)
    ensures
        match_tokens_spec(toks, u) <==> match_tokens_concat(toks, u),
    decreases toks.len(), u.len(),
{
    if toks.len() == 0 {
    } else {
        let rest = toks.skip(1);
        assert(toks =~= seq![toks[0]] + rest);
        match toks[0] {
            GlobTok::Lit(c) => {
                if match_tokens_spec(toks, u) {
                    lemma_match_tokens_equiv(rest, u.skip(1));
                    assert(in_token_lang(toks[0], u.subrange(0, 1)));
                    assert(u.subrange(1, u.len() as int) =~= u.skip(1));
                }
                if match_tokens_concat(toks, u) {
                    let k = choose|k: int|
                        0 <= k <= u.len()
                            && in_token_lang(toks[0], u.subrange(0, k))
                            && match_tokens_concat(rest, u.subrange(k, u.len() as int));
                    assert(k == 1);
                    assert(u[0] == c);
                    assert(u.subrange(1, u.len() as int) =~= u.skip(1));
                    lemma_match_tokens_equiv(rest, u.skip(1));
                }
            }
            GlobTok::QMark => {
                if match_tokens_spec(toks, u) {
                    lemma_match_tokens_equiv(rest, u.skip(1));
                    assert(in_token_lang(toks[0], u.subrange(0, 1)));
                    assert(u.subrange(1, u.len() as int) =~= u.skip(1));
                }
                if match_tokens_concat(toks, u) {
                    let k = choose|k: int|
                        0 <= k <= u.len()
                            && in_token_lang(toks[0], u.subrange(0, k))
                            && match_tokens_concat(rest, u.subrange(k, u.len() as int));
                    assert(k == 1);
                    assert(u[0] != 0x002Fu16);
                    assert(u.subrange(1, u.len() as int) =~= u.skip(1));
                    lemma_match_tokens_equiv(rest, u.skip(1));
                }
            }
            GlobTok::Star => {
                if match_tokens_spec(toks, u) {
                    if match_tokens_spec(rest, u) {
                        lemma_match_tokens_equiv(rest, u);
                        assert(in_token_lang(GlobTok::Star, u.subrange(0, 0)));
                        assert(u.subrange(0, u.len() as int) =~= u);
                    } else {
                        lemma_match_tokens_equiv(toks, u.skip(1));
                        let k1 = choose|k: int|
                            0 <= k <= u.skip(1).len()
                                && in_token_lang(GlobTok::Star, u.skip(1).subrange(0, k))
                                && match_tokens_concat(rest, u.skip(1).subrange(k, u.skip(1).len() as int));
                        let k = k1 + 1;
                        assert forall|idx: int| 0 <= idx < k implies u.subrange(0, k)[idx] != 0x002Fu16 by {
                            if idx > 0 {
                                assert(u.skip(1).subrange(0, k1)[idx - 1] == u[idx]);
                            }
                        };
                        assert(in_token_lang(GlobTok::Star, u.subrange(0, k)));
                        assert(u.subrange(k, u.len() as int) =~= u.skip(1).subrange(k1, u.skip(1).len() as int));
                    }
                }
                if match_tokens_concat(toks, u) {
                    let k = choose|k: int|
                        0 <= k <= u.len()
                            && in_token_lang(GlobTok::Star, u.subrange(0, k))
                            && match_tokens_concat(rest, u.subrange(k, u.len() as int));
                    lemma_match_tokens_equiv(rest, u.subrange(k, u.len() as int));
                    lemma_star_prefix_concat(rest, u, k);
                }
            }
            GlobTok::DStar => {
                if match_tokens_spec(toks, u) {
                    if match_tokens_spec(rest, u) {
                        lemma_match_tokens_equiv(rest, u);
                        assert(in_token_lang(GlobTok::DStar, u.subrange(0, 0)));
                        assert(u.subrange(0, u.len() as int) =~= u);
                    } else {
                        lemma_match_tokens_equiv(toks, u.skip(1));
                        let k1 = choose|k: int|
                            0 <= k <= u.skip(1).len()
                                && in_token_lang(GlobTok::DStar, u.skip(1).subrange(0, k))
                                && match_tokens_concat(rest, u.skip(1).subrange(k, u.skip(1).len() as int));
                        let k = k1 + 1;
                        assert forall|idx: int| 0 <= idx < k implies u.subrange(0, k)[idx] != 0x000Au16 by {
                            if idx > 0 {
                                assert(u.skip(1).subrange(0, k1)[idx - 1] == u[idx]);
                            }
                        };
                        assert(in_token_lang(GlobTok::DStar, u.subrange(0, k)));
                        assert(u.subrange(k, u.len() as int) =~= u.skip(1).subrange(k1, u.skip(1).len() as int));
                    }
                }
                if match_tokens_concat(toks, u) {
                    let k = choose|k: int|
                        0 <= k <= u.len()
                            && in_token_lang(GlobTok::DStar, u.subrange(0, k))
                            && match_tokens_concat(rest, u.subrange(k, u.len() as int));
                    assert forall|i: int| 0 <= i < k implies u[i] != 0x000Au16 by {
                        assert(u.subrange(0, k)[i] == u[i]);
                    };
                    lemma_match_tokens_equiv(rest, u.subrange(k, u.len() as int));
                    lemma_dstar_prefix_concat(rest, u, k);
                }
            }
        }
    }
}

/// Equivalence between `match_tokens_a_spec` and `match_tokens_a_concat` (Section 4 + D1).
pub proof fn lemma_match_tokens_a_equiv(toks: Seq<GlobTok>, u: Seq<u16>)
    ensures
        match_tokens_a_spec(toks, u) <==> match_tokens_a_concat(toks, u),
{
    lemma_match_tokens_equiv(toks, u);
    if has_subtree_root_alt(toks) {
        lemma_match_tokens_equiv(toks.subrange(0, toks.len() - 2), u);
    }
}

pub fn tokenize_units_exec(u: &[u16]) -> (toks: Vec<GlobTok>)
    ensures
        toks@ == tokenize_units_from(u@, 0),
        toks@.len() <= u@.len(),
{
    let n = u.len();
    let mut toks: Vec<GlobTok> = Vec::new();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == u@.len(),
            toks@.len() <= i,
            tokenize_units_from(u@, 0) =~= toks@ + tokenize_units_from(u@, i as int),
        decreases n - i,
    {
        let ghost prev = toks@;
        if u[i] == 0x002Au16 {
            if i + 1 < n && u[i + 1] == 0x002Au16 {
                toks.push(GlobTok::DStar);
                proof {
                    assert(tokenize_units_from(u@, i as int) =~= seq![GlobTok::DStar] + tokenize_units_from(u@, (i + 2) as int));
                    assert(toks@ =~= prev + seq![GlobTok::DStar]);
                }
                i = i + 2;
            } else {
                toks.push(GlobTok::Star);
                proof {
                    assert(tokenize_units_from(u@, i as int) =~= seq![GlobTok::Star] + tokenize_units_from(u@, (i + 1) as int));
                    assert(toks@ =~= prev + seq![GlobTok::Star]);
                }
                i = i + 1;
            }
        } else if u[i] == 0x003Fu16 {
            toks.push(GlobTok::QMark);
            proof {
                assert(tokenize_units_from(u@, i as int) =~= seq![GlobTok::QMark] + tokenize_units_from(u@, (i + 1) as int));
                assert(toks@ =~= prev + seq![GlobTok::QMark]);
            }
            i = i + 1;
        } else {
            toks.push(GlobTok::Lit(u[i]));
            proof {
                assert(tokenize_units_from(u@, i as int) =~= seq![GlobTok::Lit(u@[i as int])] + tokenize_units_from(u@, (i + 1) as int));
                assert(toks@ =~= prev + seq![GlobTok::Lit(u@[i as int])]);
            }
            i = i + 1;
        }
    }
    proof {
        assert(tokenize_units_from(u@, n as int) =~= Seq::empty());
        assert(toks@ =~= tokenize_units_from(u@, 0));
    }
    toks
}

pub fn tokenize_glob_exec(g: &[u8]) -> (toks: Vec<GlobTok>)
    requires
        is_valid_utf8(g@),
    ensures
        toks@ == tokenize_glob(g@),
        toks@.len() <= g@.len(),
{
    let k = key_exec(g);
    tokenize_units_exec(&k)
}

proof fn lemma_false_suffix_step(toks: Seq<GlobTok>, k: Seq<u16>, i: int, j: int)
    requires
        0 < i <= toks.len(),
        0 <= j <= k.len(),
        forall|m: int| 0 <= m <= k.len() ==> !match_tokens_spec(toks.skip(i), k.skip(m)),
    ensures
        !match_tokens_spec(toks.skip(i - 1), k.skip(j)),
    decreases k.len() - j,
{
    let t = toks.skip(i - 1);
    assert(t.len() > 0);
    assert(t.skip(1) =~= toks.skip(i));
    let u = k.skip(j);
    match t[0] {
        GlobTok::Lit(_) | GlobTok::QMark => {
            if u.len() > 0 {
                assert(u.skip(1) =~= k.skip(j + 1));
                assert(!match_tokens_spec(toks.skip(i), k.skip(j + 1)));
            }
        }
        GlobTok::Star | GlobTok::DStar => {
            assert(!match_tokens_spec(toks.skip(i), k.skip(j)));
            if u.len() > 0 {
                assert(u.skip(1) =~= k.skip(j + 1));
                lemma_false_suffix_step(toks, k, i, j + 1);
            }
        }
    }
}

proof fn lemma_false_suffix_all(toks: Seq<GlobTok>, k: Seq<u16>, i: int)
    requires
        0 <= i <= toks.len(),
        forall|m: int| 0 <= m <= k.len() ==> !match_tokens_spec(toks.skip(i), k.skip(m)),
    ensures
        !match_tokens_spec(toks, k),
    decreases i,
{
    if i == 0 {
        assert(toks.skip(0) =~= toks);
        assert(k.skip(0) =~= k);
    } else {
        assert forall|m: int| 0 <= m <= k.len() implies !match_tokens_spec(toks.skip(i - 1), k.skip(m)) by {
            lemma_false_suffix_step(toks, k, i, m);
        };
        lemma_false_suffix_all(toks, k, i - 1);
    }
}

pub fn match_tokens_exec(toks: &[GlobTok], k: &[u16]) -> (m: bool)
    requires
        k@.len() <= MAX_PATH_LEN,
    ensures
        m == match_tokens_spec(toks@, k@),
{
    let m_len = toks.len();
    let n = k.len();
    let mut dp: Vec<bool> = Vec::new();
    let mut cur: Vec<bool> = Vec::new();
    let mut init_j: usize = 0;
    while init_j <= n
        invariant
            init_j <= n + 1,
            n == k@.len(),
            n <= MAX_PATH_LEN,
            dp@.len() == init_j,
            cur@.len() == init_j,
            forall|j: int| 0 <= j < init_j as int ==> dp@[j] == (j == n as int),
        decreases n + 1 - init_j,
    {
        dp.push(init_j == n);
        cur.push(false);
        init_j = init_j + 1;
    }

    proof {
        assert(toks@.skip(m_len as int) =~= Seq::empty());
        assert forall|j: int| 0 <= j <= n as int
            implies dp@[j] == match_tokens_spec(toks@.skip(m_len as int), k@.skip(j)) by {
            assert(k@.skip(j).len() == n - j);
        };
    }

    let mut i: usize = m_len;
    while i > 0
        invariant
            i <= m_len,
            m_len == toks@.len(),
            n == k@.len(),
            n <= MAX_PATH_LEN,
            dp@.len() == n + 1,
            cur@.len() == n + 1,
            forall|j: int| 0 <= j <= n as int ==> dp@[j] == match_tokens_spec(toks@.skip(i as int), k@.skip(j)),
        decreases i,
    {
        i = i - 1;
        let tok = toks[i];
        let mut any_true: bool = false;
        proof {
            assert(toks@.skip(i as int).len() > 0);
            assert(toks@.skip(i as int)[0] == tok);
            assert(toks@.skip(i as int).skip(1) =~= toks@.skip((i + 1) as int));
        }

        match tok {
            GlobTok::Lit(c) => {
                cur.set(n, false);
                let mut j: usize = 0;
                while j < n
                    invariant
                        j <= n,
                        n == k@.len(),
                        dp@.len() == n + 1,
                        cur@.len() == n + 1,
                        tok == GlobTok::Lit(c),
                        toks@.skip(i as int).len() > 0,
                        toks@.skip(i as int)[0] == tok,
                        toks@.skip(i as int).skip(1) =~= toks@.skip((i + 1) as int),
                        forall|q: int| 0 <= q <= n as int ==> dp@[q] == match_tokens_spec(toks@.skip((i + 1) as int), k@.skip(q)),
                        cur@[n as int] == false,
                        forall|q: int| 0 <= q < j as int ==> cur@[q] == match_tokens_spec(toks@.skip(i as int), k@.skip(q)),
                        !any_true ==> (forall|q: int| 0 <= q < j as int ==> !cur@[q]),
                    decreases n - j,
                {
                    let v = k[j] == c && dp[j + 1];
                    cur.set(j, v);
                    if v {
                        any_true = true;
                    }
                    proof {
                        assert(k@.skip(j as int).len() > 0);
                        assert(k@.skip(j as int)[0] == k@[j as int]);
                        assert(k@.skip(j as int).skip(1) =~= k@.skip((j + 1) as int));
                    }
                    j = j + 1;
                }
                proof {
                    assert(k@.skip(n as int).len() == 0);
                    assert(!match_tokens_spec(toks@.skip(i as int), k@.skip(n as int)));
                }
            }
            GlobTok::QMark => {
                cur.set(n, false);
                let mut j: usize = 0;
                while j < n
                    invariant
                        j <= n,
                        n == k@.len(),
                        dp@.len() == n + 1,
                        cur@.len() == n + 1,
                        tok == GlobTok::QMark,
                        toks@.skip(i as int).len() > 0,
                        toks@.skip(i as int)[0] == tok,
                        toks@.skip(i as int).skip(1) =~= toks@.skip((i + 1) as int),
                        forall|q: int| 0 <= q <= n as int ==> dp@[q] == match_tokens_spec(toks@.skip((i + 1) as int), k@.skip(q)),
                        cur@[n as int] == false,
                        forall|q: int| 0 <= q < j as int ==> cur@[q] == match_tokens_spec(toks@.skip(i as int), k@.skip(q)),
                        !any_true ==> (forall|q: int| 0 <= q < j as int ==> !cur@[q]),
                    decreases n - j,
                {
                    let v = k[j] != 0x002Fu16 && dp[j + 1];
                    cur.set(j, v);
                    if v {
                        any_true = true;
                    }
                    proof {
                        assert(k@.skip(j as int).len() > 0);
                        assert(k@.skip(j as int)[0] == k@[j as int]);
                        assert(k@.skip(j as int).skip(1) =~= k@.skip((j + 1) as int));
                    }
                    j = j + 1;
                }
                proof {
                    assert(k@.skip(n as int).len() == 0);
                    assert(!match_tokens_spec(toks@.skip(i as int), k@.skip(n as int)));
                }
            }
            GlobTok::Star => {
                let last = dp[n];
                cur.set(n, last);
                if last {
                    any_true = true;
                }
                proof {
                    assert(k@.skip(n as int).len() == 0);
                    assert(cur@[n as int] == match_tokens_spec(toks@.skip(i as int), k@.skip(n as int)));
                }
                let mut j: usize = n;
                while j > 0
                    invariant
                        j <= n,
                        n == k@.len(),
                        dp@.len() == n + 1,
                        cur@.len() == n + 1,
                        tok == GlobTok::Star,
                        toks@.skip(i as int).len() > 0,
                        toks@.skip(i as int)[0] == tok,
                        toks@.skip(i as int).skip(1) =~= toks@.skip((i + 1) as int),
                        forall|q: int| 0 <= q <= n as int ==> dp@[q] == match_tokens_spec(toks@.skip((i + 1) as int), k@.skip(q)),
                        forall|q: int| j as int <= q <= n as int ==> cur@[q] == match_tokens_spec(toks@.skip(i as int), k@.skip(q)),
                        !any_true ==> (forall|q: int| j as int <= q <= n as int ==> !cur@[q]),
                    decreases j,
                {
                    j = j - 1;
                    let v = dp[j] || (k[j] != 0x002Fu16 && cur[j + 1]);
                    cur.set(j, v);
                    if v {
                        any_true = true;
                    }
                    proof {
                        assert(k@.skip(j as int).len() > 0);
                        assert(k@.skip(j as int)[0] == k@[j as int]);
                        assert(k@.skip(j as int).skip(1) =~= k@.skip((j + 1) as int));
                    }
                }
            }
            GlobTok::DStar => {
                let last = dp[n];
                cur.set(n, last);
                if last {
                    any_true = true;
                }
                proof {
                    assert(k@.skip(n as int).len() == 0);
                    assert(cur@[n as int] == match_tokens_spec(toks@.skip(i as int), k@.skip(n as int)));
                }
                let mut j: usize = n;
                while j > 0
                    invariant
                        j <= n,
                        n == k@.len(),
                        dp@.len() == n + 1,
                        cur@.len() == n + 1,
                        tok == GlobTok::DStar,
                        toks@.skip(i as int).len() > 0,
                        toks@.skip(i as int)[0] == tok,
                        toks@.skip(i as int).skip(1) =~= toks@.skip((i + 1) as int),
                        forall|q: int| 0 <= q <= n as int ==> dp@[q] == match_tokens_spec(toks@.skip((i + 1) as int), k@.skip(q)),
                        forall|q: int| j as int <= q <= n as int ==> cur@[q] == match_tokens_spec(toks@.skip(i as int), k@.skip(q)),
                        !any_true ==> (forall|q: int| j as int <= q <= n as int ==> !cur@[q]),
                    decreases j,
                {
                    j = j - 1;
                    let v = dp[j] || (k[j] != 0x000Au16 && cur[j + 1]);
                    cur.set(j, v);
                    if v {
                        any_true = true;
                    }
                    proof {
                        assert(k@.skip(j as int).len() > 0);
                        assert(k@.skip(j as int)[0] == k@[j as int]);
                        assert(k@.skip(j as int).skip(1) =~= k@.skip((j + 1) as int));
                    }
                }
            }
        }

        let tmp = dp;
        dp = cur;
        cur = tmp;

        if !any_true {
            proof {
                assert forall|m: int| 0 <= m <= k@.len()
                    implies !match_tokens_spec(toks@.skip(i as int), k@.skip(m)) by {
                    assert(!dp@[m]);
                };
                lemma_false_suffix_all(toks@, k@, i as int);
            }
            return false;
        }
    }

    proof {
        assert(toks@.skip(0) =~= toks@);
        assert(k@.skip(0) =~= k@);
    }
    dp[0]
}

pub fn has_subtree_root_alt_exec(toks: &[GlobTok]) -> (res: bool)
    ensures
        res == has_subtree_root_alt(toks@),
{
    let m = toks.len();
    if m < 3 {
        false
    } else {
        match (toks[m - 2], toks[m - 1]) {
            (GlobTok::Lit(c), GlobTok::DStar) => c == 0x002Fu16,
            _ => false,
        }
    }
}

pub fn match_tokens_a_exec(toks: &[GlobTok], k: &[u16]) -> (m: bool)
    requires
        k@.len() <= MAX_PATH_LEN,
    ensures
        m == match_tokens_a_spec(toks@, k@),
{
    if match_tokens_exec(toks, k) {
        return true;
    }
    if has_subtree_root_alt_exec(toks) {
        let prefix = vstd::slice::slice_subrange(toks, 0, toks.len() - 2);
        match_tokens_exec(prefix, k)
    } else {
        false
    }
}

pub fn match_glob_key_exec(g: &[u8], k: &[u16]) -> (m: bool)
    requires
        is_valid_utf8(g@),
        k@.len() <= MAX_PATH_LEN,
    ensures
        m == match_glob_key_spec(g@, k@),
{
    let toks = tokenize_glob_exec(g);
    if match_tokens_a_exec(&toks, k) {
        return true;
    }
    let n = k.len();
    if n > 0 && k[n - 1] == 0x000Au16 {
        let trimmed = vstd::slice::slice_subrange(k, 0, n - 1);
        match_tokens_a_exec(&toks, trimmed)
    } else {
        false
    }
}

} // verus!
