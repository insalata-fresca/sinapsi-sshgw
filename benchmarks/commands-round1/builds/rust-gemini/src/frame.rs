#![forbid(unsafe_code)]

use std::io::{self, BufReader, BufWriter, Read, Write};

use crate::proto::MAX_FRAME_LEN;

enum HeaderStatus {
    EofClean,
    EofPartial,
    Len(u32),
    IoErr,
}

fn read_header<R: Read>(reader: &mut R) -> HeaderStatus {
    let mut buf = [0u8; 4];
    let mut read = 0usize;
    while read < 4 {
        match reader.read(&mut buf[read..]) {
            Ok(0) => {
                return if read == 0 {
                    HeaderStatus::EofClean
                } else {
                    HeaderStatus::EofPartial
                };
            }
            Ok(n) => read += n,
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(_) => return HeaderStatus::IoErr,
        }
    }
    HeaderStatus::Len(u32::from_be_bytes(buf))
}

fn read_exact_body<R: Read>(reader: &mut R, buf: &mut [u8]) -> bool {
    let mut read = 0usize;
    while read < buf.len() {
        match reader.read(&mut buf[read..]) {
            Ok(0) => return false,
            Ok(n) => read += n,
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(_) => return false,
        }
    }
    true
}

/// Wrapper loop (Section 7.1, W1-W5). Returns process exit code (0 or 2).
pub fn run_stream<R: Read, W: Write, F>(reader: R, writer: W, mut handler: F) -> i32
where
    F: FnMut(&[u8]) -> Vec<u8>,
{
    let mut reader = BufReader::new(reader);
    let mut writer = BufWriter::new(writer);
    let mut body = Vec::new();

    loop {
        let len = match read_header(&mut reader) {
            HeaderStatus::EofClean => return 0,
            HeaderStatus::EofPartial | HeaderStatus::IoErr => return 2,
            HeaderStatus::Len(n) => n as usize,
        };
        if len == 0 || len > MAX_FRAME_LEN {
            return 2;
        }
        body.resize(len, 0);
        if !read_exact_body(&mut reader, &mut body) {
            return 2;
        }
        let resp = handler(&body);
        let Ok(resp_len) = u32::try_from(resp.len()) else {
            return 2;
        };
        if writer.write_all(&resp_len.to_be_bytes()).is_err()
            || writer.write_all(&resp).is_err()
            || writer.flush().is_err()
        {
            return 2;
        }
    }
}
