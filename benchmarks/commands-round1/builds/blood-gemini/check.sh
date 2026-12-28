#!/bin/sh
set -eu
blood check
blood lint core shim
blood test core
blood test shim
if [ ! -x out/commands ]; then
    ./build.sh
fi
python3 tests/e2e_binary.py
