#![forbid(unsafe_code)]

use std::io;
use std::process::ExitCode;

fn main() -> ExitCode {
    let stdin = io::stdin();
    let stdout = io::stdout();
    let code = commands::frame::run_stream(stdin.lock(), stdout.lock(), commands::handle_request);
    ExitCode::from(code as u8)
}
