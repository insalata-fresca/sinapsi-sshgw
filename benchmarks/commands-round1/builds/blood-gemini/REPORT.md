# Commands Module Report (Blood v0.0.20)

## Levels Reached
- **L0**: Reached. Clean offline build (`./build.sh` -> `out/commands`, 155,464 bytes, ELF64 x86-64, depends only on libc/ld-linux), 0 lint findings (`blood lint core shim`).
- **L1**: Memory safety enforced by Blood safe subset (`caps: []` in `core`, `caps: [.Stdio]` in `shim`, no `std.Unsafe`, no `std.os.Libc`, no `std.os.from_raw`, no foreign code); tested and checked at run time.
- **L2**: Tested and checked at run time (never panics on 1..262,144 byte payloads; two-pass zero-allocation wire scan bounds all allocations before decoding).
- **L3**: Tested across all Section 9.1-9.5 examples, all Section 3.1/3.2/4/5/7.3/7.4 edge/limit boundaries, and bounded finite-state walk conformance.
- **L4**: Tested and checked at run time via `pkg/verify` property tests, reachability coverage, fail-first mutation gates, bounded finite models, and real-pipe binary E2E tests.

## Promises Status (Blood: tested / checked at run time, not proved for all inputs)
None of P1-P7 or W1-W5 are formally proved for every input (Blood checks contracts at run time and explores bounded finite models). Status per promise:
- **P1, P2, P3, P5, P6**: Tested (`core.handle` / `core.eval_stage`) over 300 random table+stage trials, 400 well-typed trials hitting all 12 reachability checkpoints, 100+ bounded finite-model walk states (`core/src/model_tests.blood`), and a 5-mutant `verify.breaks` gate. Structural output invariants of `eval_stage` and `handle` are checked at run time via `ensures`.
- **P4**: Tested (`core.handle`) over 700 randomized table-shrinking trials (removing nodes, options, `words`, `verbDirs`) plus Section 9.3 variants.
- **P7**: Tested (`core.handle`) over 500 arbitrary-byte fuzz trials, 400 mutated-frame trials, 200 stage-independence trials, all prefix truncations, and 1,000 random binary frames.
- **W1-W5**: Tested (`shim.run_loop`, `out/commands`) via exhaustive bounded finite model (`shim/src/shim_model_tests.blood`, 2-mutant `verify.breaks` gate), 200 randomized chunked multi-frame trials, Section 9.5 lengths, interactive 1-byte pipe streaming, and burst+bad-tail binary runs.

## What Was Not Reached
- No unbounded formal proof for all inputs (outside Blood's verification model).
- `out/commands` dynamically links `libc.so.6` (Blood's standard `blood build --release` output).

## Design Decisions and Spec Notes
- Status precedence (Section 7.3): Pass 1 (`scan_payload`) scans the entire payload with zero allocation, checking `UNKNOWN_OPCODE`, every `MALFORMED` condition across the full length, and recording `LIMIT_EXCEEDED` flags without early exit so `MALFORMED` always beats `LIMIT_EXCEEDED`, and `LIMIT_EXCEEDED` always beats `BAD_TABLE`.
- URL scheme matching (Section 3.1): `s` is ASCII-lowercased and compared verbatim against `arg.words` (entries in `arg.words` are not lowercased).
- `WORD_STYLE` single-dash option length (Section 3.2 #4 vs 7.4): 64-byte single-dash names pass Section 7.4 (64-byte limit) and are rejected as `BAD_TABLE` (max 1 + 62 = 63 bytes).
- Duplicate `seps` bytes: checked by membership per byte index `i`, never producing duplicate candidates.
- Runtime contracts (`ensures` on `eval_stage` and `handle`): restricted strictly to provably sound output invariants so no valid input can trigger exit 101.

## Measurements
- **Code size**: 1,401 LOC production (`core`: 1,307 LOC across 5 files; `shim`: 94 LOC), 2,933+ LOC tests/models/properties.
- **Binary size**: 155,464 bytes (`out/commands`).
- **Speed**: 2,000 multi-stage frames in 4.3 ms (~465,000 frames/s) through `out/commands` over pipes.
- **Time (UTC, 0s wait)**: reading 6.6m, code 3.8m, tests 15.1m, proof/verify 5.0m, report 2.0m (total ~32.5m).
