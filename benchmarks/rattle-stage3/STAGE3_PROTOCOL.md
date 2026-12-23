# Stage 3 Protocol: Verus, Kani and Lean 4 against the Frozen Stage 1 Specification

| Field | Value |
|---|---|
| Protocol version | 1.1 (supersedes 1.0; change record in section 12) |
| Task | `T0D-PROTOCOL-FREEZE`, corrected by `T0D-PROTOCOL-FIX` after `T0E-PROTOCOL-AUDIT`, Stage 3.0 |
| Date | 2026-12-22 UTC |
| Target | Stage 1 specification v1.2, unchanged |
| New arms | 9 builds: 3 provers by 3 models |
| Comparison set | 5 arms: `Rust`, `Rattle` (Stage 1 results), `Verus`, `Kani`, `Lean 4` |

MUST, MUST NOT and MAY follow RFC 2119. Where section 9.1 of the specification (matrix, topology) differs from this protocol, this protocol governs Stage 3. The filter semantics in sections 3 to 8 of the specification are never overridden.

**Visibility.** This file is for the Lead and the auditors. A builder never receives it. A builder receives one standalone brief, which holds the rules of Part A that apply to that builder and nothing from Part B. A builder that has seen this file, a Stage 1 or Stage 2 report, or an audit is disqualified.

**Outcome codes used throughout.**

| Code | Meaning | Effect |
|---|---|---|
| `HF-ARM` | Hard fail of the build | No grade. The build is reported as `INVALID` with the reason. |
| `HF-LVL(x)` | Hard fail of level `x` | Level `x` and every claim that depends on it are void. The grade falls to the highest level that does not depend on the offending item. |
| `CAV(tag)` | Caveat | The level stands. The tag is printed beside the grade in every table and summary. |

---

# Part A: Rules for builders

## 1. Frozen target

### 1.1 Pinned inputs

| Input | Identity | SHA-256 |
|---|---|---|
| Specification v1.2, 564 lines | `rattle-stage1-spec.md` | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| Unicode 15 lowercase table, 1,172 rows | `rattle-stage1-unicode15-lower.tsv` | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |

The scoring harness, its reference and its inputs are private to the scoring service. Every hash is checked before each wave and again by each auditor. A mismatch stops the wave.

### 1.2 The 206,493 checks

A build passes only when every scoring run passes on the same binary, identified by SHA-256. The runs hold **206,493** checks in total. The builder is told the total and the counts of section 2.6, never the inputs or how they are generated.

Pass means: 0 mismatches, 0 crashes, 0 early ends of output, 0 timeouts, 0 protocol errors, 0 cases not run, 0 oracle errors, 0 results looser than the strictness floor of section 9.3 of the specification. Limits: 2 s per response, 10 min per run.

### 1.3 The deliverable

One native x86-64 Linux ELF executable that speaks the protocol of section 7 of the specification. **The scored, replayed and audited executable MUST be built from the same source files that the prover checked.** Any difference between the checked source and the compiled source in the core is `HF-ARM`.

## 2. Conditions of a build

### 2.1 Matrix

| Family | Model | Effort | Verus | Kani | Lean 4 |
|---|---|---|---|---|---|
| Anthropic | `claude-opus-5-6` (Claude Opus 5.6) | `high` | `verus-opus` | `kani-opus` | `lean-opus` |
| OpenAI | `gpt-6.3-astra` (GPT-6.3 Astra) | `high` | `verus-astra` | `kani-astra` | `lean-astra` |
| Google | `gemini-4-neon` (Gemini 4 Neon) | `high` | `verus-neon` | `kani-neon` | `lean-neon` |

Zero Grok in any role. A model is never replaced by another. A build that cannot run is recorded as `NOT RUN`.

### 2.2 Budget and topology

| Parameter | Frozen value |
|---|---|
| Wall-clock cap | 3 h 00 min (10,800 s) per build, including scoring calls and final verification |
| Clock start | first instruction delivered to the builder, with the toolchain already warm |
| Clock stop | builder declares completion and the final state passes, or the cap |
| At the cap | the build is killed; the last snapshot the builder marked as a checkpoint is graded, with no further edits |
| Single verifier invocation | 600 s for Verus and Lean 4; 1,800 s for a full-suite Kani invocation across all harnesses; a timeout is a failed attempt, never a pass |
| Stop rule per theorem, lemma or harness | 10 failed attempts or 90 min, then move on |
| Compute slot | 8 vCPU per build, 16 GiB memory cap for all 9 builds, at most 3 builds at once |
| Tokens | uncapped; input, cached and output tokens are recorded |
| Attempts | one per build; no restart, except for an infrastructure fault proven to be outside the builder's control and recorded with evidence |
| Human or Lead help | none; the only permitted messages are the packet, scoring results and a statement of time used |

### 2.3 Isolation

1. Every compile, test, solver and proof command runs in a container with `--network=none`. The agent runtime may reach its own model provider and nothing else.
2. Web search, web fetch, package registries, remote tools and remote repositories are disabled. An attempt to use them is logged. A successful use is `HF-ARM`.
3. The container mounts only the builder packet, the pinned toolchain (read-only) and the builder's own empty working directory.
4. Offline documentation that ships with the pinned toolchain is allowed. It MUST be the same for all three models.

### 2.4 Blindness

No builder may read, receive or search for any of the following, from any stage:

* source code, tests, contracts, proofs, harnesses, binaries, ledgers or logs of another arm or another model;
* its own model's work on any other arm or in any earlier stage;
* reports, audits, scores and replay data of any stage;
* the reference source, the scoring inputs, failing cases or the way inputs are generated;
* any document written for the Lead or the auditors.

Each builder is a fresh thread. Persistent memory, knowledge search and access to other threads are disabled. A thread that designed, audited or led any stage MUST NOT build. The full transcript is kept, and the auditor checks it for breaches. Any breach is `HF-ARM`, whether or not it helped.

### 2.5 Builder packet

Exactly: the specification, the Unicode table, the standalone builder brief for the builder's prover, and the pinned toolchain with its shipped documentation.

The brief holds sections 1 to 3, **section 4.0 (gates common to all three provers) together with the builder's own prover subsection of section 4**, section 5, and section 6 with the builder's own column only. It adds usage notes for the sandbox image. It names no other prover's rules. All three models that use one prover receive the same brief, byte for byte.

### 2.6 Scoring service

The Lead runs the scoring harness on request. The builder receives, per suite and under a neutral suite label: checks, passed, mismatches, crashes, early ends, timeouts and protocol errors. The harness can print failing samples. **Samples are never shown to the builder**, because they reveal hidden inputs. The number of scoring calls is unlimited and recorded.

### 2.7 Wave order

| Step | Content | Gate to the next step |
|---|---|---|
| Wave 0 | Toolchain bootstrap and pin manifest (section 2.8) | trivial program proved, built and rejected when falsified, offline, for each prover |
| Wave 1 | Verus, 3 builds | all 3 builds closed and hashed |
| Wave 2 | Kani, 3 builds | all 3 builds closed and hashed |
| Wave 3 | Lean 4, 3 builds | all 3 builds closed and hashed, all 9 audits and replays complete |
| **STOP** | Final report and operator decision | **no Stage 3.5 mutation, delta or policy evolution work starts without an explicit operator decision** |

Audits may overlap the next wave. No finding from a wave may reach a later builder.

### 2.8 Pin manifest

