VERDICT: REQUEST_CHANGES

The retained evidence supports all 36 scores. Round 2 finding 2 is closed. The original examples for finding 1 now fail as intended. Q2 still accepts incorrect evidence.

## Findings

1. **High. The wrong Q2 inputs can score.** `mutations/gate_check.py:70-82` checks the ELF digest and suite names but skips the input identity. On Neon M08 A, changing only the heavy fuzz seed from 20261222 to 1 still scored 36 cells. So did changing only the base held-out digest to 64 zeros. Both runs exited 0 with no invalid cells. Check each seed and iteration count against `mutations/run_cells.py:108` and the base digest against the Stage 4 pin.
2. **Medium. Unchecked Q2 summaries reach the matrix.** `mutations/gate_check.py:70-80,91-92` and `mutations/classify_cells.py:125-126,164,187`. An extra saved run with zero passes and 12,345 mismatches changed Neon M08 from 1,626 to 13,971 mismatches. No raw file changed. A heavy fuzz exit code of 2 also passed. So did four empty suite objects in Opus M08 A's base summary. Require exactly the two runs and the producer's full suite fields. Check each exit against its pass flag. Derive matrix totals from validated data only.
3. **Medium. Negative mismatches count as a violation.** `mutations/gate_check.py:84-99`. I set each Neon M08 A mismatch count to −1 in the raw cards and saved summaries. I balanced each sum with protocol errors. The classifier counted the cell with −5 mismatches. The same substitution with zero mismatches failed. Require nonnegative integer counters and a positive mismatch total.

## T1

I read the checker, producer and classifier against protocol §9.1. Both callers use the same check. The recorded producer and checker digests match. All 72 mutant ELFs match their cell and matrix hashes. All 56 gate variants match their ELFs. All 112 raw cards match their candidate and expected fuzz settings. All 56 base cards match the held-out pin.

The 50-crash exception fits the evidence. All 40 partial suites were on unofficial A variants with a named own-witness trap. Each had 50 crashes, one fewer case than scheduled and positive notRun. Each B started after A ended. All 36 official runs covered 206,493 cases with positive mismatches. M12 recorded one crash per suite on each arm without skipping cases.

## T2

I ran the copied classifier 22 times with its data root redirected. The clean output equalled the published JSON. Fifteen edits failed. They covered missing or wrong Q5 on Neon A and Opus B, missing Opus A Q5, missing or failed Q1, false Q2 success, single and paired stale hashes, overlapping times, a wrong candidate digest, 49 crashes on partial A, a 50-crash partial official suite and zero mismatches. The six accepted edits are above. Each returned 0 with 36 cells and no invalid entries. The temporary directory was removed.

## T3

All 36 unique keys match the round 1 audit on both passes, outcome, three attributions and release flag. All arm and aggregate totals match. Core caught 32/33. Only Neon M02 escaped. Shim caught 3/3. Neither had unresolved cells. Contract, pkg/verify, unit and release totals were 20, 20, 27, 20 for core and 0, 1, 3, 0 for shim.

## T4

Section 6 matches all 36 entries and five summary rows. A counted 16 times and B counted 20 times. Official M08 matched 190/190 on all arms. Opus A trapped 40 times and Astra A trapped 36 times. Per-suite mismatch counts agree across arms. Neon M02 passed 22 core and six shim tests in both passes. The retained supplementary and QX records support trial 1,233, the alternate 22/33 property count and zero disagreements over 72,000 frames per mutant.

## Limits

I replayed the classifier checks. I did not build, rerun private gate-bench, repeat the trial sweep or QX, or inspect other stages. I excluded report placeholders. No test changed executable logic or forged an ELF.

VERDICT: REQUEST_CHANGES
