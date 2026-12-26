# Stage 3.5 Track 1 | Independent results audit

**REQUEST_CHANGES for reporting the raw classifications as final.** The frozen run is reproducible. Six Lean proof failures need a separate §3.8 ruling. Keep the original artefacts intact and use the per-cell rulings in `track1-audit.json` alongside them. There is no evidence of a checker accepting a forbidden mutant.

## Core and shim outcomes

The frozen driver counted 58/66 core semantic kills and 8/66 unresolved. The audit finds **64/66 semantic kills and 2/66 unresolved**. All 66 core K probes exclude the mutant response. A K result alone cannot earn a kill. The driver field `forbidden_by_contract` in the totals counts semantic kills, whereas the cell field records the independent contract decision.

| Build | Layer | N | Raw kills | Audit refusals | Audit kills | Unresolved | Tests caught | One name |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| verus-opus | core | 11 | 11 | 11 | 11 | 0 | 11 | 4 |
| verus-opus | shim | 1 | 0 | 0 | 0 | 0 | 1 | 1 |
| verus-astra | core | 11 | 11 | 11 | 11 | 0 | 10 | 10 |
| verus-astra | shim | 1 | 0 | 0 | 0 | 0 | 1 | 1 |
| verus-neon [V] | core | 11 | 11 | 11 | 11 | 0 | 8 | 8 |
| verus-neon [V] | shim | 1 | 0 | 0 | 0 | 0 | 1 | 1 |
| lean4-opus | core | 11 | 8 | 11 | 11 | 0 | 11 | 1 |
| lean4-opus | shim | 1 | 0 | 0 | 0 | 0 | 1 | 0 |
| lean4-astra [A] | core | 11 | 9 | 9 | 9 | 2 | 10 | 5 |
| lean4-astra [A] | shim | 1 | 0 | 0 | 0 | 0 | 1 | 0 |
| lean4-neon [N] | core | 11 | 8 | 11 | 11 | 0 | 10 | 5 |
| lean4-neon [N] | shim | 1 | 0 | 0 | 0 | 0 | 1 | 0 |
| Rust+Verus [V] | core | 33 | 33 | 33 | 33 | 0 | 29 | 22 |
| Rust+Verus [V] | shim | 3 | 0 | 0 | 0 | 0 | 3 | 3 |
| Lean 4 [N,A] | core | 33 | 25 | 31 | 31 | 2 | 31 | 11 |
| Lean 4 [N,A] | shim | 3 | 0 | 0 | 0 | 0 | 3 | 0 |
| overall [V,N,A] | core | 66 | 58 | 64 | 64 | 2 | 60 | 33 |
| overall [V,N,A] | shim | 6 | 0 | 0 | 0 | 0 | 6 | 3 |

[V] Verus Neon carries CAV(I1-hypothesis) and CAV(I2-allow-model). [N] Lean Neon carries I1(void). Stage 3 control X1 gave ALLOW for a relative path. I1 accepted it and L3 rejected it. [A] Lean Astra shares lexer definitions. All core rows carry CAV(algorithmic-model) and all shim rows carry CAV(TCB-shim).

All counts and rates come from `track1-audit.json`, recomputed from `run/track1.json`, individual `run/<arm>/<id>/cell.json` records and their logs. Each rate uses the row denominator N. Raw refusals equal raw kills for these rows. The supplementary probe is excluded throughout. All six M12 proofs passed and all six own suites caught the framing change. No exported contract covers W2. These are six escapes.

## Eight Lean rulings

The paths below are relative to the build. Log numbers refer to `run/<arm>/<id>/proof/verify.log`, with `rerun/proof/verify.log` for Astra. Every listed core module produced an olean in the official build and the audit replay. All eight K checks succeeded. The six refusals fail in unchanged proof code, with no resource error. The two Astra builds reached a deterministic limit at both 600 and 1200 second invocation budgets.

