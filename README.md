# Sinapsi SSH Gateway

Give an AI agent narrow SSH access that you can review, without giving it a key or a shell.

The agent talks MCP to the gateway. The gateway decides about every command with a fixed rule table, holds the SSH credentials and refuses what it does not recognize.

- **Deterministic.** The same rules, server settings and request always give the same decision. No model takes part in it.
- **Verifiable.** The [rules](rules/README.md), the [core protocol](spec/core-v4.md) and the [conformance vectors](conformance/v4/README.md) are in this repository. Replay any decision offline.
- **Independent of the agent.** Enforcement does not rely on prompts, on client-side confirmations or on the agent's cooperation.
- **Fail closed.** No write starts before its audit intent is stored. If the core, the audit or the approver does not answer, the write does not run.

```text
  AI agent (Claude Code, Codex, Cursor)
      |
      |  MCP over HTTP, Authorization: Bearer
      v
+-- sinapsi-sshgw ------------------------------+
|  Authenticated MCP endpoint                   |
|      |                                        |
|      v                                        |
|  Policy core                                  |        +-------------------------+
|  Go, or optional experimental Rattle          |        |  sshgw-approver         |
|      |                                        |        |  separate process,      |
|      |  reads go straight to SSH              | <----> |  login and ledger       |
|      v                                        |        |  A person approves the  |
|  Fail-closed write audit                      |        |  exact command, once    |
|  local JSONL file or NATS JetStream           |        +-------------------------+
+------|----------------------------------------+
       |
       |  SSH with a pinned host key
       v
  Target server, dedicated account with few rights
```

## Try it in a sandbox

You need Docker or Podman. The first run downloads and builds for a few minutes, later runs start much sooner.

```sh
scripts/sandbox.sh
```

It starts one disposable container with OpenSSH, the gateway and the approver, using keys and tokens generated on the spot. It needs no server, SSH key or message broker and publishes its two ports on `127.0.0.1` only. Then it walks through real MCP calls:

1. `uname -s` runs.
2. `cat /etc/shadow`, `rm -rf` and an unapproved write are refused before any SSH connection.
3. A harmless write waits until you approve it in your browser, then runs once.
4. The write audit shows the matching intent and completion.
5. An expired approval is refused.

The sandbox then stays up for your own client. Ctrl+C removes it. [What it checks and how to change the ports](docs/sandbox.md).

## Connect a real server, read-only

Use a dedicated account with few rights. Get the server's SHA-256 host key fingerprint from its console or administrator, not from the network, and put it in `HOST_PIN`.

