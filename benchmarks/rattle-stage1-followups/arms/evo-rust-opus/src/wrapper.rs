//! The framing loop around the core (section 7.1, obligations W1 to W5).

use std::io::{self, ErrorKind, Read, Write};

use crate::wire::{respond, MAX_FRAME};

/// How the request stream ended.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum End {
    /// End of input exactly at a frame boundary.
    Clean,
    /// A length outside `1..=65536`, or end of input inside a frame.
    BadFrame,
}

/// Answers frames from `input` on `output` until the stream ends.
pub fn run(input: &mut impl Read, output: &mut impl Write) -> io::Result<End> {
    let mut body = vec![0; MAX_FRAME];
    loop {
        let mut header = [0; 4];
        match fill(input, &mut header)? {
            0 => return Ok(End::Clean),
            4 => {}
            _ => return Ok(End::BadFrame),
        }
        let length = u32::from_be_bytes(header) as usize;
        if length == 0 || length > MAX_FRAME {
            return Ok(End::BadFrame);
        }
        if fill(input, &mut body[..length])? != length {
            return Ok(End::BadFrame);
        }

        let response = respond(&body[..length]);
        output.write_all(&(response.len() as u32).to_be_bytes())?;
        output.write_all(&response)?;
        output.flush()?;
    }
}

/// Reads until `buf` is full or input ends; returns the number of bytes read.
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
