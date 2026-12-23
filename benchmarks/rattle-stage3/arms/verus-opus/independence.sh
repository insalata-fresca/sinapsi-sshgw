#!/bin/bash
# Test of independence (brief, section 3.2 rule 2). In a disposable copy: delete the L3 model, the L3 theorem,
# the validation files, and every contract clause, invariant, import and assertion marked `// [L3]`.
# I1 to I4 must still check with --no-cheating.
cd "$(dirname "$0")" && rm -rf indep && mkdir indep && cp -r core indep/core
cd indep/core && rm model.rs validate.rs examples.rs && sed -i '/\/\/ \[L3\]/d' ./*.rs && cd ../..
! grep -nE 'model|respond_|fold_classes|theorem_l3|\beval\(|\baggregate\(' indep/core/*.rs | grep -vE '^[^:]*:[0-9]+: *//' | grep .
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest \
  verus --no-cheating --crate-type=lib --crate-name gate_core indep/core/lib.rs; rc=$?
rm -rf indep; echo "exit code $rc"; exit $rc
