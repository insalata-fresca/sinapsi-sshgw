#!/bin/bash
# Clean evidence run (build.sh), then the derived deliverables: verify.log, verify.json, INVENTORY.tsv, LINES.tsv.
cd "$(dirname "$0")"; ./build.sh; rc=$?
{ echo '$ ./build.sh   (the evidence command of the brief, in the pinned image, with --cpus=8 --memory=16g)'; sed -n '5,10p' build.sh
  echo '--- out/verify.log (stderr of verus; empty when there is no diagnostic)'; cat out/verify.log
  echo '--- verification-results of out/verify.json'; grep -A7 '"verification-results"' out/verify.json
  echo "--- exit code of the container: $rc (bash -e: 0 means that verus and rustc both returned 0)"
  sha256sum out/gate; } > verify.log
cp out/verify.json verify.json
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -c '
  perl tools/inventory.pl > INVENTORY.tsv; perl tools/lines.pl core/*.rs shim/*.rs tests/*.rs tools/*.pl *.sh > LINES.tsv'
exit $rc
