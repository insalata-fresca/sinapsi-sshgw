// Trusted framing shim: length, body, one core call, length, response, flush, exit code.
#![forbid(unsafe_code)]
use std::io::{ErrorKind, Read, Write};
use std::process::ExitCode;

/// Reads until `buf` is full or the input ends; returns the number of bytes read.
fn fill(input: &mut impl Read, buf: &mut [u8]) -> Option<usize> {
    let mut n = 0;
    while n < buf.len() {
        match input.read(&mut buf[n..]) {
            Ok(0) => break,
            Ok(k) => n += k,
            Err(e) if e.kind() == ErrorKind::Interrupted => {}
            Err(_) => return None,
        }
    }
    Some(n)
}

fn main() -> ExitCode {
    let mut input = std::io::stdin().lock();
    let mut output = std::io::stdout().lock();
    loop {
        let mut head = [0u8; 4];
        match fill(&mut input, &mut head) {
            Some(0) => return ExitCode::SUCCESS,
            Some(4) => {}
            _ => return ExitCode::from(2),
        }
        let len = u32::from_be_bytes(head) as usize;
        if len == 0 || len > 65536 {
            return ExitCode::from(2);
        }
        let mut body = vec![0u8; len];
        if fill(&mut input, &mut body) != Some(len) {
            return ExitCode::from(2);
        }
        let response = gate_core::handle(&body);
        let mut frame = Vec::with_capacity(4 + response.len());
        frame.extend_from_slice(&(response.len() as u32).to_be_bytes());
        frame.extend_from_slice(&response);
        if output.write_all(&frame).is_err() || output.flush().is_err() {
            return ExitCode::from(2);
        }
    }
}
