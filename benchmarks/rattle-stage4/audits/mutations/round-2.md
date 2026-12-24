VERDICT: REQUEST_CHANGES

The 36 scores stand. Round 1 finding 2 is closed. Finding 1 has the missing evidence, but the classifier still accepts its removal.

## Findings

1. **High. Missing or failed checks can score.** `mutations/classify_cells.py:173-184,207` trusts the saved verdicts. Deleting Neon M08 A.Q5 produced exit 0, an empty invalid list and a null matrix Q5. Changing it to 189 matches and one wrong answer also passed. Deleting Opus M08 A.Q5 passed with B alone. The same gap affects Q1 and Q2. Recompute each required check from the sequential evidence. Require A even when B counts. Reject inconsistent summaries. At `mutations/equivalence_gate.py:75-80`, require the complete Q5 set and actual Q2 violations. A positive frame count and a failed suite alone cannot establish either.
2. **Medium. Stale ELF records can score.** `mutations/classify_cells.py:163,173-177` compares two stored digests. Setting both Neon M08 A hashes to 64 zeros left the real ELF unchanged. Classification returned 0 with no invalid cells. Hash each retained gate binary at classification and compare it to both records. The producer already checks the files at gate time.

## R1

I read the full driver. Both check and release build must pass for A and B in the classifier at lines 159-162. The driver runs A to completion before starting B. All observed B selections had named exit-101 traps. The own-witness branch at `mutations/equivalence_gate.py:86` tests the trap text alone. Check exit 101 and absent output there too.

I ran the copied classifier in one temporary directory. The untouched control passed. A single changed hash, a false or absent official Q5 flag, and overlapping times each failed. With flags intact, removing A.Q1, setting it to 11/12 with exit 1, or marking both Q2 runs successful while retaining the counts each passed on Neon M08. The classifier reads earlier witness results and compares only Q2 passed counts. The directory was removed.

## R2

The driver digest matches. All 36 keys are unique. Both builds and checks succeeded in each cell. All 72 ELF hashes match the cell files. All 56 sequential records match the binaries and Q2 log hashes. A was official 16 times. All 20 B starts followed A completion by at least 829,348 ns.

Each official witness log shows 12/12. Each official Q2 covers 206,493 cases in five suites with at least three mismatches. None had skipped cases, oracle errors or timeouts. Counts agree across arms per mutant. Neon M08 A matched 190/190. Opus A matched 150 with 40 named traps. Astra A matched 154 with 36 named traps. Both B variants matched 190/190.

## R3

I sent 90 independent frames per variant using `printf zebra`, two opcodes, three redirect forms, three spacings and five targets. Neon A matched all 90. Astra A matched 54 and trapped 36 times at `core/lex.blood:20` with exit 101 and no response. Astra B then matched all 90. Both official variants preserved baseline rejection of `/dev/nullX`, consumed `/dev/null` and accepted `/demo/out`, `/dev/nul` and an absent target.

## R4

All 36 rows match round 1 on both passes, outcome, three attribution flags and release trap. All per-arm and aggregate totals match. Core caught 32/33. Only Neon M02 escaped. Shim caught 3/3. Neither part had unresolved cells. Contract, pkg/verify, unit and release counts were 20, 20, 27, 20 for core and 0, 1, 3, 0 for shim.

## R5

Section 6 matches on all 36 entries and five summary rows. Neon M02 passed 28 tests. Seed 4001 uses 500 trials. S2 records the first failure at 1,233. The alternate sites account for the hypothetical increase from 20 to 22. QX records zero disagreements over 72,000 frames per mutant. Section 7.1 reports Blood at sampled L1 with 32/33 and 3/3. No dynamic catch is called a proof.

## Limits

I checked retained records. I did not rebuild, run private gate-bench, repeat QX or the trial sweep, or inspect other stages. Fresh Q5 covered Neon and Astra. The benchmark and audit placeholders remain outside scope.

VERDICT: REQUEST_CHANGES
