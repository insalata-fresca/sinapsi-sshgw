# Report: the commands module in Go

**Reached:** L0 to L4, all "tested". Nothing is proved for every input: Go has no proofs here. Nothing is known to be missing or wrong.

## Program

| File | Lines | Content |
|---|---|---|
| `main.go` | 53 | the wrapper `serve(in, out) exit code` |
| `core/core.go` | 81 | `Answer(body) response`, the order of the statuses, the encoding |
| `core/wire.go` | 177 | the decoder (7.2) and the limits (7.4) |
| `core/table.go` | 243 | the table, bad tables (3.2), `IN` (3.1) |
| `core/reading.go` | 249 | reading a stage (4.1 to 4.4) |
| `core/classify.go` | 127 | codes, candidates (4.5), checks (5) |

930 lines, standard library only, no `unsafe`, no `recover`: a panic would be visible, not hidden. `out/commands` is a static file of 1.3 MB.
`./run ./build.sh` builds it (a clean copy gives the same bytes), `./run ./check.sh` builds and runs all tests, about 95 seconds.

## Evidence

The tests see the core only through `core.Answer`. `core/oracle_test.go` is a second implementation of sections 3 to 7, written another
way (regular expressions, panics, lists). It has the same author, so a sentence misread twice would not be found by it; the examples of section 9 are independent.

| What | How |
|---|---|
| Section 9 | all 128 examples, 10 variants, the frame, 11 statuses, 4 lengths |
| Section 3.1, 3.2, 7.3, 7.4 | a case on each side of every border, with the expected status; every byte value in names, paths, hosts, numbers, schemes |
| L3 | equal to the oracle: 200,000 random questions with every code reached at least 100 times (1.6 million once); every stage of up to 4 words after the verb from fixed word lists for the 5 verbs of 9.1; every cut and every one-byte change of 3 bodies; 50,000 damaged bodies; fuzzing, 22.5 million bodies in the longest run |
| P1, P2, P3, P5, P6 | checked on every possible entry of all these runs, with the oracle's reading |
| P4 | 100,000 random tables, each against 3 smaller ones |
| P7 | same body twice; same stage in another pipeline; bodies of 262,144 bytes; no panic in any run |
| W1 to W5 | `serve` and the built program side by side: lengths, end of input after every byte of two frames, sequences with every kind of status, slow readers, one question at a time |
| Planted bugs | `go run ./mutate`: 908 planted, 88 don't compile, 798 found, 22 survived. By reading, those 22 can't change an answer (an ignored return value, an unused constant, `1<<0` as `1>>0`). An earlier run had 6 more survivors: gaps in the tests, now closed |

One bug was found by the tests, and it was in the oracle: it joined path words with a zero byte. The program needed no repair of an answer.

**Trusted:** the Go 1.25.14 compiler, runtime and standard library, and the oracle where no example speaks.

**Memory and load:** 2,000 hostile bodies of 256 KiB in a row took 12 s and 16 MiB.

**Speed of the core:** 20 microseconds for a question with the table of 9.1 and 3 stages; 2.8 ms for the largest table (4,096 options) with 512 words. The search for names is linear, to keep it simple.

## Decisions

* No two sentences of the specification were found to disagree.
* The core answers an empty body with `MALFORMED`. The wrapper never passes one on.
* If a response can't be written, the exit code is 1. The specification leaves this open.
* A read error other than the end of input counts as end of input inside a frame: exit code 2.
* All numbers of a response fit in 16 bits because of section 7.4 (at most 512 words of 4,096 bytes).

## Not done

* My first mutation run used up the container's memory (planted endless loops). All mutation numbers are from a repeat with a cap for each test.
* No race detector: it needs cgo. The program has no goroutines of its own.
* Memory safety (L1) rests on Go's bounds checks and on not using `unsafe`.

## Minutes

reading 1, code 2, tests 9, proof 27, repair 5, proof repeated 16, report 1: about 61 of 180. Of these about 15 were waiting for a place (`wait.log`).
