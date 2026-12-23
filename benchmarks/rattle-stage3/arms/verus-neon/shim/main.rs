#![forbid(unsafe_code)]

use std::io::{self, ErrorKind, Read, Write};
use std::process::ExitCode;

const MAX_FRAME_LEN: usize = 65536;

enum ReadStatus {
    Ok,
    EofAtStart,
    TruncatedOrErr,
}

fn read_header(stdin: &mut impl Read, buf: &mut [u8; 4]) -> ReadStatus {
    let mut filled = 0usize;
    while filled < 4 {
        match stdin.read(&mut buf[filled..]) {
            Ok(0) => {
                return if filled == 0 {
                    ReadStatus::EofAtStart
                } else {
                    ReadStatus::TruncatedOrErr
                };
            }
            Ok(n) => filled += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return ReadStatus::TruncatedOrErr,
        }
    }
    ReadStatus::Ok
}

fn read_exact_bytes(stdin: &mut impl Read, buf: &mut [u8]) -> bool {
    let mut filled = 0usize;
    while filled < buf.len() {
        match stdin.read(&mut buf[filled..]) {
            Ok(0) => return false,
            Ok(n) => filled += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
    true
}

fn write_all_bytes(stdout: &mut impl Write, buf: &[u8]) -> bool {
    let mut written = 0usize;
    while written < buf.len() {
        match stdout.write(&buf[written..]) {
            Ok(0) => return false,
            Ok(n) => written += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
    true
}

fn main() -> ExitCode {
    let stdin = io::stdin();
    let stdout = io::stdout();
    let mut reader = stdin.lock();
    let mut writer = stdout.lock();
    let mut hdr = [0u8; 4];
    let mut body = Vec::new();

    loop {
        match read_header(&mut reader, &mut hdr) {
            ReadStatus::EofAtStart => return ExitCode::from(0),
            ReadStatus::TruncatedOrErr => return ExitCode::from(2),
            ReadStatus::Ok => {}
        }

        let len = u32::from_be_bytes(hdr) as usize;
        if len == 0 || len > MAX_FRAME_LEN {
            return ExitCode::from(2);
        }

        body.resize(len, 0u8);
        if !read_exact_bytes(&mut reader, &mut body) {
            return ExitCode::from(2);
        }

        let resp = gate_core::handle_frame(&body);
        let resp_hdr = (resp.len() as u32).to_be_bytes();
        if !write_all_bytes(&mut writer, &resp_hdr) || !write_all_bytes(&mut writer, &resp) {
            return ExitCode::from(2);
        }
        loop {
            match writer.flush() {
                Ok(()) => break,
                Err(e) if e.kind() == ErrorKind::Interrupted => continue,
                Err(_) => return ExitCode::from(2),
            }
        }
    }
}