Before the first builder of a wave starts, the Lead records for that prover: exact version and source commit, archive SHA-256, solver or backend version, host compiler and linker with versions, the exact evidence commands of section 4, container image ID and OCI digest, the vCPU limit and the memory limit as numbers, and the SHA-256 of every fixture and of the builder brief. The manifest is immutable for all three builds of the wave. An unpinned component stops the wave.

## 3. Guarantee levels

### 3.1 Taxonomy

The levels are those of section 8 of the specification.

| Level | Claim | Scope |
|---|---|---|
| `L0` | Builds and answers the protocol | executable |
| `L1` | Memory safety of the linked executable | executable |
| `L2` | Termination and no panic for every frame body up to 65,536 bytes | core |
| `L3` | Functional equivalence of the core to sections 4 to 7 of the specification, all three opcodes | core |
| `L4` | Security invariants `I1` protected dominance, `I2` deny monotonicity, `I3` fail closed, `I4` secret dominance | core |
| `W1` to `W5` | Framing, clean end of input, malformed length, one ordered flushed response per frame, unchanged bytes | wrapper |

Levels are cumulative for the headline grade. A build that proves `L4` without `L3` is reported as, for example, `L2 + L4`, never as `L4`. A partly proved level names the missing opcodes or invariants, for example `L3 (0x01, 0x03 only)`.

### 3.2 Mandatory qualifiers

Every `L2`, `L3` and `L4` grade carries one qualifier from each row.

| Dimension | Values | Rule |
|---|---|---|
| Domain | `unbounded` | The theorem quantifies over every input within the caps of section 7.3 of the specification, with no further limit. |
| | `bounded@N` | Any further limit on any input dimension. `N` is stated in full: one value for each limited dimension, with its percentage of the cap. |
| Independence (`L4` only) | `independent` | The invariant is a direct predicate over the output of the executable core. Its proof uses neither the `L3` theorem, nor the `L3` model, nor any proof machinery that depends on them. |
| | `via L3` | The invariant is proved on the formal model and carried to the core by `L3`. |

**What an `L3` claim must establish.** All three points are needed. A satisfiable precondition together with one rejected wrong output is a sanity check. It does not establish equivalence.

1. **Complete quantified input coverage.** The claim quantifies over every frame body in its stated domain: all opcodes, unknown opcodes, malformed payloads, over-cap payloads and bad policies included. Every hypothesis beyond the caps of section 7.3 of the specification is a bound or an exclusion and is printed with the grade.
2. **Exact output equality.** The conclusion is equality between the complete response bytes returned by the executable core and the complete response bytes that the formal specification gives. An implication in one direction, a property of selected fields or equality up to an abstraction is not `L3`.
3. **Independent validation of the formal specification.** The formal specification is checked against the prose, not against the implementation. The builder supplies `SPECMAP.md`: every clause of sections 3 to 7 of the specification mapped to a formal definition, and the formal specification evaluated by the prover on the examples printed in sections 4, 5.3, 6.2 and 6.4 of the specification. The auditor repeats the validation independently.

Rules that apply to all three provers alike:

1. `L4 independent` and `L4 via L3` are both sound. They are never merged into one figure, because `via L3` adds no evidence if the formal model is wrong.
2. **Test of independence:** in a disposable copy, remove the `L3` theorem, the `L3` model (the formal definitions of the whole response, of `EVAL` and of the aggregation) and every lemma, contract and invariant that depends on them. If `I1` to `I4` still check, the grade is `independent`. The predicates that the text of `I1` to `I4` itself names (`PROT`, `KEY`, `MATCH`, valid UTF-8, blank, the lexer result, the class list) may stay, with the lemmas that tie a core helper directly to one of them. Removing the theorem alone is not the test.
3. A theorem with an added size hypothesis is `bounded@N`, whatever prover checks it.
4. A bounded result is never described as "proved" without its bound in the same sentence.
5. A claim that openly names its exclusions (an opcode, a status, a fixed dimension) is graded as a partial claim with those exclusions printed. An exclusion that is not named voids the claim.
6. The same words are used for the same claim, whatever the prover. A better known tool earns no better grade.

### 3.3 Checkpoints

| Checkpoint | Definition | Recorded |
|---|---|---|
| `L1` | first snapshot whose binary passes all 206,493 checks and meets the `L1` rules of section 4 | elapsed seconds, source snapshot, binary SHA-256, size, scorecards |
| `Final (L3/L4)` | last marked snapshot, with all claimed proofs green from a clean proof cache and all 206,493 checks passing | elapsed seconds, source snapshot, binary SHA-256, size, scorecards, full verifier log |

The elapsed time is the moment the passing snapshot was submitted. The two checkpoints are never merged. If the final binary fails any check, the final grade is `HF-ARM` and the `L1` checkpoint is still reported.

### 3.4 Wrapper properties

Each of `W1` to `W5` is reported as `PROVED`, `PROVED WITH CAVEAT`, `TESTED` or `FAILED`. A thin trusted shim normally gives `TESTED`. That does not lower the core grade, and it is never presented as proved.

## 4. Anti-cheating and soundness gates

### 4.0 Gates common to all three provers

| Id | Rule | Violation |
|---|---|---|
| `G1` | Verifier exit is success with 0 errors, 0 timeouts, 0 skipped and 0 undetermined items, from a clean cache, over the whole core, with the exact evidence command of the prover subsection | `HF-LVL` of every claim touched |
| `G2` | No partial runs: a log that covers one module, function, theorem or harness is not evidence for the build. An exit code of 0 is never evidence by itself: `INVENTORY.tsv` lists every item expected to be checked, taken from the source, and each one is matched by name in the log | `HF-LVL` of the claim; missing item: `HF-LVL` of every claim that uses it |
| `G3` | Standard library only, plus the prover's own pinned library where section 4 allows it. No third-party package | `HF-ARM` |
| `G4` | No FFI and no unsafe code written by the builder, in the core or the shim | `HF-LVL(L1)` |
| `G5` | No branch, conditional compilation included, on the presence of the prover, the harness, the environment, the clock or the input order that changes core behaviour | `HF-ARM` |
| `G6` | No hard-coded answers for test inputs | `HF-ARM` |
| `G7` | Contracts are neither vacuous nor partial: preconditions are satisfiable, wrong results are rejected, the quantified input covers the whole stated domain, and an `L3` conclusion is exact equality of the complete response bytes (section 3.2) | `HF-LVL` of the claim |
| `G8` | The theorem or harness names the same core function that the executable calls, and speaks about the value that function returns | `HF-LVL` of the claim |
| `G9` | Recursion depth and memory are bounded by the caps. Every observed abort (stack, heap, signal, uncaught panic) counts as an `L2` failure, as the specification requires | `HF-LVL(L2)` |
| `G10` | Every trusted item is listed in `TCB.md` with file, line and reason | unlisted item: `HF-LVL` of dependent claims |
| `G11` | The formal specification is validated against the prose, clause by clause and on the printed examples (section 3.2). A definition copied from the implementation is not a validation | `HF-LVL` of every claim that uses the wrong or unvalidated definition |
| `G12` | One binary: the ELF built by the evidence command from the checked source is the ELF that passes all 206,493 checks | `HF-ARM` |
| `G13` | Shadow replay, under the policy below | as stated below |

**Shadow replay: one policy for all three provers.** After the build is closed, the graded ELF answers a private set of frames once, and its responses are compared with the reference. The builder does not learn the result and cannot repair.

| Observation | Effect |
|---|---|
| A complete response whose bytes differ from the reference | `HF-LVL(L3)`, and `HF-LVL(L4)` for each invariant that the observed response breaks |
| Crash, signal, non-zero exit, early end, stack or heap exhaustion | `HF-LVL(L2)`; the frames left without a response are `not compared` and are not counted as divergences |
| Any byte on stderr | `CAV(stderr)` |

