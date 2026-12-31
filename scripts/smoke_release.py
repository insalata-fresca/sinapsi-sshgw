#!/usr/bin/env python3
"""Run the gateway and the optional Approver on this machine, without a server.

Pass executables or release archives for this system. The check creates a
profile with init, runs check and doctor, starts both programs on loopback and
makes MCP calls. It needs ssh-keygen and removes its temporary directory.
"""

import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

PROTOCOL = "2025-11-25"
TOOLS = {"list-servers", "execute-command", "read_file", "upload"}


def expect(condition, message):
    if not condition:
        sys.exit("FAIL: " + message)


def run(*args, ok=True, **options):
    done = subprocess.run([str(a) for a in args], stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          text=True, timeout=60, **options)
    expect((done.returncode == 0) == ok, f"{args[0]} {args[1]}: exit {done.returncode}\n{done.stdout}")
    return done.stdout


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def unpack(source, program, work):
    """Return the executable. Check an archive against its sidecar and manifest."""
    source = source.resolve(strict=True)
    if not source.name.endswith(".tar.gz"):
        return source
    sidecar = source.with_name(source.name + ".sha256").read_text()
    expect(sidecar == f"{digest(source)}  {source.name}\n", f"checksum of {source.name}")
    run("tar", "-xzf", source, "-C", work)
    folder = work / source.name.removesuffix(".tar.gz")
    listed = dict(reversed(line.split("  ", 1)) for line in (folder / "SHA256SUMS").read_text().splitlines())
    actual = {str(p.relative_to(folder)): digest(p) for p in folder.rglob("*") if p.is_file()}
    del actual["SHA256SUMS"]
    expect(listed == actual, f"manifest of {source.name}")
    return folder / program


def free_port():
    with socket.create_server(("127.0.0.1", 0)) as listener:
        return listener.getsockname()[1]


def request(url, body=None, token=None):
    headers = {"Accept": "application/json, text/event-stream", "MCP-Protocol-Version": PROTOCOL}
    if token:
        headers["Authorization"] = "Bearer " + token
    if body is not None:
        body = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    try:
        # Ignore proxy settings, everything here is on loopback.
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(urllib.request.Request(url, body, headers), timeout=10) as answer:
            return answer.status, answer.read().decode()
    except urllib.error.HTTPError as error:
        with error:
            return error.code, ""


@contextlib.contextmanager
def serving(command, health, log, **options):
    """Start a program, wait for its health endpoint and require a clean stop."""
    with log.open("w") as out:
        process = subprocess.Popen([str(c) for c in command], stdout=out, stderr=out, **options)
    try:
        deadline = time.monotonic() + 20
        while True:
            with contextlib.suppress(OSError):
                if request(health)[0] == 200:
                    break
            expect(process.poll() is None and time.monotonic() < deadline,
                   f"{command[0]} did not start\n{log.read_text()}")
            time.sleep(0.1)
        yield
        process.send_signal(signal.SIGTERM)
        expect(process.wait(20) == 0, f"{command[0]} did not stop cleanly\n{log.read_text()}")
    finally:
        if process.poll() is None:
            process.kill()
            process.wait()


def check_gateway(gateway, work):
    print(run(gateway, "version"), end="")
    for name in ("client", "host"):
        run("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", work / name)
    pin = run("ssh-keygen", "-lf", work / "host.pub").split()[1]
    closed = free_port()  # nothing listens there, and no call below may try it
    profile = work / "profile"
    init = ("init", "--dir", profile, "--alias", "demo", "--host", "127.0.0.1", "--port", closed,
            "--user", "demo", "--key", work / "client", "--fingerprint", pin, "--read-path", "/srv/demo/report.txt")
    run(gateway, *init)
    modes = {p.name: p.stat().st_mode & 0o777 for p in profile.iterdir()}
    expect(modes == dict.fromkeys(("client-token", "config.env", "servers.json", "site.json"), 0o600)
           and profile.stat().st_mode & 0o777 == 0o700, f"profile files and modes {modes}")
    expect("already exists" in run(gateway, *init, ok=False), "init replaced a profile")

    env = dict(line.split("=", 1) for line in (profile / "config.env").read_text().splitlines())
    env["LISTEN_ADDR"] = f"127.0.0.1:{free_port()}"
    settings = {"cwd": profile, "env": env}
    expect("client: bearer token" in run(gateway, "check", **settings), "check output")
    expect("offline checks passed" in run(gateway, "doctor", **settings), "doctor output")
    run(gateway, "doctor", "--ssh", "demo", ok=False, **settings)

    base = "http://" + env["LISTEN_ADDR"]
    token = (profile / "client-token").read_text().strip()

    def call(method, params, token=token):
        status, answer = request(base + "/mcp", {"jsonrpc": "2.0", "id": 1, "method": method, "params": params}, token)
        expect(status == 200, f"{method}: status {status}")
        return json.loads(answer)["result"]

    with serving([gateway], base + "/healthz", work / "gateway.log", **settings):
        run(gateway, "healthcheck", **settings)
        for wrong in (None, "wrong"):
            expect(request(base + "/mcp", {}, wrong)[0] == 401, "a client without the token got an answer")
        hello = call("initialize", {"protocolVersion": PROTOCOL, "capabilities": {},
                                    "clientInfo": {"name": "smoke", "version": "1"}})
        expect(hello["protocolVersion"] == PROTOCOL, "MCP negotiation")
        expect({t["name"] for t in call("tools/list", {})["tools"]} == TOOLS, "tool catalog")
        listing = call("tools/call", {"name": "list-servers", "arguments": {}})
        expect("demo" in listing["content"][0]["text"], "list-servers")
        for command in ("rm -rf /srv/demo", "cat /etc/shadow", "touch /srv/demo/note"):
            answer = call("tools/call", {"name": "execute-command",
                                         "arguments": {"connectionName": "demo", "cmdString": command}})
            refusal = json.loads(answer["content"][0]["text"])
            expect(refusal["ok"] is False and "stage" in refusal, f"expected a policy refusal for {command}")
    print("PASS: gateway init, check, doctor, health, client token, MCP and refusals")


def check_approver(approver, work):
    print(run(approver, "version"), end="")
    private = work / "approver"
    private.mkdir(mode=0o700)
    for name in ("machine", "operator"):
        (private / name).touch(0o600)
        (private / name).write_text(secrets.token_hex(32))
    address = f"127.0.0.1:{free_port()}"
    base = "http://" + address
    command = [approver, "-listen", address, "-origin", base, "-db", private / "ledger.sqlite",
               "-token-file", private / "machine", "-operator-file", private / "operator"]
    # The second start opens the ledger that the first one created.
    for _ in range(2):
        with serving(command, base + "/healthz", work / "approver.log", env={}):
            pass
    expect((private / "ledger.sqlite").stat().st_size > 0, "empty ledger")
    print("PASS: approver start, health and restart on the same ledger")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("gateway", type=Path, help="executable or .tar.gz with its .sha256")
    parser.add_argument("approver", type=Path, nargs="?", help="the same for sshgw-approver")
    args = parser.parse_args()
    os.umask(0o077)
    host = os.uname()
    print(f"host: {host.sysname} {host.release} {host.machine}")
    with tempfile.TemporaryDirectory() as tmp:
        # macOS names its temporary directory through a symlink.
        work = Path(tmp).resolve()
        check_gateway(unpack(args.gateway, "sinapsi-sshgw", work), work)
        if args.approver:
            check_approver(unpack(args.approver, "sshgw-approver", work), work)


if __name__ == "__main__":
    main()
