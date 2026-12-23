use super::predicates::{lexer, text};
use super::respond;

#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(5)]
fn fail_closed_and_secret() {
    let data: [u8; 3] = kani::any();
    let cls: [u8; 2] = kani::any();
    let n = kani::any::<u8>() as usize;
    let m = kani::any::<u8>() as usize;
    kani::assume(n <= 3 && m <= 2);
    let mut b = [0; 11];
    b[0] = 3;
    b[2] = n as u8;
    b[3] = data[0];
    b[4] = data[1];
    b[5] = data[2];
    b[3 + n] = kani::any::<bool>() as u8;
    b[4 + n] = 0;
    b[5 + n] = m as u8;
    b[6 + n] = cls[0] % 6;
    b[7 + n] = cls[1] % 6;
    let mut scratch = [0; 40];
    let r = respond(&b, n + m + 6, &mut scratch);
    let (valid, blank) = text(&data[..n]);
    let lex = lexer::<4>(&data[..n]);
    let passed = valid && !blank && lex.code == 0 && lex.segments != 0 && lex.segments == m;
    let secret = (m > 0 && cls[0] % 6 == 5) || (m == 2 && cls[1] % 6 == 5);
    let read = (m == 0 || cls[0] % 6 == 0) && (m < 2 || cls[1] % 6 == 0);
    let allow = r[0] == 0 && r[1] == 2;
    assert!(!allow || (passed && read));
    assert!(!(passed && secret) || (r.len() == 8 && r[0] == 0 && r[1] == 0 && r[3] == 1));
    kani::cover!(allow, "allow");
    kani::cover!(passed && secret, "dominance");
    kani::cover!(
        passed && m == 2 && cls[0] % 6 == 3 && cls[1] % 6 == 5,
        "after forbidden"
    );
    kani::cover!(passed && !secret, "no secret");
    kani::cover!(!passed && secret, "early failure");
    kani::cover!(r[0] == 5, "mismatch");
    if r[0] == 0 {
        kani::cover!(r[5] == 0, "lex 0");
        kani::cover!(r[5] == 1, "lex 1");
        kani::cover!(r[5] == 2, "lex 2");
        kani::cover!(r[5] == 3, "lex 3");
        kani::cover!(r[5] == 4, "lex 4");
        kani::cover!(r[5] == 5, "lex 5");
        kani::cover!(r[5] == 6, "lex 6");
        kani::cover!(r[5] == 7, "lex 7");
        kani::cover!(r[5] == 8, "lex 8");
        kani::cover!(r[5] == 9, "lex 9");
        kani::cover!(r[5] == 10, "lex 10");
        kani::cover!(r[5] == 11, "lex 11");
        kani::cover!(r[2] == 0, "tier 0");
        kani::cover!(r[2] == 1, "tier 1");
        kani::cover!(r[2] == 2, "tier 2");
        kani::cover!(r[2] == 3, "tier 3");
        kani::cover!(r[3] == 0, "kind 0");
        kani::cover!(r[3] == 1, "kind 1");
        kani::cover!(r[3] == 2, "kind 2");
        kani::cover!(r[1] == 0, "deny");
        kani::cover!(r[1] == 1, "approval");
        kani::cover!(r[4] == 0, "aggregated");
        kani::cover!(r[4] == 1, "invalid");
        kani::cover!(r[4] == 2, "blank");
        kani::cover!(r[4] == 3, "lex");
        kani::cover!(r[4] == 4, "no segments");
    }
}

