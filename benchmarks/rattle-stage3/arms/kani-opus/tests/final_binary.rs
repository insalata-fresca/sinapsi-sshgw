//! Every printed example of sections 4, 5.3, 6.2 and 6.4, frame errors, end of
//! input and cap edges against one executable: `GATE_BIN`, or the one that
//! cargo builds for this test.

#[allow(dead_code)]
#[path = "../src/examples.rs"]
mod examples;

use std::io::Write;
use std::process::{Command, Stdio};

fn gate(input: Vec<u8>) -> (Vec<u8>, Option<i32>) {
    let bin = std::env::var("GATE_BIN").unwrap_or(env!("CARGO_BIN_EXE_gate").into());
    let mut c = Command::new(bin)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    let mut i = c.stdin.take().unwrap();
    let t = std::thread::spawn(move || drop(i.write_all(&input)));
    let o = c.wait_with_output().unwrap();
    t.join().unwrap();
    assert!(o.stderr.is_empty());
    (o.stdout, o.status.code())
}

fn frame(b: &[u8]) -> Vec<u8> {
    [&(b.len() as u32).to_be_bytes()[..], b].concat()
}

fn bytes(s: &[u8]) -> Vec<u8> {
    [&(s.len() as u16).to_be_bytes()[..], s].concat()
}

fn path_body(path: &[u8], lists: &[&[&[u8]]; 6]) -> Vec<u8> {
    let mut v = [&[1], &bytes(path)[..]].concat();
    for l in lists {
        v.extend((l.len() as u16).to_be_bytes());
        l.iter().for_each(|e| v.extend(bytes(e)));
    }
    v
}

#[test]
fn all_examples_and_edges() {
    // (request body, response body)
    let mut cases: Vec<(Vec<u8>, Vec<u8>)> = vec![];
    for (lists, path, verdict, canonical) in examples::EVAL {
        cases.push((path_body(path, lists), [&[0, verdict], &bytes(canonical)[..]].concat()));
    }
    for (glob, s, want) in examples::MATCH {
        // As the only `deny` entry. Inputs that are not paths get a leading "/",
        // and "/demo/" is reached through the raw path of a `protected` rule.
        let (g, p) = if s.first() == Some(&b'/') { (glob.to_vec(), s.to_vec()) } else { ([b"/", glob].concat(), [b"/", s].concat()) };
        let slash = p.len() > 1 && p.ends_with(b"/");
        let rule: &[&[u8]] = &[&g];
        let none: &[&[u8]] = &[];
        let body = if slash { path_body(&p, &[rule, none, none, none, none, none]) } else { path_body(&p, &[none, none, none, none, none, rule]) };
        let canonical = if slash { &p[..p.len() - 1] } else { &p[..] };
        let verdict = if !want { 0 } else if slash { 5 } else { 8 };
        cases.push((body, [&[0, verdict], &bytes(canonical)[..]].concat()));
    }
    for (body, payload) in examples::LEX.iter().chain(examples::PIPELINE) {
        cases.push((body.to_vec(), [&[0], *payload].concat()));
    }
    let lex = |c: Vec<u8>| [&[2], &bytes(&c)[..]].concat();
    let long = vec![b'a'; 24_576];
    cases.push((lex(long.clone()), [&[0, 0, 0, 0, 1, 0, 1], &bytes(&long)[..]].concat()));
    cases.push((lex(vec![b'a'; 24_577]), vec![3]));
    cases.push((lex("a|".repeat(64).into_bytes()), vec![0, 10, 0]));
    cases.push((lex(["a"; 65].join("|").into_bytes()), vec![3]));
    cases.push((lex(["a"; 513].join(" ").into_bytes()), vec![3]));
    let none: [&[&[u8]]; 6] = [&[]; 6];
    let p = [&b"/"[..], &[b'a'; 4095]].concat();
    cases.push((path_body(&p, &none), [&[0, 0], &bytes(&p)[..]].concat()));
    cases.push((path_body(&[&p[..], b"a"].concat(), &none), vec![3]));
    cases.push((path_body(b"/a", &[&[b"\xFF"], &[], &[], &[], &[], &[]]), vec![4]));
    cases.push((path_body(b"/a", &[&[], &[b"A"], &[], &[], &[], &[]]), vec![4]));
    cases.push((vec![9; 65_536], vec![2]));
    cases.push((vec![1], vec![1]));
    cases.push((b"\x02\0\x01ab".to_vec(), vec![1]));
    cases.push((b"\x03\0\x01a\x02\0\x01\0".to_vec(), vec![1]));
    cases.push((b"\x03\0\x01a\0\0\x01\x06".to_vec(), vec![1]));
    cases.push((b"\x03\0\x01a\0\0\0".to_vec(), vec![5]));

    let input: Vec<u8> = cases.iter().flat_map(|c| frame(&c.0)).collect();
    let want: Vec<u8> = cases.iter().flat_map(|c| frame(&c.1)).collect();
    assert!(gate(input.clone()) == (want.clone(), Some(0)));
    for (request, response) in &cases {
        assert!(gate(frame(request)) == (frame(response), Some(0)), "{:?}", &request[..request.len().min(80)]);
    }
    for bad in [&[0u8, 0, 0, 0][..], &[0, 1, 0, 1], &[0xFF; 4], &[0], &[0, 0, 0], &[0, 0, 0, 2, 2], &[0, 0, 0, 1]] {
        assert!(gate([&input[..], bad].concat()) == (want.clone(), Some(2)));
    }
    eprintln!("{} frames", cases.len());
}
