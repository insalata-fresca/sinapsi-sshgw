#!/bin/sh
# Plants bugs in copies of src and prints those that the tests miss. In the container:
# ./run 'mutants/run.sh PART PARTS', each part must end within 10 minutes.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
rustc --edition 2024 -O -o "$work/mutants" mutants/mutants.rs
"$work/mutants" "$PWD" "$work" "$1" "$2"
