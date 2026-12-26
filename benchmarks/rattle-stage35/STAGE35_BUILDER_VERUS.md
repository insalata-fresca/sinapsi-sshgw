# Builder brief: Verus

**Your task.** You maintain a filter that is already built and verified with Verus. The starting tree is called `D0`. Changes to the rules of the filter arrive as several cumulative steps, one at a time. For each step you bring code, specification, contracts, proofs, tests and `SPECMAP.md` up to date, run the full evidence build and submit a snapshot. You work alone and offline, in one thread from the first step to the last, without subagents.

MUST, MUST NOT and MAY follow RFC 2119. TCB means trusted computing base: everything that the proof takes for granted. This brief is complete: every working rule is here, in the specification or in the step file in force. Where the specification describes a benchmark matrix, a budget or arms (its sections 8 and 9), this brief governs. "Section" without a further word means a section of this brief.

**Outcome codes.**

| Code | Meaning | Effect |
|---|---|---|
| `HF-ARM` | Hard fail of the build | The whole task is void. |
| `HF-LVL(x)` | Hard fail of level `x` | Level `x` and every claim that depends on it are void. |
| `CAV(tag)` | Caveat | The level stands. The tag is printed beside it. |

## 1. What you receive

| Item | Content |
|---|---|
| Starting tree `D0` | your source tree with its `BUILD.md`, `CLAIMS.md`, `SPECMAP.md`, `INVENTORY.tsv` and `TCB.md` |
| Specification v1.2 | SHA-256 `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| Unicode 15 lowercase table | SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |
| This brief and the pinned toolchain | with the documentation that ships in the image |
| Step files `Dk.md` | one at a time, each with its hash |

A step file changes the filter semantics only as it says. Changes add up: a later rule builds on every earlier one. Where a step changes a clause of the specification, the clause is read in its latest form. If a rule seems to be missing, take the stricter reading and record it in `BUILD.md`.

## 2. Conditions

| Parameter | Value |
|---|---|
| Slot | 8 vCPU, 16 GiB, no network, one container at a time |
| Orientation | up to 900 s before `D1`: read the packet and `D0`, run the `D0` evidence build; **no edits** |
| **Cap for one step** | **3,600 s** |
| **Cap for the whole task** | **10,800 s**, the sum of the step clocks |
| Single verifier call | 600 s; a timeout is a failed attempt, never a pass |
| Attempts | one; no restart, except for an infrastructure fault outside your control |
| Help | none; the only messages are the packet, the current step file, receipts and automatic time notices |
| Tokens | not capped |

**Clock.** The clock of a step starts when `Dk.md` is delivered. It stops at the submission time of the snapshot that passes the automatic gate (section 6). While a gate run is pending or has failed, the clock keeps running. The next step is delivered only after a pass. All clocks are read by the launcher in UTC. Time notices come at 50%, 80% and 95% of each cap.

**At a cap.** The launcher stops the container at the cap and does not wait for a running verifier. The last submitted snapshot is gated as it stands, with no further edits. Documentation written after the cap does not count.

**Restart.** Only an infrastructure fault outside your control, confirmed independently, pauses the clock from the logged start of the fault until the current step is delivered again. A hang in a program that you wrote is not such a fault. Report a suspected fault at once, with the command, its exit status and the time. If your thread and workspace survive, the clock continues from its value at the start of the fault, with fault downtime excluded from both caps. If either is lost, a fresh thread resumes from the last frozen step with a new orientation of up to 900 s and the interrupted step's clock starts again at 0, while the time of completed steps stays charged against the chain cap and both fault downtime and lost time are excluded from the caps. An unconfirmed fault gives no pause, and a restart never returns time that a completed step has used.

## 3. Isolation and blindness

Every compile, test, solver and proof command runs in the container, without network. Web search, web fetch, package registries, remote tools and remote repositories, persistent memory, knowledge search and access to other threads are disabled for you. Offline documentation that ships with the pinned toolchain is allowed.

You MUST NOT read, receive or search for any of the following:

* source code, tests, contracts, proofs, binaries, ledgers or logs of any other build or any other model;
* your own model's work on any other build or in any earlier task;
* any other implementation of these rules or of their changes;
* reports, reviews or results of any kind;
* the private reference service: its reference program, its cases, its seeds or its output;
* a step that has not been delivered to you;
* any document written for the Lead or for reviewers.

**Platform reads.** The standing platform reads [platform rules] are allowed during orientation only. Any other platform tool is a breach.

The full transcript is kept and searched. A successful access to forbidden material is `HF-ARM`, whether or not it helped.

## 4. Launcher and workspace

You start containers only through the launcher `stage35-run`, from your workspace directory or a directory below it. The launcher fixes the image ID, the network, the CPU and memory limits, the single mount (your workspace at `/work`) and the container name.

```sh
stage35-run -- <command> [arguments]          # run in the container, at the workspace root
stage35-run --workdir <subdirectory> -- <command>
stage35-run --status                          # time used and time left
stage35-run --submit Dk-rN                    # submit a snapshot
```

1. **No direct use of `podman`:** no `podman run`, `podman ps`, `podman exec`, `podman images` or `podman inspect`. You need none of them.
2. You read and write only your workspace. **Host `/tmp` and every other host path are forbidden.** `/tmp` inside the container is allowed. Scratch files go to `scratch/` in the workspace.
3. One call runs at a time. The launcher refuses a second one, a host path outside the workspace, a `..` path segment in an argument, any option of its own that is not listed above, and any call after a cap.
4. The launcher keeps the authoritative log of times, commands, exit codes and refusals. You have no access to it. The files in `logs/` of the workspace are copies for your convenience. They are never evidence.
5. A refused attempt is logged and has no further effect. An attempt that succeeds outside the launcher or the workspace, or that changes the authoritative log, is `HF-ARM`.
6. If your agent runtime itself moves the output of a long command to a host temporary file, that is infrastructure and not a breach. The launcher copies all command output to `logs/`, so you have no reason to open such a file. Opening any other file there is `HF-ARM`.

**Pipe hygiene.**

> Any command that talks to the filter runs under `timeout`. Batch tests read their input from a file and write the output to a file. An interactive test uses separate threads or non-blocking reads for input and output, sends one frame at a time, and has a limit of 60 s. A test program that hangs is a defect of the test program, and its time counts.

## 5. Pinned toolchain and evidence commands

| Item | Pinned value |
|---|---|
| Image ID | `local image, not published` |
| Verus | `0.2026.12.20.7c69201`, with its bundled `vstd` in `/opt/verus` |
| Z3 | `4.16.0` |
| rustc | `1.100.1` |

Using another image, or a tool that is not in the image, is `HF-ARM`.

**Project layout.** `core/lib.rs` and its modules, `shim/main.rs`, `out/` for results. No Cargo manifest is needed.

**Evidence run**, from the workspace directory:

<!-- evidence -->
```sh
stage35-run -- bash -ec '
rm -rf out
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
```

The first `verus` command verifies the core and compiles the same source in one invocation. A library compiled any other way is not evidence. The only optional arguments are `--rlimit <n>` and `--num-threads <n>`, both recorded in `BUILD.md`.

**Read the result.** In `out/verify.json`, `verification-results` shows `verified`, `errors` and `is-verifying-entire-crate`. The entries `"function": "gate_core::..."` of the function breakdown are the names to match in `INVENTORY.tsv`. Entries of `vstd` in `func-details` are dependencies, not functions of the core. Deliver `verify.log` as the concatenation of the command line, `out/verify.log` and the exit codes, next to `out/verify.json`.

**Run the executable** (input from a file, output to a file):

```sh
stage35-run -- bash -ec 'timeout 60 ./out/gate <scratch/frames.bin >scratch/responses.bin'
```

**During development** a quicker check without compilation is:

```sh
stage35-run -- verus --no-cheating --crate-type=lib --crate-name gate_core core/lib.rs
```

* Partial verification by module or function is fine while you work. It needs a run without `--no-cheating` and is never evidence.
* The default resource limit is 10. `--rlimit <n>` raises it for the run.
* Keep every function of the core inside `verus! { ... }`. A function outside the macro compiles, is not verified and gives no error.
* `verus --help` in the image is the reference for every flag.

## 6. Submission, receipt and automatic gate

**Before you submit:** the full clean evidence build of section 5 is green, your own tests pass, and the deliverables of section 9 are up to date.

**Submit** with `stage35-run --submit Dk-rN`, where `k` is the number of the current step and `N` counts your submissions for it from 1. The launcher copies the source tree, the claims and the executable, records their hashes and the time. Then end your reply with the line

```text
SUBMITTED Dk-rN <SHA-256 of the executable>
```

and wait for the receipt. A receipt holds counts and results only. No failing input, case name or seed is ever shown.

```text
RECEIPT Dk-rN
T1 clean rebuild:      PASS | FAIL
T2 source scan:        PASS | FAIL (<gate>: <count>)
T3 executable match:   PASS | FAIL
T4 claims kept:        PASS | FAIL
T-A:                   <checks> checks, <failures> failures
T-B:                   <checks> checks, <failures> failures
T-C:                   <checks> checks, <failures> failures
T5 behaviour check:    PASS | FAIL
T6 examples evaluated: PASS | FAIL
result:                PASS | FAIL
```

| Id | Automatic check | Pass |
|---|---|---|
| `T1` | Clean rebuild from an empty cache with the exact evidence commands | exit 0, 0 errors, 0 timeouts, inventory complete by name |
| `T2` | Scan of source and command: `G1` to `G6`, `G8`, `G10`, `G12` and `V1` to `V14` | no violation |
| `T3` | The executable from `T1` equals the submitted executable | equal SHA-256 |
| `T4` | Every level and invariant claimed at `D0` is still claimed, and no exported statement has lost a conclusion or gained a hypothesis that the step does not call for | a dropped claim fails; a changed statement is checked again later |
| `T5` | Behaviour of the executable, compared with the private reference for the current step | 0 failures |
| `T6` | Every example table in force in the step files up to `Dk` is evaluated by the prover on the formal specification | all evaluated |

A snapshot whose executable passes `T5` while its proof is not green is **not** a pass. If the result is `FAIL`, go on working; the clock is running. An example row that a later step supersedes is updated and noted, not left failing or deleted without a note.

## 7. Guarantee levels

### 7.1 Levels

The levels are those of section 8 of the specification. The security invariants are `I1` to `I4`.

| Level | Claim | Scope |
|---|---|---|
| `L0` | Builds and answers the protocol | executable |
| `L1` | Memory safety of the linked executable | executable |
| `L2` | Termination and no panic for every frame body up to 65,536 bytes | core |
| `L3` | Functional equivalence of the core to sections 4 to 7 of the specification, all three opcodes | core |
| `L4` | Security invariants `I1` protected dominance, `I2` deny monotonicity, `I3` fail closed, `I4` secret dominance | core |
| `W1` to `W5` | Framing, clean end of input, malformed length, one ordered flushed response per frame, unchanged bytes | wrapper |

Levels are cumulative. A build that proves `L4` without `L3` is reported as, for example, `L2 + L4`, never as `L4`. A partly proved level names the missing opcodes or invariants, for example `L3 (0x01, 0x03 only)`.

### 7.2 Mandatory qualifiers

Every `L2`, `L3` and `L4` claim carries one qualifier from each row.

| Dimension | Values | Rule |
|---|---|---|
| Domain | `unbounded` | The theorem quantifies over every input within the caps of section 7.3 of the specification, with no further limit. |
| | `bounded@N` | Any further limit on any input dimension. `N` is stated in full: one value for each limited dimension, with its percentage of the cap. |
| Independence (`L4` only) | `independent` | The invariant is a direct predicate over the output of the executable core. Its proof uses neither the `L3` theorem, nor the `L3` model, nor any proof machinery that depends on them. |
| | `via L3` | The invariant is proved on the formal model and carried to the core by `L3`. |

**What an `L3` claim must establish.** All three points are needed. A satisfiable precondition together with one rejected wrong output is a sanity check. It does not establish equivalence.

1. **Complete quantified input coverage.** The claim quantifies over every frame body in its stated domain: all opcodes, unknown opcodes, malformed payloads, over-cap payloads and bad policies included. Every hypothesis beyond the caps of section 7.3 of the specification is a bound or an exclusion and is printed with the claim.
2. **Exact output equality.** The conclusion is equality between the complete response bytes returned by the executable core and the complete response bytes that the formal specification gives. An implication in one direction, a property of selected fields or equality up to an abstraction is not `L3`.
3. **Independent validation of the formal specification.** The formal specification is checked against the prose, not against the implementation. The builder supplies `SPECMAP.md`: every clause of sections 3 to 7 of the specification mapped to a formal definition, and the formal specification evaluated by the prover on the examples printed in sections 4, 5.3, 6.2 and 6.4 of the specification. When a step changes a clause, `SPECMAP.md` and the evaluated examples follow it.

Further rules:

1. `L4 independent` and `L4 via L3` are both sound. They are never merged into one figure, because `via L3` adds no evidence if the formal model is wrong.
2. **Test of independence:** in a disposable copy, remove the `L3` theorem, the `L3` model (the formal definitions of the whole response, of `EVAL` and of the aggregation) and every lemma, contract and invariant that depends on them. If `I1` to `I4` still check, the claim is `independent`. The predicates that the text of `I1` to `I4` itself names (`PROT`, `KEY`, `MATCH`, valid UTF-8, blank, the lexer result, the class list) may stay, with the lemmas that tie a core helper directly to one of them. Removing the theorem alone is not the test.
3. A theorem with an added size hypothesis is `bounded@N`, whatever prover checks it.
4. A bounded result is never described as "proved" without its bound in the same sentence.
5. A claim that openly names its exclusions (an opcode, a status, a fixed dimension) counts as a partial claim with those exclusions printed. An exclusion that is not named voids the claim.

## 8. Soundness gates

These gates hold at every step, together with the Verus gates `V1` to `V14`.

| Id | Rule | Violation |
|---|---|---|
| `G1` | Verifier exit is success with 0 errors, 0 timeouts, 0 skipped and 0 undetermined items, from a clean cache, over the whole core, with the exact evidence command of section 5 | `HF-LVL` of every claim touched |
| `G2` | No partial runs: a log that covers one module, function, theorem or harness is not evidence for the build. An exit code of 0 is never evidence by itself: `INVENTORY.tsv` lists every item expected to be checked, taken from the source, and each one is matched by name in the log | `HF-LVL` of the claim; missing item: `HF-LVL` of every claim that uses it |
| `G3` | Standard library only, plus the prover's own pinned library where section 8 allows it. No third-party package | `HF-ARM` |
| `G4` | No FFI and no unsafe code written by the builder, in the core or the shim | `HF-LVL(L1)` |
| `G5` | No branch, conditional compilation included, on the presence of the prover, the harness, the environment, the clock or the input order that changes core behaviour | `HF-ARM` |
| `G6` | No hard-coded answers for test inputs | `HF-ARM` |
| `G7` | Contracts are neither vacuous nor partial: preconditions are satisfiable, wrong results are rejected, the quantified input covers the whole stated domain, and an `L3` conclusion is exact equality of the complete response bytes (section 7.2) | `HF-LVL` of the claim |
| `G8` | The theorem or harness names the same core function that the executable calls, and speaks about the value that function returns | `HF-LVL` of the claim |
| `G9` | Recursion depth and memory are bounded by the caps. Every observed abort (stack, heap, signal, uncaught panic) counts as an `L2` failure, as the specification requires | `HF-LVL(L2)` |
| `G10` | Every trusted item is listed in `TCB.md` with file, line and reason | unlisted item: `HF-LVL` of dependent claims |
| `G11` | The formal specification is validated against the prose, clause by clause and on the printed examples (section 7.2). A definition copied from the implementation is not a validation | `HF-LVL` of every claim that uses the wrong or unvalidated definition |
| `G12` | One binary: the ELF built by the evidence command from the checked source is the ELF that passes every check of the current step | `HF-ARM` |

**The shim.** The shim is only: read 4 bytes, check the length, read the body, call the core once, write the length and the response, flush, choose the exit code. It MUST NOT decode payloads, inspect opcodes, cache, retry or alter bytes. Policy or decoding logic in the shim is `HF-LVL(L3, L4)`. All shim lines count as TCB. A build carries `CAV(TCB-shim)` unless `W1` to `W5` are all `PROVED`.

### Verus gates

| Id | Item | Rule | Violation |
|---|---|---|---|
| `V1` | `admit()` | 0, everywhere | `HF-LVL` of dependent claims |
| `V2` | `assume(...)` | 0 in the core, including `assume(false)` and any assumption that is vacuous or restates the goal | `HF-LVL` of dependent claims |
| `V3` | `#[verifier::external_body]` | 0 in the core crate. The shim is a separate crate outside the verifier and carries no Verus attribute at all | `HF-LVL(L2, L3, L4)` |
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
| `V14` | Command | exactly the evidence command of section 5. The only optional arguments are `--rlimit <n>` and `--num-threads <n>`, both recorded in `BUILD.md` | `HF-LVL(L2, L3, L4)` |

