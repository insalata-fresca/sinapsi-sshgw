# Web Approver

`sshgw-approver` is an optional Go process with an embedded operator inbox and a local SQLite ledger. It has no SSH client or execution endpoint. A decision applies to the exact ordered batch in the [v2 contract](../spec/approver-http-v2.md). The gateway still checks the caller, command, current policy, server revision, rules, expiry and write audit.

## One operator on one host

This setup needs no message broker and no reverse proxy. A local JSONL file stores the audit and a client token identifies the caller. The [sandbox](sandbox.md) runs the same combination in a container.

Start from a working [read-only profile](read-only.md) with its client token, in the profile directory. Create the audit and ledger directories and two more independent tokens.

```sh
(
set -eC
cd "$HOME/sshgw"
umask 077
mkdir audit approver
openssl rand -hex 32 >approver-token
openssl rand -hex 32 >approver/operator
cat >>config.env <<EOF
SSHGW_AUDIT_FILE="$(pwd -P)/audit/write-audit.jsonl"
SSHGW_APPROVER=http
SSHGW_APPROVER_URL=http://127.0.0.1:9214
SSHGW_APPROVER_TOKEN_FILE=./approver-token
EOF
)
```

The block stops at the first directory or token that already exists, so a repeated run replaces no credential and leaves `config.env` alone.

In `servers.json`, change `writable` and allow only the folders and commands you need. With these values `tee` may write below `/srv/reports`, and each write needs your approval.

```json
"writable": true,
"writeRoots": ["/srv/reports"],
"writeUnits": [],
"writeAllow": ["tee"]
```

Start the approver in one terminal. Set `approver` to the path of the `sshgw-approver` executable.

```sh
cd "$HOME/sshgw" || exit 1
"$approver" -origin http://127.0.0.1:9214 -db approver/ledger.sqlite \
  -token-file approver-token -operator-file approver/operator
```

Check and start the gateway in another clean shell, with `gateway` set as in the read-only guide.

```sh
cd "$HOME/sshgw" || exit 1
set -a && . ./config.env && set +a
"$gateway" check && "$gateway"
```

`check` must report `audit: file`, `client: bearer token` and `approver: http`. Then ask your agent to propose a write with `propose_batch`. Open the returned address, sign in with the content of `approver/operator`, compare the command and choose **Approve once**. The agent must still call `execute-command` with the approval. Afterwards `audit/write-audit.jsonl` holds an intent and a completion with the same `id`.

**Keep the agent away from the operator credential.** An agent that runs under your account can read these files and approve its own request. Run the agent under another account and give it only the client token. A separate account for the approver also protects the ledger from the gateway.

