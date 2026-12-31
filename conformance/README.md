# How to write a decision core in a new language

A core is one program that decides whether a command, a file or an upload is allowed. The gateway asks it, and does nothing that it refuses. This page says how to write one and how to check it.

For Protocol 4 vectors and the image-only disk trial, see [Protocol 4 conformance inputs](v4/README.md).

## What to read

1. [The specification](../spec/core-v3.md). Everything that a core does is in sections 2 to 9 and 11. Section 10 lists what follows from them.
2. [Stage 1](../docs/rattle-stage1-spec.md), only the sections that the specification names, and [its table of lowercase letters](../docs/rattle-stage1-unicode15-lower.tsv).

The only commands with a name in the specification are those that belong to the shell itself: no row may begin with one of them (6.3, rule 12). The rows of the tools come over the wire: all of them once with `table`, when the gateway starts, and those that a command may need with its `decide`, or none. So a new tool needs no new code.

## What to write

- **A loop** (section 11.1): read four bytes and a body from standard input, write one answer to standard output, flush, go on. End of input between two frames is exit code 0, a length that isn't allowed and an end of input inside a frame are exit code 2 without an answer. A whole frame with a wrong body is something else: it gets an answer of one byte, the status (11.3), and the program goes on.
- **A function** from the body of a question to the body of the answer. It keeps nothing between two questions and uses no clock, file, environment or network.

A good order: messages and limits (11.2 to 11.4), bad tables (6.3), words (3), globs and paths (4), the net (5), reading a stage (6 and 7), the server (8), the verdict (9). The number of differences doesn't have to fall with each part: a part can also change answers that were right by accident. The report counts the wrong answers by operation and expected answer, which shows what is missing.

Places where a first version is often wrong:

- A status is checked over the whole question before the next one: a wrong last byte is `MALFORMED`, even if a limit is exceeded before it.
- Globs work on UTF-16 units. The lists of the policy fold the case, with the table and not with the function of the language. The globs in `runs` and `uploads` don't fold it (`EXACT`, 8.1).
- `CUT` runs over the bytes of the whole command before `LEX` sees a part.
- The position in the pipe starts again in each part.
- A list may be full. The last entry counts like the first one.

## The exam

It needs Linux and a native executable. It runs the program without arguments, with an empty environment, in the folder `/`. That isn't a sandbox: run a program that you don't trust in a container.

```sh
go build -o dist/conformance ./cmd/conformance
go build -o dist/core-v3 ./cmd/core-v3
./dist/conformance -core ./dist/core-v3
```

| Option | Meaning |
|---|---|
| `-core FILE` | the program |
| `-rules FOLDER` | the rule files, `rules/table` if the exam starts in the root of this repository |
| `-seed N` | the seed for half of the random questions. The other half has the day as its seed |
| `-random N` | how many random questions, 20,000 by default |
| `-fresh N` | about how many questions are the first one of a new process, 300 by default. The exam takes every n-th question, so it can be a few more |
| `-timeout 10s` | the time limit for one answer. Questions that are sent together share one limit |
| `-sha256 HEX` | the checksum that the program must have |
| `-json FILE` | a new file with the whole report. For the first ten differences it holds the first byte that differs, where an answer was compared with the expected bytes, and the whole question, or for a check of the frame loop what the exam tried to send. Some checks have no question or no expected bytes, for example the same question asked twice |

What it asks:

- **Questions written by hand from the text,** with the section beside each: both sides of every rule, every code, every status, every limit at the limit and one above. Their answers don't come from any program.
- **Random questions,** from the real rules and from invented ones. The Go core in this repository gives the answers.
- **Heavy questions,** close to the limits, for the time of the longest answer.
- **The promises of section 10** that show from outside: P4, P4a, Q3, Q5, Q7 and Q8. They say how two answers belong together. Beside that, each of these answers is compared with the one of the Go core. Only an answer with a valid form gets that far. Any other one is a difference too, but isn't counted by operation.
- **The frame loop:** single bytes, several frames at once, cut frames, wrong lengths, exit codes, output that nobody asked for, and processes that the program leaves behind.

The answer to `hello` is the only one that isn't known before. The exam checks its fields: protocol 3, a name and a version of the allowed form, 32 zero bytes, the largest frame and the five operations. From then on every answer to `hello` has to be the same as the first one, also in a new process.

| Exit code | Meaning |
|---|---|
| 0 | passed: every other answer was the expected one, byte for byte, every process ended as it should, every code and status was asked for, and the report is written |
| 1 | not passed |
| 2 | a wrong call |
| 3 | no result, because the report could not be written completely |

After fewer random or fresh questions than usual, a pass says so in its last line, and the JSON report always. What a core writes to standard error is thrown away. The report shows the first ten differences in readable form.

**The condition for a new core in this repository** is a pass of the whole exam, without `-random` and `-fresh`, with at least three seeds, on the program that is published.

## What a pass doesn't say

The exam can't try every question. When a hundred thousand answers are right, one rare mistake can still be left, and a program can be made to recognise the exam. A mistake in the text itself shows nowhere. The gateway can ask two cores and refuse when they differ: that is safer than one core alone.

If the exam and your reading of the text differ, read the section that it names once more. If you still think the exam is wrong, open an issue with the question from the JSON report.
