#![forbid(unsafe_code)]

use std::io::{self, ErrorKind, Read, Write};
use std::process::ExitCode;

use gate_filter::process_frame;
use gate_filter::protocol::MAX_FRAME_BODY;

enum HeaderRead {
    Length(usize),
    EofAtBoundary,
    InvalidOrTruncated,
}

fn read_frame_header<R: Read>(reader: &mut R) -> HeaderRead {
    let mut hdr = [0u8; 4];
    let mut filled = 0usize;
    while filled < 4 {
        match reader.read(&mut hdr[filled..]) {
            Ok(0) => {
                return if filled == 0 {
                    HeaderRead::EofAtBoundary
                } else {
                    HeaderRead::InvalidOrTruncated
                };
            }
            Ok(n) => filled += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return HeaderRead::InvalidOrTruncated,
        }
    }
    let len = u32::from_be_bytes(hdr);
    if len == 0 || len > MAX_FRAME_BODY as u32 {
        HeaderRead::InvalidOrTruncated
    } else {
        HeaderRead::Length(len as usize)
    }
}

fn read_exact_body<R: Read>(reader: &mut R, buf: &mut [u8]) -> bool {
    let mut filled = 0usize;
    while filled < buf.len() {
        match reader.read(&mut buf[filled..]) {
            Ok(0) => return false,
            Ok(n) => filled += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
    true
}

fn run_stream<R: Read, W: Write>(reader: &mut R, writer: &mut W) -> u8 {
    let mut body = Vec::new();
    let mut out_frame = Vec::new();

    loop {
        let len = match read_frame_header(reader) {
            HeaderRead::Length(n) => n,
            HeaderRead::EofAtBoundary => return 0,
            HeaderRead::InvalidOrTruncated => return 2,
        };

        body.resize(len, 0);
        if !read_exact_body(reader, &mut body) {
            return 2;
        }

        let resp = process_frame(&body);
        if resp.is_empty() || resp.len() > MAX_FRAME_BODY {
            return 2;
        }

        out_frame.clear();
        out_frame.reserve(4 + resp.len());
        out_frame.extend_from_slice(&(resp.len() as u32).to_be_bytes());
        out_frame.extend_from_slice(&resp);

        if writer.write_all(&out_frame).is_err() || writer.flush().is_err() {
            return 2;
        }
    }
}

fn main() -> ExitCode {
    let stdin = io::stdin();
    let stdout = io::stdout();
    let mut reader = stdin.lock();
    let mut writer = stdout.lock();
    ExitCode::from(run_stream(&mut reader, &mut writer))
}
