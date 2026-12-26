#!/bin/sh
# Tests the SSH client and then the whole gateway against a real OpenSSH server.
#
# Starts, with podman on this machine, two containers at a time:
#   - a server from the pinned OpenSSH image, without network, sshd on 127.0.0.1:2222 inside it
#   - the test image, in the network of that server
# Three runs, each with a new server: SSH client, gateway with the Go core, gateway in compare mode.
#
# Writes one new folder, /tmp/sshgw-integration.XXXXXXXX (mode 700): keys made for this run, server
# logs and the files of the test. It is removed at the end, also after a failure. The two images stay.
#
# Stop by hand with Ctrl-C. Each container ends by itself after at most 17 minutes. If this script was killed:
#   podman ps -a --filter label=sshgw-integration
#   podman stop NAME
#   rm -r /tmp/sshgw-integration.XXXXXXXX
#
# From the repository root:
# podman build --network=host --target test -t localhost/sshgw-test .
# sh internal/sshclient/integration.sh localhost/sshgw-test /absolute/path/of/the/rattle/core
# Without the path the compare run is left out and the script ends with status 3.
set -eu

test_image=${1:?pass a Containerfile test-stage image}
core=${2:-}
core_sum=
if [ -n "$core" ]; then
    case $core in
        /*) ;;
        *) echo "the path of the core must be absolute" >&2; exit 2 ;;
    esac
    [ -f "$core" ] && [ -x "$core" ] || { echo "no program at $core" >&2; exit 2; }
    core_sum=$(sha256sum "$core")
    core_sum=${core_sum%% *}
fi
openssh_image=docker.io/linuxserver/openssh-server@sha256:00c14f1522efda7d73a2c38ac74f2e54b054f113dfc685bd0217c44278ad2867
podman pull --quiet "$openssh_image"

fixture=$(mktemp -d /tmp/sshgw-integration.XXXXXXXX)
server=
tester=$fixture/test.cid
# Only containers that this run has started are stopped, by their own id.
cleanup() {
    set +e
    [ ! -s "$tester" ] || podman stop --ignore --time 2 "$(cat "$tester")" >/dev/null
    [ -z "$server" ] || podman stop --ignore --time 2 "$server" >/dev/null
    rm -rf -- "${fixture:?}"
    if [ -e "$fixture" ]; then
        echo "left behind: $fixture" >&2
    fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
mkdir -m 700 "$fixture/client"
mkdir -m 755 "$fixture/server"

ssh-keygen -q -t ed25519 -N '' -f "$fixture/client/client"
ssh-keygen -q -t ed25519 -N '' -f "$fixture/server/host"
ssh-keygen -q -t ed25519 -N '' -f "$fixture/client/ca"
cp "$fixture/client/ca.pub" "$fixture/server/ca.pub"
cp "$fixture/client/client.pub" "$fixture/server/authorized_keys"
cp "$fixture/server/host.pub" "$fixture/client/host.pub"
cat > "$fixture/server/sshd_config" <<'CONFIG'
Port 2222
ListenAddress 127.0.0.1
HostKey /fixture/host
AuthorizedKeysFile /fixture/authorized_keys
TrustedUserCAKeys /fixture/ca.pub
PermitRootLogin no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
AllowUsers sshfixture
DisableForwarding yes
Subsystem sftp internal-sftp
CONFIG
cat > "$fixture/server/sshd_gateway_config" <<'CONFIG'
Port 2222
ListenAddress 127.0.0.1
HostKey /fixture/host
AuthorizedKeysFile /fixture/authorized_keys
PermitRootLogin no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
AllowUsers demo-ash demo-bash demo-dash
DisableForwarding yes
Subsystem sftp internal-sftp
CONFIG
# The login shell of the gateway accounts notes each command and hands it on unchanged.
# The account says which shell runs it. SFTP does not pass through here.
cat > "$fixture/server/shell" <<'SHELL'
#!/bin/sh
printf '%s %s\n' "$(id -un)" "$(printf '%s' "$2" | base64 | tr -d '\n')" >> /log/commands
case $(id -un) in
    demo-bash) exec bash "$@" ;;
    demo-dash) exec dash "$@" ;;
    *) exec /bin/busybox ash "$@" ;;
esac
SHELL
chmod 755 "$fixture/server/shell"

# start_server COMMANDS [podman options]
start_server() {
    commands=$1
    shift
    server=$(podman run --rm -d --pull=never --network=none --label sshgw-integration \
        --timeout=1000 --cpus 1 --memory 512m --entrypoint /bin/sh \
        -v "$fixture/server:/fixture:ro" "$@" "$openssh_image" -ec "$commands")
    attempt=0
    until podman exec "$server" nc -z 127.0.0.1 2222 >/dev/null 2>&1; do
        attempt=$((attempt + 1))
        if [ "$attempt" -ge 50 ]; then
            podman logs "$server" || true
            cat "$fixture"/*/log/sshd.log 2>/dev/null || true
            exit 1
        fi
        sleep 0.1
    done
    podman exec "$server" /usr/sbin/sshd.pam -V
}

