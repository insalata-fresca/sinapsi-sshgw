# Stage 1 benchmark harness

Scores a filter executable that speaks the wire protocol of
[rattle-stage1-spec.md](rattle-stage1-spec.md) section 7 against the Go
reference. Do not give the builder arms anything from this harness.

All harness code carries the `stage1oracle` build tag, so the service binary
and the default build do not contain it. Use Go 1.24.13, the version the
specification pins (`docker.io/library/golang:1.24.13`).

```bash
CGO_ENABLED=0 go build -tags stage1oracle -trimpath -o ./out/ ./cmd/gate-bench ./cmd/gate-bench-ref
go test -tags stage1oracle ./...
./out/gate-bench --candidate /path/to/filter --json score.json   # from the repository root
```

Arguments after the flags are passed to the candidate. Exit code 0 means every
suite is clean, 1 means a failure, 2 means the harness could not run.

| Suite | Content |
| --- | --- |
| `spec` | Expected bytes transcribed from the specification (also judges the reference), caps, status precedence, and process framing (W1 to W4). W5 is covered only by the byte-equality of responses |
| `golden` | The 21,047 C# vectors: lex, evaluate and aggregate frames. Fails on any reference mismatch, a changed case file or reference answer (both pinned by SHA-256), or a verdict looser than C# |
| `heldout` | `testdata/stage1-heldout.bin`, seed 2026122101, frame pairs of request and expected response. `--gen-heldout` rewrites it |
| `fuzz` | `--fuzz-iters` (default 5000) structured, mutated and random frame bodies from `--fuzz-seed`, compared byte for byte |

`--frame-timeout` (default 2s) and `--total-timeout` (default 10m) bound a run.
After 50 process failures in a suite the remaining cases count as not run.

Limits of the reference adapters:

* Aggregation over supplied classes repeats the loop of `Authorizer.Authorize`,
  which cannot take classes without a production change.
  `TestStage1AggregateMatchesAuthorize` compares the two over the corpus.
* Corpus aggregate frames take `rawSecretHit` and classes from the frozen `internal/stage1gate` Go
  classifier, so they test aggregation, not classification.
* Vectors whose path exceeds the 4096-byte cap expect `LIMIT_EXCEEDED` and are
  not compared with C#.
