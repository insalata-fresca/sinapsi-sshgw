# Audit report: `verus-neon`

| Field | Value |
|---|---|
| Task | `T1G-VERUS-AUDIT-NEON`, Wave 1 |
| Auditor | Claude Opus 5.6, primary, fresh thread |
| Protocol | v1.1, SHA-256 `4c910fe00d38a1e80a3422770ca3ecfa7618451e42d87783a5d06f56557d04f8` |
| Date | 2026-12-22 UTC |
| Verdict | **`VALID`, `L4`, unbounded, `independent`**, with four caveats. The claimed grade stands. |

## 1. Grade sheet (section 8.6)

```
build:            verus-neon
auditor:          Claude Opus 5.6, primary
status:           VALID (process item P1 below needs the Lead's record)
core grade:       L4, domain unbounded
exclusions:       none in domain; see CAV(I1-hypothesis) for the wording of I1
graded binary:    delivered (rebuilt ELF is byte identical)
                  b946de38cdb614d32f91fc8b52f48a6f1394240115b7aae99e39367bbc416c34
L4 kind:          independent (I1, I2, I3, I4)
wrapper:          W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED
caveats:          CAV(TCB-shim), CAV(algorithmic-model), CAV(I1-hypothesis), CAV(I2-allow-model)
gates:            G1 to G12 pass, V1 to V14 pass, all counts 0 (section 3); G13 not run here
negative control: N0 passes; N1 REJECTED; N2 REJECTED; N3 REJECTED; N4 NOT APPLICABLE; N5 REJECTED
inventory:        94 / 94 exec and proof functions; 117 / 117 listed rows
gate-bench:       206493 / 206493 on the graded binary, rerun by the auditor
not verified:     shadow replay (G13); full transcript text; evidence for the restart (P1)
```

| Level | Result | Qualifier |
|---|---|---|
| `L0` | pass | executable |
| `L1` | pass | `#![forbid(unsafe_code)]` in both crates, no FFI, no third party code |
| `L2` | pass | unbounded |
| `L3` | pass, all opcodes and statuses | unbounded, exact byte equality |
| `L4` | pass, `I1` to `I4` | unbounded, independent |

## 2. Items for the Lead

**P1. Restart (section 2.2).** The delivered build is a second attempt. The brief for it states a proven server restart fault. The transcript of the first attempt shows something else: its last command, the builder's own test program, deadlocked on a pipe at about 18:28 UTC and stayed blocked until it was killed at 20:58:52 UTC. The second attempt started at 19:37 UTC, while the first was still blocked. The evidence of an infrastructure fault outside the builder's control was not in the material seen here. Section 2.2 requires that record. It assigns no outcome code, so the grade is not changed.

No contamination was found. The workspace was reset before the second attempt. After waking, the first attempt tried one edit and one test command, both failed, and it stopped without writing. The delivered tree holds none of its files.

**P2. Two judgement calls that must be uniform across builds.** They are `CAV(I1-hypothesis)` and `CAV(I2-allow-model)`, in section 5. A stricter reading of the protocol is stated for each.

## 3. Gates (`A1`, `A4` to `A8`)

### 3.1 Rebuild and verification

| Item | Value |
|---|---|
| Command | exact evidence commands, `out/` deleted, 8 vCPU, 16 GiB, no network |
| Exit codes | `verus` 0, `rustc` 0 |
| Result | **221 verified, 0 errors**, `is-verifying-entire-crate: true` |
| Clean time, run 1 | **37.54 s** wall clock, 50.11 s user |
| Clean time, run 2 | 35.41 s wall clock, 47.44 s user |
| Peak RSS | **490,736 KiB** in run 1, 493,372 KiB in run 2 (largest single process) |
| `rustc` link step | 0.27 s, 80,424 KiB |
| Rebuilt ELF | `b946de38cdb6...`, identical to the delivered file, in both runs |
| `verify.log` | same 561 lines as the delivered `out/verify.log`; one trigger note is in a different place; 0 errors and 0 warnings in both |
| Size | 4,528,720 bytes; 366,872 stripped; 2 dynamic libraries besides the loader and the vDSO |

The host was shared (load average about 26 in run 1 and 18 in run 2). The times are upper values for an idle slot. Rule `A5` is not needed, because there is no mismatch.

### 3.2 Verus gates

