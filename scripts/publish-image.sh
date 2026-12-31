#!/bin/sh
# Push one stored OCI image unchanged. A published version never changes.
# Usage: scripts/publish-image.sh LAYOUT DIGEST IMAGE VERSION [tag]
# Without "tag", push by digest only and check that VERSION is still free or
# already names this digest. With "tag", also give it that name.
set -eu
layout=$(cd "${1:?pass an OCI layout}" && pwd)
digest=${2:?pass its digest}
image=${3:?pass an image name}
name=$image:${4:?pass a version}
mode=${5:-push}
case "$mode" in push | tag) ;; *) echo "unknown mode $mode" >&2; exit 2 ;; esac

docker buildx imagetools create --tag "$image@$digest" "oci-layout://$layout@$digest"
# The repository exists from here on, so "not found" can only mean the version.
if published=$(docker buildx imagetools inspect --format '{{.Manifest.Digest}}' "$name" 2>&1); then
    [ "$published" = "$digest" ] ||
        { echo "$name is already published as $published. Release a new version." >&2; exit 1; }
    echo "$name already is $digest"
    exit 0
fi
case "$published" in
    *"$name: not found") ;;
    *) echo "cannot tell whether $name exists: $published" >&2; exit 1 ;;
esac
[ "$mode" = tag ] || { echo "$name is free"; exit 0; }
docker buildx imagetools create --tag "$name" "$image@$digest"
[ "$(docker buildx imagetools inspect --format '{{.Manifest.Digest}}' "$name")" = "$digest" ]
echo "$name is $digest"
