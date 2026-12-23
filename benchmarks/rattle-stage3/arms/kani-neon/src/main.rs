#![forbid(unsafe_code)]

use std::io::{self, BufWriter, ErrorKind, Read, Write};
use std::process;

const MAX_FRAME_BODY: usize = 65_536;

enum ReadLen {
    EofAtBoundary,
    Len(usize),
    MalformedOrTruncated,
}

fn read_frame_len<R: Read>(reader: &mut R) -> ReadLen {
    let mut header = [0u8; 4];
    let mut got = 0usize;
    while got < 4 {
        match reader.read(&mut header[got..]) {
            Ok(0) => {
                if got == 0 {
                    return ReadLen::EofAtBoundary;
                } else {
                    return ReadLen::MalformedOrTruncated;
                }
            }
            Ok(n) => got += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return ReadLen::MalformedOrTruncated,
        }
    }
    let len = u32::from_be_bytes(header) as usize;
    if len == 0 || len > MAX_FRAME_BODY {
        ReadLen::MalformedOrTruncated
    } else {
        ReadLen::Len(len)
    }
}

fn read_exact_bytes<R: Read>(reader: &mut R, buf: &mut [u8]) -> bool {
    let mut got = 0usize;
    while got < buf.len() {
        match reader.read(&mut buf[got..]) {
            Ok(0) => return false,
            Ok(n) => got += n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
    true
}

fn write_all_retry<W: Write>(writer: &mut W, mut buf: &[u8]) -> bool {
    while !buf.is_empty() {
        match writer.write(buf) {
            Ok(0) => return false,
            Ok(n) => buf = &buf[n..],
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
    true
}

fn flush_retry<W: Write>(writer: &mut W) -> bool {
    loop {
        match writer.flush() {
            Ok(()) => return true,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
}

fn main() {
    let stdin = io::stdin();
    let stdout = io::stdout();
    let mut reader = stdin.lock();
    let mut writer = BufWriter::new(stdout.lock());
    let mut body = vec![0u8; MAX_FRAME_BODY];

    loop {
        let len = match read_frame_len(&mut reader) {
            ReadLen::EofAtBoundary => process::exit(0),
            ReadLen::MalformedOrTruncated => process::exit(2),
            ReadLen::Len(n) => n,
        };
        if !read_exact_bytes(&mut reader, &mut body[..len]) {
            process::exit(2);
        }
        let resp = gate_core::handle_frame(&body[..len]);
        let resp_len = (resp.len() as u32).to_be_bytes();
        if !write_all_retry(&mut writer, &resp_len)
            || !write_all_retry(&mut writer, &resp)
            || !flush_retry(&mut writer)
        {
            process::exit(2);
        }
    }
}
