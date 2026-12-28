#!/bin/sh
set -eu
mkdir -p out
blood check
blood lint core shim
BLOOD_CC="$PWD/static-cc.sh" blood build shim.main --release -o out/commands
