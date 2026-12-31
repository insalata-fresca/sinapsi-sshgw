"""Smoke an existing Linux amd64 release archive in a disposable Docker fixture."""

import json
import pathlib
import subprocess
import sys

# Same image and isolated fixture account as internal/e2e/run.sh.
IMAGE = "docker.io/linuxserver/openssh-server@sha256:00c14f1522efda7d73a2c38ac74f2e54b054f113dfc685bd0217c44278ad2867"

FIXTURE = r"""
mkdir -p /run/sshd /fixture /release
cd /release
tar xzf /archive.tar.gz --strip-components=1
sha256sum -c SHA256SUMS >&2
export PATH=/release:$PATH
sinapsi-sshgw version >&2

cd /fixture
ssh-keygen -q -t ed25519 -N '' -f host
ssh-keygen -q -t ed25519 -N '' -f client
pin=$(ssh-keygen -lf host.pub | awk '{print $2}')
printf 'fixture read\n' >report.txt
cat >sshd_config <<'CONFIG'
ListenAddress 127.0.0.1
Port 2222
HostKey /fixture/host
AuthorizedKeysFile /fixture/client.pub
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
AllowUsers fixture
DisableForwarding yes
Subsystem sftp internal-sftp
LogLevel VERBOSE
CONFIG
adduser -D fixture
passwd -d fixture >/dev/null
/usr/sbin/sshd.pam -E /fixture/ssh.log -f /fixture/sshd_config
profile() {
    sinapsi-sshgw init --dir "$1" --alias demo --host 127.0.0.1 --port 2222 \
        --user fixture --key /fixture/client --fingerprint "$2" --read-path /fixture/report.txt >&2
    cd "$1"
    set -a
    . ./config.env
    set +a
}
profile wrong "$(ssh-keygen -lf client.pub | awk '{print $2}')"
if sinapsi-sshgw doctor --ssh demo >probe.log 2>&1; then exit 1; fi
grep 'fingerprint mismatch' probe.log >&2
if grep -q 'Accepted publickey' /fixture/ssh.log; then exit 1; fi
cd /fixture
profile clean "$pin"
connections() { grep -c 'Connection from' /fixture/ssh.log || true; }
before=$(connections)
sinapsi-sshgw check >&2
sinapsi-sshgw doctor >&2
test "$(connections)" = "$before"
sinapsi-sshgw doctor --ssh demo >&2
grep -q 'Accepted publickey' /fixture/ssh.log
if grep -q 'Starting session' /fixture/ssh.log; then exit 1; fi
sinapsi-sshgw >gateway.log 2>&1 &
gateway=$!
for i in $(seq 1 50); do
    if sinapsi-sshgw healthcheck 2>/dev/null; then break; fi
    sleep 0.1
done
sinapsi-sshgw healthcheck
anonymous=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' \
    --data '{}' http://127.0.0.1:9204/mcp)
test "$anonymous" = 401
rpc() {
    curl -fsS --max-time 10 -H "Authorization: Bearer $(cat client-token)" -H 'Content-Type: application/json' \
        -H 'Accept: application/json, text/event-stream' -H 'MCP-Protocol-Version: 2025-11-25' \
        --data "$1" http://127.0.0.1:9204/mcp
    echo
}
rpc '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}'
rpc '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'
rpc '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"execute-command","arguments":{"connectionName":"demo","cmdString":"uname -s"}}}'
rpc '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"read_file","arguments":{"connectionName":"demo","remotePath":"/fixture/report.txt"}}}'
before=$(connections)
rpc '{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"execute-command","arguments":{"connectionName":"demo","cmdString":"touch /home/fixture/refused"}}}'
test "$(connections)" = "$before"
test ! -e /home/fixture/refused
kill -TERM "$gateway"
wait "$gateway"
"""


def main(archive):
    replies = subprocess.check_output([
        "docker", "run", "--rm", "--network=none", "--pull=never",
        "--mount", f"type=bind,src={archive.resolve(strict=True)},dst=/archive.tar.gz,readonly",
        "--entrypoint", "/bin/sh", IMAGE, "-ec", FIXTURE,
    ], text=True)
    init, listing, *calls = [json.loads(line)["result"] for line in replies.splitlines() if line]
    if init["protocolVersion"] != "2025-11-25" or {t["name"] for t in listing["tools"]} != {
        "list-servers", "execute-command", "read_file", "upload",
    }:
        sys.exit("unexpected MCP negotiation or catalog")
    command, read, refused = [json.loads(c["content"][0]["text"]) for c in calls]
    if not command["ok"] or command["exitCode"] != 0 or command["stdout"] != "Linux\n":
        sys.exit("uname failed")
    if not read["ok"] or read["content"] != "fixture read\n":
        sys.exit("read_file failed")
    if refused["ok"] or not refused.get("error") or "stage" not in refused:
        sys.exit("expected a policy refusal")
    print("PASS: pinned OpenSSH, offline checks, authentication without a session, health, MCP list, uname, read_file and write refusal")


if __name__ == "__main__":
    main(pathlib.Path(sys.argv[1]))
