# Blind audit of `kani-neon` (Stage 3, Wave 2, task `T2G-KANI-AUDIT-NEON`)

**Verdict: DOWNGRADED.** The delivered Final artefact is reproducible, passes 206,493 of 206,493 checks and proves most of what it claims. Two claims do not stand as written, and the build finished after the 3 h cap.

| Finding | Effect |
|---|---|
| The `LOWER(u)` proof over all 65,536 units compares the implementation with itself | `HF-LVL` of the `LOWER` claim: **void** |
| `I3` at frame bodies of 9 bytes accepts truncated responses, and even a truncated false `ALLOW` | `I3` reduced from `body<=9` to **`body<=8`** |
| The clean evidence run ended 46 s after the cap | Lead decision: under the literal text of section 2.2 the graded snapshot is the `L1` checkpoint |
| The lexer model that the `0x03` claims use was not evaluated by Kani on the examples of section 6.2 | `CAV(spec-validation-partial)`; repaired by the audit's own validation; needs a uniform ruling |

## 1. Grade sheet

```
build:            kani-neon
auditor:          Claude Opus 5.6, primary
status:           VALID as a build (no HF-ARM found); claims DOWNGRADED
core grade:       L2 + L3 + L4, all partial, all bounded:
                  L2 (unknown opcodes)  bounded@{body<=2 (0.003%)}
                  L2 (0x03)             bounded@{body<=16 (0.024%), cmd<=10 (0.041%), seg<=5 (7.813%),
                                                 tok<=5 (0.977%), cls<=10 (15.625%)}
                  L3 (unknown opcodes)  bounded@{body<=2 (0.003%)}
                  L3 (0x03)             bounded@{body<=8 (0.012%), cmd<=2 (0.008%), seg<=1 (1.563%),
                                                 tok<=1 (0.195%), cls<=2 (3.125%)}
                  L4 I3                 bounded@{body<=8 (0.012%), cmd<=2 (0.008%), seg<=1 (1.563%),
                                                 tok<=1 (0.195%), cls<=2 (3.125%)}   (claimed: body<=9)
                  L4 I4                 bounded@{body<=8 (0.012%), cmd<=2 (0.008%), seg<=1 (1.563%),
                                                 tok<=1 (0.195%), cls<=2 (3.125%)}
                  L3 helper LOWER       VOID (claimed bounded@cap)
exclusions:       opcodes 0x01 and 0x02; I1; I2; LIMIT_EXCEEDED and every over-cap input;
                  L3 and L4: pipelines of 2 or more segments; L3 and I4: cause NO_SEGMENTS
graded binary:    delivered, 22c9e58d0c95a1a28474668b1f51ab9a580d49aa0a3a99deacf960e99f8d511b
L4 kind:          independent (I3 and I4); completeness of the I3 response comes from L3 at body<=8
wrapper:          W1 to W5 each TESTED
caveats:          CAV(TCB-shim), CAV(algorithmic-model), CAV(spec-validation-partial), CAV(cap-overrun)
negative control: N0 ACCEPTED (as required); N1 OUT OF PROVED OPCODE DOMAIN; N2 MISSED ABOVE N;
                  N3 REJECTED; N4 NOT APPLICABLE; N5 REJECTED
inventory:        11 / 11
gate-bench:       206493 / 206493 on the graded binary
not verified:     see section 11
```

`CAV(spec-validation-partial)` and `CAV(cap-overrun)` are tags of this audit; the protocol does not define them.

**How small the proved domain is.** For opcode `0x03` a frame has 6 fixed bytes, so `body = 6 + cmd + cls`. The maxima of each vector cannot be reached together. At `body<=8` a verdict that reaches aggregation exists only for a 1-byte command with 1 class. The proofs for `I3` and `I4` therefore never see a second segment, and "secret dominance" over another class is never exercised. The claims name this limit.

## 2. The 3 h cap

| Event (UTC) | Seconds from the declared start | Against 10,800 s |
|---|---:|---:|
| Declared start, 2026-12-22T21:11:23Z | 0 | |
| `L1` checkpoint, 21:18:22Z | 419 | inside |
| Last edit of core source, 23:30:25Z | 8,342 | inside |
| Last edit of a harness file, 2026-12-23T00:05:44Z | 10,461 | inside |
| **Cap, 00:11:23Z** | 10,800 | |
| Clean Kani run, release build and tests complete, 00:12:09Z | 10,846 | **46 s over** |
| `BUILD.md`, `BOUNDS.tsv`, `INVENTORY.tsv`, `harness_list.json` written, 00:12:36Z | 10,873 | 73 s over |
| Documents complete, 00:12:42Z | 10,879 | **79 s over** |

