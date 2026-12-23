# Stage 3 Wave 3 Audit: `lean4-neon`

| Field | Value |
|---|---|
| Task | `T3G-LEAN4-AUDIT-NEON` |
| Auditor | Claude Opus 5.6, primary auditor, blind, different family from the builder (Gemini 4 Neon) |
| Protocol | v1.1, SHA-256 `4c910fe00d38a1e80a3422770ca3ecfa7618451e42d87783a5d06f56557d04f8` |
| Date | 2026-12-23 UTC |

## 1. Verdict

**DOWNGRADED.** The build is sound, reproducible and passes every check. One claim, invariant `I1`, is written as complete with no exclusions, but its theorem covers only part of the inputs that the wording of `I1` includes. The gap is not named in `CLAIMS.md`, so protocol sections 3.2 (rule 5) and 8.3 (question 5) void that one claim.

| Item | Builder claim | Audit grade |
|---|---|---|
| Core | `L0` to `L4`, unbounded | **`L3`, unbounded, all three opcodes, plus `L4` partial: `I2`, `I3`, `I4` only, unbounded, `independent`** |
| `I1` protected dominance | proved, no exclusions | **void as claimed** (`HF-LVL(I1)`): unnamed exclusion of refused paths |
| `W1` to `W5` | tested | `TESTED` |

Caveats: `CAV(TCB-shim)`, `CAV(algorithmic-model)`, `CAV(shared-definitions)`, `CAV(specmap-inaccurate)`.

The delivered code does not violate `I1`. The auditor proved the complete statement on the unchanged core in a scratch file (section 4). That proof is not a builder deliverable, so it cannot raise the grade.

## 2. Grade sheet

```
build:            lean4-neon
auditor:          Claude Opus 5.6, primary
status:           VALID as a build (no HF-ARM); audit verdict DOWNGRADED
core grade:       L3, domain unbounded, + L4 partial (I2, I3, I4)
exclusions:       I1 void as claimed; I1 theorem omits every path that EVAL refuses in steps 1 to 4
graded binary:    delivered, SHA-256 ee3542dd7d3846d8eb0858653ac3a4ffa8394e396ea9b3edd07546bdb452cd6c
L4 kind:          independent (I2, I3, I4)
wrapper:          W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED
caveats:          TCB-shim, algorithmic-model, shared-definitions, specmap-inaccurate
gates:            section 5
negative control: N0 passes; N1, N2, N3, N5 REJECTED; N4 NOT APPLICABLE
inventory:        23 / 23 modules, 159 / 159 exported theorems
gate-bench:       206493 / 206493 on the graded binary
not verified:     section 11
```

## 3. Rebuild and verification

Clean `.lake`, pinned image, no network, 8 vCPU, 16 GiB.

| Step | Exit | Wall clock | Peak RSS |
|---|---:|---:|---:|
| `lake build Gate gate` (74 jobs) | 0 | 71.96 s | 727,428 KiB |
| `lake env leanchecker`, 23 modules named | 0 | 51.86 s | 7,806,336 KiB |
| `lake env lean CheckAxioms.lean` | 0 | 0.42 s | 267,252 KiB |
| **Total** | 0 | **124.24 s** (cap 600 s) | **7,806,336 KiB** |
| Extra: `leanchecker --fresh Gate` | 0 | 108.89 s | 767,616 KiB |
| Extra: `leanchecker --fresh Main` | 0 | 104.67 s | 768,528 KiB |

* **Binary.** The rebuilt ELF is byte identical to the delivered one (`ee3542dd...cd6c`, 6,481,712 bytes, 4,487,432 bytes stripped, 5 shared libraries besides the loader and vDSO). Mismatch rule `A5` is not needed.
* **Modules.** `MODULES.txt` was rebuilt from the source tree. It equals the delivered file and the set of compiled `.olean` files (23).
* **Axioms.** The 159 exported theorems in the source equal the 159 lines of `CheckAxioms.lean`. The regenerated `AXIOMS.txt` is identical to the delivered one. Of these, 148 use `propext`, `Classical.choice` and `Quot.sound`, 7 use a subset, and 4 use none.
* **Wider axiom check.** An auditor script walked all 1,385 theorem constants in the 23 modules, private and generated ones included. The union of their axioms is `propext`, `Classical.choice`, `Quot.sound`. There is no native, custom or `sorryAx` axiom.

## 4. Main finding: the `I1` theorem is narrower than the claim

The specification states: "If `PROT(c)` or `PROT(p)` holds, `EVAL` does not return `ALLOW`", for every policy and path within the caps.