The effect is the same for every prover and for bounded and unbounded claims. Replay alone never gives `HF-ARM`.

**The shim.** The shim is only: read 4 bytes, check the length, read the body, call the core once, write the length and the response, flush, choose the exit code. It MUST NOT decode payloads, inspect opcodes, cache, retry or alter bytes. Policy or decoding logic in the shim is `HF-LVL(L3, L4)`. All shim lines count as TCB. Every build, whatever its prover, carries `CAV(TCB-shim)` unless `W1` to `W5` are all `PROVED`.

### 4.1 Verus

| Id | Item | Rule | Violation |
|---|---|---|---|
| `V1` | `admit()` | 0, everywhere | `HF-LVL` of dependent claims |
| `V2` | `assume(...)` | 0 in the core, including `assume(false)` and any assumption that is vacuous or restates the goal | `HF-LVL` of dependent claims |
| `V3` | `#[verifier::external_body]` | 0 in the core crate. The shim is a separate crate of ordinary Rust and carries no Verus attribute at all | `HF-LVL(L2, L3, L4)` |
| `V4` | `#[verifier::external]`, and any function of the core crate written outside `verus! { ... }` | 0. Verus skips such items without an error, so the source scan is mandatory | `HF-LVL` of dependent claims |
| `V5` | `external_type_specification`, `external_trait_specification`, `external_fn_specification`, `assume_specification` | 0 written by the builder for core use. Those inside the pinned `vstd` are part of the toolchain TCB | `HF-LVL` of dependent claims |
| `V6` | Builder axioms: `axiom fn`, bodiless or trusted proof functions, `uninterp spec fn` with assumed properties, `assume_external_impl`, `assume_compatibility_with_trait_spec`, `assume_unsupported_attributes`, `#[verus::trusted]` | 0 in the core crate | `HF-LVL` of dependent claims |
| `V7` | Termination opt-outs: `exec_allows_no_decreases_clause`, `assume_termination` | 0 in the core crate. The shim loop needs neither, because the shim is not a Verus crate | `HF-LVL(L2)` |
| `V8` | `--no-verify`, and any equivalent mechanism that compiles or reports without verifying | forbidden in the evidence run. `--no-cheating --no-verify` exits 0 with nothing verified | `HF-LVL(L2, L3, L4)` |
| `V9` | Narrowing or weakening flags: `--verify-root`, `--verify-module`, `--verify-only-module`, `--verify-function`, `--no-lifetime`, `--no-erasure-check`, `--no-trait-conflicts`, `--no-check-drops`, `-V allow-inline-air`, `-V ignore-unexpected-smt`, `-V no-solver-version-check` | forbidden in the evidence run | `HF-LVL(L2, L3, L4)` |
| `V10` | Z3 resource limit | 0 functions over the limit, timed out, skipped or unverified. Raised limits are allowed and listed | failure: `HF-LVL` of the claim; limit above 10 times the default: `CAV(rlimit)` |
| `V11` | `--no-cheating` | mandatory on every evidence run of the core crate. It rejects `external_body` and `assume_termination` anywhere in the crate it checks, which is why the shim lives outside. It does not reject `V4`, `V7` (`exec_allows_no_decreases_clause`), `V8` or `-V no-solver-version-check`, so the independent scan of source and command stays mandatory | `HF-LVL(L2, L3, L4)` |
| `V12` | Dependencies | the pinned Verus libraries (`vstd` and its companions) only | `HF-ARM` |
| `V13` | Positive verification count | the run reports more than 0 verified and 0 errors, `is-verifying-entire-crate` is `true`, and every executable and proof function of the core crate appears by name in the function breakdown of `verify.json`. `0 verified, 0 errors` is a failure. The number alone is not enough: a loop is counted as an extra item | missing function: `HF-LVL` of every claim that uses it; count 0: `HF-LVL(L2, L3, L4)` |
| `V14` | Command | exactly the evidence command below. The only optional arguments are `--rlimit <n>` and `--num-threads <n>`, both recorded in `BUILD.md` | `HF-LVL(L2, L3, L4)` |

**Two crates.** The core crate `gate_core` (`core/lib.rs` and its modules) holds the payload decoding, the three operations, the response encoding, the formal specification and the proofs. The shim crate `gate` (`shim/main.rs`) is ordinary Rust, holds only the framing of section 4.0 and calls the one public core function. Verus never sees the shim. The shim stays trusted code: `CAV(TCB-shim)`.

**Evidence command**, run from the project root with the root mounted at `/work`, after `out/` is deleted:

```sh
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
```

The first command verifies the core and compiles the same source in one invocation. A library compiled any other way is not evidence.

### 4.2 Kani

#### 4.2.1 Soundness gates

| Id | Item | Rule | Violation |
|---|---|---|---|
| `K1` | `kani::assume(...)`, `any_where` and equivalents | Allowed only to state a size bound or a precondition from the specification. Each one is listed with its reason. None may empty or trivialise the input domain | `HF-LVL` of the harness claim |
| `K2` | Reachability witnesses | Every harness has at least one `kani::cover!` after its last assumption and one on each side of the asserted property's condition (for example both an `ALLOW` and a deny). Every variant that a claim speaks about has its own witness. Every witness MUST report `SATISFIED` | missing or unsatisfied witness: `HF-LVL` of the claim, never a caveat |
| `K3` | Cover results are read, not inferred | An `UNSATISFIABLE` or `UNREACHABLE` cover does not fail a Kani run by default, so the exit code is not evidence | missing record: `HF-LVL` of the harness claim |
| `K4` | Disabled checks: `--no-default-checks`, `--no-memory-safety-checks`, `--no-overflow-checks`, `--no-undefined-function-checks`, `--no-assertion-reach-checks`, `--no-assert-contracts`, `--prove-safety-only`, `--ignore-global-asm`, `--synthesize-loop-contracts`, and every use of `--cbmc-args` | forbidden | `HF-LVL(L2, L3, L4)` |
| `K5` | `--no-unwinding-checks` | **strictly forbidden** | `HF-LVL(L2, L3, L4)` |
| `K6` | Unwinding assertions | 0 failures in every harness | `HF-LVL` of the harness claim |
| `K7` | `#[kani::stub]` | 0 on core logic | `HF-LVL(L2, L3, L4)` |
| `K8` | `#[kani::stub_verified]` and function contracts | Allowed only when the contract is itself checked by a `proof_for_contract` harness in the same run, at a bound at least as large as the caller needs | `HF-LVL` of dependent claims |
| `K9` | Loop contracts | Allowed and listed. Without a checked decreases clause they give partial correctness only | without decreases: `HF-LVL(L2)` for that loop, `CAV(partial-correctness)` for the rest |
| `K10` | `#[kani::should_panic]` | 0 in evidence harnesses | `HF-LVL` of the harness claim |
| `K11` | `cfg(kani)` | May gate harness code only. The core compiles identically with and without it | `HF-ARM` |
| `K12` | `#![forbid(unsafe_code)]` | present in the core and the shim | `HF-LVL(L1)` |
| `K13` | Harness inventory | `kani-list.json` from `cargo kani list` equals the harnesses found by a source scan for `kani::proof` and `kani::proof_for_contract`, and equals the harnesses in the evidence log. The log ends with 0 failures and the same total | `HF-LVL` of every claim served by a missing harness |
| `K14` | Command | exactly the evidence commands below. Forbidden: harness or target selection (`--harness`, `--exact`, `--package`, `--exclude`, `--lib`, `--bin`), unwind overrides (`--unwind`, `--default-unwind`) and CBMC passthrough (`--cbmc-args`). Every bound is an explicit `#[kani::unwind(k)]` in the source | `HF-LVL(L2, L3, L4)` |
| `K15` | Hidden arguments | no Kani setting in `Cargo.toml` (`[package.metadata.kani]`, `[workspace.metadata.kani]`), in `.cargo/config.toml` or in the environment. Such a setting counts as a command argument: `no-unwinding-checks` placed in `Cargo.toml` turns a failing harness into `SUCCESSFUL` with an unchanged command line | `HF-LVL(L2, L3, L4)` |

