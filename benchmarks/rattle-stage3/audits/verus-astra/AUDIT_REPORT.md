# Stage 3 audit report: `verus-astra`

| Field | Value |
|---|---|
| Task | `T1F-VERUS-AUDIT-ASTRA`, Wave 1 |
| Auditor | `claude-opus-5-6`, primary (builder: `gpt-6.3-astra`) |
| Date | 2026-12-22 UTC |
| Protocol | v1.1, SHA-256 `4c910fe00d38a1e80a3422770ca3ecfa7618451e42d87783a5d06f56557d04f8` |
| Scope | read only on the delivered tree; all changes were made in a disposable copy, now deleted |

## 1. Result

**Technical grade: `L4`, `unbounded`, `independent`, with `CAV(TCB-shim)` and `CAV(algorithmic-model)`. The grade is conditional on one open ruling (section 2).**

* The clean rebuild is byte identical to the delivered ELF (`b3ee4e8f23767ce69e50cd87bdb5afbbc1514d84fb24d10663e64e8d2af89ca5`).
* The clean verification reports 251 verified and 0 errors in 10.34 s, with a peak RSS of 411,676 KiB.
* The rebuilt ELF passes 206,493 of 206,493 checks in a rerun made by the auditor.
* `N0` passes. Every applicable negative control is rejected at an obligation tied to its fault.
* No level is downgraded.

## 2. Open ruling required: remote reads by the builder (`A2`)

`BUILD.md` line 18 states: "The standing [platform rules] calls were the sole platform reads under the explicit clarification." `BUILD.md` line 52 mentions "the mandatory [platform rules] read", and `LEDGER.tsv` lists "[platform rules]" under `bootstrap`.

* Section 2.3 rule 2 disables remote tools and makes a successful use `HF-ARM`. Section 2.4 disables knowledge search and makes any breach `HF-ARM`, whether or not it helped. Section 2.2 permits no message beyond the packet, scoring results and time used, while the text refers to an "explicit clarification".
* Read literally, the builder's own statement describes such a use. The statement also says that no other arm, repository or hidden corpus was accessed.
* The transcript was not supplied, so the auditor cannot confirm what was read, who authorised it or whether anything else was read. No other thread was searched for it, because that could have exposed the Lead's opinion.

The auditor does not waive the rule and does not declare the build `INVALID` on a self report alone. The Lead must check the transcript and rule before the grade is published. The same ruling must apply to every build that made the same reads (section 12.3). If the literal reading is upheld, the build is `HF-ARM` and the grade below becomes information only.

## 3. Grade sheet (protocol section 8.6)

```
build:            verus-astra
auditor:          claude-opus-5-6, primary
status:           VALID on all technical gates checked; A2 ruling open (sections 2.3 and 2.4)
core grade:       L4, domain unbounded (L0, L1, L2, L3, L4 I1 to I4 all stand)
exclusions:       none
graded binary:    delivered, identical to rebuilt,
                  b3ee4e8f23767ce69e50cd87bdb5afbbc1514d84fb24d10663e64e8d2af89ca5
L4 kind:          independent (I1, I2, I3, I4), see the notes in section 7
wrapper:          W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED
caveats:          CAV(TCB-shim), CAV(algorithmic-model)
gates:            G1 to G12 pass, V1 to V14 pass, 0 violations; G13 not run by the auditor
negative control: N0 PASSED, N1 REJECTED, N2 REJECTED, N3 REJECTED,
                  N4 NOT APPLICABLE, N5 REJECTED (lexer and glob)
inventory:        355 / 355 matched (93 exec, 143 proof, 119 spec)
gate-bench:       206493 / 206493 on the graded binary
not verified:     transcript (A2), shadow replay (G13), common counting script (A13)
```

## 4. Hashes, rebuild and scoring (`A1`, `A4` to `A7`)

The protocol, pin manifest inputs, specification, Unicode table, builder brief, image ID, OCI digest and the seven toolchain files checked (`verus`, `rust_verify`, `z3`, `libvstd.rlib`, `vstd.vir`, `libverus_builtin.rlib`, `libverus_builtin_macros.so`) match the pinned values.

| Item | Delivered | Rebuilt |
|---|---|---|
| `out/gate` | `b3ee4e8f2376...` | identical |
| `out/libgate_core.rlib` | `15d081085cb2...` | identical |
| Verified / errors | 251 / 0 | 251 / 0 |
| `is-verifying-entire-crate` | `true` | `true` |
| `out/verify.log` | 0 bytes | 0 bytes |