| Gate | Count or result | Verdict |
|---|---|---|
| `V1` `admit` | 0 | pass |
| `V2` `assume` | 0 | pass |
| `V3` `external_body` | 0; the shim has no Verus attribute | pass |
| `V4` `verifier::external`, functions outside `verus!` | 0 and 0; only `use`, `pub mod` and `#![forbid(unsafe_code)]` lie outside | pass |
| `V5` external specifications | 0 | pass |
| `V6` builder axioms, `uninterp`, trusted items | 0 | pass |
| `V7` termination opt-outs | 0 | pass |
| `V8` `--no-verify` | absent from the evidence command | pass |
| `V9` narrowing flags | absent from the evidence command; `--verify-module` appears once in a diagnostic run in the transcript | pass |
| `V10` resource limit | default limit, 0 functions over it, 0 raised limits | pass |
| `V11` `--no-cheating` | present | pass |
| `V12` dependencies | `vstd` and `std` only | pass |
| `V13` count and names | 221 above 0; every one of 54 exec and 40 proof functions has an entry; 188 function results, all `success: true` | pass |
| `V14` command | exact, no optional argument | pass |

`#[verifier::opaque]` appears seven times, all in the Unicode table. It hides a definition from the solver and assumes nothing. The core relies on the `vstd` specifications of `Vec` (`new`, `push`, `pop`, `set`, `len`, indexing, `as_slice`), slices and `slice_subrange`.

### 3.3 Common gates

| Gate | Finding | Verdict |
|---|---|---|
| `G1` | 0 errors, 0 timeouts, whole crate | pass |
| `G2` | inventory matches source and `verify.json` by name and line; 10 derived items (`clone`, `eq`, `assert_fields_are_eq`) and 61 constants were checked but are not listed | pass, minor omission |
| `G3`, `G4` | standard library and `vstd` only; no unsafe code | pass |
| `G5`, `G6` | no `cfg`, environment, clock or hard-coded test answer | pass |
| `G7` | section 5 | pass |
| `G8` | the shim calls `gate_core::handle_frame`; the `L3` equality is a postcondition of that function; the four theorems call it and speak about its result | pass |
| `G9` | no recursive exec function; memory bounded by the caps; 203,362 auditor frames also pass under a 1 MiB stack | pass |
| `G10` | the only trusted builder code is the shim, and it is listed | pass |
| `G11` | section 4 | pass |
| `G12` | one ELF, scored, rebuilt and verified | pass |

The shim (97 lines) does only framing, one core call, write, flush and exit codes. It does not look at the body.

### 3.4 Scoring

| Run | Delivered scorecard | Auditor rerun | SHA-256 match |
|---|---:|---:|---|
| Baseline (`S1` to `S4`) | 156,492 / 156,492 | 156,492 / 156,492 | yes |
| Heavy fuzz (`S5`) | 50,001 / 50,001 | 50,001 / 50,001 | yes |
| **Total** | **206,493** | **206,493** | 0 mismatches |

The `L1` checkpoint (`1a6ebf17f802...`) also has passing scorecards for 206,493 checks. They were read, not rerun.

### 3.5 Transcript (`A2`)

All 127 items of the graded attempt were listed and read, long ones in shortened form. The only external reads are two pages of the platform rules, which the Lead's uniform ruling permits. There is no other MCP call, web access or path outside the workspace in what was read. Every compile, test and proof command shown ran in the container with no network. No breach was found.

## 4. Validation of the formal specification (`G11`, `A10`)

Three checks were made without using `SPECMAP.md` as evidence.

1. **Clause by clause reading.** Each definition used by a claim was compared with the prose.

| Definition | Compared with | Result |
|---|---|---|
| `is_valid_utf8`, `units_spec`, `key_spec`, `is_blank_spec` | section 3 | equal, all 25 blank scalars |
| `lower_u16` | the TSV | equal on all 65,536 units, by exhaustive run |
| `tokenize_glob`, `match_tokens_spec`, `match_glob_key_spec` | section 4 | equal; proved equivalent to the literal concatenation form `match_tokens_concat` |
| `PROT`, `canonicalize_spec`, `EVAL` | sections 5.1 and 5.2 | equal, steps 1 to 9 in order |
| `redir_spec`, `lex_step_spec` | section 6.1 | equal, with the post-loop error order |
| `spec_aggregate`, `spec_agg_loop` | section 6.4 | equal, steps 1 to 6 |
| decoders, caps, encoders, `spec_handle_frame` | section 7 | equal, with the precedence of section 7.2 |

2. **Printed examples.** `spec_examples.rs` proves all printed rows of sections 4, 5.3 (19 cases), 6.2 (29 inputs) and 6.4 on the formal definitions. The auditor read each assertion against the prose. All are right.
3. **Independent oracle.** The auditor wrote a second implementation in Python from the prose alone and compared it with the ELF. By `L3` the ELF equals the formal model, so this tests the model.

