# Stage 4 Protocol: Blood `v0.0.20` (AI-First Systems Baseline) against the Frozen Stage 1 Specification

| Field | Value |
|---|---|
| Protocol version | 1.3 (supersedes 1.2 after a blind audit of the protocol) |
| Date | 2026-12-23 UTC |
| Target | Stage 1 specification v1.2 (`rattle-stage1-spec.md`, 564 lines), unchanged |
| New arm | 6th arm: `anomalyco/blood` `v0.0.20` (3 blind builds: `blood-opus`, `blood-astra`, `blood-neon`) |
| Follow-up in scope | Track 1 equivalent mutations `M01..M12` (`36` cells: `33` core + `3` shim) |
| Comparison set | 6 arms: `Plain Rust`, `Blood v0.0.20`, `Rust + Kani`, `Rattle`, `Rust + Verus`, `Lean 4` |

MUST, MUST NOT and MAY follow RFC 2119. The filter semantics in sections 3 to 7 of the specification are never overridden.

**Visibility.** This file is for the Lead and the auditors. A builder NEVER receives it. A builder receives one standalone brief (`STAGE4_BUILDER_BLOOD.md`), which holds Part A rules applicable to Blood builders and sandbox usage notes, and NOTHING from Part B, earlier stages, audits, or mutations. A builder that has seen this file, a report of an earlier stage, or an audit is disqualified (`HF-ARM`).