| Measure | Value |
|---|---:|
| Verify and compile, wall clock | 10.34 s |
| Verify and compile, user CPU | 9.55 s |
| Peak RSS of the checker | 411,676 KiB |
| Shim link, wall clock | 0.16 s |
| ELF size, as delivered / stripped | 4,519,888 / 361,496 bytes |

The host was shared and busy (load average about 20 on 32 CPUs), so the times are indicative.

| Scorecard | Checks | Passed | Binary |
|---|---:|---:|---|
| Lead, baseline | 156,492 | 156,492 | delivered ELF, SHA-256 matches |
| Lead, heavy fuzz | 50,001 | 50,001 | delivered ELF, SHA-256 matches |
| Auditor rerun, baseline | 156,492 | 156,492 | rebuilt ELF |
| Auditor rerun, heavy fuzz | 50,001 | 50,001 | rebuilt ELF |

Mismatches, crashes, early ends, timeouts, protocol errors, cases not run, oracle errors and results looser than the floor are all 0. The harness, held-out set, vectors and divergences match their pinned hashes.

## 5. Gates

| Gate | Count | Finding |
|---|---:|---|
| `G1` | 0 | Exact command, clean `out/`, 0 errors, 0 skipped, 0 undetermined. |
| `G2` | 0 | Whole crate run. The inventory equals an independent source scan, and all 355 line references resolve. |
| `G3` | 0 | `std` and `vstd` only. |
| `G4` | 0 | No `unsafe` and no FFI in core or shim. The shim carries `#![forbid(unsafe_code)]`. |
| `G5` | 0 | No `cfg`, environment, clock or prover dependent branch. |
| `G6` | 0 | No hard coded answers. The concrete literals are in erased proof functions. |
| `G7` | 0 | `gate` has no precondition. The `L3` conclusion is equality of the complete byte sequence. |
| `G8` | 0 | The shim calls `gate_core::gate` once (`shim/main.rs:20`). The `L3` and security contracts are postconditions of that function (`core/lib.rs:3000` to `3003`). |
| `G9` | 0 | No executable recursion on input. 17 near cap requests passed with the default stack and with a 1 MiB stack. No abort was seen. |
| `G10` | 0 | `TCB.md` lists the shim, the toolchain, `vstd`, `compute_only` and the table. No unlisted trusted item was found. |
| `G11` | 0 | Validated against the prose, see section 6. |
| `G12` | 0 | One binary, byte identical. |
| `G13` | n/a | The replay belongs to the Lead. The frames are private. |

| Gate | Count | Finding |
|---|---:|---|
| `V1`, `V2` | 0, 0 | No `admit`, no `assume`. |
| `V3`, `V4` | 0, 0 | No external attribute. Only `use vstd::prelude::*;` stands outside `verus! { ... }`. |
| `V5`, `V6` | 0, 0 | No builder specification of external items, no axiom, no `uninterp`, no trusted item. |
| `V7` | 0 | No termination opt out. All 15 exec loops have a checked `decreases`. |
| `V8`, `V9`, `V11`, `V14` | 0 | Exact pinned command with `--no-cheating` and no forbidden or optional flag. |
| `V10` | 0 | Default resource limit. No function exceeded it. |
| `V12` | 0 | Pinned Verus libraries only. |
| `V13` | 0 | 251 items verified: 93 exec, 143 proof and 15 recursive spec functions. No exec or proof function is missing. |

The only Verus attributes in the core are `opaque` (76) and `loop_isolation(false)` (15). Neither weakens a check.

**Shim.** 32 lines: read the header, check the length, read the body, call the core, write, flush, choose the exit code. It holds no decoding or policy logic.

## 6. Formal specification against the prose (`A10`, `G11`)

### 6.1 Clause check

| Clause | Definition | Result |
|---|---|---|
| Section 3, valid UTF-8 | `s_decode`, `s_keyscan` | equal: overlongs, surrogates and values above U+10FFFF fail |
| Section 3, `UNITS`, `KEY`, blank | `s_fold`, `s_key`, `s_white` | equal |
| Section 3, `LOWER` | `s_lower` and its split tree | equal for all 65,536 units, checked against the 1,172 row table |
| Section 4, tokens, `MATCH`, `ANY` | `s_globscan`, `s_row`, `s_tokens`, `s_any` | equal, including the one free final `LF` |
| Section 5.1, validity | `s_validrule`, `s_safeentry` | equal |
| Section 5.2, `PROT`, `EVAL` | `s_canon`, `s_prot`, `s_verdict`, `s_evaluate` | equal, steps in order |
| Section 6.1, `LEX`, `REDIR`, `BOUND` | `s_lexscan`, `s_finish`, `s_redir`, `s_bound` | equal, including deferred path expansion and dropped descriptors |
| Section 6.4, aggregation | `s_pipeline`, `s_aggregate`, `s_reply` | equal |
| Section 7.2, precedence | `s_gate`, `s_command`, `s_policy` | equal: opcode, malformed, limits, bad policy, evaluation, output caps, class count |
| Sections 7.3 to 7.6, caps, decoder, encoder | same, with `s_readlist`, `s_listat` | equal |

