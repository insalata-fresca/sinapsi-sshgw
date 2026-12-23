#![forbid(unsafe_code)]
#[path = "../src/examples.rs"]
mod examples;
use examples::*;
use gate_core::respond;
use std::io::{Read, Write};
use std::process::{Command, Stdio};
fn put(b: &mut Vec<u8>, n: usize) {
    b.extend((n as u16).to_be_bytes())
}
fn blob(b: &mut Vec<u8>, s: &[u8]) {
    put(b, s.len());
    b.extend(s)
}
fn request(op: u8, s: &[u8]) -> Vec<u8> {
    let mut b = vec![op];
    blob(&mut b, s);
    b
}
fn path(p: &[u8], lists: [&[&str]; 6]) -> Vec<u8> {
    let mut b = request(1, p);
    for l in lists {
        put(&mut b, l.len());
        for x in l {
            blob(&mut b, x.as_bytes())
        }
    }
    b
}
fn agg(c: &[u8], f: u8, x: &[u8]) -> Vec<u8> {
    let mut b = request(3, c);
    b.push(f);
    blob(&mut b, x);
    b
}
fn pipe(cases: &[(Vec<u8>, Vec<u8>)], tail: &[u8], exit: i32) {
    let mut child = Command::new("timeout")
        .args(["30", env!("CARGO_BIN_EXE_gate")])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    let mut input = child.stdin.take().unwrap();
    let out = child.stdout.as_mut().unwrap();
    for (b, r) in cases {
        assert_eq!(
            respond(b, b.len(), &mut [0; 73735]),
            *r,
            "body {:?}",
            &b[..b.len().min(100)]
        );
        input.write_all(&(b.len() as u32).to_be_bytes()).unwrap();
        input.write_all(b).unwrap();
        let mut z = [0; 4];
        out.read_exact(&mut z).unwrap();
        assert_eq!(u32::from_be_bytes(z) as usize, r.len());
        let mut y = vec![0; r.len()];
        out.read_exact(&mut y).unwrap();
        assert_eq!(&y, r);
    }
    input.write_all(tail).unwrap();
    drop(input);
    let result = child.wait_with_output().unwrap();
    assert_eq!(result.status.code(), Some(exit));
    assert!(result.stdout.is_empty() && result.stderr.is_empty());
}
#[test]
fn printed() {
    assert_eq!(GLOBS.len(), 16);
    let mut v = vec![];
    for (k, &(p, d, c)) in PATHS.iter().enumerate() {
        let mut r = vec![0, d];
        blob(&mut r, c.as_bytes());
        v.push((path(p, policy(k >= 15)), r));
    }
    for &(c, r) in COMMANDS {
        v.push((request(2, c), r.to_vec()))
    }
    for (x, r) in CLASSES {
        v.push((agg(b"a|b|c", 0, &x), r.to_vec()))
    }
    pipe(&v, &[], 0);
}
#[test]
fn framing() {
    pipe(&[], &[], 0);
    for s in [
        &[0][..],
        &[0, 1],
        &[0, 0, 0],
        &[0; 4],
        &[0, 1, 0, 1],
        &[0, 0, 0, 1],
        &[0, 0, 0, 2, 1],
    ] {
        pipe(&[(vec![2], vec![1]), (vec![99], vec![2])], s, 2)
    }
}
#[test]
fn boundaries() {
    let empty: [&[&str]; 6] = [&[]; 6];
    let mut cases = vec![
        (vec![9; 65536], vec![2]),
        (vec![1; 65536], vec![1]),
        (vec![2, 0, 0, 1], vec![1]),
        (agg(b"", 2, &[]), vec![1]),
        (agg(b"", 0, &[6]), vec![1]),
        (agg(b"a", 1, &[]), vec![5]),
        (agg(b"\xff", 1, &[]), vec![0, 0, 3, 2, 1, 0, 255, 255]),
        (
            agg("　".as_bytes(), 1, &[]),
            vec![0, 0, 3, 2, 2, 0, 255, 255],
        ),
        (agg(b">&2", 1, &[]), vec![0, 0, 3, 2, 4, 0, 255, 255]),
        (agg(b"*", 0, &[]), vec![0, 0, 3, 1, 3, 11, 255, 255]),
    ];
    for k in 0..=1 {
        let n = 24576 + k;
        let mut r = vec![0, 0, 0, 0, 1, 0, 1];
        blob(&mut r, &vec![0; n]);
        cases.push((request(2, &vec![0; n]), if k == 0 { r } else { vec![3] }));
        cases.push((
            agg(&vec![0; n], 0, &[0]),
            if k == 0 {
                vec![0, 2, 0, 0, 0, 0, 255, 255]
            } else {
                vec![3]
            },
        ));
        let p = vec![47; 4096 + k];
        cases.push((
            path(&p, empty),
            if k == 0 {
                vec![0, 0, 0, 1, 47]
            } else {
                vec![3]
            },
        ));
        let mut lists = empty;
        let rules = vec![""; 256 + k];
        lists[0] = &rules;
        cases.push((
            path(b"/", lists),
            if k == 0 {
                vec![0, 0, 0, 1, 47]
            } else {
                vec![3]
            },
        ));
        let safe = vec![""; 32 + k];
        lists = empty;
        lists[1] = &safe;
        cases.push((
            path(b"/", lists),
            if k == 0 {
                vec![0, 0, 0, 1, 47]
            } else {
                vec![3]
            },
        ));
        let g = "a".repeat(256 + k);
        let globs = [g.as_str()];
        lists = empty;
        lists[0] = &globs;
        lists[1] = &globs;
        cases.push((
            path(b"/", lists),
            if k == 0 {
                vec![0, 0, 0, 1, 47]
            } else {
                vec![3]
            },
        ));
        let c = vec!["a"; 64 + k].join("|");
        cases.push((
            agg(c.as_bytes(), 0, &vec![0; 64 + k]),
            if k == 0 {
                vec![0, 2, 0, 0, 0, 0, 255, 255]
            } else {
                vec![3]
            },
        ));
        for (sep, n) in [("|", 64), (" ", 512)] {
            let mut cmd = vec!["a"; n + k].join(sep);
            let mut out = vec![0, 0, 0];
            let stages = if sep == "|" { n } else { 1 };
            put(&mut out, stages);
            for _ in 0..stages {
                put(&mut out, n / stages);
                for _ in 0..n / stages {
                    blob(&mut out, b"a")
                }
            }
            cases.push((
                request(2, cmd.as_bytes()),
                if k == 0 { out } else { vec![3] },
            ));
            cmd.push(';');
            cases.push((request(2, cmd.as_bytes()), vec![0, 4, 0]));
        }
    }
    let mut lists = empty;
    lists[1] = &["X"];
    cases.push((path(b"/", lists), vec![4]));
    cases.push((path(&vec![47; 4097], lists), vec![3]));
    let mut bad = path(b"/", lists);
    bad.push(0);
    cases.push((bad, vec![1]));
    lists = empty;
    lists[0] = &["x"];
    let mut bad = path(b"/", lists);
    bad[8] = 255;
    cases.push((bad, vec![4]));
    pipe(&cases, &[], 0);
}
#[test]
fn large_frame() {
    let mut p = vec![b'a'; 4096];
    p[0] = 47;
    let pattern = "*?".repeat(128);
    let globs = vec![pattern.as_str(); 238];
    let mut r = vec![0, 0];
    blob(&mut r, &p);
    pipe(&[(path(&p, [&globs, &[], &[], &[], &[], &[]]), r)], &[], 0);
}

