#!/bin/sh
# Independence test of L4 (brief section 7.2): a disposable copy without the L3 model, theorem, validation and examples,
# and without every line marked // [L3]. Run from the workspace directory.
rm -rf scratch/ind && mkdir -p scratch/ind && cp -r core scratch/ind/core && cd scratch/ind/core || exit 1
rm model.rs validate.rs examples.rs && sed -i '\|// \[L3\]|d' ./*.rs && cd - >/dev/null || exit 1
grep -nE 'model|theorem_l3' scratch/ind/core/*.rs | grep -v '://'
stage35-run -- verus --no-cheating --crate-type=lib --crate-name gate_core scratch/ind/core/lib.rs