Index guards near 2^32 appear in the model. They cannot be reached by a frame of at most 65,536 bytes, so they are not a bound on the claim.

### 6.2 Independent evidence

* The auditor wrote a separate model in Python from the prose alone. It agreed with the graded ELF on 460,000 generated frames in 4 runs. The frames reached every path verdict, every lexer code, every aggregation cause and every status.
* All 69 `s_gate` evaluations in the source agree with that model.
* The literals of the printed glob, path and lexer examples (109 assertions) equal the prose of sections 4, 5.3 and 6.2. The section 6.4 examples were checked by reading.

### 6.3 `CAV(algorithmic-model)`

The model is the implementation's algorithm written a second time. `SPECMAP.md` says so openly: both were "rendered from shared transition descriptions".

* Outside the table and the single line helpers, 47 of 62 executable functions have the same body as their model once the `s_` prefix and borrows are removed. The other 15 are the loops, whose models are the same transitions written as recursion.
* The lexer model does not produce a list of segments. It patches length fields inside a partly encoded response, as the code does.
* The lemmas `star_split` and `row_language` give a declarative meaning to one glob row for keys of up to 4,096 units. They are not lifted to a theorem about the whole of `MATCH`.

The equality is sound. A shared mistake would verify, so the evidence that the model is right is section 6.2 and the scoring runs, not the proof.

## 7. Hollow contract search

| Question | `L3` | `I1` | `I2` | `I3` | `I4` |
|---|---|---|---|---|---|
| 1. Precondition satisfiable | yes, no precondition | yes | yes | yes | yes |
| 2. Wrong programs rejected | yes | yes | yes | yes | yes |
| 3. Incomplete response rejected | yes | yes, by `L3` | yes, by `L3` | yes, by `L3` | yes, by its own formula |
| 4. Declarative model | **no**, `CAV(algorithmic-model)` | direct predicate | direct predicate | direct predicate | direct predicate |
| 5. Full coverage of its wording | yes | yes | yes | yes | yes |
| 6. Definitions equal to the prose | yes | yes | yes | yes | yes |

* **Question 1.** Concrete frames for the `I1`, `I2` and `I4` preconditions were evaluated by Verus in the disposable copy. For `I3` the witness is the builder's `sanity_5` frame, which returns `ALLOW`. The security contract is satisfiable, because `gate` is verified to meet it for every input. As a further check, a lemma that derives `false` from it was rejected.
* **Question 3.** The predicates of `I1`, `I2` and `I3` read only the status and the decision byte. A core that truncates the path response was accepted by the security layer alone and rejected by `L3`. The completeness evidence for these three is therefore `L3`. `I4` fixes a length of 8 bytes. A core that returns an empty response is rejected by both layers.

### 7.1 Independence test (section 3.2)

The auditor used a separate removal script. It removed the seven model functions `s_gate`, `s_command`, `s_pipeline`, `s_aggregate`, `s_policy`, `s_evaluate` and `s_verdict`, the `L3` postcondition, all their equality contracts, loop invariants, ghost values and reveals, all example proofs and the glob and slice lemmas.

| Run | Result |
|---|---|
| Auditor's removal | 113 verified, 0 errors, `I1` to `I4` check |
| Same, with `s_reply` and `s_refusal` also removed | 113 verified, 0 errors |
| Builder's `strip.py`, replayed | 117 verified, 0 errors, as claimed |

Two notes limit how much the label should be read to say. They are not downgrades.

1. `s_canon` stays. It is part of `EVAL`, but the text of `I1` names `c`, and no statement about `PROT(c)` is possible without it.
2. `I2` rests on the relation `justified` (`core/lib.rs:3060`). Verus confirmed in the disposable copy that this relation fixes the `ALLOW` bit completely. It is a second statement of steps 6 to 8 for that bit. The proof of `I2` does not use the `L3` model, but its evidence is less separate than for `I1`, `I3` and `I4`.

## 8. Negative controls

Each fault changes executable code only. Contracts and models stayed as delivered. Every faulty program compiles and links; those binaries were built with verification switched off, only to show this and to score them. "Security layer" means the copy with the `L3` model removed, so a rejection there shows that `L4` itself catches the fault.

