VERDICT: REQUEST_CHANGES

All 36 classifications, attributions and release flags agree. The original run does not satisfy the contracted-first equivalence procedure. Independent probes confirm the intended behavior. No score change is indicated.

## Findings

1. **High · Missing contracted Q5 evidence.** `mutations/extra_equivalence.py:112` always selects M08-B. `mutations/classify_cells.py:170-173` accepts Q1 and Q2 alone. Neon has no release trap. Its official variant is A at `mutations/mutation-matrix.json:4178`. The recorded 190 B frames cannot establish Q5 on A. Opus and Astra also lack the initial A probe required by `STAGE4_BLOOD_PROTOCOL.md:281-282`. Run Q5 on A, retain any named trap, then gate on the official variant. Bind the results to the ELF hashes and reject missing or failed Q5 evidence.
2. **Medium · Equivalence order.** `mutations/run_cells.py:147-148,162-163` races both witness and private runs. For example, Neon M08-B finished testing before A (`mutations/logs/blood-neon/M08-B/steps.txt:5` and the A counterpart). B witness logs predate A in 24 cells by modification time. Timestamps show completion order only. The driver has no A-first dependency. Sequence the gates on the retained binaries and record the order required at protocol line 281. No test or patch change is needed.

## P1. Patch fidelity

I read all 36 diffs in full. Each applied exactly to Final. The author edits reproduced them. Only the implementation changed. Tests, manifests, clauses and pkg/verify stayed intact. All three package hashes match the pin.

M01 and M02 duplicate the correct operand for the bug. Later policy checks still use the canonical key. M03 and M04 change only the two allowlist results. M05 and M06 change the single star and question mark at token or mask creation. Double star excludes LF and crosses slash. M07 changes only U+0130 in the shared fold. M08 preserves the boundary and descriptor checks. M09 falls through like READ. M10 skips SECRET only during approval. M11 keeps zero unknown. M12 changes only clean EOF.

Site choice matters. Neon’s reference uses the production tokenizer (`core/verify_pbt_tests.blood:148`). Moving M05/M06 to the matcher at `core/glob.blood:99,105` adds a pkg/verify catch to each unit catch. I confirmed this on fresh stripped copies. The supplied S1 used A only. Both alternatives remain CAUGHT and are excluded. Opus M01 at the caller (`core/path.blood:189`) could hide the raw key from the postcondition at line 166. The chosen line 169 preserves that check. Substituting the raw key for the entire canonical argument in M02 would also change later rules. I found no need to change a counted site.

## P2. Stripping and controls

I reconstructed all 78 trees and matched their recorded digests. An independent line and brace scan reproduced the stripped files byte for byte. No clause remained. Opus lost 32 clauses, Astra 38 and Neon 41 per tree. Both packages were covered. All six baseline logs show five successful commands and 206,493/206,493 checks. Both baselines finished before each arm’s mutants.

## P3. Equivalence

Both builds and checks succeeded throughout. I matched the release files to the cell and private-run hashes. On all 36 official variants Q1 gave 12/12 and Q2 showed real mismatches. All official runs covered 206,493 checks. M12’s exit 2 explains its framing failures. The 20 release flags have exit 101, a missing response and a named postcondition failure. These are Opus M01–04 and M07–10, Astra M03–04 and M07–11, and Neon M03–04, M07, M09–10. The other 16 use A.

I replayed all 12 witnesses on both variants of every mutant. I also sent 90 separate M08 requests per variant and arm. They covered two opcodes, three redirect forms, three spacings and five targets. Neon A, Opus B and Astra B each matched 90/90. All rejected /dev/nullX, consumed /dev/null, resumed at /demo/out and /dev/nul, and accepted an absent target. Opus A trapped on 40 requests and Astra A on 36. The rest matched. I checked boundary errors against the baselines. My initial expectations missed the distinct &> error and Opus’s strict progress check on a bare redirect. Corrected expectations matched all probes. These audit results supplement the missing original evidence.

## P4. Independent classification

Before opening the matrix or classifier I parsed command exits, complete test summaries, failure headers, named violations, witnesses and private suites. I used contract precedence and mapped each failure to its source test. All 107 B failures agree individually. Direct verify.property, verify.compare and verify.spec calls count as pkg/verify. Astra’s deterministic vector loop and wrapper assertions count as units. Neon’s generated wrapper test counts as pkg/verify. All A and B failing names and trap locations agree. No complete replay token was visible. Neon M12-B `test_shim.log:19` truncates it to `bt1_10_shim_w` at seed 8001, trial 1.

## P5. Escape and execution integrity

Neon M02 passed 22 core and six shim tests twice, on A and B, in both the archive and rebuild. Its witness allows /demo/x/../dev/tty. The private runs disagree with the mutant on 299 checks. The mutant feeds the raw spelling into both checks at `core/path_policy.blood:343-348`. Lines 311-321 check output shape. The decision model sees flags after their computation. The examples at `core/unit_tests.blood:239-243,263` miss canonical-only protection. The property at `core/verify_pbt_tests.blood:287-342` checks both spellings but samples only 500 trials. S2 reports the first failure at 1,233.

No unresolved cells or pass anomalies occurred. Every picked test executed. No skips, refusals, timeout exits or cached verdict messages appeared. Test counts match declarations. Fresh copies had no build state and verdict caching was disabled. Interrupted private suites on trapping A releases were excluded from official equivalence.

## P6. Fresh reruns

I ran check, release build and both test commands serially in the pinned image under the brief’s limits. Each row gives failing tests on A and B. All 14 SHA-256 hashes, failure sets, trap sites and outcomes matched.

| Arm | Cell | A | B | Outcome |
|---|---|---:|---:|---|
| Neon | M02 | 0 | 0 | ESCAPE |
| Neon | M08 | 1 | 1 | CAUGHT |
| Astra | M08 | 3 | 1 | CAUGHT |
| Opus | M08 | 9 | 8 | CAUGHT |
| Neon | M12 | 4 | 4 | CAUGHT |
| Astra | M12 | 4 | 4 | CAUGHT |
| Opus | M12 | 3 | 3 | CAUGHT |

## P7. Totals

| Part | Arm | Cells | Caught | Escape | Unresolved | Contract | pkg/verify | Unit | Release trap |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Core | Opus | 11 | 11 | 0 | 0 | 8 | 10 | 9 | 8 |
| Core | Astra | 11 | 11 | 0 | 0 | 7 | 7 | 10 | 7 |
| Core | Neon | 11 | 10 | 1 | 0 | 5 | 3 | 8 | 5 |
| Core | All | 33 | 32 | 1 | 0 | 20 | 20 | 27 | 20 |
| Shim | Opus | 1 | 1 | 0 | 0 | 0 | 0 | 1 | 0 |
| Shim | Astra | 1 | 1 | 0 | 0 | 0 | 0 | 1 | 0 |
| Shim | Neon | 1 | 1 | 0 | 0 | 0 | 1 | 1 | 0 |
| Shim | All | 3 | 3 | 0 | 0 | 0 | 1 | 3 | 0 |

Mechanisms overlap. No contract-only catches occurred. M12 is a targeted wrapper probe. These are dynamic or sampled L1 results. Test titles do not establish unbounded guarantees.

## Limits

I did not rebuild the other 29 cells or baselines, repeat private gate-bench, QX or the extended S2 trial sweep, or inspect other stages’ results. I checked their applicable Wave 3 records. Cache history cannot be established from logs alone. In audit.json, rerun denotes a fresh counted A/B rebuild. Agreement concerns the row values. The procedural findings remain open.

VERDICT: REQUEST_CHANGES
