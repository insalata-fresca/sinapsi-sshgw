# Sinapsi SSH Gateway

Sinapsi SSH Gateway exposes policy-checked SSH and SFTP operations through the Model Context Protocol (MCP). Clients select targets by registry name. The gateway validates arguments and applies command, path, concurrency and output limits.

## Run locally

```sh
SSHGW_CONFIG_FILE=./servers.json.example SSHGW_REQUIRE_HOST_KEY_PIN=true go run ./cmd/sinapsi-sshgw
```

The example registry is empty, so it cannot connect to any target. To enable access, create your own registry with entries for individually approved hosts. Each entry accepts `name`, `host`, `port`, `username`, `privateKey` (a file path), `hostKeyFingerprint` and optional `readFilePolicy`. Set `readFilePolicy.allow` and `readFilePolicy.deny` to lists of path globs, for example allow `/srv/reports/**` and deny `/srv/reports/private/**`. Protected credential paths stay blocked even when an explicit allowlist is present. For host-level policy, leave a denied target such as `example-denied-host` out of the registry. Use distinct, least-privileged remote accounts, and keep host-key pinning and enforcement enabled.

The default listener is `localhost:9204`. Keep `/mcp` behind an authenticating gateway if clients connect remotely. Put private keys outside the repository and mount them read-only for container deployments.

## OpenSSH user certificates

To use a user certificate, set the registry entry’s `certificate` to the signed public certificate file and `privateKey` to its matching private key file. Keep the server fingerprint pinned. The client rereads both files for each new connection. A mismatched, expired or otherwise invalid certificate stops authentication without falling back to the raw key. If the certificate lists principals, it must include the configured username. Omit `certificate` for static key authentication.

## Audited writes

Only explicitly approved targets should have `writable` set to `true`. Provide both `writeUnits` and `writeRoots` arrays. Use empty arrays to grant no units or roots. Narrow command prefixes with `writeAllow`. An empty `writeAllow` disables writes. Add `writeDenyTokens` for exclusions that apply to reads too. Any explicit write policy forces enforcement across the registry.

The sample policy reserves ID `9001`, host label `denied-host` and documentation address `192.0.2.44`. The registry checks names, addresses and DNS results, and the client checks the destination before dialing. Adapt the sample exclusions to your environment before deployment.

Provision a JetStream stream with acknowledgments covering `sinapsi.audit.sshgw.write.>`. Set `NATS_URL`, `SSHGW_AUTHZ_NATS_SEED_PATH` and `SSHGW_AUTHZ_NATS_NKEY` for a scoped publisher with stream discovery and publish permissions. The gateway verifies coverage at startup. It requires an acknowledged intent, a successful local log and reserved completion capacity before executing a write. An intent alone cannot confirm execution. Check the matching completion record and investigate any `WRITE_AUDIT_BACKFILL_REQUIRED` log entry.

To disable writes, set `writable` to `false` and restart. Keep the separate upload listener disabled unless it has its own access policy and transport protection.

## Container

```sh
docker build -f Containerfile -t sinapsi-sshgw .
docker run --rm -p 127.0.0.1:9204:9204 \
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