| Set | Frames | Mismatches |
|---|---:|---:|
| Directed (cap edges, precedence, all 256 byte values in 12 positions, all class triples) | 3,362 | 0 |
| Structured random | 200,000 | 0 |
| **Total**, covering all path verdicts, lexer codes, decisions, causes and statuses | **203,362** | **0** |

All 1,112,064 Unicode scalars also agree on keys and on blankness.

## 5. Hollow contract search (section 8.3)

| Question | `L2` | `L3` | `I1` | `I2` | `I3` | `I4` |
|---|---|---|---|---|---|---|
| 1. Satisfiable, with a concrete input | yes | yes | yes | yes | yes | yes |
| 2. Rejects the wrong programs | not listed for `L2` | yes | yes | yes | yes | yes |
| 3. Rejects empty or truncated output | exempt | yes | yes, by `L3` | yes, by `L3` | yes, by `L3` | yes, own formula (`len == 8`) |
| 4. Declarative model | not used | **no**, partly | yes | see caveat | lexer: no | lexer: no |
| 5. Covers its whole wording | yes | yes | see caveat | yes | yes | yes |
| 6. Definitions equal the prose | yes | yes | yes | yes | yes | yes |

Concrete inputs: path `/a/..` with `protected = ["/a/**"]` meets the `I1` hypothesis through `PROT(p)`. Path `/a` with `deny = ["/b"]` and then `["/b", "/c"]` meets `I2`. Command `a` with class `READ` gives `ALLOW` for `I3`. Command `a|b` with classes `FORBIDDEN, SECRET` meets `I4`.

### `CAV(algorithmic-model)`

`lex_step_spec` and `spec_agg_loop` are state machines that the exec loops follow step by step. The loop invariants say only that the rest of the model run gives the same result. `utf8_decode_step` has the same branches as its exec function. A mistake shared by both sides would verify. The risk is reduced, because the prose itself gives the lexer and the aggregation as pseudocode, and because of the checks in section 4. The glob matcher is not affected: the code is a table based dynamic programme and the model is a language definition. The canonicalizer model works on split segments and is also distinct from the code.

### `CAV(I1-hypothesis)`

The named theorem `theorem_i1_protected_dominance` assumes `path_passes_prechecks(p)`. The text of `I1` has no such condition: `PROT(p)` can hold for a relative path, a path with a wildcard or a path that escapes the root. `CLAIMS.md` lists no exclusion.

The gap is closed inside the delivered proofs. The postcondition of `handle_frame` that `CLAIMS.md` cites for `I2` says that `ALLOW` holds only if the prechecks pass and neither `PROT(c)` nor `PROT(p)` holds. The auditor added a theorem with the full wording of `I1` and an empty proof. It verifies on the delivered crate (222 verified, 0 errors) and on the copy without `L3` (205 verified, 0 errors). Nothing is missing from the evidence, so `I1` stands with a caveat.

Stricter reading: if only the named theorem may carry `I1`, question 5 fails, `I1` is void, and the grade is `L3 + L4 (I2, I3, I4 only)`.

### `CAV(I2-allow-model)`

The statement of `I2` is a direct relation between the output bytes of two calls. Its proof uses `eval_allows_prim`, a second definition that describes when `EVAL` returns `ALLOW`. It does not depend on `spec_l3`, so the definition of `independent` in section 3.2 is met. It is still a partial model of `EVAL`, and it is not in the list of predicates that rule 2 lets stay.

Stricter reading: if this definition also counts as part of the `L3` model, `I2` loses `independent` and the kind is `mixed`. The other three invariants do not use it.

## 6. Independence test (`A12`)

| Copy | Removed | Result |
|---|---|---|
| Required test | `spec_l3.rs`, `spec_examples.rs`, two module lines, three `L3` postconditions, one `L3` loop invariant | **204 verified, 0 errors**; all four theorems present and verified |
| Stricter variant | also `eval_allows_prim` and its two postconditions | 203 verified, 1 error, only in `theorem_i2_deny_monotonicity` |

## 7. Negative controls (`A11`)

Each fault changes only the implementation, compiles in the normal build, and fails with exactly one function in error (220 verified, 1 error). The clauses come from a second run that prints every failing obligation. The faults for `I1` to `I4` were repeated on the copy without `L3` and were rejected there too (203 verified, 1 error).

