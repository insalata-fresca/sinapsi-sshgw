#!/bin/sh
set -eu
CMD='bazel --output_user_root=/work/.cache/bazel build --jobs=8 //commands:commands && cp -f bazel-bin/commands/commands /out/commands && chmod +x /out/commands'
if [ -d /work/rattle-repo/rattle ]; then
  cd /work/rattle-repo/rattle
  exec sh -c "$CMD"
else
  HERE=$(cd "$(dirname "$0")" && pwd)
  exec "$HERE/run" "$CMD"
fi
