#![forbid(unsafe_code)]
mod table;
mod stage;

use std::io::{self, Read, Write};
use std::process::ExitCode;

fn core(body: &[u8]) -> Vec<u8> {
    let req = match table::decode(body) {
        Ok(req) => req,
        Err(status) => return vec![status],
    };
    let mut out = vec![0];
    out.extend((req.stages.len() as u16).to_be_bytes());
    for (pos, t) in req.stages.iter().enumerate() {
        match stage::evaluate(&req, pos, t) {
            Ok(answer) => {
                out.extend([answer.class, 0, 0, 255, 255]);
                out.extend((answer.paths.len() as u16).to_be_bytes());
                for (word, offset, recursive) in answer.paths {
                    out.extend(word.to_be_bytes());
                    out.extend(offset.to_be_bytes());
                    out.push(recursive as u8);
                }
            }
            Err(stop) => {
                let code = stop.code as u8;
                let class = if code >= stage::Code::ForbiddenEffect as u8 { 3 } else { 4 };
                out.extend([class, code, stop.detail]);
                out.extend(stop.word.to_be_bytes());
                out.extend([0, 0]);
            }
        }
    }
    out
}

fn frames(mut input: impl Read, mut output: impl Write) -> io::Result<()> {
    let mut length = [0; 4];
    let mut body = Vec::new();
    loop {
        match input.read(&mut length[..1]) {
            Ok(0) => return Ok(()),
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(e),
            Ok(_) => (),
        }
        input.read_exact(&mut length[1..])?;
        let len = u32::from_be_bytes(length) as usize;
        if !(1..=262144).contains(&len) { return Err(io::ErrorKind::InvalidData.into()); }
        body.resize(len, 0);
        input.read_exact(&mut body)?;
        let response = core(&body);
        output.write_all(&(response.len() as u32).to_be_bytes())?;
        output.write_all(&response)?;
        output.flush()?;
    }
}

fn main() -> ExitCode {
    match frames(io::stdin().lock(), io::stdout().lock()) {
        Ok(()) => ExitCode::SUCCESS,
        Err(_) => ExitCode::from(2),
    }
}

#[cfg(test)]
#[path = "../tests/mod.rs"]
mod tests;
