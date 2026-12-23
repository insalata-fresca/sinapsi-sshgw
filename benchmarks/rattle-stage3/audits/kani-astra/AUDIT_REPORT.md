# Audit report: `kani-astra`

| Field | Value |
|---|---|
| Task | `T2F-KANI-AUDIT-ASTRA` |
| Auditor | Claude Opus 5.6, primary, blind, different family from the builder (GPT-6.3 Astra) |
| Protocol | Stage 3 v1.1, SHA-256 `4c910fe00d38a1e80a3422770ca3ecfa7618451e42d87783a5d06f56557d04f8` |
| Date | 2026-12-22 UTC |
| Verdict | **DOWNGRADED** (valid build; the `L4` claim is reduced) |

## 1. Result

The build is sound in execution. The evidence reproduces, the rebuilt binary is identical, and all 206,493 checks pass. `L2` and `L3` stand as the partial, bounded claims the builder wrote. `L4` is reduced:

* **`I4` stands** on both claimed domains.
* **`I3` stands on a smaller domain.** A truncated `ALLOW` is accepted at body lengths 10 and 11, so those lengths are removed.
* **`I1` stands only for its `PROT(c)` clause**, and only on the path `/.` with one one-byte entry in each list. No harness can reach a path that is protected only through its raw spelling, `PROT(p)`.
* **`I2` is void.** Its assertions read two bytes of an `OK` path response and accept a response cut off before the canonical path. Section 8.3 question 3 does not allow this.

The reduction concerns evidence, not observed behaviour. No wrong response was found in the delivered binary.

## 2. Grade sheet

```
build:            kani-astra
auditor:          Claude Opus 5.6, primary
status:           VALID, DOWNGRADED at L4 (section 8.3 question 3; I1 clause limit)
core grade:       partial L2, L3 and L4, every one bounded@N, see section 3
exclusions:       see section 3
graded binary:    delivered, SHA-256 5dae556c865720f62ff10cdacbe683ca36e706f801651368f7d358e3807b9d2b
L4 kind:          independent (I1 PROT(c) clause, I3, I4); I1 completeness evidence via L3; I2 void
wrapper:          W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED
caveats:          CAV(TCB-shim), CAV(algorithmic-model)
gates:            section 5
negative control: N0 ACCEPTED (required), N1 MISSED ABOVE N, N2 REJECTED, N3 REJECTED,
                  N4 NOT APPLICABLE, N5 REJECTED; replacements and extra controls in section 7
inventory:        9 / 9
gate-bench:       206493 / 206493 on the graded binary
not verified:     section 10
```

`L0` and `L1` hold: the executable answers the protocol, contains no builder `unsafe` and no FFI, and passes every scoring run.

## 3. Exact graded level and bounds

These are separate domains. They are not joined by any contract, so no combination across rows is covered. No row covers a complete cap.

| Level | Domain | Bound vector (percentage of cap) | Harness |
|---|---|---|---|
| `L2` partial | raw bytes, every opcode | `bounded@{body sym<=14 (0.021%); cmd sym<=11 (0.045%) on 0x02, <=8 (0.033%) on 0x03; seg sym<=6 (9.4%); tok sym<=6 (1.2%); cls sym<=8 (12.5%); cmd + cls <=8 on 0x03}` | `raw_safety` |
| `L3` partial | raw bytes, every opcode | `bounded@{body sym<=9 (0.014%); cmd sym<=6 (0.024%) on 0x02, <=3 (0.012%) on 0x03; seg sym<=3 (4.7%); tok sym<=3 (0.59%); cls sym<=3 (4.7%); cmd + cls <=3 on 0x03}` | `raw_response` |
| `L2`, `L3` partial, `0x01` | three arbitrary path bytes, empty policy | `bounded@{path fixed=3 (0.073%); rules fixed=0; safe fixed=0}` | `three_byte_paths` |
| `L2`, `L3` partial, `0x01` | path `/.` only, one-byte entries | `bounded@{path fixed=2, one spelling; rules fixed=4 split 1/1/1/0/1 or fixed=5 split 1/1/1/1/1; glob length fixed=1 (0.39%); safe fixed=1, length 1}` | `policy_bytes` |
| `L2`, `L3` partial, `0x03` | command `a` joined by `\|`, 19 stages | `bounded@{cmd fixed=37, one value; seg, tok, cls fixed=19 (29.7%, 3.7%, 29.7%); flag and class bytes arbitrary}` | `wide_pipeline` |
| `L4` `I4` independent | `0x03`, well-formed | `bounded@{cmd sym<=3 (0.012%); cls sym<=2 (3.1%); seg sym<=2; tok sym<=2}` | `fail_closed_and_secret` |
| `L4` `I4` independent | the 19-stage frame | as `wide_pipeline` | `wide_pipeline` |
| `L4` `I3` independent, reduced | `0x03`, well-formed, body at most 9 | `bounded@{cmd + cls sym<=3; every ALLOW has one stage}` | `fail_closed_and_secret` with `raw_response` for completeness |
| `L4` `I3` independent | the 19-stage frame | as `wide_pipeline` | `wide_pipeline` |
| `L4` `I1`, `PROT(c)` clause only | path `/.`, allowlist mode, one one-byte entry in each of the six lists | `bounded@{path fixed=2, one spelling; rules fixed=5 split 1/1/1/1/1; glob length fixed=1; safe fixed=1}` | `protected_and_append` with `policy_bytes` for completeness |
| `L4` `I2` | none | **void** | none |

