use vstd::prelude::*;
verus! {

spec fn s_n(a: Seq<u8>) -> usize { a.len() as usize }
fn n(a: &Vec<u8>) -> (r:usize) ensures r == s_n(a@), r == a@.len() { a.len() }

spec fn s_b(a: Seq<u8>, i: usize) -> u8 {
    if i < a.len() { a[i as int] } else { 0 }
}
fn b(a: &Vec<u8>, i: usize) -> (r:u8) ensures r == s_b(a@,i) {
    if i < a.len() { a[i] } else { 0 }
}

spec fn s_put(a: Seq<u8>, x: u8) -> Seq<u8> { a.push(x) }
fn put(mut a: Vec<u8>, x:u8) -> (r:Vec<u8>) ensures r@ == s_put(a@,x) {
    a.push(x);
    a
}

spec fn s_empty() -> Seq<u8> { Seq::empty() }
fn empty() -> (r:Vec<u8>) ensures r@ == s_empty() { Vec::new() }


spec fn s_nu(a: Seq<usize>) -> usize { a.len() as usize }
fn nu(a: &Vec<usize>) -> (r:usize) ensures r == s_nu(a@), r == a@.len() { a.len() }

spec fn s_u(a: Seq<usize>, i: usize) -> usize {
    if i < a.len() { a[i as int] } else { 0 }
}
fn u(a: &Vec<usize>, i: usize) -> (r:usize) ensures r == s_u(a@,i) {
    if i < a.len() { a[i] } else { 0 }
}

spec fn s_pushu(a: Seq<usize>, x: usize) -> Seq<usize> { a.push(x) }
fn pushu(mut a: Vec<usize>, x:usize) -> (r:Vec<usize>) ensures r@ == s_pushu(a@,x) {
    a.push(x);
    a
}

spec fn s_units() -> Seq<usize> { Seq::empty() }
fn units() -> (r:Vec<usize>) ensures r@ == s_units() { Vec::new() }

spec fn s_setb(a: Seq<u8>, i: usize, x: u8) -> Seq<u8> {
    if i < a.len() { a.update(i as int,x) } else { a }
}
fn setb(mut a: Vec<u8>, i: usize, x: u8) -> (r:Vec<u8>) ensures r@ == s_setb(a@,i,x) {
    if i < a.len() { a.set(i,x); }
    a
}

spec fn s_cut(a: Seq<u8>, i: usize) -> Seq<u8> {
    if i < a.len() { a.subrange(0,i as int) } else { a }
}
fn cut(mut a: Vec<u8>, i: usize) -> (r:Vec<u8>) ensures r@ == s_cut(a@,i) {
    if i < a.len() { a.truncate(i); }
    a
}

spec fn s_nil() -> Seq<Seq<u8>> { Seq::empty() }
fn nil() -> (r:Vec<Vec<u8>>) ensures r.deep_view() == s_nil() {
    let a: Vec<Vec<u8>> = Vec::new();
    assert(a.deep_view() =~= Seq::<Seq<u8>>::empty());
    a
}
spec fn s_insert(a:Seq<Seq<u8>>, v:Seq<u8>) -> Seq<Seq<u8>> { a.push(v) }
fn insert(mut a:Vec<Vec<u8>>, v:Vec<u8>) -> (r:Vec<Vec<u8>>)
    ensures r.deep_view() == s_insert(a.deep_view(),v@)
{
    let ghost pre = a.deep_view();
    let ghost prev = a@;
    let ghost item = v@;
    a.push(v);
    assert forall|i:int| 0 <= i < a.len() implies #[trigger] a.deep_view()[i] == pre.push(item)[i] by {
        assert(a.deep_view()[i] == a@[i]@);
        if i < prev.len() { assert(pre[i] == prev[i]@); }
    }
    assert(a.deep_view() =~= pre.push(item));
    a
}
spec fn s_size(a:Seq<Seq<u8>>) -> usize { a.len() as usize }
fn size(a:&Vec<Vec<u8>>) -> (r:usize) ensures r == s_size(a.deep_view()), r == a.deep_view().len() {
    a.len()
}
spec fn s_entry(a:Seq<Seq<u8>>,i:usize) -> Seq<u8> {
    if i < a.len() { a[i as int] } else { Seq::empty() }
}
fn entry(a:&Vec<Vec<u8>>,i:usize) -> (r:Vec<u8>) ensures r@ == s_entry(a.deep_view(),i) {
    if i < a.len() { a[i].clone() } else { Vec::new() }
}

spec fn s_add(i: usize, j: usize) -> usize
{
    if i <= 4294967295usize && j <= 4294967295usize - i {
        (i + j) as usize
    } else {
        i
    }
}

fn add(i: usize, j: usize) -> (r: usize)
    ensures r == s_add(i, j),
        i <= r, i as int + j <= 4294967295usize ==> r == i as int + j
{
    proof { reveal(s_add); }
    if i <= 4294967295usize && j <= 4294967295usize - i {
        (i + j) as usize
    } else {
        i
    }
}

#[verifier::opaque]
spec fn s_skip(a: Seq<u8>, i: usize, digits: bool) -> usize
    decreases 4294967295int - i
{
    if i >= s_n(a) || i >= 4294967295 {
        i
    } else {
        let x = s_b(a,i);
        if (digits && x >= 48 && x <= 57) || (!digits && (x == 32 || x == 9)) {
            s_skip(a,s_add(i,1),digits)
        } else {
            i
        }
    }
}

#[verifier::loop_isolation(false)]
fn skip(a: &Vec<u8>, mut i: usize, mut digits: bool) -> (r: usize)
    ensures r == s_skip(a@, i, digits),
        i <= r
{
    let ghost old_i = i;
    let ghost answer = s_skip(a@, i, digits);
    loop
        invariant
            answer == s_skip(a@, i, digits),
            old_i <= i,
        decreases 4294967295int - i
    {
        proof { reveal(s_skip); }
        if i >= n(a) || i >= 4294967295 {
            return i;
        } else {
            let x = b(a,i);
            if (digits && x >= 48 && x <= 57) || (!digits && (x == 32 || x == 9)) {
                let next = (add(i,1),);
                i = next.0;
                continue;
            } else {
                return i;
            }
        }
    }
}

spec fn s_sub(i: usize, j: usize) -> usize
{
    if j <= i {
        (i - j) as usize
    } else {
        0
    }
}

fn sub(i: usize, j: usize) -> (r: usize)
    ensures r == s_sub(i, j)
{
    proof { reveal(s_sub); }
    if j <= i {
        (i - j) as usize
    } else {
        0
    }
}

#[verifier::opaque]
spec fn s_word(a: Seq<u8>, i: usize) -> usize
{
    ((s_b(a,i) as usize) * 256 + (s_b(a,s_add(i,1)) as usize)) as usize
}

fn word(a: &Vec<u8>, i: usize) -> (r: usize)
    ensures r == s_word(a@, i)
{
    proof { reveal(s_word); }
    ((b(a,i) as usize) * 256 + (b(a,add(i,1)) as usize)) as usize
}

#[verifier::opaque]
spec fn s_pair(a: Seq<u8>, x: usize) -> Seq<u8>
{
    s_put(s_put(a,((x / 256) % 256) as u8),(x % 256) as u8)
}

fn pair(a: Vec<u8>, x: usize) -> (r: Vec<u8>)
    ensures r@ == s_pair(a@, x),
        r@.len() == a@.len() + 2, a@.len() >= 2 ==> r@[0] == a@[0] && r@[1] == a@[1]
{
    proof { reveal(s_pair); }
    put(put(a,((x / 256) % 256) as u8),(x % 256) as u8)
}

#[verifier::opaque]
spec fn s_patch(a: Seq<u8>, i: usize, x: usize) -> Seq<u8>
{
    s_setb(s_setb(a,i,((x / 256) % 256) as u8),s_add(i,1),(x % 256) as u8)
}

fn patch(a: Vec<u8>, i: usize, x: usize) -> (r: Vec<u8>)
    ensures r@ == s_patch(a@, i, x)
{
    proof { reveal(s_patch); }
    setb(setb(a,i,((x / 256) % 256) as u8),add(i,1),(x % 256) as u8)
}

#[verifier::opaque]
spec fn s_one(x: u8) -> Seq<u8>
{
    s_put(s_empty(),x)
}

fn one(x: u8) -> (r: Vec<u8>)
    ensures r@ == s_one(x),
        r@.len() == 1, r@[0] == x
{
    proof { reveal(s_one); }
    put(empty(),x)
}

#[verifier::opaque]
spec fn s_copy(a: Seq<u8>, i: usize, end: usize, v: Seq<u8>) -> Seq<u8>
    decreases end - i
{
    if i >= end || i >= s_n(a) || i >= 4294967295 {
        v
    } else {
        let x = s_b(a,i);
        s_copy(a,s_add(i,1),end,s_put(v,x))
    }
}

