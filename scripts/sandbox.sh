#!/bin/sh
# One disposable container with OpenSSH, the gateway and the Web Approver.
# Needs Docker or Podman. Uses no existing key, server or broker.
set -eu
unset CDPATH
cd "$(dirname "$0")/.."

usage() {
    cat <<'USAGE'
Usage: scripts/sandbox.sh [--test]

Without options, walk through a read, refusals and a write that you approve in
your browser. The sandbox then stays up for your own MCP client until Ctrl+C.

  --test   approve through the web forms without a person, check every result
           and exit. The container has no network and publishes no port.

SANDBOX_ENGINE    docker or podman (default: the first one that answers)
SANDBOX_MCP_PORT  host port of the gateway on 127.0.0.1 (default 9204)
SANDBOX_WEB_PORT  host port of the approver on 127.0.0.1 (default 9214)
SANDBOX_IMAGE     name of the local image (default localhost/sinapsi-sshgw-sandbox)
USAGE
}
test_mode=
case "$#:${1:-}" in
    0:) ;;
    1:--test) test_mode=1 ;;
    1:-h | 1:--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
esac

engine=${SANDBOX_ENGINE:-}
if [ -z "$engine" ]; then
    for candidate in docker podman; do
        if command -v "$candidate" >/dev/null 2>&1 && "$candidate" info >/dev/null 2>&1; then
            engine=$candidate
            break
        fi
    done
fi
case "$engine" in
    docker | podman) ;;
    '') echo 'Start Docker or Podman first' >&2; exit 1 ;;
    *) echo 'SANDBOX_ENGINE must be docker or podman' >&2; exit 2 ;;
esac
mcp_port=${SANDBOX_MCP_PORT:-9204}
web_port=${SANDBOX_WEB_PORT:-9214}
for port in "$mcp_port" "$web_port"; do
    case "$port" in
        # Go would read a leading zero as octal.
        '' | 0* | *[!0-9]*) echo 'Ports must be decimal numbers without a leading zero' >&2; exit 2 ;;
    esac
done
image=${SANDBOX_IMAGE:-localhost/sinapsi-sshgw-sandbox}
network=
state=$(mktemp -d)

# Remove only what this run created. The engine writes the container ID after
# it has created the container, and the network is set after its creation.
cleanup() {
    status=$?
    trap - EXIT
    if [ -s "$state/container" ]; then
        "$engine" rm -f "$(cat "$state/container")" >/dev/null 2>&1 || :
    fi
    if [ -n "$network" ]; then
        "$engine" network rm "$network" >/dev/null 2>&1 || :
    fi
    rm -f "$state/container" "$state/image" || :
    rmdir "$state" || :
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' HUP INT TERM

# Same OpenSSH release as internal/e2e/run.sh. This digest is its index, so an
# arm64 machine gets a native image.
openssh=docker.io/linuxserver/openssh-server@sha256:ae9a29b4d2cc60991396f770ada9b63bff70dbbdc270975db8abf0d319109dcf
set --
if [ "$engine" = podman ]; then
    set -- --network=host
fi
echo "Building with $engine. The first build downloads the pinned images and Go modules."
{
    cat Containerfile
    cat <<BUILD

FROM build AS sandbox-build
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /out/ ./cmd/sshgw-approver ./cmd/sandbox

FROM $openssh AS sandbox
RUN adduser -D -H -s /sbin/nologin gateway && adduser -D -H -s /sbin/nologin approver && \
    adduser -D demo && passwd -d demo
COPY --from=sandbox-build /out/ /usr/local/bin/
ENTRYPOINT ["/usr/local/bin/sandbox"]
BUILD
} | "$engine" build "$@" --target sandbox --tag "$image" \
    --iidfile "$state/image" -f - .
# Another build can move the name, so run exactly this image.
image=$(cat "$state/image")

# sshd needs to change accounts. Everything else stays without privileges.
set -- --rm --pull=never --cidfile "$state/container" --security-opt no-new-privileges --cap-drop=ALL \
    --cap-add=CHOWN --cap-add=DAC_OVERRIDE --cap-add=FOWNER --cap-add=KILL \
    --cap-add=SETGID --cap-add=SETUID --cap-add=SYS_CHROOT
if [ -n "$test_mode" ]; then
    "$engine" run "$@" --network none "$image" -test
else
    # A network of its own keeps other containers away from the two ports.
    suffix=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
    network=$("$engine" network create "sshgw-sandbox-$suffix")
    "$engine" run "$@" --network "$network" \
        -p "127.0.0.1:$mcp_port:$mcp_port" -p "127.0.0.1:$web_port:$web_port" \
        "$image" -mcp-port "$mcp_port" -web-port "$web_port" \
        -shell "$engine exec"
fi