**1. Get the gateway.** Set `platform` to `linux-amd64`, `linux-arm64` or `darwin-arm64`. The checksum finds a damaged download. To see also which workflow built the file, [verify its provenance](docs/packaging.md#check-a-download).

```sh
version=v0.6.0
platform=linux-amd64
name="sinapsi-sshgw-$version-$platform"
base="https://github.com/insalata-fresca/sinapsi-sshgw/releases/download/$version"
curl -fL -O "$base/$name.tar.gz" -O "$base/SHA256SUMS" &&
  shasum -a 256 --ignore-missing -c SHA256SUMS &&
  tar -xzf "$name.tar.gz" &&
  gateway="$PWD/$name/sinapsi-sshgw"
```

Or build it from this repository with Go 1.25 or later: `go build -o sinapsi-sshgw ./cmd/sinapsi-sshgw && gateway="$PWD/sinapsi-sshgw"`.

**2. Create a profile.**

```sh
"$gateway" init --dir "$HOME/sshgw" \
  --alias reports --host reports.example.org --port 22 \
  --user reader --key "$HOME/.ssh/reports" \
  --fingerprint "${HOST_PIN:?set HOST_PIN first}" \
  --read-path /srv/reports/status.txt
```

`init` creates a private profile with writes, uploads and approvals off and a random token for your MCP client. It leaves an existing directory alone.

**3. Check it.** `doctor` checks the settings, the host key and the login without running a command. If the fingerprint differs, stop.

```sh
cd "$HOME/sshgw" && set -a && . ./config.env && set +a &&
  "$gateway" doctor --ssh reports
```

**4. Start it** in the same shell, if `doctor` found no error.

```sh
: "${SSHGW_CLIENT_TOKEN_FILE:?this profile has no client token}" && "$gateway"
```

The [read-only guide](docs/read-only.md) explains each step, common failures and how to undo the setup.

## Connect your MCP client

With the token file that `init` sets in `SSHGW_CLIENT_TOKEN_FILE`, the gateway answers only loopback clients that send `Authorization: Bearer <token>`. Export the token in the shell that starts the client. The name must not begin with `SSHGW_`, because the gateway refuses settings it does not know.

```sh
export SINAPSI_MCP_TOKEN="$(cat "$HOME/sshgw/client-token")"
```

The settings below hold only the name of the variable, never the token.

**Claude Code**

```sh
claude mcp add-json --scope user sshgw \
  '{"type":"http","url":"http://127.0.0.1:9204/mcp","headers":{"Authorization":"Bearer ${SINAPSI_MCP_TOKEN}"}}'
```

**Codex**, in `~/.codex/config.toml`. It sends the variable as `Authorization: Bearer`.

```toml
[mcp_servers.sshgw]
url = "http://127.0.0.1:9204/mcp"
bearer_token_env_var = "SINAPSI_MCP_TOKEN"
```

**Cursor**, in `~/.cursor/mcp.json`

```json
{
  "mcpServers": {
    "sshgw": {
      "url": "http://127.0.0.1:9204/mcp",
      "headers": { "Authorization": "Bearer ${env:SINAPSI_MCP_TOKEN}" }
    }
  }
}
```

Then ask the agent to run `uname -s` on `reports`. Any other client that speaks Streamable HTTP works with the same URL and header.

The token identifies whoever can read it. Never expose the port beyond the host. For remote or multiple clients put an [authenticating proxy](docs/reference.md#audited-writes) in front.

## Allow a write

Writes are off by default. To allow some, name the folders and commands, store the audit in a local file with `SSHGW_AUDIT_FILE` and run the separate [Web Approver](docs/web-approver.md#one-operator-on-one-host). One operator on one host needs no broker and no proxy. For several hosts, send the audit to an [off-host JetStream stream](docs/reference.md#audited-writes).

## Know the limits

The gateway judges the text of a command. A permitted command can still reveal a secret, files can change between a check and their use, and a command can go on running after a timeout. The remote account stays your outer boundary. Read the [threat model](docs/threat-model.md) before you rely on the gateway.

This is a pre-release. AI agents wrote and reviewed the code. CI runs the tests on Linux and macOS. The container integration tests target OpenSSH 10.3, the other SSH tests use a Go loopback server: [limits and tests](docs/reference.md#limits-and-tests).

## Documentation

| Page | What it answers |
| --- | --- |
| [Sandbox](docs/sandbox.md) | What does the demo prove, and how? |
| [Read-only setup](docs/read-only.md) | How do I connect the first real server? |
| [Web Approver](docs/web-approver.md) | How do I approve single writes? |
| [Reference](docs/reference.md) | What does each setting and result mean? |
| [Threat model](docs/threat-model.md) | What is guaranteed, and where does it end? |
| [Comparison](docs/comparison.md) | When is another tool a better fit? |
| [Rules](rules/README.md) and [policy diff](docs/diff.md) | How do I read, replace and compare rules? |
| [Rattle core](cores/rattle/README.md) | What does the experimental core prove? |
| [Upgrading](docs/upgrading.md) | What changes between versions? |
| [Packaging](docs/packaging.md) | Which platforms are there, and how do I check a download? |
| [Release archives](docs/package-demo.md) | How do I build and test the packages? |

Released under the MIT License. Lowercase tables under `docs/` and `benchmarks/` derive from Unicode 15 data under the [Unicode License V3](UNICODE-LICENSE.txt).
