#!/bin/sh
set -eu
cargo build --release --offline
mkdir -p out
cp target/release/commands out/commands
chmod +x out/commands
