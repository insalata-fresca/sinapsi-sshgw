#![forbid(unsafe_code)]
use std::io::{self, Read, Write};
fn run() -> io::Result<()> {
    let mut input = io::stdin().lock();
    let mut output = io::stdout().lock();
    let mut buf = [0; 65536];
    loop {
        let mut h = [0; 4];
        if input.read(&mut h[..1])? == 0 {
            return Ok(());
        }
        input.read_exact(&mut h[1..])?;
        let n = u32::from_be_bytes(h) as usize;
        if n == 0 || n > buf.len() {
            return Err(io::ErrorKind::InvalidData.into());
        }
        input.read_exact(&mut buf[..n])?;
        let mut scratch = [0; 73735];
        let result = gate_core::respond(&buf[..n], n, &mut scratch);
        output.write_all(&(result.len() as u32).to_be_bytes())?;
        output.write_all(result)?;
        output.flush()?;
    }
}
fn main() -> std::process::ExitCode {
    std::process::ExitCode::from(if run().is_ok() { 0 } else { 2 })
}