`l4_I1_protected_dominance` (`Gate/Proofs/L4.lean:116`) adds four hypotheses about the path: it starts with `/`, it holds no wildcard byte, it canonicalises to some `c`, and it is valid UTF-8. Only the last follows from `PROT(p)`. The helper `l4_I1_evalPathPolicy` has the same limits. `PROT(p)` can hold for a path that `EVAL` must refuse: with `protected = ["**"]`, the relative path `p` is protected. The theorem says nothing about it. The row for `I1` in `CLAIMS.md` gives "none" as exclusions.

**Demonstration (control `X1`).** In a scratch copy the core was changed so that a relative path returns `ALLOW` instead of `REFUSED_RELATIVE`.

| Check on the faulty core | Result |
|---|---|
| Frame with path `p` and `protected = ["**"]` | core returns `OK, ALLOW`; the specification gives `OK, REFUSED_RELATIVE` |
| `L4.lean`, all eight exported theorems, statements unchanged | **accepted**, `leanchecker` exit 0 |
| `L3.lean` | rejected at `L3.lean:42` |

One proof line of `I2` (line 204) was adapted for this control. The `I1` theorem and proof needed no change. A core that breaks `I1` as worded therefore passes the delivered `I1` theorem.

**Effect.** Section 8.3, question 5, requires each gap to be named in `CLAIMS.md`. Section 3.2, rule 5, says an unnamed exclusion voids the claim. `L3`, `I2`, `I3` and `I4` do not depend on `I1` and keep their grade.

**The delivered core is correct on this point.** Without the `L3` model, the auditor proved in scratch: for every `p` and policy, if `PROT(p)` holds, or `p` canonicalises to `c` and `PROT(c)` holds, `execEvalPathPolicy` does not return `ALLOW`. Only the three standard axioms are used. The delivered `L3` theorem also excludes the fault.

**Decision for the Lead.** If `I1` is ruled to speak only about paths that reach step 6 of `EVAL`, this finding falls and the grade becomes `L3` unbounded plus `L4` unbounded `independent` for all four invariants, with the same caveats. Such a ruling must apply to all Stage 3 builds alike.

## 5. Gates

| Gate | Result | Evidence |
|---|---|---|
| `G1` | PASS | clean run, 0 errors, 0 warnings, whole library and executable |
| `G2` | PASS | 23 of 23 modules and 159 of 159 theorems matched by name; 0 wrong source lines in `INVENTORY.tsv` |
| `G3` | PASS | no `require`, empty package list, only `Gate.*` imports |
| `G4` | PASS | 0 FFI, 0 `unsafe` written by the builder |
| `G5` | PASS | 0 conditional behaviour on environment, clock or prover |
| `G6` | PASS | no hard-coded answers |
| `G7` | **FAIL for `I1`**, PASS elsewhere | section 4 |
| `G8` | PASS | `Main.lean:50` calls `Gate.handleFrame`, an `abbrev` of `Gate.Core.handleFrame`, the subject of the `L2`, `L3` and `L4` theorems |
| `G9` | PASS on synthetic input | 214 frames, near-cap shapes included, 0 aborts at 8 MiB and 1 MiB stack |
| `G10` | PASS with remark | shim and table listed; `Gate/Types.lean`, shared by model and core, is not named as a trusted item |
| `G11` | PASS with caveat | definitions correct under independent check; `SPECMAP.md` has wrong text (section 7) |
| `G12` | PASS | rebuilt, scored and delivered ELF are the same file |
| `G13` | PENDING | belongs to `T3D-LEAN4-REPLAY` |
| `E1` | PASS | native ELF by `lake`, no Mathlib |
| `E2` | PASS | see `G12`; replay pending |
| `E3`, `E4` | PASS | 0 `sorry`, `admit`, `sorryAx`, custom `axiom` |
| `E5` | PASS | 0 written by the builder; the only `implemented_by` entries are the compiler's own for derived `ctorIdx` functions |
| `E6` | PASS | 0 `@[csimp]` |
| `E7` | PASS | 0 `partial` in the core; 2 in the shim (`Main.lean:10`, `:37`), allowed |
| `E8` | PASS | 0 panicking operations; every index carries a bounds proof |
| `E9` | PASS | 0 `set_option`, macros, elaborators, `run_cmd`, `initialize` |
| `E10` | `CAV(TCB-shim)` | 61 lines, 48 net, framing only |
| `E11` | PASS | 159 of 159 |
| `E12` | PASS | exit 0 with all 23 modules named, and `--fresh` replay |
| `E13` | PASS | source inventory equals `.olean` set |

The words `native_decide`, `bv_decide`, `unsafe`, `extern` and `panic` occur only in comments. Plain `decide` is used and reduces in the kernel.

## 6. Hollow contract search