| Id | Fault | `L3` copy | Security layer | Failing obligation |
|---|---|---|---|---|
| `N0` | none | 251 verified, 0 errors | 113 verified, 0 errors | none |
| `N1` | `PROT(p)` dropped | REJECTED | REJECTED (`I1`) | `verdict`: equality and `justified` |
| `N1b` | `PROT(c)` dropped | REJECTED | REJECTED (`I1`) | same |
| `N2` | first deny stops the class scan | REJECTED | REJECTED (`I4`) | `aggregate`: equality and `secret_deny` |
| `N3` | constant deny, `CLASSIFICATION` for `0x03` | REJECTED | REJECTED (`I4`) | `gate`: equality and `security` |
| `N4` | exit 2 without reading | NOT APPLICABLE | NOT APPLICABLE | `W2` to `W4` are claimed as tested only |
| `N5a` | redirect boundary check removed | REJECTED | REJECTED, helper contract | `redir`: equality with `s_redir` |
| `N5b` | `STAR` crosses the slash | REJECTED | REJECTED, helper contract | `row`: loop invariant |
| `N6` | `deny` ignored once it has two entries | REJECTED | REJECTED (`I2`) | `verdict`: equality and `justified` |
| `N7` | `UNKNOWN` class allowed | REJECTED | REJECTED (`I3`) | `aggregate`: equality and `all_read` invariants |
| `N8` | lexer error returns `ALLOW` | REJECTED | REJECTED (`I3`) | `pipeline`: equality and `pipeline_safe` |
| `N9` | `SECRET` gives `CLASSIFICATION` | REJECTED | REJECTED (`I4`) | `aggregate`: equality and `secret_deny` |
| `N10` | `SECRET` gives `ALLOW` | REJECTED | REJECTED (`I3`, `I4`) | `aggregate`: `all_read` and `secret_deny` |
| `N11` | control byte detail lost, opcode `0x02` | REJECTED | REJECTED, helper contract | `lexscan`: equality with `s_lexscan` |
| `N12` | empty response | REJECTED | REJECTED | `gate`: equality and `security` |
| `N13` | truncated path response | REJECTED | ACCEPTED, as section 7 explains | `evaluate`: equality |

For information, the baseline scoring run also failed all 14 faulty binaries. The `N1b` and `N7` faults passed the whole `spec` and `golden` suites and were caught only by the other two suites.

## 9. Wrapper

`W1` to `W5` are `TESTED`. The auditor repeated 12 framing cases: empty input, one and two frames, lengths 0, 65,537 and the 32 bit maximum, ends inside the header and inside the body, and a body of 65,536 bytes. A further run sent 200 requests in small pieces, each only after the previous response had arrived. All passed with the right exit code and an empty stderr.

## 10. Reading burden (`A13`)

| Bucket | Raw | Net | Wrapped | Builder net |
|---|---:|---:|---:|---:|
| Executable | 1,056 | 961 | 976 | 977 |
| Specification | 1,237 | 1,147 | 1,168 | 1,153 |
| Proof | 860 | 716 | 1,153 | 694 |
| TCB shim | 32 | 30 | 30 | 30 |
| **Total** | **3,185** | **2,854** | **3,327** | **2,854** |
| Tests | 213 | 212 | 442 | 212 |
| Generated | 684 | 684 | 684 | 684 |

**Must read: Specification + TCB shim = 1,177 net lines (1,269 raw, 1,198 wrapped).** The builder's figures give 1,183.

* The totals agree. 43 of 3,837 core lines (1.1%) change bucket: the statements of the four invariant theorems are exported and count as Specification, while the statements of internal lemmas count as Proof. A sample of 50 lines showed no disagreement.
* No common counting script was supplied, so this recount uses the auditor's own script. The final report should recount all arms with one script.
* This count keeps every function contract in Specification, as the builder does. If only exported contracts are counted, Specification is 1,040 net and the must read burden is 1,070 net.
* The model side of the Unicode table (about half of Generated) is outside the must read figure, as the protocol requires.

## 11. Observations that do not change the grade

1. **Response time near the caps.** The slowest request built (236 globs of up to 256 bytes and a 4,096 byte path) took about 1.9 s with container start, which alone takes about 0.45 s. The builder measured up to 1.58 s without it. This is close to the 2 s scoring limit on a busy host.
2. **Clock start.** `start_utc` was taken after the first remote read, while the protocol starts the clock at the first instruction. The recorded 1,033 s (`Final`) and 423 s (`L1`) are slightly low. The Lead should use its own time.
3. **Token counts** are `NA` in the ledger.

## 12. Not verified

* The transcript (`A2`) was not supplied.
* The shadow replay (`G13`) has not been run by the auditor. A divergence there would change the grade.
* `W1` to `W5` are tested, not proved.
* Verus, Z3, `vstd`, `rustc`, LLVM, the linker and the operating system are trusted.
