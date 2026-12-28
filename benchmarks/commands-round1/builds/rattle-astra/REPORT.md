# Commands in Rattle

Run `./build.sh` to build or `./check.sh` to rebuild and test through the offline runner.
The package is `pkg/`. Inside the container the equivalent is
`sh commands/build.sh && python3 commands/test.py` from the Rattle workspace.
The frozen specification matched its required SHA-256. No application dependencies beyond std.

## Scope of verification

L0 implemented. L1 and L2 proved under Rattle's model. The whole binary build checks
all 50 handwritten functions and generated code with no proof exemptions or added axioms.
Every function in `pkg/src/main.rt` except `main` is checked total, including `core`
and all its callees. This means termination and no panic for every input in the model.
`main` is checked for safety and no panic. It can block on IO and loop indefinitely.

Additional universal claims checked on the running functions include the following.

- `Reader::take` consumes the exact prefix and retains the suffix on success.
  A short read sets malformed. `core` handles unknown opcodes and returns 1..5235 bytes.
- `lookup` and `use_name` return exact matches on success (part of P1).
- `summarize` folds the event sequence to its maximum effect, first effect-3 word
  (65535 sentinel) and both flag unions. `finish` writes that maximum as class on
  success, below 3, with both send masks clear if piped (P2 and P5 given the events).
- `member`, `suffixes`, `candidates` give the exact per-argument candidate list up
  to the cap and justify overflow. The offset model saturates at the machine maximum.
- `check` implements the ordered policy decision for its inputs. `has_target` scans
  target markers. `resolve` proves the walk alternatives on success and, with
  `emit` and `put`, exact encoding of supplied paths and recursive bits (parts of P3/P6).
- `walk` preserves earlier bytes, adds 7..327 bytes on success and none on error.
  `answers` writes the supplied stage count and satisfies aggregate size bounds.
  `frame_length` and `response_header` implement big-endian length conversions.

L3 and L4 are unfinished as proofs. Full decoding, table validation, event/argument
selection and their correspondence to the specification are tested, not proved.
This includes end-to-end P1..P7, especially P4, and W1..W5 over actual streams.
No known functional discrepancies. The root directory contributes just one slash.
Late FILLS_FIRST shifts even earlier operands. Operand errors precede candidate overflow.

Trusted are the supplied compiler frontend, proof checker and bootstrap/cache, library
contracts and runtime, and correspondence of the modeled x86-64 Linux system to reality.
Assume sufficient stack, heap and runtime resources, normal scheduling and working
stdin/stdout apart from EOF. No guarantee against resource exhaustion or toolchain bugs.

## Evidence and timing

The suite reads the frozen examples and adds generated combinations, exact limits,
mixed errors, truncation, bad lengths, maximum valid frames and interactive flushing.
It checks 979 expected bodies, 2000 mutations replayed in reverse order and 1600
frames comparing stage independence and table restriction. The first working
version is in `checkpoints/first/`. Two test sizing mistakes were fixed, including
an oversized fixture correctly rejected by the program with exit 2.

Whole-program verification and all tests passed together via ./check.sh.
Elapsed minutes by part, including queued time and concurrent preparation,
reading 4.7, code 3.8, tests 10.0, proof 15.2, repair 4.3, report 1.0.
Total 39.0 minutes, including 16.3 logged queue minutes.
From first runner start, excluding the queue, 22.4 minutes.