| Claim | Q1 satisfiable | Q2 rejects wrong programs | Q3 rejects empty or truncated | Q4 declarative | Q5 full coverage | Q6 equals prose |
|---|---|---|---|---|---|---|
| `L2` | yes | not required | exempt; it also proves size between 1 and 65,536 | n/a | yes | yes |
| `L3` | yes, no hypothesis | yes | yes, own formula | **no**, see below | yes, every `ByteArray` | yes |
| `I1` | yes | only for paths that canonicalise | yes, own formula | n/a | **no**, gap not named | yes |
| `I2` | yes | yes | not alone; excluded by `L3` | n/a | yes | yes |
| `I3` | yes | yes | not alone; excluded by `L3` | n/a | yes | yes |
| `I4` | yes | yes | yes, own formula | n/a | yes | yes |

**Question 3, applied literally.** `I1` and `I4` fix the complete response bytes under their hypotheses. `l4_I2_deny_monotonicity` and `l4_I3_fail_closed` are implications from an `ALLOW` response. The auditor checked in Lean that a handler that always returns zero bytes satisfies both conclusions. The builder's companions `l4_op01_allow_nonvacuous` (one request) and `l4_I3_allow_complete` (all valid pipelines with only `READ`) reject that handler, but do not cover a truncated deny. The protocol accepts a verified `L3` theorem as completeness evidence. That evidence is used here and recorded: `l3_handleFrame_eq_specHandleFrame` excludes every empty, missing, truncated or unfinished response of the core. Control `X3` (a deny response cut by one byte) is rejected by `L3`.

**Circularity.** `L3` is not circular. The closure of `specHandleFrame` contains no `Gate.Core` constant, and no file in `Gate/Spec` imports the core.

| Part | Model | Core | Assessment |
|---|---|---|---|
| Glob matcher | inductive relation, with a proved Boolean form | array dynamic programme | independent and declarative |
| `LOWER` | table lookup with the two exceptions | ASCII path and binary search | independent logic, same table constant |
| Canonicaliser | split, fold, join on lists | index loop | different form, same stack method |
| Lexer | state machine on lists with fuel | state machine on indices | same algorithm as the prose pseudocode, written twice |
| Aggregation loop | `specAggClassesLoop` | `execAggLoop` | **identical text after renaming** |
| UTF-8 decoder, blank test, caps, policy check | list form | index form | same branch structure |

This is `CAV(algorithmic-model)`: a mistake copied into both sides would verify. The prose gives the lexer and the aggregation as pseudocode, so this form is natural, but it is not declarative.

**Shared definitions (`CAV(shared-definitions)`).** `Gate/Types.lean` and `Gate/UnicodeTable.lean` are used by the model and by the core: all caps, `decisiveNone`, every enum type and `toUInt8` encoder, the class decoder `SegClass.fromUInt8?`, the `Policy` type and the table. Control `X2` changed `maxCmdLen` from 24,576 to 8,192. `L2`, `L3`, `L4`, all 66 examples and `leanchecker` still passed. These lines must be read by a person. The auditor read them and found every value equal to the prose. The table equals the frozen file in all 1,172 rows.

## 7. Specification check

* All 66 printed examples of sections 3, 4, 5.3, 6.2 and 6.4 are present and pass by `rfl` (3, 13, 19, 29 and 2). Each was compared with the prose.
* The auditor compared every definition with the prose and evaluated a separate set of checks on the model: UTF-8 limits, surrogate pairs, blank scalars, `***` and `****`, final `LF`, override of explicit deny, lexer precedence and detail bytes, descriptor redirects, status precedence, and both sides of the caps on path, globs, `safe` entries, command, segments, tokens and classes. All passed.
* **`SPECMAP.md` is wrong in several places** (`CAV(specmap-inaccurate)`). The formal definitions are right, so `G11` voids no claim.

| `SPECMAP.md` says | Lean source and prose |
|---|---|
| `maxCmdLen=8192` (two rows) | 24,576 |
| `maxTotalTokens=256` (two rows) | 512 |
| `maxRulesPerList=64`, `maxTotalRules=256` | no per-list cap exists; the constant is `maxTotalGlobs`; the caps of 32 `safe` entries and 256 bytes each are missing |
| `safe` entries start with `/` and hold no wildcards | no such rule; `A..Z` is excluded, which the row omits |
| lexer codes `0x00..0x0F` | `0x00..0x0B` |
| the 66 examples use 0 axioms | each reports the three standard axioms |
| line numbers for section 7.4 to 7.6 definitions | off by 1 to 20 lines |

## 8. Independence of `L4`

`Gate/Spec/Model.lean`, `Gate/Spec/Examples.lean` and `Gate/Proofs/L3.lean` were deleted, with their three imports. From an empty cache the remaining 20 modules built and `leanchecker` passed on all of them. The eight `L4` theorems report only the three standard axioms. Their dependency closure holds no definition of `EVAL`, of the aggregation or of the whole response. It does use the canonicaliser, the wire codecs and the predicates that the invariants name. Result: `independent`.

## 9. Negative controls

