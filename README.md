# Sinapsi SSH Gateway

Sinapsi SSH Gateway exposes policy-checked SSH and SFTP operations through the Model Context Protocol (MCP). Clients select targets by registry name. The gateway validates arguments and applies command, path, concurrency and output limits.

## Status of the public copy

The read rules are those of 24 December 2026. The published Stage 1 benchmark keeps its original classifier.

## Limits

The gate judges the text of a command. It does not know links that already exist on a server.

These rules have not had an independent search for dangerous reads that still pass.

## Run locally

```sh
SSHGW_SITE_FILE=./site.json.example SSHGW_CONFIG_FILE=./servers.json.example SSHGW_REQUIRE_HOST_KEY_PIN=true go run ./cmd/sinapsi-sshgw
```

The example registry is empty, so it cannot connect to any target. To enable access, create your own registry with entries for individually approved hosts. Each entry accepts `name`, `host`, `port`, `username`, `privateKey` (a file path), `hostKeyFingerprint` and optional `readFilePolicy`. Set `readFilePolicy.allow` and `readFilePolicy.deny` to lists of path globs, for example allow `/srv/reports/**` and deny `/srv/reports/private/**`. Protected credential paths stay blocked even when an explicit allowlist is present. Use distinct, least-privileged remote accounts, and keep host-key pinning and enforcement enabled.

The default listener is `localhost:9204`. Keep `/mcp` behind an authenticating gateway if clients connect remotely. Put private keys outside the repository and mount them read-only for container deployments.

## Site exclusions

Set `SSHGW_SITE_FILE` to a readable JSON file like [site.json.example](site.json.example). All three keys are required. Write `[]` explicitly for each unused list. Missing files, missing keys, unknown or duplicate keys and invalid entries stop startup. Restart after changing the file.

* `excludedServerNames` lists host labels and numeric IDs. Matching ignores case and DNS suffixes. An ID also excludes its zero-padded forms, CT label and CT label with a descriptive suffix. Checks cover server names, hosts and upload event targets. An ID from 0 to 255 also excludes literal IPv4 addresses with that first octet.
* `excludedAddresses` lists IP addresses. Checks cover literal and mapped addresses, DNS answers and the actual destination before connection.
* `deniedWords` adds site-wide terms to the write and upload policy. Text matches case-insensitively inside arguments. Numeric terms match complete digit runs, including padded IDs at ID boundaries. Set `writeDenyTokens` on a server to apply token filtering to command output as well.

Earlier versions had `9001`, `denied-host` and `192.0.2.44` built in. `site.json.example` keeps them.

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
```

Released under the MIT License. Lowercase tables under `docs/` and `benchmarks/` derive from the Unicode 15 character data, under the [Unicode License V3](UNICODE-LICENSE.txt).
