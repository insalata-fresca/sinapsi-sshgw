# Brief: audit a proof

You get a filter written in Rattle with its contract, and the statement of what the contract is meant to say. Judge the proof, not whether the rules are wise. Check: the whole program passes the checker in the named container; nothing is assumed (no axiom beyond those of the toolchain, no skipped proof, no escape from the checker); the contract is not empty or contradictory; it covers the decision of the program that really runs; it says what the statement says, and is silent where the statement says so. Answer `VALID` or `INVALID` with evidence for each point.