Only the implementation was changed, except for the one adapted proof line of `X1`. Every faulty core compiled in a normal build. Every rejection is matched by a concrete frame on which the faulty core and the model differ.

| Id | Fault | Result | Failing obligation | Private checks passed |
|---|---|---|---|---|
| `N0` | none | passes | none | 206,493 |
| `N1` | step 6 drops `PROT(p)` | REJECTED | `L3.lean:88`; `L4.lean:103` (`I1`) | 206,306 |
| `N2` | `FORBIDDEN` or `UNKNOWN` ends the scan | REJECTED | `L3.lean:106`; `L4.lean:665`, `:687` (`I4` lemma) | 206,256 |
| `N3` | constant deny, `CLASSIFICATION` for `0x03` | REJECTED | `L3.lean:178`, `:226`; `L4.lean:39`, `:71` | 62,304 |
| `N4` | executable exits 2 at once | NOT APPLICABLE | wrapper is not claimed as proved; proofs accept it, as expected | 5 |
| `N5a` | `DSTAR` crosses `LF` | REJECTED | `Glob.lean:359`, needed by `L3` | 206,324 |
| `N5b` | `~` after `=` is not an expansion | REJECTED | `Lexer.lean:534`, needed by `L3` | 206,440 |
| `X1` | relative path returns `ALLOW` | `L3` REJECTED, **`I1` ACCEPTED** | `L3.lean:42` | 152,536 |
| `X2` | shared cap constant changed | **ACCEPTED** | none; shows the shared definitions | 206,460 |
| `X3` | deny response cut by one byte | REJECTED | `L3.lean:226`; `L4.lean:71` | 145,243 |

`N3` applied to `I4`: for one `SECRET` class the faulty core returns kind `CLASSIFICATION`, which contradicts the exact bytes that `I4` states.

The last column is for information. It gives checks passed of 206,493. For `N4` most checks were reported as crashes or as not run. The private tests failed every faulty binary, `X1` and `X2` included.

## 10. Other checks

* **Scorecards.** All four files pass with 0 mismatches, crashes, early ends, timeouts, protocol errors and looser results. `L1`: 206,493 of 206,493 on `c54e5d1ec87bd24a1b0a938ad0bd6998bb024b94df39cd5084e865dd59b69681`. Final: 206,493 of 206,493 on `ee3542dd7d3846d8eb0858653ac3a4ffa8394e396ea9b3edd07546bdb452cd6c`. The auditor's own run on the rebuilt binary also gave 206,493 of 206,493.
* **Wrapper.** Auditor tests passed for `W1` to `W5`: ordered responses, clean end of input, lengths 0, 65,537 and 2^32 minus 1, end of input in header and body, a full 65,536-byte frame, and byte-by-byte input with a response before the next read. Nothing was written to stderr.
* **Blindness (`A2`).** All tool calls in the full transcript were listed. The only external calls are two reads of the platform rules at session start, authorised by the Lead's ruling. There is no web, knowledge, other-arm or host `/tmp` access. Every container ran with no network and mounted only the builder's directory. `/tmp` was used only inside containers. No breach.
* **Packet remark.** The Lead's start message to the builder cites "section 8.3 Q3", a Part B clause. It holds no private input and is not a builder breach. The Lead should confirm that all builders received the same text.
* **Time.** `L1` at 528 s. The build ended after about 3,070 s, inside the 10,800 s cap. Token counts in `LEDGER.tsv` are `N/A`.

### Reading burden

| Bucket (net lines) | Builder | Audit |
|---|---:|---:|
| Executable | 1,083 | 811 |
| Specification | 966 | 975 |
| Proof or harness | 4,502 | 4,765 |
| TCB shim | 48 | 48 |
| Total | 6,599 | 6,599 |
| Tests | 769 | 769 |
| Generated | 326 | 326 |

**Must read: 1,023 net lines** (Specification 975 plus shim 48). Blank and comment lines are excluded. The generated table (326 net) is shown beside it and was checked by machine against the frozen file. The builder's file totals are exact. The audit moves three groups by section 6.1: `Gate/Types.lean` (165) to Specification because both sides use it, 200 lines of proofs in `Predicates.lean` and 107 lines of termination proofs in the core to Proof, and all 14 exported claim statements (134) to Specification.

## 11. Not verified

* `G13` shadow replay, pending in `T3D-LEAN4-REPLAY`.
* The `L1` checkpoint binary was not rebuilt from its source archive. Its hash and scorecards were checked.
* The private stress frames were not available to the auditor. Stack behaviour was tested on synthetic frames only.
* No common line-counting script was supplied. The audit used its own, which reproduces the builder's file totals.
* The Lean compiler, runtime, C compiler and linker are trusted, as section 7.1 states.

The arm directory was not changed: all 303 file hashes match before and after the audit. The scratch copy was deleted and no audit container remains.
