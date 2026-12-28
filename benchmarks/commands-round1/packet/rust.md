# Rust

The container has stable Rust 1.100.1 without network and without a package index. Standard library only, also for the tests. `#![forbid(unsafe_code)]` in every crate. Write your own small generator for made inputs if you want one. A program that is linked against the C library of the container is fine, a static one is better.
