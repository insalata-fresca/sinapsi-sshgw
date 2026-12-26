#!/bin/sh
# Compiles and runs tests/spec_tests.rs on out/gate (random cases as argument). Run from the workspace directory.
mkdir -p scratch
stage35-run -- bash -ec "rustc --edition=2021 -O tests/spec_tests.rs -o scratch/spec_tests 2>scratch/rustc.log
timeout 300 scratch/spec_tests ./out/gate unicode15-lower.tsv ${1:-400000} >scratch/tests.out 2>&1"; code=$?
grep -v '^(opcode' scratch/tests.out; echo "exit $code"; exit $code
