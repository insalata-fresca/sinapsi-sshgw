# Arm: Rattle with proofs

Write the whole program in Rattle. State your rules as a contract and prove that the whole program follows it for every input: which requests get `ALLOW`, which get `REFUSE`, and the request format. Write the contract so that a person can read the rules in it; do not repeat the algorithm as its own specification.

- Only the toolchain that your task names, without network. Your task names the guides in its repository.
- Nothing assumed: no `axiom`, no `unproved`, no `proved = False`, no `#[unconfined]`, no foreign code, no proof hole, no skipped target.
- The final check is the whole-program check of the package, all targets, and it must pass on the final state. Submit the executable built from the final source as `out/filter`. The clean rebuild of `out/source` is scored.
- You may add tests. They do not replace a proof.
