use std::io::Write;
use std::process::{Command, Stdio};

fn bin_path() -> String {
    env!("CARGO_BIN_EXE_gate").to_string()
}

fn frame(body: &[u8]) -> Vec<u8> {
    let mut out = Vec::with_capacity(4 + body.len());
    out.extend_from_slice(&(body.len() as u32).to_be_bytes());
    out.extend_from_slice(body);
    out
}

fn run_gate(input: &[u8]) -> (i32, Vec<u8>, Vec<u8>) {
    let mut child = Command::new(bin_path())
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("spawn gate");
    {
        let mut stdin = child.stdin.take().expect("stdin");
        let _ = stdin.write_all(input);
        // stdin dropped and closed before reading stdout
    }
    let output = child.wait_with_output().expect("wait gate");
    (
        output.status.code().unwrap_or(-1),
        output.stdout,
        output.stderr,
    )
}

#[test]
fn test_wrapper_clean_eof_and_multi_frame() {
    // Empty input -> exit 0, empty stdout, empty stderr
    let (code, out, err) = run_gate(&[]);
    assert_eq!(code, 0);
    assert!(out.is_empty());
    assert!(err.is_empty());

    // Multi-frame ordered responses
    let f1 = vec![0x99]; // UNKNOWN_OPCODE
    let f2 = vec![0x02, 0x00, 0x01, b'a']; // LEX "a"
    let f3 = vec![0x03, 0x00, 0x01, b'a', 0x00, 0x00, 0x01, 0x00]; // AGG "a" [READ]
    let mut input = Vec::new();
    input.extend_from_slice(&frame(&f1));
    input.extend_from_slice(&frame(&f2));
    input.extend_from_slice(&frame(&f3));

    let (code, out, err) = run_gate(&input);
    assert_eq!(code, 0);
    assert!(err.is_empty());

    let mut expected = Vec::new();
    expected.extend_from_slice(&frame(&gate_core::handle_frame(&f1)));
    expected.extend_from_slice(&frame(&gate_core::handle_frame(&f2)));
    expected.extend_from_slice(&frame(&gate_core::handle_frame(&f3)));
    assert_eq!(out, expected);
}

#[test]
fn test_wrapper_malformed_lengths_and_truncation() {
    // Length 0 -> exit 2, no output
    let (code, out, err) = run_gate(&0u32.to_be_bytes());
    assert_eq!(code, 2);
    assert!(out.is_empty());
    assert!(err.is_empty());

    // Length 65537 -> exit 2, no output
    let (code, out, err) = run_gate(&65537u32.to_be_bytes());
    assert_eq!(code, 2);
    assert!(out.is_empty());
    assert!(err.is_empty());

    // Truncated header (1, 2, 3 bytes) -> exit 2
    for n in 1..=3 {
        let (code, out, err) = run_gate(&vec![0u8; n]);
        assert_eq!(code, 2);
        assert!(out.is_empty());
        assert!(err.is_empty());
    }

    // Truncated body -> exit 2, no output
    let mut trunc_body = Vec::new();
    trunc_body.extend_from_slice(&10u32.to_be_bytes());
    trunc_body.extend_from_slice(&[0x02, 0x00, 0x01]);
    let (code, out, err) = run_gate(&trunc_body);
    assert_eq!(code, 2);
    assert!(out.is_empty());
    assert!(err.is_empty());

    // Valid frame followed by truncated frame -> first response flushed, then exit 2
    let f1 = vec![0x99];
    let mut mixed = frame(&f1);
    mixed.extend_from_slice(&5u32.to_be_bytes());
    mixed.extend_from_slice(&[0x01, 0x00]);
    let (code, out, err) = run_gate(&mixed);
    assert_eq!(code, 2);
    assert!(err.is_empty());
    assert_eq!(out, frame(&gate_core::handle_frame(&f1)));
}

#[test]
fn test_wrapper_max_frame_65536() {
    let mut max_body = vec![0x99];
    max_body.resize(65_536, 0x42);
    let (code, out, err) = run_gate(&frame(&max_body));
    assert_eq!(code, 0);
    assert!(err.is_empty());
    assert_eq!(out, frame(&[0x02])); // UNKNOWN_OPCODE
}
