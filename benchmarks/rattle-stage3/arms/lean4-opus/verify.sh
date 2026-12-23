#!/bin/bash
# Evidence run of the brief (appendix), with the pinned CPU and memory limits.
set -eu
cd "$(dirname "$0")"
rm -rf .lake
find . -name '*.lean' -not -path './.lake/*' -not -name CheckAxioms.lean -not -name lakefile.lean \
  | sed -e 's|^\./||' -e 's|\.lean$||' -e 's|/|.|g' | sort >MODULES.txt
timeout 600 podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/workspace -w /workspace localhost/stage3-lean4-sandbox:latest bash -ec '
lake build Gate gate >verify.log 2>&1
(cd .lake/build/lib/lean && find . -name "*.olean") \
  | sed -e "s|^\./||" -e "s|\.olean$||" -e "s|/|.|g" | sort | diff MODULES.txt -
lake env leanchecker $(cat MODULES.txt) >>verify.log 2>&1
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
'
sha256sum .lake/build/bin/gate