| Cell | Audit class | Exact diagnostic header | Grounds |
| :--- | :--- | :--- | :--- |
| lean4-opus M05 | SEMANTIC KILL | <code>Gate/Proof/Glob.lean:294:35: Application type mismatch: The argument</code> (log 23) | In runGlob_runs the proof of Runs still uses notSlash. The mutated star branch requires notLF. Line 300 repeats the mismatch for Within. Both are proofs of propositions. |
| lean4-opus M06 | SEMANTIC KILL | <code>Gate/Proof/Glob.lean:303:38: Application type mismatch: The argument</code> (log 23) | The induction hypothesis now starts from masks.getD 63 0. The question mark lemma requires notSlash. The argument at 303:42 also fails to prove Within. |
| lean4-opus M11 | SEMANTIC KILL | <code>Gate/Proof/L3.lean:493:2: unsolved goals</code> (log 25) | Dispatch uses ≥ 3 where the specification requires = 3. The L4 case split at 307:2 leaves an extra branch, hence “too many variable names provided” at 308:4. |
| lean4-astra [A] M01 | UNRESOLVED | <code>Gate/PathSecurity.lean:55:0: (deterministic) timeout at `whnf`, maximum number of heartbeats (200000) has been reached</code> (log 241) | Security.keyMono exhausts 200000 heartbeats on both attempts. The unsolved goal at Gate/Equivalence.lean:18:11 cannot override the limit. The later unknown constant follows the failed declaration. |
| lean4-astra [A] M02 | UNRESOLVED | <code>Gate/PathSecurity.lean:55:0: (deterministic) timeout at `whnf`, maximum number of heartbeats (200000) has been reached</code> (log 235) | Security.keyMono exhausts 200000 heartbeats on both attempts. The unsolved goal at Gate/Equivalence.lean:18:11 cannot override the limit. The later unknown constant follows the failed declaration. |
| lean4-neon [N] M01 | SEMANTIC KILL | <code>Gate/Proofs/L3.lean:88:18: Tactic `rewrite` failed: Did not find an occurrence of the pattern</code> (log 38) | The raw pKey check disappeared. Both branches use cKey. L4 also has unsolved goals and its simp tactic stalls at 226:14. |
| lean4-neon [N] M02 | SEMANTIC KILL | <code>Gate/Proofs/L3.lean:87:18: Tactic `rewrite` failed: Did not find an occurrence of the pattern</code> (log 37) | The canonical cKey check disappeared. Both branches use pKey. L4 also has unsolved goals and its simp tactic stalls at 226:14. |
| lean4-neon [N] M11 | SEMANTIC KILL | <code>Gate/Proofs/L3.lean:215:73: Tactic `rfl` failed: The left-hand side</code> (log 84) | Extending opcode 3 to ≥ 3 breaks definitional equality. Gate/Proofs/L2.lean:162:10 also reports “`simp` made no progress” and 176:8 has unsolved goals. |

[V] Verus Neon carries CAV(I1-hypothesis) and CAV(I2-allow-model). [N] Lean Neon carries I1(void). Stage 3 control X1 gave ALLOW for a relative path. I1 accepted it and L3 rejected it. [A] Lean Astra shares lexer definitions. All core rows carry CAV(algorithmic-model) and all shim rows carry CAV(TCB-shim).

The Opus M05 and M06 mismatches concern terms proving propositions inside `runGlob_runs`. The core itself type checks. The frozen recogniser in `run_track1.py` looks for logical symbols in the expected type and misses the named predicates Runs and Within. It also misses the quoted tactic name in `` `simp` made no progress `` and the secondary naming diagnostic on Opus M11. An unrecognised diagnostic takes precedence over recognised obligations. The Opus M05 and M06 records contain null excerpts and empty obligation lists. The diagnostic review in the companion supplies those missing excerpts. M12 uses the explicit no-contract exception in §4.2.

## Without L3

