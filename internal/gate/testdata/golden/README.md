# Differential test fixture

`vectors.jsonl.gz` contains 21,047 synthetic inputs and the expected results
from a legacy C# command and file-policy implementation. Inputs that originally
used deployment names now use fictional examples. The Go test compares those
results with the current gate across three policies. The test runs without
.NET or an SSH server.

`divergences.jsonl` records deliberate, stricter decisions. The test checks
the vector count, rejects looser decisions and compares the observed stricter
decisions against the manifest.

```sh
go test -v ./internal/gate -run '^TestCSharpGolden$'
```
