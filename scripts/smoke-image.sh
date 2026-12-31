#!/bin/sh
# Run a release image as shipped: user 65532, read-only root, no capabilities.
# Usage: scripts/smoke-image.sh IMAGE [amd64|arm64]
# Needs Docker or Podman (SMOKE_ENGINE) and an image for this machine.
set -eu
image=${1:?pass an image}
want=${2:-}
engine=${SMOKE_ENGINE:-docker}
fail() { echo "FAIL: $1" >&2; exit 1; }

arch=$("$engine" image inspect --format '{{.Architecture}}' "$image")
[ -z "$want" ] || [ "$arch" = "$want" ] || fail "the image is for $arch"
[ "$("$engine" image inspect --format '{{.Config.User}}' "$image")" = 65532:65532 ] || fail "unexpected user"

container=
config=$(mktemp -d)
cleanup() {
    status=$?
    trap - EXIT
    if [ -n "$container" ]; then
        [ "$status" -eq 0 ] || "$engine" logs "$container" >&2 || :
        "$engine" rm -f "$container" >/dev/null || :
    fi
    rm -r "$config"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' HUP INT TERM

printf '%s\n' '{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}' >"$config/site.json"
printf '%s\n' '[{"name":"demo","host":"127.0.0.1","username":"demo","hostKeyFingerprint":"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}]' \
    >"$config/servers.json"
chmod 755 "$config"
chmod 644 "$config/site.json" "$config/servers.json"

set -- --pull=never --read-only --cap-drop=ALL --security-opt no-new-privileges --network none \
    -v "$config:/etc/sshgw:ro" "$image"
"$engine" run --rm "$@" version
"$engine" run --rm "$@" check >/dev/null
container=$("$engine" run -d "$@")
tries=0
until "$engine" exec "$container" /sinapsi-sshgw healthcheck 2>/dev/null; do
    tries=$((tries + 1))
    [ "$tries" -lt 50 ] || fail "no healthy gateway"
    sleep 0.2
done
"$engine" stop "$container" >/dev/null
[ "$("$engine" inspect --format '{{.State.ExitCode}}' "$container")" = 0 ] || fail "the gateway did not stop cleanly"
echo "PASS: $arch image as user 65532 with a read-only root: version, check, health and clean stop"
