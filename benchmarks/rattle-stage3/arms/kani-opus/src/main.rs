//! Trusted shim: framing and I/O only (sections 7.1 and 8, W1 to W5).
#![forbid(unsafe_code)]

use gate_core::{respond, Scratch, MAX_BODY, MAX_PATH};
use std::io::{self, ErrorKind, Read, Write};
use std::process::ExitCode;

/// Fills `buf`, or returns how many bytes came before the end of input.
fn fill(input: &mut impl Read, buf: &mut [u8]) -> io::Result<usize> {
    let mut n = 0;
    while n < buf.len() {
        match input.read(&mut buf[n..]) {
            Ok(0) => break,
            Ok(k) => n += k,
            Err(e) if e.kind() == ErrorKind::Interrupted => {}
            Err(e) => return Err(e),
        }
    }
    Ok(n)
}

/// Serves frames. `Ok(true)` is a clean end of input at a frame boundary.
fn serve(input: &mut impl Read, output: &mut impl Write) -> io::Result<bool> {
    let mut body = vec![0u8; MAX_BODY];
    let mut out = vec![0u8; 4 + MAX_BODY];
    let (mut canonical_key, mut raw_key) = (vec![0u16; MAX_PATH], vec![0u16; MAX_PATH]);
    let (mut canonical_row, mut raw_row) = (vec![false; MAX_PATH + 1], vec![false; MAX_PATH + 1]);
    let mut scratch = Scratch {
        canonical_key: &mut canonical_key,
        raw_key: &mut raw_key,
        canonical_row: &mut canonical_row,
        raw_row: &mut raw_row,
    };
    loop {
        let mut header = [0u8; 4];
        match fill(input, &mut header)? {
            0 => return Ok(true),
            4 => {}
            _ => return Ok(false),
        }
        let len = u32::from_be_bytes(header) as usize;
        if len == 0 || len > MAX_BODY || fill(input, &mut body[..len])? != len {
            return Ok(false);
        }
        let n = respond(&body[..len], &mut scratch, &mut out[4..]);
        out[..4].copy_from_slice(&(n as u32).to_be_bytes());
        output.write_all(&out[..4 + n])?;
        output.flush()?;
    }
}

fn main() -> ExitCode {
    match serve(&mut io::stdin().lock(), &mut io::stdout().lock()) {
        Ok(true) => ExitCode::SUCCESS,
        _ => ExitCode::from(2),
    }
}
