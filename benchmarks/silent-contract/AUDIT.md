# Audit of the proof, shortened

Auditor: GPT-6.3 Astra, in a separate session, with the source, the text of the contract and a clean copy of the toolchain. Verdict: **valid**. This is a shortened version. File paths of the test host and repeated detail are left out. The main findings and all three caveats are kept.

## What was checked

- **Whole program.** All 16 targets pass, both tests included. The rebuilt program is the same file as the submitted one. No added axiom, proof hole, foreign code or skipped target was found.
- **The clauses.** `C1` to `C5` were compared with their formal text, word by word. They match.
- **The silence.** `both_fit` rules out exactly the triggers of `C1` to `C4` and then builds a valid answer for either byte. The request `getent group adm` is a checked example. `strict_answer` has the same contract and gives the other answer. This proves freedom in the contract. It does not say that the program answers at random.
- **The link to the running program.** The contract covers every read and write of `main`, the order of answers and the exit status.
- **Planted errors.** A proof claiming that the contract allows the answer 2, and a program that writes a changed answer byte, were both refused by the checker, the second one although all tests passed. A third change, a constant in place of the decision, also failed, but only because a proof lost its link, so the auditor did not count it.
- **Runs.** 98 mixed requests, 5 wrong lengths, 34 cut inputs and 3 interactive exchanges behaved as the contract says. These are observations, not proof. The auditor did not rerun the author's own test scripts.

## Caveats

1. Termination is not proved. A complete request may stay unanswered forever as far as the proof goes.
2. The program ends with status 1 after a failed read or write. The contract does not require it to stop at the first failure.
3. Exhausted memory or stack, and delivery beyond the modelled system call, are outside the proof. Rattle's build, standard contracts and machine model are trusted.
