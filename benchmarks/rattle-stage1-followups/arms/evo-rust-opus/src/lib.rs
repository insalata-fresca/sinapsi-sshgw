//! Rattle corridor Stage 1 filter: path policy, command lexer and pipeline
//! verdict behind a length-prefixed binary protocol.
//!
//! [`wire::respond`] is the pure core (frame body in, response body out);
//! [`wrapper::run`] is the thin I/O loop around it. Section numbers in
//! comments refer to `rattle-stage1-spec.md`.
#![forbid(unsafe_code)]

pub mod aggregate;
pub mod glob;
pub mod lex;
pub mod path;
pub mod units;
pub mod wire;
pub mod wrapper;
