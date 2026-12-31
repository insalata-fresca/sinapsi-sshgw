# Reference

Settings, audited writes, approvals, uploads and limits. Start with the [README](../README.md), the [sandbox](sandbox.md) or the [read-only setup](read-only.md).

The gateway exposes four MCP tools over HTTP, and a fifth, `propose_batch`, with an approver. Clients select a server by name, run a command, read a file or request a single-use upload ticket. The owner chooses the servers, the rules and the decision core.

**Upgrading from v0.3.1?** [Check the changes first](upgrading.md#from-v031-to-v040). On servers with `writable` or `writeDenyTokens`, more files can be read here than with v0.3.1. In v0.4.0, `external` means that the external program decides alone.

## Check and start

Build with Go 1.25 or later, or use the gateway executable from a verified archive.

```sh
go build -o sinapsi-sshgw ./cmd/sinapsi-sshgw
export SSHGW_SITE_FILE=./site.json.example
export SSHGW_CONFIG_FILE=./servers.json.example
export SSHGW_REQUIRE_HOST_KEY_PIN=true
./sinapsi-sshgw check
```

The example names a fictional server. Replace the host, user, key path and fingerprint before use. Choose a dedicated account with few rights and a POSIX shell. Keep private keys outside the repository. Mount them read-only.

`check` starts the selected core and checks the rules and server settings offline. It names the deciding core, then prints each rule file and SHA-256, the combined `tableId`, one line per server and the configured audit sink. Unknown `SSHGW_*` settings and duplicate fields stop startup and `check`. Exit 1 means a check failed. Review missing host key pins, unconfirmed samples and unchecked patterns even on exit 0. It cannot verify DNS, SSH access, file contents on a server or broker coverage.

Start with `./sinapsi-sshgw`. The default address is `127.0.0.1:9204`. The container sets `LISTEN_ADDR=:9204`. Protect `/mcp` with authentication before giving remote clients access. For one client on the same host, [set a bearer token](#authenticate-a-local-client). Run `./sinapsi-sshgw healthcheck` with the same listener settings to check availability. Restart after changing rules or settings.

Compare two rules and site snapshots with the [offline policy diff](diff.md).

## Authenticate a local client

Any local process can reach a loopback listener, so a loopback address alone identifies nobody. With a client token the gateway answers `/mcp` only for loopback peers that send `Authorization: Bearer <token>`.

`init` creates such a token and its setting in every new profile. For any other setup prepare a new private file with one independently generated high-entropy token of at least 128 bits. Set `SSHGW_CLIENT_TOKEN_FILE` to its path and run `./sinapsi-sshgw check`. Expect `client: bearer token, caller "local-operator"`.

| Setting | Meaning |
| --- | --- |
| `SSHGW_CLIENT_TOKEN_FILE` | File with the token, 16 to 4096 printable ASCII characters without spaces or commas on one line. A regular file with mode `0600` or `0400`, not a symlink. It is read once at start. It must differ from the approver token and not contain it |
| `SSHGW_CLIENT_CALLER` | Name of the caller in write audit records and approvals, `local-operator` by default. Up to 256 printable ASCII characters without spaces or commas. It must not contain the client or approver token |

- `LISTEN_ADDR` or `SSHGW_MCP_HOST` must name `127.0.0.1` or `::1`. Other addresses and names such as `localhost` stop startup, `check` and `doctor`.
- A missing or wrong token gets status 401 and a peer outside loopback gets 403. `/healthz` needs no token.
- The mode excludes every `SSHGW_IDENTITY_*` setting. Identity headers have no effect.
- With `SSHGW_APPROVER=http` the token identifies the caller, so no reverse proxy is needed. The approver stays a separate process with its own token and operator login. The two tokens must differ. An approval still needs a decision in the approver, covers the exact command, server and settings, expires and needs the write audit.
- A call that contains the token in a command, path or other text argument is refused.

The token authenticates whoever can read the file. Keep it from other accounts and out of commands and logs. Traffic is plain HTTP on loopback. To rotate the token, replace the file, restart the gateway and update the client.

## Choosing a core

- `SSHGW_CORE=go` is the default. Leave the program path and checksum unset.
- `SSHGW_CORE=compare` asks Go and the external program the same question. Any difference in the reply refuses the request. The log and event give `question_sha256`, the SHA-256 of the body including the operation byte.
- `SSHGW_CORE=external` trusts the external program alone. A wrong answer can allow too much. An exam cannot find every mistake.

Both external modes need Linux, an absolute `SSHGW_CORE_PATH` and the program's SHA-256 in `SSHGW_CORE_SHA256`. Verify the download first. For example, with the Rattle program in the current folder:

```sh
export SSHGW_CORE=compare SSHGW_CORE_PATH="$PWD/sshgw-core-rattle"
export SSHGW_CORE_SHA256="$(sha256sum "$SSHGW_CORE_PATH" | cut -d ' ' -f 1)"
./sinapsi-sshgw check
```

The gateway checks the sealed executable and starts a separate process per question with gateway permissions. Only run trusted programs. A child in its own process group or session can survive. `hello` and all five subsequent [protocol 4 operations](../spec/core-v4.md#section-11-wire-format) are required. There is no fallback.

`SSHGW_CORE_TIMEOUT_MS` defaults to 10000 and accepts 100 to 60000. A missing, late or broken reply refuses the question. During recovery `/healthz` returns 503. The gateway attempts at most five restarts per minute. A wait of ten seconds for a core slot ends with `decision core busy`.

To upgrade `external` or `compare` from v0.4.0, install a [matching external core](upgrading.md#external-and-compare-mode).

## Decisions, cores and rules

The release archive includes `rules/00-policy.txt`, `rules/10-text.txt`, `rules/20-system.txt` and `rules/30-services.txt`. Verify the extracted files with `sha256sum -c SHA256SUMS`. The gateway uses its embedded copies unless `SSHGW_RULES` lists replacements.

[The rule guide](../rules/README.md) explains the embedded table and `SSHGW_RULES`. The gateway checks both the requested and resolved paths for `read_file`. Set `readFilePolicy.allow` and `readFilePolicy.deny` to lists of path patterns. Protected files stay blocked even with an explicit allowlist.

In [the site file](../site.json.example) all three arrays are required. Use `[]` for an empty list.

- `excludedServerNames` blocks labels and numeric IDs, including padded IDs and their CT labels.
- `excludedAddresses` blocks literal addresses, DNS answers and actual destinations.
- `deniedWords` combines with each server's `writeDenyTokens` for all questions. Numeric terms match entire digit runs, ignoring leading zeros. Setting `writeDenyTokens` also filters command output.

For user certificates, set `certificate` to the signed public certificate file and `privateKey` to its matching key file. The client rereads both on each connection. Invalid certificates stop authentication.

## Audited writes

The [upgrade guide](upgrading.md#review-read-access-before-switching) shows how to close newly readable folders and replace common commands such as `ps aux`. Some commands, including `top -bn1` and `tail -f`, have no replacement.

A server can list exact whole-disk aliases in `disks`, for example `["/dev/disk/by-id/example-disk-a"]`. The default is empty. Only a `disk` argument in the [rule table](../spec/core-v4.md) can match a listed alias. Listing a disk grants no general file access or write permission.

For a `disk-check` partition write, the gateway checks the disk after the audit intent and before using approval. The same check applies to standing permissions. The server needs trusted by-id aliases, `/usr/bin/lsblk`, `/usr/sbin/sgdisk` and concurrent SSH session channels. Use a single creation or deletion command. The gateway requires a whole disk with 512-byte logical and physical sectors and a [clean GPT](../spec/sgdisk-output.md). It checks the exact change again after the attempt. A failed preflight leaves approval unspent. An unconfirmed result stops the batch even after exit 0. Inspect the disk before deciding what to do next. Another administrator can still change the disk between reads and execution.

Use `writable: true`, `writeUnits`, `writeRoots` and a narrow `writeAllow`. Commands need a matching `writeRuns` entry to run without asking. The public gateway cannot issue approvals. [Example and rollback](upgrading.md#from-v031-to-v040).

Choose one audit sink for commands and uploads. Without one, `check` reports `audit: none`, command writes fail closed and the upload listener cannot start.

- **Single operator on Unix.** Set `SSHGW_AUDIT_FILE=/var/lib/sshgw/write-audit.jsonl` for crash-durable local audit without a broker. Use a dedicated, persistent directory that the gateway can read, search and write. Keep it private and outside any upload or command write roots. Use a clean absolute path without symlinks or control characters. The gateway creates a regular file with mode `0600` on first use or appends to an existing one with that mode. It syncs the directory on open and calls `fsync` after each newline-terminated JSON write record, including refusals. The objects match JetStream write records. Read decisions and upload notifications stay out of the file. A host administrator can alter or remove local history.
- **Production or multiple hosts.** Use an off-host JetStream stream covering `sinapsi.audit.sshgw.write.>` with acknowledgements and append-only publisher permissions. Set `NATS_URL`, `SSHGW_AUTHZ_NATS_SEED_PATH` and `SSHGW_AUTHZ_NATS_NKEY`. Permit discovery and publishing and keep stream administration separate from the gateway.

The gateway infers the sink from those settings. Optionally set `SSHGW_AUDIT_SINK=file` or `SSHGW_AUDIT_SINK=nats` to require that configuration. Combining the file with either scoped NATS credential or an explicit NATS selection stops both startup and `check`. There is no fallback. The offline check inspects the directory, file type and permissions without creating or writing the file. It also checks that a nonempty log ends with a newline. It cannot test actual sync or broker availability.

Both sinks require a confirmed intent, a journal entry on standard output and a reserved completion slot before command dispatch. JetStream mode verifies remote parent directories before the intent. File mode stores the intent first because parent verification itself uses SSH. After both checks, the gateway opens a command channel, checks start limits, uses the approval once, rechecks the limits and runs the command. The limits cover the start window, approval expiry, request lifetime and unchanged server settings. An unavailable audit sink or server leaves approval unspent. If the process dies or a limit passes after use, the approval is spent without a run. A standing `writeRuns` permission follows the same path without approval use or a start window.

Match records by `id`. A canceled request can leave an intent followed by a `deny` record with `outcome: "not_started"`. Investigate `WRITE_AUDIT_BACKFILL_REQUIRED`. A file open, write or sync failure disables writes until restart. Check disk space and permissions, preserve the log and reconcile incomplete records against the server and journal before restarting. On shutdown HTTP requests get up to 10 seconds and the file worker up to 12 more, with a warning if that wait expires. Give the service or container a stop timeout of at least 25 seconds, for example `--stop-timeout 25`. Stop the gateway before rotating the file. Keep a single gateway writer per file.

### Recover a torn audit file

A crash or forced stop during a write can leave a last line without its newline. The gateway never appends to such a file. `check` and startup report `SSHGW_AUDIT_FILE: incomplete last record`.

1. Keep the gateway stopped and copy the file with its torn tail to a safe place.
2. Reconcile the last records by `id` against the gateway journal, the approver ledger if used and the server. An intent without a completion means that the command may have run.
3. Rename the original and preserve it. The gateway creates a new file on the next write. Leave the torn line as it is.
4. Run `check`, then start the gateway.

### Approve single commands

`SSHGW_APPROVED_START_WINDOW_MS` sets how late after its arrival an approved request may still start its command, 20000 by default and 120000 at most. Keep it below the shortest client or proxy timeout. It has no effect without an approver.

**There is no approver by default**, and then every approval ends as a refusal. Use the optional [Web Approver](web-approver.md) for a single operator, or another service that follows the [HTTP contract](../spec/approver-http-v2.md).

| Setting | Meaning |
| --- | --- |
| `SSHGW_APPROVER` | `none` (default) or `http` |
| `SSHGW_APPROVER_URL` | Base URL of the approver. HTTPS, or HTTP with a literal loopback address such as `http://127.0.0.1:8080` |
| `SSHGW_APPROVER_TOKEN_FILE` | File with the bearer token, 16 to 4096 printable ASCII characters on one line. It is read at start. There is no setting for the token itself |

With `http`, the URL, the token file and either a [client token](#authenticate-a-local-client) or all four identity settings below are required, otherwise the gateway does not start. `check` tests the settings without contacting the approver. The other approver settings have no effect with `none`.

The gateway sends each request once, for at most 10 seconds. It follows no redirect, uses no proxy and accepts at most 512 KiB. For a private certificate authority set `SSL_CERT_FILE`. An answer that is lost, too large or against the contract never runs a command. The log names the cause. A call that contains the token in a command, path or other text argument is refused.

With an approver, `propose_batch` takes 1 to 20 commands for one server and a lifetime `ttl_seconds` of 60 to 900 seconds, 600 by default. Near either limit, an approver with a different clock can refuse the proposal. The gateway asks the core about every command, registers the batch and answers with `approval_id`, `expires_at`, the numbered steps and, if the approver gives one, the `url` where a person can decide. A batch with a refused command or a plain read is not registered. **Neither the proposal nor its approval runs anything.** Each step needs its own `execute-command` call, and everything is checked again.

A step opens only after the one before it ended with exit code 0, its completion record was acknowledged and the approver confirmed the result. Anything else halts the batch: a claimed step is not retried and the rest must be proposed again. If the approver does not confirm the result within 12 seconds, the answer carries `approval_result_unconfirmed: true` and keeps its exit code.

The output of an approved command loses every line that contains a refused word of the server or looks like a credential, and whole PEM blocks. A last line gives their number. The filter knows common names such as `password` and `token`. It cannot recognize a secret that stands alone on a line.

A call names one approved step with `approvalId` and `seq_index`. Only this approval counts. The gateway compares the command, the server, its settings and the caller with what it proposed. If they differ, the answer has `code: "approval_mismatch"` and nothing runs, even if another approval or a `writeRuns` entry would fit. A call without `approvalId` never uses an approval. Of several identical requests exactly one can win a step, and a step is claimed at most once, also when the answer of the approver gets lost. Proposals are kept in memory, at most 128, until they expire. After a restart, propose again.

An approval belongs to the caller that proposed it. With a client token this is `SSHGW_CLIENT_CALLER`. Otherwise the gateway takes the caller from two headers that one trusted peer sets. Each must appear exactly once.

| Setting | Meaning |
| --- | --- |
| `SSHGW_IDENTITY_PEER_IP` | Address of the trusted peer |
| `SSHGW_IDENTITY_CALLER_HEADER` | Name of the header with the caller |
| `SSHGW_IDENTITY_ROLE_HEADER` | Name of the header with the role |
| `SSHGW_IDENTITY_ROLE` | The one role that may propose and use approvals |

Set all four or none. An approver without a client token needs them. The peer must remove these headers from the requests of its clients. The settings are checked at start and have no other effect without an approver.

### Results of writes and uploads

A write that passed the decision and the parent checks but did not start answers `outcome: "not_started"`. With an approval, `approval_state` says `unspent`, `refused`, `unknown` or `spent`. The completion record carries the same two fields. Its `outcome` can also be `exited` or `unknown_remote_outcome`: then the command may have run.

An expired approval or an unavailable approver during lookup also gives `not_started`. This describes only the current attempt. The response omits `approval_state` because an earlier attempt may already have claimed the step.

A lost SSH exec reply without an exit status or signal gives `unknown_remote_outcome`. Check the server before repeating the command. If the connection drops after the exit status arrives, the write result keeps the exit code, reports `outcome: "exited"` and marks the output incomplete. If the server reports only an exit signal, the write result has `outcome: "exited"` and `exitSignal`, and the completion has `exit_signal`. Neither has an exit code unless the server sent one. Signal names outside the standard SSH list appear as `UNKNOWN`. A signal halts an approved batch.

The answer to a write waits up to 12 seconds for the acknowledgement of its completion record, even if the client disconnects. If it is lost, late or dropped, the answer carries `completion_audit_unconfirmed: true` and keeps its exit code. A plain text transport error carries the same name. The command may have run. Check the server before repeating it.

In NATS mode, set `SSHGW_SUBJECT_PREFIX` to change the `sinapsi` namespace used by decision, upload and write audit subjects. Use dot-separated tokens made of ASCII letters, digits, underscores or hyphens. Apply the same prefix to broker grants and the write stream's subject filter. The CloudEvents type uses `CLOUDEVENTS_TYPE_PREFIX` followed by the resulting subject. Unsent successful uploads log `UPLOAD_EMIT_STATUS=NOT_EMITTED_BACKFILL_REQUIRED` by default. Set `SSHGW_UPLOAD_EMIT_LOG_MARKER` to change the name before the equals sign.

When writable targets or enabled uploads are configured, the NATS publisher discovers the write stream at startup in the background. Discovery allows the configured NATS connection timeout plus five seconds. In this mode, command writes and uploads require a discovered stream and an acknowledgement. Decision telemetry can publish on the connected broker while discovery is pending.

With NATS, check decision events as well as the write audit. Some refused writes now appear only in decision events, including `SERVER_WORD`, `NET_REFUSED` and `BAD_ARGUMENT`.

Set `writable` to false to stop command writes. Uploads have a separate listener and policy. Leave uploads disabled unless the listener is protected. Configure a verified host key pin and `uploadEventTarget`. Each `uploadPaths` pattern must start with an explicit folder in `writeRoots` followed by a slash. The core checks the final path again when the ticket is used. The ticket binds one destination, byte count and checksum. A server with `uploadPaths` needs a name of 1 to 128 letters, digits, dashes or underscores, because the name is part of the audit subject.

`uploadPaths` is the ceiling. Any other path is refused and never opens an approval, also with an approver.

An upload is decided first, then its intent with path, size and SHA-256 is acknowledged, then the gateway connects. The answer to the transfer is JSON and says in `outcome` how it ended:

| `outcome` | Meaning |
| --- | --- |
| `not_started` | The upload script was not started. The destination is unchanged |
| `not_committed` | The last byte was never attempted. The destination is unchanged. A temporary file `.sshgw-*.tmp` may remain |
| `unknown_remote_outcome` | The last byte was attempted, or for an empty file its metadata, and exit status 0 did not arrive. **The file may be in place. Read it before you repeat the upload** |
| `committed` | The server confirmed the upload with exit status 0. The HTTP status is 200 |

The completion record and the optional NATS upload event carry the same `outcome` and `id`. As with a command, the answer waits up to 12 seconds for the completion record and can carry `completion_audit_unconfirmed: true`. `backup_unknown: true` means that the file is in place, but the answer about a backup of the earlier file was lost. An upload that failed can be repeated only with a new ticket.

Follow the [complete upload example](upgrading.md#example-upload-configuration) to set `SSHGW_UPLOAD_ADDR`, `SSHGW_UPLOAD_PEP_IP`, `SSHGW_UPLOAD_MAX_BYTES`, `SSHGW_UPLOAD_TTL_SECONDS`, TLS and the publisher. Uploads still need `writeRoots` with `writable` false.

## Limits and tests

The rules are not complete. The core judges text. A permitted command can still reveal a secret. Server files and links can change between a check and use. Keep secrets out of commands, event fields and readable files. Events hide recognized credentials and use fixed reasons. Protect the logs as well as the gateway.

The tests of the SSH client use a loopback fixture. `internal/sshclient/integration.sh` runs the code of the gateway against OpenSSH 10.3 in a container, with the Go core and with both cores compared: commands and `read_file` with BusyBox `ash` and with `bash`, refusals, writes and uploads with `ash`. That test calls the handlers inside one process. It doesn't start the finished program or its listeners, and a stand-in takes the audit records. No other SSH server and no `dash` as login shell were tried.

To test the release image on Linux x86-64 with AVX2 and Podman, run `SSHGW_CORE_PATH=/absolute/path/to/sshgw-core-rattle sh internal/e2e/run.sh`. The suite verifies the [Rattle checksum](../cores/rattle/SHA256SUMS), calls the HTTP listeners over loopback and checks the files on the SSH target alongside the JetStream records and HTTP approver. It runs the full suite in Go and repeats selected cases in Rattle and compare mode.

After the time limit of a command the gateway closes the connection. **The command can go on running on the server.**

```sh
go vet ./...
go test ./...
go test -tags stage1oracle ./...
go test ./internal/sshgw -args -compare-core="$PWD/sshgw-core-rattle"
```

The last command needs a trusted protocol 4 program. The published Stage 1 benchmark keeps its original classifier.

Released under the MIT License. Lowercase tables under `docs/` and `benchmarks/` derive from Unicode 15 data under the [Unicode License V3](../UNICODE-LICENSE.txt).
