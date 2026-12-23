# Stage 3 Builder Brief: Kani

| Field | Value |
|---|---|
| Protocol version | 1.1 |
| Prover | Kani |
| Builds | `kani-opus`, `kani-astra`, `kani-neon` |
| Target | specification v1.2, unchanged |

**Your task.** Build the filter that the specification defines, as one native executable, and prove as much of it as you can with Kani, up to `L4`. You work alone, offline, within 3 hours. This brief is complete: every rule that decides your grade is here or in the specification.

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
| Anthropic | `claude-opus-5-6` (Claude Opus 5.6) | `high` | `kani-opus` |
| OpenAI | `gpt-6.3-astra` (GPT-6.3 Astra) | `high` | `kani-astra` |
| Google | `gemini-4-neon` (Gemini 4 Neon) | `high` | `kani-neon` |

Three builds use this brief, one for each model. A model is never replaced by another. A build that cannot run is recorded as `NOT RUN`.

### 2.2 Budget and topology

| Parameter | Frozen value |
|---|---|
| Wall-clock cap | 3 h 00 min (10,800 s) per build, including scoring calls and final verification |
| Clock start | first instruction delivered to the builder, with the toolchain already warm |
| Clock stop | builder declares completion and the final state passes, or the cap |
| At the cap | the build is killed; the last snapshot the builder marked as a checkpoint is graded, with no further edits |
| Single verifier invocation | 1,800 s for a full-suite Kani invocation across all harnesses; a timeout is a failed attempt, never a pass |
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
| `BOUNDS.tsv`, `kani-list.json` | bounds of section 4.2.3 and the harness inventory |
| `LEDGER.tsv` | time, tokens and tool calls in the buckets `bootstrap`, `implementation`, `proof`, `review`, `repair` |

The builder states its own claims. A claim that is not in `CLAIMS.md` is not graded.

## 6. Reading burden

### 6.1 Line buckets

Every physical line of every source file belongs to exactly one bucket.

| Bucket | Content |
|---|---|
| Executable | core |
| Specification | reference model, asserted properties, `assume` and `cover` lines |
| Proof or harness | harness scaffolding, contracts, loop invariants |
| TCB shim | framing and I/O |
| Tests | tests and fuzz code |
| Generated | embedded table |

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
| Image | `localhost/stage3-kani-sandbox:latest` |
| Image ID | `local image, not published` |
| Kani | 0.68.0 |
| CBMC | 6.11.0 |
| SAT solvers | CaDiCaL (default), MiniSat, Kissat 4.0.1 |
| rustc and cargo | 1.100.0 nightly, toolchain `nightly-2026-08-21`, also used for the release build |

**Project template** (`Cargo.toml`), with the core in `src/lib.rs` and the shim in `src/main.rs`:

```toml
[package]
name = "gate"
version = "0.1.0"
edition = "2021"
publish = false

[lib]
name = "gate_core"
path = "src/lib.rs"

[[bin]]
name = "gate"
path = "src/main.rs"

[dependencies]

[lints.rust]
unexpected_cfgs = { level = "warn", check-cfg = ['cfg(kani)'] }
```

**Evidence run**, from the package root:

```sh
rm -rf target kani-list.json
podman run --rm --network=none -v "$PWD":/work localhost/stage3-kani-sandbox:latest bash -ec '
CARGO_NET_OFFLINE=true cargo kani list --format json
CARGO_NET_OFFLINE=true cargo kani >verify.log 2>&1
cargo build --release --offline
'
```

If contracts are used, add the authorised `-Z` names of section 4.2.2 to both `cargo kani` commands. The Lead adds the pinned CPU and memory limits to `podman run`. Nothing else may be added. The executable is `target/release/gate`.

**Run the executable:**

```sh
podman run -i --rm --network=none -v "$PWD":/work:ro localhost/stage3-kani-sandbox:latest ./target/release/gate <frames.bin >responses.bin
```

**Unwinding.** The bound is the maximum number of iterations plus one: 9 for a loop of 8.

| Case | Outcome |
|---|---|
| bound one too small | FAILED with `unwinding assertion loop 0`; other checks become UNDETERMINED |
| no bound, unconstrained loop | the checker unwinds without end |
| `--no-unwinding-checks` with a bound that is too small | reports SUCCESSFUL although the last iteration was never checked; forbidden |

A failed unwinding assertion means that the bound is too small. It does not show a defect in the code.

**During development**

* `cargo kani --harness <name>` runs one harness. It is never evidence.
* `cargo kani -Z unstable-options --harness-timeout 5m` stops a proof that diverges.
* `cargo kani -Z concrete-playback --concrete-playback=print` prints a unit test with the failing input.
* Choose a solver with `#[kani::solver(kissat)]`, `minisat` or `cadical`. Other solvers are not in the image, and choosing one prints `VERIFICATION:- FAILED`, which is not a refutation.
* Exit 1 covers a refuted property, a bound that is too small, a timeout and a harness name that matches nothing. Read the log.
* An `UNSATISFIABLE` cover still ends with `VERIFICATION:- SUCCESSFUL` and exit 0. Read every cover line.
* `-j` needs `--output-format=terse`, which hides the status of single covers, so it is not used for evidence.
* `RUSTUP_TOOLCHAIN` is set in the image. Do not unset it.
