#![forbid(unsafe_code)]

use std::io;
use std::process::ExitCode;

use gate_filter::wrapper::{run, End};

fn main() -> ExitCode {
    match run(&mut io::stdin().lock(), &mut io::stdout().lock()) {
        Ok(End::Clean) => ExitCode::SUCCESS,
        Ok(End::BadFrame) | Err(_) => ExitCode::from(2),
    }
}