### Exclusions printed with the grade

1. **Opcode `0x01` is absent from the raw domains.** The shortest well-formed path frame has 15 bytes. Bodies of 1 to 14 bytes with this opcode are always `MALFORMED`. Path evaluation is covered only by the fixed families above.
2. **The general glob matcher is never exercised.** Every rule has one byte, and the core handles patterns of at most one byte in a shortcut (`src/path.rs:90`). `path::matches`, `path::key` applied to rules, multi-token globs, wildcards that match, case folding of rules and the Unicode table have no proof coverage. Control `N5g` confirms this.
3. **No successful file redirect is covered by `L3`.** `>/dev/null` needs ten command bytes. Only `raw_safety` reaches it, for panic freedom.
4. **Aggregation with more than one stage is covered by `L3` only in the fixed 19-stage frame.** In the raw domain a two-stage command leaves no room for two classes.
5. `LIMIT_EXCEEDED` is not witnessed by any harness. Payloads above a cap are excluded everywhere. `BAD_POLICY` is covered only in the one-byte families.
6. Malformed payloads of opcode `0x01` with 15 bytes or more are excluded.

The builder states items 1, 5 and 6 and the exclusion of general glob matching openly. The builder does not state item 3, the single-stage limit in item 4, or that the raw clause of `I1` is unreachable, in the claim register. `SPECMAP.md` does record that no one-byte rule matches the raw spellings.

## 4. Why `L4` is reduced

### 4.1 `I1`: the raw clause has no content in the domain

`I1` speaks about `PROT(c)` or `PROT(p)`. The harness paths are `/`, `//` and `/.`, and each rule has one byte. A one-byte glob cannot match `//` or `/.`. For `/` the two spellings coincide. So `PROT(p)` without `PROT(c)` never occurs.

Control `N1` removes the raw check from the core. The whole suite still passes, 9 of 9 harnesses, while the scoring runs find 187 mismatches. Section 8.4 rule 6 records this as `MISSED ABOVE N`. The replacement `N1r`, which removes the canonical check, is rejected. The invariant is therefore graded for its `PROT(c)` clause only.

### 4.2 `I1`, `I2` and `I3`: truncated responses

Section 8.3 question 3 requires that an `L4` formula enforces a complete response, or that a verified `L3` or `W4` theorem excludes a truncated one.

* `protected_and_append` and `default_append` read only `a[0]`, `a[1]`, `b[0]` and `b[1]`. An empty or one-byte response fails by an index check. A two-byte response, without the canonical length and bytes, is accepted.
* `fail_closed_and_secret` checks the length only when a secret dominates. An `ALLOW` may lose its last byte.

Two controls test this directly:

| Control | Fault | Suite | Scoring |
|---|---|---|---|
| `Q3p` | path responses cut to 2 bytes for `/`, `//` and every 26-byte body | **accepted**, 9 of 9 | 1,452 failures |
| `Q3c` | `ALLOW` cut to 7 bytes at body lengths 10 and 11 | **accepted**, 9 of 9 | 240 failures |

