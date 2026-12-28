#!/bin/sh
set -eu
bazel --output_user_root=/work/.cache/bazel build --jobs=8 //commands:commands
cp bazel-bin/commands/commands /out/commands