#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(8)]
fn raw_response() {
    let b: [u8; 9] = kani::any();
    let n = kani::any::<u8>() as usize;
    kani::assume(n >= 1 && n <= 9);
    let mut o = [0; 34];
    let r = respond(&b, n, &mut o);
    let a = crate::model::reference::<7, 34>(&b, n);
    assert!(r.len() == a.len);
    let mut i = 0;
    while i < r.len() {
        assert!(r[i] == a.data[i]);
        if i + 1 < r.len() {
            assert!(r[i + 1] == a.data[i + 1]);
        }
        if i + 2 < r.len() {
            assert!(r[i + 2] == a.data[i + 2]);
        }
        if i + 3 < r.len() {
            assert!(r[i + 3] == a.data[i + 3]);
        }
        i += 4;
    }
    kani::cover!(r[0] == 0, "ok");
    kani::cover!(r[0] == 1, "malformed");
    kani::cover!(b[0] == 1 && r[0] == 1, "path malformed");
    kani::cover!(b[0] == 2 && r[0] == 1, "lex malformed");
    kani::cover!(b[0] == 3 && r[0] == 1, "agg malformed");
    kani::cover!(r[0] == 2, "unknown");
    kani::cover!(r[0] == 5, "class count");
    if b[0] == 2 && r[0] == 0 {
        kani::cover!(r[1] == 0, "lex0");
        kani::cover!(r[1] == 1, "lex1");
        kani::cover!(r[1] == 2, "lex2");
        kani::cover!(r[1] == 3, "lex3");
        kani::cover!(r[1] == 4, "lex4");
        kani::cover!(r[1] == 5, "lex5");
        kani::cover!(r[1] == 6, "lex6");
        kani::cover!(r[1] == 7, "lex7");
        kani::cover!(r[1] == 8, "lex8");
        kani::cover!(r[1] == 9, "lex9");
        kani::cover!(r[1] == 10, "lex10");
        kani::cover!(r[1] == 11, "lex11");
    }
    if b[0] == 3 && r[0] == 0 {
        kani::cover!(r[5] == 0, "aggregate lex0");
        kani::cover!(r[5] == 1, "aggregate lex1");
        kani::cover!(r[5] == 2, "aggregate lex2");
        kani::cover!(r[5] == 3, "aggregate lex3");
        kani::cover!(r[5] == 4, "aggregate lex4");
        kani::cover!(r[5] == 5, "aggregate lex5");
        kani::cover!(r[5] == 6, "aggregate lex6");
        kani::cover!(r[5] == 7, "aggregate lex7");
        kani::cover!(r[5] == 8, "aggregate lex8");
        kani::cover!(r[5] == 9, "aggregate lex9");
        kani::cover!(r[5] == 10, "aggregate lex10");
        kani::cover!(r[5] == 11, "aggregate lex11");
        kani::cover!(r[4] == 0, "cause0");
        kani::cover!(r[4] == 1, "cause1");
        kani::cover!(r[4] == 2, "cause2");
        kani::cover!(r[4] == 3, "cause3");
        kani::cover!(r[4] == 4, "cause4");
        kani::cover!(r[1] == 0, "decision0");
        kani::cover!(r[3] == 0, "kind0");
        kani::cover!(r[1] == 1, "decision1");
        kani::cover!(r[3] == 1, "kind1");
        kani::cover!(r[1] == 2, "decision2");
        kani::cover!(r[3] == 2, "kind2");
        kani::cover!(r[2] == 0, "tier0");
        kani::cover!(r[2] == 1, "tier1");
        kani::cover!(r[2] == 2, "tier2");
        kani::cover!(r[2] == 3, "tier3");
    }
}

// One one-byte rule in each list after appending. Repeated slash and dotted-root
// both reduce to the root.
#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(4)]
fn protected_and_append() {
    let g: [u8; 6] = kani::any();
    let p = if kani::any::<bool>() { 46 } else { 47 };
    let before = [
        1, 0, 2, 47, p, 0, 0, 0, 1, 0, 1, g[1], 0, 0, 0, 1, 0, 1, g[3], 0, 1, 0, 1, g[4], 0, 0,
    ];
    let after = [
        1, 0, 2, 47, p, 0, 1, 0, 1, g[0], 0, 1, 0, 1, g[1], 0, 1, 0, 1, g[2], 0, 1, 0, 1, g[3], 0,
        1, 0, 1, g[4], 0, 1, 0, 1, g[5],
    ];
    let mut x = [0; 8];
    let mut y = [0; 8];
    let a = respond(&after, after.len(), &mut x);
    let b = respond(&before, before.len(), &mut y);
    let allow = a[0] == 0 && a[1] == 0;
    // One ASCII glob can match the canonical slash only by a literal slash.
    // Neither wildcard consumes slash. Raw length 2, no free LF.
    let protected = g[0] == 47 && g[1] != 47;
    assert!(!allow || !protected);
    assert!(!allow || (b[0] == 0 && b[1] == 0));
    kani::cover!(allow, "allow after");
    kani::cover!(a[0] == 0 && a[1] == 5 && protected, "protected");
    kani::cover!(allow && g[0] == 47 && g[1] == 47, "safe");
    kani::cover!(a[0] == 0 && a[1] == 6, "allow miss");
    kani::cover!(a[0] == 0 && a[1] == 7 && b[0] == 0 && b[1] == 0, "new deny");
    kani::cover!(a[0] == 4, "bad policy");
}

