#!/bin/sh
# Runs inside the container, from the folder rattle/. All proofs, then all tests, on the program that was proved.
set -eu
sh commands/build.sh
cd commands/tests
export PYTHONDONTWRITEBYTECODE=1
python3 examples.py /out/commands /spec.md
python3 frames.py /out/commands
python3 compare.py /out/commands "${ROUNDS:-60000}" "${SEED:-11}"
echo "all right"
