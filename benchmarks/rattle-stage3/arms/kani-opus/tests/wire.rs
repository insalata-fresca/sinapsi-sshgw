//! Black-box tests of the executable: framing and exit codes (W1 to W5).

use std::io::{Read, Write};
use std::process::{Command, Stdio};

fn gate(input: &[u8]) -> (Vec<u8>, Option<i32>) {
    let mut c = Command::new(env!("CARGO_BIN_EXE_gate"))
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    let mut i = c.stdin.take().unwrap();
    let data = input.to_vec();
    let t = std::thread::spawn(move || {
        let _ = i.write_all(&data);
    });
    let o = c.wait_with_output().unwrap();
    t.join().unwrap();
    assert!(o.stderr.is_empty());
    (o.stdout, o.status.code())
}

fn frame(b: &[u8]) -> Vec<u8> {
    [&(b.len() as u32).to_be_bytes()[..], b].concat()
}

#[test]
fn framing() {
    let lex = frame(b"\x02\x00\x01a");
    let lexed = frame(b"\0\0\0\0\x01\0\x01\0\x01a");
    assert_eq!(gate(b""), (vec![], Some(0)));
    assert_eq!(gate(&[&lex[..], &frame(b"\x09zz"), &lex].concat()), ([&lexed[..], &frame(b"\x02"), &lexed].concat(), Some(0)));
    for bad in [&[0u8, 0, 0, 0][..], &[0, 1, 0, 1], &[0xFF; 4], &[0], &[0, 0, 0], &[0, 0, 0, 2, 2], &[0, 0, 0, 1]] {
        assert_eq!(gate(bad), (vec![], Some(2)));
        assert_eq!(gate(&[&lex[..], bad].concat()), (lexed.clone(), Some(2)));
    }
    let mut big = vec![9u8; 65_536];
    assert_eq!(gate(&frame(&big)), (frame(b"\x02"), Some(0)));
    big[0] = 1;
    assert_eq!(gate(&frame(&big)), (frame(b"\x01"), Some(0)));
}

/// Each response arrives before the next request is sent.
#[test]
fn flushes_after_each_frame() {
    let mut c = Command::new(env!("CARGO_BIN_EXE_gate")).stdin(Stdio::piped()).stdout(Stdio::piped()).spawn().unwrap();
    let (mut i, mut o) = (c.stdin.take().unwrap(), c.stdout.take().unwrap());
    for _ in 0..100 {
        for part in frame(b"\x03\0\x01a\0\0\x01\0").chunks(3) {
            i.write_all(part).unwrap();
            i.flush().unwrap();
        }
        let mut r = [0; 12];
        o.read_exact(&mut r).unwrap();
        assert_eq!(r, [0, 0, 0, 8, 0, 2, 0, 0, 0, 0, 0xFF, 0xFF]);
    }
    drop(i);
    assert_eq!(c.wait().unwrap().code(), Some(0));
}
