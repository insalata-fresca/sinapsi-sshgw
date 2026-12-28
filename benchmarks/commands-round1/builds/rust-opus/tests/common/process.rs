//! Runs the program itself: `$COMMANDS_BIN`, or the one that cargo built for the tests.

use std::io::{Read, Write};
use std::process::{Child, Command, Stdio};

pub fn start() -> Child {
    let built = env!("CARGO_BIN_EXE_commands").to_string();
    let program = std::env::var("COMMANDS_BIN").unwrap_or(built);
    Command::new(program).stdin(Stdio::piped()).stdout(Stdio::piped()).spawn().unwrap()
}

/// Gives the program the whole input and returns its output and exit code.
pub fn run(input: &[u8]) -> (Vec<u8>, i32) {
    let mut child = start();
    let mut stdin = child.stdin.take().unwrap();
    let mut stdout = child.stdout.take().unwrap();
    std::thread::scope(|scope| {
        // The program may stop before it has read everything.
        scope.spawn(move || stdin.write_all(input));
        let mut output = vec![];
        stdout.read_to_end(&mut output).unwrap();
        (output, child.wait().unwrap().code().expect("ended by a signal"))
    })
}

pub fn frame(body: &[u8]) -> Vec<u8> {
    [&(body.len() as u32).to_be_bytes(), body].concat()
}
