//! Drives the compiled executable over real pipes (obligations W1 to W5).

mod common;
use common::*;
use gate_filter::wire::{respond, MAX_FRAME};
use std::io::{Read, Write};
use std::process::{Child, Command, Stdio};

fn spawn() -> Child {
    Command::new(env!("CARGO_BIN_EXE_gate-filter"))
        .env_clear()
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap()
}

/// Sends `input`, closes stdin; returns stdout and the exit code.
fn feed(input: &[u8]) -> (Vec<u8>, Option<i32>) {
    let mut child = spawn();
    let mut stdin = child.stdin.take().unwrap();
    let data = input.to_vec();
    let writer = std::thread::spawn(move || {
        let _ = stdin.write_all(&data); // the filter may exit first
    });
    let out = child.wait_with_output().unwrap();
    writer.join().unwrap();
    assert!(out.stderr.is_empty(), "{}", String::from_utf8_lossy(&out.stderr));
    (out.stdout, out.status.code())
}

fn sample_bodies() -> Vec<Vec<u8>> {
    let rules = Rules { protected: owned(&["**/secret/**"]), ..Rules::default() };
    vec![
        path_request(b"/a/./b", &rules),
        path_request(b"/a/secret/b\n", &rules),
        lex_request(b"cat f\xFF 2>/dev/null | wc"),
        lex_request(b"cat f\x00 2>/dev/null | wc"),
        lex_request(b"ls *"),
        agg_request(b"cat f | wc", 0, &[0, 0]),
        agg_request(b"cat f | wc", 1, &[0, 0]),
        agg_request(b"cat f | wc", 0, &[0, 6]),
        vec![0x7F, 1, 2, 3],
        vec![0x02],
    ]
}

#[test]
fn answers_a_stream_and_exits_zero() {
    let bodies = sample_bodies();
    let input: Vec<u8> = bodies.iter().flat_map(|b| frame(b)).collect();
    let want: Vec<u8> = bodies.iter().flat_map(|b| frame(&respond(b))).collect();
    assert_eq!(feed(&input), (want, Some(0)));
}

#[test]
fn empty_input_exits_zero() {
    assert_eq!(feed(b""), (vec![], Some(0)));
}

#[test]
fn bad_frames_exit_two_after_earlier_responses() {
    let good = frame(&lex_request(b"a"));
    let answer = frame(&respond(&lex_request(b"a")));
    let tails: [&[u8]; 8] = [
        &[0], &[0, 0, 0], &[0, 0, 0, 0], &[0, 0, 0, 5], &[0, 0, 0, 5, 2, 0],
        &[0, 1, 0, 1], &[0, 1, 0, 1, 2], &[0xFF, 0xFF, 0xFF, 0xFF],
    ];
    for tail in tails {
        assert_eq!(feed(tail), (vec![], Some(2)), "{tail:?}");
        let input = [&good[..], tail].concat();
        assert_eq!(feed(&input), (answer.clone(), Some(2)), "{tail:?}");
    }
}

#[test]
fn largest_frame_is_accepted() {
    let mut body = vec![0xAB; MAX_FRAME];
    assert_eq!(feed(&frame(&body)), (vec![0, 0, 0, 1, 2], Some(0)));
    body.push(0);
    assert_eq!(feed(&frame(&body)), (vec![], Some(2)));
}

#[test]
fn each_response_is_flushed_before_the_next_read() {
    let mut child = spawn();
    let mut stdin = child.stdin.take().unwrap();
    let mut stdout = child.stdout.take().unwrap();
    for body in sample_bodies() {
        stdin.write_all(&frame(&body)).unwrap();
        stdin.flush().unwrap();
        // Blocks forever if the filter buffers its answer.
        let want = frame(&respond(&body));
        let mut got = vec![0; want.len()];
        stdout.read_exact(&mut got).unwrap();
        assert_eq!(got, want);
    }
    drop(stdin);
    assert_eq!(child.wait().unwrap().code(), Some(0));
    let mut rest = Vec::new();
    stdout.read_to_end(&mut rest).unwrap();
    assert!(rest.is_empty());
}
