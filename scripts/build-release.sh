#!/bin/sh
# Build only committed files in the pinned source image, including in a worktree.
# Usage: VERSION=v1.2.3 sh scripts/build-release.sh [TARGET...]
# Without targets, build linux/amd64, linux/arm64 and darwin/arm64 into dist/.
set -eu
cd "$(dirname "$0")/.."
version=${VERSION:-dev}
case "$version" in
  *[!A-Za-z0-9._+-]*) echo "invalid version" >&2; exit 2 ;;
esac
commit=$(git rev-parse --verify HEAD)
if ! git diff --quiet "$commit" --; then
  echo "commit tracked changes before building a release" >&2
  exit 1
fi
mkdir -p dist
image=$(git archive "$commit" | docker build -q -f Containerfile --target source -)
docker run --rm --network none -e GOPROXY=off -v "$PWD/dist:/out" "$image" \
  python3 scripts/package.py "$version" "$commit" "$(git show -s --format=%ct "$commit")" "$@"