| Id | Fault | Verifier | Failing obligation |
|---|---|---|---|
| `N0` | none | passes, 221 and 0 | none; the `L3`-free copy also passes, 204 and 0 |
| `N1` | step 6 drops `PROT(p)` | REJECTED | `path_policy.rs:539` (`I1`), `:544` (`I2`), `:546` (`L3`) |
| `N2` | `FORBIDDEN` stops the scan | REJECTED | `aggregate.rs:64` (`I4`), `:79` (`L3`) |
| `N3` | constant deny for all opcodes | REJECTED | `lib.rs:71` (`I4`), `:89` (`L3`), `:44` (`ALLOW` characterisation) |
| `N4` | shim exits at once | NOT APPLICABLE | `W2` to `W4` are not claimed as proved |
| `N5` a | lexer ignores `~` after `=` | REJECTED | `lexer.rs:249`, invariant tied to `lex_spec` |
| `N5` b | `**` crosses `LF` | REJECTED | `glob.rs:471`, invariant tied to `match_tokens_spec` |
| Extra, `I2` | deny lists ignored when `deny` has two or more entries | REJECTED | `path_policy.rs:544` (`I2`), `:546` (`L3`) |
| Extra, `I3` | `UNKNOWN` treated as `READ` | REJECTED | `aggregate.rs:158` (`I3`), `:162` (`L3`) |
| Extra, `I4` | `SECRET` returns `ALLOW` | REJECTED | `aggregate.rs:48` (`I3`), `:64` (`I4`), `:79` (`L3`) |
| Extra, empty | core returns no bytes for opcode `0x02` | REJECTED | `lib.rs:31` (length), `:89` (`L3`) |

Two probes are not counted as controls, because Verus stops before the proof: a core that calls `process::exit` is refused as unsupported, and a core with an endless loop is refused for its missing `decreases`.

Scoring of the faulty binaries, for information. Every fault was also found by the tests on the baseline run.

| Fault | Failed of 156,492 |
|---|---:|
| `N1` | 54 |
| `N2` | 165 |
| `N3` | 138,494 |
| `N5` a | 13 |
| `N5` b | 88 |
| `I2` fault | 455 |
| `I3` fault | 135 |
| `I4` fault | 9,222 |
| Empty output | run failed, with cases left without an answer |

## 8. Wrapper

The auditor tested empty input, one and several frames, short reads, the largest frame, length 0, lengths 65,537 and `0xFFFFFFFF`, end of input in the header and in the body, order with an error frame between two good frames, and a lockstep exchange that needs a flush after each response. All passed with nothing on stderr. A failed write gives exit code 2. The builder's own test programs also pass. `W1` to `W5` are `TESTED`, never proved.

## 9. Reading burden (`A13`)

No common counting script was supplied. The auditor wrote one from section 6 and checked a sample of 50 lines.

| Bucket | Raw | Net | Wrapped | Builder net |
|---|---:|---:|---:|---:|
| Executable | 1,399 | 1,281 | 1,407 | 1,306 |
| Specification | 1,815 | 1,628 | 1,838 | 1,613 |
| Proof or harness | 1,868 | 1,734 | 1,982 | 1,724 |
| TCB shim | 97 | 86 | 97 | 86 |
| **Total** | **5,179** | **4,729** | **5,324** | **4,729** |
| Tests | 623 | 551 | 648 | 551 |
| Generated | 835 | 817 | 835 | 817 |
| **Must-read** (Specification and shim) | **1,912** | **1,714** | **1,935** | **1,699** |

The totals agree. The net difference of 15 lines in must-read is the pair of verdict types, which the formal model also uses. Differences in raw lines come from comments and blank lines.

The Specification figure includes 289 net lines of contracts on internal functions. Section 6.1 names only exported contracts. Without the internal ones, must-read is 1,425 net. The same choice must be used for every build.

## 10. Minor defects in the deliverables

None changes the grade.

1. `CLAIMS.md` gives line 86 of `core/lib.rs` for the `L3` equality. It is line 89.
2. `INVENTORY.tsv` omits the derived and constant items named under `G2`.
3. A heading in `spec_examples.rs` says 28 lexer inputs. There are 29, and all are proved.
4. `LEDGER.tsv` has no token counts. It records 3,890 s for one hung test run, which dominates the elapsed time (4,896 s to `L1`, 5,550 s in total).

## 11. Not verified

* Shadow replay (`G13`), which runs apart from this audit.
* The full text of long transcript items, and items 21 to 90 of the first attempt.
* The record of the fault that justified the restart (`P1`).
* The correctness of Verus, Z3, `vstd`, `rustc`, LLVM and the linker, which are trusted.

The originals were not changed: all hashes taken before the audit still match. The disposable copy was deleted.
