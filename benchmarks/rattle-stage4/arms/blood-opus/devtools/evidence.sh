#!/bin/bash
# Runs the five clean evidence commands of section 4 inside the sandbox and logs output and exit codes.
cd /work
{
  echo "# $(date -u +%Y-%m-%dT%H:%M:%SZ) $(blood --version)"
  echo '$ rm -rf .blood out && mkdir -p out'
  rm -rf .blood out && mkdir -p out; echo "exit: $?"
  for c in "blood check" "blood lint core shim" "blood test core" "blood test shim" "blood build shim.main --release -o out/gate"; do
    echo "\$ $c"; $c 2>&1; echo "exit: $?"
  done
  echo '$ sha256sum out/gate'; sha256sum out/gate
  echo '$ diff -r /opt/blood-src/pkg/verify pkg/verify'; diff -r /opt/blood-src/pkg/verify pkg/verify; echo "exit: $?"
  echo "# $(date -u +%Y-%m-%dT%H:%M:%SZ) end"
} > verify.log 2>&1
