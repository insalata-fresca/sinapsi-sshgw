#!/bin/sh
# Builds out/commands, a static program. Run it in the container: ./run ./build.sh
set -eu
cd "$(dirname "$0")"
target=$(mktemp -d)
trap 'rm -rf "$target"' EXIT
RUSTFLAGS="-C target-feature=+crt-static" CARGO_TARGET_DIR="$target" \
    cargo build --release --offline --locked --target x86_64-unknown-linux-gnu
mkdir -p out
cp "$target/x86_64-unknown-linux-gnu/release/commands" out/commands
