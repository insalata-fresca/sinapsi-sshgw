#![forbid(unsafe_code)]
use std::io::{Read, Write};
use std::process::{Command, Stdio};

fn frame(body: &[u8]) -> Vec<u8> {
    let mut bytes = (body.len() as u32).to_be_bytes().to_vec();
    bytes.extend_from_slice(body);
    bytes
}
fn start() -> std::process::Child {
    Command::new(env!("CARGO_BIN_EXE_gate-filter"))
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap()
}
fn run(data: &[u8], code: i32, want: &[u8]) {
    let mut child = start();
    child.stdin.take().unwrap().write_all(data).unwrap();
    let out = child.wait_with_output().unwrap();
    assert_eq!(out.status.code(), Some(code));
    assert_eq!(out.stdout, want);
    assert!(out.stderr.is_empty());
}

#[test]
fn w1_w2_w4_w5_interactive() {
    run(&[], 0, &[]);
    let mut child = start();
    let mut input = child.stdin.take().unwrap();
    let mut output = child.stdout.take().unwrap();
    let mut path = vec![1, 0, 2, b'/', b'.'];
    path.extend([0; 12]);
    let mut invalid = path.clone();
    invalid[5..7].copy_from_slice(&[0, 1]);
    invalid.splice(7..7, [0, 1, 255]);
    let mut large = vec![2, 0xff, 0xfd];
    large.resize(65536, 0);
    for (body, want) in [
        (vec![255; 65536], vec![2]),
        (vec![2, 0], vec![1]),
        (large, vec![3]),
        (invalid, vec![4]),
        (vec![3, 0, 1, b'x', 0, 0, 0], vec![5]),
        (path, vec![0, 0, 0, 1, b'/']),
        (vec![2, 0, 2, 0, 255], vec![0, 0x0c, 0]),
        (
            vec![3, 0, 1, 0, 1, 0, 0],
            vec![0, 0, 3, 1, 3, 0x0c, 255, 255],
        ),
        (
            vec![2, 0, 2, 128, 255],
            vec![0, 0, 0, 0, 1, 0, 1, 0, 2, 128, 255],
        ),
        (
            vec![3, 0, 1, b'x', 0, 0, 1, 0],
            vec![0, 2, 0, 0, 0, 0, 255, 255],
        ),
    ] {
        for part in frame(&body).chunks(257) {
            input.write_all(part).unwrap();
        }
        // Read a whole reply before sending anything else, with stdin open.
        let expected = frame(&want);
        let mut got = vec![0; expected.len()];
        output.read_exact(&mut got).unwrap();
        assert_eq!(got, expected);
    }
    drop(input);
    assert_eq!(output.read(&mut [0; 1]).unwrap(), 0);
    let out = child.wait_with_output().unwrap();
    assert!(out.status.success() && out.stderr.is_empty());
}

#[test]
fn w3_bad_length_and_every_truncation() {
    let good = frame(&[2, 0, 1, b';']);
    let reply = frame(&[0, 4, 0]);
    let next = frame(&[3, 0, 1, b'x', 0, 0, 1, 0]);
    for n in 1..next.len() {
        run(&[&good[..], &next[..n]].concat(), 2, &reply);
    }
    for len in [0u32, 65537, u32::MAX] {
        run(&[&good[..], &len.to_be_bytes(), &next].concat(), 2, &reply);
    }
    run(
        &[&good[..], &good].concat(),
        0,
        &[&reply[..], &reply].concat(),
    );
}
