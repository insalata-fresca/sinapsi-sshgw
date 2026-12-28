#!/bin/sh
set -eu
cargo test --offline
./build.sh
cargo test --release --offline --test wrapper
