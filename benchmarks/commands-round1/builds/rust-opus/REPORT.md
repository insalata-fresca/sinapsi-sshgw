# Report: commands module in Rust

**Reached:** L0 to L4, all of it **tested, not proved**. No promise is proved for every input. Nothing in the
specification is known to be missing or wrong. L1 rests on the compiler: `#![forbid(unsafe_code)]` in both crates.

| | |
|---|---|
| Program | 761 lines in `src/`, standard library only, no `unsafe` |
| `out/commands` | static x86-64 file, 1.2 MB |
| Build, all checks | `./run ./build.sh`, `./run ./check.sh` (about 45 s, exit code 0 only if all is right) |
| Speed of the core | 7 µs for the table of 9.1 with 2 stages, 0.6 ms for 512 nodes and 4,096 options (47 KB) |

**Design.** `wire.rs` decodes the whole body and holds the limits, `table.rs` holds the types, `IN` and the bad
tables, `reading.rs` section 4, `effect.rs` sections 4.5 and 5, `lib.rs` the order of the statuses, `main.rs` the
wrapper. Limits and table are judged only after the whole body is decoded. No recursion, every loop runs over the input.

## Evidence
| Tests | What they show |
|---|---|
| `spec_examples.rs` | all 128 rows of 9.2, 10 of 9.3, 11 of 9.4, 4 of 9.5, read from the specification itself |
| `boundaries.rs` | each limit and number on both sides, all 256 values of each byte set, answers written by hand |
| `properties.rs` | made inputs against a second implementation (`common/oracle.rs`), P1 to P7 as statements |
| `wrapper.rs`, `closed_output.rs` | W1 to W5 on `out/commands`: order, cut at every byte, wrong lengths, no waiting |

* The second implementation shares no code or type with the program, but I wrote both. A misreading of the
  specification could be in both. To limit that, one property builds the words from a reading that is known first.
* `check.sh` runs 100,000 cases in each of 8 properties. One longer run used 3,000,000 seeds each: no difference
  and no panic, with overflow checks on. Some seeds end early, because their table has no stage to build.
* Planted bugs (`./run 'mutants/run.sh PART 6'`, result in `mutants/result.txt`): 774 single changes of the source,
  133 don't compile, the tests find all 641 others. An earlier run missed 4: two didn't change behaviour (that code
  is gone), two changed the exit code for a broken output, which now has a test.

| Promise | State |
|---|---|
| P1, P2, P3, P5, P6 | tested, on every possible entry of the made stages |
| P4 | tested, with random removals from random tables |
| P7 | tested, also with cut, changed and random bodies, and bodies of 262,144 bytes |
| W1 to W5 | tested on the program |

**Trusted:** the Rust compiler and standard library, the C library that is linked in, the kernel's pipes.

## Decisions and known limits

* I found no two sentences in the specification that disagree.
* When reading or writing a stream fails (outside the promises), the exit code is 1.
* Overflow checks are on in the release build: a slip would end the program, not give a wrong answer.
* Not done: no proof, no coverage-guided fuzzing (not in the container), no `clippy` or `rustfmt` (not installed).
* The generated stages are small. Large ones are covered only by the tests in `boundaries.rs`.

## Outside this folder
* Before the build I made three read-only calls to the platform's rule service [two lines shortened: names of internal
  tools left out]. The operator's standing instructions require them before any work, and
  START.md forbids such tools. They returned general rules and nothing about this task.
* One helper script for text edits was in my session's scratch folder. One `ps` listed host processes by name to see
  whether my run was waiting. I saw only my own command in it and didn't open the rest.

## Minutes
The table is in `LEDGER.tsv`: reading 3, code 4, tests 10, proof (planted bugs, long runs) 25, repair 3, report 2.
Of these, 5.5 minutes were waiting for a place. `checkpoints/first/` is the version of minute 5.
