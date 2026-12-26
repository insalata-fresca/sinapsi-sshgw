#!/usr/bin/env bash
# Clean evidence build of one final build, as the automatic gate and the auditors ran it.
#   scripts/rebuild.sh evo-verus-astra /path/to/an/empty/folder
# Needs the pinned prover on PATH: Verus 0.2026.12.20.7c69201 with rustc 1.100.1 (VERUS_LIB: folder of vstd, default /opt/verus),
# or Lean 4.37.1 with Lake. No network is used. Prints the SHA-256 of the program at the end.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd); arm=${1:?name of a folder in arms/}; work=${2:?empty folder}
[ -d "$here/arms/$arm" ] || { echo "no such build: $arm" >&2; exit 2; }
mkdir -p "$work"; [ -z "$(ls -A "$work")" ] || { echo "not empty: $work" >&2; exit 2; }
cp -R "$here/arms/$arm/." "$work"; rm -rf "$work/deltas"; cp "$here/../../docs/rattle-stage1-spec.md" "$work/spec.md"
cp "$here/../../docs/rattle-stage1-unicode15-lower.tsv" "$work/unicode15-lower.tsv"; cp "$work/unicode15-lower.tsv" "$work/rattle-stage1-unicode15-lower.tsv"
cd "$work"
case "$arm" in
evo-verus-*)
  rm -rf out; mkdir -p out
  verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
    --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib >out/verify.json 2>out/verify.log
  rustc --edition=2021 -O --crate-name gate shim/main.rs \
    --extern gate_core=out/libgate_core.rlib -L dependency="${VERUS_LIB:-/opt/verus}" -o out/gate
  grep -o '"verified": *[0-9]*\|"errors": *[0-9]*' out/verify.json; bin=out/gate ;;
evo-lean4-*)
  rm -rf .lake
  find . -name "*.lean" -not -path "./.lake/*" -not -name CheckAxioms.lean -not -name lakefile.lean \
    | sed -e "s|^\./||" -e "s|\.lean$||" -e "s|/|.|g" | sort >MODULES.txt
  lake build Gate gate >verify.log 2>&1
  (cd .lake/build/lib/lean && find . -name "*.olean") \
    | sed -e "s|^\./||" -e "s|\.olean$||" -e "s|/|.|g" | sort | diff MODULES.txt -
  # shellcheck disable=SC2046
  lake env leanchecker $(cat MODULES.txt) >>verify.log 2>&1
  lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
  bin=.lake/build/bin/gate ;;
*) echo "unknown build: $arm" >&2; exit 2 ;;
esac
echo "clean evidence build: exit 0"; sha256sum "$bin"
