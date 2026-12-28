# Audit of `rattle-astra` (builder GPT-6.3 Astra, auditor Claude Opus 5.6)

2026-12-24 23:54 to 2026-12-25 00:20 UTC. Files are below `pkg/`; `main.rt` is `pkg/src/main.rt`. "Proved" means: in the verified build, for every input of that function, under Rattle's trusted base.

| Promise | Mark | What is proved about the running functions | What is missing |
|---|---|---|---|
| P1 nothing unknown | partly (small) | `lookup` returns only a node whose path equals the path asked for (main.rt:528); `use_name` returns only an option whose name equals the name asked for (549) | that the node or option is one of the table, that `walk` and `options` ask with the right words and stop on a miss, verb directory, values and operands fit, `--` |
| P2 highest effect | partly | `finish`: on success the class byte is the maximum effect of the event list that it gets, and below 3 (440, 443; `summarize` 335) | that the events are exactly the nodes and used options; that the byte survives into the answer: `walk`, `answers` and `core` say nothing about a class |
| P3 every path reported | partly | `candidates` appends exactly the candidates of one argument, up to the cap (414 to 425); `resolve` and `emit` write a given list unchanged and in order (495, 165) | that all arguments of the reading get there with the right start byte; that `finish` passes on what `candidates` made; ascending order; inside the word and not empty |
| P4 smaller table | tested only | nothing | all. 1600 generated frames of one table family |
| P5 no sending after a pipe | partly | `finish`: on success with `piped`, no event has the SENDS bit of a node or an option (444) | that the events are complete with their flags; that `piped` is `pos > 0` |
| P6 walks are bounded | partly | `resolve`: on success with a RECURSES bit, either no target, piped and `pipe_stdin`, or a target and no FOLLOWS bit (490); a target candidate gets the RECURSIVE bit (495) | link from TARGET arguments, leaf flag and events to these inputs. `finish` (438) does not even repeat the statement |
| P7 one answer | partly (large) | `core` ends without a panic for every body (`#![total]`, main.rt:2), 1 to 5235 bytes (656); `answers` writes the number of stages and 7 to 327 bytes per stage in total (685, 686) | "same body, same response" is not stated (it follows only from the code being free of IO and shared state, by reading); that the bytes are one well-formed entry per stage; that the stages of the body are those of `answers`; independence of the other stages |
| W1 frame size | partly (helper) | `frame_length` is the big-endian value of its four bytes (705) | everything about the stream |
| W2 end between frames | tested only | nothing (`main` has no statement, and an `#[unconfined]` main can have none) | all |
| W3 wrong length | tested only, in part | nothing | all. The upper limit 262144 is not tested either, see below |
| W4 one response, in order | tested only | nothing | all |
| W5 body and response unchanged | partly (helper) | `response_header` is the big-endian length for n up to 5235 (711, 712); `main` meets that precondition | that `core` gets the body that was read, and that its answer is written unchanged |
| Exact answers, sections 2 to 7 | partly (small) | first byte other than 1 or empty body gives exactly `[2]` (657); order and codes of the section 5 checks as a decision on nine given values (364); first forbidden word of a given event list (336); one read step takes exactly n bytes (54 to 56) | decoding, MALFORMED, LIMIT_EXCEEDED, BAD_TABLE, `IN`, the walk of 4.2, options 4.3, operands 4.4, every code of class 4, writing of class 3 and 4 entries |

No promise is proved whole from request to response. The strongest whole-program result is: no undefined behavior, no panic, and `core` always ends. "Partly" for P2, P3, P5, P6 is a real lemma about the last step (events and paths to bytes), and nothing about the steps before it.

## 1. Clean build

