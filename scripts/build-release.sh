#!/bin/sh
# Run from any directory in a git checkout. VERSION defaults to a local build.
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
version=${VERSION:-dev}
case "$version" in
  *[!A-Za-z0-9._+-]*) echo "invalid version" >&2; exit 2 ;;
esac
commit=$(git rev-parse --verify HEAD)
if ! git diff --quiet HEAD --; then
  echo "commit tracked changes before building a release" >&2
  exit 1
fi
name=sinapsi-sshgw-$version-linux-amd64
mkdir -p dist
mkdir "dist/$name"
GOOS=linux GOARCH=amd64 "${GO:-go}" build -trimpath -buildvcs=false \
  -ldflags="-X main.version=$version -X main.commit=$commit" \
  -o "dist/$name/sinapsi-sshgw" ./cmd/sinapsi-sshgw
files="LICENSE THIRD_PARTY_NOTICES UNICODE-LICENSE.txt config.env.example servers.json.example site.json.example"
# shellcheck disable=SC2086
cp $files "dist/$name/"
mkdir "dist/$name/rules"
tables="00-policy.txt 10-text.txt 20-system.txt 30-services.txt"
for file in $tables; do
  cp "rules/table/$file" "dist/$name/rules/$file"
  files="$files rules/$file"
done
cd "dist/$name"
# shellcheck disable=SC2086
sha256sum $files sinapsi-sshgw > SHA256SUMS
cd ..
chmod 755 "$name" "$name/rules" "$name/sinapsi-sshgw"
(cd "$name" && chmod 644 $files SHA256SUMS)
# Fixed order, owner and time, so that the same commit gives the same archive.
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$(git show -s --format=%ct HEAD)" -cf - "$name" | gzip -n -9 > "$name.tar.gz"
sha256sum "$name.tar.gz" > "$name.tar.gz.sha256"
