#!/bin/sh
# Evidence run of the brief (section 5), then verify.log, verify.json and INVENTORY.tsv. Run from the workspace directory.
CMD='
rm -rf out
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
stage35-run -- bash -ec "$CMD"; code=$?
{ printf "stage35-run -- bash -ec '%s'\n--- out/verify.log\n" "$CMD"; cat out/verify.log; printf -- '--- exit code of the whole command (bash -e, so of every step): %s\n' "$code"; } >verify.log
cp out/verify.json verify.json
[ $code = 0 ] && stage35-run -- bash -ec 'perl tools/inventory.pl >INVENTORY.tsv && perl tools/refs.pl' && grep -A7 '"verification-results"' out/verify.json && sha256sum out/gate && stat -c '%s bytes' out/gate