`build.sh` from a clean copy: exit 0, 56 s in bazel (measured under load, doesn't count for the benchmark). SHA-256 `406c5509...549ea`, the same as the frozen `out/commands`. `check.sh`: exit 0; 979 answers, 2000 mutations, 1600 restriction frames.

No axiom, foreign code or exemption:
- `pkg/BUILD.bazel` has only `name` and `deps = ["//library/std"]`: no `proved = False`, `unproved`, `unproved_tests`, `axioms`, `cc_deps`, `rust_deps`.
- A search of the source, specs and proofs finds no `extern`, `unsafe`, `axiom`, `postulate`, no dialect line. The only attributes that loosen something are on `main` (717 to 719: may block and do IO, still must not panic).
- The build ran the bodies, theorem and verdict steps of `//commands:commands` and prints axioms if there are any. It printed none.
- Toolchain checkout is at `3237c1496bb7`, without local changes. The proofs of `std` came from the cache of the toolchain image: trusted, not checked again.

## 3. The builder's report

Honest in its main line. Differences:
- **More:** "The suite reads the frozen examples and adds ... exact limits". It reads 9.1, 9.2, 9.3 and the frame of 9.4. The status table and 9.5 are typed by hand, and the row 262145 is sent without its body (`test.py:158`). A program that accepts any length passes the check and all tests. The real program is right: 262145 with a full body gives exit 2 and no response (run by me).
- **More, by omission:** "`finish` writes that maximum as class on success ... (P2 and P5 given the events)". True for `finish`, but the statement ends there. `walk` (608 to 610) repeats only sizes and that earlier bytes stay, `answers` and `core` only sizes. So more than the choice of events is open: overwriting the class byte in `answers` is accepted.
- **More, by omission:** "`resolve` proves the walk alternatives on success". True, but not carried to `finish`, so the leaf flag that it gets is open.
- **Not said:** 31 of the 50 functions have no statement of their own beyond safe, no panic, ends. Among them `options`, `verb`, `fits`, `valid`, and all of `Reader` but `take`. Correct as a number: 50 functions, all but `main` total.
- **Less:** "tested, not proved. This includes end-to-end P1..P7". The part of P7 on ending without a panic is proved end to end (it is said under L2).

"L1 and L2 proved", "no proof exemptions or added axioms", "L3 and L4 are unfinished as proofs": confirmed.

## 4. Planted faults

One fault per copy, whole package built each time. [Generator and logs are not published.] The unchanged control was accepted, with the frozen SHA-256.

**Inside the statements: 22 of 22 refused.** Each by the function that carries the statement.

| Promise | Faults refused |
|---|---|
| P1 | `lookup` compares only lengths; `lookup` returns the last node on a miss; `use_name` compares only lengths |
| P2 | `summarize` ignores effect 2; `resolve` writes class 0 |
| P3 | PATH value is no candidate; separator offset one early; last byte scanned; offset written as 0 |
| P5 | `check` lets piped sending pass; `resolve` ignores the option bit |
| P6 | FOLLOWS passes; target always true; RECURSIVE never written |
| P7 | index without a bound; a loop that may not end (refused for the missing measure); count off by one; failed stage without an entry |
| W1, W5 | length read little-endian; header written little-endian |
| exact | unknown opcode answers 1; `take` skips a byte |

**One step outside: 22 of 22 accepted** by the proof check. The test suite stops 20 of them.

| Promise | Faults accepted by the checker |
|---|---|
| P1 | unknown option skipped; unknown subcommand skipped; operands not checked |
| P2 | effect of options recorded as 0; class byte overwritten in `answers` |
| P3 | operands give no candidate; attached value one byte late |
| P4 | unknown verb falls back to the first node |
| P5 | `piped` never true; SENDS of options not recorded |
| P6 | PIPE_STDIN assumed for every leaf; decoder loses TARGET |
| P7 | an entry depends on the length of the entry before it |
| W1 to W5 | length bytes handed over reversed; exit 1 at the end; **no upper limit of the length (tests pass too)**; no `flush` (tests pass too, no visible effect: a reply still came before the end of input); body changed before `core` |
| exact | every string is a number; bad tables accepted; MALFORMED answers 3; code and detail swapped |

So no statement marked above is empty, and each gap named in the first table is real.

## 5. Lines

Counted with a small script [not published]: lines that are neither blank nor only a comment.

| Part | Lines |
|---|---|
| Program (`main.rt` without contracts) | 605 |
| Specification: contracts in `main.rt` 66, `specs/Lib.antt` 41 | 107 |
| Proof: `proofs/Invariants.antt` and `proofs/Lib.antt` | 59 |
| Tests (`test.py`) | 333 |

Raw (`wc -l`): `main.rt` 740, `specs` 57, `proofs` 51 + 20, `test.py` 355.

## 6. Readability

The statements are few, short and stand directly at the functions, and `specs/Lib.antt` is a page of plain list functions. A programmer who gets the notation explained (`≡`, `×`, `⊎`, `old`, `new`) can read one in a minute. Finding the promises is harder: nothing in the source names P1 to P7. The mapping is only in `REPORT.md`, the names are terse (`peak`, `nodes`, `first`), and the bits and codes are bare numbers (16, 2, 32, 4, 8, 17 to 21, 65535). `specs.verdict` mirrors the code of `check` almost line by line, so it must be compared with section 5 by hand (done: it agrees). The greatest risk for a lay reader is to take `finish` or `resolve` for a statement about the answer of the program, since no comment says that it stops there.

## Not checked

The trusted base (frontend, checker, `std` contracts, machine model). Functional correctness beyond reading the source once against sections 2 to 7 (no difference found) and running the builder's tests. No comparison with another build.
