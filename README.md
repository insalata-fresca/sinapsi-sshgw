# Sinapsi SSH Gateway

The gateway exposes four MCP tools over HTTP. Clients select a server by name, run a command, read a file or request a single-use upload ticket. The owner chooses the servers, the rules and the decision core.

**Upgrading from v0.3.1?** [Check the changes first](docs/upgrading.md#from-v031-to-v040). On servers with `writable` or `writeDenyTokens`, more files can be read here than with v0.3.1. In v0.4.0, `external` means that the external program decides alone.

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

`check` starts the selected core and checks the rules and server settings offline. It names the deciding core, then prints each rule file and SHA-256, the combined `tableId` and one line per server. Unknown `SSHGW_*` settings and duplicate fields stop startup and `check`. Exit 1 means a check failed. Review missing host key pins, unconfirmed samples and unchecked patterns even on exit 0. It cannot verify DNS, SSH access, file contents on a server or broker coverage.

Start with `./sinapsi-sshgw`. The default address is `127.0.0.1:9204`. The container sets `LISTEN_ADDR=:9204`. Protect `/mcp` with authentication before giving remote clients access. Run `./sinapsi-sshgw healthcheck` with the same listener settings to check availability. Restart after changing rules or settings.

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

The gateway checks the sealed executable and starts a separate process per question with gateway permissions. Only run trusted programs. A child in its own process group or session can survive. `hello` and all five subsequent [protocol 3 operations](spec/core-v3.md#112-operations) are required. There is no fallback.

`SSHGW_CORE_TIMEOUT_MS` defaults to 10000 and accepts 100 to 60000. A missing, late or broken reply refuses the question. During recovery `/healthz` returns 503. The gateway attempts at most five restarts per minute. A wait of ten seconds for a core slot ends with `decision core busy`.

## Decisions, cores and rules

The release archive includes `rules/00-policy.txt`, `rules/10-text.txt`, `rules/20-system.txt` and `rules/30-services.txt`. Verify the extracted files with `sha256sum -c SHA256SUMS`. The gateway uses its embedded copies unless `SSHGW_RULES` lists replacements.

[The rule guide](rules/README.md) explains the embedded table and `SSHGW_RULES`. The gateway checks both the requested and resolved paths for `read_file`. Set `readFilePolicy.allow` and `readFilePolicy.deny` to lists of path patterns. Protected files stay blocked even with an explicit allowlist.

In [the site file](site.json.example) all three arrays are required. Use `[]` for an empty list.

- `excludedServerNames` blocks labels and numeric IDs, including padded IDs and their CT labels.
- `excludedAddresses` blocks literal addresses, DNS answers and actual destinations.
- `deniedWords` combines with each server's `writeDenyTokens` for all questions. Numeric terms match entire digit runs, ignoring leading zeros. Setting `writeDenyTokens` also filters command output.

For user certificates, set `certificate` to the signed public certificate file and `privateKey` to its matching key file. The client rereads both on each connection. Invalid certificates stop authentication.

## Audited writes

The [upgrade guide](docs/upgrading.md#review-read-access-before-switching) shows how to close newly readable folders and replace common commands such as `ps aux`. Some commands, including `top -bn1` and `tail -f`, have no replacement.

Use `writable: true`, `writeUnits`, `writeRoots` and a narrow `writeAllow`. Commands need a matching `writeRuns` entry to run without asking. The public gateway cannot issue approvals. [Example and rollback](docs/upgrading.md#from-v031-to-v040).

Provide an acknowledged JetStream stream covering `sinapsi.audit.sshgw.write.>`. Set `NATS_URL`, `SSHGW_AUTHZ_NATS_SEED_PATH` and `SSHGW_AUTHZ_NATS_NKEY` for a publisher with discovery and publish permissions. After checking each parent on the server, the gateway requires an acknowledged intent, a local journal entry and room for completion. Check the matching completion and investigate `WRITE_AUDIT_BACKFILL_REQUIRED`.

Check decision events as well as the write audit. Some refused writes now appear only in decision events, including `SERVER_WORD`, `NET_REFUSED` and `BAD_ARGUMENT`.

Set `writable` to false to stop command writes. Uploads have a separate listener and policy. Leave uploads disabled unless the listener is protected. Configure a verified host key pin and `uploadEventTarget`. Each `uploadPaths` pattern must start with an explicit folder in `writeRoots` followed by a slash. The core checks the final path again when the ticket is used. The ticket binds one destination, byte count and checksum.

Follow the [complete upload example](docs/upgrading.md#example-upload-configuration) to set `SSHGW_UPLOAD_ADDR`, `SSHGW_UPLOAD_PEP_IP`, `SSHGW_UPLOAD_MAX_BYTES`, `SSHGW_UPLOAD_TTL_SECONDS`, TLS and the publisher. Uploads still need `writeRoots` with `writable` false.

## Limits and tests

The rules are not complete. The core judges text. A permitted command can still reveal a secret. Server files and links can change between a check and use. Keep secrets out of commands, event fields and readable files. Events hide recognized credentials and use fixed reasons. Protect the logs as well as the gateway.

The tests of the SSH client use a loopback fixture. `internal/sshclient/integration.sh` runs the code of the gateway against OpenSSH 10.3 in a container, with the Go core and with both cores compared: commands and `read_file` with BusyBox `ash` and with `bash`, refusals, writes and uploads with `ash`. That test calls the handlers inside one process. It doesn't start the finished program or its listeners, and a stand-in takes the audit records. No other SSH server and no `dash` as login shell were tried.

After the time limit of a command the gateway closes the connection. **The command can go on running on the server.**

```sh
go vet ./...
go test ./...
go test -tags stage1oracle ./...
go test ./internal/sshgw -args -compare-core="$PWD/sshgw-core-rattle"
```

The last command needs a trusted protocol 3 program. The published Stage 1 benchmark keeps its original classifier.

Released under the MIT License. Lowercase tables under `docs/` and `benchmarks/` derive from Unicode 15 data under the [Unicode License V3](UNICODE-LICENSE.txt).