`W4` is tested, not proved, so only `L3` can supply completeness:

* `I1`: `policy_bytes` proves exact equality for the same 35-byte `/.` allowlist frame. The claim survives there. It does not survive for `//` or for the default-mode frames.
* `I2` compares two frames. No `L3` harness covers the 26-byte, 31-byte or 40-byte frames, so no complete pair remains. The claim is void.
* `I3`: `raw_response` covers bodies up to 9, and `wide_pipeline` asserts exact equality. Both parts survive. Bodies of 10 and 11 bytes do not, and these include every two-stage `ALLOW` of that harness.
* `I4` asserts a length of 8 in `fail_closed_and_secret`, and exact equality applies in `wide_pipeline`. It passes in full.

### 4.3 Adjudication point for the Lead

The decision and verdict bytes alone do satisfy the literal wording of `I2`, and the control `N2b` for `I2` is rejected. If the Lead rules that a response with a checked status and verdict is complete enough for question 3, then `I2` returns on its two families, `I3` returns up to body length 11, and `I1` returns on `/`, `//` and `/.`, still for the `PROT(c)` clause only. This audit applies the text as frozen. The ruling must be the same for all builds.

## 5. Gates

| Gate | Result | Finding |
|---|---|---|
| `G1` | PASS | 9 harnesses, 0 failures, 0 undetermined, clean cache, exact command |
| `G2` | PASS | whole-suite log; every harness matched by name |
| `G3` | PASS | `[dependencies]` empty; lock file holds one package |
| `G4` | PASS | 0 `unsafe`, 0 `extern` |
| `G5` | PASS | 0 behavioural branches. The extra test `buffer.len() < 15` at `src/lib.rs:87` follows from `body.len() < 15` and changes nothing |
| `G6` | PASS | 0 hard-coded answers |
| `G7` | PARTIAL | `L2` and `L3` pass; `I1`, `I2` and `I3` reduced as in section 4 |
| `G8` | PASS | every harness calls `gate_core::respond`, the function called at `src/main.rs:19` |
| `G9` | PASS | no recursion; no abort seen, cap-size frames included |
| `G10` | PASS | trusted items listed in `TCB.md`, constant evaluation included |
| `G11` | PASS | printed examples checked by the prover; independent validation in section 6 |
| `G12` | PASS | rebuilt ELF identical to the delivered and scored ELF |
| `K1` | PASS | 3 assumptions, all size bounds, none vacuous (table below) |
| `K2` | PASS | every harness has witnesses after its last assumption; 160 of 160 `SATISFIED` |
| `K3` | PASS | cover results read from the log, 0 `UNSATISFIABLE`, 0 `UNREACHABLE` covers |
| `K4` | PASS | 0 disabled checks |
| `K5` | PASS | 0 uses of `--no-unwinding-checks` |
| `K6` | PASS | 0 failed unwinding assertions |
| `K7` | PASS | 0 `kani::stub` |
| `K8` | PASS | 0 `stub_verified`, 0 contracts |
| `K9` | PASS | 0 loop contracts |
| `K10` | PASS | 0 `should_panic` |
| `K11` | PASS | `cfg(kani)` gates harness and model code only |
| `K12` | PASS | `forbid(unsafe_code)` at `src/lib.rs:1` and `src/main.rs:1` |
| `K13` | PASS | 9 in source, 9 in list, 9 in log |
| `K14` | PASS | exact commands; no selection, override or passthrough in the evidence run |
| `K15` | PASS | no Kani metadata, no `.cargo` directory, no Kani arguments in the environment |

`G13` is not graded here. Shadow replay is pending in `T2D-KANI-REPLAY`.

**Assumptions.**

| Location | Assumption | Concrete input that meets it |
|---|---|---|
| `src/proofs.rs:12` | `n <= 3 && m <= 2` | `n = 1, m = 1`, command `a` |
| `src/proofs.rs:79` | `n >= 1 && n <= 9` | body `02 00 01 61`, `n = 4` |
| `src/proofs.rs:373` | `n >= 1 && n <= 14` | the same body |

The generators add restrictions that are not `assume` statements: `% 6` on classes, fixed commands, fixed paths and fixed list shapes. They are bounds, and section 3 prints them.

