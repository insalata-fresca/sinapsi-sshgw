VERDICT: APPROVE

No blocking finding. The retained evidence supports all 36 cells. No damaged input produced a new score in my tests.

## Findings

1. **Note, medium.** `mutations/classify_cells.py:210–216` and `mutations/seal.py:35`. I kept the first 100 bytes of the seal with both published outputs present. JSON decoding failed before the exception handler. Exit was 1. Both old files remained byte-identical, without a REFUSED message. This risks stale display. It did not score damaged evidence under the brief's pipeline criterion. Move seal validation inside the handler. Test a truncated seal with old outputs present.
2. **Note, low.** `DEVIATIONS.md:10` cites `replay/bench93.log` for the initial refusal. That log now records the successful rounds. The refusal at load 15.23 is in `replay/bench93-attempt-load1.log:1`. Correct the pointer. D1 and the accepted results stand.

## F1

Both round 5 reproductions are closed. I used STAGE4_MUT on fresh copies with both old outputs present. The original seal and a fresh seal each reproduced both clean outputs byte for byte. I tested each accident after sealing and before running seal.py again.

- Neon M02 B test_core exit 124 contradicted steps.txt. The resealed copy failed on that mismatch.
- I copied Neon M01 B test_core.log over M02 B and removed M03 B steps.txt. Both outputs disappeared.
- I also changed Neon M02 A's witness status, cut Astra M08 B's gate fuzz50k card to 100 bytes, cut 10 bytes from Opus M01 B's step log, changed Neon M02 A's gate fuzz seed to 1, cut 50 bytes from the Neon M02 record and removed Astra M08 B's ELF.

All 16 damaged evidence runs printed REFUSED, exited 1 and left neither output. The separate seal test is note 1. Regenerating that seal over intact evidence reproduced the originals.

## F2

Both matrix files have SHA-256 `61d96cc016aa949a094c9ecb6af5d239debe70c2c55107f6c0e787b872c63733`. All 36 unique arm and mutant pairs match the first audit's audit.json on both passes, outcome, three mechanisms and release trap. I recounted totals by arm and part. I matched 492 failure occurrences across both runs to log titles and counts. Each variant has distinct, ordered run times and matching ELF hashes in both records and their scorecards.

| Part | Caught | Escape | Unresolved | Contract | pkg/verify | Unit | Release trap |
|---|---:|---:|---:|---:|---:|---:|---:|
| Core | 32/33 | 1 | 0 | 20 | 20 | 27 | 20 |
| Shim | 3/3 | 0 | 0 | 0 | 1 | 3 | 0 |

## F3

Sections 1.3–1.5 (numbered results), 6 and the Blood row in 7.1 agree at sampled L1. All 20 contract catches also failed stripped tests and exited 101 on their release witness. Neon M02 alone escaped all 28 tests. The seed-4001 property checks both spellings. The supplementary record shows 500 trials passing and trial 1,233 failing at all three larger budgets. The alternate M05 and M06 sites add two property catches outside the matrix.

All official variants passed 12 witnesses and had private mismatches. All five suite failure counts agree across arms per mutant. The gate used 16 A and 20 B variants. Each official M08 matched 190 frames. Contracted Opus and Astra trapped on 40 and 36. The supplementary record reports zero disagreements on 72,000 frames.

## F4

I recomputed both tables from all 45 round files. Each binary had 308,385 timed responses and zero failures. All five rotations, timestamps and endpoint loads match the attempts and D1. Loads ranged from 5.16 to 6.80, below 8. The three delivered ELF hashes match elf_stats and the Wave 2 audits. All five Stage 3 streaming medians and percentage changes agree.

Astra and Rust overlap in streaming and path p50. Opus and Neon overlap in streaming at 0.59 and 0.55 times Rust. The lowest Blood streaming minimum exceeds the highest Go, Rattle, Verus or Lean maximum. Ratios to Go span 2.28 to 3.60. Lexer and aggregation p50 ranges overlap echo. The 1,220–1,292 KiB figures are medians of round peaks. The largest observation was 1,316 KiB.

## Limits

I ran the classifier and its witness and directed checks. I did not build, invoke private gate-bench, rerun timing or supplementary experiments, or independently observe historical process load or warm-up. I used the allowed Stage 3 benchmark for the anchor column only. I did not review other stages or the pending audit marker. The temporary directory was removed. No audited file changed.

VERDICT: APPROVE