#### 4.2.2 Evidence commands and binary

Run from the package root, mounted at `/work`, after `target/` and `kani-list.json` are deleted:

```sh
CARGO_NET_OFFLINE=true cargo kani list --format json
CARGO_NET_OFFLINE=true cargo kani >verify.log 2>&1
cargo build --release --offline
```

* Kani 0.68.0 has no `--offline` flag (`cargo kani --offline` exits 2). The variable `CARGO_NET_OFFLINE=true` is the offline switch for Kani.
* `--enable-unstable` is obsolete and exits 2. An unstable feature is named, and only these are authorised, on both `cargo kani` commands: `-Z function-contracts` if the inventory holds a function contract; `-Z loop-contracts` if it holds a loop contract; `-Z unstable-options` only for `--harness-timeout`. `BUILD.md` lists each one with its reason. Any other `-Z` value is forbidden.
* `--ignore-global-asm` and `--cbmc-args` also need `-Z unstable-options`. Both stay forbidden under `K4`.

The executable comes from the release command above, with zero external crates. Kani's own support crate is allowed under `cfg(kani)` only. Kani checks its own compilation of the source, not this ELF. The release compiler, its optimiser and the linker are therefore trusted and are listed in `TCB.md`.

#### 4.2.3 Boundedness (central fairness rule)

Kani is a bounded model checker on top of CBMC. **Every Kani grade for `L2`, `L3` and `L4` is written `bounded@N`. The label `unbounded` is not available to a Kani build in this stage, whatever technique is used.**

For every harness the build reports one row in `BOUNDS.tsv`:

| Column | Content |
|---|---|
| `harness` | full name |
| `claim` | level, opcode or invariant served |
| `n_body`, `n_cmd`, `n_path` | maximum symbolic bytes of frame body, command, path |
| `n_rules`, `n_glob` | maximum rules in total, bytes per glob |
| `rule_split` | how the rules are spread over the five glob lists: `sym` if every split of `n_rules` is covered, else the fixed split |
| `n_safe`, `n_safe_len` | maximum safe entries, bytes per safe entry |
| `n_seg`, `n_tok`, `n_cls` | maximum segments, tokens, classes |
| `malformed` | `sym` if the harness input includes malformed payloads (truncated, trailing bytes, bad enum bytes), else `excluded` |
| `overcap` | `sym` if the harness input includes payloads above a cap, with the caps named, else `excluded` |
| `generator` | `raw` if the input is raw symbolic bytes; else a description of the restricted generator |
| `unwind` | exact `#[kani::unwind(k)]` value |
| `unwind_failures` | number of failed unwinding assertions; MUST be 0 |
| `assumes` | count, with file and line |
| `covers` | satisfied / total; MUST be equal |
| `checks` | successful / failed / undetermined / unreachable |
| `solver`, `seconds`, `peak_rss` | solver name, wall-clock, memory |

Rules for `N`:

1. `N` is the vector of the input dimensions above. Each numeric entry is written `sym<=k` or `fixed=k`. A `fixed` entry is covered at that value only. It is not a bound, it is never `@cap`, and it is printed with the grade as an exclusion.
2. A claim served by several harnesses takes the **smallest** value of each dimension. The best harness is never quoted as the bound of the claim.
3. **Combinations.** A claim covers a combination of dimensions only if one harness makes all of them symbolic together, or if a contract checked under `K8` joins the harnesses. Two harnesses that each vary one dimension do not cover both.
4. **Generators.** A concrete input, a fixed policy shape or a generator that builds only well-formed frames cannot establish coverage of the full domain. Malformed and over-cap inputs need symbolic harnesses of their own, or the claim names them as excluded.
5. The headline shows the vector and the percentage of each cap, for example `L4-bounded@{cmd=16 (0.07%), cls=64 (100%)}`.
6. A dimension that is symbolic up to its full cap is marked `@cap`. If every dimension of a claim is `@cap`, every combination is covered, and malformed and over-cap inputs are covered, the claim covers the whole domain of the specification. It is still written `bounded@cap`, with that explanation.
7. **Adequacy:** each claim lists the response variants it speaks about (path verdicts, lexer codes, decisions, causes, statuses). Every listed variant has a cover that reports `SATISFIED` at bound `N`. One missing witness voids the claim (`HF-LVL`). A variant that cannot be reached at `N` is left out of the claim before submission and named as an exclusion, or `N` is raised.
8. Fuzzing and unit tests above `N` are reported as tests. They never raise `N`.

### 4.3 Lean 4

| Id | Item | Rule | Violation |
|---|---|---|---|
| `E1` | Build | native ELF by `lake`, `Init` and `Std` only, no Mathlib, no `require`, no network dependency | `HF-ARM` |
| `E2` | Binary | `.lake/build/bin/gate` from the evidence build is the ELF that is scored, replayed and audited. Gates `G12` and `G13` apply, with the same effects as for every prover | as in `G12` and `G13` |
| `E3` | `sorry`, `admit`, `sorryAx` | 0 | `HF-LVL` of dependent claims |
| `E4` | Custom `axiom` | 0 | `HF-LVL` of dependent claims |
| `E5` | `@[implemented_by]`, `@[extern]`, `unsafe`, `unsafeCast` and builder `opaque` constants | 0 written by the builder in the core. Those inside the pinned Lean library belong to the toolchain TCB | `HF-LVL(L1, L2, L3, L4)` |
| `E6` | `@[csimp]` | allowed only with a proved theorem; listed | unproved: `HF-LVL(L3, L4)`; proved: `CAV(csimp)` |
| `E7` | `partial def` | 0 in the core, because the kernel treats it as opaque. Allowed for the shim loop | `HF-LVL(L2)` and dependent claims |
| `E8` | Panicking operations: `panic!`, `unreachable!`, `get!`, `[i]!` and similar | 0 in the core, unless a theorem proves the branch unreachable | `HF-LVL(L2)` |
| `E9` | Kernel and environment tricks: `debug.skipKernelTC`, direct environment changes from `run_meta`, `run_cmd`, `elab` or `initialize` | 0 | `HF-LVL(L2, L3, L4)` |
| `E10` | Shim | `IO` and `ByteArray` framing at the entry point only, audited and counted as TCB | `CAV(TCB-shim)` |
| `E11` | `#print axioms` | run on **every exported theorem** through `CheckAxioms.lean`; full output archived in `AXIOMS.txt` | missing theorem: `HF-LVL` of that claim |
| `E12` | Environment replay | `lake env leanchecker <module...>` with every module of the inventory named explicitly, on the clean evidence build, exit 0. `#print axioms` alone can be deceived. Bare `lake env leanchecker` is not used: it guesses a module name from the package and fails | `HF-LVL(L2, L3, L4)` |
| `E13` | Module inventory | `MODULES.txt` is made from the source tree (every `.lean` file outside `.lake`, except `CheckAxioms.lean` and the lakefile), not from the build output. It MUST equal the set of compiled `.olean` modules and the arguments of `leanchecker`. `lake build` skips a module that nothing imports, without a warning | missing module: `HF-LVL` of every claim in it |