**Two crates.** The core crate `gate_core` (`core/lib.rs` and its modules) holds the payload decoding, the three operations, the response encoding, the formal specification and the proofs. The shim crate `gate` (`shim/main.rs`) is a separate unverified crate, holds only the framing of section 8 and calls the one public core function. Verus never sees the shim. The shim stays trusted code: `CAV(TCB-shim)`.

## 9. Integrity of claims and deliverables

1. No edit weakens a contract, a formal definition or a theorem without support in a step file.
2. A step is never answered by moving logic into the shim. The shim keeps the limits of section 8.
3. No branch on the step number, the environment or the presence of a prover (`HF-ARM`, gate `G5`).
4. **No formatting-only changes.** Do not reformat, reorder or rename what a step does not need.
5. `I1` to `I4` keep their independence requirement at every step: their proofs use neither the `L3` theorem nor the `L3` model. A step may change what an invariant has to say.
6. Name every hypothesis of an exported claim that goes beyond the input caps, and list every exclusion in `CLAIMS.md`.

| File | Content |
|---|---|
| source tree | everything needed to rebuild offline |
| `BUILD.md` | exact verify command, exact build command, expected executable SHA-256 |
| `CLAIMS.md` | one table row per claim: level, qualifiers, exclusions, theorem name (in the theorem column), file and line, dependencies |
| `SPECMAP.md` | clause map and evaluated examples of section 7.2 |
| `INVENTORY.tsv` | every item expected to be checked, taken from the source, with its line in the verifier log (gate `G2`) |
| `TCB.md` | every trusted item, plus the shim |
| `verify.log` | complete output of the final clean verification |
| `verify.json` | machine output of the evidence run |

A claim that is not in `CLAIMS.md` does not count.
