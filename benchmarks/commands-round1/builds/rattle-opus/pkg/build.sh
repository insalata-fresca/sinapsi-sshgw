#!/bin/sh
# Runs inside the container, from the folder rattle/. The build fails unless every proof checks.
set -eu
bazel --output_user_root=/work/.cache/bazel build --jobs=8 //commands:commands
cp -f bazel-bin/commands/commands /out/commands