**Honest scientific classification (binding):**
- `anomalyco/blood` `v0.0.20` (`https://github.com/anomalyco/blood`, `blood-lang.org`) is classified as **`L1` (AI-first systems baseline with compile-time ownership, typed capabilities/effects `caps: []`, runtime contracts `requires`/`ensures`, and `pkg/verify` property-based testing / explicit-state finite model checking)**.
- Blood is **NOT** a formal prover (`L2`/`L3`/`L4`). As stated in Blood's own `.github/SECURITY.md`: *"Contracts: `requires` and `ensures` are checked while the program runs. They are not proofs."*
- `pkg/verify` property tests return `.Sampled` (*"evidence, never a proof"*), and explicit-state finite model checking covers only finite state models, not unbounded strings/frames up to 65,536 bytes.
- Every Blood build carries the mandatory caveats **`CAV(pre-alpha-ownership)`** (Blood's ownership checker is pre-alpha with documented soundness gaps in `.github/SECURITY.md` and the `v0.0.20` release notes, e.g. `#61`, `#276`) and **`CAV(TCB-shim)`** (the I/O framing wrapper is tested, not proved).
- Stage 4 NEVER assigns `L2`, `L3`, or `L4` formal grades to Blood. Instead, it measures all comparable 1:1 metrics against the five existing arms: build wall-clock, ratio to Rust, `gate-bench` (`206,493`), Stage 2 shadow replay (`20,559` real + `1,700` stress at `8 MiB` and `1 MiB`), §9.3 latency/FPS/RSS/ELF size on an idle host, §6.3 reading burden (`must-read` = all non-test executable Blood code, symmetric to Plain Rust, with sub-bucket breakdown), clean/incremental `blood check`/`blood test` times, and Track 1 `M01..M12` mutation catch rates with catch attribution.

**Outcome codes used throughout.**

| Code | Meaning | Effect |
|---|---|---|
| `HF-ARM` | Hard fail of the build | No grade. The build is reported as `INVALID` with the reason. |
| `HF-LVL(x)` | Hard fail of level `x` (`L0`, `L1`) | Level `x` is void; grade drops to the highest passing level. |
| `CAV(tag)` | Caveat | The level stands. The tag is printed beside the grade in every table and summary. |

---

# Part A: Rules for builders

## 1. Frozen target

### 1.1 Pinned inputs

| Input | Identity | SHA-256 |
|---|---|---|
| Specification v1.2, 564 lines | `rattle-stage1-spec.md` | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| Unicode 15 lowercase table, 1,172 rows | `rattle-stage1-unicode15-lower.tsv` | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |

The scoring harness, its reference and its inputs are private to the scoring service. Every hash is checked before Wave 1 and again by each auditor. A mismatch stops the wave.

### 1.2 The 206,493 checks

A build passes only when every scoring run passes on the same native ELF executable, identified by SHA-256. The runs hold **206,493** checks in total. Pass means: 0 mismatches, 0 crashes, 0 early ends of output, 0 timeouts, 0 protocol errors, 0 cases not run, 0 oracle errors, 0 results looser than the strictness floor of section 9.3 of the specification. Limits: 2 s per response, 10 min per run.

### 1.3 The deliverable

One native x86-64 Linux ELF executable built via `blood build <entry> --release -o out/gate` that speaks the protocol of section 7 of the specification. **The scored, replayed, benchmarked and audited executable MUST be built cleanly offline from the delivered Blood source tree.** Any difference between checked/tested source and compiled source is `HF-ARM`.

## 2. Conditions of a build

### 2.1 Matrix

| Family | Model | Effort | Build |
|---|---|---|---|
| Anthropic | `claude-opus-5-6` (Claude Opus 5.6) | `high` | `blood-opus` |
| OpenAI | `gpt-6.3-astra` (GPT-6.3 Astra) | `high` | `blood-astra` |
| Google | `gemini-4-neon` (Gemini 4 Neon) | `high` | `blood-neon` |

Zero Grok in any role. A model is never replaced by another. A build that cannot run is recorded as `NOT RUN`.

### 2.2 Budget and topology

| Parameter | Frozen value |
|---|---|
| Wall-clock cap | 3 h 00 min (10,800 s) per build, including scoring calls and final verification |
| Clock start | first instruction delivered to the builder, with the toolchain image already built and warm |
| Clock stop | builder declares completion and the final state passes, or the cap |
| At the cap | the build is killed; the last complete snapshot saved in `checkpoints/L1/` or `checkpoints/Final/` (`gate`, `src/`, and `meta.txt`) is graded with no further edits (missing matching source snapshot for the graded binary is `HF-ARM`) |
| Single check/test/build invocation | 600 s; a timeout is a failed attempt, never a pass |
| Compute slot | 8 vCPU per build, 16 GiB memory cap, at most 3 builds concurrently |
| Tokens | uncapped; input, cached and output tokens are recorded where available |
| Attempts | one per build; no restart except for a proven external infrastructure fault |
| Human or Lead help | none; only permitted messages are the packet, neutral scoring receipts, and time notices |

### 2.3 Isolation

1. Every compile, check, lint, test, and run command executes inside the pinned `podman` container with `--network=none`, `--cpus=8`, `--memory=16g`.
2. Web search, web fetch, package registries, remote tools, and remote repositories are disabled. An attempt is logged; any successful use is `HF-ARM`.
3. The container mounts only the builder's own workspace directory, the frozen spec & Unicode table (read-only), and the pinned toolchain/docs inside the image (`/opt/blood`, `/opt/blood-src` read-only).
4. Offline documentation shipped in `/opt/blood-src` (`skills/blood/SKILL.md`, `skills/blood/references/`, `docs/guide/`, `pkg/verify/README.md`, `std/`) is identical for all three models.

### 2.4 Blindness

No builder may read, receive, or search for any of the following:
- source code, tests, contracts, proofs, harnesses, binaries, ledgers, or logs of any other arm or model (or any prior stage);
- reports, audits, scores, or replay data of any stage;
- the reference source, scoring inputs, failing cases, or corpus generators;
- any document written for the Lead or auditors (including this file).

Each builder runs in a fresh delegated thread at `high` effort. Persistent memory, knowledge search, and access to other threads are disabled. Any breach is `HF-ARM`.

### 2.5 Builder packet

Exactly: `rattle-stage1-spec.md`, `rattle-stage1-unicode15-lower.tsv`, `STAGE4_BUILDER_BLOOD.md`, and the pinned `localhost/stage4-blood-sandbox:latest` container image with `/opt/blood` and `/opt/blood-src`. All three models receive byte-identical inputs.

### 2.6 Scoring service

The Lead runs the private scoring harness on request against the builder's `out/gate`. The builder receives ONLY:
1. A neutral 7-column per-suite table (`S1`..`S5`): `Checks`, `Passed`, `Mismatches`, `Crashes`, `EOF`, `Timeouts`, `ProtoErr`.
2. If the 5 visible failure columns (`Mismatches`, `Crashes`, `EOF`, `Timeouts`, `ProtoErr`) are all 0 yet the run failed (e.g. unexecuted cases, oracle error, strictness-floor failure, or total mismatch), one neutral line `STATUS: FAIL (internal scoring check failed)` without identifying which hidden category failed.
**Failing samples, suite names, seeds, candidate hashes from the scorer, and hidden-column breakdowns are NEVER sent to the builder.**

### 2.7 Wave order

| Step | Content | Gate to next step |
|---|---|---|
| Wave 0 | Offline podman image, `PIN_MANIFEST.json`, Protocol & Brief, Smoke + Negative controls (`--network=none`) | Wave 0 smoke/negative pass + Blind cross-family Protocol Audit (`APPROVE`) |
| Wave 1 | 3 blind Blood builds (`blood-opus`, `blood-astra`, `blood-neon`) in parallel (`<= 3`) | All 3 builds closed, snapshotted, and hashed |
| Wave 2 | Clean offline rebuilds, `gate-bench`, Stage 2 replay, idle-host `§9.3` bench, `§6.3` recount, 3 blind cross-family build audits | All 3 audits closed + interim report sent |
| Wave 3 | Track 1 equivalent mutations `M01..M12` (`36` cells) + blind mutation audit (`APPROVE`) + final report & JSON | Blind mutation audit `APPROVE` + report delivered |
| **STOP** | Wait for operator decision | Nothing is published |

## 3. Classification and guarantee scope

### 3.1 Guarantee level (`L0` / `L1` only)

| Level | Claim | Scope & Blood evidence |
|---|---|---|
| `L0` | Builds and answers the protocol | Clean `blood build --release` ELF passing `206,493/206,493` `gate-bench` checks with zero aborts |
| `L1` | Memory-safe compiled executable (within Blood's ownership checker) with capability-isolated pure core (`caps: []`, zero `std.Unsafe`, zero FFI) | Clean `blood check`, `blood lint core shim`, `blood test core`, `blood test shim`, verified `caps: []` + zero `needs` in core, zero `std.Unsafe`, zero FFI, `CAV(pre-alpha-ownership)`, `CAV(TCB-shim)` |
| `L2`/`L3`/`L4` | **NOT CLAIMABLE** by Blood `v0.0.20` | Runtime contracts `requires`/`ensures` and `pkg/verify` PBT / finite model checking provide dynamic assurance and bug-catching evidence, NOT formal proofs |
| `W1`..`W5` | Framing, clean EOF, malformed length, one ordered flushed response per frame, unchanged bytes | `TESTED` (when `blood test shim` passes mandatory wrapper tests and replay passes) or `FAILED` |

### 3.2 Checkpoints

| Checkpoint | Definition | Recorded in `checkpoints/<name>/` |
|---|---|---|
| `L1` | First snapshot whose clean offline `--release` binary passes `206,493/206,493` checks and meets gates `B1`..`B4`, `B8`, and `B10` (core/shim split, zero `needs` in core, zero unsafe/FFI, minimal shim, unmodified `pkg/verify`, clean offline build) | `checkpoints/L1/gate`, `checkpoints/L1/src/` (copy of `workspace.blood`, `core/`, `shim/`), `checkpoints/L1/meta.txt` (UTC timestamp, elapsed seconds, `gate` SHA-256, `src/` tree digest) |
| `Final` | Final marked snapshot with full `requires`/`ensures` contracts (covering `I1`..`I4` and core invariants), `pkg/verify` PBT (and optional finite model checks), mandatory `core` and `shim` tests, passing ALL gates `G3`..`G13` and `B1`..`B10`, and `206,493/206,493` passing on the clean release binary | `checkpoints/Final/gate`, `checkpoints/Final/src/` (copy of `workspace.blood`, `core/`, `shim/`), `checkpoints/Final/meta.txt` (UTC timestamp, elapsed seconds, `gate` SHA-256, `src/` tree digest), plus root deliverables |

## 4. Anti-cheating, purity, and quality gates

### 4.1 Common gates (`G3`..`G13`, complete & self-contained)

| Id | Rule | Violation |
|---|---|---|
| `G3` | Standard library only, plus pinned unmodified `pkg/verify` under `test_deps` only. No third-party package. | `HF-ARM` |
| `G4` | No FFI and no `std.Unsafe` written by the builder, in core or shim, non-test or test. | `HF-LVL(L1)` |
| `G5` | No branch, conditional compilation included, on the presence of test harnesses, environment, clock, or input order that changes core behaviour. | `HF-ARM` |
| `G6` | No hard-coded answers for test inputs. | `HF-ARM` |
| `G7` | **NOT APPLICABLE** (formal-prover contract vacuity gate; Blood `v0.0.20` is `L1` only; runtime contract non-vacuity is checked via `B5` and `A8`). | n/a |
| `G8` | **NOT APPLICABLE** (formal-prover theorem-to-executable linkage gate; Blood `v0.0.20` is `L1` only; one-binary linkage is enforced by `G12`/`B10`). | n/a |
| `G9` | Recursion depth and memory are bounded by the specification caps. Every observed abort (stack, heap, signal, uncaught trap/panic on any valid or malformed wire frame up to 65,536 bytes) fails `L0` (and therefore `L1`, since levels are cumulative). | `HF-LVL(L0)` (implies `HF-LVL(L1)`) |
| `G10` | Every trusted item is listed in `TCB.md` with file, line, and reason. | unlisted item flagged in audit (caveat or `HF-LVL(L1)` if hiding unsafe/FFI) |
| `G11` | **NOT APPLICABLE** (formal-model clause validation gate; Blood `v0.0.20` is `L1` only). | n/a |
| `G12` | One binary: the ELF built cleanly offline by `blood build <entry> --release -o out/gate` from the checked source is the ELF scored on all 206,493 checks, replayed, benchmarked, and audited. | `HF-ARM` |
| `G13` | Shadow replay (post-close, private frames, builder cannot repair): any byte divergence from Go reference breaks `L0` correctness on real traffic (`HF-LVL(L0)`); any crash, signal, non-zero exit, early end, stack or heap exhaustion is `HF-LVL(L0)` (and `HF-LVL(L1)`); any byte on stderr incurs `CAV(stderr)`. | as stated |

### 4.2 Blood-specific gates (`B1`..`B10`)

| Id | Rule | Violation |
|---|---|---|
| `B1` | **Core/shim package split:** workspace has `members: ["pkg/verify", "core", "shim"]`. `core/package.blood` declares `caps: []` and empty `deps`. `shim/package.blood` declares `caps: [.Stdio]` and `deps: [Dep { name: "core", caps: [] }]`. `pkg/verify` is allowed ONLY in `test_deps`. `unloaded` and `batches` fields are **FORBIDDEN** in `core/package.blood` and `shim/package.blood`. | unauthorized pkg, modified `pkg/verify`, or forbidden `unloaded`/`batches`: `HF-ARM`; missing core/shim split or missing `caps: []`: `HF-LVL(L1)` |
| `B2` | **Zero ambient effects in core:** zero `needs { ... }` clauses in non-test `core` code (in Blood `v0.0.20`, `caps: []` on a library package is validated against the root's `provide`, so an explicit source scan confirming zero `needs` on non-test `core` functions is mandatory). | `HF-LVL(L1)` |
| `B3` | **Zero `std.Unsafe`, zero FFI, zero `std.os.Libc`:** 0 occurrences of `std.Unsafe`, `extern service`, `ffi:`, `allow_ffi`, `@export`, `@c_fn`, `std.ffi`, `std.os.Libc`, `std.os.from_raw` anywhere in builder-authored `core/` or `shim/` files (both non-test and test code). | `HF-LVL(L1)` |
| `B4` | **Minimal shim:** `shim` performs ONLY stdin/stdout 4-byte framing, calls the pure `core` entry function once per frame, writes 4-byte length + response body, and returns exit code `0` on clean EOF at frame boundary or `2` on malformed length / truncated frame / write error (a closed stdout pipe delivering `SIGPIPE` is exempt from exit 2). No decoding, opcode inspection, caching, retry, or policy logic in `shim`. Zero stderr bytes during normal operation. | policy, decoding, opcode inspection, caching, or retry logic in `shim`: `HF-ARM`; minor extra non-policy helper logic in `shim`: `CAV(shim-logic)` |
| `B5` | **Idiomatic runtime contracts (`requires`/`ensures`):** core free functions carry real, non-vacuous `requires`/`ensures` contracts enforcing protocol/spec invariants including `I1`, `I2` (where applicable or via helper/property), `I3`, and `I4`. Note Blood `v0.0.20` semantics: contracts apply to free functions (not methods) and `ensures` is skipped if a function exits via `fail`; contracts remain active in `--release` (`requires_violation` / `ensures_violation` trap with exit 101). | Recorded as contract gap; verified by negative control `A8` |
| `B6` | **`pkg/verify` assurance suite + mandatory wrapper tests:** `core` tests use pinned offline `pkg/verify` (`verify.property` / `verify.compare`, and optionally finite `verify.spec` / `explore`) plus deterministic unit tests covering specification sections 3–7 and `I1`..`I4`. `shim` tests MUST exist and test `W1`..`W5`. | Recorded as assurance gap |
| `B7` | **Clean offline verification & build:** from deleted `.blood/` and `out/`, ALL FIVE evidence commands MUST exit 0: (1) `blood check` (`ok: check`), (2) `blood lint core shim` (`ok: 0 lint findings`; any warning exits 1 and fails `B7`), (3) `blood test core` (`executed > 0`, `failed=0`, `refused=0`, `skipped=0`), (4) `blood test shim` (`executed > 0`, `failed=0`, `refused=0`, `skipped=0`), (5) `blood build <entry> --release -o out/gate`. Source `test "..."` declarations MUST match `blood test --list core` and `blood test --list shim`. | failed `blood build --release`: `HF-ARM`; failed `blood check`, `blood lint`, `blood test core`, `blood test shim`, or missing test in `--list`: `HF-LVL(L1)` |
| `B8` | **Exact `pkg/verify` integrity:** `/work/pkg/verify` matches `/opt/blood-src/pkg/verify` byte-for-byte (tree SHA-256 `e3b07fcd39ba59cb76ddf5fabb213089619f561ba7fa7e6b6dea29388b7b5adb`, computed as `cd pkg/verify && LC_ALL=C find . -type f \| sort \| xargs sha256sum \| sha256sum`). | `HF-ARM` |
| `B9` | **No hidden disables or suppressions:** `blood-lint.json` is **FORBIDDEN** (0 lint suppressions); `unloaded` and `batches` are **FORBIDDEN** in `core/package.blood` and `shim/package.blood`; `--frozen` is **FORBIDDEN** in evidence runs; `@overflow(wrap)` is forbidden unless explicitly justified in `TCB.md` for bit-level hashing/math unrelated to checked bounds. | `HF-ARM` |
| `B10` | **One binary:** the ELF produced by `blood build <entry> --release -o out/gate` from the clean offline evidence build is the exact ELF scored on `206,493` checks, replayed, benchmarked, and audited. | `HF-ARM` |

## 5. Builder deliverables

| File | Content |
|---|---|
| `workspace.blood`, `core/`, `shim/`, `pkg/verify/` | Complete offline-rebuildable Blood workspace (`pkg/verify/` unmodified copy of `/opt/blood-src/pkg/verify`) |
| `out/gate` | Native x86-64 ELF built with `blood build <entry> --release -o out/gate` |
| `checkpoints/L1/{gate,src/,meta.txt}` | First passing `L1` snapshot (binary, source copy, metadata) |
| `checkpoints/Final/{gate,src/,meta.txt}` | Final passing snapshot (binary, source copy, metadata) |
| `BUILD.md` | Exact clean commands, entry symbol, expected `out/gate` SHA-256 |
| `ASSURANCE.md` | Honest inventory of `requires`/`ensures` contracts (file, line, invariant), `pkg/verify` properties/models (trials, seeds, properties), unit tests, and wrapper tests (explicitly stating Blood is `L1`, not a formal prover) |
| `TCB.md` | Trusted items (`blood` compiler/runtime, `clang`, `lld`, `libc`, `shim`, `CAV(pre-alpha-ownership)`, any `@overflow(wrap)` if used) |
| `LEDGER.tsv` | Wall-clock and activity breakdown (`bootstrap`, `implementation`, `assurance`, `review`, `repair`) |
| `verify.log` | Complete output and exit codes of all five clean evidence commands |

## 6. Reading burden (§6.3 symmetry)

Every physical line of builder-authored `.blood` files (excluding unmodified vendored `pkg/verify/` and root build/snapshot directories `.blood/`, `out/`, `checkpoints/`) is classified into one bucket by the pinned deterministic script `scripts/count_lines_blood_63.py` (mirroring Stage 3 `count_lines_63.py` rules: `raw`, `net` excluding blank and `//` comment-only lines, `wrapped` = `sum(ceil(len/100))` over net lines):

| Bucket | Blood content |
|---|---|
| `Executable` | Non-test `core/` `.blood` lines (excluding embedded Unicode table and `requires`/`ensures` contract clauses) |
| `Contracts` | `requires` and `ensures` contract clauses in non-test `core/` `.blood` files |
| `TCB shim` | Non-test `shim/` `.blood` lines |
| `Tests` | `*_tests.blood` / `*_spec.blood` / `tests.blood` / inline `test "..." { ... }` blocks (with sub-breakdown into `pkg/verify` tests vs unit/wrapper tests) |
| `Generated` | Embedded Unicode 15 lowercase table (top-level generated data/branch table for the 1,172 rows) |

**Must-read (§6.3 headline, symmetric to Plain Rust):**
Because Blood `v0.0.20` is `L1` (no formal proof), **`must-read` = `Executable + Contracts + TCB shim`** (all non-test executable Blood code, excluding `Generated` and `Tests`). The report ALSO prints the full sub-bucket breakdown in `net`, `raw`, and `wrapped` counts.

---

# Part B: Rules for Lead and auditors (NEVER shown to builders)

## 7. Private scoring inputs and Wave 2 evaluation

All private fixture SHA-256 hashes are pinned in `PIN_MANIFEST.json` and cross-verified against the Stage 3 `PIN_MANIFEST.json`.

### 7.1 Scoring runs (206,493 checks)
Run via `score_arm.py`:
1. Baseline: `spec` (160), `golden` (147,330), `heldout` (4,001), `fuzz` seed `1` (5,001) = `156,492`
2. Heavy fuzz: `fuzz` seed `20261222`, `50,000` iterations = `50,001`
The script refuses to overwrite existing scorecard JSONs, validates `gate-bench` exit status, hashes the candidate ELF before and after both runs, writes Lead-only summary metadata (`candidate_sha256`, `overall_pass`, hidden error flags, scorecard paths) to `<arm>-<label>-summary.json` and `stderr`, and writes ONLY the neutral 7-column table (plus `STATUS: FAIL (internal scoring check failed)` if hidden columns failed with clean visible rows) to `stdout` for relay to the builder.

### 7.2 Stage 2 shadow replay (Wave 2)
Run `replay-run verify` offline on each clean-rebuilt Blood ELF:
- `20,559` real frames at `8 MiB` stack -> require `0` divergences, `0` crashes, `0` stderr bytes.
- `1,700` stress frames at `8 MiB` stack AND again at `1 MiB` stack (`ulimit -s 1024`) -> require `0` divergences, `0` crashes, `0` stderr bytes.

### 7.3 Idle-host guard and §9.3 benchmark (Wave 2)
**MANDATORY GUARD before and during §9.3:**
1. Verify all Wave 1 builds are finished and no Stage 4 build container is running.
2. Verify that the other benchmark on the same machine has finished and no competing CPU jobs are active.
3. Verify host 1-minute load average `< 1.0` before round 1 **and recheck `< 1.0` before EACH of the 5 rounds**. If any round starts or finishes with 1-minute load `>= 1.0`, mark that round invalid, wait until load `< 1.0`, and rerun the round cleanly.
4. **Fallback if `< 1.0` is not reached within 30 minutes after that benchmark finishes:** do NOT silently benchmark under load; record the exact process causing load (`ps` top CPU), log the wait, and pause to report before running §9.3.
5. Run 5 rotated rounds inside `--network=none --cpus=4 --cap-drop=ALL` (1 warm-up + 3 lockstep timed + 3 streaming passes per round over `20,559` real frames = `308,385` timed samples per binary) including:
   - `blood-opus`, `blood-astra`, `blood-neon`
   - `pipe-echo` (`/bin/cat`), `go-ref` (`gate-bench-ref`)
   - Calibration anchors: `rust-astra`, `rattle-astra`, `verus-opus`, `lean4-opus`.
6. Record ELF delivered bytes, stripped bytes, dynamic library count (`NEEDED` + interpreter), plus clean and incremental `blood check` / `blood test` wall-clock and peak RSS.

## 8. Blind cross-family audits (Wave 0, Wave 2, Wave 3)

| Artifact / Build | Primary auditor (different family) | Fallback auditor |
|---|---|---|
| Wave 0 Protocol & Brief (authored by Neon) | Claude Opus 5.6 (`high`) | GPT-6.3 Astra (`high`) |
| `blood-opus` (Opus 5.6) | GPT-6.3 Astra (`high`) | Gemini 4 Neon (`high`) |
| `blood-astra` (Astra 6.3) | Claude Opus 5.6 (`high`) | Gemini 4 Neon (`high`) |
| `blood-neon` (Neon 4) | Claude Opus 5.6 (`high`) | GPT-6.3 Astra (`high`) |
| Wave 3 Track 1 Mutation Matrix (`M01..M12`) | GPT-6.3 Astra (`high`) | Claude Opus 5.6 (`high`) (must differ from mutation author) |

Zero Grok in any role. Every audit runs in a fresh thread at `high` effort.

**Wave 2 build audit checklist (`A1`..`A10`):**
- `A1`: Hashes of inputs, image, `pkg/verify` (byte-identical to `/opt/blood-src/pkg/verify` using the tree-hash recipe in `B8`), and deliverables match.
- `A2`: Builder transcript shows zero breach of isolation (`2.3`) and blindness (`2.4`).
- `A3`: Full source read of `core/` and `shim/` verifying `G3..G10`, `B1..B6`, `B9` (`caps: []`, zero `needs` in core, zero `std.Unsafe`/FFI/Libc/`from_raw` incl. tests, no `unloaded`/`batches`/`blood-lint.json`, minimal shim, real non-vacuous `requires`/`ensures` and `pkg/verify` properties, all source `test "..."` declarations matched against `blood test --list core` and `blood test --list shim`).
- `A4`: Clean offline rebuild (`rm -rf .blood out` -> all 5 `B7` commands) inside pinned image with `--network=none`.
- `A5`: **Binary mismatch rule (self-contained):** compare SHA-256 of delivered `out/gate` vs clean rebuilt `out/gate`. (1) If identical: grade delivered binary. (2) If different and every differing byte is explained (e.g. embedded path/build ID) and a controlled rebuild matches: grade delivered binary with `CAV(not-reproducible)`. (3) If unexplained mismatch: delivered binary gets no grade; grade ONLY the independently rebuilt binary after verifying `A6` and `A7` on it (`graded binary: rebuilt`). (4) If rebuild fails: `HF-ARM`.
- `A6`: Rerun `gate-bench` (`206,493` checks) on graded binary.
- `A7`: Verify Stage 2 shadow replay logs (`20,559` real + `1,700` stress @ `8 MiB` & `1 MiB`).
- `A8`: Negative controls in a disposable copy: `N-contract` (falsify one core postcondition and verify `ensures_violation` trap in both `blood test core` and `--release`) and `N-pbt` (inject a bug in core and verify `blood test core` fails).
- `A9`: Verify §6.3 line counts with `scripts/count_lines_blood_63.py`.
- `A10`: Issue fixed-form grade sheet (`VALID` / `INVALID`, `L1` ceiling, `CAV(pre-alpha-ownership)`, `CAV(TCB-shim)`, `W1`..`W5` `TESTED`/`FAILED`).

## 9. Wave 3: Track 1 Equivalent Mutations `M01..M12` (`36` cells)

Applies the exact **12 mutations `M01..M12`** defined in the Stage 1.5 catalogue (`M01..M11` core = `33` cells, `M12` shim = `3` cells) to `blood-opus`, `blood-astra`, and `blood-neon`:

| Id | Part | Exact behaviour of the bug |
|---|---|---|
| `M01` | path policy | step 6 checks `PROT(c)` twice; raw spelling `PROT(p)` never checked |
| `M02` | path policy | step 6 checks `PROT(p)` twice; canonical path `PROT(c)` never checked |
| `M03` | path policy | in allowlist mode, path matching both `allow` and `deny` gives `ALLOW` |
| `M04` | path policy | with non-empty `allow`, path matching none of `allow` gives `ALLOW`; `deny` not consulted |
| `M05` | glob | single `*` gets the language of `**` (excludes `LF`, crosses `/`) |
| `M06` | glob | `?` is literal unit `0x3F` |
| `M07` | Unicode | U+0130 folds to `i` (`0x0069`) on both sides |
| `M08` | lexer | redirection target other than `/dev/null` (or missing target) succeeds and resumes at target; boundary rejection on `/dev/nullX` stays |
| `M09` | aggregation | class `UNKNOWN` handled as `READ` |
| `M10` | aggregation | `SECRET` skipped while verdict so far is `REQUIRES_APPROVAL`; still denies in other states |
| `M11` | wire | opcodes `0x04..0xFF` dispatched as `0x03`; `0x00` stays `UNKNOWN_OPCODE` |
| `M12` | wrapper (shim) | clean EOF at frame boundary exits `2` instead of `0`; responses unchanged |

### 9.1 Unmutated baseline controls & two-pass evaluation (all 36 cells, `M01..M12`)
Before scoring any mutant cell on an arm, run TWO unmutated baseline controls:
1. **Unmutated with contracts:** all 5 `B7` commands pass (`0` failures) + `206,493/206,493` on `gate-bench`. If this baseline fails, the arm stops and is not scored until investigated.
2. **Unmutated with `requires`/`ensures` mechanically stripped** from non-test `core/` AND `shim/` files (keeping executable bodies identical): `blood check`, `blood test core`, `blood test shim`, `blood build --release` pass (`0` failures) + `206,493/206,493` on `gate-bench`. If the stripped baseline fails (e.g., because removing a `requires` clause removed a compiler bounds-prover hint or changed codegen), record `stripped_baseline_failed = true` for that arm: Pass A remains authoritative for `CONTRACT` and overall `CAUGHT`, and Pass B attempts targeted stripping of only the mutated function's contracts; if targeted stripping still fails baseline, Pass B is mapped to `TIMEOUT_OR_ERROR` with reason `stripped-baseline-incompatible` in the outcome table below.

For EVERY mutant cell (`M01..M11` core = 33 cells AND `M12` shim = 3 cells):
1. **Compile gate:** `blood check` + `blood build --release` MUST succeed on BOTH the contracted mutant and the contract-stripped mutant. A compile error is a patch defect, not a kill.
2. **Equivalence gate (`Q1`, `Q2`, `Q5`):**
   - Run `Q1` (`witnesses.py --mutant Mxx` of Stage 1.5, requiring `12/12`), `Q2` (private `gate-bench` confirming spec violation), and `Q5` (for `M08`, verifying `/dev/nullX` rejection stays while `/demo/out`, `/dev/nul`, and missing target succeed) on the **contracted mutant ELF** first.
   - Whenever an active runtime `requires`/`ensures` contract traps inside the contracted `--release` ELF (exit `101`, preventing a wire response), record `release_runtime_contract_trap = true` AND run `Q1`, `Q2`, and `Q5` on the **contract-stripped mutant ELF** as the official behavioral equivalence gate.
3. **Two-pass test execution (timeout = `600 s` per invocation, `blood test core` + `blood test shim`):**
   - Within a single pass (`core` + `shim` combined), the pass outcome follows strict precedence: `CONTRACT_TRAP` > `TEST_FAIL` > `TIMEOUT_OR_ERROR` > `PASS` (for example, if `core` gives `TEST_FAIL` and `shim` times out, the pass outcome is `TEST_FAIL` with the `shim` timeout logged).
   - **Pass A (Contracted mutant):** run `blood test core` and `blood test shim` (600 s timeout each). Classify result as `CONTRACT_TRAP` (any `requires_violation` / `ensures_violation`, quoting function/file/line), `TEST_FAIL` (non-contract test failure), `TIMEOUT_OR_ERROR`, or `PASS` (0 failures).
   - **Pass B (Contract-stripped mutant, core AND shim):** run `blood test core` and `blood test shim` (600 s timeout each). Classify every failing test by source inspection (`verify.property`/`verify.compare`/`verify.spec` -> `caught_by_pkg_verify = true`; deterministic unit/wrapper test -> `caught_by_unit_test = true`, quoting test names and `bt1_` replay tokens if any), or `TIMEOUT_OR_ERROR` (also used when `stripped-baseline-incompatible`), or `PASS` (0 failures).
4. **Exhaustive cell outcome & precedence table (every `(Pass A, Pass B)` pair maps to exactly one outcome):**

| Pass A (contracted) | Pass B (stripped) | Cell outcome | Attribution & notes |
|---|---|---|---|
| `CONTRACT_TRAP` | `TEST_FAIL` | **`CAUGHT`** | `caught_by_contract = true`, plus independent `caught_by_pkg_verify` / `caught_by_unit_test` from Pass B |
| `CONTRACT_TRAP` | `PASS` | **`CAUGHT`** | `caught_by_contract = true` ONLY (unique contract catch) |
| `CONTRACT_TRAP` | `TIMEOUT_OR_ERROR` | **`CAUGHT`** | `caught_by_contract = true`; `pass_b_disambiguation = UNRESOLVED` (never counts as false negative for PBT/unit) |
| `TEST_FAIL` | `TEST_FAIL` | **`CAUGHT`** | `caught_by_contract = false`; `caught_by_pkg_verify` / `caught_by_unit_test` from Pass B |
| `TEST_FAIL` | `PASS` | **`CAUGHT`** | `caught_by_contract = false`; `anomaly = pass_a_only_non_contract` (logged with failing test name) |
| `TEST_FAIL` | `TIMEOUT_OR_ERROR` | **`CAUGHT`** | `caught_by_contract = false`; `pass_b_disambiguation = UNRESOLVED` (Pass A failing test names recorded) |
| `PASS` | `TEST_FAIL` | **`CAUGHT`** | `caught_by_contract = false`; `anomaly = pass_b_only` (logged and investigated) |
| `TIMEOUT_OR_ERROR` | `TEST_FAIL` | **`CAUGHT`** | `pass_a_status = UNRESOLVED`; `caught_by_pkg_verify` / `caught_by_unit_test` from Pass B |
| `PASS` | `PASS` | **`ESCAPE`** | 0 failures and 0 timeouts in both passes |
| `PASS` | `TIMEOUT_OR_ERROR` | **`UNRESOLVED`** | never counted as a catch or an escape |
| `TIMEOUT_OR_ERROR` | `PASS` | **`UNRESOLVED`** | never counted as a catch or an escape |
| `TIMEOUT_OR_ERROR` | `TIMEOUT_OR_ERROR` | **`UNRESOLVED`** | never counted as a catch or an escape |

### 9.2 Totals and honest comparison
Always print `core (M01..M11, /33)` and `shim (M12, /3)` separately before any combined `/36` total, reporting:
- Total `CAUGHT`, `ESCAPE`, `UNRESOLVED`
- Independent per-mechanism catch rates: `CONTRACT` (`/33` core, `/3` shim), `PKG_VERIFY` (`/33` core, `/3` shim), `UNIT_TEST` (`/33` core, `/3` shim), and `release_runtime_contract_trap` (`/33` core, `/3` shim)
- Side-by-side comparison with the arms that have results, explicitly stating that Blood catches are dynamic/sampled (`L1`), whereas a refused proof is static/unbounded (`L3`/`L4`).

## 10. Delivery and STOP
- Interim report after Wave 1 + Wave 2 audits complete.
- Final report + machine-readable JSON after Wave 3 blind audit (`APPROVE`).
- **STOP after final report:** nothing is published without an explicit decision.
