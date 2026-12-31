# Disposable sandbox

One command shows a read, refusals, an approved write with its audit receipt and an expired approval. It uses the real gateway, the real Web Approver and OpenSSH in one throwaway container.

```sh
scripts/sandbox.sh
```

You need a source checkout and Docker or Podman. The first run downloads pinned base images and Go modules and builds the programs. Ctrl+C removes the container and its network. The image stays for the next run.

## What runs

| Process | Account | Listens on, inside the container |
| --- | --- | --- |
| OpenSSH server, the target | `root`, logins as `demo` | `127.0.0.1:2222` |
| `sinapsi-sshgw` with `SSHGW_CLIENT_TOKEN_FILE`, `SSHGW_AUDIT_FILE` and `SSHGW_APPROVER=http` | `gateway` | `127.0.0.1:9204` |
| `sshgw-approver` with its SQLite ledger | `approver` | `127.0.0.1:9214` |

Every key, token and password is random and exists only in the container. The sandbox reads no SSH key, contacts no server and needs no message broker. Only the ports 9204 and 9214 are published, on `127.0.0.1` of your machine. Inside the container a small relay passes them to the loopback listeners, because both services refuse any other listener. The container has a network of its own, so that other containers cannot reach the ports.

## What you see

[The walkthrough](../cmd/sandbox/walk.go) is an ordinary MCP client. It prints each `tools/call` and the answer, and checks the result on the target, in the SSH server log and in the audit file.

1. **Read.** `uname -s` returns `Linux`.
2. **Refusals.** The rules refuse `cat /etc/shadow` and `rm -rf`. A write with `tee` is allowed on this server but gets `approval_required`. The SSH server sees no connection from these calls.
3. **Decision.** `propose_batch` registers one command. Open the printed address, sign in with the printed operator credential and compare the command. After **Approve once** nothing has run yet. A different command under this approval gets `approval_mismatch`. The exact command runs, and a second attempt gets `step_used`. After **Deny** nothing runs and the walkthrough goes on with step 5.
4. **Receipt.** `write-audit.jsonl` holds an `intent` written before the command and a `completion` with the exit code. Both have the same `id`, `approval_id`, `caller` and `cmd_sha256`.
5. **Expiry.** A second proposal lives for about a minute. Approved or not, it gets `approval_expired` afterwards.

Then the sandbox prints a client token and waits. Use it with the [client settings](../README.md#connect-your-mcp-client). The server is called `sandbox` and may write with `tee` below `/srv/sandbox`, each time after an approval. It stops by itself after one hour.

## Run it without a person

```sh
scripts/sandbox.sh --test
```

This mode signs in and approves through the same web forms, checks every step and exits with 0 only if all of them hold. The container has no network and publishes nothing. After the build it takes a little over a minute, because it waits for a real expiry. CI runs it on every pull request.

## Settings

| Variable | Meaning |
| --- | --- |
| `SANDBOX_ENGINE` | `docker` or `podman`. By default the first one that answers |
| `SANDBOX_MCP_PORT` | Port of the gateway, 9204 by default. Decimal, without a leading zero |
| `SANDBOX_WEB_PORT` | Port of the approver, 9214 by default. Same form |
| `SANDBOX_IMAGE` | Name of the local image, `localhost/sinapsi-sshgw-sandbox` by default |

To free the space afterwards, run `docker image rm localhost/sinapsi-sshgw-sandbox`, or the same with `podman`.

## Where the demo differs from a real setup

The target, the gateway and the approver share one container, and the walkthrough runs as its first process with access to all of it. It also prints the operator credential next to the agent's calls. On a real host keep the operator credential and the ledger away from the account that runs the agent, and put the target on another machine. Continue with the [read-only setup](read-only.md) and the [Web Approver](web-approver.md#one-operator-on-one-host).

The [package demo](package-demo.md) tests release archives instead, with JetStream as audit sink and a trusted identity peer.
