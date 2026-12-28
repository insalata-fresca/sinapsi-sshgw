#!/bin/sh
# Builds out/commands from a clean copy. Runs inside the container, in this folder.
set -eu
cd "$(dirname "$0")"
rm -rf .blood
mkdir -p out
blood build shim.main --release -o out/commands