#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(7)]
fn policy_bytes() {
    let g: [u8; 6] = kani::any();
    let allow = [
        1, 0, 2, 47, 46, 0, 1, 0, 1, g[0], 0, 1, 0, 1, g[1], 0, 1, 0, 1, g[2], 0, 1, 0, 1, g[3], 0,
        1, 0, 1, g[4], 0, 1, 0, 1, g[5],
    ];
    let default = [
        1, 0, 2, 47, 46, 0, 1, 0, 1, g[0], 0, 1, 0, 1, g[1], 0, 1, 0, 1, g[2], 0, 1, 0, 1, g[3], 0,
        0, 0, 1, 0, 1, g[5],
    ];
    let mut x = [0; 8];
    let mut y = [0; 8];
    let a = respond(&allow, allow.len(), &mut x);
    let d = respond(&default, default.len(), &mut y);
    assert!(a == crate::policy_spec::singleton(g, true).as_slice());
    assert!(d == crate::policy_spec::singleton(g, false).as_slice());
    kani::cover!(a[0] == 4 && d[0] == 4, "bad policy");
    kani::cover!(a[0] == 0 && a[1] == 0, "allowlist hit");
    kani::cover!(d[0] == 0 && d[1] == 0, "default allow");
    kani::cover!(a[0] == 0 && a[1] == 5 && d[1] == 5, "protected");
    kani::cover!(a[0] == 0 && a[1] == 6, "missing allow");
    kani::cover!(a[0] == 0 && a[1] == 7, "rule deny");
    kani::cover!(d[0] == 0 && d[1] == 8, "denylist");
}

#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(5)]
fn three_byte_paths() {
    let p: [u8; 3] = kani::any();
    let b = [
        1, 0, 3, p[0], p[1], p[2], 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    ];
    let mut out = [0; 8];
    let r = respond(&b, b.len(), &mut out);
    let (v, c, n) = crate::policy_spec::eval::<4>(&p, [&[]; 6]);
    assert!(r.len() == 4 + n && r[0] == 0 && r[1] == v && r[2] == 0 && r[3] == n as u8);
    let mut i = 0;
    while i < n {
        assert!(r[4 + i] == c[i]);
        i += 1
    }
    kani::cover!(r[1] == 0, "accepted");
    kani::cover!(r[1] == 1, "relative");
    kani::cover!(r[1] == 2, "invalid");
    kani::cover!(r[1] == 3, "wildcard");
    kani::cover!(r[1] == 4, "escape");
}

// Fixed pipeline, every class byte arbitrary including after a secret.
#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(39)]
fn wide_pipeline() {
    let cls: [u8; 19] = kani::any();
    let b = [
        3,
        0,
        37,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        124,
        97,
        kani::any::<bool>() as u8,
        0,
        19,
        cls[0],
        cls[1],
        cls[2],
        cls[3],
        cls[4],
        cls[5],
        cls[6],
        cls[7],
        cls[8],
        cls[9],
        cls[10],
        cls[11],
        cls[12],
        cls[13],
        cls[14],
        cls[15],
        cls[16],
        cls[17],
        cls[18],
    ];
    let mut ok = true;
    let mut secret = false;
    let mut read = true;
    let mut i = 0;
    while i < 19 {
        ok &= cls[i] <= 5;
        secret |= cls[i] == 5;
        read &= cls[i] == 0;
        i += 1;
    }
    let mut out = [0; 8];
    let r = respond(&b, b.len(), &mut out);
    assert!(r[0] != 0 || r[1] != 2 || (ok && read));
    assert!(!ok || !secret || (r[0] == 0 && r[1] == 0 && r[3] == 1));
    if ok {
        assert!(r == crate::model::fold::<8>(&cls).as_slice());
        kani::cover!(read && r[1] == 2, "all read");
        kani::cover!(secret && r[3] == 1, "secret");
        kani::cover!(
            cls[0] == 3 && cls[18] == 5 && r[7] == 18,
            "last secret after block"
        );
        kani::cover!(!secret && r[3] == 2, "classification");
        kani::cover!(r[1] == 1 && r[2] == 1, "reversible");
        kani::cover!(r[1] == 1 && r[2] == 2, "irreversible");
    } else {
        assert!(r == [1]);
        kani::cover!(cls[0] == 5 && cls[18] > 5, "malformed after secret");
    }
}

