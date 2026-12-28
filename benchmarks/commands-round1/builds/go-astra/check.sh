#!/bin/sh
set -eu
export CGO_ENABLED=0
./build.sh
go test -count=1 ./src
