#![forbid(unsafe_code)]
use std::io::{self, Read, Write};
use std::process::ExitCode;

fn run() -> io::Result<()> {
    let mut input = io::stdin().lock();
    let mut output = io::stdout().lock();
    loop {
        let mut header = [0u8; 4];
        if input.read(&mut header[..1])? == 0 {
            return Ok(());
        }
        input.read_exact(&mut header[1..])?;
        let n = u32::from_be_bytes(header);
        if !(1..=65536).contains(&n) {
            return Err(io::ErrorKind::InvalidData.into());
        }
        let mut body = vec![0; n as usize];
        input.read_exact(&mut body)?;
        let answer = gate_core::gate(&body);
        output.write_all(&(answer.len() as u32).to_be_bytes())?;
        output.write_all(&answer)?;
        output.flush()?;
    }
}

fn main() -> ExitCode {
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(_) => ExitCode::from(2),
    }
}
