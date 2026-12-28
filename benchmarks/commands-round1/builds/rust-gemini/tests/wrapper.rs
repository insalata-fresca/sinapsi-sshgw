#![forbid(unsafe_code)]

mod common;

use std::io::{self, Read, Write};
use std::process::{Command, Stdio};

use commands::frame::run_stream;
use commands::handle_request;
use commands::proto::{MAX_FRAME_LEN, STATUS_OK, STATUS_UNKNOWN_OPCODE};
use common::{decode_response, encode_request, frame_bytes, spec_9_1_table};

/// Reader that yields at most 1 byte per call and injects EINTR every other call.
struct SlowInterruptReader<'a> {
    data: &'a [u8],
    pos: usize,
    tick: usize,
}

impl<'a> Read for SlowInterruptReader<'a> {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        self.tick += 1;
        if self.tick % 2 == 1 {
            return Err(io::Error::new(io::ErrorKind::Interrupted, "simulated eintr"));
        }
        if self.pos >= self.data.len() || buf.is_empty() {
            return Ok(0);
        }
        buf[0] = self.data[self.pos];
        self.pos += 1;
        Ok(1)
    }
}

#[test]
fn test_wrapper_in_memory_w1_to_w5() {
    // W2: empty input -> exit 0, no output
    let mut out = Vec::new();
    assert_eq!(run_stream([].as_slice(), &mut out, handle_request), 0);
    assert!(out.is_empty());

    // W3: partial header (1, 2, 3 bytes) -> exit 2, no output
    for n in 1..=3 {
        let mut out = Vec::new();
        assert_eq!(run_stream(&vec![0u8; n][..], &mut out, handle_request), 2);
        assert!(out.is_empty());
    }

    // W3: length 0 or > 262144 -> exit 2, no output
    for bad_len in [0u32, (MAX_FRAME_LEN as u32) + 1, u32::MAX] {
        let mut inp = bad_len.to_be_bytes().to_vec();
        inp.extend_from_slice(&[0u8; 16]);
        let mut out = Vec::new();
        assert_eq!(run_stream(inp.as_slice(), &mut out, handle_request), 2);
        assert!(out.is_empty());
    }

    // W3: EOF inside body -> exit 2, no output
    let mut trunc = 10u32.to_be_bytes().to_vec();
    trunc.extend_from_slice(&[0x02; 9]);
    let mut out = Vec::new();
    assert_eq!(run_stream(trunc.as_slice(), &mut out, handle_request), 2);
    assert!(out.is_empty());

    // W1, W4, W5: multi-frame with 1-byte reads + EINTR, then clean EOF
    let t = spec_9_1_table();
    let req1 = encode_request(&t, &[vec![b"demo".to_vec(), b"/a".to_vec()]]);
    let req2 = vec![0x99, 0x01, 0x02]; // UNKNOWN_OPCODE
    let req3 = encode_request(&t, &[]); // zero stages -> OK empty
    let mut stream = Vec::new();
    stream.extend_from_slice(&frame_bytes(&req1));
    stream.extend_from_slice(&frame_bytes(&req2));
    stream.extend_from_slice(&frame_bytes(&req3));

    let reader = SlowInterruptReader {
        data: &stream,
        pos: 0,
        tick: 0,
    };
    let mut out = Vec::new();
    assert_eq!(run_stream(reader, &mut out, handle_request), 0);

    let mut expected = Vec::new();
    expected.extend_from_slice(&frame_bytes(&handle_request(&req1)));
    expected.extend_from_slice(&frame_bytes(&handle_request(&req2)));
    expected.extend_from_slice(&frame_bytes(&handle_request(&req3)));
    assert_eq!(out, expected);

    // Valid frame followed by truncated frame -> first response written, exit 2
    let mut mixed = frame_bytes(&req2);
    mixed.extend_from_slice(&[0x00, 0x00, 0x00, 0x05, 0x02, 0x02]);
    let mut out = Vec::new();
    assert_eq!(run_stream(mixed.as_slice(), &mut out, handle_request), 2);
    assert_eq!(out, frame_bytes(&[STATUS_UNKNOWN_OPCODE]));
}

#[test]
fn test_real_binary_interactive_flush_and_section_9_5() {
    let mut bins = vec![std::path::PathBuf::from(env!("CARGO_BIN_EXE_commands"))];
    let out_bin = std::path::PathBuf::from("out/commands");
    if out_bin.exists() {
        bins.push(out_bin);
    }
    for bin in &bins {
        run_binary_checks(bin);
    }
}

fn run_binary_checks(bin: &std::path::Path) {

    // 1. Interactive step-by-step pipe test proving W4 (flushed before reading next frame!)
    let mut child = Command::new(bin)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("spawn commands binary");

    let mut stdin = child.stdin.take().unwrap();
    let mut stdout = child.stdout.take().unwrap();

    let t = spec_9_1_table();
    let frames = [
        encode_request(&t, &[vec![b"demo".to_vec(), b"/x".to_vec()]]),
        vec![0x02],
        encode_request(&t, &[vec![b"tool".to_vec(), b"show".to_vec()]]),
    ];

    for body in &frames {
        stdin.write_all(&frame_bytes(body)).unwrap();
        stdin.flush().unwrap();

        let mut hdr = [0u8; 4];
        stdout.read_exact(&mut hdr).unwrap();
        let rlen = u32::from_be_bytes(hdr) as usize;
        let mut rbuf = vec![0u8; rlen];
        stdout.read_exact(&mut rbuf).unwrap();
        assert_eq!(rbuf, handle_request(body));
    }
    drop(stdin);
    let status = child.wait().unwrap();
    assert_eq!(status.code(), Some(0));

    // 2. Section 9.5 lengths on real binary
    for &(len, expect_resp, expect_exit) in &[
        (0u32, false, 2),
        (65_537u32, true, 0),
        (262_144u32, true, 0),
        (262_145u32, false, 2),
    ] {
        let mut child = Command::new(bin)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn()
            .expect("spawn commands binary");
        {
            let mut sin = child.stdin.take().unwrap();
            let mut input = Vec::with_capacity(4 + len as usize);
            input.extend_from_slice(&len.to_be_bytes());
            input.resize(4 + len as usize, 0x00);
            let _ = sin.write_all(&input);
        }
        let output = child.wait_with_output().unwrap();
        assert_eq!(output.status.code(), Some(expect_exit), "len={len}");
        assert!(output.stderr.is_empty(), "stderr must be empty");
        if expect_resp {
            assert_eq!(output.stdout, vec![0, 0, 0, 1, STATUS_UNKNOWN_OPCODE]);
        } else {
            assert!(output.stdout.is_empty());
        }
    }

    // 3. Empty stdin -> exit 0, empty stdout, empty stderr
    let mut child = Command::new(bin)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    drop(child.stdin.take());
    let output = child.wait_with_output().unwrap();
    assert_eq!(output.status.code(), Some(0));
    assert!(output.stdout.is_empty());
    assert!(output.stderr.is_empty());

    // 4. Verify OK round-trip on real binary
    let mut child = Command::new(bin)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .spawn()
        .unwrap();
    let req = encode_request(&t, &[vec![b"walk".to_vec(), b"/a".to_vec()]]);
    child
        .stdin
        .take()
        .unwrap()
        .write_all(&frame_bytes(&req))
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert_eq!(output.status.code(), Some(0));
    let (st, entries) = decode_response(&output.stdout[4..]);
    assert_eq!(st, STATUS_OK);
    assert_eq!(entries.len(), 1);
}
