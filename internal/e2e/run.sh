#!/bin/sh
# Run from a Podman host with access to the pinned build and fixture images.
set -eu
unset CDPATH
cd "$(dirname "$0")/../.."

# The release image never contains the external core. Require the same pin
# here and in the gateway, including in compare mode.
core=${SSHGW_CORE_PATH:-$(command -v sshgw-core-rattle || :)}
case "$core" in
    /*) ;;
    *) echo 'Set SSHGW_CORE_PATH to the absolute path of the protocol 4 Rattle executable' >&2; exit 1 ;;
esac
core_sum=$(awk '$2 == "sshgw-core-rattle" {print $1}' cores/rattle/SHA256SUMS)
[ -f "$core" ] && [ -x "$core" ] && [ -n "$core_sum" ] && [ "$(sha256sum < "$core" | cut -d ' ' -f 1)" = "$core_sum" ] || {
    echo 'Missing or incorrect Rattle core' >&2
    exit 1
}
grep -qw avx2 /proc/cpuinfo || { echo 'Rattle requires AVX2' >&2; exit 1; }

openssh=docker.io/linuxserver/openssh-server@sha256:00c14f1522efda7d73a2c38ac74f2e54b054f113dfc685bd0217c44278ad2867
nats=docker.io/library/nats@sha256:c991221cdddd53a24893cd18a90faf7a42396108496aed076bb982a349e76484
read -r run_id < /proc/sys/kernel/random/uuid
run=sshgw-e2e-$run_id
source_image=localhost/$run:source
release_image=localhost/$run:release
fixtures=$run-fixtures
target=$run-target
tester=
sshd=
upload_gateway=
gateway=

cleanup() {
    status=$?
    trap - EXIT
    set +e
    for container in "$gateway" "$upload_gateway" "$sshd" "$tester"; do
        [ -n "$container" ] || continue
        if [ "$status" -ne 0 ]; then
            podman logs "$container" >&2
        fi
        podman stop --ignore --time 3 "$container" >/dev/null || status=1
    done
    for volume in "$target" "$fixtures"; do
        if podman volume exists "$volume"; then
            podman volume rm "$volume" >/dev/null || status=1
        fi
    done
    podman image rm --ignore "$release_image" "$source_image" >/dev/null || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

podman pull --quiet "$openssh"
podman pull --quiet "$nats"
# Let the test stop and restart the pinned broker without access to Podman.
# Use the image's entrypoint as the source of the fixture executable.
broker_path=$(podman image inspect --format '{{index .Config.Entrypoint 0}}' "$nats")
{
    cat Containerfile
    printf '\nFROM source AS e2e\nCOPY --from=%s %s /usr/local/bin/e2e-broker\n' "$nats" "$broker_path"
} | podman build --layers --network=host --target e2e --tag "$source_image" -f - .
podman build --layers --format=docker --network=host --tag "$release_image" -f Containerfile .

# All peers share a private, loopback-only container network namespace. The
# approver uses the HTTP contract's loopback exception. No ports are published.
podman volume create "$fixtures" >/dev/null
podman volume create "$target" >/dev/null
tester=$(podman run --rm -d --pull=never --timeout=420 --stop-signal SIGKILL --network none \
    -v "$fixtures:/fixture" -v "$target:/srv/e2e" -e GOPROXY=off "$source_image" sleep 420)
podman exec "$tester" go test -race -c -tags=e2e -o /tmp/sshgw-e2e ./internal/e2e
podman exec "$tester" /tmp/sshgw-e2e -test.v -test.run '^TestPrepareFixtures$'

sshd=$(podman run --rm -d --pull=never --timeout=300 --network "container:$tester" \
    --entrypoint /bin/sh -v "$fixtures:/fixture:ro" -v "$target:/srv/e2e" "$openssh" -ec '
        mkdir -p /run/sshd
        adduser -D -s /fixture/ssh/shell fixture
        passwd -d fixture >/dev/null
        exec /usr/sbin/sshd.pam -D -e -f /fixture/ssh/sshd_config
    ')

publisher=$(podman exec "$tester" cat /fixture/publisher.public)
start_gateway() {
    port=$1 uploads=$2 registry=$3
    shift 3
    podman run --rm -d --pull=never --timeout=240 --network "container:$tester" \
        -v "$fixtures:/fixture:ro" "$@" --env-file /dev/stdin "$release_image" <<EOF_ENV
LISTEN_ADDR=127.0.0.1:$port
SSHGW_UPLOAD_ADDR=127.0.0.1:$uploads
SSHGW_UPLOAD_PEP_IP=127.0.0.1
SSHGW_CONFIG_FILE=/fixture/$registry
SSHGW_SITE_FILE=/fixture/site.json
SSHGW_CORE=$mode
SSHGW_APPROVED_START_WINDOW_MS=2000
NATS_URL=nats://127.0.0.1:4222
NATS_CONNECT_TIMEOUT_MS=2000
SSHGW_AUTHZ_NATS_SEED_PATH=/fixture/publisher.seed
SSHGW_AUTHZ_NATS_NKEY=$publisher
SSHGW_SUBJECT_PREFIX=e2e
SSHGW_APPROVER=http
SSHGW_APPROVER_URL=http://127.0.0.1:9205
SSHGW_APPROVER_TOKEN_FILE=/fixture/approver-token
SSHGW_IDENTITY_PEER_IP=127.0.0.1
SSHGW_IDENTITY_CALLER_HEADER=X-Fixture-Caller
SSHGW_IDENTITY_ROLE_HEADER=X-Fixture-Role
SSHGW_IDENTITY_ROLE=fixture
EOF_ENV
}

# TestGateway owns the broker. Wait for stream provisioning before either
# gateway starts its one-time discovery. Reuse the target and count deltas.
for mode in go external compare; do
    echo "Testing core: $mode"
    podman exec -e "E2E_CORE=$mode" "$tester" /tmp/sshgw-e2e -test.v -test.timeout=180s -test.run '^TestGateway$' &
    suite=$!
    podman exec "$tester" /tmp/sshgw-e2e -test.v -test.run '^TestProvisionJetStream$'
    if [ "$mode" = go ]; then
        upload_gateway=$(start_gateway 9207 9208 uploads.json)
        gateway=$(start_gateway 9204 9206 servers.json)
        # The suite requests a real restart after opening two approvals.
        # Only the host controls containers. The fixture has no runtime socket.
        podman exec "$tester" timeout 45 sh -ec 'until test -f /fixture/restart; do sleep 0.1; done'
        podman stop --time 3 "$gateway" >/dev/null
        gateway=$(start_gateway 9204 9206 changed.json)
        podman exec "$tester" touch /fixture/restarted
    else
        gateway=$(start_gateway 9204 9206 servers.json \
            -v "$core:/core:ro" -e SSHGW_CORE_PATH=/core -e "SSHGW_CORE_SHA256=$core_sum")
    fi
    wait "$suite"
    podman stop --time 3 "$gateway" >/dev/null
    gateway=
    if [ -n "$upload_gateway" ]; then
        podman stop --time 3 "$upload_gateway" >/dev/null
        upload_gateway=
    fi
done
