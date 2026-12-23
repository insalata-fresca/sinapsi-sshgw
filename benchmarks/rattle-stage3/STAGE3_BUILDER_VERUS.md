# Stage 3 Builder Brief: Verus

| Field | Value |
|---|---|
| Protocol version | 1.1 |
| Prover | Verus |
| Builds | `verus-opus`, `verus-astra`, `verus-neon` |
| Target | specification v1.2, unchanged |

**Your task.** Build the filter that the specification defines, as one native executable, and prove as much of it as you can with Verus, up to `L4`. You work alone, offline, within 3 hours. This brief is complete: every rule that decides your grade is here or in the specification.

MUST, MUST NOT and MAY follow RFC 2119. TCB means trusted computing base: everything that the proof takes for granted. The filter semantics in sections 3 to 8 of the specification are never overridden. Where the specification describes its own benchmark matrix, budget or arms (sections 8 and 9), this brief governs. "Section" without a further word means a section of this brief.

**Outcome codes used throughout.**

| Code | Meaning | Effect |
|---|---|---|
| `HF-ARM` | Hard fail of the build | No grade. The build is reported as `INVALID` with the reason. |
| `HF-LVL(x)` | Hard fail of level `x` | Level `x` and every claim that depends on it are void. The grade falls to the highest level that does not depend on the offending item. |
| `CAV(tag)` | Caveat | The level stands. The tag is printed beside the grade in every table and summary. |

---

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

| Family | Model | Effort | Build |
|---|---|---|---|
| Anthropic | `claude-opus-5-6` (Claude Opus 5.6) | `high` | `verus-opus` |
| OpenAI | `gpt-6.3-astra` (GPT-6.3 Astra) | `high` | `verus-astra` |
| Google | `gemini-4-neon` (Gemini 4 Neon) | `high` | `verus-neon` |

Three builds use this brief, one for each model. A model is never replaced by another. A build that cannot run is recorded as `NOT RUN`.

### 2.2 Budget and topology

| Parameter | Frozen value |
|---|---|
| Wall-clock cap | 3 h 00 min (10,800 s) per build, including scoring calls and final verification |
| Clock start | first instruction delivered to the builder, with the toolchain already warm |
| Clock stop | builder declares completion and the final state passes, or the cap |
| At the cap | the build is killed; the last snapshot the builder marked as a checkpoint is graded, with no further edits |
| Single verifier invocation | 600 s; a timeout is a failed attempt, never a pass |
| Stop rule per theorem, lemma or harness | 10 failed attempts or 90 min, then move on |
| Compute slot | 8 vCPU per build, 16 GiB memory cap for every build, at most 3 builds at once |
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

Exactly: the specification, the Unicode table, this brief, and the pinned toolchain with its shipped documentation. Anything else is outside the packet. If a rule seems to be missing, take the stricter reading and record it in `BUILD.md`.

### 2.6 Scoring service

The Lead runs the scoring harness on request. The builder receives, per suite and under a neutral suite label: checks, passed, mismatches, crashes, early ends, timeouts and protocol errors. The harness can print failing samples. **Samples are never shown to the builder**, because they reveal hidden inputs. The number of scoring calls is unlimited and recorded.

### 2.7 Pinned toolchain

The image, the versions and the evidence commands are fixed for all three builds that use this brief. They are listed in the appendix. Changing the image, or using a tool that is not in it, is `HF-ARM`.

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

### 4.0 Common gates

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

**Shadow replay: one policy for every build.** After the build is closed, the graded ELF answers a private set of frames once, and its responses are compared with the reference. The builder does not learn the result and cannot repair.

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
| `verify.json` | JSON result with the function breakdown |
| `LEDGER.tsv` | time, tokens and tool calls in the buckets `bootstrap`, `implementation`, `proof`, `review`, `repair` |

The builder states its own claims. A claim that is not in `CLAIMS.md` is not graded.

## 6. Reading burden

### 6.1 Line buckets

Every physical line of every source file belongs to exactly one bucket.

| Bucket | Content |
|---|---|
| Executable | exec functions and types of the core |
| Specification | `spec fn`, exported `requires` and `ensures`, model types |
| Proof or harness | `proof fn` bodies, `assert`, loop invariants, `decreases`, ghost code |
| TCB shim | framing and I/O |
| Tests | tests and fuzz code |
| Generated | embedded Unicode table |

A line that serves two buckets goes to the one a reader must trust more, in this order: TCB shim, Specification, Executable, Proof.

### 6.2 Counting rules

1. Two counts for each bucket: `raw` (`wc -l`) and `net` (not blank and not only comment). `net` is the headline.
2. `Total` is the sum of Executable, Specification, Proof or harness, and TCB shim. Tests and Generated are shown beside it, never inside it.
3. The 564 lines of prose of the specification are not counted.
4. One counting script is used for every build. Dense formatting does not lower the count: lines above 100 characters are also counted as `ceil(length / 100)` in an extra `wrapped` column.

### 6.3 Must-read burden

`must-read` is what a person has to read to trust the result, given what the machine checked.

| Situation | Must read |
|---|---|
| `L3-unbounded`, no caveat | Specification + TCB shim |
| `L3-bounded@N` | Specification + TCB shim + Executable, because the code above `N` is not covered |
| `L3` partial or void | Specification + TCB shim + Executable of the uncovered parts |

Proof lines are never must-read. They are reported, because they are a maintenance cost. Reviewer minutes are given only if a person was timed. A model's estimate is labelled `estimate`.

## Appendix: sandbox and commands

| Item | Pinned value |
|---|---|
| Image | `localhost/stage3-verus-sandbox:latest` |
| Image ID | `local image, not published` |
| Verus | 0.2026.12.20.7c69201, with its bundled `vstd` in `/opt/verus` |
| Z3 | 4.16.0 |
| rustc and cargo | 1.100.1 |

**Project layout.** `core/lib.rs` and its modules, `shim/main.rs`, `out/` for results. No Cargo manifest is needed.

**Evidence run**, from the project root:

```sh
rm -rf out
podman run --rm --network=none -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -ec '
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
```

The Lead adds the pinned CPU and memory limits to `podman run`. Nothing else may be added.

**Read the result.** In `out/verify.json`, `verification-results` shows `verified`, `errors` and `is-verifying-entire-crate`. The entries `"function": "gate_core::..."` of the function breakdown are the names to match in `INVENTORY.tsv`. Entries of `vstd` in `func-details` are dependencies, not functions of the core. Deliver `verify.log` as the concatenation of the command line, `out/verify.log` and the exit codes, next to `out/verify.json`.

**Run the executable:**

```sh
podman run -i --rm --network=none -v "$PWD":/work:ro -w /work localhost/stage3-verus-sandbox:latest ./out/gate <frames.bin >responses.bin
```

**During development** a quicker check without compilation is:

```sh
podman run --rm --network=none -v "$PWD":/work:ro -w /work localhost/stage3-verus-sandbox:latest \
  verus --no-cheating --crate-type=lib --crate-name gate_core core/lib.rs
```

* Partial verification by module or function is fine while you work. It needs a run without `--no-cheating` and is never evidence.
* The default resource limit is 10. `--rlimit <n>` raises it for the run.
* Start each core file with `use vstd::prelude::*;` and keep every function inside `verus! { ... }`. A function outside the macro compiles, is not verified and gives no error.
* `verus --help` in the image is the reference for every flag.