#[verifier::loop_isolation(false)]
fn copy(a: &Vec<u8>, mut i: usize, mut end: usize, mut v: Vec<u8>) -> (r: Vec<u8>)
    ensures r@ == s_copy(a@, i, end, v@),
        v@.len() >= 2 ==> r@.len() >= 2 && r@[0] == v@[0] && r@[1] == v@[1]
{
    let ghost initial = v@;
    let ghost answer = s_copy(a@, i, end, v@);
    loop
        invariant
            initial.len() >= 2 ==> v@.len() >= 2 && v@[0] == initial[0] && v@[1] == initial[1],
            answer == s_copy(a@, i, end, v@),
        decreases end - i
    {
        proof { reveal(s_copy); }
        if i >= end || i >= n(a) || i >= 4294967295 {
            return v;
        } else {
            let x = b(a,i);
            let next = (add(i,1), put(v,x),);
            i = next.0;
            v = next.1;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_bound(a: Seq<u8>, i: usize) -> bool
{
    i == s_n(a) || s_b(a,i) == 32 || s_b(a,i) == 9 || s_b(a,i) == 124
}

fn bound(a: &Vec<u8>, i: usize) -> (r: bool)
    ensures r == s_bound(a@, i)
{
    proof { reveal(s_bound); }
    i == n(a) || b(a,i) == 32 || b(a,i) == 9 || b(a,i) == 124
}

#[verifier::opaque]
spec fn s_nullstr(a: Seq<u8>, i: usize) -> bool
{
    s_b(a,i) == 47 && s_b(a,s_add(i,1)) == 100 && s_b(a,s_add(i,2)) == 101 && s_b(a,s_add(i,3)) == 118 && s_b(a,s_add(i,4)) == 47 && s_b(a,s_add(i,5)) == 110 && s_b(a,s_add(i,6)) == 117 && s_b(a,s_add(i,7)) == 108 && s_b(a,s_add(i,8)) == 108
}

fn nullstr(a: &Vec<u8>, i: usize) -> (r: bool)
    ensures r == s_nullstr(a@, i)
{
    proof { reveal(s_nullstr); }
    b(a,i) == 47 && b(a,add(i,1)) == 100 && b(a,add(i,2)) == 101 && b(a,add(i,3)) == 118 && b(a,add(i,4)) == 47 && b(a,add(i,5)) == 110 && b(a,add(i,6)) == 117 && b(a,add(i,7)) == 108 && b(a,add(i,8)) == 108
}

#[verifier::opaque]
spec fn s_redir(a: Seq<u8>, s: usize, fd: bool) -> usize
{
    let i = s_add(s,1);
    if s_b(a,s) != 62 {
        0
    } else if s_b(a,i) == 38 {
        let j = s_skip(a,s_add(i,1),true);
        if fd && j > s_add(i,1) && s_bound(a,j) {
            j
        } else {
            0
        }
    } else {
        let k = if s_b(a,i) == 62 { s_add(i,1) } else { i };
        let j = s_skip(a,k,false);
        if s_nullstr(a,j) && s_bound(a,s_add(j,9)) {
            s_add(j,9)
        } else {
            0
        }
    }
}

fn redir(a: &Vec<u8>, s: usize, fd: bool) -> (r: usize)
    ensures r == s_redir(a@, s, fd)
{
    proof { reveal(s_redir); }
    let i = add(s,1);
    if b(a,s) != 62 {
        0
    } else if b(a,i) == 38 {
        let j = skip(a,add(i,1),true);
        if fd && j > add(i,1) && bound(a,j) {
            j
        } else {
            0
        }
    } else {
        let k = if b(a,i) == 62 { add(i,1) } else { i };
        let j = skip(a,k,false);
        if nullstr(a,j) && bound(a,add(j,9)) {
            add(j,9)
        } else {
            0
        }
    }
}

spec fn s_forbidden(x: u8) -> bool {
    x <= 8 || (11 <= x && x <= 12) || (14 <= x && x <= 31) || x == 127
}

fn forbidden(x: u8) -> (r: bool)
    ensures r == s_forbidden(x)
{
    (x < 32 && x != 9 && x != 10 && x != 13) || x == 127
}

#[verifier::opaque]
spec fn s_control(x: u8) -> bool
{
    x == 60 || x == 40 || x == 41 || x == 123 || x == 125 || x == 96 || x == 36 || x == 92 || x == 10 || x == 13
}

fn control(x: u8) -> (r: bool)
    ensures r == s_control(x)
{
    proof { reveal(s_control); }
    x == 60 || x == 40 || x == 41 || x == 123 || x == 125 || x == 96 || x == 36 || x == 92 || x == 10 || x == 13
}

#[verifier::opaque]
spec fn s_exp(x: u8, inside: bool, prev: u8) -> bool
{
    x == 42 || x == 63 || x == 91 || (x == 126 && (!inside || prev == 61))
}

fn exp(x: u8, inside: bool, prev: u8) -> (r: bool)
    ensures r == s_exp(x, inside, prev)
{
    proof { reveal(s_exp); }
    x == 42 || x == 63 || x == 91 || (x == 126 && (!inside || prev == 61))
}

#[verifier::opaque]
spec fn s_err(x: u8, y: u8) -> (u8,usize,usize,Seq<u8>)
{
    (x,0,0,s_put(s_put(s_one(0),x),y))
}

fn err(x: u8, y: u8) -> (r: (u8,usize,usize,Vec<u8>))
    ensures (r.0, r.1, r.2, r.3@) == s_err(x, y)
{
    proof { reveal(s_err); }
    (x,0,0,put(put(one(0),x),y))
}

#[verifier::opaque]
spec fn s_finish(v: Seq<u8>, inside: bool, start: usize, nt: usize, total: usize) -> (Seq<u8>,usize,usize)
{
    if inside {
        let len = s_sub(s_n(v),s_add(start,2));
        (s_patch(v,start,len),s_add(nt,1),s_add(total,1))
    } else {
        (v,nt,total)
    }
}

fn finish(v: Vec<u8>, inside: bool, start: usize, nt: usize, total: usize) -> (r: (Vec<u8>,usize,usize))
    ensures (r.0@, r.1, r.2) == s_finish(v@, inside, start, nt, total)
{
    proof { reveal(s_finish); }
    if inside {
        let len = sub(n(&v),add(start,2));
        (patch(v,start,len),add(nt,1),add(total,1))
    } else {
        (v,nt,total)
    }
}

#[verifier::opaque]
spec fn s_lexscan(a: Seq<u8>, i: usize, q: u8, inside: bool, descriptor: bool, expand: bool, v: Seq<u8>, seg: usize, start: usize, ns: usize, nt: usize, total: usize) -> (u8,usize,usize,Seq<u8>)
    decreases 4294967295int - i
{
    if i >= s_n(a) || i >= 4294967295 {
        let (w,t,count) = s_finish(v,inside,start,nt,total);
        if q != 0 {
            s_err(9,0)
        } else if t == 0 && ns != 0 {
            s_err(10,0)
        } else if expand {
            s_err(11,0)
        } else if t == 0 {
            (0,0,0,s_cut(w,5))
        } else {
            (0,s_add(ns,1),count,s_patch(s_patch(w,seg,t),3,s_add(ns,1)))
        }
    } else {
        let x = s_b(a,i);
        let j = s_add(i,1);
        let y = s_b(a,j);
        if s_forbidden(x) {
            s_err(12,x)
        } else if q != 0 {
            if q == 34 && x == 92 && y == 34 {
                s_err(1,0)
            } else if x == q {
                s_lexscan(a,j,0,true,false,expand,v,seg,start,ns,nt,total)
            } else if q == 34 && (x == 36 || x == 96) {
                s_err(2,x)
            } else {
                let k = if q == 34 && x == 92 && y == 92 { s_add(j,1) } else { j };
                s_lexscan(a,k,q,true,false,expand,s_put(v,x),seg,start,ns,nt,total)
            }
        } else if x == 32 || x == 9 || x == 38 || x == 124 {
            let k = if x == 38 { s_redir(a,j,false) } else { j };
            let (w,t,count) = s_finish(v,inside,start,nt,total);
            if k <= i || k > 4294967295 {
                s_err(3,0)
            } else if x == 124 {
                if t == 0 {
                    s_err(5,0)
                } else {
                    let pos = s_n(w);
                    let z = s_pair(s_patch(w,seg,t),0);
                    s_lexscan(a,k,0,false,true,expand,z,pos,0,s_add(ns,1),0,count)
                }
            } else {
                s_lexscan(a,k,0,false,true,expand,w,seg,0,ns,t,count)
            }
        } else if x == 59 {
            s_err(4,0)
        } else if x == 62 {
            let k = s_redir(a,i,true);
            if !descriptor || k <= i || k > 4294967295 {
                s_err(6,0)
            } else {
                let w = if inside { s_cut(v,start) } else { v };
                s_lexscan(a,k,0,false,true,expand,w,seg,0,ns,nt,total)
            }
        } else if x == 35 && !inside {
            s_err(7,0)
        } else if s_control(x) {
            s_err(8,x)
        } else {
            let pos = if inside { start } else { s_n(v) };
            let w = if inside { v } else { s_pair(v,0) };
            if x == 39 || x == 34 {
                s_lexscan(a,j,x,true,false,expand,w,seg,pos,ns,nt,total)
            } else {
                let more = expand || s_exp(x,inside,s_b(a,s_sub(i,1)));
                let digit = descriptor && x >= 48 && x <= 57;
                s_lexscan(a,j,0,true,digit,more,s_put(w,x),seg,pos,ns,nt,total)
            }
        }
    }
}

#[verifier::loop_isolation(false)]
fn lexscan(a: &Vec<u8>, mut i: usize, mut q: u8, mut inside: bool, mut descriptor: bool, mut expand: bool, mut v: Vec<u8>, mut seg: usize, mut start: usize, mut ns: usize, mut nt: usize, mut total: usize) -> (r: (u8,usize,usize,Vec<u8>))
    ensures (r.0, r.1, r.2, r.3@) == s_lexscan(a@, i, q, inside, descriptor, expand, v@, seg, start, ns, nt, total)
{
    let ghost answer = s_lexscan(a@, i, q, inside, descriptor, expand, v@, seg, start, ns, nt, total);
    loop
        invariant
            answer == s_lexscan(a@, i, q, inside, descriptor, expand, v@, seg, start, ns, nt, total),
        decreases 4294967295int - i
    {
        proof { reveal(s_lexscan); }
        if i >= n(a) || i >= 4294967295 {
            let (w,t,count) = finish(v,inside,start,nt,total);
            if q != 0 {
                return err(9,0);
            } else if t == 0 && ns != 0 {
                return err(10,0);
            } else if expand {
                return err(11,0);
            } else if t == 0 {
                return (0,0,0,cut(w,5));
            } else {
                return (0,add(ns,1),count,patch(patch(w,seg,t),3,add(ns,1)));
            }
        } else {
            let x = b(a,i);
            if forbidden(x) {
                return err(12,x);
            }
            let j = add(i,1);
            let y = b(a,j);
            if q != 0 {
                if q == 34 && x == 92 && y == 34 {
                    return err(1,0);
                } else if x == q {
                    let next = (j, 0, true, false,);
                    i = next.0;
                    q = next.1;
                    inside = next.2;
                    descriptor = next.3;
                    continue;
                } else if q == 34 && (x == 36 || x == 96) {
                    return err(2,x);
                } else {
                    let k = if q == 34 && x == 92 && y == 92 { add(j,1) } else { j };
                    let next = (k, true, false, put(v,x),);
                    i = next.0;
                    inside = next.1;
                    descriptor = next.2;
                    v = next.3;
                    continue;
                }
            } else if x == 32 || x == 9 || x == 38 || x == 124 {
                let k = if x == 38 { redir(a,j,false) } else { j };
                let (w,t,count) = finish(v,inside,start,nt,total);
                if k <= i || k > 4294967295 {
                    return err(3,0);
                } else if x == 124 {
                    if t == 0 {
                        return err(5,0);
                    } else {
                        let pos = n(&w);
                        let z = pair(patch(w,seg,t),0);
                        let next = (k, 0, false, true, z, pos, 0, add(ns,1), 0, count,);
                        i = next.0;
                        q = next.1;
                        inside = next.2;
                        descriptor = next.3;
                        v = next.4;
                        seg = next.5;
                        start = next.6;
                        ns = next.7;
                        nt = next.8;
                        total = next.9;
                        continue;
                    }
                } else {
                    let next = (k, 0, false, true, w, 0, t, count,);
                    i = next.0;
                    q = next.1;
                    inside = next.2;
                    descriptor = next.3;
                    v = next.4;
                    start = next.5;
                    nt = next.6;
                    total = next.7;
                    continue;
                }
            } else if x == 59 {
                return err(4,0);
            } else if x == 62 {
                let k = redir(a,i,true);
                if !descriptor || k <= i || k > 4294967295 {
                    return err(6,0);
                } else {
                    let w = if inside { cut(v,start) } else { v };
                    let next = (k, 0, false, true, w, 0,);
                    i = next.0;
                    q = next.1;
                    inside = next.2;
                    descriptor = next.3;
                    v = next.4;
                    start = next.5;
                    continue;
                }
            } else if x == 35 && !inside {
                return err(7,0);
            } else if control(x) {
                return err(8,x);
            } else {
                let pos = if inside { start } else { n(&v) };
                let w = if inside { v } else { pair(v,0) };
                if x == 39 || x == 34 {
                    let next = (j, x, true, false, w, pos,);
                    i = next.0;
                    q = next.1;
                    inside = next.2;
                    descriptor = next.3;
                    v = next.4;
                    start = next.5;
                    continue;
                } else {
                    let more = expand || exp(x,inside,b(a,sub(i,1)));
                    let digit = descriptor && x >= 48 && x <= 57;
                    let next = (j, 0, true, digit, more, put(w,x), pos,);
                    i = next.0;
                    q = next.1;
                    inside = next.2;
                    descriptor = next.3;
                    expand = next.4;
                    v = next.5;
                    start = next.6;
                    continue;
                }
            }
        }
    }
}

#[verifier::opaque]
spec fn s_lex(a: Seq<u8>) -> (u8,usize,usize,Seq<u8>)
{
    let v = s_pair(s_pair(s_pair(s_one(0),0),0),0);
    s_lexscan(a,0,0,false,true,false,v,5,0,0,0,0)
}

fn lex(a: &Vec<u8>) -> (r: (u8,usize,usize,Vec<u8>))
    ensures (r.0, r.1, r.2, r.3@) == s_lex(a@)
{
    proof { reveal(s_lex); }
    let v = pair(pair(pair(one(0),0),0),0);
    lexscan(a,0,0,false,true,false,v,5,0,0,0,0)
}

#[verifier::opaque]
spec fn s_white(x: usize) -> bool
{
    (x >= 9 && x <= 13) || x == 32 || x == 133 || x == 160 || x == 5760 || (x >= 8192 && x <= 8202) || x == 8232 || x == 8233 || x == 8239 || x == 8287 || x == 12288
}

fn white(x: usize) -> (r: bool)
    ensures r == s_white(x)
{
    proof { reveal(s_white); }
    (x >= 9 && x <= 13) || x == 32 || x == 133 || x == 160 || x == 5760 || (x >= 8192 && x <= 8202) || x == 8232 || x == 8233 || x == 8239 || x == 8287 || x == 12288
}

spec fn s_cont(x: usize) -> bool
{
    x >= 128 && x <= 191
}

fn cont(x: usize) -> (r: bool)
    ensures r == s_cont(x)
{
    proof { reveal(s_cont); }
    x >= 128 && x <= 191
}

#[verifier::opaque]
spec fn s_decode(a: Seq<u8>, i: usize) -> (usize,usize)
{
    let x = s_b(a,i) as usize;
    let y = s_b(a,s_add(i,1)) as usize;
    let z = s_b(a,s_add(i,2)) as usize;
    let t = s_b(a,s_add(i,3)) as usize;
    if x < 128 {
        (x,1)
    } else if !s_cont(y) || x < 194 {
        (0,0)
    } else if x < 224 {
        ((((x - 192) * 64 + y - 128) as usize),2)
    } else if !s_cont(z) || (x == 224 && y < 160) || (x == 237 && y >= 160) {
        (0,0)
    } else if x < 240 {
        ((((x - 224) * 4096 + (y - 128) * 64 + z - 128) as usize),3)
    } else if !s_cont(t) || (x == 240 && y < 144) || (x == 244 && y >= 144) || x > 244 {
        (0,0)
    } else {
        ((((x - 240) * 262144 + (y - 128) * 4096 + (z - 128) * 64 + t - 128) as usize),4)
    }
}

fn decode(a: &Vec<u8>, i: usize) -> (r: (usize,usize))
    ensures (r.0, r.1) == s_decode(a@, i)
{
    proof { reveal(s_decode); }
    let x = b(a,i) as usize;
    let y = b(a,add(i,1)) as usize;
    let z = b(a,add(i,2)) as usize;
    let t = b(a,add(i,3)) as usize;
    if x < 128 {
        (x,1)
    } else if !cont(y) || x < 194 {
        (0,0)
    } else if x < 224 {
        ((((x - 192) * 64 + y - 128) as usize),2)
    } else if !cont(z) || (x == 224 && y < 160) || (x == 237 && y >= 160) {
        (0,0)
    } else if x < 240 {
        ((((x - 224) * 4096 + (y - 128) * 64 + z - 128) as usize),3)
    } else if !cont(t) || (x == 240 && y < 144) || (x == 244 && y >= 144) || x > 244 {
        (0,0)
    } else {
        ((((x - 240) * 262144 + (y - 128) * 4096 + (z - 128) * 64 + t - 128) as usize),4)
    }
}

#[verifier::opaque]
spec fn s_fold(v: Seq<usize>, x: usize) -> Seq<usize>
{
    if x <= 65535 {
        s_pushu(v,s_lower(x))
    } else {
        let y = s_sub(x,65536);
        let w = s_pushu(v,s_add(55296,y / 1024));
        s_pushu(w,s_add(56320,y % 1024))
    }
}

fn fold(v: Vec<usize>, x: usize) -> (r: Vec<usize>)
    ensures r@ == s_fold(v@, x)
{
    proof { reveal(s_fold); }
    if x <= 65535 {
        pushu(v,lower(x))
    } else {
        let y = sub(x,65536);
        let w = pushu(v,add(55296,y / 1024));
        pushu(w,add(56320,y % 1024))
    }
}

#[verifier::opaque]
spec fn s_keyscan(a: Seq<u8>, i: usize, blank: bool, wild: bool, v: Seq<usize>) -> (bool,bool,bool,Seq<usize>)
    decreases 4294967295int - i
{
    if i >= s_n(a) || i >= 4294967295 {
        (true,blank,wild,v)
    } else {
        let (x,len) = s_decode(a,i);
        if len == 0 || len > 4 || i > 4294967295 - len {
            (false,false,false,s_units())
        } else {
            let w = wild || x == 42 || x == 63 || x == 91 || x == 93;
            let space = blank && s_white(x);
            s_keyscan(a,s_add(i,len),space,w,s_fold(v,x))
        }
    }
}

#[verifier::loop_isolation(false)]
fn keyscan(a: &Vec<u8>, mut i: usize, mut blank: bool, mut wild: bool, mut v: Vec<usize>) -> (r: (bool,bool,bool,Vec<usize>))
    ensures (r.0, r.1, r.2, r.3@) == s_keyscan(a@, i, blank, wild, v@)
{
    let ghost answer = s_keyscan(a@, i, blank, wild, v@);
    loop
        invariant
            answer == s_keyscan(a@, i, blank, wild, v@),
        decreases 4294967295int - i
    {
        proof { reveal(s_keyscan); }
        if i >= n(a) || i >= 4294967295 {
            return (true,blank,wild,v);
        } else {
            let (x,len) = decode(a,i);
            if len == 0 || len > 4 || i > 4294967295 - len {
                return (false,false,false,units());
            } else {
                let w = wild || x == 42 || x == 63 || x == 91 || x == 93;
                let space = blank && white(x);
                let next = (add(i,len), space, w, fold(v,x),);
                i = next.0;
                blank = next.1;
                wild = next.2;
                v = next.3;
                continue;
            }
        }
    }
}

#[verifier::opaque]
spec fn s_key(a: Seq<u8>) -> (bool,bool,bool,Seq<usize>)
{
    s_keyscan(a,0,true,false,s_units())
}

fn key(a: &Vec<u8>) -> (r: (bool,bool,bool,Vec<usize>))
    ensures (r.0, r.1, r.2, r.3@) == s_key(a@)
{
    proof { reveal(s_key); }
    keyscan(a,0,true,false,units())
}

#[verifier::opaque]
spec fn s_reply(d: u8, tier: u8, kind: u8, cause: u8, code: u8, index: usize) -> Seq<u8>
{
    let v = s_put(s_put(s_put(s_one(0),d),tier),kind);
    s_pair(s_put(s_put(v,cause),code),index)
}

fn reply(d: u8, tier: u8, kind: u8, cause: u8, code: u8, index: usize) -> (r: Vec<u8>)
    ensures r@ == s_reply(d, tier, kind, cause, code, index),
        r@.len() == 8, r@[0] == 0, r@[1] == d, r@[2] == tier, r@[3] == kind, r@[4] == cause,
        r@[5] == code, index <= 65535 ==> decisive(r@) == index
{
    proof { reveal(s_pair); reveal(s_one); }
    proof { reveal(s_reply); }
    assert(index <= 65535 ==> index / 256 < 256);
    assert(index <= 65535 ==> (index / 256) % 256 == index / 256);
    let v = put(put(put(one(0),d),tier),kind);
    pair(put(put(v,cause),code),index)
}

#[verifier::opaque]
spec fn s_aggregate(c: Seq<u8>, i: usize, d: u8, t: u8, k: u8, idx: usize) -> Seq<u8>
    decreases 4294967295int - i
{
    if i >= s_n(c) || i >= 4294967295 {
        s_reply(d,t,k,0,0,idx)
    } else {
        let x = s_b(c,i);
        let j = s_add(i,1);
        if x == 5 {
            s_reply(0,3,1,0,0,i)
        } else if d == 0 || x == 0 {
            s_aggregate(c,j,d,t,k,idx)
        } else if x >= 3 {
            s_aggregate(c,j,0,3,2,i)
        } else {
            let tier = if t == 2 { 2u8 } else { x };
            s_aggregate(c,j,1,tier,0,i)
        }
    }
}

#[verifier::loop_isolation(false)]
fn aggregate(c: &Vec<u8>, mut i: usize, mut d: u8, mut t: u8, mut k: u8, mut idx: usize) -> (r: Vec<u8>)
    requires i == 0, c@.len() <= 64
    ensures r@ == s_aggregate(c@, i, d, t, k, idx),
        reads(r@) ==> all_read(c@,c@.len() as int),
        status(r@), r@.len() == 8, r@[4] == 0, r@[5] == 0,
        k != 1 && no_secret(c@,c@.len() as int) ==> r@[3] != 1,
        !no_secret(c@,c@.len() as int) ==> secret_deny(r@) && least_secret(c@,r@)
{
    let ghost initial_kind = k;
    let ghost answer = s_aggregate(c@, i, d, t, k, idx);
    loop
        invariant
            i <= c@.len(),
            no_secret(c@,i as int),
            initial_kind != 1 ==> k != 1,
            d == 2 ==> all_read(c@,i as int),
            answer == s_aggregate(c@, i, d, t, k, idx),
        decreases 4294967295int - i
    {
        proof { reveal(s_aggregate); }
        if i >= n(c) || i >= 4294967295 {
            return reply(d,t,k,0,0,idx);
        } else {
            let x = b(c,i);
            let j = add(i,1);
            if x == 5 {
                let r = reply(0,3,1,0,0,i);
                assert(decisive(r@) == i as int);
                assert(least_secret(c@,r@));
                return r;
            } else if d == 0 || x == 0 {
                let next = (j,);
                i = next.0;
                continue;
            } else if x >= 3 {
                let next = (j, 0, 3, 2, i,);
                i = next.0;
                d = next.1;
                t = next.2;
                k = next.3;
                idx = next.4;
                continue;
            } else {
                let tier = if t == 2 { 2u8 } else { x };
                let next = (j, 1, tier, 0, i,);
                i = next.0;
                d = next.1;
                t = next.2;
                k = next.3;
                idx = next.4;
                continue;
            }
        }
    }
}

#[verifier::opaque]
spec fn s_original(a: Seq<u8>, raw: u8, c: Seq<u8>) -> Seq<u8>
{
    let (valid,blank,_,_) = s_key(a);
    if !valid {
        s_reply(0,3,2,1,0,65535)
    } else if blank {
        s_reply(0,3,2,2,0,65535)
    } else {
        let (code,ns,nt,_) = s_lex(a);
        if code != 0 {
            let kind = if code == 11 || raw == 1 { 1u8 } else { 2u8 };
            s_reply(0,3,kind,3,code,65535)
        } else if ns == 0 {
            s_reply(0,3,2,4,0,65535)
        } else if ns > 64 || nt > 512 {
            s_one(3)
        } else if ns != s_n(c) {
            s_one(5)
        } else {
            s_aggregate(c,0,2,0,0,65535)
        }
    }
}

fn original(a: &Vec<u8>, raw: u8, c: &Vec<u8>) -> (r: Vec<u8>)
    ensures r@ == s_original(a@, raw, c@),
        original_safe(a@,c@,r@)
{
    proof { reveal(s_original); }
    let (valid,blank,_,_) = key(a);
    if !valid {
        reply(0,3,2,1,0,65535)
    } else if blank {
        reply(0,3,2,2,0,65535)
    } else {
        let (code,ns,nt,_) = lex(a);
        if code != 0 {
            let kind = if code == 11 || raw == 1 { 1u8 } else { 2u8 };
            reply(0,3,kind,3,code,65535)
        } else if ns == 0 {
            reply(0,3,2,4,0,65535)
        } else if ns > 64 || nt > 512 {
            one(3)
        } else if ns != n(c) {
            one(5)
        } else {
            aggregate(c,0,2,0,0,65535)
        }
    }
}

// D4 applies after every original exit. Only a class SECRET can produce
// an aggregated SECRET_PATH. Its reply already carries the least index.
#[verifier::opaque]
spec fn s_pipeline(a: Seq<u8>, raw: u8, c: Seq<u8>) -> Seq<u8>
{
    let r = s_original(a,raw,c);
    if raw != 1 || s_b(r,0) != 0 || (s_b(r,4) == 0 && s_b(r,3) == 1) {
        r
    } else {
        s_reply(0,3,1,s_b(r,4),s_b(r,5),65535)
    }
}

fn pipeline(a: &Vec<u8>, raw: u8, c: &Vec<u8>) -> (r: Vec<u8>)
    ensures r@ == s_pipeline(a@, raw, c@),
        pipeline_safe(a@,raw,c@,r@)
{
    proof { reveal(s_pipeline); }
    let r = original(a,raw,c);
    if raw != 1 || b(&r,0) != 0 || (b(&r,4) == 0 && b(&r,3) == 1) {
        r
    } else {
        reply(0,3,1,b(&r,4),b(&r,5),65535)
    }
}

#[verifier::opaque]
spec fn s_classes(c: Seq<u8>, i: usize) -> bool
    decreases 4294967295int - i
{
    if i >= s_n(c) || i >= 4294967295 {
        true
    } else if s_b(c,i) > 5 {
        false
    } else {
        s_classes(c,s_add(i,1))
    }
}

#[verifier::loop_isolation(false)]
fn classes(c: &Vec<u8>, mut i: usize) -> (r: bool)
    ensures r == s_classes(c@, i)
{
    let ghost answer = s_classes(c@, i);
    loop
        invariant
            answer == s_classes(c@, i),
        decreases 4294967295int - i
    {
        proof { reveal(s_classes); }
        if i >= n(c) || i >= 4294967295 {
            return true;
        } else if b(c,i) > 5 {
            return false;
        } else {
            let next = (add(i,1),);
            i = next.0;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_command(a: Seq<u8>, cmd: Seq<u8>, i: usize, op: u8) -> Seq<u8>
{
    if op == 2 {
        if i != s_n(a) {
            s_one(1)
        } else if s_n(cmd) > 24576 {
            s_one(3)
        } else {
            let (code,ns,nt,v) = s_lex(cmd);
            if code == 0 && (ns > 64 || nt > 512) {
                s_one(3)
            } else {
                v
            }
        }
    } else {
        let raw = s_b(a,i);
        let count = s_word(a,s_add(i,1));
        let j = s_add(i,3);
        if raw > 1 || s_add(j,count) != s_n(a) || !s_classes(a,j) {
            s_one(1)
        } else if s_n(cmd) > 24576 || count > 64 {
            s_one(3)
        } else {
            let c = s_copy(a,j,s_n(a),s_empty());
            s_pipeline(cmd,raw,c)
        }
    }
}

fn command(a: &Vec<u8>, cmd: &Vec<u8>, i: usize, op: u8) -> (r: Vec<u8>)
    ensures r@ == s_command(a@, cmd@, i, op),
        op == 3 ==> wire_safe(a@,cmd@,i,r@)
{
    proof { reveal(s_command); }
    if op == 2 {
        if i != n(a) {
            one(1)
        } else if n(cmd) > 24576 {
            one(3)
        } else {
            let (code,ns,nt,v) = lex(cmd);
            if code == 0 && (ns > 64 || nt > 512) {
                one(3)
            } else {
                v
            }
        }
    } else {
        let raw = b(a,i);
        let count = word(a,add(i,1));
        let j = add(i,3);
        if raw > 1 || add(j,count) != n(a) || !classes(a,j) {
            one(1)
        } else if n(cmd) > 24576 || count > 64 {
            one(3)
        } else {
            let c = copy(a,j,n(a),empty());
            pipeline(cmd,raw,&c)
        }
    }
}

#[verifier::opaque]
spec fn s_loweraaaa(x: usize) -> usize
{
    if x >= 65 && x <= 90 {
        (x + 32) as usize
    } else if x >= 192 && x <= 214 {
        (x + 32) as usize
    } else if x >= 216 && x <= 222 {
        (x + 32) as usize
    } else if x >= 256 && x <= 302 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 306 && x <= 310 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 313 && x <= 327 && x % 2 == 1 {
        (x + 1) as usize
    } else if x >= 330 && x <= 374 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 376 {
        255
    } else if x >= 377 && x <= 381 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 385 {
        595
    } else {
        x
    }
}

fn loweraaaa(x: usize) -> (r: usize)
    ensures r == s_loweraaaa(x)
{
    proof { reveal(s_loweraaaa); }
    if x >= 65 && x <= 90 {
        (x + 32) as usize
    } else if x >= 192 && x <= 214 {
        (x + 32) as usize
    } else if x >= 216 && x <= 222 {
        (x + 32) as usize
    } else if x >= 256 && x <= 302 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 306 && x <= 310 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 313 && x <= 327 && x % 2 == 1 {
        (x + 1) as usize
    } else if x >= 330 && x <= 374 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 376 {
        255
    } else if x >= 377 && x <= 381 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 385 {
        595
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_loweraaab(x: usize) -> usize
{
    if x >= 386 && x <= 388 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 390 {
        596
    } else if x == 391 {
        392
    } else if x >= 393 && x <= 394 {
        (x + 205) as usize
    } else if x == 395 {
        396
    } else if x == 398 {
        477
    } else if x == 399 {
        601
    } else if x == 400 {
        603
    } else if x == 401 {
        402
    } else if x == 403 {
        608
    } else if x == 404 {
        611
    } else {
        x
    }
}

fn loweraaab(x: usize) -> (r: usize)
    ensures r == s_loweraaab(x)
{
    proof { reveal(s_loweraaab); }
    if x >= 386 && x <= 388 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 390 {
        596
    } else if x == 391 {
        392
    } else if x >= 393 && x <= 394 {
        (x + 205) as usize
    } else if x == 395 {
        396
    } else if x == 398 {
        477
    } else if x == 399 {
        601
    } else if x == 400 {
        603
    } else if x == 401 {
        402
    } else if x == 403 {
        608
    } else if x == 404 {
        611
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_loweraaa(x: usize) -> usize
{
    if x < 386 {
        s_loweraaaa(x)
    } else {
        s_loweraaab(x)
    }
}

fn loweraaa(x: usize) -> (r: usize)
    ensures r == s_loweraaa(x)
{
    proof { reveal(s_loweraaa); }
    if x < 386 {
        loweraaaa(x)
    } else {
        loweraaab(x)
    }
}

#[verifier::opaque]
spec fn s_loweraaba(x: usize) -> usize
{
    if x == 406 {
        617
    } else if x == 407 {
        616
    } else if x == 408 {
        409
    } else if x == 412 {
        623
    } else if x == 413 {
        626
    } else if x == 415 {
        629
    } else if x >= 416 && x <= 420 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 422 {
        640
    } else if x == 423 {
        424
    } else if x == 425 {
        643
    } else {
        x
    }
}

fn loweraaba(x: usize) -> (r: usize)
    ensures r == s_loweraaba(x)
{
    proof { reveal(s_loweraaba); }
    if x == 406 {
        617
    } else if x == 407 {
        616
    } else if x == 408 {
        409
    } else if x == 412 {
        623
    } else if x == 413 {
        626
    } else if x == 415 {
        629
    } else if x >= 416 && x <= 420 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 422 {
        640
    } else if x == 423 {
        424
    } else if x == 425 {
        643
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_loweraabb(x: usize) -> usize
{
    if x == 428 {
        429
    } else if x == 430 {
        648
    } else if x == 431 {
        432
    } else if x >= 433 && x <= 434 {
        (x + 217) as usize
    } else if x >= 435 && x <= 437 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 439 {
        658
    } else if x == 440 {
        441
    } else if x == 444 {
        445
    } else if x == 452 {
        454
    } else if x == 453 {
        454
    } else if x == 455 {
        457
    } else {
        x
    }
}

fn loweraabb(x: usize) -> (r: usize)
    ensures r == s_loweraabb(x)
{
    proof { reveal(s_loweraabb); }
    if x == 428 {
        429
    } else if x == 430 {
        648
    } else if x == 431 {
        432
    } else if x >= 433 && x <= 434 {
        (x + 217) as usize
    } else if x >= 435 && x <= 437 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 439 {
        658
    } else if x == 440 {
        441
    } else if x == 444 {
        445
    } else if x == 452 {
        454
    } else if x == 453 {
        454
    } else if x == 455 {
        457
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_loweraab(x: usize) -> usize
{
    if x < 428 {
        s_loweraaba(x)
    } else {
        s_loweraabb(x)
    }
}

fn loweraab(x: usize) -> (r: usize)
    ensures r == s_loweraab(x)
{
    proof { reveal(s_loweraab); }
    if x < 428 {
        loweraaba(x)
    } else {
        loweraabb(x)
    }
}

#[verifier::opaque]
spec fn s_loweraa(x: usize) -> usize
{
    if x < 406 {
        s_loweraaa(x)
    } else {
        s_loweraab(x)
    }
}

fn loweraa(x: usize) -> (r: usize)
    ensures r == s_loweraa(x)
{
    proof { reveal(s_loweraa); }
    if x < 406 {
        loweraaa(x)
    } else {
        loweraab(x)
    }
}

#[verifier::opaque]
spec fn s_lowerabaa(x: usize) -> usize
{
    if x == 456 {
        457
    } else if x == 458 {
        460
    } else if x >= 459 && x <= 475 && x % 2 == 1 {
        (x + 1) as usize
    } else if x >= 478 && x <= 494 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 497 {
        499
    } else if x >= 498 && x <= 500 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 502 {
        405
    } else if x == 503 {
        447
    } else if x >= 504 && x <= 542 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 544 {
        414
    } else {
        x
    }
}

fn lowerabaa(x: usize) -> (r: usize)
    ensures r == s_lowerabaa(x)
{
    proof { reveal(s_lowerabaa); }
    if x == 456 {
        457
    } else if x == 458 {
        460
    } else if x >= 459 && x <= 475 && x % 2 == 1 {
        (x + 1) as usize
    } else if x >= 478 && x <= 494 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 497 {
        499
    } else if x >= 498 && x <= 500 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 502 {
        405
    } else if x == 503 {
        447
    } else if x >= 504 && x <= 542 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 544 {
        414
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerabab(x: usize) -> usize
{
    if x >= 546 && x <= 562 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 570 {
        11365
    } else if x == 571 {
        572
    } else if x == 573 {
        410
    } else if x == 574 {
        11366
    } else if x == 577 {
        578
    } else if x == 579 {
        384
    } else if x == 580 {
        649
    } else if x == 581 {
        652
    } else if x >= 582 && x <= 590 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 880 && x <= 882 && x % 2 == 0 {
        (x + 1) as usize
    } else {
        x
    }
}

fn lowerabab(x: usize) -> (r: usize)
    ensures r == s_lowerabab(x)
{
    proof { reveal(s_lowerabab); }
    if x >= 546 && x <= 562 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 570 {
        11365
    } else if x == 571 {
        572
    } else if x == 573 {
        410
    } else if x == 574 {
        11366
    } else if x == 577 {
        578
    } else if x == 579 {
        384
    } else if x == 580 {
        649
    } else if x == 581 {
        652
    } else if x >= 582 && x <= 590 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 880 && x <= 882 && x % 2 == 0 {
        (x + 1) as usize
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_loweraba(x: usize) -> usize
{
    if x < 546 {
        s_lowerabaa(x)
    } else {
        s_lowerabab(x)
    }
}

fn loweraba(x: usize) -> (r: usize)
    ensures r == s_loweraba(x)
{
    proof { reveal(s_loweraba); }
    if x < 546 {
        lowerabaa(x)
    } else {
        lowerabab(x)
    }
}

#[verifier::opaque]
spec fn s_lowerabba(x: usize) -> usize
{
    if x == 886 {
        887
    } else if x == 895 {
        1011
    } else if x == 902 {
        940
    } else if x >= 904 && x <= 906 {
        (x + 37) as usize
    } else if x == 908 {
        972
    } else if x >= 910 && x <= 911 {
        (x + 63) as usize
    } else if x >= 913 && x <= 929 {
        (x + 32) as usize
    } else if x >= 931 && x <= 939 {
        (x + 32) as usize
    } else if x == 975 {
        983
    } else if x >= 984 && x <= 1006 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 1012 {
        952
    } else {
        x
    }
}

fn lowerabba(x: usize) -> (r: usize)
    ensures r == s_lowerabba(x)
{
    proof { reveal(s_lowerabba); }
    if x == 886 {
        887
    } else if x == 895 {
        1011
    } else if x == 902 {
        940
    } else if x >= 904 && x <= 906 {
        (x + 37) as usize
    } else if x == 908 {
        972
    } else if x >= 910 && x <= 911 {
        (x + 63) as usize
    } else if x >= 913 && x <= 929 {
        (x + 32) as usize
    } else if x >= 931 && x <= 939 {
        (x + 32) as usize
    } else if x == 975 {
        983
    } else if x >= 984 && x <= 1006 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 1012 {
        952
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerabbb(x: usize) -> usize
{
    if x == 1015 {
        1016
    } else if x == 1017 {
        1010
    } else if x == 1018 {
        1019
    } else if x >= 1021 && x <= 1023 {
        (x - 130) as usize
    } else if x >= 1024 && x <= 1039 {
        (x + 80) as usize
    } else if x >= 1040 && x <= 1071 {
        (x + 32) as usize
    } else if x >= 1120 && x <= 1152 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 1162 && x <= 1214 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 1216 {
        1231
    } else if x >= 1217 && x <= 1229 && x % 2 == 1 {
        (x + 1) as usize
    } else if x >= 1232 && x <= 1326 && x % 2 == 0 {
        (x + 1) as usize
    } else {
        x
    }
}

fn lowerabbb(x: usize) -> (r: usize)
    ensures r == s_lowerabbb(x)
{
    proof { reveal(s_lowerabbb); }
    if x == 1015 {
        1016
    } else if x == 1017 {
        1010
    } else if x == 1018 {
        1019
    } else if x >= 1021 && x <= 1023 {
        (x - 130) as usize
    } else if x >= 1024 && x <= 1039 {
        (x + 80) as usize
    } else if x >= 1040 && x <= 1071 {
        (x + 32) as usize
    } else if x >= 1120 && x <= 1152 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 1162 && x <= 1214 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 1216 {
        1231
    } else if x >= 1217 && x <= 1229 && x % 2 == 1 {
        (x + 1) as usize
    } else if x >= 1232 && x <= 1326 && x % 2 == 0 {
        (x + 1) as usize
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerabb(x: usize) -> usize
{
    if x < 1015 {
        s_lowerabba(x)
    } else {
        s_lowerabbb(x)
    }
}

fn lowerabb(x: usize) -> (r: usize)
    ensures r == s_lowerabb(x)
{
    proof { reveal(s_lowerabb); }
    if x < 1015 {
        lowerabba(x)
    } else {
        lowerabbb(x)
    }
}

#[verifier::opaque]
spec fn s_lowerab(x: usize) -> usize
{
    if x < 886 {
        s_loweraba(x)
    } else {
        s_lowerabb(x)
    }
}

fn lowerab(x: usize) -> (r: usize)
    ensures r == s_lowerab(x)
{
    proof { reveal(s_lowerab); }
    if x < 886 {
        loweraba(x)
    } else {
        lowerabb(x)
    }
}

#[verifier::opaque]
spec fn s_lowera(x: usize) -> usize
{
    if x < 456 {
        s_loweraa(x)
    } else {
        s_lowerab(x)
    }
}

fn lowera(x: usize) -> (r: usize)
    ensures r == s_lowera(x)
{
    proof { reveal(s_lowera); }
    if x < 456 {
        loweraa(x)
    } else {
        lowerab(x)
    }
}

#[verifier::opaque]
spec fn s_lowerbaaa(x: usize) -> usize
{
    if x >= 1329 && x <= 1366 {
        (x + 48) as usize
    } else if x >= 4256 && x <= 4293 {
        (x + 7264) as usize
    } else if x == 4295 {
        11559
    } else if x == 4301 {
        11565
    } else if x >= 5024 && x <= 5103 {
        (x + 38864) as usize
    } else if x >= 5104 && x <= 5109 {
        (x + 8) as usize
    } else if x >= 7312 && x <= 7354 {
        (x - 3008) as usize
    } else if x >= 7357 && x <= 7359 {
        (x - 3008) as usize
    } else if x >= 7680 && x <= 7828 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 7838 {
        223
    } else {
        x
    }
}

fn lowerbaaa(x: usize) -> (r: usize)
    ensures r == s_lowerbaaa(x)
{
    proof { reveal(s_lowerbaaa); }
    if x >= 1329 && x <= 1366 {
        (x + 48) as usize
    } else if x >= 4256 && x <= 4293 {
        (x + 7264) as usize
    } else if x == 4295 {
        11559
    } else if x == 4301 {
        11565
    } else if x >= 5024 && x <= 5103 {
        (x + 38864) as usize
    } else if x >= 5104 && x <= 5109 {
        (x + 8) as usize
    } else if x >= 7312 && x <= 7354 {
        (x - 3008) as usize
    } else if x >= 7357 && x <= 7359 {
        (x - 3008) as usize
    } else if x >= 7680 && x <= 7828 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 7838 {
        223
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbaab(x: usize) -> usize
{
    if x >= 7840 && x <= 7934 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 7944 && x <= 7951 {
        (x - 8) as usize
    } else if x >= 7960 && x <= 7965 {
        (x - 8) as usize
    } else if x >= 7976 && x <= 7983 {
        (x - 8) as usize
    } else if x >= 7992 && x <= 7999 {
        (x - 8) as usize
    } else if x >= 8008 && x <= 8013 {
        (x - 8) as usize
    } else if x >= 8025 && x <= 8031 && x % 2 == 1 {
        (x - 8) as usize
    } else if x >= 8040 && x <= 8047 {
        (x - 8) as usize
    } else if x >= 8072 && x <= 8079 {
        (x - 8) as usize
    } else if x >= 8088 && x <= 8095 {
        (x - 8) as usize
    } else if x >= 8104 && x <= 8111 {
        (x - 8) as usize
    } else {
        x
    }
}

fn lowerbaab(x: usize) -> (r: usize)
    ensures r == s_lowerbaab(x)
{
    proof { reveal(s_lowerbaab); }
    if x >= 7840 && x <= 7934 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 7944 && x <= 7951 {
        (x - 8) as usize
    } else if x >= 7960 && x <= 7965 {
        (x - 8) as usize
    } else if x >= 7976 && x <= 7983 {
        (x - 8) as usize
    } else if x >= 7992 && x <= 7999 {
        (x - 8) as usize
    } else if x >= 8008 && x <= 8013 {
        (x - 8) as usize
    } else if x >= 8025 && x <= 8031 && x % 2 == 1 {
        (x - 8) as usize
    } else if x >= 8040 && x <= 8047 {
        (x - 8) as usize
    } else if x >= 8072 && x <= 8079 {
        (x - 8) as usize
    } else if x >= 8088 && x <= 8095 {
        (x - 8) as usize
    } else if x >= 8104 && x <= 8111 {
        (x - 8) as usize
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbaa(x: usize) -> usize
{
    if x < 7840 {
        s_lowerbaaa(x)
    } else {
        s_lowerbaab(x)
    }
}

fn lowerbaa(x: usize) -> (r: usize)
    ensures r == s_lowerbaa(x)
{
    proof { reveal(s_lowerbaa); }
    if x < 7840 {
        lowerbaaa(x)
    } else {
        lowerbaab(x)
    }
}

#[verifier::opaque]
spec fn s_lowerbaba(x: usize) -> usize
{
    if x >= 8120 && x <= 8121 {
        (x - 8) as usize
    } else if x >= 8122 && x <= 8123 {
        (x - 74) as usize
    } else if x == 8124 {
        8115
    } else if x >= 8136 && x <= 8139 {
        (x - 86) as usize
    } else if x == 8140 {
        8131
    } else if x >= 8152 && x <= 8153 {
        (x - 8) as usize
    } else if x >= 8154 && x <= 8155 {
        (x - 100) as usize
    } else if x >= 8168 && x <= 8169 {
        (x - 8) as usize
    } else if x >= 8170 && x <= 8171 {
        (x - 112) as usize
    } else if x == 8172 {
        8165
    } else if x >= 8184 && x <= 8185 {
        (x - 128) as usize
    } else {
        x
    }
}

fn lowerbaba(x: usize) -> (r: usize)
    ensures r == s_lowerbaba(x)
{
    proof { reveal(s_lowerbaba); }
    if x >= 8120 && x <= 8121 {
        (x - 8) as usize
    } else if x >= 8122 && x <= 8123 {
        (x - 74) as usize
    } else if x == 8124 {
        8115
    } else if x >= 8136 && x <= 8139 {
        (x - 86) as usize
    } else if x == 8140 {
        8131
    } else if x >= 8152 && x <= 8153 {
        (x - 8) as usize
    } else if x >= 8154 && x <= 8155 {
        (x - 100) as usize
    } else if x >= 8168 && x <= 8169 {
        (x - 8) as usize
    } else if x >= 8170 && x <= 8171 {
        (x - 112) as usize
    } else if x == 8172 {
        8165
    } else if x >= 8184 && x <= 8185 {
        (x - 128) as usize
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbabb(x: usize) -> usize
{
    if x >= 8186 && x <= 8187 {
        (x - 126) as usize
    } else if x == 8188 {
        8179
    } else if x == 8486 {
        969
    } else if x == 8490 {
        107
    } else if x == 8491 {
        229
    } else if x == 8498 {
        8526
    } else if x >= 8544 && x <= 8559 {
        (x + 16) as usize
    } else if x == 8579 {
        8580
    } else if x >= 9398 && x <= 9423 {
        (x + 26) as usize
    } else if x >= 11264 && x <= 11311 {
        (x + 48) as usize
    } else if x == 11360 {
        11361
    } else {
        x
    }
}

fn lowerbabb(x: usize) -> (r: usize)
    ensures r == s_lowerbabb(x)
{
    proof { reveal(s_lowerbabb); }
    if x >= 8186 && x <= 8187 {
        (x - 126) as usize
    } else if x == 8188 {
        8179
    } else if x == 8486 {
        969
    } else if x == 8490 {
        107
    } else if x == 8491 {
        229
    } else if x == 8498 {
        8526
    } else if x >= 8544 && x <= 8559 {
        (x + 16) as usize
    } else if x == 8579 {
        8580
    } else if x >= 9398 && x <= 9423 {
        (x + 26) as usize
    } else if x >= 11264 && x <= 11311 {
        (x + 48) as usize
    } else if x == 11360 {
        11361
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbab(x: usize) -> usize
{
    if x < 8186 {
        s_lowerbaba(x)
    } else {
        s_lowerbabb(x)
    }
}

fn lowerbab(x: usize) -> (r: usize)
    ensures r == s_lowerbab(x)
{
    proof { reveal(s_lowerbab); }
    if x < 8186 {
        lowerbaba(x)
    } else {
        lowerbabb(x)
    }
}

#[verifier::opaque]
spec fn s_lowerba(x: usize) -> usize
{
    if x < 8120 {
        s_lowerbaa(x)
    } else {
        s_lowerbab(x)
    }
}

fn lowerba(x: usize) -> (r: usize)
    ensures r == s_lowerba(x)
{
    proof { reveal(s_lowerba); }
    if x < 8120 {
        lowerbaa(x)
    } else {
        lowerbab(x)
    }
}

#[verifier::opaque]
spec fn s_lowerbbaa(x: usize) -> usize
{
    if x == 11362 {
        619
    } else if x == 11363 {
        7549
    } else if x == 11364 {
        637
    } else if x >= 11367 && x <= 11371 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 11373 {
        593
    } else if x == 11374 {
        625
    } else if x == 11375 {
        592
    } else if x == 11376 {
        594
    } else if x == 11378 {
        11379
    } else if x == 11381 {
        11382
    } else {
        x
    }
}

fn lowerbbaa(x: usize) -> (r: usize)
    ensures r == s_lowerbbaa(x)
{
    proof { reveal(s_lowerbbaa); }
    if x == 11362 {
        619
    } else if x == 11363 {
        7549
    } else if x == 11364 {
        637
    } else if x >= 11367 && x <= 11371 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 11373 {
        593
    } else if x == 11374 {
        625
    } else if x == 11375 {
        592
    } else if x == 11376 {
        594
    } else if x == 11378 {
        11379
    } else if x == 11381 {
        11382
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbbab(x: usize) -> usize
{
    if x >= 11390 && x <= 11391 {
        (x - 10815) as usize
    } else if x >= 11392 && x <= 11490 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 11499 && x <= 11501 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 11506 {
        11507
    } else if x >= 42560 && x <= 42604 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42624 && x <= 42650 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42786 && x <= 42798 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42802 && x <= 42862 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42873 && x <= 42875 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 42877 {
        7545
    } else if x >= 42878 && x <= 42886 && x % 2 == 0 {
        (x + 1) as usize
    } else {
        x
    }
}

fn lowerbbab(x: usize) -> (r: usize)
    ensures r == s_lowerbbab(x)
{
    proof { reveal(s_lowerbbab); }
    if x >= 11390 && x <= 11391 {
        (x - 10815) as usize
    } else if x >= 11392 && x <= 11490 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 11499 && x <= 11501 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 11506 {
        11507
    } else if x >= 42560 && x <= 42604 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42624 && x <= 42650 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42786 && x <= 42798 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42802 && x <= 42862 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42873 && x <= 42875 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 42877 {
        7545
    } else if x >= 42878 && x <= 42886 && x % 2 == 0 {
        (x + 1) as usize
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbba(x: usize) -> usize
{
    if x < 11390 {
        s_lowerbbaa(x)
    } else {
        s_lowerbbab(x)
    }
}

fn lowerbba(x: usize) -> (r: usize)
    ensures r == s_lowerbba(x)
{
    proof { reveal(s_lowerbba); }
    if x < 11390 {
        lowerbbaa(x)
    } else {
        lowerbbab(x)
    }
}

#[verifier::opaque]
spec fn s_lowerbbba(x: usize) -> usize
{
    if x == 42891 {
        42892
    } else if x == 42893 {
        613
    } else if x >= 42896 && x <= 42898 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42902 && x <= 42920 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 42922 {
        614
    } else if x == 42923 {
        604
    } else if x == 42924 {
        609
    } else if x == 42925 {
        620
    } else if x == 42926 {
        618
    } else if x == 42928 {
        670
    } else if x == 42929 {
        647
    } else {
        x
    }
}

fn lowerbbba(x: usize) -> (r: usize)
    ensures r == s_lowerbbba(x)
{
    proof { reveal(s_lowerbbba); }
    if x == 42891 {
        42892
    } else if x == 42893 {
        613
    } else if x >= 42896 && x <= 42898 && x % 2 == 0 {
        (x + 1) as usize
    } else if x >= 42902 && x <= 42920 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 42922 {
        614
    } else if x == 42923 {
        604
    } else if x == 42924 {
        609
    } else if x == 42925 {
        620
    } else if x == 42926 {
        618
    } else if x == 42928 {
        670
    } else if x == 42929 {
        647
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbbbb(x: usize) -> usize
{
    if x == 42930 {
        669
    } else if x == 42931 {
        43859
    } else if x >= 42932 && x <= 42946 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 42948 {
        42900
    } else if x == 42949 {
        642
    } else if x == 42950 {
        7566
    } else if x >= 42951 && x <= 42953 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 42960 {
        42961
    } else if x >= 42966 && x <= 42968 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 42997 {
        42998
    } else if x >= 65313 && x <= 65338 {
        (x + 32) as usize
    } else {
        x
    }
}

fn lowerbbbb(x: usize) -> (r: usize)
    ensures r == s_lowerbbbb(x)
{
    proof { reveal(s_lowerbbbb); }
    if x == 42930 {
        669
    } else if x == 42931 {
        43859
    } else if x >= 42932 && x <= 42946 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 42948 {
        42900
    } else if x == 42949 {
        642
    } else if x == 42950 {
        7566
    } else if x >= 42951 && x <= 42953 && x % 2 == 1 {
        (x + 1) as usize
    } else if x == 42960 {
        42961
    } else if x >= 42966 && x <= 42968 && x % 2 == 0 {
        (x + 1) as usize
    } else if x == 42997 {
        42998
    } else if x >= 65313 && x <= 65338 {
        (x + 32) as usize
    } else {
        x
    }
}

#[verifier::opaque]
spec fn s_lowerbbb(x: usize) -> usize
{
    if x < 42930 {
        s_lowerbbba(x)
    } else {
        s_lowerbbbb(x)
    }
}

fn lowerbbb(x: usize) -> (r: usize)
    ensures r == s_lowerbbb(x)
{
    proof { reveal(s_lowerbbb); }
    if x < 42930 {
        lowerbbba(x)
    } else {
        lowerbbbb(x)
    }
}

#[verifier::opaque]
spec fn s_lowerbb(x: usize) -> usize
{
    if x < 42891 {
        s_lowerbba(x)
    } else {
        s_lowerbbb(x)
    }
}

fn lowerbb(x: usize) -> (r: usize)
    ensures r == s_lowerbb(x)
{
    proof { reveal(s_lowerbb); }
    if x < 42891 {
        lowerbba(x)
    } else {
        lowerbbb(x)
    }
}

#[verifier::opaque]
spec fn s_lowerb(x: usize) -> usize
{
    if x < 11362 {
        s_lowerba(x)
    } else {
        s_lowerbb(x)
    }
}

fn lowerb(x: usize) -> (r: usize)
    ensures r == s_lowerb(x)
{
    proof { reveal(s_lowerb); }
    if x < 11362 {
        lowerba(x)
    } else {
        lowerbb(x)
    }
}

#[verifier::opaque]
spec fn s_lower(x: usize) -> usize
{
    if x < 1329 {
        s_lowera(x)
    } else {
        s_lowerb(x)
    }
}

fn lower(x: usize) -> (r: usize)
    ensures r == s_lower(x)
{
    proof { reveal(s_lower); }
    if x < 1329 {
        lowera(x)
    } else {
        lowerb(x)
    }
}

#[verifier::opaque]
spec fn s_row(k: Seq<usize>, old: Seq<u8>, x: usize, double: bool, j: usize, v: Seq<u8>) -> Seq<u8>
    decreases 4294967295int - j
{
    if j > s_nu(k) || j >= 4294967295 {
        v
    } else {
        let prev = s_sub(j,1);
        let unit = s_u(k,prev);
        let ok = if x == 42 { s_b(old,j) == 1 || (j > 0 && s_b(v,prev) == 1 && (if double { unit != 10 } else { unit != 47 })) } else { j > 0 && s_b(old,prev) == 1 && (if x == 63 { unit != 47 } else { unit == x }) };
        let bit = if ok { 1u8 } else { 0u8 };
        s_row(k,old,x,double,s_add(j,1),s_put(v,bit))
    }
}

#[verifier::loop_isolation(false)]
fn row(k: &Vec<usize>, old: &Vec<u8>, mut x: usize, mut double: bool, mut j: usize, mut v: Vec<u8>) -> (r: Vec<u8>)
    ensures r@ == s_row(k@, old@, x, double, j, v@)
{
    let ghost answer = s_row(k@, old@, x, double, j, v@);
    loop
        invariant
            answer == s_row(k@, old@, x, double, j, v@),
        decreases 4294967295int - j
    {
        proof { reveal(s_row); }
        if j > k.len() || j >= 4294967295 {
            return v;
        } else {
            let prev = sub(j,1);
            let unit = u(k,prev);
            let ok = if x == 42 { b(old,j) == 1 || (j > 0 && b(&v,prev) == 1 && (if double { unit != 10 } else { unit != 47 })) } else { j > 0 && b(old,prev) == 1 && (if x == 63 { unit != 47 } else { unit == x }) };
            let bit = if ok { 1u8 } else { 0u8 };
            v.push(bit);
            j = (j + 1) as usize;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_row_end(k: Seq<usize>, prev: Seq<u8>) -> bool
{
    s_b(prev,s_nu(k)) == 1 || (s_nu(k) > 0 && s_u(k,s_sub(s_nu(k),1)) == 10 && s_b(prev,s_sub(s_nu(k),1)) == 1)
}

fn row_end(k: &Vec<usize>, prev: &Vec<u8>) -> (r: bool)
    ensures r == s_row_end(k@,prev@)
{
    proof { reveal(s_row_end); }
    b(prev,nu(k)) == 1 || (nu(k) > 0 && u(k,sub(nu(k),1)) == 10 && b(prev,sub(nu(k),1)) == 1)
}

// Called at a token boundary. Only a final slash and exactly two stars
// can end the glob with LIT('/') DSTAR. Each earlier token consumes >= 1 unit.
spec fn s_root_suffix(g: Seq<usize>, i: usize) -> bool {
    i > 0 && s_sub(s_nu(g),i) == 3 && s_u(g,i) == 47
        && s_u(g,s_add(i,1)) == 42 && s_u(g,s_add(i,2)) == 42
}

fn root_suffix(g: &Vec<usize>, i: usize) -> (r: bool)
    ensures r == s_root_suffix(g@,i)
{
    i > 0 && sub(nu(g),i) == 3 && u(g,i) == 47
        && u(g,add(i,1)) == 42 && u(g,add(i,2)) == 42
}

#[verifier::opaque]
spec fn s_tokens(g: Seq<usize>, k: Seq<usize>, i: usize, prev: Seq<u8>) -> bool
{
    if i >= s_nu(g) {
        s_row_end(k,prev)
    } else {
        false
    }
}

fn tokens(g: &Vec<usize>, k: &Vec<usize>, i: usize, prev: &Vec<u8>) -> (r: bool)
    ensures r == s_tokens(g@, k@, i, prev@)
{
    proof { reveal(s_tokens); }
    if i >= nu(g) {
        row_end(k,prev)
    } else {
        false
    }
}

#[verifier::opaque]
spec fn s_globscan(g: Seq<usize>, k: Seq<usize>, i: usize, v: Seq<u8>) -> bool
    decreases 4294967295int - i
{
    if i >= s_nu(g) || i >= 4294967294 {
        s_tokens(g,k,i,v)
    } else if s_root_suffix(g,i) && s_row_end(k,v) {
        true
    } else {
        let x = s_u(g,i);
        let double = x == 42 && s_u(g,s_add(i,1)) == 42;
        let j = if double { s_add(i,2) } else { s_add(i,1) };
        let w = s_row(k,v,x,double,0,s_empty());
        s_globscan(g,k,j,w)
    }
}

#[verifier::loop_isolation(false)]
fn globscan(g: &Vec<usize>, k: &Vec<usize>, mut i: usize, mut v: Vec<u8>) -> (r: bool)
    ensures r == s_globscan(g@, k@, i, v@)
{
    let ghost answer = s_globscan(g@, k@, i, v@);
    loop
        invariant
            answer == s_globscan(g@, k@, i, v@),
        decreases 4294967295int - i
    {
        proof { reveal(s_globscan); }
        if i >= nu(g) || i >= 4294967294 {
            return tokens(g,k,i,&v);
        } else if root_suffix(g,i) && row_end(k,&v) {
            return true;
        } else {
            let x = u(g,i);
            let double = x == 42 && u(g,add(i,1)) == 42;
            let j = if double { add(i,2) } else { add(i,1) };
            let w = row(k,&v,x,double,0,Vec::with_capacity(add(nu(k),1)));
            let next = (j, w,);
            i = next.0;
            v = next.1;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_matches(g: Seq<u8>, k: Seq<usize>) -> bool
{
    let (_,_,_,pattern) = s_key(g);
    s_globscan(pattern,k,0,s_one(1))
}

fn matches(g: &Vec<u8>, k: &Vec<usize>) -> (r: bool)
    ensures r == s_matches(g@, k@)
{
    proof { reveal(s_matches); }
    let (_,_,_,pattern) = key(g);
    globscan(&pattern,k,0,one(1))
}

#[verifier::opaque]
spec fn s_any(list: Seq<Seq<u8>>, k: Seq<usize>, i: usize, safe: bool) -> bool
    decreases 4294967295int - i
{
    if i >= s_size(list) || i >= 4294967295 {
        false
    } else {
        let a = s_entry(list,i);
        let hit = if safe { s_exact(a,k) } else { s_matches(a,k) };
        if hit {
            true
        } else {
            s_any(list,k,s_add(i,1),safe)
        }
    }
}

#[verifier::loop_isolation(false)]
fn any(list: &Vec<Vec<u8>>, k: &Vec<usize>, mut i: usize, mut safe: bool) -> (r: bool)
    ensures r == s_any(list.deep_view(), k@, i, safe)
{
    let ghost answer = s_any(list.deep_view(), k@, i, safe);
    loop
        invariant
            answer == s_any(list.deep_view(), k@, i, safe),
        decreases 4294967295int - i
    {
        proof { reveal(s_any); }
        if i >= size(list) || i >= 4294967295 {
            return false;
        } else {
            let a = entry(list,i);
            let hit = if safe { exact(&a,k) } else { matches(&a,k) };
            if hit {
                return true;
            } else {
                let next = (add(i,1),);
                i = next.0;
                continue;
            }
        }
    }
}

#[verifier::opaque]
spec fn s_exact(a: Seq<u8>, k: Seq<usize>) -> bool
{
    let (_,_,_,v) = s_key(a);
    s_same(v,k,0)
}

fn exact(a: &Vec<u8>, k: &Vec<usize>) -> (r: bool)
    ensures r == s_exact(a@, k@)
{
    proof { reveal(s_exact); }
    let (_,_,_,v) = key(a);
    same(&v,k,0)
}

#[verifier::opaque]
spec fn s_same(v: Seq<usize>, k: Seq<usize>, i: usize) -> bool
    decreases 4294967295int - i
{
    if s_nu(v) != s_nu(k) {
        false
    } else if i >= s_nu(v) || i >= 4294967295 {
        true
    } else if s_u(v,i) != s_u(k,i) {
        false
    } else {
        s_same(v,k,s_add(i,1))
    }
}

#[verifier::loop_isolation(false)]
fn same(v: &Vec<usize>, k: &Vec<usize>, mut i: usize) -> (r: bool)
    ensures r == s_same(v@, k@, i)
{
    let ghost answer = s_same(v@, k@, i);
    loop
        invariant
            answer == s_same(v@, k@, i),
        decreases 4294967295int - i
    {
        proof { reveal(s_same); }
        if nu(v) != nu(k) {
            return false;
        } else if i >= nu(v) || i >= 4294967295 {
            return true;
        } else if u(v,i) != u(k,i) {
            return false;
        } else {
            let next = (add(i,1),);
            i = next.0;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_safeentry(a: Seq<u8>, i: usize) -> bool
    decreases 4294967295int - i
{
    if i >= s_n(a) || i >= 4294967295 {
        true
    } else {
        let x = s_b(a,i);
        if x < 32 || x > 126 || (x >= 65 && x <= 90) {
            false
        } else {
            s_safeentry(a,s_add(i,1))
        }
    }
}

#[verifier::loop_isolation(false)]
fn safeentry(a: &Vec<u8>, mut i: usize) -> (r: bool)
    ensures r == s_safeentry(a@, i)
{
    let ghost answer = s_safeentry(a@, i);
    loop
        invariant
            answer == s_safeentry(a@, i),
        decreases 4294967295int - i
    {
        proof { reveal(s_safeentry); }
        if i >= n(a) || i >= 4294967295 {
            return true;
        } else {
            let x = b(a,i);
            if x < 32 || x > 126 || (x >= 65 && x <= 90) {
                return false;
            } else {
                let next = (add(i,1),);
                i = next.0;
                continue;
            }
        }
    }
}

#[verifier::opaque]
spec fn s_validrule(a: Seq<u8>, safe: bool) -> bool
{
    if safe {
        s_safeentry(a,0)
    } else {
        let (valid,_,_,_) = s_key(a);
        valid
    }
}

fn validrule(a: &Vec<u8>, safe: bool) -> (r: bool)
    ensures r == s_validrule(a@, safe)
{
    proof { reveal(s_validrule); }
    if safe {
        safeentry(a,0)
    } else {
        let (valid,_,_,_) = key(a);
        valid
    }
}

#[verifier::opaque]
spec fn s_readlist(a: Seq<u8>, i: usize, count: usize, safe: bool, limit: bool, bad: bool, list: Seq<Seq<u8>>) -> (usize,bool,bool,Seq<Seq<u8>>)
    decreases count
{
    if count == 0 {
        (i,limit,bad,list)
    } else if i == 0 || i > 4294901758 || s_add(i,2) > s_n(a) {
        (0,false,false,s_nil())
    } else {
        let len = s_word(a,i);
        let j = s_add(i,2);
        let end = s_add(j,len);
        if end > s_n(a) {
            (0,false,false,s_nil())
        } else {
            let item = s_copy(a,j,end,s_empty());
            let invalid = bad || !s_validrule(item,safe);
            let over = limit || len > 256;
            s_readlist(a,end,s_sub(count,1),safe,over,invalid,s_insert(list,item))
        }
    }
}

#[verifier::loop_isolation(false)]
fn readlist(a: &Vec<u8>, mut i: usize, mut count: usize, mut safe: bool, mut limit: bool, mut bad: bool, mut list: Vec<Vec<u8>>) -> (r: (usize,bool,bool,Vec<Vec<u8>>))
    ensures (r.0, r.1, r.2, r.3.deep_view()) == s_readlist(a@, i, count, safe, limit, bad, list.deep_view())
{
    let ghost answer = s_readlist(a@, i, count, safe, limit, bad, list.deep_view());
    loop
        invariant
            answer == s_readlist(a@, i, count, safe, limit, bad, list.deep_view()),
        decreases count
    {
        proof { reveal(s_readlist); }
        if count == 0 {
            return (i,limit,bad,list);
        } else if i == 0 || i > 4294901758 || add(i,2) > n(a) {
            return (0,false,false,nil());
        } else {
            let len = word(a,i);
            let j = add(i,2);
            let end = add(j,len);
            if end > n(a) {
                return (0,false,false,nil());
            } else {
                let item = copy(a,j,end,empty());
                let invalid = bad || !validrule(&item,safe);
                let over = limit || len > 256;
                let next = (end, sub(count,1), over, invalid, insert(list,item),);
                i = next.0;
                count = next.1;
                limit = next.2;
                bad = next.3;
                list = next.4;
                continue;
            }
        }
    }
}

#[verifier::opaque]
spec fn s_listat(a: Seq<u8>, i: usize, safe: bool) -> (usize,bool,bool,Seq<Seq<u8>>)
{
    if i == 0 || i > 4294901758 || s_add(i,2) > s_n(a) {
        (0,false,false,s_nil())
    } else {
        let count = s_word(a,i);
        s_readlist(a,s_add(i,2),count,safe,safe && count > 32,false,s_nil())
    }
}

fn listat(a: &Vec<u8>, i: usize, safe: bool) -> (r: (usize,bool,bool,Vec<Vec<u8>>))
    ensures (r.0, r.1, r.2, r.3.deep_view()) == s_listat(a@, i, safe)
{
    proof { reveal(s_listat); }
    if i == 0 || i > 4294901758 || add(i,2) > n(a) {
        (0,false,false,nil())
    } else {
        let count = word(a,i);
        readlist(a,add(i,2),count,safe,safe && count > 32,false,nil())
    }
}

#[verifier::opaque]
spec fn s_slash(p: Seq<u8>, i: usize) -> usize
    decreases 4294967295int - i
{
    if i >= s_n(p) || i >= 4294967295 || s_b(p,i) == 47 {
        i
    } else {
        s_slash(p,s_add(i,1))
    }
}

#[verifier::loop_isolation(false)]
fn slash(p: &Vec<u8>, mut i: usize) -> (r: usize)
    ensures r == s_slash(p@, i)
{
    let ghost answer = s_slash(p@, i);
    loop
        invariant
            answer == s_slash(p@, i),
        decreases 4294967295int - i
    {
        proof { reveal(s_slash); }
        if i >= n(p) || i >= 4294967295 || b(p,i) == 47 {
            return i;
        } else {
            let next = (add(i,1),);
            i = next.0;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_popstart(a: Seq<u8>, i: usize) -> usize
    decreases i
{
    if i == 0 || s_b(a,s_sub(i,1)) == 47 {
        s_sub(i,1)
    } else {
        s_popstart(a,s_sub(i,1))
    }
}

#[verifier::loop_isolation(false)]
fn popstart(a: &Vec<u8>, mut i: usize) -> (r: usize)
    ensures r == s_popstart(a@, i)
{
    let ghost answer = s_popstart(a@, i);
    loop
        invariant
            answer == s_popstart(a@, i),
        decreases i
    {
        proof { reveal(s_popstart); }
        if i == 0 || b(a,sub(i,1)) == 47 {
            return sub(i,1);
        } else {
            let next = (sub(i,1),);
            i = next.0;
            continue;
        }
    }
}

#[verifier::opaque]
spec fn s_canon(p: Seq<u8>, i: usize, c: Seq<u8>) -> (bool,Seq<u8>)
    decreases 4294967295int - i
{
    if i >= s_n(p) || i >= 4294967295 {
        if s_n(c) == 0 {
            (true,s_one(47))
        } else {
            (true,c)
        }
    } else {
        let j = s_slash(p,i);
        let len = s_sub(j,i);
        let next = s_add(j,1);
        let dot = s_b(p,i) == 46;
        if next <= i || next > 4294967295 {
            (false,s_empty())
        } else if len == 0 || (len == 1 && dot) {
            s_canon(p,next,c)
        } else if len == 2 && dot && s_b(p,s_add(i,1)) == 46 {
            if s_n(c) == 0 {
                (false,s_empty())
            } else {
                let pos = s_popstart(c,s_n(c));
                s_canon(p,next,s_cut(c,pos))
            }
        } else {
            let w = s_copy(p,i,j,s_put(c,47));
            s_canon(p,next,w)
        }
    }
}

#[verifier::loop_isolation(false)]
fn canon(p: &Vec<u8>, mut i: usize, mut c: Vec<u8>) -> (r: (bool,Vec<u8>))
    ensures (r.0, r.1@) == s_canon(p@, i, c@)
{
    let ghost answer = s_canon(p@, i, c@);
    loop
        invariant
            answer == s_canon(p@, i, c@),
        decreases 4294967295int - i
    {
        proof { reveal(s_canon); }
        if i >= n(p) || i >= 4294967295 {
            if n(&c) == 0 {
                return (true,one(47));
            } else {
                return (true,c);
            }
        } else {
            let j = slash(p,i);
            let len = sub(j,i);
            let next = add(j,1);
            let dot = b(p,i) == 46;
            if next <= i || next > 4294967295 {
                return (false,empty());
            } else if len == 0 || (len == 1 && dot) {
                let next = (next,);
                i = next.0;
                continue;
            } else if len == 2 && dot && b(p,add(i,1)) == 46 {
                if n(&c) == 0 {
                    return (false,empty());
                } else {
                    let pos = popstart(&c,n(&c));
                    let next = (next, cut(c,pos),);
                    i = next.0;
                    c = next.1;
                    continue;
                }
            } else {
                let w = copy(p,i,j,put(c,47));
                let next = (next, w,);
                i = next.0;
                c = next.1;
                continue;
            }
        }
    }
}

#[verifier::opaque]
spec fn s_prot(k: Seq<usize>, pr: Seq<Seq<u8>>, safe: Seq<Seq<u8>>) -> bool
{
    (!s_any(safe,k,0,true) && s_any(pr,k,0,false))
}

fn prot(k: &Vec<usize>, pr: &Vec<Vec<u8>>, safe: &Vec<Vec<u8>>) -> (r: bool)
    ensures r == s_prot(k@, pr.deep_view(), safe.deep_view())
{
    proof { reveal(s_prot); }
    (!any(safe,k,0,true) && any(pr,k,0,false))
}

#[verifier::opaque]
spec fn s_verdict(k: Seq<usize>, raw: Seq<usize>, pr: Seq<Seq<u8>>, safe: Seq<Seq<u8>>, gd: Seq<Seq<u8>>, ov: Seq<Seq<u8>>, allow: Seq<Seq<u8>>, deny: Seq<Seq<u8>>) -> u8
{
    if s_prot(k,pr,safe) || s_prot(raw,pr,safe) {
        5
    } else if s_any(deny,k,0,false) {
        if s_size(allow) != 0 { 7 } else { 8 }
    } else if s_any(gd,k,0,false) && !s_any(ov,k,0,false) {
        8
    } else if s_size(allow) != 0 && !s_any(allow,k,0,false) {
        6
    } else {
        0
    }
}

fn verdict(k: &Vec<usize>, raw: &Vec<usize>, pr: &Vec<Vec<u8>>, safe: &Vec<Vec<u8>>, gd: &Vec<Vec<u8>>, ov: &Vec<Vec<u8>>, allow: &Vec<Vec<u8>>, deny: &Vec<Vec<u8>>) -> (r: u8)
    ensures r == s_verdict(k@, raw@, pr.deep_view(), safe.deep_view(), gd.deep_view(), ov.deep_view(), allow.deep_view(), deny.deep_view()),
        justified(k@,raw@,(pr.deep_view(),safe.deep_view(),gd.deep_view(),ov.deep_view(),allow.deep_view(),deny.deep_view()),r == 0),
        server_priority(k@,raw@,(pr.deep_view(),safe.deep_view(),gd.deep_view(),ov.deep_view(),allow.deep_view(),deny.deep_view()),r)
{
    proof { reveal(s_verdict); }
    if prot(k,pr,safe) || prot(raw,pr,safe) {
        5
    } else if any(deny,k,0,false) {
        if size(allow) != 0 { 7 } else { 8 }
    } else if any(gd,k,0,false) && !any(ov,k,0,false) {
        8
    } else if size(allow) != 0 && !any(allow,k,0,false) {
        6
    } else {
        0
    }
}

#[verifier::opaque]
spec fn s_refusal(code: u8) -> Seq<u8>
{
    s_pair(s_put(s_one(0),code),0)
}

fn refusal(code: u8) -> (r: Vec<u8>)
    ensures r@ == s_refusal(code),
        r@.len() == 4, r@[0] == 0, r@[1] == code
{
    proof { reveal(s_refusal); }
    pair(put(one(0),code),0)
}

#[verifier::opaque]
spec fn s_evaluate(p: Seq<u8>, pr: Seq<Seq<u8>>, safe: Seq<Seq<u8>>, gd: Seq<Seq<u8>>, ov: Seq<Seq<u8>>, allow: Seq<Seq<u8>>, deny: Seq<Seq<u8>>) -> Seq<u8>
{
    if s_b(p,0) != 47 {
        s_refusal(1)
    } else {
        let (valid,_,wild,raw) = s_key(p);
        if !valid {
            s_refusal(2)
        } else if wild {
            s_refusal(3)
        } else {
            let (ok,c) = s_canon(p,1,s_empty());
            if !ok {
                s_refusal(4)
            } else {
                let (_,_,_,k) = s_key(c);
                let code = s_verdict(k,raw,pr,safe,gd,ov,allow,deny);
                let head = s_pair(s_put(s_one(0),code),s_n(c));
                s_copy(c,0,s_n(c),head)
            }
        }
    }
}

fn evaluate(p: &Vec<u8>, pr: &Vec<Vec<u8>>, safe: &Vec<Vec<u8>>, gd: &Vec<Vec<u8>>, ov: &Vec<Vec<u8>>, allow: &Vec<Vec<u8>>, deny: &Vec<Vec<u8>>) -> (r: Vec<u8>)
    ensures r@ == s_evaluate(p@, pr.deep_view(), safe.deep_view(), gd.deep_view(), ov.deep_view(), allow.deep_view(), deny.deep_view()),
        path_safe(p@,(pr.deep_view(),safe.deep_view(),gd.deep_view(),ov.deep_view(),allow.deep_view(),deny.deep_view()),r@)
{
    proof { reveal(s_evaluate); }
    if b(p,0) != 47 {
        refusal(1)
    } else {
        let (valid,_,wild,raw) = key(p);
        if !valid {
            refusal(2)
        } else if wild {
            refusal(3)
        } else {
            let (ok,c) = canon(p,1,empty());
            if !ok {
                refusal(4)
            } else {
                let (_,_,_,k) = key(&c);
                let code = verdict(&k,&raw,pr,safe,gd,ov,allow,deny);
                let head = pair(put(one(0),code),n(&c));
                copy(&c,0,n(&c),head)
            }
        }
    }
}

#[verifier::opaque]
spec fn s_policy(a: Seq<u8>, p: Seq<u8>, i: usize) -> Seq<u8>
{
    let (j,l1,b1,pr) = s_listat(a,i,false);
    let (k,l2,b2,safe) = s_listat(a,j,true);
    let (m,l3,b3,gd) = s_listat(a,k,false);
    let (o,l4,b4,ov) = s_listat(a,m,false);
    let (q,l5,b5,allow) = s_listat(a,o,false);
    let (end,l6,b6,deny) = s_listat(a,q,false);
    let count = s_add(s_add(s_size(pr),s_size(gd)),s_add(s_size(ov),s_add(s_size(allow),s_size(deny))));
    if end == 0 || end != s_n(a) {
        s_one(1)
    } else if s_n(p) > 4096 || count > 256 || l1 || l2 || l3 || l4 || l5 || l6 {
        s_one(3)
    } else if b1 || b2 || b3 || b4 || b5 || b6 {
        s_one(4)
    } else {
        s_evaluate(p,pr,safe,gd,ov,allow,deny)
    }
}

fn policy(a: &Vec<u8>, p: &Vec<u8>, i: usize) -> (r: Vec<u8>)
    ensures r@ == s_policy(a@, p@, i),
        policy_safe(a@,p@,i,r@)
{
    proof { reveal(s_policy); }
    let (j,l1,b1,pr) = listat(a,i,false);
    let (k,l2,b2,safe) = listat(a,j,true);
    let (m,l3,b3,gd) = listat(a,k,false);
    let (o,l4,b4,ov) = listat(a,m,false);
    let (q,l5,b5,allow) = listat(a,o,false);
    let (end,l6,b6,deny) = listat(a,q,false);
    let count = add(add(size(&pr),size(&gd)),add(size(&ov),add(size(&allow),size(&deny))));
    if end == 0 || end != n(a) {
        one(1)
    } else if n(p) > 4096 || count > 256 || l1 || l2 || l3 || l4 || l5 || l6 {
        one(3)
    } else if b1 || b2 || b3 || b4 || b5 || b6 {
        one(4)
    } else {
        evaluate(p,&pr,&safe,&gd,&ov,&allow,&deny)
    }
}

#[verifier::opaque]
pub closed spec fn s_gate(a: Seq<u8>) -> Seq<u8>
{
    let op = s_b(a,0);
    let end = s_add(3,s_word(a,1));
    if op < 1 || op > 3 {
        s_one(2)
    } else if end > s_n(a) {
        s_one(1)
    } else {
        let p = s_copy(a,3,end,s_empty());
        if op == 1 {
            s_policy(a,p,end)
        } else {
            s_command(a,p,end,op)
        }
    }
}

pub fn gate(a: &Vec<u8>) -> (r: Vec<u8>)
    ensures r@ == s_gate(a@),
        security(a@,r@)
{
    proof { reveal(s_gate); }
    let op = b(a,0);
    let end = add(3,word(a,1));
    if op < 1 || op > 3 {
        one(2)
    } else if end > n(a) {
        one(1)
    } else {
        let p = copy(a,3,end,empty());
        if op == 1 {
            policy(a,&p,end)
        } else {
            command(a,&p,end,op)
        }
    }
}

// The security layer constrains observable fields. No reference to s_gate,
// s_policy, s_evaluate, s_verdict, s_command, s_pipeline, s_original or s_aggregate.
type Bytes = Seq<u8>;
type Rules = Seq<Bytes>;
type Policy = (Rules, Rules, Rules, Rules, Rules, Rules);

spec fn status(r: Bytes) -> bool { r.len() > 0 && r[0] == 0 }
spec fn grants(r: Bytes) -> bool { status(r) && r.len() > 1 && r[1] == 0 }
spec fn reads(r: Bytes) -> bool { status(r) && r.len() > 1 && r[1] == 2 }
spec fn decisive(r: Bytes) -> int {
    if r.len() == 8 { r[6] as int * 256 + r[7] as int } else { -1 }
}
spec fn raw_deny(r: Bytes) -> bool {
    status(r) && r.len() == 8 && r[1] == 0 && r[2] == 3 && r[3] == 1
}
spec fn secret_deny(r: Bytes) -> bool {
    raw_deny(r) && r[4] == 0 && r[5] == 0
}
spec fn least_secret(c: Bytes, r: Bytes) -> bool {
    let i = decisive(r);
    0 <= i < c.len() && c[i] == 5 && no_secret(c,i)
}
spec fn all_read(c: Bytes, i: int) -> bool {
    forall|j:int| 0 <= j < i ==> #[trigger] c[j] == 0
}
spec fn no_secret(c: Bytes, i: int) -> bool {
    forall|j:int| 0 <= j < i ==> #[trigger] c[j] != 5
}
spec fn ready(a: Bytes, c: Bytes) -> bool {
    let l = s_lex(a);
    s_key(a).0 && !s_key(a).1 && l.0 == 0 && 0 < l.1 <= 64 && l.2 <= 512 && l.1 == c.len()
}
spec fn original_safe(a: Bytes, c: Bytes, r: Bytes) -> bool {
    &&& r.len() > 0
    &&& (status(r) ==> r.len() == 8 && (r[4] == 0 <==> ready(a,c)))
    &&& (reads(r) ==> ready(a,c) && all_read(c,c.len() as int))
    &&& (ready(a,c) ==> status(r) && (if no_secret(c,c.len() as int) {
            r[3] != 1
        } else { secret_deny(r) && least_secret(c,r) }))
}
spec fn pipeline_safe(a: Bytes, raw: u8, c: Bytes, r: Bytes) -> bool {
    &&& (reads(r) ==> raw != 1 && ready(a,c) && all_read(c,c.len() as int))
    &&& (raw == 1 && status(r) ==> raw_deny(r) &&
        ((!ready(a,c) || no_secret(c,c.len() as int)) ==> decisive(r) == 65535))
    &&& (ready(a,c) && !no_secret(c,c.len() as int) ==> secret_deny(r) && least_secret(c,r))
}
spec fn wire_safe(a: Bytes, cmd: Bytes, i: usize, r: Bytes) -> bool {
    let j = s_add(i,3);
    let count = s_word(a,s_add(i,1));
    if s_b(a,i) > 1 || s_add(j,count) != s_n(a) || !s_classes(a,j)
        || s_n(cmd) > 24576 || count > 64 {
        !reads(r) && !status(r)
    } else {
        pipeline_safe(cmd,s_b(a,i),s_copy(a,j,s_n(a),s_empty()),r)
    }
}

// A denial needs an applicable blocker. Permission excludes each blocker.
// This relation says nothing about which denial code wins or the path bytes.
spec fn justified(k: Seq<usize>, raw: Seq<usize>, pol: Policy, grant: bool) -> bool {
    let (pr,safe,gd,ov,allow,deny) = pol;
    let hit = s_prot(k,pr,safe) || s_prot(raw,pr,safe);
    let explicit = s_any(deny,k,0,false);
    let global = s_any(gd,k,0,false);
    let exempt = s_any(ov,k,0,false);
    let absent = !s_any(allow,k,0,false);
    &&& (hit ==> !grant)
    &&& (global && !exempt ==> !grant)
    &&& (explicit ==> !grant)
    &&& (grant && s_size(allow) != 0 ==> !absent)
    &&& (!grant && !hit ==> explicit || (global && !exempt) || (s_size(allow) != 0 && absent))
}

// D5 constrains only the observable verdict on a server hit after protection.
// Global lists and allow membership do not occur in the antecedent.
spec fn server_priority(k: Seq<usize>, raw: Seq<usize>, pol: Policy, code: u8) -> bool {
    !s_prot(k,pol.0,pol.1) && !s_prot(raw,pol.0,pol.1) && s_any(pol.5,k,0,false)
        ==> code == (if pol.4.len() > 0 { 7u8 } else { 8u8 })
}

spec fn path_safe(p: Bytes, pol: Policy, r: Bytes) -> bool {
    let raw = s_key(p);
    let canon = s_canon(p,1,s_empty());
    if s_b(p,0) != 47 || !raw.0 || raw.2 || !canon.0 {
        !grants(r)
    } else {
        &&& justified(s_key(canon.1).3,raw.3,pol,grants(r))
        &&& status(r) && r.len() > 1 && server_priority(s_key(canon.1).3,raw.3,pol,r[1])
    }
}

spec fn rules(a: Bytes, p: Bytes, i: usize) -> (bool,Policy) {
    let (j,l1,b1,pr) = s_listat(a,i,false);
    let (k,l2,b2,safe) = s_listat(a,j,true);
    let (m,l3,b3,gd) = s_listat(a,k,false);
    let (o,l4,b4,ov) = s_listat(a,m,false);
    let (q,l5,b5,allow) = s_listat(a,o,false);
    let (end,l6,b6,deny) = s_listat(a,q,false);
    let count = s_add(s_add(s_size(pr),s_size(gd)),s_add(s_size(ov),s_add(s_size(allow),s_size(deny))));
    (end != 0 && end == s_n(a) && s_n(p) <= 4096 && count <= 256
        && !(l1 || l2 || l3 || l4 || l5 || l6 || b1 || b2 || b3 || b4 || b5 || b6),
        (pr,safe,gd,ov,allow,deny))
}
spec fn policy_safe(a: Bytes, p: Bytes, i: usize, r: Bytes) -> bool {
    let parsed = rules(a,p,i);
    if parsed.0 { path_safe(p,parsed.1,r) } else { !grants(r) }
}
spec fn endpoint(a: Bytes) -> usize { s_add(3,s_word(a,1)) }
spec fn payload(a: Bytes) -> Bytes { s_copy(a,3,endpoint(a),s_empty()) }
pub closed spec fn security(a: Seq<u8>, r: Seq<u8>) -> bool {
    let op = s_b(a,0);
    let i = endpoint(a);
    &&& (op == 1 ==> (if i > s_n(a) { !grants(r) } else { policy_safe(a,payload(a),i,r) }))
    &&& (op == 3 ==> (if i > s_n(a) { !reads(r) && !status(r) } else { wire_safe(a,payload(a),i,r) }))
}

spec fn prefix(old: Rules, new: Rules) -> bool {
    &&& old.len() <= new.len() <= 256
    &&& forall|j:int| 0 <= j < old.len() ==> #[trigger] old[j] == new[j]
}

proof fn any_extension(a: Rules, z: Rules, k: Seq<usize>, i: usize)
    requires prefix(a,z)
    ensures s_any(a,k,i,false) ==> s_any(z,k,i,false)
    decreases 4294967295int - i
{
    reveal(s_any);
    if i < s_size(a) && i < 4294967295 {
        assert(a[i as int] == z[i as int]);
        any_extension(a,z,k,s_add(i,1));
    }
}

spec fn extended(p: Policy, q: Policy) -> bool {
    &&& prefix(p.0,q.0)
    &&& p.1 == q.1
    &&& prefix(p.2,q.2)
    &&& p.3 == q.3
    &&& p.4 == q.4
    &&& prefix(p.5,q.5)
}

proof fn path_extension(p: Bytes, a: Policy, z: Policy, x: Bytes, y: Bytes)
    requires extended(a,z), path_safe(p,a,x), path_safe(p,z,y), grants(y)
    ensures grants(x)
{
    reveal(s_prot);
    let raw = s_key(p).3;
    let k = s_key(s_canon(p,1,s_empty()).1).3;
    any_extension(a.0,z.0,k,0);
    any_extension(a.0,z.0,raw,0);
    any_extension(a.2,z.2,k,0);
    any_extension(a.5,z.5,k,0);
}

spec fn valid_path_frame(a: Bytes) -> bool {
    s_b(a,0) == 1 && endpoint(a) <= s_n(a) && rules(a,payload(a),endpoint(a)).0
}
spec fn lists(a: Bytes) -> Policy { rules(a,payload(a),endpoint(a)).1 }

proof fn i1_protected(a: Bytes, r: Bytes)
    requires security(a,r), valid_path_frame(a)
    ensures
        s_prot(s_key(payload(a)).3,lists(a).0,lists(a).1) ==> !grants(r),
        s_prot(s_key(s_canon(payload(a),1,s_empty()).1).3,lists(a).0,lists(a).1) ==> !grants(r)
{
}

proof fn i2_monotone(a: Bytes, z: Bytes, x: Bytes, y: Bytes)
    requires
        security(a,x), security(z,y), valid_path_frame(a), valid_path_frame(z),
        payload(a) == payload(z), extended(lists(a),lists(z))
    ensures grants(y) ==> grants(x)
{
    if grants(y) {
        path_extension(payload(a),lists(a),lists(z),x,y);
    }
}

proof fn i2_server_priority(a: Bytes, r: Bytes)
    requires
        security(a,r), valid_path_frame(a),
        s_b(payload(a),0) == 47, s_key(payload(a)).0, !s_key(payload(a)).2,
        s_canon(payload(a),1,s_empty()).0,
        !s_prot(s_key(payload(a)).3,lists(a).0,lists(a).1),
        !s_prot(s_key(s_canon(payload(a),1,s_empty()).1).3,lists(a).0,lists(a).1),
        s_any(lists(a).5,s_key(s_canon(payload(a),1,s_empty()).1).3,0,false)
    ensures
        status(r), r.len() > 1,
        lists(a).4.len() > 0 ==> r[1] == 7,
        lists(a).4.len() == 0 ==> r[1] == 8
{
}

spec fn class_bytes(a: Bytes) -> Bytes {
    s_copy(a,s_add(endpoint(a),3),s_n(a),s_empty())
}

spec fn valid_pipeline_frame(a: Bytes) -> bool {
    let i = endpoint(a);
    let count = s_word(a,s_add(i,1));
    let j = s_add(i,3);
    s_b(a,0) == 3 && i <= s_n(a) && s_b(a,i) <= 1 && s_add(j,count) == s_n(a)
        && s_classes(a,j) && s_n(payload(a)) <= 24576 && count <= 64
}

proof fn i3_fail_closed(a: Bytes, r: Bytes)
    requires security(a,r), s_b(a,0) == 3, reads(r)
    ensures
        valid_pipeline_frame(a), s_b(a,endpoint(a)) == 0,
        s_key(payload(a)).0, !s_key(payload(a)).1,
        s_lex(payload(a)).0 == 0, s_lex(payload(a)).1 > 0,
        forall|j:int| 0 <= j < class_bytes(a).len() ==> #[trigger] class_bytes(a)[j] == 0
{
}

proof fn i4_raw_dominance(a: Bytes, r: Bytes)
    requires security(a,r), s_b(a,0) == 3, status(r), s_b(a,endpoint(a)) == 1
    ensures valid_pipeline_frame(a), r.len() == 8, r[1] == 0, r[2] == 3, r[3] == 1,
        (!ready(payload(a),class_bytes(a)) || no_secret(class_bytes(a),class_bytes(a).len() as int))
            ==> decisive(r) == 65535
{
}

proof fn i4_secret_dominance(a: Bytes, r: Bytes)
    requires
        security(a,r), valid_pipeline_frame(a), ready(payload(a),class_bytes(a)),
        exists|j:int| 0 <= j < class_bytes(a).len() && #[trigger] class_bytes(a)[j] == 5
    ensures status(r), r.len() == 8, r[1] == 0, r[3] == 1, r[4] == 0,
        r[2] == 3, r[5] == 0, least_secret(class_bytes(a),r)
{
}

// Relate the wire slice primitive to the mathematical half-open interval.
proof fn copy_slice(a: Bytes, i: usize, end: usize, v: Bytes)
    requires i <= end <= a.len() <= 65536
    ensures s_copy(a,i,end,v) == v + a.subrange(i as int,end as int)
    decreases end - i
{
    reveal(s_copy);
    if i < end {
        let j = s_add(i,1);
        copy_slice(a,j,end,v.push(a[i as int]));
        assert(v.push(a[i as int]) + a.subrange(j as int,end as int)
            =~= v + a.subrange(i as int,end as int));
    } else {
        assert(v + a.subrange(i as int,end as int) =~= v);
    }
}

proof fn actual_class_bytes(a: Bytes)
    requires valid_pipeline_frame(a), a.len() <= 65536
    ensures
        class_bytes(a) == a.subrange(endpoint(a) + 3,a.len() as int),
        payload(a) == a.subrange(3,endpoint(a) as int)
{
    reveal(s_word);
    let i = endpoint(a);
    let j = s_add(i,3);
    copy_slice(a,3,i,s_empty());
    copy_slice(a,j,s_n(a),s_empty());
    assert(class_bytes(a) =~= a.subrange(i + 3,a.len() as int));
    assert(payload(a) =~= a.subrange(3,i as int));
}

// Independent reading of section 4. A cell is reachable if the prefix
// splits into an old accepting prefix and a word of this token's language.
spec fn at(row: Bytes, j: int) -> bool {
    0 <= j < row.len() && row[j] == 1
}
spec fn legal(k: Seq<usize>, double: bool, start: int, end: int) -> bool {
    forall|h:int| start <= h < end ==> #[trigger] k[h] != (if double { 10usize } else { 47usize })
}
spec fn accepts(k: Seq<usize>, old: Bytes, x: usize, double: bool, j: int) -> bool {
    if x == 42 {
        exists|h:int| 0 <= h <= j && #[trigger] at(old,h) && legal(k,double,h,j)
    } else {
        j > 0 && at(old,j-1) && (if x == 63 { k[j-1] != 47 } else { k[j-1] == x })
    }
}
proof fn star_split(k: Seq<usize>, old: Bytes, double: bool, j: int)
    requires 0 <= j <= k.len()
    ensures accepts(k,old,42,double,j) == (at(old,j) ||
        (j > 0 && accepts(k,old,42,double,j-1) && k[j-1] != (if double { 10usize } else { 47usize })))
{
    if accepts(k,old,42,double,j) {
        let h = choose|h:int| 0 <= h <= j && #[trigger] at(old,h) && legal(k,double,h,j);
        if h < j {
            assert(k[j-1] != (if double { 10usize } else { 47usize }));
            assert(legal(k,double,h,j-1));
        }
    }
    if at(old,j) {
        assert(legal(k,double,j,j));
    } else if j > 0 && accepts(k,old,42,double,j-1) && k[j-1] != (if double { 10usize } else { 47usize }) {
        let h = choose|h:int| 0 <= h <= j-1 && at(old,h) && legal(k,double,h,j-1);
        assert(legal(k,double,h,j));
    }
}

spec fn row_ok(k: Seq<usize>, old: Bytes, x: usize, double: bool, v: Bytes) -> bool {
    forall|h:int| 0 <= h < v.len() ==> (#[trigger] at(v,h) == accepts(k,old,x,double,h))
}

proof fn row_language(k: Seq<usize>, old: Bytes, x: usize, double: bool, j: usize, v: Bytes)
    requires
        k.len() <= 4096, v.len() == j <= k.len() + 1, row_ok(k,old,x,double,v)
    ensures
        s_row(k,old,x,double,j,v).len() == k.len() + 1,
        row_ok(k,old,x,double,s_row(k,old,x,double,j,v))
    decreases k.len() + 1 - j
{
    reveal(s_row);
    if j <= k.len() {
        let prev = s_sub(j,1);
        let unit = s_u(k,prev);
        if x == 42 {
            star_split(k,old,double,j as int);
            if j > 0 { assert(at(v,j-1) == accepts(k,old,x,double,j-1)); }
        }
        let ok = if x == 42 {
            s_b(old,j) == 1 || (j > 0 && s_b(v,prev) == 1 &&
                (if double { unit != 10 } else { unit != 47 }))
        } else {
            j > 0 && s_b(old,prev) == 1 && (if x == 63 { unit != 47 } else { unit == x })
        };
        assert(ok == accepts(k,old,x,double,j as int));
        let w = v.push(if ok { 1u8 } else { 0u8 });
        assert forall|h:int| 0 <= h < w.len() implies
            (#[trigger] at(w,h) == accepts(k,old,x,double,h)) by {
            if h < j { assert(at(v,h) == accepts(k,old,x,double,h)); }
        }
        row_language(k,old,x,double,s_add(j,1),w);
    }
}

// D1: the ordinary row at the prefix and the full row each get one LF test.
// The prefix row has never been extended by a previous optional suffix.
spec fn end_column(k: Seq<usize>, v: Bytes) -> bool {
    at(v,k.len() as int) || (k.len() > 0 && k[k.len()-1] == 10 && at(v,k.len()-1))
}

proof fn row_end_columns(k: Seq<usize>, v: Bytes)
    requires k.len() <= 4096
    ensures s_row_end(k,v) == end_column(k,v)
{
    reveal(s_row_end);
}

proof fn suffix_shape(g: Seq<usize>, i: usize)
    requires g.len() <= 256
    ensures s_root_suffix(g,i) == (i > 0 && i + 3 == g.len() &&
        g[i as int] == 47 && g[i+1] == 42 && g[i+2] == 42)
{
}

proof fn both_rows(g: Seq<usize>, k: Seq<usize>, i: usize, v: Bytes)
    requires g.len() <= 256, k.len() <= 4096, s_root_suffix(g,i)
    ensures s_globscan(g,k,i,v) == (end_column(k,v) ||
        end_column(k,s_row(k,s_row(k,v,47,false,0,s_empty()),42,true,0,s_empty())))
{
    suffix_shape(g,i);
    let slash_row = s_row(k,v,47,false,0,s_empty());
    let full = s_row(k,slash_row,42,true,0,s_empty());
    row_end_columns(k,v);
    row_end_columns(k,full);
    reveal(s_tokens);
    reveal_with_fuel(s_globscan,3);
    assert(s_globscan(g,k,s_add(i,3),full) == end_column(k,full));
    assert(s_globscan(g,k,s_add(i,1),slash_row) == end_column(k,full));
}

// D3 checks the visited byte in every state, before quote and syntax handling.
proof fn d3_immediate(a: Bytes, i: usize, q: u8, inside: bool, descriptor: bool,
    expand: bool, v: Bytes, seg: usize, start: usize, ns: usize, nt: usize, total: usize)
    requires i < a.len() <= 24576, s_forbidden(a[i as int])
    ensures s_lexscan(a,i,q,inside,descriptor,expand,v,seg,start,ns,nt,total)
        == (12u8,0usize,0usize,seq![0u8,12u8,a[i as int]])
{
    reveal(s_lexscan);
    reveal(s_err);
    reveal(s_one);
    assert(s_put(s_put(s_one(0),12),a[i as int]) =~= seq![0u8,12u8,a[i as int]]);
}

// Every skipped byte in a digit or horizontal-space run is permitted.
proof fn d3_skip(a: Bytes, i: usize, digits: bool)
    requires i <= a.len() <= 24576
    ensures i <= s_skip(a,i,digits) <= a.len(),
        forall|h:int| i <= h < s_skip(a,i,digits) ==> !s_forbidden(#[trigger] a[h])
    decreases a.len() - i
{
    reveal(s_skip);
    if i < a.len() {
        let x = a[i as int];
        if (digits && 48 <= x <= 57) || (!digits && (x == 32 || x == 9)) {
            d3_skip(a,s_add(i,1),digits);
            assert forall|h:int| i <= h < s_skip(a,i,digits) implies !s_forbidden(#[trigger] a[h]) by {
                if h == i { assert(!s_forbidden(x)); }
            }
        }
    }
}

proof fn d3_null_literal(a: Bytes, i: usize)
    requires i <= a.len() <= 24576, s_nullstr(a,i)
    ensures i + 9 <= a.len(),
        forall|h:int| i <= h < i + 9 ==> !s_forbidden(#[trigger] a[h])
{
    reveal(s_nullstr);
    assert forall|h:int| i <= h < i + 9 implies !s_forbidden(#[trigger] a[h]) by {
        assert(h == i || h == i+1 || h == i+2 || h == i+3 || h == i+4 ||
            h == i+5 || h == i+6 || h == i+7 || h == i+8);
    }
}

proof fn d3_redir(a: Bytes, s: usize, fd: bool)
    requires s <= a.len() <= 24576, s_redir(a,s,fd) != 0
    ensures s < s_redir(a,s,fd) <= a.len(),
        forall|h:int| s <= h < s_redir(a,s,fd) ==> !s_forbidden(#[trigger] a[h])
{
    reveal(s_redir);
    let i = s_add(s,1);
    if s_b(a,i) == 38 {
        d3_skip(a,s_add(i,1),true);
    } else {
        let k = if s_b(a,i) == 62 { s_add(i,1) } else { i };
        d3_skip(a,k,false);
        let j = s_skip(a,k,false);
        d3_null_literal(a,j);
    }
}

proof fn example_glob_0() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 98u8]).3) == false) by(compute_only);
}

proof fn example_glob_1() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 98u8]).3) == true) by(compute_only);
}

proof fn example_glob_2() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8]).3) == true) by(compute_only);
}

proof fn example_glob_3() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 10u8]).3) == false) by(compute_only);
}

proof fn example_glob_4() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8]).3) == true) by(compute_only);
}

proof fn example_glob_5() {
    assert(s_matches(seq![42u8, 42u8, 47u8, 120u8],s_key(seq![47u8, 120u8]).3) == true) by(compute_only);
}

proof fn example_glob_6() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 63u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 240u8, 159u8, 152u8, 128u8]).3) == false) by(compute_only);
}

proof fn example_glob_7() {
    assert(s_matches(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 63u8, 63u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 240u8, 159u8, 152u8, 128u8]).3) == true) by(compute_only);
}

proof fn example_glob_8() {
    assert(s_matches(seq![42u8, 42u8, 47u8, 42u8, 46u8, 107u8, 101u8, 121u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 46u8, 226u8, 132u8, 170u8, 101u8, 121u8]).3) == true) by(compute_only);
}

proof fn example_glob_9() {
    assert(s_matches(seq![47u8, 105u8],s_key(seq![47u8, 196u8, 176u8]).3) == false) by(compute_only);
}

proof fn example_glob_10() {
    assert(s_matches(seq![47u8, 68u8, 69u8, 77u8, 79u8, 47u8, 65u8],s_key(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8]).3) == true) by(compute_only);
}

proof fn example_glob_11() {
    assert(s_matches(seq![],s_key(seq![]).3) == true) by(compute_only);
}

proof fn example_glob_12() {
    assert(s_matches(seq![],s_key(seq![10u8]).3) == true) by(compute_only);
}

proof fn example_path_13() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 0u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) by(compute_only);
}

proof fn example_path_14() {
    assert(s_evaluate(seq![47u8, 68u8, 69u8, 77u8, 79u8, 47u8, 68u8, 69u8, 86u8, 47u8, 78u8, 85u8, 76u8, 76u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 0u8, 0u8, 14u8, 47u8, 68u8, 69u8, 77u8, 79u8, 47u8, 68u8, 69u8, 86u8, 47u8, 78u8, 85u8, 76u8, 76u8]) by(compute_only);
}

proof fn example_path_15() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 47u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 5u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) by(compute_only);
}

proof fn example_path_16() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 46u8, 47u8, 110u8, 117u8, 108u8, 108u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 5u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) by(compute_only);
}

proof fn example_path_17() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 10u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 5u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 10u8]) by(compute_only);
}

proof fn example_path_18() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 5u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8]) by(compute_only);
}

proof fn example_path_19() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 8u8, 0u8, 23u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8]) by(compute_only);
}

proof fn example_path_20() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 97u8, 112u8, 112u8, 47u8, 97u8, 47u8, 98u8, 46u8, 99u8, 111u8, 110u8, 102u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 0u8, 0u8, 26u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 97u8, 112u8, 112u8, 47u8, 97u8, 47u8, 98u8, 46u8, 99u8, 111u8, 110u8, 102u8]) by(compute_only);
}

proof fn example_path_21() {
    assert(s_evaluate(seq![47u8, 97u8, 47u8, 47u8, 98u8, 47u8, 46u8, 47u8, 99u8, 47u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 0u8, 0u8, 6u8, 47u8, 97u8, 47u8, 98u8, 47u8, 99u8]) by(compute_only);
}

proof fn example_path_22() {
    assert(s_evaluate(seq![47u8, 97u8, 47u8, 46u8, 46u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 0u8, 0u8, 1u8, 47u8]) by(compute_only);
}

proof fn example_path_23() {
    assert(s_evaluate(seq![47u8, 46u8, 46u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 4u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_path_24() {
    assert(s_evaluate(seq![100u8, 101u8, 109u8, 111u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 1u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_path_25() {
    assert(s_evaluate(seq![255u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 1u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_path_26() {
    assert(s_evaluate(seq![47u8, 120u8, 255u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 2u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_path_27() {
    assert(s_evaluate(seq![47u8, 97u8, 93u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 3u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_path_28() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 8u8, 0u8, 23u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8]) by(compute_only);
}

proof fn example_path_29() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 7u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8]) by(compute_only);
}

proof fn example_path_30() {
    assert(s_evaluate(seq![47u8, 111u8, 116u8, 104u8, 101u8, 114u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 6u8, 0u8, 6u8, 47u8, 111u8, 116u8, 104u8, 101u8, 114u8]) by(compute_only);
}

proof fn example_path_31() {
    assert(s_evaluate(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8], seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]], seq![seq![42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8]], seq![seq![42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8]], seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]]) == seq![0u8, 5u8, 0u8, 13u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8]) by(compute_only);
}

proof fn example_lex_32() {
    assert(s_lex(seq![97u8, 32u8, 34u8, 92u8, 92u8, 34u8, 32u8, 98u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 3u8, 0u8, 1u8, 97u8, 0u8, 1u8, 92u8, 0u8, 1u8, 98u8]) by(compute_only);
}

proof fn example_lex_33() {
    assert(s_lex(seq![97u8, 34u8, 92u8, 113u8, 34u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 3u8, 97u8, 92u8, 113u8]) by(compute_only);
}

proof fn example_lex_34() {
    assert(s_lex(seq![97u8, 34u8, 92u8, 36u8, 34u8]).3 == seq![0u8, 2u8, 36u8]) by(compute_only);
}

proof fn example_lex_35() {
    assert(s_lex(seq![97u8, 34u8, 98u8, 34u8, 99u8, 32u8, 39u8, 39u8, 32u8, 100u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 3u8, 0u8, 3u8, 97u8, 98u8, 99u8, 0u8, 0u8, 0u8, 1u8, 100u8]) by(compute_only);
}

proof fn example_lex_36() {
    assert(s_lex(seq![34u8, 34u8, 35u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 35u8]) by(compute_only);
}

proof fn example_lex_37() {
    assert(s_lex(seq![35u8, 97u8]).3 == seq![0u8, 7u8, 0u8]) by(compute_only);
}

proof fn example_lex_38() {
    assert(s_lex(seq![97u8, 35u8, 98u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 3u8, 97u8, 35u8, 98u8]) by(compute_only);
}

proof fn example_lex_39() {
    assert(s_lex(seq![99u8, 97u8, 116u8, 32u8, 102u8, 32u8, 50u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 32u8, 124u8, 32u8, 119u8, 99u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 2u8, 0u8, 2u8, 0u8, 3u8, 99u8, 97u8, 116u8, 0u8, 1u8, 102u8, 0u8, 1u8, 0u8, 2u8, 119u8, 99u8]) by(compute_only);
}

proof fn example_lex_40() {
    assert(s_lex(seq![97u8, 32u8, 62u8, 9u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 97u8]) by(compute_only);
}

proof fn example_lex_41() {
    assert(s_lex(seq![97u8, 32u8, 62u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 124u8, 98u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 2u8, 0u8, 1u8, 0u8, 1u8, 97u8, 0u8, 1u8, 0u8, 1u8, 98u8]) by(compute_only);
}

proof fn example_lex_42() {
    assert(s_lex(seq![97u8, 32u8, 62u8, 38u8, 50u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 97u8]) by(compute_only);
}

proof fn example_lex_43() {
    assert(s_lex(seq![97u8, 32u8, 38u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 97u8]) by(compute_only);
}

proof fn example_lex_44() {
    assert(s_lex(seq![97u8, 32u8, 38u8, 62u8, 38u8, 49u8]).3 == seq![0u8, 3u8, 0u8]) by(compute_only);
}

proof fn example_lex_45() {
    assert(s_lex(seq![97u8, 32u8, 120u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]).3 == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn example_lex_46() {
    assert(s_lex(seq![34u8, 97u8, 34u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]).3 == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn example_lex_47() {
    assert(s_lex(seq![97u8, 32u8, 49u8, 62u8, 50u8]).3 == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn example_lex_48() {
    assert(s_lex(seq![97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 59u8]).3 == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn example_lex_49() {
    assert(s_lex(seq![97u8, 124u8, 124u8, 98u8]).3 == seq![0u8, 5u8, 0u8]) by(compute_only);
}

proof fn example_lex_50() {
    assert(s_lex(seq![124u8, 32u8, 97u8]).3 == seq![0u8, 5u8, 0u8]) by(compute_only);
}

proof fn example_lex_51() {
    assert(s_lex(seq![97u8, 32u8, 124u8]).3 == seq![0u8, 10u8, 0u8]) by(compute_only);
}

proof fn example_lex_52() {
    assert(s_lex(seq![108u8, 115u8, 32u8, 42u8, 32u8, 59u8]).3 == seq![0u8, 4u8, 0u8]) by(compute_only);
}

proof fn example_lex_53() {
    assert(s_lex(seq![108u8, 115u8, 32u8, 42u8, 124u8]).3 == seq![0u8, 10u8, 0u8]) by(compute_only);
}

proof fn example_lex_54() {
    assert(s_lex(seq![108u8, 115u8, 32u8, 126u8]).3 == seq![0u8, 11u8, 0u8]) by(compute_only);
}

proof fn example_lex_55() {
    assert(s_lex(seq![97u8, 61u8, 126u8]).3 == seq![0u8, 11u8, 0u8]) by(compute_only);
}

proof fn example_lex_56() {
    assert(s_lex(seq![39u8, 120u8, 39u8, 126u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 2u8, 120u8, 126u8]) by(compute_only);
}

proof fn example_lex_57() {
    assert(s_lex(seq![108u8, 115u8, 32u8, 255u8, 254u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 2u8, 0u8, 2u8, 108u8, 115u8, 0u8, 2u8, 255u8, 254u8]) by(compute_only);
}

proof fn example_lex_58() {
    assert(s_lex(seq![97u8, 0u8, 98u8]).3 == seq![0u8, 12u8, 0u8]) by(compute_only);
}

proof fn example_lex_59() {
    assert(s_lex(seq![]).3 == seq![0u8, 0u8, 0u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_lex_60() {
    assert(s_lex(seq![50u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]).3 == seq![0u8, 0u8, 0u8, 0u8, 0u8]) by(compute_only);
}

proof fn example_agg_61() {
    assert(s_pipeline(seq![97u8, 124u8, 98u8, 124u8, 99u8],0,seq![0u8, 2u8, 1u8]) == seq![0u8, 1u8, 2u8, 0u8, 0u8, 0u8, 0u8, 2u8]) by(compute_only);
}

proof fn example_agg_62() {
    assert(s_pipeline(seq![97u8, 124u8, 98u8, 124u8, 99u8],0,seq![4u8, 1u8, 5u8]) == seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8, 0u8, 2u8]) by(compute_only);
}

proof fn wire_glob_0() {
    assert(s_gate(seq![1u8, 0u8, 10u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 98u8, 0u8, 1u8, 0u8, 9u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 0u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 98u8]) by(compute_only);
}

proof fn wire_glob_1() {
    assert(s_gate(seq![1u8, 0u8, 10u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 98u8, 0u8, 1u8, 0u8, 8u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 98u8]) by(compute_only);
}

proof fn wire_glob_2() {
    assert(s_gate(seq![1u8, 0u8, 9u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 0u8, 1u8, 0u8, 9u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8]) by(compute_only);
}

proof fn wire_glob_3() {
    assert(s_gate(seq![1u8, 0u8, 10u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 10u8, 0u8, 1u8, 0u8, 9u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 0u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 10u8, 10u8]) by(compute_only);
}

proof fn wire_glob_4() {
    assert(s_gate(seq![1u8, 0u8, 7u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 0u8, 1u8, 0u8, 8u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 5u8, 47u8, 100u8, 101u8, 109u8, 111u8]) by(compute_only);
}

proof fn wire_glob_5() {
    assert(s_gate(seq![1u8, 0u8, 3u8, 47u8, 47u8, 120u8, 0u8, 1u8, 0u8, 5u8, 47u8, 42u8, 42u8, 47u8, 120u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 2u8, 47u8, 120u8]) by(compute_only);
}

proof fn wire_glob_6() {
    assert(s_gate(seq![1u8, 0u8, 11u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 240u8, 159u8, 152u8, 128u8, 0u8, 1u8, 0u8, 8u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 63u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 0u8, 0u8, 10u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 240u8, 159u8, 152u8, 128u8]) by(compute_only);
}

proof fn wire_glob_7() {
    assert(s_gate(seq![1u8, 0u8, 11u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 240u8, 159u8, 152u8, 128u8, 0u8, 1u8, 0u8, 9u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 63u8, 63u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 10u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 240u8, 159u8, 152u8, 128u8]) by(compute_only);
}

proof fn wire_glob_8() {
    assert(s_gate(seq![1u8, 0u8, 14u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 46u8, 226u8, 132u8, 170u8, 101u8, 121u8, 0u8, 1u8, 0u8, 9u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 107u8, 101u8, 121u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 13u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 46u8, 226u8, 132u8, 170u8, 101u8, 121u8]) by(compute_only);
}

proof fn wire_glob_9() {
    assert(s_gate(seq![1u8, 0u8, 4u8, 47u8, 47u8, 196u8, 176u8, 0u8, 1u8, 0u8, 3u8, 47u8, 47u8, 105u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 0u8, 0u8, 3u8, 47u8, 196u8, 176u8]) by(compute_only);
}

proof fn wire_glob_10() {
    assert(s_gate(seq![1u8, 0u8, 8u8, 47u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 0u8, 1u8, 0u8, 8u8, 47u8, 47u8, 68u8, 69u8, 77u8, 79u8, 47u8, 65u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 7u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8]) by(compute_only);
}

proof fn wire_glob_11() {
    assert(s_gate(seq![1u8, 0u8, 1u8, 47u8, 0u8, 1u8, 0u8, 1u8, 47u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 1u8, 47u8]) by(compute_only);
}

proof fn wire_glob_12() {
    assert(s_gate(seq![1u8, 0u8, 2u8, 47u8, 10u8, 0u8, 1u8, 0u8, 1u8, 47u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![0u8, 5u8, 0u8, 2u8, 47u8, 10u8]) by(compute_only);
}

proof fn wire_path_13() {
    assert(s_gate(seq![1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 0u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) by(compute_only);
}

proof fn wire_path_14() {
    assert(s_gate(seq![1u8, 0u8, 14u8, 47u8, 68u8, 69u8, 77u8, 79u8, 47u8, 68u8, 69u8, 86u8, 47u8, 78u8, 85u8, 76u8, 76u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 0u8, 0u8, 14u8, 47u8, 68u8, 69u8, 77u8, 79u8, 47u8, 68u8, 69u8, 86u8, 47u8, 78u8, 85u8, 76u8, 76u8]) by(compute_only);
}

proof fn wire_path_15() {
    assert(s_gate(seq![1u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 47u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 5u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) by(compute_only);
}

proof fn wire_path_16() {
    assert(s_gate(seq![1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 46u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 5u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) by(compute_only);
}

proof fn wire_path_17() {
    assert(s_gate(seq![1u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 10u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 5u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 10u8]) by(compute_only);
}

proof fn wire_path_18() {
    assert(s_gate(seq![1u8, 0u8, 27u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 5u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8]) by(compute_only);
}

proof fn wire_path_19() {
    assert(s_gate(seq![1u8, 0u8, 23u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 8u8, 0u8, 23u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8]) by(compute_only);
}

proof fn wire_path_20() {
    assert(s_gate(seq![1u8, 0u8, 26u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 97u8, 112u8, 112u8, 47u8, 97u8, 47u8, 98u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 0u8, 0u8, 26u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 97u8, 112u8, 112u8, 47u8, 97u8, 47u8, 98u8, 46u8, 99u8, 111u8, 110u8, 102u8]) by(compute_only);
}

proof fn wire_path_21() {
    assert(s_gate(seq![1u8, 0u8, 10u8, 47u8, 97u8, 47u8, 47u8, 98u8, 47u8, 46u8, 47u8, 99u8, 47u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 0u8, 0u8, 6u8, 47u8, 97u8, 47u8, 98u8, 47u8, 99u8]) by(compute_only);
}

proof fn wire_path_22() {
    assert(s_gate(seq![1u8, 0u8, 5u8, 47u8, 97u8, 47u8, 46u8, 46u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 0u8, 0u8, 1u8, 47u8]) by(compute_only);
}

proof fn wire_path_23() {
    assert(s_gate(seq![1u8, 0u8, 3u8, 47u8, 46u8, 46u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 4u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_path_24() {
    assert(s_gate(seq![1u8, 0u8, 4u8, 100u8, 101u8, 109u8, 111u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 1u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_path_25() {
    assert(s_gate(seq![1u8, 0u8, 1u8, 255u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 1u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_path_26() {
    assert(s_gate(seq![1u8, 0u8, 3u8, 47u8, 120u8, 255u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 2u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_path_27() {
    assert(s_gate(seq![1u8, 0u8, 3u8, 47u8, 97u8, 93u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 0u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 3u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_path_28() {
    assert(s_gate(seq![1u8, 0u8, 23u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 8u8, 0u8, 23u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 116u8, 111u8, 107u8, 101u8, 110u8, 46u8, 116u8, 120u8, 116u8]) by(compute_only);
}

proof fn wire_path_29() {
    assert(s_gate(seq![1u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 7u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8]) by(compute_only);
}

proof fn wire_path_30() {
    assert(s_gate(seq![1u8, 0u8, 6u8, 47u8, 111u8, 116u8, 104u8, 101u8, 114u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 6u8, 0u8, 6u8, 47u8, 111u8, 116u8, 104u8, 101u8, 114u8]) by(compute_only);
}

proof fn wire_path_31() {
    assert(s_gate(seq![1u8, 0u8, 13u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8, 0u8, 2u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 14u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 0u8, 1u8, 0u8, 13u8, 42u8, 42u8, 47u8, 115u8, 101u8, 99u8, 114u8, 101u8, 116u8, 115u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 97u8, 112u8, 112u8, 47u8, 42u8, 42u8, 47u8, 42u8, 46u8, 99u8, 111u8, 110u8, 102u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]) == seq![0u8, 5u8, 0u8, 13u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8]) by(compute_only);
}

proof fn wire_lex_32() {
    assert(s_gate(seq![2u8, 0u8, 8u8, 97u8, 32u8, 34u8, 92u8, 92u8, 34u8, 32u8, 98u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 3u8, 0u8, 1u8, 97u8, 0u8, 1u8, 92u8, 0u8, 1u8, 98u8]) by(compute_only);
}

proof fn wire_lex_33() {
    assert(s_gate(seq![2u8, 0u8, 5u8, 97u8, 34u8, 92u8, 113u8, 34u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 3u8, 97u8, 92u8, 113u8]) by(compute_only);
}

proof fn wire_lex_34() {
    assert(s_gate(seq![2u8, 0u8, 5u8, 97u8, 34u8, 92u8, 36u8, 34u8]) == seq![0u8, 2u8, 36u8]) by(compute_only);
}

proof fn wire_lex_35() {
    assert(s_gate(seq![2u8, 0u8, 10u8, 97u8, 34u8, 98u8, 34u8, 99u8, 32u8, 39u8, 39u8, 32u8, 100u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 3u8, 0u8, 3u8, 97u8, 98u8, 99u8, 0u8, 0u8, 0u8, 1u8, 100u8]) by(compute_only);
}

proof fn wire_lex_36() {
    assert(s_gate(seq![2u8, 0u8, 3u8, 34u8, 34u8, 35u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 35u8]) by(compute_only);
}

proof fn wire_lex_37() {
    assert(s_gate(seq![2u8, 0u8, 2u8, 35u8, 97u8]) == seq![0u8, 7u8, 0u8]) by(compute_only);
}

proof fn wire_lex_38() {
    assert(s_gate(seq![2u8, 0u8, 3u8, 97u8, 35u8, 98u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 3u8, 97u8, 35u8, 98u8]) by(compute_only);
}

proof fn wire_lex_39() {
    assert(s_gate(seq![2u8, 0u8, 22u8, 99u8, 97u8, 116u8, 32u8, 102u8, 32u8, 50u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 32u8, 124u8, 32u8, 119u8, 99u8]) == seq![0u8, 0u8, 0u8, 0u8, 2u8, 0u8, 2u8, 0u8, 3u8, 99u8, 97u8, 116u8, 0u8, 1u8, 102u8, 0u8, 1u8, 0u8, 2u8, 119u8, 99u8]) by(compute_only);
}

proof fn wire_lex_40() {
    assert(s_gate(seq![2u8, 0u8, 13u8, 97u8, 32u8, 62u8, 9u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 97u8]) by(compute_only);
}

proof fn wire_lex_41() {
    assert(s_gate(seq![2u8, 0u8, 15u8, 97u8, 32u8, 62u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 124u8, 98u8]) == seq![0u8, 0u8, 0u8, 0u8, 2u8, 0u8, 1u8, 0u8, 1u8, 97u8, 0u8, 1u8, 0u8, 1u8, 98u8]) by(compute_only);
}

proof fn wire_lex_42() {
    assert(s_gate(seq![2u8, 0u8, 5u8, 97u8, 32u8, 62u8, 38u8, 50u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 97u8]) by(compute_only);
}

proof fn wire_lex_43() {
    assert(s_gate(seq![2u8, 0u8, 13u8, 97u8, 32u8, 38u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8, 97u8]) by(compute_only);
}

proof fn wire_lex_44() {
    assert(s_gate(seq![2u8, 0u8, 6u8, 97u8, 32u8, 38u8, 62u8, 38u8, 49u8]) == seq![0u8, 3u8, 0u8]) by(compute_only);
}

proof fn wire_lex_45() {
    assert(s_gate(seq![2u8, 0u8, 13u8, 97u8, 32u8, 120u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn wire_lex_46() {
    assert(s_gate(seq![2u8, 0u8, 13u8, 34u8, 97u8, 34u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn wire_lex_47() {
    assert(s_gate(seq![2u8, 0u8, 5u8, 97u8, 32u8, 49u8, 62u8, 50u8]) == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn wire_lex_48() {
    assert(s_gate(seq![2u8, 0u8, 13u8, 97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8, 59u8]) == seq![0u8, 6u8, 0u8]) by(compute_only);
}

proof fn wire_lex_49() {
    assert(s_gate(seq![2u8, 0u8, 4u8, 97u8, 124u8, 124u8, 98u8]) == seq![0u8, 5u8, 0u8]) by(compute_only);
}

proof fn wire_lex_50() {
    assert(s_gate(seq![2u8, 0u8, 3u8, 124u8, 32u8, 97u8]) == seq![0u8, 5u8, 0u8]) by(compute_only);
}

proof fn wire_lex_51() {
    assert(s_gate(seq![2u8, 0u8, 3u8, 97u8, 32u8, 124u8]) == seq![0u8, 10u8, 0u8]) by(compute_only);
}

proof fn wire_lex_52() {
    assert(s_gate(seq![2u8, 0u8, 6u8, 108u8, 115u8, 32u8, 42u8, 32u8, 59u8]) == seq![0u8, 4u8, 0u8]) by(compute_only);
}

proof fn wire_lex_53() {
    assert(s_gate(seq![2u8, 0u8, 5u8, 108u8, 115u8, 32u8, 42u8, 124u8]) == seq![0u8, 10u8, 0u8]) by(compute_only);
}

proof fn wire_lex_54() {
    assert(s_gate(seq![2u8, 0u8, 4u8, 108u8, 115u8, 32u8, 126u8]) == seq![0u8, 11u8, 0u8]) by(compute_only);
}

proof fn wire_lex_55() {
    assert(s_gate(seq![2u8, 0u8, 3u8, 97u8, 61u8, 126u8]) == seq![0u8, 11u8, 0u8]) by(compute_only);
}

proof fn wire_lex_56() {
    assert(s_gate(seq![2u8, 0u8, 4u8, 39u8, 120u8, 39u8, 126u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 2u8, 120u8, 126u8]) by(compute_only);
}

proof fn wire_lex_57() {
    assert(s_gate(seq![2u8, 0u8, 5u8, 108u8, 115u8, 32u8, 255u8, 254u8]) == seq![0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 2u8, 0u8, 2u8, 108u8, 115u8, 0u8, 2u8, 255u8, 254u8]) by(compute_only);
}

proof fn wire_lex_58() {
    assert(s_gate(seq![2u8, 0u8, 3u8, 97u8, 0u8, 98u8]) == seq![0u8, 12u8, 0u8]) by(compute_only);
}

proof fn wire_lex_59() {
    assert(s_gate(seq![2u8, 0u8, 0u8]) == seq![0u8, 0u8, 0u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_lex_60() {
    assert(s_gate(seq![2u8, 0u8, 11u8, 50u8, 62u8, 47u8, 100u8, 101u8, 118u8, 47u8, 110u8, 117u8, 108u8, 108u8]) == seq![0u8, 0u8, 0u8, 0u8, 0u8]) by(compute_only);
}

proof fn wire_agg_61() {
    assert(s_gate(seq![3u8, 0u8, 5u8, 97u8, 124u8, 98u8, 124u8, 99u8, 0u8, 0u8, 3u8, 0u8, 2u8, 1u8]) == seq![0u8, 1u8, 2u8, 0u8, 0u8, 0u8, 0u8, 2u8]) by(compute_only);
}

proof fn wire_agg_62() {
    assert(s_gate(seq![3u8, 0u8, 5u8, 97u8, 124u8, 98u8, 124u8, 99u8, 0u8, 0u8, 3u8, 4u8, 1u8, 5u8]) == seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8, 0u8, 2u8]) by(compute_only);
}

proof fn sanity_0() {
    assert(s_gate(seq![4u8, 255u8]) == seq![2u8]) by(compute_only);
}

proof fn sanity_1() {
    assert(s_gate(seq![3u8, 0u8, 1u8, 255u8, 1u8, 0u8, 2u8, 5u8, 6u8]) == seq![1u8]) by(compute_only);
}

proof fn sanity_2() {
    assert(s_gate(seq![2u8, 0u8, 0u8, 255u8]) == seq![1u8]) by(compute_only);
}

proof fn sanity_3() {
    assert(s_gate(seq![1u8, 0u8, 4u8, 100u8, 101u8, 109u8, 111u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 88u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]) == seq![4u8]) by(compute_only);
}

proof fn sanity_4() {
    assert(s_gate(seq![3u8, 0u8, 1u8, 97u8, 0u8, 0u8, 0u8]) == seq![5u8]) by(compute_only);
}

proof fn sanity_5() {
    assert(s_gate(seq![3u8, 0u8, 1u8, 97u8, 0u8, 0u8, 1u8, 0u8]) == seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8]) by(compute_only);
}
proof fn adjacent_stars() {
    assert(s_matches(seq![42u8,42u8,42u8],seq![47usize,97usize,10usize,98usize])) by(compute_only);
    assert(!s_matches(seq![42u8,42u8,42u8,42u8],seq![47usize,97usize,10usize,98usize])) by(compute_only);
    assert(s_matches(seq![91u8,93u8,92u8],seq![91usize,93usize,92usize])) by(compute_only);
}

proof fn d1_example_1() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_2() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8,47u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,6u8,47u8,100u8,101u8,109u8,111u8,47u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_3() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8,10u8],seq![seq![47u8,68u8,63u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,5u8,0u8,6u8,47u8,100u8,101u8,109u8,111u8,10u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,6u8,47u8,100u8,101u8,109u8,111u8,10u8,0u8,1u8,0u8,8u8,47u8,68u8,63u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,5u8,0u8,6u8,47u8,100u8,101u8,109u8,111u8,10u8]) by(compute_only);
}

proof fn d1_example_4() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8,10u8,10u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,0u8,0u8,7u8,47u8,100u8,101u8,109u8,111u8,10u8,10u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,7u8,47u8,100u8,101u8,109u8,111u8,10u8,10u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,0u8,0u8,7u8,47u8,100u8,101u8,109u8,111u8,10u8,10u8]) by(compute_only);
}

proof fn d1_example_5() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8,47u8,97u8,10u8,98u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,0u8,0u8,9u8,47u8,100u8,101u8,109u8,111u8,47u8,97u8,10u8,98u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,9u8,47u8,100u8,101u8,109u8,111u8,47u8,97u8,10u8,98u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,0u8,0u8,9u8,47u8,100u8,101u8,109u8,111u8,47u8,97u8,10u8,98u8]) by(compute_only);
}

proof fn d1_example_6() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,11u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_7() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,9u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_8() {
    assert(s_evaluate(seq![47u8,97u8,47u8,46u8,46u8,47u8,100u8,101u8,109u8,111u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![],seq![],seq![]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,10u8,47u8,97u8,47u8,46u8,46u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_9() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8,47u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![],seq![],seq![],seq![]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,6u8,47u8,100u8,101u8,109u8,111u8,47u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_10() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_example_11() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,0u8]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d1_suffix_edges() {
    assert(!s_matches(seq![47u8,42u8,42u8],seq![])) by(compute_only);
    assert(s_matches(seq![42u8,47u8,42u8,42u8],seq![])) by(compute_only);
    assert(s_matches(seq![42u8,47u8,42u8,42u8],seq![10usize,10usize])) by(compute_only);
    assert(!s_matches(seq![97u8,47u8,42u8,42u8,42u8,42u8],seq![97usize])) by(compute_only);
    assert(!s_matches(seq![97u8,47u8,42u8,42u8,47u8,98u8],seq![97usize,47usize,98usize])) by(compute_only);
}

// D2 as amended by D5: characterize each allowlist verdict in terms of the
// matches on the canonical key and the two protection checks.
proof fn d2_allowlist_order(k: Seq<usize>, raw: Seq<usize>, pol: Policy)
    requires s_size(pol.4) != 0
    ensures ({
        let (pr,safe,gd,ov,allow,deny) = pol;
        let code = s_verdict(k,raw,pr,safe,gd,ov,allow,deny);
        let protected = s_prot(k,pr,safe) || s_prot(raw,pr,safe);
        let blocked = s_any(gd,k,0,false) && !s_any(ov,k,0,false);
        let member = s_any(allow,k,0,false);
        let rule = s_any(deny,k,0,false);
        &&& (code == 5 <==> protected)
        &&& (code == 8 <==> !protected && !rule && blocked)
        &&& (code == 6 <==> !protected && !rule && !blocked && !member)
        &&& (code == 7 <==> !protected && rule)
        &&& (code == 0 <==> !protected && !blocked && member && !rule)
    })
{
    reveal(s_verdict);
}

proof fn d2_example_1() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d2_example_2() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![seq![47u8,120u8]],seq![]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,1u8,0u8,2u8,47u8,120u8,0u8,0u8]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d2_example_3() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d2_example_4() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,120u8]],seq![]) == seq![0u8,6u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,2u8,47u8,120u8,0u8,0u8]) == seq![0u8,6u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d2_example_5() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d2_example_6() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d2_example_7() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d3_pipeline_error(a: Bytes, raw: u8, c: Bytes)
    requires s_key(a).0, !s_key(a).1, s_lex(a).0 == 12
    ensures s_pipeline(a,raw,c) == seq![0u8,0u8,3u8,if raw == 1 { 1u8 } else { 2u8 },3u8,12u8,255u8,255u8]
{
    reveal(s_pipeline);
    reveal(s_original);
    reveal(s_reply);
    reveal(s_pair);
    reveal(s_one);
    assert(s_pipeline(a,raw,c) =~= seq![0u8,0u8,3u8,if raw == 1 { 1u8 } else { 2u8 },3u8,12u8,255u8,255u8]);
}

proof fn d3_lex_1() {
    assert(s_lex(seq![97u8,0u8,98u8]).3 == seq![0u8,12u8,0u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,3u8,97u8,0u8,98u8]) == seq![0u8,12u8,0u8]) by(compute_only);
}

proof fn d3_lex_2() {
    assert(s_lex(seq![39u8,97u8,31u8,98u8,39u8]).3 == seq![0u8,12u8,31u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,5u8,39u8,97u8,31u8,98u8,39u8]) == seq![0u8,12u8,31u8]) by(compute_only);
}

proof fn d3_lex_3() {
    assert(s_lex(seq![34u8,97u8,127u8,34u8]).3 == seq![0u8,12u8,127u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,4u8,34u8,97u8,127u8,34u8]) == seq![0u8,12u8,127u8]) by(compute_only);
}

proof fn d3_lex_4() {
    assert(s_lex(seq![42u8,34u8,1u8]).3 == seq![0u8,12u8,1u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,3u8,42u8,34u8,1u8]) == seq![0u8,12u8,1u8]) by(compute_only);
}

proof fn d3_lex_5() {
    assert(s_lex(seq![34u8,92u8,127u8,34u8]).3 == seq![0u8,12u8,127u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,4u8,34u8,92u8,127u8,34u8]) == seq![0u8,12u8,127u8]) by(compute_only);
}

proof fn d3_lex_6() {
    assert(s_lex(seq![34u8,92u8,34u8,0u8]).3 == seq![0u8,1u8,0u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,4u8,34u8,92u8,34u8,0u8]) == seq![0u8,1u8,0u8]) by(compute_only);
}

proof fn d3_lex_7() {
    assert(s_lex(seq![92u8,0u8]).3 == seq![0u8,8u8,92u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,2u8,92u8,0u8]) == seq![0u8,8u8,92u8]) by(compute_only);
}

proof fn d3_lex_8() {
    assert(s_lex(seq![59u8,47u8,0u8]).3 == seq![0u8,4u8,0u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,3u8,59u8,47u8,0u8]) == seq![0u8,4u8,0u8]) by(compute_only);
}

proof fn d3_lex_9() {
    assert(s_lex(seq![62u8,47u8,100u8,101u8,118u8,47u8,110u8,117u8,108u8,108u8,0u8]).3 == seq![0u8,6u8,0u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,11u8,62u8,47u8,100u8,101u8,118u8,47u8,110u8,117u8,108u8,108u8,0u8]) == seq![0u8,6u8,0u8]) by(compute_only);
}

proof fn d3_lex_10() {
    assert(s_lex(seq![38u8]).3 == seq![0u8,3u8,0u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,1u8,38u8]) == seq![0u8,3u8,0u8]) by(compute_only);
}

proof fn d3_lex_11() {
    assert(s_lex(seq![97u8,9u8,98u8]).3 == seq![0u8,0u8,0u8,0u8,1u8,0u8,2u8,0u8,1u8,97u8,0u8,1u8,98u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,3u8,97u8,9u8,98u8]) == seq![0u8,0u8,0u8,0u8,1u8,0u8,2u8,0u8,1u8,97u8,0u8,1u8,98u8]) by(compute_only);
}

proof fn d3_lex_12() {
    assert(s_lex(seq![39u8,97u8,10u8,98u8,39u8]).3 == seq![0u8,0u8,0u8,0u8,1u8,0u8,1u8,0u8,3u8,97u8,10u8,98u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,5u8,39u8,97u8,10u8,98u8,39u8]) == seq![0u8,0u8,0u8,0u8,1u8,0u8,1u8,0u8,3u8,97u8,10u8,98u8]) by(compute_only);
}

proof fn d3_lex_13() {
    assert(s_lex(seq![97u8,13u8,98u8]).3 == seq![0u8,8u8,13u8]) by(compute_only);
    assert(s_gate(seq![2u8,0u8,3u8,97u8,13u8,98u8]) == seq![0u8,8u8,13u8]) by(compute_only);
}

proof fn d3_agg_1() {
    assert(s_pipeline(seq![39u8,0u8,39u8],0,seq![]) == seq![0u8,0u8,3u8,2u8,3u8,12u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,3u8,39u8,0u8,39u8,0u8,0u8,0u8]) == seq![0u8,0u8,3u8,2u8,3u8,12u8,255u8,255u8]) by(compute_only);
}

proof fn d3_agg_2() {
    assert(s_pipeline(seq![39u8,0u8,39u8],1,seq![]) == seq![0u8,0u8,3u8,1u8,3u8,12u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,3u8,39u8,0u8,39u8,1u8,0u8,0u8]) == seq![0u8,0u8,3u8,1u8,3u8,12u8,255u8,255u8]) by(compute_only);
}

proof fn d3_agg_3() {
    assert(s_pipeline(seq![11u8],0,seq![]) == seq![0u8,0u8,3u8,2u8,2u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,1u8,11u8,0u8,0u8,0u8]) == seq![0u8,0u8,3u8,2u8,2u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d3_agg_4() {
    assert(s_pipeline(seq![255u8,1u8],0,seq![]) == seq![0u8,0u8,3u8,2u8,1u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,2u8,255u8,1u8,0u8,0u8,0u8]) == seq![0u8,0u8,3u8,2u8,1u8,0u8,255u8,255u8]) by(compute_only);
}

// The final rule leaves an error status or raw=false response byte-for-byte
// unchanged. Every successful result preserves both cause and lexer code.
proof fn d4_preserve(a: Bytes, raw: u8, c: Bytes)
    ensures ({
        let old = s_original(a,raw,c);
        let r = s_pipeline(a,raw,c);
        &&& (raw == 0 || s_b(old,0) != 0 ==> r == old)
        &&& (status(old) ==> status(r) && s_b(r,4) == s_b(old,4) && s_b(r,5) == s_b(old,5))
        &&& (raw == 1 && status(old) && (s_b(old,4) != 0 || s_b(old,3) != 1)
            ==> r == seq![0u8,0u8,3u8,1u8,s_b(old,4),s_b(old,5),255u8,255u8])
        &&& (s_b(old,4) == 0 && s_b(old,3) == 1 ==> r == old)
    })
{
    reveal(s_pipeline);
    reveal(s_reply);
    reveal(s_one);
    reveal(s_pair);
    let old = s_original(a,raw,c);
    assert(s_reply(0,3,1,s_b(old,4),s_b(old,5),65535) =~=
        seq![0u8,0u8,3u8,1u8,s_b(old,4),s_b(old,5),255u8,255u8]);
}

proof fn d4_example_1() {
    assert(s_pipeline(seq![97u8],0,seq![0u8]) == seq![0u8,2u8,0u8,0u8,0u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,1u8,97u8,0u8,0u8,1u8,0u8]) == seq![0u8,2u8,0u8,0u8,0u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_2() {
    assert(s_pipeline(seq![97u8],1,seq![0u8]) == seq![0u8,0u8,3u8,1u8,0u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,1u8,97u8,1u8,0u8,1u8,0u8]) == seq![0u8,0u8,3u8,1u8,0u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_3() {
    assert(s_pipeline(seq![97u8,124u8,98u8],1,seq![3u8,1u8]) == seq![0u8,0u8,3u8,1u8,0u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,3u8,97u8,124u8,98u8,1u8,0u8,2u8,3u8,1u8]) == seq![0u8,0u8,3u8,1u8,0u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_4() {
    assert(s_pipeline(seq![97u8,124u8,98u8,124u8,99u8],1,seq![3u8,5u8,5u8]) == seq![0u8,0u8,3u8,1u8,0u8,0u8,0u8,1u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,5u8,97u8,124u8,98u8,124u8,99u8,1u8,0u8,3u8,3u8,5u8,5u8]) == seq![0u8,0u8,3u8,1u8,0u8,0u8,0u8,1u8]) by(compute_only);
}

proof fn d4_example_5() {
    assert(s_pipeline(seq![97u8,0u8],1,seq![5u8]) == seq![0u8,0u8,3u8,1u8,3u8,12u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,2u8,97u8,0u8,1u8,0u8,1u8,5u8]) == seq![0u8,0u8,3u8,1u8,3u8,12u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_6() {
    assert(s_pipeline(seq![255u8],1,seq![]) == seq![0u8,0u8,3u8,1u8,1u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,1u8,255u8,1u8,0u8,0u8]) == seq![0u8,0u8,3u8,1u8,1u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_7() {
    assert(s_pipeline(seq![11u8],1,seq![5u8]) == seq![0u8,0u8,3u8,1u8,2u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,1u8,11u8,1u8,0u8,1u8,5u8]) == seq![0u8,0u8,3u8,1u8,2u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_8() {
    assert(s_pipeline(seq![50u8,62u8,47u8,100u8,101u8,118u8,47u8,110u8,117u8,108u8,108u8],1,seq![]) == seq![0u8,0u8,3u8,1u8,4u8,0u8,255u8,255u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,11u8,50u8,62u8,47u8,100u8,101u8,118u8,47u8,110u8,117u8,108u8,108u8,1u8,0u8,0u8]) == seq![0u8,0u8,3u8,1u8,4u8,0u8,255u8,255u8]) by(compute_only);
}

proof fn d4_example_9() {
    assert(s_pipeline(seq![97u8],1,seq![]) == seq![5u8]) by(compute_only);
    assert(s_gate(seq![3u8,0u8,1u8,97u8,1u8,0u8,0u8]) == seq![5u8]) by(compute_only);
}

proof fn d5_default_order(k: Seq<usize>, raw: Seq<usize>, pol: Policy)
    requires s_size(pol.4) == 0
    ensures ({
        let (pr,safe,gd,ov,allow,deny) = pol;
        let code = s_verdict(k,raw,pr,safe,gd,ov,allow,deny);
        let protected = s_prot(k,pr,safe) || s_prot(raw,pr,safe);
        let blocked = s_any(gd,k,0,false) && !s_any(ov,k,0,false);
        let rule = s_any(deny,k,0,false);
        &&& (code == 5 <==> protected)
        &&& (code == 8 <==> !protected && (rule || blocked))
        &&& (code == 0 <==> !protected && !rule && !blocked)
    })
{
    reveal(s_verdict);
}

proof fn d5_example_1() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8]]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d5_example_2() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]) == seq![0u8,8u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d5_example_3() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,120u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,2u8,47u8,120u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d5_example_4() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]) == seq![0u8,7u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d5_example_5() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,120u8]],seq![]) == seq![0u8,6u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,2u8,47u8,120u8,0u8,0u8]) == seq![0u8,6u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d5_example_6() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8]) == seq![0u8,0u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}

proof fn d5_example_7() {
    assert(s_evaluate(seq![47u8,100u8,101u8,109u8,111u8],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![],seq![],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]],seq![seq![47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
    assert(s_gate(seq![1u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,0u8,0u8,0u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8,0u8,1u8,0u8,8u8,47u8,100u8,101u8,109u8,111u8,47u8,42u8,42u8]) == seq![0u8,5u8,0u8,5u8,47u8,100u8,101u8,109u8,111u8]) by(compute_only);
}
}