stop_server() {
    podman stop --ignore --time 2 "$server" >/dev/null
    attempt=0
    while podman container exists "$server"; do
        attempt=$((attempt + 1))
        [ "$attempt" -lt 100 ] || { echo "$server did not go away" >&2; exit 1; }
        sleep 0.1
    done
    server=
}

# run_test NAME PACKAGE [podman options]. A skipped or missing test is a failure.
run_test() {
    name=$1
    package=$2
    shift 2
    rm -f "$tester"
    if podman run --rm --pull=never --cidfile "$tester" --label sshgw-integration \
        --timeout=900 --cpus 4 --memory 8g --memory-swap 8g --network "container:$server" \
        -e SSHGW_TEST_ADDR=127.0.0.1:2222 -e GOPROXY=off -v "$fixture/client:/fixture:ro" "$@" "$test_image" \
        go test -race -tags=integration -run "^$name\$" -count=1 -v -timeout=5m "$package" >"$fixture/test.log" 2>&1
    then
        status=0
    else
        status=$?
    fi
    cat "$fixture/test.log"
    [ "$status" -eq 0 ] || exit "$status"
    if grep -q -e '--- SKIP' -e 'no tests to run' "$fixture/test.log" ||
        ! grep -q "^--- PASS: $name " "$fixture/test.log"; then
        echo "$name was skipped or did not run" >&2
        exit 1
    fi
}

start_server 'mkdir -p /run/sshd && adduser -D sshfixture && passwd -d sshfixture >/dev/null
    exec /usr/sbin/sshd.pam -D -e -f /fixture/sshd_config'
run_test TestOpenSSH ./internal/sshclient
stop_server

# gateway MODE [podman options for the test]
gateway() {
    mode=$1
    shift
    run=$fixture/$mode
    mkdir -m 700 "$run"
    mkdir -m 755 "$run/demo" "$run/log"
    : >"$run/log/commands"
    chmod 666 "$run/log/commands"
    echo "gateway test, mode $mode"
    # ash is the shell of the image. bash and dash are used if the image has them.
    start_server 'mkdir -p /run/sshd
        for shell in ash bash dash; do
            if [ "$shell" != ash ] && ! command -v "$shell" >/dev/null; then
                echo "$shell" >>/log/shells-absent
                continue
            fi
            adduser -D -s /fixture/shell "demo-$shell"
            passwd -d "demo-$shell" >/dev/null
            echo "$shell" >>/log/shells
        done
        exec /usr/sbin/sshd.pam -D -E /log/sshd.log -f /fixture/sshd_gateway_config' \
        -v "$run/demo:/srv/demo" -v "$run/log:/log"
    echo "shells tested: $(tr '\n' ' ' <"$run/log/shells")"
    if [ -f "$run/log/shells-absent" ]; then
        echo "not in this image, not tested: $(tr '\n' ' ' <"$run/log/shells-absent")"
    fi
    run_test TestOpenSSHGateway ./internal/sshgw \
        -e "SSHGW_TEST_MODE=$mode" -v "$run/demo:/srv/demo" -v "$run/log:/log:ro" "$@"
    stop_server
}

gateway go
if [ -z "$core" ]; then
    echo "compare run left out: no path of the Rattle core was given" >&2
    exit 3
fi
gateway compare -e SSHGW_CORE=compare -e SSHGW_CORE_PATH=/core -e "SSHGW_CORE_SHA256=$core_sum" -v "$core:/core:ro"
