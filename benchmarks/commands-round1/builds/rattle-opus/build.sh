#!/bin/sh
# Checks every proof of pkg/ and builds out/commands from it.
set -eu
cd "$(dirname "$0")"
exec ./run 'sh commands/build.sh'
