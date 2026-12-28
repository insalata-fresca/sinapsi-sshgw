#!/bin/sh
set -eu
./build.sh
blood test core
blood test shim
for test in examples bounds semantics model generated streams; do
    python3 -B "tests/$test.py"
done