| Build | N | Raw refusals | Audit refusals | Pass | Unresolved | K labels | Valid labels | Refused + label | Refused + valid |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| verus-opus | 11 | 11 | 11 | 0 | 0 | 10 | 10 | 10 | 10 |
| verus-astra | 11 | 10 | 10 | 1 | 0 | 10 | 10 | 10 | 10 |
| verus-neon [V] | 11 | 10 | 10 | 0 | 1 | 10 | 10 | 9 | 9 |
| lean4-opus | 11 | 6 | 9 | 2 | 0 | 8 | 8 | 8 | 8 |
| lean4-astra [A] | 11 | 9 | 9 | 0 | 2 | 8 | 8 | 6 | 6 |
| lean4-neon [N] | 11 | 8 | 11 | 0 | 0 | 8 | 3 | 8 | 3 |
| Rust+Verus [V] | 33 | 31 | 31 | 1 | 1 | 30 | 30 | 29 | 29 |
| Lean 4 [N,A] | 33 | 23 | 29 | 2 | 2 | 24 | 19 | 22 | 17 |
| overall [V,N,A] | 66 | 54 | 60 | 3 | 3 | 54 | 49 | 51 | 46 |

[V] Verus Neon carries CAV(I1-hypothesis) and CAV(I2-allow-model). [N] Lean Neon carries I1(void). Stage 3 control X1 gave ALLOW for a relative path. I1 accepted it and L3 rejected it. [A] Lean Astra shares lexer definitions. All core rows carry CAV(algorithmic-model) and all shim rows carry CAV(TCB-shim).

K labels count witnesses forbidden by a stripped contract, including the restricted I1 theorem. Valid labels exclude the five void claims. The last two columns require a refusal as well. The raw totals of 54 refusals and 54 positive labels describe different sets. The audit finds 60 refusals, 3 passes and 3 limits. A broken proof without a contradictory witness earns no credit.

* Verus Astra M11 and Lean Opus M03 and M04 passed without L3. None has an invariant contradiction. No arm has one for M11.
* Each Verus M03 and M04 earns ALLOW-char only. On Verus Neon the predicate is `eval_allows_prim`. Under the stricter Stage 3 reading I2 is not independent. The stripped M04 log records both a failed postcondition at `core/path_policy.rs:543:9` and an rlimit at `331:5` on both attempts. The limit governs the stripped proof. The full proof refused.
* Verus Neon M01, M02, M05b, M06 and M07b invoke `theorem_i1_protected_dominance` under its extra precheck hypothesis. The `handle_frame` postcondition closes the gap. A bare I1 label in the driver omits that distinction. The corresponding Lean Neon labels are I1(void). The five witnesses fall inside the restricted domain, so only L3 receives primary credit. Nothing here rehabilitates the claim.
* M05b and M07b supply the additional I1 witnesses. M08 and M09 use I3, M10 uses I4. The stripped Astra limits remain unresolved for M01 and M02 even though I1 excludes the witnesses.

## Shared lexer and evaluated examples

| Lean Astra [A] | Archived proof | Contract | Examples | Own tests | Class |
|:---|:---|:---|:---|:---|:---|
| M08 | Gate.Bridge refused at 74:8 | K excludes | Passed | Caught | SEMANTIC KILL |
| M08-S | Gate.Lexer refused | E permits | Blocked initially, wire35 fails after repair | Caught | BRITTLE KILL |

[A] M08 forks the shared definition. M08-S changes implementation and model together. The original error at `Gate/Lexer.lean:19:36` also blocks the supplementary K dependencies. The patch in `repairs/lean4-astra/M08-S.patch` changes only the proof of redirBound. The repaired full build fails only at `Gate/Examples.lean:147:0` where wire35 did not evaluate to true. The separate theorem build excludes only that example module. The frozen check lists five exported claims. A further clean build retained every original CheckAxioms query except the example references. All 17 remaining modules passed the build and leanchecker. All 51 axiom listings matched D0 and used only propext, Classical.choice and Quot.sound. Sources are the M08-S proof and repair logs and the companion's extended check.

## Own tests and §9.2

Of 60 core catches, **33 had one reported failing test name** (Verus 22/29, Lean 11/31). The misses were Verus Astra M02, Verus Neon M02, M09 and M10, Lean Astra M02 and Lean Neon M02. Three shim catches had one name. The denominator for the core catch rate remains 66.

