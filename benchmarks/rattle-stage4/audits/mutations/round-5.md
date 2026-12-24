VERDICT: REQUEST_CHANGES

The retained matrix is correct. Two accidents can still change the numbers in a newly generated matrix.

## Findings

1. **Blocking, high. A stale timeout code removes the only escape.** `mutations/classify_cells.py:107-108,122-130,152-161`. I changed only `B.steps.test_core.rc` from 0 to 124 in a copy of `mutations/cells/blood-neon-M02.json:154`. The hashed `logs/blood-neon/M02-B/steps.txt:4` still showed exit 0 in 2.25 s. The test log showed 22 passes. The classifier returned 0 with no invalid entries. Neon M02 changed from ESCAPE to UNRESOLVED. Core escapes fell from one to zero. The classifier checks the hash of the step log but trusts a conflicting copy of the exit code. Compare the recorded steps with the raw step log before applying the timeout exception. Keep genuine 124 timeouts eligible under §9.1.

2. **Blocking, high. Rejected logs still count in the published files.** `mutations/classify_cells.py:125-128,232-244,273-302`. Both round 4 accidents now return 1. Both still write a complete 36-row JSON matrix and an unqualified Markdown scorecard. Replacing Neon M02-B's core log with M01-B's changes the Markdown row to CAUGHT V+U. Core catches rise to 33, property catches to 21 and unit catches to 28. Cutting M01-B after line 7 drops unit catches to 26. JSON lists errors but includes the same bad totals. Markdown gives no warning. A reader of that file alone gets a false score. Stop before emitting scored rows or totals when validation fails. Check both output files in the negative tests.

## F1

Detection is fixed for both round 4 cases. Publication is still open. I ran ten classifier invocations on fresh copies with `STAGE4_MUT` and two CPUs. I removed both generated matrix files from each copy before running. Clean JSON matched byte for byte. The seven-line cut also failed with a matching file digest. This isolates the summary check.

Missing and stale step logs, a missing strip record and a run 1 cell record all returned 1. The old record raised a missing `files` key error. An identical duplicate gate row had no effect. The conflicting timeout was accepted.

## F2

All 36 unique pairs match the first audit on both passes, outcome, three mechanisms and release trap. All per-arm and combined part totals match. Both runs agree on ELF hashes, failing tests, outcomes and attributions. I checked 156 test logs per run against raw steps, inventories and failure lists. All agreed.

Core caught 32/33. Only Neon M02 escaped. Shim caught 3/3. Neither had unresolved cells. Contract, property, unit and release counts were 20, 20, 27, 20 for core and 0, 1, 3, 0 for shim.

## F3

Section 1 points 3 to 5, the 36 entries and five totals rows in §6, and the Blood row in §7.1 agree. Claims stay at L1. All 20 contract catches also had a test catch and release exit 101. Neon M02 passed 22 core and six shim tests per pass. The source and supplementary records support seed 4001, 500 trials, the failure at trial 1,233 and the alternate property count of 22/33.

A counted 16 times and B counted 20 times. Official witnesses passed 12/12. All official cards showed mismatches. The five suite failure counts matched across arms and against stripped results. Official M08 matched 190/190 per arm. Opus A trapped 40 times and Astra A 36 times. QX recorded zero disagreements over 72,000 frames per mutant.

## Limits

I replayed Q1, the individual witnesses and Q5 through the classifier. I read retained private scorecards and supplementary results. I did not build, run private gate-bench, repeat QX or supplementary probes, inspect other stages or assess placeholders. I removed the disposable directory.

VERDICT: REQUEST_CHANGES
