#!/bin/sh
# Builds out/commands. Run it inside the container: ./run ./build.sh
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0 GOFLAGS=-mod=mod GOTOOLCHAIN=local GOCACHE="${GOCACHE:-/tmp/gocache}"
mkdir -p out
go build -trimpath -buildvcs=false -ldflags='-s -w' -o out/commands .
