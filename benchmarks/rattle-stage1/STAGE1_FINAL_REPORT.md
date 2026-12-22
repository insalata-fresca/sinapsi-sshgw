# Stage 1 final report: Rust with tests and fuzzing against Rattle with compiler-checked proofs

* **Date:** 22 December 2026 (UTC)
* **Public summary:** <https://sinapsi.insalata-fresca.ch/rattle-corridor-experiment.html>
* **Frozen specification v1.2:** [`docs/rattle-stage1-spec.md`](../../docs/rattle-stage1-spec.md) (564 lines, 5,321 words, SHA-256 `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`) and [`docs/rattle-stage1-unicode15-lower.tsv`](../../docs/rattle-stage1-unicode15-lower.tsv) (1,172 rows, SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`).
* **Evaluation harness:** [`cmd/gate-bench`](../../cmd/gate-bench), 206,493 checks per binary: 160 specification, cap and framing checks; 147,330 golden C# checks from 21,047 vectors (14,117 pinned Go divergences applied, 42 over-cap excluded from the C# comparison); 4,001 fresh-seed held-out checks (seed `2026122101`, including `Allow` cases); 5,001 baseline fuzz checks (seed `1`); and 50,001 heavy differential fuzz checks (seed `20261222`).
* **Rattle toolchain:** [`anthropics/rattle`](https://github.com/anthropics/rattle) commit `3237c1496bb7`, `build/rattle` SHA-256 `f33002fbf311d44a0c1d4df229dbcbed5bdb06e401a992fb12f615fdc35747e0`. The initial bootstrap took 4h 07m 07s and a clean rebuild took 4h 00m 29s, with a bit-identical binary.
* **Matrix:** 3x2 (`claude-opus-5-6`, `gpt-6.3-astra`, `gemini-4-neon`), all at `high` effort, with a 3h wall-clock cap per arm, offline and blind. `grok-4.7` was dropped after it hit an xAI quota limit on its Rust arm.

## 1. Scorecard

| Arm | Model (`high`) | Build time (L1 / final) | Ratio to Rust | Production / formal / test lines | ELF size and dynamic libraries | 206,493 checks (runtime) | Independent blind audit |
|---|---|---|---|---|---|---|---|
| **A1 `rust-opus`** | `claude-opus-5-6` | `16m 39s` (`999s`) | `1.00x` | `978` (`889` src, `89` build.rs) / `0` / `1,578` | `1,152 KB`, `0` (`9f2f76125479`) | PASS (`40.2s` + `4.2s`) | Baseline control |
| **A2 `rust-astra`** | `gpt-6.3-astra` | `6m 59s` (`419s`) | `1.00x` | `524` (`492` src, `32` build.rs) / `0` / `847` | `608 KB`, `3` (`ba54fa910e4b`) | PASS (`41.1s` + `4.3s`) | Baseline control |
| **A3 `rust-neon`** | `gemini-4-neon` | `8m 34s` (`514s`) | `1.00x` | `1,379` (`1,218` src, `161` build.rs) / `0` / `1,798` | `390 KB`, `2` (`85d6ef9c3d15`) | PASS (`38.4s` + `3.9s`) | Baseline control |
| **B1 `rattle-opus`** | `claude-opus-5-6` | L1 `15m 46s` (`946s`) / final **`38m 58s`** (`2,338s`) | **`2.34x`** | `1,601` raw `.rt` (`1,207` filtered) / `906` AnTT specs and `2,136` proofs / `343` | `171 KB`, `0` (`977f85a78572`) | PASS (`44.1s` + `4.1s`) | **L4 `CAVEATS`** (Astra 6.3) |
| **B2 `rattle-astra`** | `gpt-6.3-astra` | L1 `5m 42s` (`342s`) / final **`32m 37s`** (`1,957s`) | **`4.67x`** | `954` `.rt` / `530` AnTT specs and `477` proofs / `186` | `151 KB`, `0` (`a41919375bdc`) | PASS (`42.1s` + `4.2s`) | **L3/L4 `CAVEATS`** (Opus 5.6) |
| **B3 `rattle-neon`** | `gemini-4-neon` | L1+L2 `9m 26s` (`566s`) / final **`57m 46s`** (`3,466s`) | **`6.74x`** | `2,045` `.rt` / `948` AnTT specs, `67` lemmas and `3,704` proofs / `778` (not archived) | `160 KB`, `0` (`8ab6cdd85029`) | PASS (`42.1s` + `4.2s`) | **L4 `CAVEATS`** (Opus 5.6) |

All six binaries passed: **1,238,958 checks** in aggregate, with 0 mismatches, 0 crashes, 0 timeouts and 0 loosenings on comparable C# checks (42 over-cap cases excluded from the C# comparison). The runtimes in brackets are the 156,492 baseline checks followed by the 50,001 heavy fuzz checks. All three Rattle L1 checkpoints also passed the 156,492 baseline checks.

All three Rattle builds reached `3/3 whole-program` verification with `0 user axioms, 0 FFI`.

Proof levels: L1 is memory safety, L2 is termination and panic freedom, L3 is functional equivalence to the formalised specification, and L4 is independent policy invariants.

### Audit findings on the proofs

* **`rattle-opus`** (L4 with caveats): declarative glob semantics, RFC 3629 UTF-8 rules and invariants I1 to I4. The exported `W4` flush predicate is weaker than the concrete loop: it allows an unwritten response suffix, although the loop flushes before the next read. The recorded `verify.log` had `108/113` actions cached.
* **`rattle-astra`** (L3/L4 with caveats): byte-identical offline rebuild and the strongest W1 to W5 framing claims. Glob matching and lowercase lookup are formalised algorithmically (DP and binary search mirroring `main.rt`) rather than declaratively, so a shared mistake in both would verify. I1 to I4 are derived through L3.
* **`rattle-neon`** (L4 with caveats): byte-identical offline rebuild, the best declarative L3 specification and separate I1, I3 and I4 proofs. However, `FailedNoResponse` is vacuous: it was defined as `ReadingState`, which is true on an empty trace. A trivial program that ignores all input and runs `exit 2` passed the full whole-program verdict, so W2 and W4 hold only in part.

## 2. The four research questions

### Q1. Can the proof stay green while the rule misses intent?

**Yes, in two ways.**

1. **Specification against intent.** An independent security audit found places where the frozen specification diverged from intent on legacy compatibility quirks, while remote shell semantics sat outside the pure-function boundary. All six builds reproduced the specified rules and every proof stayed green. Formal verification shows adherence to the formalised specification, not alignment with security intent or remote shell behaviour.
2. **Prose against formal contract.** An agent-written AnTT contract can be hollow while its prose comment reads as strong, as the `rattle-neon` `FailedNoResponse` case shows. The `rattle-astra` and `rattle-opus` findings above are weaker forms of the same gap.

### Q2. After passing its own tests, does Rust fail where proved Rattle holds?

**Not on this suite.** Once the specification was blind-reviewed and frozen, all three Rust builds matched Go and Rattle on every check. During construction, Rattle's proof checker caught a real whitespace-skipping refactor bug in `rattle-astra`. In the later audit it rejected a planted bug that removed the raw-path protected check in both `rattle-astra` and `rattle-neon`. Whether proofs outperform test suites over time depends on two conditional follow-ups: mutation testing with equivalent bugs, and five hidden rule changes to measure maintenance cost.

### Q3. How much must a person still read?

**The formal specifications did not consistently reduce the number of lines to audit.**

| Model | Formal lines to read (excluding generated table) | Same model's Rust `src/` | Formal / Rust |
|---|---|---|---|
| **Opus 5.6** | `756` (`912` with the 156-line table; `1,476` with the 564-line prose) | `889` (`978` with `build.rs`; `1,542` with prose) | **`0.85x` without the table, `1.03x` with it** (`0.96x` with prose) |
| **Astra 6.3** | about `619` (`530` specs, `64` inline, about `25` invariants) | `492` (`524` with `build.rs`) | **about `1.26x` lines (`1.66x` bytes)** |
| **Gemini 4 Neon** | `1,271` (`948` specs, `67` lemmas, `256` inline) | `1,218` (`1,379` with `build.rs`) | **`1.04x` lines (`1.15x` bytes)** |

An engineering estimate by Astra on the Opus arm puts review time at 90 to 150 minutes for Rust, against 120 to 210 minutes for a reviewer fluent in AnTT (240 to 480 minutes if unfamiliar with it). Trusting comments instead of reading the AnTT formulae defeats the guarantee. A proof trades reading implementation code for reading formal specifications of similar length, and buys machine-checked coverage of all inputs once those specifications are trusted.

### Q4. Build cost, proof cost and portability across model families

* **All three model families** (Anthropic, OpenAI, Google) reached whole-program verification inside the 3h cap (`32m 37s` to `57m 46s`).
* **L1 against Rust:** memory-safe compiled Rattle took about as long as Rust (`5m 42s` against `6m 59s` for Astra, `9m 26s` against `8m 34s` for Neon, `15m 46s` against `16m 39s` for Opus).
* **Rattle final against Rust:** the three builds took `2.34x-6.74x` as long: `2.34x` (Opus 5.6, under the `3x` decision threshold), `4.67x` (Astra 6.3) and `6.74x` (Gemini 4 Neon).
* **Size and speed:** Rattle produced `151-171 KB` static-PIE ELF binaries with no dependencies (Rust: `390-1,152 KB`). Baseline harness runtime: `42.1-44.1s` vs `38.4-41.1s` Rust. Heavy fuzz runtime: `4.1-4.2s` against `3.9-4.3s`.

## 3. Verdict and limits

Stage 1 alone does not justify adopting Rattle: tested Rust had no misses, proofs took longer, the lines a person must read did not consistently shrink, and every proof carried audit caveats. Mutation testing and five hidden rule changes are the next conditional steps.

* **Sample:** one run per model and arm, one operator, one filter.
* **Toolchain:** Rattle is an unaudited research preview. Stack and heap exhaustion are outside its verdict.
* **Rust compiler:** the offline sandbox used `rustc 1.99.0-nightly` with stable language features only. A stable toolchain was not checked.
* **Scope:** the proofs cover formal specifications, not shells or intent. Kani and Verus were not tested.
* **Unarchived tests:** the external test scripts behind the 778 lines reported for `rattle-neon` were not archived.

## 4. Published artefacts

The layout and reproduction steps are in [`README.md`](README.md). Compiled binaries and raw build logs are not published. `ARM_REPORT.json` files are the builders' own reports, with host paths rewritten to repository paths.

The recorded runs in [`scores/`](scores) used the corpus as it was before publication. The published corpus replaces deployment names with fictional examples. All six builds were scored again against the published corpus and harness and passed all 206,493 checks.

The published sources also rebuild bit for bit: all six binaries matched their recorded SHA-256 when built offline with the Stage 1 toolchains. The Rattle rebuilds reused a warm Bazel cache, so they are not a cold recheck of every proof.
