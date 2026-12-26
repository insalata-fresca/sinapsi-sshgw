# Arm: Rust with tests

Rust 1.85 with the standard library only, no `unsafe`, no other crates. Build and test only in the container that your task names, without network. Write the tests that you need to trust the program: at least one for every rule, tests for the request format, and generated inputs. `cargo test` must pass on the final state. Submit the release build of the final source as `out/filter`. The clean rebuild of `out/source` is scored.
