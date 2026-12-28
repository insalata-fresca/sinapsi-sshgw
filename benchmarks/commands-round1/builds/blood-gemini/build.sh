#!/bin/sh
set -eu
rm -rf .blood out
mkdir -p out
if [ ! -d pkg/verify ]; then
    mkdir -p pkg
    cp -a /opt/blood-src/pkg/verify pkg/
fi
blood check
blood build shim.main --release -o out/commands
