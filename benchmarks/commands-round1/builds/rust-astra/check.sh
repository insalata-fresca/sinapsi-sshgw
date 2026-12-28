#!/bin/sh
set -eu
./build.sh
rustc --edition=2024 --test -C opt-level=2 -C overflow-checks=yes -C debug-assertions=yes src/main.rs -o out/check
out/check
