#![forbid(unsafe_code)]

pub mod aggregate;
pub mod glob;
pub mod lexer;
pub mod path_policy;
pub mod unicode_lower;
pub mod utf8;
pub mod wire;

pub use wire::handle_frame;

#[cfg(kani)]
mod proofs_l2;
#[cfg(kani)]
mod proofs_l3;
#[cfg(kani)]
mod proofs_l4;
#[cfg(kani)]
mod spec_model;
#[cfg(kani)]
mod spec_predicates;
