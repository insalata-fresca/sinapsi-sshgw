# Sinapsi SSH Gateway

Sinapsi SSH Gateway exposes policy-checked SSH and SFTP operations through the Model Context Protocol (MCP). Clients select targets by registry name. The gateway validates arguments and applies command, path, concurrency and output limits.

## Status of the public copy

The read rules are those of 25 December 2026. They protect more files than those of v0.3.0: [what changes](docs/upgrading.md#to-v031). The published Stage 1 benchmark keeps its original classifier.

Upgrading? Check [new settings, limits, monitoring changes and rollback](docs/upgrading.md) before replacing the gateway.

## Limits

The gate judges the text of a command. It does not know links that already exist on a server.

The rules are not complete. They protect known places, and an allowed command can still show a secret. Use accounts with few rights, and keep secrets out of files that an agent may read.

This pre-release was not tested against a real SSH server.

## Try v0.3.1 on Linux x86-64

The [v0.3.1 pre-release](https://github.com/insalata-fresca/sinapsi-sshgw/releases/tag/v0.3.1) has two archives, each with a `.sha256` file:

- `sinapsi-sshgw-v0.3.1-linux-amd64.tar.gz`: the gateway with its Go core.
- `sinapsi-sshgw-v0.3.1-linux-amd64-go-rattle.tar.gz`: the same gateway and the experimental [Rattle core](cores/rattle/README.md), which needs a processor with AVX2.

Download one archive and its `.sha256` file into an empty folder and run the commands there. Stop if a checksum check fails. Choose another listener with `LISTEN_ADDR` if `127.0.0.1:9204` is busy.

Go alone:

```sh
sha256sum -c sinapsi-sshgw-v0.3.1-linux-amd64.tar.gz.sha256
tar -xzf sinapsi-sshgw-v0.3.1-linux-amd64.tar.gz
cd sinapsi-sshgw-v0.3.1-linux-amd64
sha256sum -c SHA256SUMS
./sinapsi-sshgw version
SSHGW_SITE_FILE=./site.json.example SSHGW_CONFIG_FILE=./servers.json.example SSHGW_REQUIRE_HOST_KEY_PIN=true ./sinapsi-sshgw
```

Go and Rattle, compared with each other:

```sh
sha256sum -c sinapsi-sshgw-v0.3.1-linux-amd64-go-rattle.tar.gz.sha256
tar -xzf sinapsi-sshgw-v0.3.1-linux-amd64-go-rattle.tar.gz
cd sinapsi-sshgw-v0.3.1-linux-amd64-go-rattle
sha256sum -c SHA256SUMS
export SSHGW_CORE=external SSHGW_CORE_PATH="$PWD/sshgw-core-rattle"
export SSHGW_CORE_SHA256="$(sha256sum sshgw-core-rattle | cut -d ' ' -f 1)"
SSHGW_SITE_FILE=./site.json.example SSHGW_CONFIG_FILE=./servers.json.example SSHGW_REQUIRE_HOST_KEY_PIN=true ./sinapsi-sshgw
```

The example registry is empty. In another terminal in the extracted directory, run `./sinapsi-sshgw healthcheck` with the same listener settings. Exit code 0 means the gateway answered. The line `listening on` names the core of each operation. Stop the example and restart with your own settings.

## Run from source

```sh
SSHGW_SITE_FILE=./site.json.example SSHGW_CONFIG_FILE=./servers.json.example SSHGW_REQUIRE_HOST_KEY_PIN=true go run ./cmd/sinapsi-sshgw
```

The example registry is empty, so it cannot connect to any target. To enable access, create your own registry with entries for individually approved hosts. Each entry accepts `name`, `host`, `port`, `username`, `privateKey` (a file path), `hostKeyFingerprint` and optional `readFilePolicy`. Set `readFilePolicy.allow` and `readFilePolicy.deny` to lists of path globs, for example allow `/srv/reports/**` and deny `/srv/reports/private/**`. Protected credential paths stay blocked even when an explicit allowlist is present. Use distinct, least-privileged remote accounts, and keep host-key pinning and enforcement enabled.

The binary defaults to `127.0.0.1:9204`. The container sets `LISTEN_ADDR=:9204`. Keep `/mcp` behind an authenticating gateway if clients connect remotely. Put private keys outside the repository and mount them read-only for container deployments.

## Site exclusions

Set `SSHGW_SITE_FILE` to a readable JSON file like [site.json.example](site.json.example). All three keys are required. Write `[]` explicitly for each unused list. Missing files, missing keys, unknown or duplicate keys and invalid entries stop startup. Restart after changing the file.

* `excludedServerNames` lists host labels and numeric IDs. Matching ignores case and DNS suffixes. An ID also excludes its zero-padded forms, CT label and CT label with a descriptive suffix. Checks cover server names, hosts and upload event targets. An ID from 0 to 255 also excludes literal IPv4 addresses with that first octet.
* `excludedAddresses` lists IP addresses. Checks cover literal and mapped addresses, DNS answers and the actual destination before connection.
* `deniedWords` adds site-wide terms to the write and upload policy. Text matches case-insensitively inside arguments. Numeric terms match complete digit runs, including padded IDs at ID boundaries. Set `writeDenyTokens` on a server to apply token filtering to command output as well.

Earlier versions had `9001`, `denied-host` and `192.0.2.44` built in. `site.json.example` keeps them.

## Decisions, cores and rules

By default the built-in Go core answers all eight operations. Run `sinapsi-sshgw version` to see the build and embedded rules digest. A successful `GET /healthz` reports the selected cores and rules digest.

Decision events repeat caller text in `command`, `verb` and `reason`. Write audits repeat it in `command` only, except when an external core that decides alone gives the `reason` for a refused write. The gateway reads the command without quotes and looks for the first place that can hold a credential:

- after the `//` of an address, when an `@` follows anywhere
- in an option that starts with `--`, after `pass`, `secret`, `token` or `api-key` in its name
- after the `=` or `:` that follows a word with `pass`, `pwd`, `secret`, `token`, `key`, `cred`, `auth` or `bearer` in it
- after the `-----BEGIN ` of a key block

`command` ends at that place, `verb` is hidden if the place is in the first word, and `reason` loses the parts that it quotes. A command that writes content appears without the content, as known verbs, fixed flags and eligible target paths. If an external core decides alone, its whole reason is hidden whenever the write audit rules would shorten the command. The caller still gets the full reason, and digests still cover the same text as before.

Other secrets can still appear in events and logs: a value after `-u` or `-p` on a server without write access, an address without `//`, a value without a telling name, and the target file of a write. Keep secrets out of commands.

[The protocol](spec/protocol.md) describes the messages. [The rule guide](rules/README.md) describes how to change and validate [the embedded rules](rules/rules.json) before rebuilding. Invalid embedded rules stop startup.

The SSH tests use a loopback server.

## Choosing a core

This section needs v0.2.0 or later, or a [build from source](#develop). v0.1.0 ignores these settings and always uses the Go core.

- **Go** is the default. Leave the core settings unset.
- **Compare** is the default for an external core on Linux. Set `SSHGW_CORE=external`, `SSHGW_CORE_PATH` (absolute path to a trusted ELF program) and `SSHGW_CORE_SHA256` (64 hex digits). Leave `SSHGW_CORE_COMPARE` unset or set it to `true`. A disagreement with Go refuses the request and records `question_sha256` in the log and event. To recompute it, hash the question body with SHA-256, including the operation byte and excluding the length prefix.
- **External alone** requires `SSHGW_CORE_COMPARE=false`. The startup log lists the operations the chosen core decides alone. Go handles the rest.

Comparing is safer because a wrong core can allow too much. The [exam cannot find every mistake](conformance/README.md).

The gateway pins the program at startup and runs one process per question with gateway permissions. A child in its own process group or session can survive.

`SSHGW_CORE_TIMEOUT_MS` limits each question (default 1000, range 10 to 5000). If the external core sends a malformed reply or misses its own deadline, the gateway refuses new questions for its operations and returns 503 from `/healthz` until recovery. `failures` also counts non-OK replies other than `LIMIT_EXCEEDED`, disagreements and caller cancellations after a question starts. A caller cancellation while waiting for a slot does not count. On their own, a valid non-OK reply, a disagreement between well-formed replies or a caller cancellation refuses only that question and does not trigger backoff. The gateway attempts at most five restarts per minute with growing pauses.

`busy` counts only questions refused with `decision core busy` after waiting 10 seconds for a free slot. Caller cancellations and earlier deadlines do not count.

With Rattle alone, a question took about 0.5 ms at the median and 1.2 ms at p99. Measured on a busy machine (load 20.9), so only an order of magnitude.

See [how to check your own core](conformance/README.md) and the [Rattle core](cores/rattle/README.md).

## OpenSSH user certificates

To use a user certificate, set the registry entry’s `certificate` to the signed public certificate file and `privateKey` to its matching private key file. Keep the server fingerprint pinned. The client rereads both files for each new connection. A mismatched, expired or otherwise invalid certificate stops authentication without falling back to the raw key. If the certificate lists principals, it must include the configured username. Omit `certificate` for static key authentication.

## Audited writes

Only explicitly approved targets should have `writable` set to `true`. Provide both `writeUnits` and `writeRoots` arrays. Use empty arrays to grant no units or roots. Narrow command prefixes with `writeAllow`. An empty `writeAllow` disables writes. Add `writeDenyTokens` for exclusions that apply to reads too. Any explicit write policy forces enforcement across the registry.

Provision a JetStream stream with acknowledgments covering `sinapsi.audit.sshgw.write.>`. Set `NATS_URL`, `SSHGW_AUTHZ_NATS_SEED_PATH` and `SSHGW_AUTHZ_NATS_NKEY` for a scoped publisher with stream discovery and publish permissions. The gateway verifies coverage at startup. It requires an acknowledged intent, a successful local log and reserved completion capacity before executing a write. An intent alone cannot confirm execution. Check the matching completion record and investigate any `WRITE_AUDIT_BACKFILL_REQUIRED` log entry.

To disable writes, set `writable` to `false` and restart. Keep the separate upload listener disabled unless it has its own access policy and transport protection.

## Container

```sh
docker build -f Containerfile -t sinapsi-sshgw .
docker run --rm -p 127.0.0.1:9204:9204 \
  -v "$PWD/site.json.example:/etc/sshgw/site.json:ro" \
  -v "$PWD/servers.json.example:/etc/sshgw/servers.json:ro" sinapsi-sshgw
```

The standard test suite includes in-process SSH tests and the committed differential fixture. A separate OpenSSH integration test runs against a disposable loopback server. Build with `podman build --target test -t localhost/sshgw-test -f Containerfile .`, then run `sh internal/sshclient/integration.sh localhost/sshgw-test`.

## Develop

Use Go 1.25 or later.

```sh
go vet ./...
go test ./...
go build ./...
go run ./cmd/rules-check rules/rules.json
```

`VERSION=v0.3.1 sh scripts/build-release.sh` writes the Linux x86-64 archive and checksum to `dist/`. The [Rattle guide](cores/rattle/README.md#build) describes the second archive. The build stops if the target directory already exists. Move the previous output aside before rebuilding with the same commit, version, toolchain and build environment.

Released under the MIT License. Lowercase tables under `docs/` and `benchmarks/` derive from the Unicode 15 character data, under the [Unicode License V3](UNICODE-LICENSE.txt).