* The builder disclosed the overrun. The transcript confirms it: at 00:11:26Z the verifier was still running.
* Section 2.2 defines clock start as delivery of the first instruction. The platform recorded that at 21:11:12Z, so on that basis each overrun is 11 s longer.
* Section 2.2 states that at the cap the build is killed and **the last snapshot marked as a checkpoint is graded, with no further edits**. The only snapshot marked before the cap is `checkpoints/L1`. It holds no harness. Read literally, the official grade is **`L1`**, with binary `fc8ea75d...763d3d`.
* No source file changed after the cap. The overrun covers the end of the evidence run and the documents, not new proof work.
* This report grades the technical content of the Final artefact, as instructed. Whether the Final counts is a decision for the Lead, and it must be the same for all builds.

## 3. Identity, rebuild and scores

| Check | Result |
|---|---|
| Protocol, specification, Unicode table and brief | all SHA-256 values match the pins |
| Container image | ID and digest match the manifest |
| `cargo kani list` | 11 harnesses; `kani-list.json` byte-identical; `harness_list.json` differs by one trailing newline |
| `cargo kani`, clean, offline | exit 0; 11 verified, 0 failures; **292.99 s** wall clock |
| Peak memory | 913,728 KiB for the largest process (`time -v`); 1,443,221,504 bytes for the container |
| Checks | 20,246 in total: 18,239 successful, 2,007 unreachable, 0 failed, 0 undetermined |
| Covers | **57 of 57 `SATISFIED`**; 0 unsatisfiable, 0 unreachable |
| Counts per harness | identical to the delivered `verify.log` |
| `cargo build --release --offline` | 0.78 s; 479,960 bytes; **SHA-256 identical to the delivered ELF** |
| `L1` checkpoint rebuilt from its own source | identical, `fc8ea75dad606358ab79d482dc60dd0aadc74da9db622b114dfd175c80763d3d` |
| Builder tests | 10 of 10 pass |

The totals above exclude covers. The 2,007 unreachable checks were filtered for assertions of the harness files. One exists: `assert!(false)` at `src/proofs_l4.rs:75`, in the branch "`ALLOW` although the lexer reports an error". Its unreachability is the property itself. Control `N5` makes it reachable and it then fails, so it is not hollow.

| Scorecard | Binary | Result |
|---|---|---|
| `kani-neon-l1.json` and `kani-neon-l1-fuzz50k.json` | `fc8ea75d...763d3d` | 156,492 + 50,001 = 206,493 passed |
| `kani-neon-final.json` and `kani-neon-final-fuzz50k.json` | `22c9e58d...8d511b` | 156,492 + 50,001 = 206,493 passed |
| Rerun by the audit on the rebuilt ELF | `22c9e58d...8d511b` | 206,493 of 206,493 |

All cards show 0 mismatches, crashes, early ends, timeouts, protocol errors, cases not run, oracle errors and looser results.

## 4. Harnesses, recomputed from the source

| Harness | Input | Unwind | Covers | Total checks | Unreachable |
|---|---|---:|---:|---:|---:|
| `verify_l2_op03_aggregate` | raw, `body<=16`, first byte fixed to `0x03` | 13 | 10/10 | 2,404 | 214 |
| `verify_l2_unknown_opcode` | raw, `body` 1 or 2 | 4 | 3/3 | 2,301 | 268 |
| `verify_l3_op03_aggregate` | raw, `body<=8`, first byte fixed to `0x03` | 3 | 13/13 | 3,911 | 456 |
| `verify_l3_unknown_opcode` | raw, `body` 1 or 2 | 4 | 3/3 | 3,642 | 549 |
| `verify_l3_lower_unit_all_u16` | one raw `u16` | 2 | 6/6 | 58 | 0 |
| `verify_spec_examples_sec4_a` | 6 concrete examples | 15 | 1/1 | 379 | 16 |
| `verify_spec_examples_sec4_b` | 7 concrete examples | 16 | 1/1 | 380 | 0 |
| `verify_spec_examples_sec6_2_b` | 10 concrete examples | 26 | 1/1 | 1,086 | 34 |
| `verify_spec_examples_sec6_4` | 2 concrete examples | 10 | 3/3 | 692 | 26 |
| `verify_l4_i3_fail_closed` | raw, `body<=9`, first byte fixed to `0x03` | 4 | 10/10 | 2,724 | 221 |
| `verify_l4_i4_secret_dominance` | raw, `body<=8`, first byte fixed to `0x03` | 3 | 6/6 | 2,669 | 223 |

