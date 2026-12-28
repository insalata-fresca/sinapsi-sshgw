//! Outside the promises: a response that can't be written isn't a success. The only test of its
//! file, because a program that another test starts at the same time can hold the pipe open.
mod common;

use std::io::Write;

use common::process::{frame, start};

#[test]
fn a_closed_output_is_an_error_of_its_own() {
    let mut child = start();
    drop(child.stdout.take());
    child.stdin.take().unwrap().write_all(&frame(&[2])).unwrap();
    assert_eq!(child.wait().unwrap().code(), Some(1));
}
