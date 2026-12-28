#!/bin/sh
# Builds the program and runs every test. Exit code 0 only if all is right. Runs inside the
# container: ./run ./check.sh
set -eu
cd "$(dirname "$0")"
./build.sh
blood check
blood lint core shim
blood test core
blood test shim
python3 tests/blackbox.py "${1:-15000}"
echo "all right"