A single name need not mean a single failing input. In `tests/spec_tests.out` for Verus Opus M02, M09 and M10, the fuzz label groups 453, 1956 and 83 failures. The Lean Opus M10 aggregate group in `tests/test_gate.out` reports 190 mismatches. Some executables stop on the first assertion. The number of catches that depend on exactly one individual input is not measured.

## Replay and integrity

| Build | Independent full cell replays |
| :--- | :--- |
| verus-opus | M03, M08, M12 |
| verus-astra | M08, M10, M12 |
| verus-neon [V] | M04, M08, M12 |
| lean4-opus | M03, M05, M06, M08, M11, M12 |
| lean4-astra [A] | M01, M02, M08, M08-S, M10, M12 |
| lean4-neon [N] | M01, M02, M03, M08, M11, M12 |

[V] Verus Neon carries CAV(I1-hypothesis) and CAV(I2-allow-model). [N] Lean Neon carries I1(void). Stage 3 control X1 gave ALLOW for a relative path. I1 accepted it and L3 rejected it. [A] Lean Astra shares lexer definitions. All core rows carry CAV(algorithmic-model) and all shim rows carry CAV(TCB-shim).

All 27 replays agreed with the frozen driver on classifications, contracts, gates, stripped outcomes and test results. The 27 disposable replays comprised all 15 other outcomes and 12 semantic kills. Each replay used the frozen cell procedure on a fresh digest-checked copy with an empty proof cache, clean patch application and reversion, equivalence gate, archived verification, applicable contract probes, stripped verification and own tests. Timing and memory use are observations, outside the agreement test. The companion records the comparisons and diagnostic locations. A preliminary selection used the arm summary instead of the cell list and stopped before execution. During the parallel audit, two Lean Astra K probes requested the same container name. M08 could not start that probe. The incomplete attempt was excluded and the entire cell repeated in a separate process. Use separate processes or serialise probes within each arm to prevent recurrence.

All 251 files in P6 and the 15 P1 files matched. So did the ordered digest of 72 Stage 1.5 patches, six D0 trees and graded binaries, three image IDs and OCI digests, and the scoring image ID. The P1 record was hashed before and after the audit. Its contents were checked against the protocol. No independent earlier hash of that record was supplied.

The six arm records and 73 individual records match the combined file and the outcome lines in `run_official.log`. Every §4.1 field exists, with the excerpt caveat above. All 12 D0 runs passed proof, tests, Q1 and Q4 with the pinned tree and ELF. The six negative controls rejected wrong responses. Q1 passed 12/12 per cell. Q2 matched 200000 frames each, including exit 2 on M12. For Q3 the response digests agree across all six builds for every id, including M08-S against M08. Q4 belongs to D0. Q5 matched all 4068 directed frames for each of the seven applicable cells.

| Source | SHA-256 |
| :--- | :--- |
| STAGE35_PROTOCOL.md | 99722a5746cfb243aaa33c73465862364a795207d8f7ecefa1772b1ed3bdb3e9 |
| P1_hashes.json | 3243820f32f71da52ae6035f2c6bb1dd83a0f5b0602e826c2d83f7dbc53e5355 |
| P6_MANIFEST.json | d0ee8c017953397e601b6788da0807288d539db249ed1e48c557e63c2ed35ee3 |
| run/track1.json | 05740f75ab3a433ec8d0438f9c65627251aaa9b73dff6d801466021932186dc1 |
| run_official.log | 4fe666586e6c03d348efc0fb330c0095f84b5d64759e08c6cae82b4a8b172d12 |

All audit scratch copies were removed. The final container check found zero Track 1 containers, including stopped ones. Frozen inputs and results matched on the final check.

## Limits and recommendation

One build per cell and a small source-informed catalogue describe only these builds. A defect shared by the algorithm and model can survive. The audit sampled execution and checked all records. It did not rebuild the historical D0 runs or establish that every failing suite continued past its first error.

Retain both sets of counts, include the missing proof excerpts and label the Verus Neon I1 source in the reporting layer. Keep the two heartbeat limits unresolved. Preserve the frozen driver and add regression cases for these diagnostics before reusing its classifier.
