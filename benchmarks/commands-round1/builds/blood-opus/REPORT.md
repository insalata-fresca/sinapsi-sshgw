# The commands module in Blood

**Reached:** `L0`. `L1` to `L4` are tested and partly checked at run time. **Nothing is proved.** No known wrong answer, no unfinished part.

## Design
- `core` (`caps: []`): `table.blood` (types, section 3.2), `wire.blood` (decoding, limits, encoding), `read.blood` (section 4),
  `answer.blood` (section 5, statuses). `shim/main.blood` (`caps: [.Stdio]`) is the frame loop.
- The whole payload is decoded first, then limits, then bad tables, then stages, as section 7.3 orders it.
- Reading keeps only sums: the highest effect with its first word, the flags of the chain, of the leaf and of the used options,
  and the candidates. Only a `PATH` can be a target, so the targets are the marked candidates and need no list of their own.
- 747 lines of program without tests and manifests, comments and empty lines included. No `std.Unsafe`, no foreign code.

## Run
`./run ./build.sh` builds, `./run ./check.sh` builds and runs all tests (under 1 minute).
`./run 'python3 tests/mutants.py 0 4'` (then `1 4`, `2 4`, `3 4`) judges the tests with planted bugs.

## Evidence
| Promise or level | How | Status |
|---|---|---|
| `L3`, P1, P2, P3, P5, P6 | comparison with `tests/oracle.py`, a second implementation written from the text: random tables, stages and broken bodies, all codes and statuses seen | tested |
| Section 9 | all 138 rows, the statuses and the lengths, read from `commands-spec.md` | tested |
| Section 7.4 | each limit exactly reached and passed by one | tested |
| P2, P4, P5, P6 | every stage of up to four words over a small model, for P4 with one part of its table removed at a time (`blood test core`) | finite model, tested |
| P4 | also random smaller tables, on the program alone | tested |
| P3 in part | paths ascending, inside their word, not empty, at most 64; class and code match | checked at run time (`ensures` of `judge`) |
| `L1` | no unsafe code; bounds and overflow are checked by the language | compiler and run time |
| `L2`, P7 | random bytes, every cut and changed bytes of a real request, largest requests; only bounded loops, no recursion | tested |
| W1 to W5 | end of input at every place, wrong lengths, pieces of 1 and 7 bytes, an answer before the next frame is complete | tested |

- Longest run: 1.2 million bodies with 3.7 million stages, no difference. `check.sh` does 120,000 bodies with fixed seeds.
- Planted bugs: 377 one-token changes, 3 of them don't build. The first pass left 7 undetected. Four showed gaps: three in the
  contract of `judge`, one the letter `Z` in a URL scheme. I added tests and ran those two quarters again: all four are found.
  The other 3 stay: two don't change any answer, one is the exit code after a stream error.
- The oracle and the program have the same author. A sentence that I misread would be wrong in both. Only section 9 guards against that.

## Trusted
The compiler, the runtime and standard library of Blood `v0.0.20`, libc, and Python for the tests.

## Decisions and notes
- I found no two sentences in the specification that disagree.
- If reading or writing a stream itself fails, the exit code is 1. The specification leaves it open. This is not tested.
- If the contract of `judge` were ever broken, the program would end with code 101 instead of giving a wrong answer.
- `out/commands` (146 kB) needs `libc.so.6` of the system. It is not fully static: `blood build --help` shows no option for that.
- Words are copied out of the body. The compiler of this version refused my lists of borrowed slices at build time.
- Speed: about 80,000 requests per second with the table of 9.1 and three stages (702 bytes), 10 ms for a full 256 kB body.
- I used the Python of the host to edit files and once to count the mutants. All builds, tests and program runs were in the container.
- `.ref/` is a copy of the language's own documents and `std`, `.home/` holds my scratch scripts. Neither is part of the build.
  I wanted to delete both at the end, but the safety check of my shell refused the command. They can go.

## Minutes
68 from the first `./run` to the end, 24 of them waiting for a place (`wait.log`). Without the waiting: reading about 2,
code and oracle about 9, tests 3, judging and repairing the tests 30. `LEDGER.tsv` has wall-clock times with the waiting
inside. Oracle and test programs were written during the part `code`, planted bugs and repairs are in the part `proof`.
