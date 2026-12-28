//! The wrapper (section 7.1): request frames on standard input, one response frame for each on
//! standard output.
#![forbid(unsafe_code)]

use std::io::{self, Read, Write};
use std::process::ExitCode;

const BROKEN_FRAME: u8 = 2;
const BROKEN_STREAM: u8 = 1;

fn main() -> ExitCode {
    match serve(&mut io::stdin().lock(), &mut io::stdout().lock()) {
        Ok(true) => ExitCode::SUCCESS,
        Ok(false) => ExitCode::from(BROKEN_FRAME),
        Err(_) => ExitCode::from(BROKEN_STREAM),
    }
}

/// Answers frames until the input ends. `false` when it doesn't end between two frames, or when
/// a length is wrong.
fn serve(input: &mut impl Read, output: &mut impl Write) -> io::Result<bool> {
    let mut length = Vec::new();
    let mut body = Vec::new();
    loop {
        fill(input, &mut length, 4)?;
        let size = match length[..] {
            [] => return Ok(true),
            [a, b, c, d] => u32::from_be_bytes([a, b, c, d]) as usize,
            _ => return Ok(false),
        };
        if size == 0 || size > commands::MAX_BODY {
            return Ok(false);
        }
        fill(input, &mut body, size)?;
        if body.len() < size {
            return Ok(false);
        }
        let response = commands::respond(&body);
        let mut frame = (response.len() as u32).to_be_bytes().to_vec();
        frame.extend(response);
        output.write_all(&frame)?;
        output.flush()?;
    }
}

/// Replaces `buffer` by the next `size` bytes, or by fewer when the input ends before.
fn fill(input: &mut impl Read, buffer: &mut Vec<u8>, size: usize) -> io::Result<()> {
    buffer.clear();
    input.take(size as u64).read_to_end(buffer)?;
    Ok(())
}