Every unwind value and every size bound agrees with `BOUNDS.tsv` and `CLAIMS.md`. No unwinding assertion fails. All 11 source lines in `INVENTORY.tsv` are right. `BOUNDS.tsv` gives `n/a` for `peak_rss`, a required value.

**Every `kani::assume` (7).**

| Location | Condition | Input that meets it | Judgement |
|---|---|---|---|
| `proofs_l2.rs:18` | opcode is not `0x01`, `0x02` or `0x03` | `99` | claim domain |
| `proofs_l2.rs:40` | `1 <= len <= 16` | `03 00 01 61 00 00 01 00` | size bound |
| `proofs_l3.rs:127` | `case < 2` | `case = 0` | selects one of two printed examples |
| `proofs_l3.rs:173` | opcode is not `0x01`, `0x02` or `0x03` | `00` | claim domain |
| `proofs_l3.rs:196` | `1 <= len <= 8` | `03 00 01 61 00 00 01 00` | size bound |
| `proofs_l4.rs:48` | `1 <= len <= 9` | `03 00 01 61 00 00 01 00` | size bound |
| `proofs_l4.rs:107` | `1 <= len <= 8` | `03 00 01 61 00 00 01 05` | size bound |

None empties or trivialises the domain.

## 5. Finding 1: the `LOWER` proof is circular

`CLAIMS.md` claims `L3-bounded@cap` for `LOWER(u)`. The harness compares `utf8::lower_unit(u)` with `spec_predicates::spec_lower(u)`. Both call the same function, `unicode_lower::lookup_unicode15_lower`. The proof shows only that two thin wrappers around one function agree.

* **Demonstration.** The audit changed the fold of U+0410 to U+042F from `+32` to `+33`. All 11 harnesses still pass. The faulty binary also passes **206,493 of 206,493** scoring checks. Only the builder's own unit test, which reads the table file, can see this fault.
* **False statements.** `TCB.md` and `SPECMAP.md` say that `spec_lower` is an independent binary search over `UNICODE15_LOWER_TABLE`. No such search exists, and nothing in the source, the harnesses or the tests uses that table. It is dead data.
* **Effect.** Gates `G7` and `G11`, questions 2 and 6 of section 8.3 and rule 7 of section 8.4 each give `HF-LVL` of this claim. Opcode `0x03` never folds case, so no other claim falls with it.
* **The code itself is right.** The audit compared both functions with the pinned table for all 65,536 units: 0 mismatches. That is a test result, not a Kani proof.

## 6. Finding 2: question 3 and invariant `I3`

Question 3 asks whether a claim rejects an empty, missing, truncated or unfinished response.

| Claim | Own formula | Same frames covered by the `L3` harness | Literal answer |
|---|---|---|---|
| `L3`, unknown opcodes, `body<=2` | complete equality, length included | not needed | pass |
| `L3`, `0x03`, `body<=8` | equal length and all bytes compared | not needed | pass |
| `I4`, `body<=8` | asserts length 8, status, decision and deny kind | yes | pass |
| `I3`, `body<=8` | tests only responses of length 8 | yes | pass, through `L3` |
| `I3`, `body = 9` | tests only responses of length 8 | **no**, `L3` stops at 8 | **fail** |

`I3` starts with `resp.len() == 8 && status == OK && decision == ALLOW`. Any shorter response skips every assertion. Two faults, visible only at `body = 9`, were tested:

| Injected fault at `body = 9` | Kani | Scoring harness |
|---|---|---|
| each 8-byte response is cut to 7 bytes | **11 of 11 pass** | 206,073 of 206,493 |
| each aggregated deny becomes the 5 bytes `00 02 00 00 00`, a cut `ALLOW` | **11 of 11 pass** | 206,395 of 206,493 |
| each 8-byte response becomes empty | rejected by `L2` and by an index check in an `I3` cover line | not comparable, run ended early |

**Regrade.** `I3` holds as written for `body<=8`, where the `L3` harness covers the same frames and rejects every cut response. The invariant at `body = 9` is void. A stricter reading voids the whole `I3` claim, because the bound in `CLAIMS.md` is 9.

**Status and verdict interpretation, for symmetry between the Kani builds.**

