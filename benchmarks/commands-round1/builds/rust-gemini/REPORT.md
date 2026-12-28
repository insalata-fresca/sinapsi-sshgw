# Commands Module Report (Rust)

## Summary and Levels Reached
- **Spec:** `commands-spec.md` v1.0, SHA-256 `b70a91b60704e18c077020696f7c3c552011d05f8159c24ba7c66e89b55159a4` (verified).
- **Toolchain:** `rustc 1.100.1` / `cargo 1.100.1` (`x86_64-unknown-linux-gnu`), standard library only, `#![forbid(unsafe_code)]` in every module and test crate.
- **Artifact:** `out/commands` (324 KiB stripped release ELF, dynamically linked against container `libc.so.6` / `libgcc_s.so.1`; only `x86_64-unknown-linux-gnu` std is installed, so a static musl target is unavailable; `LANGUAGE.md` accepts container libc linking).
- **L0 (protocol build/answer):** reached and tested.
- **L1 (memory safety):** enforced by Rust type/borrow checker with `#![forbid(unsafe_code)]` across all crates (trusted: `rustc`, LLVM, std, container libc).
- **L2 (core termination, no panic):** tested (zero `unwrap`/`expect`/`panic!` in `src/`; bounded allocations; 20,000 random and mutated bodies up to 262,144 bytes).
- **L3 (Sections 2-7 exact answers):** tested against all 134 Section 9 examples and exhaustive edge-case tests.
- **L4 (P1-P7, W1-W5):** tested (see below).

## Promises Status
No promises are formally proved for every input; all are **tested** via unit tests, property tests, and fuzzing:
- **P1, P2, P3, P5, P6:** tested by `tests/spec_examples.rs`, `tests/edge_cases.rs`, and an independent verifier over 2,500 random valid tables and stages in `tests/properties.rs` (`handle_request`, `eval::validate_and_index_table`, `eval::eval_stage`).
- **P4 (monotonicity):** tested across 2,500 random table/sub-table pairs and 300 sub-tables of Section 9.1 in `tests/properties.rs`.
- **P7 (totality, determinism, framing shape):** tested on 10,000 random bodies (0..=262,144 bytes), 10,000 structured mutations of valid payloads, every single truncation offset, and stage-independence checks in `tests/properties.rs` and `tests/edge_cases.rs`.
- **W1-W5 (wrapper):** tested in `tests/wrapper.rs` (`frame::run_stream` with 1-byte/EINTR streams, partial headers/bodies, bad lengths, and interactive step-by-step pipe tests on `out/commands`).

## What Was Not Reached
- Formal machine-checked proofs (not applicable to std-only Rust here; all guarantees are tested, not proved).
- Fully static musl binary (no `x86_64-unknown-linux-musl` target installed in the container).

## Design and Decisions
- **Structure (1,203 LOC in `src/`):** `src/lib.rs` (21), `src/proto.rs` (508, zero-copy decoder/encoder), `src/eval.rs` (583, table validation + stage evaluation), `src/frame.rs` (80, wrapper loop), `src/main.rs` (11).
- **Purity & Determinism:** core uses borrowed `&[u8]` slices and `BTreeMap`/`BTreeSet` (no `HashMap` RNG, clock, env, files, or network).
- **Precedence:** decoder validates the entire wire payload for `MALFORMED` before returning `LIMIT_EXCEEDED`, dropping allocations once any limit triggers so memory stays bounded.
- **Clarifications recorded:**
  - Empty body passed directly to `handle_request` returns `MALFORMED`.
  - Total `words` limit (2,048) sums across both node `slots` and option `arg.words`.
  - A 64-byte `WORD_STYLE` option name (`-` + 63 chars) fits the 64-byte wire limit and fails Section 3.2 Rule 4 (`BAD_TABLE`).
  - Duplicate bytes in `seps` emit each matching offset once.
  - `TARGET` on a `PATH` with `seps` marks only its first candidate `RECURSIVE` when recursing.

## Verification and Time (UTC, see `LEDGER.tsv`)
- `check.sh`: runs `cargo test --offline`, `./build.sh`, and `cargo test --release --offline --test wrapper` (verifying `out/commands`); clean-copy `./build.sh` verified separately.
- `reading`: 3.7 min (`15:37:18Z` - `15:41:00Z`)
- `code`: 3.8 min (`15:41:00Z` - `15:44:45Z`)
- `tests`: 6.2 min (`15:44:45Z` - `15:50:58Z`)
- `report`: 1.0 min (`15:50:58Z` - `15:51:55Z`)
- Total wall time: ~14.6 min (44s container wait logged in `wait.log`).
