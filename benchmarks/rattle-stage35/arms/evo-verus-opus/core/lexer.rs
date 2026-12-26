// Executable lexer (section 6.1). `Lx` is the loop state of the prose; `step_x` is one loop iteration.
use vstd::prelude::*;
use crate::defs::*;
use crate::glob::vv;

verus! {

pub open spec fn vvv(v: Seq<Vec<Vec<u8>>>) -> Seq<Seq<Seq<u8>>> {
    Seq::new(v.len(), |i: int| vv(v[i]@))
}

pub enum Lexed {
    Segments(Vec<Vec<Vec<u8>>>),
    Error(u8, u8),
}

impl Lexed {
    pub open spec fn view(&self) -> LexResult {
        match self {
            Lexed::Segments(s) => LexResult::Lexed(vvv(s@)),
            Lexed::Error(e, d) => LexResult::Error(*e, *d),
        }
    }
}

struct Lx {
    i: usize,
    segs: Vec<Vec<Vec<u8>>>,
    seg: Vec<Vec<u8>>,
    tok: Vec<u8>,
    in_tok: bool,
    quoted: bool,
    q: Option<u8>,
    expand: bool,
}

impl Lx {
    spec fn view(&self) -> LexState {
        LexState {
            i: self.i as int,
            segs: vvv(self.segs@),
            seg: vv(self.seg@),
            tok: self.tok@,
            in_tok: self.in_tok,
            quoted: self.quoted,
            q: self.q,
            expand: self.expand,
        }
    }
}

fn is_digit(b: u8) -> (r: bool)
    ensures r == digit(b),
{
    0x30 <= b && b <= 0x39
}

fn all_digits_x(s: &Vec<u8>) -> (r: bool)
    ensures r == all_digits(s@),
{
    let mut i: usize = 0;
    let mut ok = true;
    while i < s.len()
        invariant
            i <= s@.len(),
            ok == all_digits(s@.take(i as int)),
        decreases s@.len() - i,
    {
        assert(s@.take(i + 1).drop_last() =~= s@.take(i as int));
        ok = is_digit(s[i]) && ok;
        i = i + 1;
    }
    assert(s@.take(i as int) =~= s@);
    ok
}

fn bound_x(c: &Vec<u8>, j: usize) -> (r: bool)
    requires j <= c@.len(),
    ensures r == bound(c@, j as int),
{
    j == c.len() || c[j] == 0x20 || c[j] == 0x09 || c[j] == 0x7C
}

fn is_dev_null(c: &Vec<u8>, i: usize) -> (r: bool)
    requires i + 9 <= c@.len(),
    ensures r == (c@.subrange(i as int, i + 9) =~= dev_null()),
{
    let n = c.len();
    assert(i + 9 <= n);
    let r = c[i] == 0x2F && c[i + 1] == 0x64 && c[i + 2] == 0x65 && c[i + 3] == 0x76 && c[i + 4] == 0x2F
        && c[i + 5] == 0x6E && c[i + 6] == 0x75 && c[i + 7] == 0x6C && c[i + 8] == 0x6C;
    proof {
        let t = c@.subrange(i as int, i + 9);
        let d = dev_null();
        assert(forall|j: int| 0 <= j < 9 ==> t[j] == c@[i + j]);
        if t =~= d {
            assert(t[0] == d[0] && t[1] == d[1] && t[2] == d[2] && t[3] == d[3] && t[4] == d[4]
                && t[5] == d[5] && t[6] == d[6] && t[7] == d[7] && t[8] == d[8]);
        }
    }
    r
}

fn redir_x(c: &Vec<u8>, s: usize, allow_fd: bool) -> (r: Option<usize>)
    requires
        s < c@.len(),
    ensures
        match r {
            None => redir(c@, s as int, allow_fd) is None,
            Some(j) => redir(c@, s as int, allow_fd) == Some(j as int) && s < j <= c@.len(),
        },
{
    let n = c.len();
    let mut i = s + 1;
    if i < n && c[i] == 0x26 {
        if !allow_fd {
            return None;
        }
        let mut j = i + 1;
        while j < n && is_digit(c[j])
            invariant
                i + 1 <= j <= n,
                n == c@.len(),
                skip_digits(c@, j as int) == skip_digits(c@, i + 1),
            decreases n - j,
        {
            j = j + 1;
        }
        return if j > i + 1 && bound_x(c, j) { Some(j) } else { None };
    }
    if i < n && c[i] == 0x3E {
        i = i + 1;
    }
    let ghost i2 = i as int;
    while i < n && (c[i] == 0x20 || c[i] == 0x09)
        invariant
            s < i2 <= i <= n,
            n == c@.len(),
            skip_blanks(c@, i as int) == skip_blanks(c@, i2),
        decreases n - i,
    {
        i = i + 1;
    }
    if n - i < 9 || !is_dev_null(c, i) {
        return None;
    }
    if bound_x(c, i + 9) { Some(i + 9) } else { None }
}

fn end_tok_x(st: &mut Lx)
    ensures final(st).view() == end_tok(old(st).view()),
{
    let ghost before = *st;
    let mut tok = Vec::new();
    std::mem::swap(&mut tok, &mut st.tok);
    if st.in_tok {
        st.seg.push(tok);
        assert(vv(st.seg@) =~= vv(before.seg@).push(tok@));
    }
    st.in_tok = false;
    st.quoted = false;
    assert(st.tok@ =~= Seq::<u8>::empty());
}

fn put_x(st: &mut Lx, b: u8, w: usize)
    requires old(st).i + w <= usize::MAX,
    ensures final(st).view() == put(old(st).view(), b, w as int),
{
    st.tok.push(b);
    st.in_tok = true;
    st.i = st.i + w;
}

/// Outcome of one iteration: None is "go on".
spec fn step_matches(c: Seq<u8>, before: Lx, after: Lx, r: Option<(u8, u8)>) -> bool {
    match lex_step(c, before.view()) {
        LexStep::Fail(e, d) => r == Some((e, d)),
        LexStep::Go(next) => r is None && after.view() == next && before.i < after.i <= c.len(),
    }
}

fn step_quoted_x(c: &Vec<u8>, st: &mut Lx, q: u8) -> (r: Option<(u8, u8)>)
    requires
        old(st).i < c@.len(),
        old(st).q == Some(q),
        !forbidden(c@[old(st).i as int]),
    ensures
        step_matches(c@, *old(st), *final(st), r),
{
    let n = c.len();
    assert(st.i < n);
    let i = st.i;
    let b = c[i];
    if q == 0x22 && b == 0x5C && i + 1 < n {
        if c[i + 1] == 0x22 {
            return Some((0x01, 0));
        }
        if c[i + 1] == 0x5C {
            put_x(st, b, 2);
            return None;
        }
    }
    if b == q {
        st.q = None;
        st.i = i + 1;
        return None;
    }
    if q == 0x22 && (b == 0x24 || b == 0x60) {
        return Some((0x02, b));
    }
    put_x(st, b, 1);
    None
}

fn is_forbidden(b: u8) -> (r: bool)
    ensures r == forbidden(b),
{
    b <= 0x08 || (0x0B <= b && b <= 0x0C) || (0x0E <= b && b <= 0x1F) || b == 0x7F
}

fn is_control(b: u8) -> (r: bool)
    ensures r == control(b),
{
    b == 0x3C || b == 0x28 || b == 0x29 || b == 0x7B || b == 0x7D || b == 0x60 || b == 0x24
        || b == 0x5C || b == 0x0A || b == 0x0D
}

fn step_plain_x(c: &Vec<u8>, st: &mut Lx) -> (r: Option<(u8, u8)>)
    requires
        old(st).i < c@.len(),
        old(st).q is None,
        !forbidden(c@[old(st).i as int]),
        old(st).in_tok ==> old(st).i > 0,
    ensures
        step_matches(c@, *old(st), *final(st), r),
{
    let n = c.len();
    assert(st.i < n);
    let i = st.i;
    let b = c[i];
    if b == 0x27 || b == 0x22 {
        st.q = Some(b);
        st.in_tok = true;
        st.quoted = true;
        st.i = i + 1;
        return None;
    }
    if b == 0x20 || b == 0x09 {
        end_tok_x(st);
        st.i = i + 1;
        return None;
    }
    if b == 0x26 {
        if i + 1 < n && c[i + 1] == 0x3E {
            if let Some(j) = redir_x(c, i + 1, false) {
                end_tok_x(st);
                st.i = j;
                return None;
            }
        }
        return Some((0x03, 0));
    }
    if b == 0x3B {
        return Some((0x04, 0));
    }
    if b == 0x7C {
        end_tok_x(st);
        if st.seg.len() == 0 {
            return Some((0x05, 0));
        }
        let ghost mid = *st;
        let mut seg = Vec::new();
        std::mem::swap(&mut seg, &mut st.seg);
        st.segs.push(seg);
        st.i = i + 1;
        assert(vvv(st.segs@) =~= vvv(mid.segs@).push(vv(seg@)));
        assert(vv(st.seg@) =~= Seq::<Seq<u8>>::empty());
        return None;
    }
    if b == 0x3E {
        if st.quoted || !all_digits_x(&st.tok) {
            return Some((0x06, 0));
        }
        if let Some(j) = redir_x(c, i, true) {
            st.tok = Vec::new();
            st.in_tok = false;
            st.i = j;
            assert(st.tok@ =~= Seq::<u8>::empty());
            return None;
        }
        return Some((0x06, 0));
    }
    if b == 0x23 {
        if !st.in_tok {
            return Some((0x07, 0));
        }
        put_x(st, b, 1);
        return None;
    }
    if is_control(b) {
        return Some((0x08, b));
    }
    if b == 0x2A || b == 0x3F || b == 0x5B || (b == 0x7E && (!st.in_tok || c[i - 1] == 0x3D)) {
        st.expand = true;
    }
    put_x(st, b, 1);
    None
}

/// LEX(c)
pub fn lex_x(c: &Vec<u8>) -> (r: Lexed)
    ensures r.view() == lex(c@),
{
    let mut st = Lx {
        i: 0,
        segs: Vec::new(),
        seg: Vec::new(),
        tok: Vec::new(),
        in_tok: false,
        quoted: false,
        q: None,
        expand: false,
    };
    proof {
        assert(vvv(st.segs@) =~= Seq::<Seq<Seq<u8>>>::empty());
        assert(vv(st.seg@) =~= Seq::<Seq<u8>>::empty());
        assert(st.tok@ =~= Seq::<u8>::empty());
    }
    while st.i < c.len()
        invariant
            st.i <= c@.len(),
            st.in_tok ==> st.i > 0,
            lex(c@) == lex_run(c@, st.view()),
        decreases c@.len() - st.i,
    {
        let b = c[st.i];
        if is_forbidden(b) {
            return Lexed::Error(0x0C, b);
        }
        let r = match st.q {
            Some(q) => step_quoted_x(c, &mut st, q),
            None => step_plain_x(c, &mut st),
        };
        if let Some((e, d)) = r {
            return Lexed::Error(e, d);
        }
    }
    if st.q.is_some() {
        return Lexed::Error(0x09, 0);
    }
    end_tok_x(&mut st);
    if st.seg.len() == 0 && st.segs.len() > 0 {
        return Lexed::Error(0x0A, 0);
    }
    if st.expand {
        return Lexed::Error(0x0B, 0);
    }
    let Lx { mut segs, seg, .. } = st;
    let ghost before = segs@;
    if seg.len() > 0 {
        segs.push(seg);
        assert(vvv(segs@) =~= vvv(before).push(vv(seg@)));
    }
    Lexed::Segments(segs)
}

/// LIMITS(segs)
pub fn within_caps_x(segs: &Vec<Vec<Vec<u8>>>) -> (r: bool)
    ensures r == lex_within_caps(vvv(segs@)),
{
    if segs.len() > 64 {
        return false;
    }
    let mut n: usize = 0;
    let mut i: usize = 0;
    let mut ok = true;
    while i < segs.len()
        invariant
            i <= segs@.len(),
            n <= 512,
            ok ==> n == token_count(vvv(segs@).take(i as int)),
            !ok ==> token_count(vvv(segs@).take(i as int)) > 512,
        decreases segs@.len() - i,
    {
        let ghost all = vvv(segs@);
        assert(all.take(i + 1).drop_last() =~= all.take(i as int));
        assert(all.take(i + 1).last() == vv(segs@[i as int]@));
        if ok {
            let m = segs[i].len();
            if m > 512 - n { ok = false; } else { n = n + m; }
        }
        i = i + 1;
    }
    assert(vvv(segs@).take(i as int) =~= vvv(segs@));
    ok
}

} // verus!
