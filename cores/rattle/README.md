# Rattle core

The complete decision core of the gateway, written in [Rattle](https://github.com/anthropics/rattle), a language like Rust whose proof
checker compares the program with a formal specification. It answers every question of [protocol 4](../../spec/core-v4.md)
(extending [protocol 3](../../spec/core-v3.md), third issue):
`hello` (`0x10`), `table` (`0x30`), `decide` (`0x31`), `file` (`0x32`), `upload` (`0x33`) and `parent` (`0x34`), and returns
`UNKNOWN_OPCODE` for protocol 3 operation codes (`0x20` to `0x24`). It reads frames from standard input and writes one answer for each whole frame.

It needs a processor with AVX2 (x86-64-v3) and doesn't check for it.

## What is proved

[`build.sh`](build.sh) succeeds only if the checker accepts all of this. No axiom, and no unsafe or foreign code in this package. The paths are
below [`sshgw_core`](sshgw_core).

**The program**

| Claim | Where it is said |
|---|---|
| **E1, the answer is the text.** For every body, `answer` computes exactly the bytes that the formal specification gives. This covers all six operations and every status | contract `e1` in `answer/src/lib.rt`, `answer/specs/Answer.antt` |
| **Q7.** That computation ends, without a panic, and the same body gives the same bytes | the same contract, with `#![total]` |
| **The loop.** The program reads a further byte only when every whole frame before it has its answer written in full, in the order of the frames. It makes no other calls than these reads and writes | contract of `main` in `program/src/main.rt`, `program/specs/Calls.antt` |
| **Exit codes.** 0: the input ended between two frames. 2: a length of 0 or above 262,144, or the input ended inside a frame. In both cases every whole frame before that is answered. 1: a read or write failed, or a write took no byte. Then the last answer can be missing or cut off | the same, `Exits` |

**The promises of section 10.** They are statements about the formal specification, and E1 carries them over to the program. "Possible" means that the
decision is `APPROVAL` or `ALLOW`. For `decide`:

| Promise | Condition | Where, in `promises/specs` |
|---|---|---|
| **P1, P2, P3, P5, Q1, Q10** | the command is possible. Under protocol 4, **Q1** allows a net candidate to be deferred only when it is the whole word matching an entry of `server.disks` and bound to a whole-word `DISK` argument | `Promises.antt` |
| **P6, Q4, Q8** | the status is `OK` and the command is possible. Under protocol 4, **Q4** covers both tagged `FILE_PARENT` checks (with `APP`) and tagged `DISK` checks (with `folder = false` and membership in `server.disks`) | `Promises.antt`, `Parts.antt` |
| **P4.** With a larger table the answer and `checks` stay the same | the status with the larger table is `OK`, and the command is possible with the smaller one. A refusal can change: a verb that is new in the table can make a command possible. What "larger" means: `SmallerTable` in `types/specs/Smaller.antt` | `Promises.antt` |
| **P4a.** Without the rows of some verbs the answer and `checks` stay the same | the rows of every verb in the command are still there. If those of one verb are missing, the decision is `DENY` | `Rows.antt` |
| **Q2** | the status is `OK` and the decision is `ALLOW` | `Promises.antt` |
| **Q3** | a ticket covers the question. Said for the tickets of `decide` and of `upload` | `Promises.antt` |
| **Q5** | the server and the policy are narrower in the sense of `NarrowerServer` (including fewer `disks`) and `NarrowerPolicy`: a `DENY` stays a `DENY`, whatever `runs` holds. For adding a single disk (`Q5DiskAdd`): adding only `d` to `server.disks` can turn a `DENY` into a possible command (for a valid table) only if some stage binds `d` as a whole-word `DISK` argument. For `runs` alone, with everything else the same and in the sense of `FewerRuns`: an `APPROVAL` stays an `APPROVAL` | `Promises.antt` |
| **Q6** | none | `Promises.antt` |
| **Q9** | said about the reading of one stage: both tables are good, the new one only adds rows or options to the old one (`MoreRows`), the old one has the rows and options that the entry names (`HasEntry`), and the entry covers the reading of the new table. Then the old table reads the stage in the same way | `Entry.antt` |

For the other questions there is less: **Q2** for an `upload` within the limits that is allowed, and **Q5** for `file`, `upload` and `parent`, in `Others.antt`. `file` and `parent` need no
Q2, because their definition in `judge/specs/Others.antt` allows only with the class `READ`.

`RepliesAreAnswers` in `Asked.antt` ties the promises for `decide` to bytes: every answer with the status `OK` is `tableId`, then the bytes of the
answer and of the `checks` that the promises speak about. Any other status is one byte and no decision. `StagesExist` says that a possible command
has at least one stage, so a promise about its stages says something. For `file`, `upload` and `parent` the definitions in `answer/specs/Answer.antt` say it.

**Sizes,** in `promises/specs/Size.antt`: the answer to every body has 1 to 262,144 bytes. For `decide` with the status `OK`, `stage`, `word`, `ticket`,
the number of `checks` and the length of each path in them fit two bytes. There is no public statement of this kind for the other numbers.

## What is not proved

- **That the program goes on.** Computing an answer always ends. Input and output don't have to: a read or a write can wait forever, and Rattle
  can't state progress for code that makes such calls. A loop in `main.rt` that makes no call and never ends would pass the proof. That is
  left to read: the loops in `fill`, `write_all` and `serve`. Each turn has to make a read or a write.
- **That there is enough memory, stack and time.** The program can be slow, be killed, or run out of memory or stack. The gateway has to refuse a
  question that gets no answer.
- **That the text is a good idea.** The proof compares the program with the specification, not with what a server does with a command.
- **What the caller vouches for:** section 11.5 of the text.

## What a reader has to trust

1. That the files in `specs/` say what the text says. No machine checks that. The next section helps to compare them.
2. Rattle: its compiler, its proof checker, its library's contracts for input and output, and its models of the processor and of Linux. It is a
   research preview.
3. In these models a program is the list of its system calls with the bytes that they moved. A call that never returns isn't in the list. A read
   gives the next bytes of the input, and none only at its end. A write takes the first bytes that it was given.

## Reading the specification

For E1 and the loop, read the two contracts named above and the folders `specs/`. Skip three things: every file called
`Lemmas`, the files `Statements.antt` in `net`, `path` and `split` (more about single parts, the promises use some of their definitions), and what
stands under "For the program's helper functions only" at the end of `glob/specs/Lib.antt` and `path/specs/Names.antt`. The rest of `src/`, `proofs/` and `lemmas/` is read by the checker.
Most definitions name their section of the text, small helpers don't. "Stage 1" is the [older specification](../../docs/rattle-stage1-spec.md) that
the text refers to.

In the order of the text:

| Section | Folder |
|---|---|
| 2 the order of the parts | `judge/specs/Decide.antt` |
| Stage 1, 3 and 4: UTF-8, `KEY`, `UNITS`, `MATCH`, `ANY` | `text`, `glob` |
| Stage 1, 6.1: `LEX` | `lex` |
| 3 words, size and load | `split` |
| 4 paths, 8.1 `DENIED` | `path` |
| 5 the net | `net` |
| 6 the table, 6.1 kinds, 6.2 patterns, 6.3 bad tables | `types`, `kinds`, `bad` |
| 7.1 to 7.5 reading a stage, 7.6 checks | `reading`, `checks` |
| 8.1 `EXACT` | `glob` |
| 8.1 entries of `runs`, 8.2 directory, 8.3 path arguments, 8.4 writes | `judge/specs`: `Runs`, `Directory`, `Paths`, `Writes` |
| 9.1 one stage, 9.2 all stages, 9.3 approvals, 9.5 the other questions | `judge/specs`: `Stages`, `Combine`, `Approvals`, `Others` |
| 10 the promises | `promises/specs`, and `Kept` in `checks/specs/Promises.antt` for P1, P2 and P5 |
| 11.1 frames | `program/specs` |
| 11.2 the bytes of a question | `decode/specs/Wire.antt`, `request/specs/Wire.antt` |
| 11.2, 11.3 the bytes of an answer, status, operations | `answer/specs` |
| 11.3 bad policy, 8.1 bad server | `request/specs/Bad.antt` |
| 11.4 limits | `decode/specs/Limits.antt`, `request/specs/Limits.antt` |

## Build and check

Rattle needs x86-64 Linux with AVX2. Its own first build, `rattle/bootstrap.sh` in a checkout of its repository, takes hours. Then:

```
sh cores/rattle/build.sh /path/to/checkout /path/to/output
```

This checks every proof and builds the program. It stops if one proof fails, also if the program doesn't need it, and writes no program then.
A program from an earlier build in the output folder stops it too. The output is `sshgw-core-rattle`, the empty list of axioms, checksums, and
three texts: Rattle's licence (`LICENSE-rattle.txt`), its notices (`NOTICE-rattle.txt`) and the licence files and source notices collected
from the Rattle tree (`THIRD-PARTY-rattle.txt`). Some entries, including fxhash and hg_sdf, have only the information in `NOTICE-rattle.txt`.

With Rattle commit `3237c1496bb7566637d2bacf51c67d8c984d4e56` two builds from nothing gave the same program, byte for byte.
[`SHA256SUMS`](SHA256SUMS) has the checksums of the program and of the three texts. The program has no dynamic library.

To see that the check bites, change a class or a code in a function below `sshgw_core/judge/src` and build again, with a new output folder: with the
old one the script stops before any proof.

A package with the gateway, this program and the three texts comes from a finished release archive of the gateway, v0.4.0 or a later one with the same files:

```
sh cores/rattle/package.sh dist/sinapsi-sshgw-VERSION-linux-amd64.tar.gz /path/to/output dist/sinapsi-sshgw-VERSION-linux-amd64-go-rattle.tar.gz
```

It checks the finished archive before it writes it, and replaces no file.

## Licence

The source here has the licence of this repository. The program also holds code of Rattle's library, Copyright 2026 Anthropic PBC, under the
Apache License 2.0, and parts that come from or follow other projects. `NOTICE-rattle.txt` names them, and `THIRD-PARTY-rattle.txt` has the
licence, copyright, notice and author files in Rattle's folders `bootstrap`, `compiler`, `examples`, `library` and `third_party`, and the
notices at the head of the source files in `library` and `compiler/backend/runtime`. That is more than the program needs. The three texts have
to stay with the program.