#[test]
fn precedence() {
    let mut c = vec![
        (request(2, &vec![59; 65533]), vec![3]),
        (agg(b"a|b", 0, &[5, 6]), vec![1]),
        (agg(&vec![255; 24577], 0, &[7]), vec![1]),
        (agg(b"", 0, &[]), vec![0, 0, 3, 2, 2, 0, 255, 255]),
        (agg(b"\xff", 0, &[0; 65]), vec![3]),
        (agg(b"\n", 1, &[]), vec![0, 0, 3, 2, 2, 0, 255, 255]),
        (agg(b"\nq", 1, &[]), vec![0, 0, 3, 1, 3, 8, 255, 255]),
        (agg(b"q|", 0, &[0]), vec![0, 0, 3, 2, 3, 10, 255, 255]),
        (agg(b"a|b|c", 0, &[3, 1, 4]), vec![0, 0, 3, 2, 0, 0, 0, 0]),
        (agg(b"a|b|c", 0, &[3, 5, 5]), vec![0, 0, 3, 1, 0, 0, 0, 1]),
        (
            agg(b"a|b|c", 0, &[0, 0, 0]),
            vec![0, 2, 0, 0, 0, 0, 255, 255],
        ),
        (agg(b"foo", 1, &[0]), vec![0, 2, 0, 0, 0, 0, 255, 255]),
        (agg(&b"a ".repeat(513), 0, &[]), vec![3]),
        (
            agg(&b"a|".repeat(65), 0, &[]),
            vec![0, 0, 3, 2, 3, 10, 255, 255],
        ),
        (request(2, b"\"\\\""), vec![0, 1, 0]),
        (request(2, b"\""), vec![0, 9, 0]),
        (request(2, b"a\r"), vec![0, 8, 13]),
        (request(2, b"12>&222x"), vec![0, 6, 0]),
        (request(2, b"&>>/dev/null"), vec![0; 5]),
    ];
    for s in ["\x1f", "X", "é", "\x7f"] {
        c.push((path(b"", [&[], &[s], &[], &[], &[], &[]]), vec![4]))
    }
    let mut trailing = agg(b"", 0, &[0; 65]);
    trailing.push(1);
    c.push((trailing, vec![1]));
    let mut bad = path(b"/", [&[], &[], &[], &[], &["**"], &["X"]]);
    *bad.last_mut().unwrap() = 255;
    c.push((bad, vec![4]));
    pipe(&c, &[], 0);
}