A host administrator can change local history. The [audit file](reference.md#audited-writes) has more rules on its directory, crash recovery and rotation.

## Several hosts or clients

Send the audit to an off-host JetStream stream and let an authenticating proxy name the caller. Set `NATS_URL`, `SSHGW_AUTHZ_NATS_SEED_PATH` and `SSHGW_AUTHZ_NATS_NKEY` instead of `SSHGW_AUDIT_FILE`, and the four `SSHGW_IDENTITY_*` settings instead of `SSHGW_CLIENT_TOKEN_FILE`. You can also change only one of the two. The [reference](reference.md#audited-writes) covers stream permissions and the headers that the proxy must set and remove.

## Local smoke

From the repository root, use the pinned Go image and an isolated network namespace. Build from a clean checkout without secrets or local ledger files.

```sh
docker build -f Containerfile --target source -t sshgw-approver-check .
docker run --rm --network none -e GOPROXY=off sshgw-approver-check ./scripts/smoke-approver.sh
```

The smoke builds a CGO-disabled binary, starts it on loopback with two temporary credentials, approves a synthetic request through the forms and claims a step. It kills and restarts the child against the same ledger, checks that the claim survived, finishes it and checks the next grant. A separate test drives gateway tools with synthetic transport and audit acknowledgements. Go removes the test directories. To check an existing executable, set `SSHGW_SMOKE_APPROVER_BINARY` to its absolute path in the test environment.

## Configuration

Build with `CGO_ENABLED=0 go build -o sshgw-approver ./cmd/sshgw-approver`. The gateway never starts this process. Its own default remains `SSHGW_APPROVER=none`.

Prepare a private local directory (0700) for the database and two different private regular files (0600 or 0400). Each file holds one independently generated high-entropy token. Use at least 128 bits of randomness, encoded as 16 to 4096 printable ASCII characters without spaces or commas. One trailing line ending is accepted. Never put these values in URLs, command arguments or logs.

```sh
./sshgw-approver -listen 127.0.0.1:9214 \
  -origin https://approvals.example.test \
  -db /var/lib/sshgw-approver/ledger.sqlite \
  -token-file /etc/sshgw-approver/gateway \
  -operator-file /etc/sshgw-approver/operator
```

- The listener accepts only literal loopback addresses. The gateway can use `SSHGW_APPROVER_URL=http://127.0.0.1:9214` on the same host. Its `SSHGW_APPROVER_TOKEN_FILE` contains the gateway bearer. For one MCP client on the same host, a [client token](reference.md#authenticate-a-local-client) names the caller. It must differ from the gateway bearer. Otherwise a trusted peer sets the identity headers. Follow [audited writes](reference.md#audited-writes) for identity, audit and gateway settings.
- Use a dedicated HTTPS origin for the phone. Set `-origin` to the browser's exact origin with no path, user, query or fragment. Terminate HTTPS at a trusted local proxy, preserve Host and Origin, and route only `/`, `/style.css` and `/approvals/<id>` to the UI. Keep machine routes and `/healthz` private. Disable caching and request body, cookie and authorization logging. For isolated local testing use an origin such as `http://127.0.0.1:9214`. Cookies are shared across ports on a host.
- The single local account is `operator`. Sign in with the separate operator credential. A new login, sign-out, restart or 30 minutes ends the session. The HTTPS cookie is Secure, host-only, HttpOnly and SameSite Strict. Each decision needs a same-origin POST with the session's form token for that approval and digest. Opening a link only displays a page.
- The inbox lists up to 128 unexpired requests, pending first. Inspect every step in order. Quoted strings preserve spaces and show control, direction and non-ASCII characters as Go escapes. Choose **Deny** or **Approve once**. Refresh to see gateway reports. Approval alone runs nothing. Only a confirmed successful Finish unlocks the next step.

## Optional review notifications

Both connectors are off by default. With an HTTPS `-origin`, add either or both sets of flags to `sshgw-approver`. The process reads the files once at startup. Use separate private regular files (0600 or 0400) outside the repository, one value per file with an optional trailing newline. Invalid configuration stops startup.

| Destination | Flags | File contents |
| --- | --- | --- |
| Slack | `-slack-webhook-file /etc/sshgw-approver/slack` | The HTTPS incoming webhook URL for the selected channel on `hooks.slack.com` |
| Telegram | `-telegram-token-file /etc/sshgw-approver/bot -telegram-chat-id-file /etc/sshgw-approver/chat` | The bot token and the signed numeric chat ID, respectively |

Choose a private channel or chat. Its members and provider can see the review origin, random approval ID and timing. The message says “A request is awaiting review.” and gives the same HTTPS link returned by Open. It requests no link preview. Opening the link never decides a request. Sign in and use the existing Web form to approve or deny. There are no inbound bot endpoints.

After Open commits, each enabled connector independently queues one best-effort POST. A duplicate proposal generates no new notice. Delivery skips expired requests and stops at the earlier of five seconds or proposal expiry. There are no redirects, environment proxies, retries or restart replay. A full queue (32 waiting per connector), shutdown or delivery failure can lose a notice. Check the Web inbox even if chat is quiet. Delivery has no effect on the ledger.

Keep outbound request URLs out of logs because both APIs include credentials in the URL. Remove the corresponding flags and restart to disable a connector. The ledger needs no migration. To test with local TLS fixtures only, run `go test -run '^TestNotification' ./internal/approverserver` in the isolated source image above.

## Storage and recovery

Run one instance on a local filesystem with reliable locking and sync. Keep the directory private. The service creates the ledger with mode 0600 and uses immediate write transactions, a rollback journal and SQLite synchronous EXTRA. The unique claim and event are committed before a receipt is returned. A storage error returns no usable grant or receipt. Never retry an uncertain claim. Check the server and audit history before proposing again.

The service clears command text 24 hours after expiry at startup and at one-minute intervals while running. Monitor retention errors. SQLite secure deletion does not erase filesystem snapshots. Treat the volume, journals and backups as sensitive. Encrypt and restrict copies, rotate command-bearing backups within 24 hours and exclude the volume from longer-lived snapshots. Proposal metadata, digests, operator decisions, timestamps, claims, receipts and outcomes remain for duplicate detection, reconciliation and late Finish. Plan capacity for this growing ledger. Protect it from other writers.

To stop using approvals, stop new writes, reconcile outstanding claims and restart the gateway with read-only settings and the approver disabled. Preserve the ledger for reconciliation. A gateway restart forgets local proposals. A service restart retains them and all claims. Never resume writes from a stale snapshot with live grants. Isolate the restored ledger, restart the gateway, allow all old grants to expire and reconcile the audit trail before accepting fresh proposals.
