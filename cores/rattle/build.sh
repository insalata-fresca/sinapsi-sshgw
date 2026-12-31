#!/bin/sh
# Proves and builds the core. Usage: sh build.sh /path/to/rattle-repo /path/to/output
# The first path is a checkout of github.com/anthropics/rattle after its rattle/bootstrap.sh. Bazel runs in it:
# the package is copied to rattle/sshgw_core for the build and removed afterwards.
# It stops if one proof fails, also one that the program doesn't need, and writes the program only after all of them.
# Optional: BAZEL_ROOT (Bazel's --output_user_root), JOBS (default 8).
set -eu
[ $# = 2 ] || { echo "usage: sh build.sh RATTLE_REPO OUTPUT" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$1" && pwd)
mkdir -p "$2"
out=$(cd "$2" && pwd)
rattle=$repo/rattle
[ -x "$rattle/build/rattle" ] || { echo "$rattle/build/rattle is missing: run bootstrap.sh first" >&2; exit 3; }
[ ! -e "$rattle/sshgw_core" ] || { echo "$rattle/sshgw_core exists already" >&2; exit 3; }
# An older program would look like the result of a build that failed.
[ ! -e "$out/sshgw-core-rattle" ] || { echo "$out/sshgw-core-rattle exists already" >&2; exit 3; }

# The build may not switch a proof off, list an axiom or link foreign code.
if grep -rnE 'axioms|cc_deps|rust_deps|proved|logic' "$here/sshgw_core" --include=BUILD.bazel; then
  echo "a BUILD file weakens the proof" >&2
  exit 4
fi
# No unsafe code. Only the loop over the frames may be partial, because a system call can block.
if grep -rnE '#\[(partial|unconfined)\]|unsafe|extern' "$here/sshgw_core" --include='*.rt' \
  | grep -v '/sshgw_core/program/src/main\.rt:[0-9]*:#\[partial\]$'; then
  echo "code outside of the proof" >&2
  exit 4
fi

trap 'rm -rf "$rattle/sshgw_core"' EXIT
trap 'exit 130' INT TERM
cp -R "$here/sshgw_core" "$rattle/sshgw_core"
cd "$rattle"
# All targets, so with the promises too, which the program itself doesn't use.
${BAZEL:-bazel} ${BAZEL_ROOT:+--output_user_root="$BAZEL_ROOT"} build --jobs="${JOBS:-8}" //sshgw_core/...
bin=bazel-bin/sshgw_core/program

# The toolchain writes a list of axioms only for a target that has some.
[ -d bazel-bin/sshgw_core ] || { echo "bazel-bin/sshgw_core is missing" >&2; exit 5; }
axioms=$(find bazel-bin/sshgw_core -name '*.verdict.axioms')
if [ -n "$axioms" ]; then
  echo "the verdict rests on axioms:" >&2
  printf '%s\n' "$axioms" | sort | while IFS= read -r f; do
    echo "--- $f ---" >&2
    cat "$f" >&2
  done
  exit 5
fi
: > "$out/verdict.axioms"
# The program holds code of Rattle's library, so its licence and notices go with it.
cp -f "$repo/LICENSE" "$out/LICENSE-rattle.txt"
cat "$repo/NOTICE" "$rattle/NOTICE" > "$out/NOTICE-rattle.txt"
sh "$here/third-party.sh" "$repo" > "$out/THIRD-PARTY-rattle.txt"
cp -f "$bin/core_program" "$out/sshgw-core-rattle"
chmod 755 "$out/sshgw-core-rattle"
cd "$out"
sha256sum LICENSE-rattle.txt NOTICE-rattle.txt THIRD-PARTY-rattle.txt sshgw-core-rattle verdict.axioms > SHA256SUMS
cat SHA256SUMS
