#!/bin/sh
# Builds out/commands from a clean copy and runs all tests on it. In the container: ./run ./check.sh
# CASES sets the number of made inputs of each property test, SEED the first seed.
set -eu
cd "$(dirname "$0")"
echo "b70a91b60704e18c077020696f7c3c552011d05f8159c24ba7c66e89b55159a4  commands-spec.md" | sha256sum -c
./build.sh
target=$(mktemp -d)
trap 'rm -rf "$target"' EXIT
export CARGO_TARGET_DIR="$target" COMMANDS_BIN="$PWD/out/commands" RUSTFLAGS="-D warnings"
cargo test --offline --locked
echo "all right"