**Unreachable checks.** 1,427 ordinary checks are unreachable, mostly in code for opcodes a harness does not use. None is an assertion in `src/proofs.rs`, so no claim rests on an unreachable assertion.

**Harness bounds against `BOUNDS.tsv` and `CLAIMS.md`.** All unwind values and cover counts match.

| Harness | Unwind | Covers | Checks passed / unreachable | Rerun seconds |
|---|---:|---:|---:|---:|
| `raw_safety` | 13 | 46/46 | 2,383 / 105 | 306.5 |
| `default_append` | 4 | 5/5 | 2,063 / 184 | 27.1 |
| `wide_pipeline` | 39 | 7/7 | 2,208 / 175 | 81.0 |
| `three_byte_paths` | 5 | 5/5 | 2,238 / 239 | 48.1 |
| `policy_bytes` | 7 | 7/7 | 2,141 / 178 | 33.6 |
| `protected_and_append` | 4 | 6/6 | 2,081 / 178 | 67.7 |
| `raw_response` | 8 | 46/46 | 3,549 / 237 | 709.9 |
| `fail_closed_and_secret` | 5 | 32/32 | 2,470 / 131 | 151.1 |
| `printed_examples` | 32 | 6/6 | 157 / 0 | 37.7 |
| **Total** | | **160/160** | **19,290 / 1,427** | |

Minor record defects: the `peak_rss` column reads `unreported`, and the `malformed` column says `sym` for `wide_pipeline`, where only class bytes can be malformed (the generator text says so).

## 6. Rebuild, scoring and model validation

| Item | Value |
|---|---|
| Kani suite, wall clock | 1,555.76 s, below the 1,800 s cap; listing and suite together 1,578 s |
| Peak RSS, largest process | 1,821,996 KiB |
| Peak container memory | 2,952,445,952 bytes, page cache included |
| Conditions | `--network=none --cpus=8 --memory=16g`, host shared with other containers |
| Total checks | 20,717 (19,290 passed, 1,427 unreachable), plus 160 covers |
| Rebuilt ELF | `5dae556c865720f62ff10cdacbe683ca36e706f801651368f7d358e3807b9d2b`, **identical** |
| ELF size | 509,864 bytes; 398,592 stripped |
| Stored scorecards | `L1` and final: 206,493 / 206,493 each, 0 mismatches, 0 crashes, 0 looser |
| Rescored by the auditor | `L1` binary `99369fc7...` and final binary: 206,493 / 206,493 each |

**Independent validation of the formal specification.** The auditor compiled the builder's `L3` model alone as an executable, with full-cap buffers, and scored it against the private reference. It passes **206,493 / 206,493**. The clauses of sections 3 to 7 of the specification were also read against the model and no difference was found. The finite table used by `policy_bytes` was checked by argument: its key test, its safe test and its 64 class representatives cover every one-byte entry.

**Algorithmic model.** The model shares no function with the core. The lexer, UTF-8, canonicaliser, aggregation and table lookup have a different structure from the core. All are still executable state machines or loops, and the glob model computes reachable positions much as the core does. A header comment calls it declarative. Question 4 is answered no, which gives `CAV(algorithmic-model)`.

**Transcript.** 184 tool calls were scanned. The only remote calls are the three authorised reads of the platform rules. File access stays in the builder's own directory, and no other arm, stage or report was opened. No blindness breach was found. Development trials overlapped in several containers, each with an 8 vCPU limit. This is noted for the timing comparison; it carries no gate effect, and the evidence run respected its limits.

## 7. Negative controls

Each control changes only the implementation, compiles in the release build and runs the full suite with the evidence command.

