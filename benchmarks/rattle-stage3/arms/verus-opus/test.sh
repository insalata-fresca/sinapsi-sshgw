#!/bin/bash
# Compiles and runs the tests against out/gate (or $1) in the offline sandbox.
cd "$(dirname "$0")"; G=${1:-out/gate}
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest \
  bash -ec "echo '9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf  rattle-stage1-unicode15-lower.tsv' | sha256sum -c; rustc --edition=2021 -O -A warnings tests/spec_tests.rs -o /tmp/t; /tmp/t ./$G rattle-stage1-unicode15-lower.tsv ${2:-400000}"
