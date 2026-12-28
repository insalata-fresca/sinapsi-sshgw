#!/usr/bin/env bash
set -euo pipefail

mkdir -p out
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o out/commands ./cmd/commands