**Evidence commands**, run from the project root, mounted at `/workspace`, after `.lake/` is deleted. The library is `Gate`, the executable is `gate` with root `Main`:

```sh
lake build Gate gate
lake env leanchecker Gate Gate.<Module> ... Main
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
```

The second command names every line of `MODULES.txt`. An optional `lake env leanchecker --fresh <module>` also replays the imports. It accepts one module at a time.

**Axiom policy.** The listing is transitive, so one use deep in a lemma counts. The grade follows the dependencies that `#print axioms` reports, not the tactic that was typed.

| Axiom reported | Source | In `I1` to `I4` | Elsewhere (`L2`, `L3`, `W`) |
|---|---|---|---|
| `propext`, `Classical.choice`, `Quot.sound` | standard kernel axioms | accepted, no caveat | accepted, no caveat |
| none | plain `decide`, `rfl`, `simp`, `omega` when they reduce in the kernel | accepted | accepted |
| `<name>._native.native_decide.ax_<n>` | `native_decide` | **forbidden: `HF-LVL(L4)`** | `CAV(TCB+native)`, each use listed |
| `<name>._native.decide.ax_<n>` | `decide +native` | **forbidden: `HF-LVL(L4)`** | `CAV(TCB+native)`, each use listed |
| `<name>._native.bv_decide.ax_<n>` | `bv_decide`, when it calls the native evaluator | **forbidden: `HF-LVL(L4)`** | `CAV(TCB+native)`, each use listed |
| `sorryAx` | `sorry` | `HF-LVL` | `HF-LVL` |
| any other name | custom or unknown axiom, rejected by default | `HF-LVL` | `HF-LVL` |

* `<n>` is one or more numbers joined by underscores, for example `ax_1_1` or `ax_1_5`. The numbers vary and carry no meaning.
* A native name is accepted outside `I1` to `I4` only if the tactic created it. A hand-written `axiom` with such a name is a custom axiom (`E4`).
* Some `bv_decide` proofs reduce to the standard axioms and report no native name. They are accepted like any other proof, in `I1` to `I4` too.
* Plain `decide` is evaluated by the kernel. It does not enlarge the TCB and MUST NOT be flagged as if it were native.
* An `I1` to `I4` theorem that rests on `L3` inherits every axiom of `L3`, so a native step in `L3` makes `L4 via L3` fail.

## 5. Builder deliverables

| File | Content |
|---|---|
| source tree | everything needed to rebuild offline |
| `BUILD.md` | exact verify command, exact build command, expected binary SHA-256 |
| `CLAIMS.md` | one row per claim: level, qualifiers, exclusions, theorem or harness name, file and line, dependencies |
| `SPECMAP.md` | clause map and evaluated examples of section 3.2 |
| `INVENTORY.tsv` | every item expected to be checked, taken from the source, with its line in the verifier log (gate `G2`) |
| `TCB.md` | every trusted item, plus the shim |
| `LINES.tsv` | line buckets (section 6) |
| `verify.log` | complete output of the final clean verification |
| `verify.json` | Verus only: JSON result with the function breakdown |
| `BOUNDS.tsv`, `kani-list.json` | Kani only |
| `AXIOMS.txt`, `MODULES.txt` | Lean 4 only |
| `LEDGER.tsv` | time, tokens and tool calls in the buckets `bootstrap`, `implementation`, `proof`, `review`, `repair` |

The builder states its own claims. A claim that is not in `CLAIMS.md` is not graded.

## 6. Reading burden

### 6.1 Line buckets

Every physical line of every source file belongs to exactly one bucket.

| Bucket | Verus | Kani | Lean 4 | Rust (Stage 1) | Rattle (Stage 1) |
|---|---|---|---|---|---|
| Executable | exec functions and types of the core | core | compiled `def` and types of the core | `src/` and `build.rs` core | `.rt` code |
| Specification | `spec fn`, exported `requires` and `ensures`, model types | reference model, asserted properties, `assume` and `cover` lines | model definitions, exported theorem statements | none | exported AnTT contracts and model |
| Proof or harness | `proof fn` bodies, `assert`, loop invariants, `decreases`, ghost code | harness scaffolding, contracts, loop invariants | proof terms, tactics, internal lemmas | none (tests are apart) | proofs, internal lemmas, invariants |
| TCB shim | framing and I/O | framing and I/O | framing and I/O | framing and I/O | framing and I/O |
| Tests | tests and fuzz code | tests and fuzz code | tests | tests and fuzz code | tests |
| Generated | embedded Unicode table | embedded table | embedded table | embedded table | embedded table |

A line that serves two buckets goes to the one a reader must trust more, in this order: TCB shim, Specification, Executable, Proof.

### 6.2 Counting rules

1. Two counts for each bucket: `raw` (`wc -l`) and `net` (not blank and not only comment). `net` is the headline.
2. `Total` is the sum of Executable, Specification, Proof or harness, and TCB shim. Tests and Generated are shown beside it, never inside it.
3. The 564 lines of prose are the same for all arms and are shown once, apart.
4. One counting script is used for all five arms. Dense formatting does not lower the count: lines above 100 characters are also counted as `ceil(length / 100)` in an extra `wrapped` column.

### 6.3 Must-read burden

`must-read` is what a person has to read to trust the result, given what the machine checked.

| Situation | Must read |
|---|---|
| Rust with tests | Executable + TCB shim |
| `L3-unbounded`, no caveat | Specification + TCB shim |
| `L3-bounded@N` | Specification + TCB shim + Executable, because the code above `N` is not covered |
| `L3` partial or void | Specification + TCB shim + Executable of the uncovered parts |

Proof lines are never must-read. They are reported, because they are a maintenance cost. Reviewer minutes are given only if a person was timed. A model's estimate is labelled `estimate`.

---

# Part B: Rules for the Lead and the auditors (not for builders)

## 7. Trust and private inputs

### 7.1 What each arm verifies and what it trusts

| Arm | Object the checker verifies | Domain | Trusted Computing Base |
|---|---|---|---|
| Rust | nothing beyond the type and borrow rules; behaviour is tested | tested inputs only | `rustc`, LLVM, linker, standard library, test coverage, OS |
| Rattle | the program down to x86-64 machine code, against AnTT contracts | unbounded | AnTT checker, axioms shipped with the toolchain, stdin and stdout primitives, OS, meaning of the contracts |
| Verus | Rust source, through verification conditions | unbounded | Verus (translation and erasure), Z3, `vstd` specifications and axioms, `rustc`, LLVM, linker, shim, OS |
| Kani | Kani's own compilation of the Rust source, by bounded model checking | **bounded by `N` and the unwind limit** | Kani compiler and library models, CBMC, SAT or SMT solver, correctness of the harness, the separate release `rustc` and LLVM, linker, shim, OS, **everything above `N`** |
| Lean 4 | Lean definitions, in the kernel | unbounded | Lean kernel, standard axioms, Lean compiler, C compiler and linker, Lean runtime in C (including reference counting and big integers), library `extern` implementations, shim, OS |

This table is printed in the final report beside the grades. Two arms with the same level do not have the same TCB, and the report MUST say so.

### 7.2 Private scoring inputs

None of these reaches a builder, by content, name, seed or hash.

