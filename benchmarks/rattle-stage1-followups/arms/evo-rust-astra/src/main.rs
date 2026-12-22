#![forbid(unsafe_code)]

use std::io::{self, Read, Write};
use std::process::ExitCode;

fn serve(mut input: impl Read, mut output: impl Write) -> io::Result<()> {
    let mut header = [0; 4];
    let mut body = Vec::new();
    loop {
        // Only the very first byte of each length can signal a clean EOF.
        match input.read(&mut header[..1]) {
            Ok(0) => return Ok(()),
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(e),
            Ok(_) => {}
        }
        input.read_exact(&mut header[1..])?;
        let n = u32::from_be_bytes(header) as usize;
        if !(1..=65536).contains(&n) {
            return Err(io::ErrorKind::InvalidData.into());
        }
        body.resize(n, 0);
        input.read_exact(&mut body)?;
        let response = gate_filter::filter(&body);
        output.write_all(&(response.len() as u32).to_be_bytes())?;
        output.write_all(&response)?;
        output.flush()?;
    }
}

fn main() -> ExitCode {
    match serve(io::stdin().lock(), io::stdout().lock()) {
        Ok(()) => ExitCode::SUCCESS,
        Err(_) => ExitCode::from(2),
    }
}