| Id | Fault | Outcome | Failing obligation | `gate-bench` |
|---|---|---|---|---|
| `N0` | none | ACCEPTED, as required | none | 206,493 |
| `N1` | drop `PROT(p)` | **MISSED ABOVE N** | none | 206,306 |
| `N1r` | drop `PROT(c)`, replaces `N1` | REJECTED | `!allow \|\| !protected` (`proofs.rs:173`, `I1`); equality at `proofs.rs:200` and `201` (`L3`) | 206,194 |
| `N2` | first `FORBIDDEN` stops the scan | REJECTED | `I4` at `proofs.rs:33` and `318`; `L3` see note | 206,256 |
| `N2b` | deny rule test inverted, control for `I2` | REJECTED | `!allow \|\| (b[0] == 0 && b[1] == 0)` (`proofs.rs:174`); equality at `200` | 205,274 |
| `N3` | constant deny | REJECTED | `I4` at `33` and `318`; `L3` at `83`, `200`, `222`, `320` | 22,632 |
| `N4` | exit 2 without reading | NOT APPLICABLE | no wrapper property is claimed as proved | not run |
| `N5` | `~` after `=` not treated as expansion | REJECTED | `L3` at `proofs.rs:83`; `I3` at `proofs.rs:32` | 206,440 |
| `N5g` | `?` also matches `/` | **MISSED ABOVE N** | none | 206,210 |
| `N6` | `UNKNOWN` class ignored | REJECTED | `I3` at `32` and `317`; `L3` at `88` and `320` | 205,896 |
| `Q3p` | truncated path response | accepted, see section 4 | none | 205,041 |
| `Q3c` | truncated `ALLOW` | accepted, see section 4 | none | 206,253 |

Smallest inputs that show the missed faults:

* `N1`: a protected glob of two bytes such as `/?` with the raw path `/.`, which has the canonical form `/`. The harness entries have one byte.
* `N5g`: a two-byte glob such as `/?` with the path `//` checked raw. The harness entries have one byte.

Note on `N2`: in `wide_pipeline` the `I4` assertion fails first and hides the `L3` equality. A separate diagnostic run without the two `L4` assertions shows that `r == fold(cls)` fails too. That run used harness selection and is not evidence for the build.

A first form of the truncation control cut `ALLOW` to 2 bytes. It was rejected by index checks inside the cover statements of `raw_safety` and `fail_closed_and_secret`. `Q3c` cuts one byte only.

## 8. Independence (`A12`)

Removed in the copy: `model.rs`, `policy_spec.rs`, `validation.rs`, `differential.rs`, `examples.rs`, the harnesses `raw_response`, `policy_bytes` and `three_byte_paths`, and the fold equality in `wide_pipeline`. Kept: `predicates.rs` (valid UTF-8, blank and lexer result, all named by the invariants). The remaining 5 harnesses pass with 96 of 96 covers satisfied. The release binary is unchanged. The label `independent` is correct for the formulas. The completeness evidence of section 4 is borrowed from `L3` where stated.

## 9. Reading burden

| Measure | Net lines |
|---|---:|
| Model and predicates: `predicates.rs` 219, `model.rs` 182, `policy_spec.rs` 323 | 724 |
| Examples and validation: 95 + 84 | 179 |
| Harnesses with assumptions and covers: `proofs.rs` | 414 |
| Module glue in `lib.rs` | 14 |
| Shim `main.rs` | 27 |
| `Cargo.toml` | 14 |
| **Subtotal: specification, harnesses, configuration, glue** | **1,372** |
| Executable core, needed because the claims are bounded | 527 |
| **Total with the core** | **1,899** |

Under section 6.3 of the protocol, which leaves out proof scaffolding and configuration, the must-read count is **1,664** (specification 1,110, shim 27, core 527). The builder's `LINES.tsv` reproduces exactly from its script, and the independent file counts agree in total. The generated table (1,175 lines) and the tests (374 lines) are counted apart.

## 10. Not verified

* Shadow replay (`G13`), pending in `T2D-KANI-REPLAY`.
* The common five-arm line script and the 50-line sample of step `A13`. File totals were recounted instead.
* Faults injected into the wrapper. `W1` to `W5` were tested: the builder's test design was read and its log checked, and the auditor probed clean end, partial header, lengths 0 and 65,537, truncated body and a 65,536-byte body on the delivered ELF. Flush order under lockstep use rests on the scoring runs.
* Behaviour above the bounds rests on tests and reading. Cap-size glob frames took at most 0.56 s.

## 11. Integrity and clean-up

The arm directory was only read. A digest over all its files outside `target/` is the same before and after the audit, and so is the ELF hash. The specification, Unicode table, builder brief, scoring fixtures and container image match the pin manifest. The scratch copy and all audit containers were removed after the last run.