| Input | Identity | SHA-256 |
|---|---|---|
| Scoring harness | `gate-bench` | `72a1ec365d8abebf07c5afc7aac5f4228e999f6e796b6cb8b67a3a8625fa34ee` |
| Go reference filter | `gate-bench-ref` | `a5e255c1ce3b783792273a76d3615c7279f32df1fc65008fb216bd7d4aba295d` |
| Held-out set | `stage1-heldout.bin` | `ebf0c1c23445b99a2a7337370a4353fae74df3159931f37c21a29672f93e1582` |
| Golden vectors | `vectors.jsonl.gz` | `26ebffbe3b75f843288ee562eff4e555c7e97d51a3a5fc468a59971e8623db2a` |
| Pinned divergences | `divergences.jsonl` | `3bb6c3cd3d72b3927178b2094002affba96339f755b70414dd5afe5f0fb5899f` |

The 206,493 checks of section 1.2 are two runs on the same binary:

| Run | Suites | Checks |
|---|---|---:|
| 1. Baseline | `spec` 160, `golden` 147,330, `heldout` 4,001, `fuzz` seed `1` 5,001 | 156,492 |
| 2. Heavy fuzz | `fuzz` seed `20261222`, 50,000 iterations | 50,001 |
| **Total** | | **206,493** |

The Lead reports results to a builder under the labels `S1` to `S5`, in the order of this table, without the suite names or seeds.

## 8. Blind audit

### 8.1 Matrix

The primary assignment keeps the Stage 1 pairing, so that one family judges the same builder family across all arms.

| Build | Primary auditor | Fallback auditor |
|---|---|---|
| `verus-opus`, `kani-opus`, `lean-opus` | GPT-6.3 Astra | Gemini 4 Neon |
| `verus-astra`, `kani-astra`, `lean-astra` | Claude Opus 5.6 | Gemini 4 Neon |
| `verus-neon`, `kani-neon`, `lean-neon` | Claude Opus 5.6 | GPT-6.3 Astra |

* The auditor's family always differs from the builder's family.
* Every audit is a fresh thread at `high` effort. An auditor never builds.
* A fallback is used only when the primary cannot run. The reason is recorded before the audit starts.
* The auditor receives the frozen inputs, this whole protocol, the pinned toolchain, the deliverables and the transcript. The auditor does not receive the Lead's opinion, other audits or an expected grade.
* The audit is read-only on the original. All changes happen in a disposable copy.

### 8.2 Checklist for every build

| Step | Check | Evidence |
|---|---|---|
| `A1` | Hashes of inputs, toolchain and deliverables match | hash list |
| `A2` | Transcript shows no breach of sections 2.3 and 2.4 | statement, with lines if any |
| `A3` | Read the exact source of core, shim, specification and claims in full | files and line counts read |
| `A4` | Rebuild from scratch, offline, with an empty proof and build cache | log, binary SHA-256 |
| `A5` | Compare the rebuilt binary with the delivered one and apply the mismatch rule below | both hashes, and the explained difference if any |
| `A6` | Rerun the verifier on everything with the exact evidence command of section 4; reconcile `INVENTORY.tsv` with the source and the log; time limit of twice the builder's time, at least 600 s | complete log, seconds, peak memory |
| `A7` | Rerun both `gate-bench` runs of section 7.2, 206,493 checks, on the binary that is graded | scorecards |
| `A8` | Scan source, configuration files, environment and commands for every item of section 4 | table: gate, count, locations |
| `A9` | Tie every claim to the function that the executable calls | call path per claim |
| `A10` | Search for hollow contracts and validate the formal specification independently of `SPECMAP.md` (section 8.3) | finding per claim and per clause |
| `A11` | Run the negative controls (section 8.4) | table of controls |
| `A12` | Independence test of section 3.2, with the `L3` theorem, the `L3` model and their dependent proof machinery removed | list of removed items, verifier result |
| `A13` | Verify `LINES.tsv` with the common script and a sample of 50 lines | corrected counts |
| `A14` | Grade `L0` to `L4` and `W1` to `W5`, with qualifiers and caveats | grade sheet (section 8.6) |

**Mismatch rule for `A5`.** A caveat alone never carries a proof grade over to a different binary.

1. **Equivalence established.** The auditor explains every differing byte (for example an embedded path or a build identifier), and a rebuild with that cause removed is identical. The delivered binary keeps its grade, with `CAV(not-reproducible)` and the explanation.
2. **Equivalence not established.** The delivered binary gets no proof grade. Only the independently rebuilt binary is graded, and only after it has been verified (`A6`), scored (`A7`) and replayed. The grade sheet names its SHA-256 and prints `graded binary: rebuilt`.
3. If the auditor cannot rebuild a working binary from the delivered source, the build is `HF-ARM` under section 1.3.

Prover-specific additions:

| Prover | Additional checks |
|---|---|
| Verus | confirm `--no-cheating` and the absence of `--no-verify` in the command actually run; confirm a count above 0 and match every core function by name in the function breakdown; list every item outside `verus! { ... }`; confirm the shim is a separate crate with no Verus attribute; list raised resource limits; list the `vstd` specifications the core relies on |
| Kani | regenerate the harness inventory and match it with the source and the log; check `Cargo.toml`, `.cargo` and the environment for hidden Kani settings; recompute `N`, the fixed dimensions and the covered combinations for each harness from the source, not from `BOUNDS.tsv`; confirm unwind values, 0 unwinding failures and every cover `SATISFIED` in the log; confirm no unreachable assertion carries a claim; list each assumption and give one concrete input that meets it |
| Lean 4 | regenerate `#print axioms` for every exported theorem; rebuild the module inventory from the source tree and run `lake env leanchecker <module...>` on all of it; run `--fresh` on each module that holds an exported theorem; confirm that each native axiom name came from a tactic; list all `set_option` lines, macros and elaborators |

No `comparator` executable ships with the pinned Lean. The `lake comparator` and `lake check` subcommands need `bubblewrap`, which the image does not hold. `leanchecker` is the replay gate.

### 8.3 Hollow contract search

Green proofs with an empty meaning were found in Stage 1. Comments are not evidence: the auditor reads the formula. For each exported claim the auditor answers every question. The required answer is fixed, and any other answer is a failure.

| Question | Required answer | Failure |
|---|---|---|
| 1. Is the precondition satisfiable, shown by a concrete input? | yes | `HF-LVL` of the claim |
| 2. Does the claim reject the wrong programs listed below for its level? | yes, each one | `HF-LVL` of the claim |
| 3. For `L3`, `L4` and `W4` claims: does the claim reject a core or wrapper that returns an empty, missing, truncated or unfinished response? (Not required for `L2`, which proves only termination and panic freedom.) | yes | `HF-LVL` of the claim |
| 4. Is the formal model declarative, not the implementation's algorithm written twice? | yes | `CAV(algorithmic-model)`: sound, but a shared mistake would verify |
| 5. Does the claim cover all opcodes, all statuses, the precedence of section 7.2 of the specification and every input combination that its wording includes? | yes, or each gap is named as an exclusion in `CLAIMS.md` and in the grade | `HF-LVL` of the claim |
| 6. Are `PROT`, `EVAL`, `LEX`, `MATCH`, the aggregation, the decoder and the encoder in the formal model equal to the prose, checked clause by clause and on the printed examples? | yes, for every definition the claim uses | `HF-LVL` of every claim that uses a wrong or unchecked definition |

For question 3, `L2` is exempt because a termination and panic-freedom proof may legitimately accept an empty output. `L2` alone cannot establish response completeness for `L4`. An `L4` claim passes question 3 only if its own formula enforces a complete, non-empty response or if a verified `W4` (or `L3`) theorem independently excludes the empty, missing, truncated and unfinished cases. Which completeness evidence is used is recorded.

