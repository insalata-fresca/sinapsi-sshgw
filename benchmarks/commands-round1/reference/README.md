# Reference and scoring

The Lead wrote this Go program from the text of the specification and showed it to no builder. It has two uses: it answers questions like every build, and it compares another program with itself. It uses the standard library only.

| File | Content |
|---|---|
| `core.go`, `encode.go`, `main.go` | The reference: one question in, one answer out, and the frame loop |
| `gen.go` | Made questions |
| `edges.go` | 12,326 questions at limits, added during the round |
| `positions.go` | 31,191 questions that vary the position of the deciding entry, added later in the round |
| `score.go` | Comparison with a program, and nine checks of its frame loop |
| `examples_test.go`, `gen_test.go` | Tests of the reference itself, among them the examples of the specification |

## Score a program

With Go 1.24 or later, in this directory:

```sh
cp ../commands-spec.md . && go test ./...
go build -o reference .
./reference -score /path/to/out/commands -n 250000 -seed 902104217733
```

This prints one JSON object. `pass` is `true` and the exit code is 0 if every answer is the same, byte for byte. `Looser` counts wrong answers that allow more than the reference.

`-n 250000` gives 250,000 made questions, 250,000 with a second seed and 62,500 with changed bytes. With the two fixed suites that makes the 606,017 questions of the report.

During the round the suites grew, so the recorded scores come from three runs with three versions of this program, see [`results/`](../results/README.md).