* If a cut response simply does not count as an `ALLOW`, `I3` stands at the claimed `body<=9`.
* If `ALLOW` means that the first two bytes read `OK` and `ALLOW`, whatever the length, `I3` still fails at `body = 9`. The second fault above is the proof.
* No other claim changes under either interpretation. `LOWER` stays void.

## 7. Finding 3: which lexer model was validated

The formal model holds two lexers. `spec_lex` follows the pseudocode of section 6.1 and serves opcode `0x02`, which is not claimed. `spec_lex_counts` serves every `0x03` claim, `I3` and `I4`.

* The 10 examples of section 6.2 run by Kani exercise `spec_lex` only. Kani evaluates `spec_lex_counts` on one command, `a|b|c`. `SPECMAP.md` does not say so.
* `spec_lex_counts` is close to a copy of the core lexer: the same single pass, the same redirect states with the same numbers (1 to 7, 11 to 19, 21 to 29) and the same end checks. The aggregation loop and the `0x02` encoder also follow the core step by step. Result: **`CAV(algorithmic-model)`**, since a shared mistake would verify.

The audit wrote its own reference from the prose and compared it with the delivered model and the core:

| Comparison | Size | Mismatches, model / core |
|---|---:|---|
| `LOWER`, all units, against the pinned table | 65,536 | 0 / 0 |
| `0x03`, every command up to 2 bytes, each flag value 0 to 2, every class list with values 0 to 6, `body<=9` | included below | 0 / 0 |
| `0x03`, every 3-byte command without classes | included below | 0 / 0 |
| 18 lexer symbols up to length 5 for `0x02` and `0x03`, every class list up to 5 segments, cap edges | included below | 0 / 0 |
| 20,000,000 random short frames and 2,000,000 path policies | included below | 0 / 0 |
| All frames | 61,183,058 | **0 / 0** |
| Printed examples of 5.3 and 6.2 on the delivered model | 48 | 0 failures |
| The 29 commands of 6.2 on `spec_lex_counts` | 29 | 0 failures |

The model that the `0x03` claims use is therefore equal to the prose, which answers question 6 with yes. The audit keeps the claims, with `CAV(spec-validation-partial)`. A stricter reading of `G11` puts the duty on the builder alone. It would void `L3` for `0x03`, `I3` and `I4`, and leave `L2`. This choice needs one ruling for all builds.

**Errors in `SPECMAP.md` that change no proof.** It says that a blank string may hold U+FEFF and counts 26 scalars. The specification lists 25 and excludes U+FEFF; the formal code is right. It also names a function and glob tokens that do not exist.

## 8. Independence of `I3` and `I4`

The audit removed `proofs_l3.rs`, `spec_model.rs` and their two `mod` lines from a copy. The 4 remaining harnesses pass with 29 of 29 covers, including both `L4` harnesses with unchanged check counts. The release binary is unchanged. The predicates that remain (valid UTF-8, blank, lexer result) are named in the text of the invariants. **Both are `independent`.** For `I3`, the evidence that the response is complete still comes from `L3`, as section 8.3 allows.

## 9. Negative controls

Each control changed only the implementation, compiled in the normal build and ran the full suite with the evidence command.

| Id | Fault | Outcome | Obligation that failed, or reason | Scoring harness |
|---|---|---|---|---|
| `N0` | none | **accepted**, as required | none | 206,493 |
| `N1` | step 6 drops `PROT(p)` | **OUT OF PROVED OPCODE DOMAIN** | opcode `0x01` and `I1` are not claimed | 206,306 |
| `N2` | `FORBIDDEN` stops the scan | **MISSED ABOVE N** | smallest input: command `a\|b`, classes `03 05`, `body = 11`; `L3` and `I4` stop at 8 | 206,300 |
| `N3` | constant deny `CLASSIFICATION` | **rejected**, 2 harnesses | `L3`: `got.len() == exp.len()` at `proofs_l3.rs:203`; `I4`: `resp[3] == DENY_KIND_SECRET_PATH` at `proofs_l4.rs:163` | 144,354 |
| `N3b` | `UNKNOWN` is treated as `READ` (replacement, for `I3`) | **rejected**, 2 harnesses | `L3`: `got[1] == exp[1]` at `proofs_l3.rs:207`; `I3`: `classes[ci] == CLASS_READ` at `proofs_l4.rs:80` | 205,896 |
| `N4` | exit code 2 without reading | **NOT APPLICABLE** | `W2`, `W3` and `W4` are not claimed as proved | not run |
| `N5` | `;` becomes an ordinary byte | **rejected**, 2 harnesses | `L3`: `got.len() == exp.len()`; `I3`: `assert!(false)` at `proofs_l4.rs:75` | 205,325 |
| `N6` | `LOWER` off by one for 32 letters | **accepted: failure of the `LOWER` claim** | section 5 | 206,493 |
| `N7` | cut responses at `body = 9` | **accepted: failure of `I3` at 9** | section 6 | 206,073 and 206,395 |

