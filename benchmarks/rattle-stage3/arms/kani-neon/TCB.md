# Trusted Computing Base (`TCB.md`)

This document lists every item trusted by the `kani-neon` build that is not formally verified by Kani (`Gate G10`). Because the thin framing shim in `src/main.rs` is tested rather than formally proved, all core claims carry `CAV(TCB-shim)`.

## 1. Thin I/O and Framing Shim (`CAV(TCB-shim)`)

| File | Lines | Item | Reason |
|---|---|---|---|
| `src/main.rs` | 1–99 | Entire binary entry point (`read_frame_len`, `read_exact_bytes`, `write_all_retry`, `flush_retry`, `main`) | Performs POSIX stdin/stdout framing (4-byte big-endian length header, length validation `1..=65536`, exact body read, single call to `gate_core::handle_frame`, 4-byte length + response write, `BufWriter::flush` after each frame, clean EOF exit `0`, malformed/truncated exit `2`, zero stderr). Contains `#![forbid(unsafe_code)]`, zero payload decoding, and zero policy logic. Verified by `tests/wrapper_tests.rs` (`W1`–`W5`: `TESTED`). |

## 2. Embedded Data Generation

| File | Lines | Item | Reason |
|---|---|---|---|
| `src/unicode_lower.rs` | 1–532 | Embedded Unicode 15 lowercase table (`UNICODE15_LOWER_TABLE`, 1,172 entries) and loop-free dispatch function `lookup_unicode15_lower(u: u16) -> u16` | Generated mechanically from frozen `rattle-stage1-unicode15-lower.tsv` (SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`). Equivalence between `lookup_unicode15_lower` (via `utf8::lower_unit`) and `spec_predicates::spec_lower` (binary search over `UNICODE15_LOWER_TABLE`) is formally verified by Kani for all 65,536 `u16` values in `proofs_l3::verify_l3_lower_unit_all_u16`. Exhaustive correspondence of `UNICODE15_LOWER_TABLE` against the TSV file on disk is checked by `tests/spec_tests.rs::test_unicode15_lower_table_exhaustive`; the TSV itself is a pinned input. |

## 3. Verification Toolchain

| Component | Version / Identity | Reason |
|---|---|---|
| Container image | `localhost/stage3-kani-sandbox:latest` (`local image, not published`) | Pinned offline execution environment. |
| Kani | `0.68.0` | Translates Rust MIR (with `cfg(kani)`) to GOTO programs and drives CBMC checks (bounds, overflow, memory safety, unwinding assertions, user assertions, and `kani::cover!` reachability). |
| CBMC | `6.11.0` | Bounded model checker performing symbolic execution, loop unwinding, SSA conversion, and CNF generation. |
| SAT solver | CaDiCaL (Kani 0.68.0 default) | Decides satisfiability of CBMC-generated CNF formulas for both assertions and cover witnesses. |

## 4. Compilation, Runtime, and Operating System

| Component | Version / Identity | Reason |
|---|---|---|
| `rustc` / `cargo` | `1.100.0-nightly` (`nightly-2026-08-21`) | Compiles the release ELF binary (`cargo build --release --offline`) independently of Kani's MIR-to-GOTO pipeline. LLVM optimisation passes and the native linker are not verified by Kani. |
| Rust `core`, `alloc`, `std` | Shipped with `nightly-2026-08-21` | Provides `Vec`, slice operations, allocator bindings, and standard I/O (`std::io`, `std::process`). Zero third-party crates are used (`[dependencies]` is empty). |
| Linux kernel & libc | Host/container x86-64 Linux | Executes the compiled ELF binary, provides memory allocation, pipes/stdin/stdout syscalls, and process exit codes. |
