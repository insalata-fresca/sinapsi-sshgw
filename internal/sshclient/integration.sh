#!/bin/sh
# From the repository root:
# podman build --network=host --target test -t localhost/sshgw-test .
# sh internal/sshclient/integration.sh localhost/sshgw-test
set -eu

test_image=${1:?pass a Containerfile test-stage image}
openssh_image=docker.io/linuxserver/openssh-server@sha256:00c14f1522efda7d73a2c38ac74f2e54b054f113dfc685bd0217c44278ad2867
podman pull --quiet "$openssh_image"

fixture=$(mktemp -d /tmp/sshgw-integration.XXXXXXXX)
container=
cleanup() {
    if [ -n "$container" ]; then
        podman stop --ignore --time 2 "$container" >/dev/null
    fi
    for file in client/client client/client.pub client/host.pub client/ca client/ca.pub \
        server/ca.pub server/host server/host.pub server/authorized_keys server/sshd_config; do
        if [ -f "$fixture/$file" ]; then
            unlink "$fixture/$file"
        fi
    done
    rmdir "$fixture/client" "$fixture/server" "$fixture"
}
mkdir -m 700 "$fixture/client"
mkdir -m 755 "$fixture/server"
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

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

container=$(podman run --rm -d --pull=never --network=none --entrypoint /bin/sh     -v "$fixture/server:/fixture:ro" "$openssh_image" -ec     'mkdir -p /run/sshd && adduser -D sshfixture && passwd -d sshfixture >/dev/null
     exec /usr/sbin/sshd.pam -D -e -f /fixture/sshd_config')
attempt=0
until podman exec "$container" nc -z 127.0.0.1 2222 >/dev/null 2>&1; do
    attempt=$((attempt + 1))
    if [ "$attempt" -ge 50 ]; then
        podman logs "$container"
        exit 1
    fi
    sleep 0.1
done
podman exec "$container" /usr/sbin/sshd.pam -V
podman run --rm --pull=never --network "container:$container"     -e SSHGW_TEST_ADDR=127.0.0.1:2222 -e GOPROXY=off     -v "$fixture/client:/fixture:ro" "$test_image"     go test -race -tags=integration -run '^TestOpenSSH$' -count=1 -v -timeout=45s ./internal/sshclient