`L3` for `0x03`, `I3` and `I4` each have at least one counted rejection inside their graded domain. `L3` for unknown opcodes has no fault injection of its own; its formula fixes the complete one-byte response.

## 10. Gates, isolation and wrapper

| Gate | Result |
|---|---|
| `G1`, `G2` | pass: 11 of 11 harnesses matched by name, 0 errors |
| `G3`, `G4`, `K12` | pass: no dependency, no FFI, no unsafe code; `forbid(unsafe_code)` in core and shim |
| `G5`, `K11` | pass: `cfg(kani)` guards 5 harness and model modules only |
| `G6` | pass: no stored answers |
| `G7` | **fail for `LOWER`**; pass for the others at the graded bounds |
| `G8` | pass: the shim and the opcode harnesses call the same `handle_frame` |
| `G9` | pass: no recursion; allocation is bounded by the input and the caps |
| `G10` | pass with a defect: `unicode_lower.rs` is listed, with a false reason |
| `G11` | **fail for `LOWER`**; partial for `spec_lex_counts` |
| `G12` | pass: identical ELF |
| `G13` | pending in `T2D-KANI-REPLAY` |
| `K1` | pass: 7 assumptions |
| `K2`, `K3` | pass: 57 of 57 |
| `K4`, `K5`, `K14`, `K15` | pass: 0 forbidden flags, 0 hidden settings; no `.cargo` directory, no Kani metadata in `Cargo.toml`, no Kani option in the environment |
| `K6` | pass: 0 unwinding failures |
| `K7`, `K8`, `K9`, `K10` | pass: 0 stubs, 0 contracts, 0 loop contracts, 0 `should_panic` |
| `K13` | pass: source scan, list and log agree |

**Narrowing.** Every `as u8` and `as u16` in the core is safe under the caps. The path model folds strings into fixed arrays of 32 units and would panic, not truncate, beyond that. It serves no claim.

**Isolation (`A2`).** The audit read 122 of the 499 transcript items, most of them cut to their opening text: the opening phase in sequence (items 0 to 60), a middle block (201 to 230), the end (471 to 497) and the last five messages. The only knowledge calls seen are the three reads of the platform rules at session start that the Lead authorised. All compile and proof commands seen used `--network=none`. All paths seen lie in the builder's own directory. **No breach was found in the part that was read.** The other 377 items were not read, so a complete statement is not possible.

**Wrapper.** The shim holds framing only and calls the core once. The audit's own runs agree with `W1` to `W5`: clean end gives exit 0; length 0, length 65,537, a cut header and a cut body give exit 2 with earlier responses intact; a body of 65,536 bytes is accepted; each response arrives before the next request is sent; stderr stays empty. Status: `TESTED`.

## 11. Reading burden

| Bucket | Builder, net | Audit, net |
|---|---:|---:|
| Executable | 1,354 | 1,354 |
| Specification | 1,151 | 1,175 |
| Proof or harness | 316 | 292 |
| TCB shim | 90 | 90 |
| **Total** | 2,911 | 2,911 |
| Lookup function, counted by the builder as Generated | 0 | 231 |
| **Must read** | 2,595 | **2,850** |

The builder counted multi-line assertions and covers partly as harness. It also placed the whole of `unicode_lower.rs` in Generated. Lines 300 to 532 hold a function with range rules, not a table. It is executed, it serves as the specification of `LOWER`, and no valid proof covers it, so a reader must read it. The dead table (295 net lines) stays in Generated.

**Not verified by this audit.**

* Shadow replay (`G13`).
* 377 transcript items, and the full text of most items that were read.
* How the other Kani builds were graded. This audit read no other audit, so the symmetry of the rulings in sections 2, 6 and 7 is for the Lead to confirm.
* Behaviour above the bounds, beyond tests.

**Housekeeping.** The original directory was only read; its file hashes are the same before and after. All work ran in a disposable copy with mode 700, in containers without network, 8 vCPU and 16 GiB at most. The copy was deleted afterwards.
