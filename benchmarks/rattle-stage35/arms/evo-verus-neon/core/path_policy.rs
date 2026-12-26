use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::utf8::*;
use crate::glob::match_glob_key_exec;

verus! {

#[derive(Copy, Clone)]
pub struct Span {
    pub start: usize,
    pub len: usize,
}

pub open spec fn span_valid(frame: Seq<u8>, sp: Span) -> bool {
    sp.start as int + sp.len as int <= frame.len()
}

pub open spec fn span_view(frame: Seq<u8>, sp: Span) -> Seq<u8> {
    frame.subrange(sp.start as int, sp.start as int + sp.len as int)
}

pub open spec fn spans_valid(frame: Seq<u8>, sps: Seq<Span>) -> bool {
    forall|i: int| 0 <= i < sps.len() ==> span_valid(frame, sps[i])
}

pub open spec fn spans_view(frame: Seq<u8>, sps: Seq<Span>) -> Seq<Seq<u8>> {
    sps.map_values(|sp: Span| span_view(frame, sp))
}

pub struct PolicySpans {
    pub protected: Vec<Span>,
    pub safe: Vec<Span>,
    pub global_deny: Vec<Span>,
    pub global_allow_override: Vec<Span>,
    pub allow: Vec<Span>,
    pub deny: Vec<Span>,
}

pub open spec fn policy_spans_valid(frame: Seq<u8>, pol: PolicySpans) -> bool {
    spans_valid(frame, pol.protected@)
        && spans_valid(frame, pol.safe@)
        && spans_valid(frame, pol.global_deny@)
        && spans_valid(frame, pol.global_allow_override@)
        && spans_valid(frame, pol.allow@)
        && spans_valid(frame, pol.deny@)
}

pub open spec fn policy_spans_view(frame: Seq<u8>, pol: PolicySpans) -> PolicySpec {
    PolicySpec {
        protected: spans_view(frame, pol.protected@),
        safe: spans_view(frame, pol.safe@),
        global_deny: spans_view(frame, pol.global_deny@),
        global_allow_override: spans_view(frame, pol.global_allow_override@),
        allow: spans_view(frame, pol.allow@),
        deny: spans_view(frame, pol.deny@),
    }
}

pub fn has_wildcard_byte_exec(p: &[u8]) -> (res: bool)
    ensures
        res == has_wildcard_byte(p@),
{
    let n = p.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == p@.len(),
            forall|k: int| 0 <= k < i as int ==> !is_wildcard_byte(p@[k]),
        decreases n - i,
    {
        let b = p[i];
        if b == b'*' || b == b'?' || b == b'[' || b == b']' {
            return true;
        }
        i = i + 1;
    }
    false
}

pub fn is_valid_safe_entry_exec(e: &[u8]) -> (ok: bool)
    ensures
        ok == is_valid_safe_entry(e@),
{
    let n = e.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == e@.len(),
            forall|k: int| 0 <= k < i as int ==>
                (0x20u8 <= e@[k] && e@[k] <= 0x7Eu8 && !(0x41u8 <= e@[k] && e@[k] <= 0x5Au8)),
        decreases n - i,
    {
        let b = e[i];
        if b < 0x20u8 || b > 0x7Eu8 || (0x41u8 <= b && b <= 0x5Au8) {
            return false;
        }
        i = i + 1;
    }
    true
}

pub open spec fn join_slash_len(stack: Seq<Seq<u8>>) -> nat
    decreases stack.len(),
{
    if stack.len() == 0 {
        0
    } else if stack.len() == 1 {
        stack[0].len()
    } else {
        stack[0].len() + 1 + join_slash_len(stack.skip(1))
    }
}

proof fn lemma_join_slash_push(stack: Seq<Seq<u8>>, seg: Seq<u8>)
    ensures
        join_slash(stack.push(seg)) =~= if stack.len() == 0 { seg } else { join_slash(stack) + seq![b'/'] + seg },
    decreases stack.len(),
{
    let s2 = stack.push(seg);
    if stack.len() == 0 {
        assert(s2 =~= seq![seg]);
        assert(join_slash(s2) =~= seg);
    } else if stack.len() == 1 {
        assert(s2.len() == 2);
        assert(s2[0] == stack[0]);
        assert(s2.skip(1) =~= seq![seg]);
        assert(join_slash(seq![seg]) =~= seg);
        assert(join_slash(s2) =~= s2[0] + seq![b'/'] + join_slash(s2.skip(1)));
    } else {
        assert(s2[0] == stack[0]);
        assert(s2.skip(1) =~= stack.skip(1).push(seg));
        lemma_join_slash_push(stack.skip(1), seg);
        assert(join_slash(s2) =~= s2[0] + seq![b'/'] + join_slash(s2.skip(1)));
    }
}

proof fn lemma_join_slash_utf8(stack: Seq<Seq<u8>>)
    requires
        forall|i: int| 0 <= i < stack.len() ==> is_valid_utf8(stack[i]),
    ensures
        is_valid_utf8(join_slash(stack)),
    decreases stack.len(),
{
    if stack.len() == 0 {
        lemma_utf8_empty();
    } else if stack.len() == 1 {
    } else {
        lemma_join_slash_utf8(stack.skip(1));
        lemma_utf8_slash();
        lemma_utf8_concat(stack[0], seq![b'/']);
        lemma_utf8_concat(stack[0] + seq![b'/'], join_slash(stack.skip(1)));
    }
}

pub open spec fn stack_sum_with_slashes(stack: Seq<Seq<u8>>) -> nat
    decreases stack.len(),
{
    if stack.len() == 0 {
        0
    } else {
        stack.last().len() + 1 + stack_sum_with_slashes(stack.drop_last())
    }
}

proof fn lemma_join_len_le_sum(stack: Seq<Seq<u8>>)
    ensures
        (seq![b'/'] + join_slash(stack)).len() <= if stack.len() == 0 { 1 } else { stack_sum_with_slashes(stack) },
    decreases stack.len(),
{
    if stack.len() == 0 {
    } else if stack.len() == 1 {
        assert(stack.drop_last() =~= Seq::empty());
    } else {
        let prefix = stack.drop_last();
        let last = stack.last();
        assert(stack =~= prefix.push(last));
        lemma_join_slash_push(prefix, last);
        lemma_join_len_le_sum(prefix);
    }
}

pub open spec fn span_stack_view(p: Seq<u8>, st: Seq<Span>) -> Seq<Seq<u8>> {
    st.map_values(|sp: Span| span_view(p, sp))
}

pub fn canonicalize_exec(p: &[u8]) -> (res: Option<Vec<u8>>)
    requires
        p@.len() > 0,
        p@[0] == b'/',
        is_valid_utf8(p@),
    ensures
        match (res, canonicalize_spec(p@)) {
            (Some(v), Some(sv)) =>
                v@ == sv && is_valid_utf8(v@) && 1 <= v@.len() <= p@.len(),
            (None, None) => true,
            _ => false,
        },
{
    let n = p.len();
    let mut stack: Vec<Span> = Vec::new();
    let mut i: usize = 0;

    // First segment starts at i = 0; p[0] == '/' so next_slash(p, 0) == 0 -> empty segment skipped, i becomes 1.
    proof {
        assert(next_slash(p@, 0) == 0);
        assert(split_slashes(p@) =~= seq![p@.subrange(0, 0)] + split_slashes_from(p@, 1));
        assert(split_slashes(p@).skip(1) =~= split_slashes_from(p@, 1));
        assert(p@.subrange(0, 0).len() == 0);
        assert(stack_process_segs(split_slashes(p@), Seq::empty())
            == stack_process_segs(split_slashes_from(p@, 1), Seq::empty()));
        assert(utf8_decode_step(p@, 0) == Some((b'/' as u32, 1)));
        assert(is_valid_utf8_from(p@, 1));
        assert(span_stack_view(p@, stack@) =~= Seq::empty());
    }
    i = 1;

    let mut done: bool = false;
    while !done
        invariant
            1 <= i <= n,
            n == p@.len(),
            is_valid_utf8_from(p@, i as int),
            spans_valid(p@, stack@),
            forall|k: int| 0 <= k < stack@.len() ==> is_valid_utf8(span_view(p@, stack@[k])),
            !done ==> stack_sum_with_slashes(span_stack_view(p@, stack@)) <= i - 1,
            done ==> stack_sum_with_slashes(span_stack_view(p@, stack@)) <= n,
            !done ==> stack_process_segs(split_slashes(p@), Seq::empty())
                == stack_process_segs(split_slashes_from(p@, i as int), span_stack_view(p@, stack@)),
            done ==> stack_process_segs(split_slashes(p@), Seq::empty())
                == Some(span_stack_view(p@, stack@)),
        decreases (if done { 0int } else { (n - i) as int + 1 }),
    {
        let mut j: usize = i;
        while j < n && p[j] != b'/'
            invariant
                i <= j <= n,
                n == p@.len(),
                forall|m: int| i as int <= m < j as int ==> p@[m] != b'/',
                next_slash(p@, i as int) == next_slash(p@, j as int),
            decreases n - j,
        {
            j = j + 1;
        }
        proof {
            assert(next_slash(p@, j as int) == j as int);
            assert(next_slash(p@, i as int) == j as int);
        }

        let seg_len = j - i;
        let seg_sp = Span { start: i, len: seg_len };
        let ghost seg_seq = span_view(p@, seg_sp);
        let ghost old_stack_view = span_stack_view(p@, stack@);
        let ghost segs_now = split_slashes_from(p@, i as int);

        proof {
            assert(seg_seq =~= p@.subrange(i as int, j as int));
            assert(segs_now.len() >= 1);
            assert(segs_now[0] =~= seg_seq);
            if j < n {
                assert(segs_now.skip(1) =~= split_slashes_from(p@, (j + 1) as int));
                lemma_utf8_split_at_slash(p@, i as int, j as int);
            } else {
                assert(segs_now.skip(1) =~= Seq::empty());
                lemma_utf8_suffix_valid(p@, i as int);
            }
        }

        if seg_len == 0 || (seg_len == 1 && p[i] == b'.') {
            // skip
            proof {
                assert(seg_seq.len() == 0 || is_dot(seg_seq));
            }
        } else if seg_len == 2 && p[i] == b'.' && p[i + 1] == b'.' {
            proof {
                assert(is_dotdot(seg_seq));
            }
            if stack.len() == 0 {
                proof {
                    assert(old_stack_view.len() == 0);
                    assert(stack_process_segs(segs_now, old_stack_view) == None);
                }
                return None;
            } else {
                let _ = stack.pop();
                proof {
                    assert(span_stack_view(p@, stack@) =~= old_stack_view.drop_last());
                    assert(stack_sum_with_slashes(old_stack_view.drop_last()) <= stack_sum_with_slashes(old_stack_view));
                }
            }
        } else {
            proof {
                assert(seg_seq.len() > 0 && !is_dot(seg_seq) && !is_dotdot(seg_seq));
            }
            stack.push(seg_sp);
            proof {
                let new_view = span_stack_view(p@, stack@);
                assert(new_view =~= old_stack_view.push(seg_seq));
                assert(new_view.last() =~= seg_seq);
                assert(new_view.drop_last() =~= old_stack_view);
                assert(stack_sum_with_slashes(new_view) == seg_len + 1 + stack_sum_with_slashes(old_stack_view));
                assert(stack_sum_with_slashes(new_view) <= j);
            }
        }

        if j < n {
            i = j + 1;
        } else {
            done = true;
            proof {
                assert(stack_process_segs(Seq::empty(), span_stack_view(p@, stack@))
                    == Some(span_stack_view(p@, stack@)));
            }
        }
    }

    // Build c = "/" ++ JOIN(stack, "/")
    let ghost st_view = span_stack_view(p@, stack@);
    proof {
        lemma_join_slash_utf8(st_view);
        lemma_utf8_slash();
        lemma_utf8_concat(seq![b'/'], join_slash(st_view));
        lemma_join_len_le_sum(st_view);
    }

    let mut out: Vec<u8> = Vec::new();
    out.push(b'/');
    let slen = stack.len();
    let mut k: usize = 0;
    while k < slen
        invariant
            k <= slen,
            slen == stack@.len(),
            n == p@.len(),
            spans_valid(p@, stack@),
            st_view == span_stack_view(p@, stack@),
            out@ =~= seq![b'/'] + join_slash(st_view.subrange(0, k as int)),
        decreases slen - k,
    {
        let ghost prev_prefix = st_view.subrange(0, k as int);
        let ghost next_prefix = st_view.subrange(0, (k + 1) as int);
        let sp = stack[k];
        if k > 0 {
            out.push(b'/');
        }
        let mut idx: usize = 0;
        let ghost base_out = out@;
        while idx < sp.len
            invariant
                idx <= sp.len,
                sp.start as int + sp.len as int <= p@.len(),
                p@.len() == n,
                out@ =~= base_out + p@.subrange(sp.start as int, sp.start as int + idx as int),
            decreases sp.len - idx,
        {
            out.push(p[sp.start + idx]);
            idx = idx + 1;
        }
        proof {
            assert(next_prefix =~= prev_prefix.push(st_view[k as int]));
            assert(st_view[k as int] =~= p@.subrange(sp.start as int, sp.start as int + sp.len as int));
            lemma_join_slash_push(prev_prefix, st_view[k as int]);
            assert(out@ =~= seq![b'/'] + join_slash(next_prefix));
        }
        k = k + 1;
    }

    proof {
        assert(st_view.subrange(0, slen as int) =~= st_view);
        assert(out@ =~= seq![b'/'] + join_slash(st_view));
        assert(canonicalize_spec(p@) == Some(out@));
    }
    Some(out)
}

pub fn any_glob_spans_exec(
    frame: &[u8],
    globs: &Vec<Span>,
    k: &[u16],
    s_ghost: Ghost<Seq<u8>>,
) -> (res: bool)
    requires
        spans_valid(frame@, globs@),
        all_valid_utf8(spans_view(frame@, globs@)),
        k@ == key_spec(s_ghost@),
        k@.len() <= MAX_PATH_LEN,
    ensures
        res == any_glob_spec(spans_view(frame@, globs@), s_ghost@),
{
    let flen = frame.len();
    let n = globs.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == globs@.len(),
            flen == frame@.len(),
            spans_valid(frame@, globs@),
            all_valid_utf8(spans_view(frame@, globs@)),
            k@ == key_spec(s_ghost@),
            k@.len() <= MAX_PATH_LEN,
            forall|j: int| 0 <= j < i as int ==> !match_glob_spec(spans_view(frame@, globs@)[j], s_ghost@),
        decreases n - i,
    {
        let sp = globs[i];
        let g_slice = vstd::slice::slice_subrange(frame, sp.start, sp.start + sp.len);
        proof {
            assert(g_slice@ =~= spans_view(frame@, globs@)[i as int]);
        }
        if match_glob_key_exec(g_slice, k) {
            return true;
        }
        i = i + 1;
    }
    false
}

pub fn key_eq_ascii_exec(k: &[u16], ascii: &[u8]) -> (eq: bool)
    ensures
        eq == (k@ =~= ascii_units(ascii@)),
{
    let n = k.len();
    if n != ascii.len() {
        return false;
    }
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == k@.len(),
            n == ascii@.len(),
            forall|j: int| 0 <= j < i as int ==> k@[j] == ascii@[j] as u16,
        decreases n - i,
    {
        if k[i] != ascii[i] as u16 {
            return false;
        }
        i = i + 1;
    }
    true
}

pub fn is_safe_key_spans_exec(
    frame: &[u8],
    safe: &Vec<Span>,
    k: &[u16],
    s_ghost: Ghost<Seq<u8>>,
) -> (res: bool)
    requires
        spans_valid(frame@, safe@),
        k@ == key_spec(s_ghost@),
    ensures
        res == is_safe_key_spec(spans_view(frame@, safe@), s_ghost@),
{
    let flen = frame.len();
    let n = safe.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == safe@.len(),
            flen == frame@.len(),
            spans_valid(frame@, safe@),
            k@ == key_spec(s_ghost@),
            forall|j: int| 0 <= j < i as int ==> !(key_spec(s_ghost@) =~= ascii_units(spans_view(frame@, safe@)[j])),
        decreases n - i,
    {
        let sp = safe[i];
        let e_slice = vstd::slice::slice_subrange(frame, sp.start, sp.start + sp.len);
        proof {
            assert(e_slice@ =~= spans_view(frame@, safe@)[i as int]);
        }
        if key_eq_ascii_exec(k, e_slice) {
            return true;
        }
        i = i + 1;
    }
    false
}

pub fn prot_spans_exec(
    frame: &[u8],
    protected: &Vec<Span>,
    safe: &Vec<Span>,
    k: &[u16],
    s_ghost: Ghost<Seq<u8>>,
) -> (res: bool)
    requires
        spans_valid(frame@, protected@),
        spans_valid(frame@, safe@),
        all_valid_utf8(spans_view(frame@, protected@)),
        k@ == key_spec(s_ghost@),
        k@.len() <= MAX_PATH_LEN,
    ensures
        res == prot_spec(spans_view(frame@, protected@), spans_view(frame@, safe@), s_ghost@),
{
    if is_safe_key_spans_exec(frame, safe, k, s_ghost) {
        false
    } else {
        any_glob_spans_exec(frame, protected, k, s_ghost)
    }
}

/// Independent predicate for `I1` and `I2` (uses ONLY Section 5 primitives, never `spec_l3`).
pub open spec fn path_passes_prechecks(p: Seq<u8>) -> bool {
    p.len() > 0 && p[0] == b'/' && is_valid_utf8(p) && !has_wildcard_byte(p) && canonicalize_spec(p).is_some()
}

/// Independent predicate: steps 1-6 pass (prechecks, canonicalization, and not protected).
pub open spec fn path_passes_steps_1_to_6(p: Seq<u8>, pol: PolicySpec) -> bool {
    path_passes_prechecks(p) && {
        let c = canonicalize_spec(p).unwrap();
        !prot_spec(pol.protected, pol.safe, c) && !prot_spec(pol.protected, pol.safe, p)
    }
}

/// Independent allow-characterization predicate over `PolicySpec` primitives for `I2` (D5).
pub open spec fn eval_allows_prim(p: Seq<u8>, pol: PolicySpec) -> bool {
    path_passes_steps_1_to_6(p, pol) && {
        let c = canonicalize_spec(p).unwrap();
        !any_glob_spec(pol.deny, c)
            && !(any_glob_spec(pol.global_deny, c) && !any_glob_spec(pol.global_allow_override, c))
            && (pol.allow.len() == 0 || any_glob_spec(pol.allow, c))
    }
}

pub fn eval_path_policy_exec(
    frame: &[u8],
    path_sp: Span,
    pol: &PolicySpans,
) -> (res: (u8, Vec<u8>))
    requires
        span_valid(frame@, path_sp),
        policy_spans_valid(frame@, *pol),
        op01_within_caps_spec(span_view(frame@, path_sp), policy_spans_view(frame@, *pol)),
        is_valid_policy_spec(policy_spans_view(frame@, *pol)),
    ensures
        // L2 bound
        res.1@.len() <= MAX_PATH_LEN,
        // L4-independent I1 (protected dominance)
        (path_passes_prechecks(span_view(frame@, path_sp))
            && (prot_spec(policy_spans_view(frame@, *pol).protected, policy_spans_view(frame@, *pol).safe, canonicalize_spec(span_view(frame@, path_sp)).unwrap())
                || prot_spec(policy_spans_view(frame@, *pol).protected, policy_spans_view(frame@, *pol).safe, span_view(frame@, path_sp))))
            ==> res.0 != VERDICT_ALLOW,
        // L4-independent I2 characterization of ALLOW
        (res.0 == VERDICT_ALLOW) <==> eval_allows_prim(span_view(frame@, path_sp), policy_spans_view(frame@, *pol)),
        // L4-independent I2 (D5 explicit server-deny priority)
        (path_passes_steps_1_to_6(span_view(frame@, path_sp), policy_spans_view(frame@, *pol))
            && any_glob_spec(policy_spans_view(frame@, *pol).deny, canonicalize_spec(span_view(frame@, path_sp)).unwrap()))
            ==> (res.0 == if policy_spans_view(frame@, *pol).allow.len() > 0 { VERDICT_DENY_RULE } else { VERDICT_DENY_DENYLIST }),
        // L3 exact equivalence (separable — removed in L4 independence check)
        (res.0, res.1@) == crate::spec_l3::spec_eval(span_view(frame@, path_sp), policy_spans_view(frame@, *pol)),
{
    let _flen = frame.len();
    let p = vstd::slice::slice_subrange(frame, path_sp.start, path_sp.start + path_sp.len);
    let ghost p_seq = p@;
    let ghost pol_spec = policy_spans_view(frame@, *pol);

    // Step 1: relative
    if p.len() == 0 || p[0] != b'/' {
        return (VERDICT_REFUSED_RELATIVE, Vec::new());
    }
    // Step 2: valid UTF-8
    if !is_valid_utf8_exec(p) {
        return (VERDICT_REFUSED_INVALID_UTF8, Vec::new());
    }
    // Step 3: wildcard byte
    if has_wildcard_byte_exec(p) {
        return (VERDICT_REFUSED_WILDCARD, Vec::new());
    }
    // Steps 4-5: canonicalize
    let c = match canonicalize_exec(p) {
        None => {
            return (VERDICT_REFUSED_ESCAPES_ROOT, Vec::new());
        }
        Some(v) => v,
    };

    let kp = key_exec(p);
    let kc = key_exec(&c);

    // Step 6: protected check on both c and p
    if prot_spans_exec(frame, &pol.protected, &pol.safe, &kc, Ghost(c@))
        || prot_spans_exec(frame, &pol.protected, &pol.safe, &kp, Ghost(p_seq))
    {
        return (VERDICT_DENY_PROTECTED, c);
    }

    // Steps 7-9 (D5): explicit server deny -> globalDeny (unless override) -> allowlist -> allow
    if any_glob_spans_exec(frame, &pol.deny, &kc, Ghost(c@)) {
        if pol.allow.len() > 0 {
            return (VERDICT_DENY_RULE, c);
        }
        return (VERDICT_DENY_DENYLIST, c);
    }

    if any_glob_spans_exec(frame, &pol.global_deny, &kc, Ghost(c@))
        && !any_glob_spans_exec(frame, &pol.global_allow_override, &kc, Ghost(c@))
    {
        return (VERDICT_DENY_DENYLIST, c);
    }

    if pol.allow.len() > 0 && !any_glob_spans_exec(frame, &pol.allow, &kc, Ghost(c@)) {
        return (VERDICT_DENY_NOT_ALLOWLISTED, c);
    }

    (VERDICT_ALLOW, c)
}

} // verus!
