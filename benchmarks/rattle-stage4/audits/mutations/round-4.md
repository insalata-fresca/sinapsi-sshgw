VERDICT: REQUEST_CHANGES

The retained results agree. All three round 3 findings are closed. Two single-file accidents still changed the score without an invalid cell.

## Findings

1. **Blocking, high. A misplaced test log erases the only escape.** `mutations/classify_cells.py:109-119,175-193`. I copied Neon M01-B's `test_core.log` over Neon M02-B's. The recorded M02-B exit was still 0 (`mutations/cells/blood-neon-M02.json:142-143`). The classifier recorded the conflict in `broken` but counted the failures anyway. It returned 0 with 36 cells and no invalid entries. M02 became CAUGHT with `pass_b_only`. Core catches rose from 32 to 33, property catches from 20 to 21 and unit catches from 27 to 28.
2. **Blocking, high. A truncated log loses a unit attribution.** `mutations/classify_cells.py:96-100,109-122,185-193`. I kept only lines 1 to 7 of `mutations/logs/blood-neon/M01-B/test_core.log`. This retained the property failure but lost the unit failure and summary. The classifier returned 0 with 36 cells and no invalid entries. It marked B RESOLVED and reduced core unit catches from 27 to 26.

Validate each package log before pooling failures. For exits 0 and 1, require a complete summary consistent with the exit, test inventory and parsed failures. Reject contradictory or incomplete evidence. Preserve §9.1 precedence for a valid failure in one package and a genuine timeout in the other.

## F1

I ran the copied classifier 11 times on two CPUs. Only data paths changed. The clean output matched the published JSON. All 156 original test logs had consistent summaries and exit codes.

All six round 3 edits returned 1 and invalidated the target. These were the wrong heavy seed, wrong held-out digest, extra run, exit 2, four empty suite objects and five balanced negative mismatches with matching summaries. Wrong heavy iterations and a missing first-run heavy card also returned 1. The two log accidents above returned 0.

I checked 268 raw cards against the retained ELF hashes, input settings and saved suite summaries. The gate checks the header, nonnegative integer counts, summary and positive official mismatch total. The matrix reads raw counts.

## F2

All 36 unique arm and mutant pairs matched the first audit on both passes, outcome, three attributions and release trap. All per-arm and aggregate totals matched. Core caught 32/33. Only Neon M02 escaped. Shim caught 3/3. Neither had unresolved cells. Contract, property, unit and release counts were 20, 20, 27, 20 for core and 0, 1, 3, 0 for shim.

## F3

Section 1 points 3 to 5, all 36 entries and five summary rows in §6, and the Blood row in §7.1 agree. The claims stay at L1. All 20 contract catches also had a test catch and exit 101 in release. Neon M02 passed 22 core and six shim tests in each pass. The supplementary records support trial 1,233 at seed 4001 and the alternate 22/33 property count.

A counted 16 times and B counted 20 times. Official witnesses were 12/12. Stripped failure counts matched across arms in all five suites. Official M08 matched 190/190 per arm. Opus A trapped 40 times and Astra A trapped 36 times. QX recorded zero disagreements over 72,000 frames per mutant.

## Limits

I replayed the classifier, including Q1 and Q5. I did not build, run private gate-bench, repeat QX or the supplementary probes, inspect other stages or assess placeholders. The disposable copy was removed.

VERDICT: REQUEST_CHANGES
