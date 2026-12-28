#!/bin/sh
# All proofs and all tests. The exit code is 0 only if all is right.
set -eu
cd "$(dirname "$0")"
exec ./run 'sh commands/check.sh'