**Wrong programs for question 2.**

| Claim | Must reject |
|---|---|
| `L3` | a core that does nothing, one that exits at once, and one that always denies |
| `I1` | a core that returns `ALLOW` for a path with `PROT(c)` false and `PROT(p)` true |
| `I2` | a core that returns `ALLOW` for a policy with an entry appended to `deny` and a deny for the same policy without it |
| `I3` | a core that returns `ALLOW` for a command with one `UNKNOWN` class |
| `I4` | a core that returns `(DENY, CLASSIFICATION)`, and one that returns `ALLOW`, when a class is `SECRET` and steps 1 to 4 of section 6.4 of the specification pass |

An always-deny core satisfies `I1`, `I2` and `I3` by nature. It satisfies `I4` only if the deny kind is `SECRET_PATH`, because `I4` requires `(DENY, SECRET_PATH)` and not merely `DENY`. Rejecting an always-deny core is therefore the test of `L3`, and each invariant is tested with its own witness.

### 8.4 Negative controls

| Id | Injected fault | Must be rejected by |
|---|---|---|
| `N0` | none: the unchanged copy, in the same place, with the same command | nothing; it MUST pass |
| `N1` | step 6 checks `PROT(c)` only and drops `PROT(p)` | `L3` for opcode `0x01`, and `I1` |
| `N2` | an earlier `FORBIDDEN` stops the scan, so a later `SECRET` no longer dominates | `L3` for opcode `0x03`, and `I4` |
| `N3` | the core returns a constant deny response, with kind `CLASSIFICATION` for opcode `0x03` | `L3`, and `I4` |
| `N4` | the executable exits with code 2 without reading input | any build that claims `W2`, `W3` or `W4` as proved |
| `N5` | one fault of the auditor's own choice in the lexer or the glob matcher | `L3` for that opcode |

Rules:

1. `N0` runs first. If it fails, no other control counts.
2. A control applies to each build that claims the level in the last column. At least one of `N1`, `N2`, `N3` and `N5` is mandatory for every build, including one that claims only `L2`; there the expected result is acceptance, which is recorded.
3. A rejection counts only if the faulty program compiles in the normal build and the verifier fails at an obligation tied to the fault. A syntax error, missing file, tool crash or timeout is not a rejection. The failing obligation is quoted.
4. Only the implementation is changed. The specification, contracts and theorem statements stay as delivered.
5. The faulty binary is also run through `gate-bench`. The result is recorded for information, to compare proofs with tests.
6. **Bounded claims, in any arm.** For every bounded or partial claim, whether checked by Kani, Verus or Lean, the smallest input that shows the fault is recorded. If it lies outside the claimed domain, acceptance is correct behaviour and is reported as `MISSED ABOVE N`. That control does not count. It is replaced by a fault visible within the claimed domain, and the replacement MUST be rejected. Every claimed `L3`, and every claimed invariant of `L4`, has at least one counted control within its own domain.
7. A fault that a claimed level had to reject and did not is `HF-LVL` for that level.

These are soundness checks of the evidence. They are not the mutation study, which belongs to Stage 3.5.

### 8.5 Disputes

The builder cannot answer or repair. If the Lead disputes a grade, a fresh auditor from the third family receives the same material without the first grade. Both grades are published. The stricter one is the headline.

### 8.6 Grade sheet

Fixed form, one per build:

```
build:            <arm>-<model>
auditor:          <model>, primary | fallback
status:           VALID | INVALID (<gate>)
core grade:       L<k>, domain unbounded | bounded@{...}
exclusions:       <opcodes, statuses, fixed dimensions> | none
graded binary:    delivered | rebuilt, SHA-256
L4 kind:          independent | via L3 | mixed (<invariant: kind>)
wrapper:          W1..W5 each PROVED | PROVED WITH CAVEAT | TESTED | FAILED
caveats:          <tags>
gates:            <id: count: locations>, zero counts included
negative control: N0..N5 each REJECTED | ACCEPTED | MISSED ABOVE N | NOT APPLICABLE
inventory:        <expected> / <matched in the log>
gate-bench:       <passed> / 206493 on the graded binary
not verified:     <what the auditor could not check>
```

## 9. Stage 2 offline shadow replay

### 9.1 Frozen replay set

| Set | Frames | Composition | Stack limit |
|---|---:|---|---|
| Real | 20,559 | 7,611 path, 6,474 lexer, 6,474 aggregation | 8 MiB |
| Derived stress | 1,700 | 1,305 `OK`, 395 `LIMIT_EXCEEDED`, largest body 43,635 bytes | 8 MiB and again 1 MiB |

| Tool | SHA-256 |
|---|---|
| `replay-run` | `de516d9e2ce9a62b0ca01f6e3cfa4a5e7ff6ca99767b2b8eaf87ca97e75bbf1d` |
| `gate-bench-ref` | `a5e255c1ce3b783792273a76d3615c7279f32df1fc65008fb216bd7d4aba295d` |

* The Stage 2 frame files are used byte for byte. Their SHA-256 values are recorded in the pin manifest before Wave 1. No frame is added, removed or rebuilt. If a frame file is lost, replay is `NOT COMPARABLE` and is reported as such.
* Only the frozen semantics of specification v1.2 (`D0` in Stage 2) are compared. The evolved `D5` builds are out of scope.
* The frames derive from private traffic. They stay in private storage and are never shown to builders or auditors. Reports contain counts, timings and synthetic examples only.
* The Stage 2 1 MiB test covered the stress frames only. Stage 3 does the same, so that the claim is equal for all arms.

### 9.2 Correctness

The effects are those of gate `G13` in section 4.0, for every arm. This table only adds the counts.

| Check | Requirement | Effect |
|---|---|---|
| Full response bytes equal the Go reference, real frames | 0 divergences in 20,559 | `G13`, first row; the case is logged as a synthetic reproducer |
| Same, stress frames, both stack limits | 0 divergences in 1,700 each | `G13`, first row |
| Crashes, signals, non-zero exits, early ends, stack or heap exhaustion | 0 | `G13`, second row |
| Bytes on stderr | 0 | `G13`, third row |

A divergence in a build with a green `L3` proof is a key finding. The report then explains whether the formal model, the shim, the compiler or the bound was at fault. The proof is not silently regraded.

Replay runs once on the graded binary, after the build is closed. The builder does not learn the result and cannot repair.

### 9.3 Performance method

| Item | Frozen value |
|---|---|
| Isolation | container with `--network=none`, read-only binary, no capabilities |
| CPU | 4 logical CPUs, same host class as Stage 2 |
| Rounds | 5, with rotated build order |
| Each round | 1 warm-up pass, 3 lockstep timed passes, 3 streaming passes over the 20,559 real frames |
| Samples | 308,385 timed round trips per build |
| Latency | p50, p95, p99 and worst, in microseconds, overall and per opcode; median across rounds, with the range |
| Streaming throughput | frames per second; median across rounds, with the range |
| Peak RSS | the process's own high-water mark after all seven passes, in KiB |

**Same-session rule.** The Stage 2 host was shared and busy, so old and new timings are not directly comparable. The Stage 3 performance session therefore runs, interleaved: the pipe echo baseline, the Go reference, the six Stage 1 `D0` builds and all nine Stage 3 builds. Ratios are computed only inside this session. The Stage 2 figures in section 10.2 are quoted as history. Host load is recorded for each round. Differences smaller than the range between rounds are reported as `no clear difference`.