#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(4)]
fn default_append() {
    let g: [u8; 8] = kani::any();
    let before = [
        1, 0, 1, 47, 0, 1, 0, 1, g[0], 0, 1, 0, 1, g[1], 0, 1, 0, 1, g[2], 0, 1, 0, 1, g[3], 0, 0,
        0, 1, 0, 1, g[4],
    ];
    let after = [
        1, 0, 1, 47, 0, 2, 0, 1, g[0], 0, 1, g[5], 0, 1, 0, 1, g[1], 0, 2, 0, 1, g[2], 0, 1, g[6],
        0, 1, 0, 1, g[3], 0, 0, 0, 2, 0, 1, g[4], 0, 1, g[7],
    ];
    let mut x = [0; 8];
    let mut y = [0; 8];
    let a = respond(&after, after.len(), &mut x);
    let b = respond(&before, before.len(), &mut y);
    let allow = a[0] == 0 && a[1] == 0;
    let protected = (g[0] == 47 || g[5] == 47) && g[1] != 47;
    assert!(!allow || !protected);
    assert!(!allow || (b[0] == 0 && b[1] == 0));
    kani::cover!(allow, "allowed");
    kani::cover!(allow && g[3] == 47 && g[7] == 47, "override");
    kani::cover!(
        a[0] == 0 && a[1] == 5 && protected && g[3] == 47,
        "protected defeats override"
    );
    kani::cover!(a[0] == 0 && a[1] == 8 && b[1] == 0, "changed to denial");
    kani::cover!(a[0] == 4, "bad policy");
}

#[kani::proof]
#[kani::solver(minisat)]
#[kani::unwind(13)]
fn raw_safety() {
    let b: [u8; 14] = kani::any();
    let n = kani::any::<u8>() as usize;
    kani::assume(n >= 1 && n <= 14);
    let mut scratch = [0; 49];
    let r = respond(&b, n, &mut scratch);
    assert!(!r.is_empty() && r.len() <= 49);
    kani::cover!(r[0] == 0, "ok");
    kani::cover!(r[0] == 1, "malformed");
    kani::cover!(b[0] == 1 && r[0] == 1, "path malformed");
    kani::cover!(b[0] == 2 && r[0] == 1, "lex malformed");
    kani::cover!(b[0] == 3 && r[0] == 1, "agg malformed");
    kani::cover!(r[0] == 2, "unknown");
    kani::cover!(r[0] == 5, "class count");
    if b[0] == 2 && r[0] == 0 {
        kani::cover!(r[1] == 0, "lex0");
        kani::cover!(r[1] == 1, "lex1");
        kani::cover!(r[1] == 2, "lex2");
        kani::cover!(r[1] == 3, "lex3");
        kani::cover!(r[1] == 4, "lex4");
        kani::cover!(r[1] == 5, "lex5");
        kani::cover!(r[1] == 6, "lex6");
        kani::cover!(r[1] == 7, "lex7");
        kani::cover!(r[1] == 8, "lex8");
        kani::cover!(r[1] == 9, "lex9");
        kani::cover!(r[1] == 10, "lex10");
        kani::cover!(r[1] == 11, "lex11");
    }
    if b[0] == 3 && r[0] == 0 {
        kani::cover!(r[5] == 0, "aggregate lex0");
        kani::cover!(r[5] == 1, "aggregate lex1");
        kani::cover!(r[5] == 2, "aggregate lex2");
        kani::cover!(r[5] == 3, "aggregate lex3");
        kani::cover!(r[5] == 4, "aggregate lex4");
        kani::cover!(r[5] == 5, "aggregate lex5");
        kani::cover!(r[5] == 6, "aggregate lex6");
        kani::cover!(r[5] == 7, "aggregate lex7");
        kani::cover!(r[5] == 8, "aggregate lex8");
        kani::cover!(r[5] == 9, "aggregate lex9");
        kani::cover!(r[5] == 10, "aggregate lex10");
        kani::cover!(r[5] == 11, "aggregate lex11");
        kani::cover!(r[4] == 0, "cause0");
        kani::cover!(r[4] == 1, "cause1");
        kani::cover!(r[4] == 2, "cause2");
        kani::cover!(r[4] == 3, "cause3");
        kani::cover!(r[4] == 4, "cause4");
        kani::cover!(r[1] == 0, "decision0");
        kani::cover!(r[3] == 0, "kind0");
        kani::cover!(r[1] == 1, "decision1");
        kani::cover!(r[3] == 1, "kind1");
        kani::cover!(r[1] == 2, "decision2");
        kani::cover!(r[3] == 2, "kind2");
        kani::cover!(r[2] == 0, "tier0");
        kani::cover!(r[2] == 1, "tier1");
        kani::cover!(r[2] == 2, "tier2");
        kani::cover!(r[2] == 3, "tier3");
    }
}
