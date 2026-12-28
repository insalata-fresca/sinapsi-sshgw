#!/usr/bin/env bash
set -euo pipefail

./build.sh
go vet ./...
go test -count=1 ./...
go test -fuzz=FuzzProcess -fuzztime=3s .
go test -fuzz=FuzzRun -fuzztime=3s .
go test -fuzz=FuzzStructuredPromises -fuzztime=3s .
