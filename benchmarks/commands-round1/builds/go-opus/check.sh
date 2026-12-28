#!/bin/sh
# Builds the program and runs all tests. Run it inside the container: ./run ./check.sh
# Exit code 0 only if everything is right.
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0 GOFLAGS=-mod=mod GOTOOLCHAIN=local GOCACHE="${GOCACHE:-/tmp/gocache}"
./build.sh
go vet ./...
unformatted=$(gofmt -l main.go main_test.go core mutate)
[ -z "$unformatted" ] || { echo "not formatted: $unformatted"; exit 1; }
go test -count=1 ./...
go test -run='^$' -fuzz=FuzzAnswer -fuzztime="${FUZZTIME:-20s}" ./core
echo "all right"