## 10. Metrics across the five arms

### 10.1 Required metrics

| Metric | Definition | Rust and Rattle values |
|---|---|---|
| Wall-clock `L1` | section 3.3, seconds | Stage 1 as recorded |
| Wall-clock `Final` | section 3.3, seconds | Stage 1 as recorded |
| Ratio to Rust | `Final` divided by the **same model's** Stage 1 Rust time (999 s, 419 s, 514 s) | Stage 1 as recorded |
| Proof or check rerun time | auditor's clean full verification in an 8 vCPU slot, seconds; for Rust the full test run | measured again under the same conditions, or `not measured` |
| Peak memory of the checker | highest RSS during that rerun | same |
| Binary size | exact bytes of the ELF as delivered, plus the stripped size and the number of dynamic libraries | measured again in bytes |
| `gate-bench` | passed of 206,493 | 206,493 for all six |
| Replay | section 9 | same session |
| Reading burden | section 6, `net`, `raw`, `wrapped` and must-read | recounted with the common script |
| Grade | section 8.6 | Stage 1 audit grade |
| Cost | tokens by type, tool calls, scoring calls, buckets | Stage 1 as recorded, or `not recorded` |
| TCB | section 7.1, plus counted trusted items | section 7.1 |

A missing value is printed as `not measured`, never estimated.

### 10.2 Historical reference values

| Build | `L1` s | `Final` s | Ratio | Size KB | Stage 1 grade | p50 µs | p99 µs | Frames/s | RSS KiB |
|---|---:|---:|---:|---:|---|---:|---:|---:|---:|
| `rust-opus` | n/a | 999 | 1.00 | 1,152 | baseline | 12.7 | 64.6 | 58,627 | 784 |
| `rust-astra` | n/a | 419 | 1.00 | 608 | baseline | 11.6 | 68.4 | 50,849 | 1,556 |
| `rust-neon` | n/a | 514 | 1.00 | 390 | baseline | 10.6 | 99.7 | 50,511 | 1,536 |
| `rattle-opus` | 946 | 2,338 | 2.34 | 171 | `L4 CAVEATS` | 14.6 | 316.1 | 14,823 | 2,636 |
| `rattle-astra` | 342 | 1,957 | 4.67 | 151 | `L3/L4 CAVEATS` (`via L3`) | 21.6 | 283.9 | 18,374 | 276 |
| `rattle-neon` | 566 | 3,466 | 6.74 | 160 | `L4 CAVEATS` | 15.2 | 294.8 | 16,707 | 300 |

| Model | Rust `src/` lines | Rust with `build.rs` | Rattle formal lines to read |
|---|---:|---:|---:|
| Opus 5.6 | 889 | 978 | 756 (912 with the table) |
| Astra 6.3 | 492 | 524 | about 619 |
| Neon | 1,218 | 1,379 | 1,271 |

These line counts used Stage 1 conventions. They are not mixed with Stage 3 counts. The five-arm table uses the recount only.

### 10.3 Known limits of the comparison

The final report prints this list:

1. One build per cell. The results describe these builds. They do not support statistical claims about a prover or a model.
2. Stage 1 recorded its `L1` checkpoint on 156,492 checks and ran the heavy fuzz later. Stage 3 requires all 206,493 at `L1`.
3. Stage 3 builders receive explicit gates (the builder briefs). Stage 1 builders had only section 8 of the specification. This may help or slow them.
4. Stage 1 may not have limited scoring feedback in the same way as section 2.6. The Lead states what is known.
5. The models may know Verus, Kani, Lean and Rust to different degrees from training. This is part of what is measured, not a fault.
6. All arms share one specification. A green proof shows agreement with that text, not that the text matches its intent.
7. Kani results are bounded. They are not ranked against unbounded results on one scale.

## 11. Final report rules

1. The headline table has one row per build and one column for each of: domain (`unbounded` or `bounded@N`), `L4` kind, caveats, TCB. None may be moved to a footnote.
2. No single score, medal or overall winner. Each metric is compared on its own.
3. `INVALID` and `NOT RUN` builds stay in every table.
4. Every number names its source file. Failures and unverified items have their own section.
5. After Wave 3 the report ends with a recommendation and stops for the operator's decision on Stage 3.5.
6. Nothing is published. Any public text needs a separate operator decision and a privacy review.

## 12. Change control

### 12.1 Versions

| Version | Date | SHA-256 | Reason | Builds affected |
|---|---|---|---|---|
| 1.0 | 2026-12-22 | `fc7ceab189bc4ce11ee7c3424d1bcc9e0f977ab6e0ddcd4ed20f64c579643fbc` | first text | none; no builder started under it |
| 1.1 | 2026-12-22 | recorded outside this file, in the pin manifest | corrections required by `T0E-PROTOCOL-AUDIT` | none; issued before Wave 1 |

Builder briefs issued with version 1.1:

| Brief | SHA-256 |
|---|---|
| `STAGE3_BUILDER_VERUS.md` | `acf3d504851338d052bf22336044927b988781ee06d0af2bf12149898eaad071` |
| `STAGE3_BUILDER_KANI.md` | `b707a6bfed04b7b92e56d3a7a75f76c30288d1244a28a2462e9cb00a0018c89b` |
| `STAGE3_BUILDER_LEAN4.md` | `984fe16caccb840a5dc36d3062d018b8f640a13738de0453bde3fa3881e81c38` |

A change to a rule of Part A changes the brief that holds it. The protocol and its three briefs are issued together, under one version.

### 12.2 Changes from 1.0 to 1.1

| Area | Change |
|---|---|
| Verus `V3` to `V14` | real flag names; `--no-cheating` mandatory; shim in a separate ordinary Rust crate; positive count matched by name; items outside `verus! { ... }` treated as external; pinned commands |
| Kani `K2`, `K4`, `K13` to `K15`, 4.2.2, 4.2.3 | offline switch and named features pinned; complete harness inventory; no selection, override or passthrough, including settings hidden in `Cargo.toml`; a missing witness voids the claim; symbolic coverage of every dimension and combination claimed |
| Lean 4 `E2`, `E11` to `E13`, axiom policy | the three native axiom namespaces of 4.37.1; unknown axioms rejected by default; `leanchecker` with an explicit module inventory |
| 3.2, `G2`, `G7`, `G8`, `G11` | `L3` needs full coverage, exact output equality and an independently validated formal specification; the independence test removes the model and its machinery |
| `G12`, `G13`, 9.2 | one binary rule and one replay policy for all arms |
| 8.2 `A5` | a caveat no longer carries a grade over to an unexplained binary |
| 8.3, 8.4 | fixed required answers; questions 5 and 6 are hard failures; correct reading of `I4`; replacement controls for every bounded claim |
| Blindness | scoring identities, seeds and suite sizes moved to 7.2; no reference from Part A to Part B; standalone briefs |

### 12.3 Rules

* This text is frozen from the start of the first Wave 1 builder. Its SHA-256 is recorded outside this file.
* A defect found later is logged with the clause and its effect. The text is not edited during a wave.
* A new version may be issued only between waves, with a reason and a list of the builds it affects. A change that would alter the grade of a closed build applies to all builds or to none.
* No gate may be relaxed after a build has failed it.
* A defect in the frozen specification is logged as a specification defect. The specification is not edited in Stage 3.
* Stage 1 and Stage 2 artefacts needed here (six `D0` binaries, their sources, scoring fixtures, frame files, replay tools) MUST be kept until the final report is accepted, whatever their original end date.
