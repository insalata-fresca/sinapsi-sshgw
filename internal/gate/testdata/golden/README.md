# Differential test fixture

`vectors.jsonl.gz` contains 21,047 synthetic inputs and the expected results
from a legacy C# command and file-policy implementation. Inputs that originally
used deployment names now use fictional examples. The Go test compares those
results with the current gate across three policies. The test runs without
.NET or an SSH server.

`divergences.jsonl` holds one count per rule and policy (0, 1 or 2) on
each line. The last line holds the SHA-256 of the complete divergence list,
encoded as JSON Lines sorted by vector, policy and kind. Each entry uses
Go's JSON encoder and ends with a newline. The test rejects looser decisions
before comparing the summary.

The test stands in the tag v0.3.1. Later versions have other rules and keep the files only for the benchmark:

```sh
go test -v ./internal/gate -run '^TestCSharpGolden$'
```

For local review, set `SSHGW_DIVERGENCE_DUMP` to a new absolute file path
outside the checkout and add `-count=1` to the command. Keep that file
private. After reviewing a rule change, run the same test with
`UPDATE_GOLDEN=divergences` to replace the summary. The Stage 1 benchmark
has a separate frozen classifier and wire checksum.
