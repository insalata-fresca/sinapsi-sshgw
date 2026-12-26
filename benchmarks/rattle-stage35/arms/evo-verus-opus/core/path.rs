// Executable path policy (section 5).
use vstd::prelude::*;
use crate::defs::*;
use crate::glob::*;
use crate::invariants::*;
use crate::text::*;
use crate::model::eval; // [L3]

verus! {

pub struct Rules {
    pub protected: Vec<Vec<u8>>,
    pub safe: Vec<Vec<u8>>,
    pub global_deny: Vec<Vec<u8>>,
    pub global_allow_override: Vec<Vec<u8>>,
    pub allow: Vec<Vec<u8>>,
    pub deny: Vec<Vec<u8>>,
}

impl Rules {
    pub open spec fn view(&self) -> Policy {
        Policy {
            protected: vv(self.protected@),
            safe: vv(self.safe@),
            global_deny: vv(self.global_deny@),
            global_allow_override: vv(self.global_allow_override@),
            allow: vv(self.allow@),
            deny: vv(self.deny@),
        }
    }
}

fn wildcard_x(b: u8) -> (r: bool)
    ensures r == wildcard(b),
{
    b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D
}

fn has_wildcard_x(p: &Vec<u8>) -> (r: bool)
    ensures r == has_wildcard(p@),
{
    let mut i: usize = 0;
    let mut found = false;
    while i < p.len()
        invariant
            i <= p@.len(),
            found == has_wildcard(p@.take(i as int)),
        decreases p@.len() - i,
    {
        assert(p@.take(i + 1).drop_last() =~= p@.take(i as int));
        found = wildcard_x(p[i]) || found;
        i = i + 1;
    }
    assert(p@.take(i as int) =~= p@);
    found
}

/// Step 4 for one segment; false is "escapes root".
fn walk_segment(stack: &mut Vec<Vec<u8>>, seg: Vec<u8>) -> (r: bool)
    ensures
        match walk_step(Some(vv(old(stack)@)), seg@) {
            None => !r,
            Some(st) => r && vv(final(stack)@) == st,
        },
{
    let ghost before = stack@;
    if seg.len() == 0 {
        return true;
    }
    if seg.len() == 1 && seg[0] == 0x2E {
        assert(seg@ =~= seq![0x2Eu8]);
        return true;
    }
    if seg.len() == 2 && seg[0] == 0x2E && seg[1] == 0x2E {
        assert(seg@ =~= seq![0x2Eu8, 0x2Eu8]);
        if stack.len() == 0 {
            return false;
        }
        stack.pop();
        assert(vv(stack@) =~= vv(before).drop_last());
        return true;
    }
    proof {
        if seg@ =~= seq![0x2Eu8] { assert(seg@[0] == 0x2E); }
        if seg@ =~= seq![0x2Eu8, 0x2Eu8] { assert(seg@[0] == 0x2E && seg@[1] == 0x2E); }
    }
    stack.push(seg);
    assert(vv(stack@) =~= vv(before).push(seg@));
    true
}

fn append(out: &mut Vec<u8>, s: &Vec<u8>)
    ensures final(out)@ == old(out)@ + s@,
{
    let ghost before = out@;
    let mut i: usize = 0;
    assert(before + s@.take(0) =~= before);
    while i < s.len()
        invariant
            i <= s@.len(),
            out@ == before + s@.take(i as int),
        decreases s@.len() - i,
    {
        out.push(s[i]);
        i = i + 1;
        assert(out@ =~= before + s@.take(i as int));
    }
    assert(s@.take(i as int) =~= s@);
}

/// Steps 4 and 5.
fn canon_x(p: &Vec<u8>) -> (r: Option<Vec<u8>>)
    ensures
        match r {
            None => canon(p@) is None,
            Some(c) => canon(p@) == Some(c@),
        },
{
    let mut stack: Vec<Vec<u8>> = Vec::new();
    let mut seg: Vec<u8> = Vec::new();
    let mut inside = true;
    let mut i: usize = 0;
    proof {
        assert(p@.take(0).len() == 0);
        assert(split(p@.take(0)).drop_last() =~= Seq::<Seq<u8>>::empty());
        assert(vv(stack@) =~= Seq::<Seq<u8>>::empty());
        assert(seg@ =~= Seq::<u8>::empty());
    }
    while i < p.len()
        invariant
            i <= p@.len(),
            split(p@.take(i as int)).len() >= 1,
            split(p@.take(i as int)).last() == seg@,
            walk(split(p@.take(i as int)).drop_last()) == (if inside { Some(vv(stack@)) } else { None }),
        decreases p@.len() - i,
    {
        let b = p[i];
        let ghost before = split(p@.take(i as int));
        assert(p@.take(i + 1).drop_last() =~= p@.take(i as int));
        if b == 0x2F {
            assert(before.push(Seq::<u8>::empty()).drop_last() =~= before);
            if inside {
                inside = walk_segment(&mut stack, seg);
            }
            seg = Vec::new();
            assert(seg@ =~= Seq::<u8>::empty());
        } else {
            seg.push(b);
            assert(split(p@.take(i + 1)).drop_last() =~= before.drop_last());
        }
        i = i + 1;
    }
    assert(p@.take(i as int) =~= p@);
    if inside {
        inside = walk_segment(&mut stack, seg);
    }
    if !inside {
        return None;
    }
    let ghost st = vv(stack@);
    let mut out: Vec<u8> = Vec::new();
    out.push(0x2F);
    let mut n: usize = 0;
    assert(out@ =~= seq![0x2Fu8] + join(st.take(0)));
    while n < stack.len()
        invariant
            n <= stack@.len(),
            st == vv(stack@),
            out@ == seq![0x2Fu8] + join(st.take(n as int)),
        decreases stack@.len() - n,
    {
        let ghost done = st.take(n as int);
        assert(st.take(n + 1).drop_last() =~= done);
        assert(st.take(n + 1).last() == stack@[n as int]@);
        if n > 0 {
            out.push(0x2F);
        }
        append(&mut out, &stack[n]);
        n = n + 1;
        assert(out@ =~= seq![0x2Fu8] + join(st.take(n as int)));
    }
    assert(st.take(n as int) =~= st);
    Some(out)
}

proof fn widen_index(e: Seq<u8>)
    ensures
        widen(e).len() == e.len(),
        forall|i: int| 0 <= i < e.len() ==> #[trigger] widen(e)[i] == e[i],
    decreases e.len(),
{
    if e.len() > 0 {
        widen_index(e.drop_last());
        assert forall|i: int| 0 <= i < e.len() implies #[trigger] widen(e)[i] == e[i] by {
            if i < e.len() - 1 { assert(widen(e.drop_last())[i] == e.drop_last()[i]); }
        }
    }
}

