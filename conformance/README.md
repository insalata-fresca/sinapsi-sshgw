# Check a decision core

Build a native Linux executable in any language. Implement [protocol v2](../spec/protocol.md)
and the [Stage 1 semantics](../docs/rattle-stage1-spec.md) for the operations you
advertise. Read framed stdin, flush one response to stdout per question and
keep no decision state. Report a stable identity, frame limit and embedded
rules digest in `hello`. Only a core limited to operations 1 to 3 with all
rules supplied by the caller may use the zero digest. See [core-go](../cmd/core-go/main.go).

## A pass is not enough

Earlier versions missed faulty cores in two reviews. In the first, 17 of 36
passed. After new questions caught all 36, a second reviewer wrote another
set before reading the questions. In that review, 6 of 24 passed. One of
twelve written by the original author also passed on the first try.
These counts are separate from the Stage 1 benchmark.

The exam now pairs permitted and refused cases for file URLs, working
directories, client options, maintenance operations and file changes.
It catches the six earlier misses. In a separate trial, the author of
these questions wrote twelve more faulty cores for `commands` and
`writes`. One passed the full exam with seed 1. In a new independent
review, 5 of 16 faulty cores for these two operations passed. The questions
still miss some differences in how cores handle whitespace in directory
names, file URLs with a host, grouped short options, journal offsets, unit
names and spellings of an address.

`go test ./cmd/conformance` checks statement coverage for the command and
write decisions listed in [the coverage test](../cmd/conformance/coverage_test.go)
and their helpers. The test lists eight statements outside the reach of
the protocol. Reaching a statement does not test every combination of
options, paths and policy entries.

A pass applies only to this executable, these rules and this version of the
exam. It cannot prove a core safe to use alone. Comparing with the built-in
core remains the safer mode.

## Run the exam

Run from the checkout root on Linux with procfs. Isolate unfamiliar code.
Like the gateway, the exam launches a sealed copy as `/proc/self/fd/3` with
no arguments, an empty environment and working directory `/`. It supervises
descendants but provides no filesystem, resource or network sandbox.

```sh
go build -o dist/core-go ./cmd/core-go
go build -o dist/conformance ./cmd/conformance
./dist/conformance -core ./dist/core-go -short
./dist/conformance -core ./dist/core-go -json result.json
go test -tags conformancefaults -run TestFaults -v ./cmd/conformance
```

Pass your program to `-core` and pin it with `-sha256 HEX`. Defaults are seed 1
and 2,000 generated questions per advertised operation. At least 200 distinct
questions per operation also run in fresh processes with one `hello`, one
question and EOF. See `Fresh` and `FreshSuites` in JSON.

Allow about a minute for a fast short run and several minutes for a full run.
Both have a 20-minute ceiling and a 10-second deadline per exchange. The
gateway defaults to one second, so a core that passes can still be too slow
for it. At 5 ms per answer, allow the full budget.
On a busy machine, "too slow" is no verdict. Repeat the run alone.

Legacy data means questions and recorded answers from an older version.
Short runs sample it and reduce idle checks. With slower responses the full
exam splits it across eight processes. Force `-streams 1` for one long history
or `-streams 8` for parallel replay.

## Read the result

Exit 0 means agreement on the selected questions and successful process
checks. The reason texts in `commands` and `writes` must match Go byte for
byte. **Read `shortened` even on exit 0.** A subset such as
`-operations paths,words`, a smaller `-made` count or `-short` can also pass.

The exam exits 1 on failure and 2 on usage or report errors. `go run` returns
1 for either. `-json` reserves a new file before the exam. An interrupted run
writes no report and can leave an empty file. Repeat the printed flags with
the same checkout and executable. Compare the question number and SHA-256.
Only `-show` prints the question body in hex. Treat it as sensitive.

Specification examples, Unicode mappings, compatible Stage 1 frame pairs and
unambiguous legacy paths have independent answers. `Go+legacy-floor` checks
that Go's answer is at least as restrictive as the recorded decision.
`legacy+Go` uses Go to distinguish two codes that shared a recorded reason.
Testing Go against its own answers checks consistency only.

Even a single missing rule can escape. Removing entries one at a time left
180 of 3,158 without a demonstrated change in any answer. Other histories,
delayed output and shared mistakes can escape too. A core can recognise the exam.
