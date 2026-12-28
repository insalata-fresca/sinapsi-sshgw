#!/bin/sh
set -eu
exec "$(dirname "$0")/run" 'sh commands/build.sh && python3 commands/test.py'