fn equals_entry(k: &Vec<u16>, e: &Vec<u8>) -> (r: bool)
    ensures r == (k@ =~= widen(e@)),
{
    proof { widen_index(e@); }
    if k.len() != e.len() {
        return false;
    }
    let mut i: usize = 0;
    while i < k.len()
        invariant
            i <= k@.len(),
            k@.len() == e@.len(),
            widen(e@).len() == e@.len(),
            forall|j: int| 0 <= j < e@.len() ==> #[trigger] widen(e@)[j] == e@[j],
            forall|j: int| 0 <= j < i ==> #[trigger] k@[j] == widen(e@)[j],
        decreases k@.len() - i,
    {
        if k[i] != e[i] as u16 {
            assert(k@[i as int] != widen(e@)[i as int]);
            return false;
        }
        assert(k@[i as int] == widen(e@)[i as int]);
        i = i + 1;
    }
    true
}

fn is_safe_x(safe: &Vec<Vec<u8>>, k: &Vec<u16>) -> (r: bool)
    ensures r == is_safe(vv(safe@), k@),
{
    let mut i: usize = 0;
    let mut found = false;
    while i < safe.len()
        invariant
            i <= safe@.len(),
            found == is_safe(vv(safe@).take(i as int), k@),
        decreases safe@.len() - i,
    {
        assert(vv(safe@).take(i + 1).drop_last() =~= vv(safe@).take(i as int));
        found = equals_entry(k, &safe[i]) || found;
        i = i + 1;
    }
    assert(vv(safe@).take(i as int) =~= vv(safe@));
    found
}

/// PROT(s), with `k` = KEY(s).
fn prot_x(pol: &Rules, k: &Vec<u16>, s: Ghost<Seq<u8>>) -> (r: bool)
    requires k@ == key(s@),
    ensures r == prot(pol.view(), s@),
{
    !is_safe_x(&pol.safe, k) && any_match(&pol.protected, k, s)
}

/// EVAL: verdict byte and canonical path.
pub fn eval_x(p: &Vec<u8>, pol: &Rules) -> (r: (u8, Vec<u8>))
    ensures
        (r.0, r.1@) == eval(p@, pol.view()), // [L3]
        r.0 == 0 ==> !protected_path(p@, pol.view()),
        r.0 == 0 <==> no_rule_blocks(p@, pol.view()),
        server_denies(p@, pol.view()) ==> r.0 == server_verdict(pol.view()),
{
    let none: Vec<u8> = Vec::new();
    assert(none@ =~= Seq::<u8>::empty());
    if p.len() == 0 || p[0] != 0x2F {
        return (0x01, none);
    }
    if !is_valid_utf8(p) {
        return (0x02, none);
    }
    if has_wildcard_x(p) {
        return (0x03, none);
    }
    let c = match canon_x(p) {
        None => return (0x04, none),
        Some(c) => c,
    };
    let kc = key_of(&c);
    let kp = key_of(p);
    let v = if prot_x(pol, &kc, Ghost(c@)) || prot_x(pol, &kp, Ghost(p@)) {
        0x05
    } else if any_match(&pol.deny, &kc, Ghost(c@)) {
        if pol.allow.len() > 0 { 0x07 } else { 0x08 }
    } else if any_match(&pol.global_deny, &kc, Ghost(c@)) && !any_match(&pol.global_allow_override, &kc, Ghost(c@)) {
        0x08
    } else if pol.allow.len() > 0 && !any_match(&pol.allow, &kc, Ghost(c@)) {
        0x06
    } else {
        0x00
    };
    (v, c)
}

} // verus!
