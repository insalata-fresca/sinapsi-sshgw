#!/bin/sh
set -eu
mkdir -p out
rustc --edition=2024 -C opt-level=3 -C target-feature=+crt-static -C strip=symbols \
    -C overflow-checks=yes -C panic=abort src/main.rs -o out/commands
