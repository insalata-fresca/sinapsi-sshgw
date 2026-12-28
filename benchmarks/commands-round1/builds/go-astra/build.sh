#!/bin/sh
set -eu
export CGO_ENABLED=0
mkdir -p out
go build -buildvcs=false -trimpath -ldflags='-s -w' -o out/commands ./src
