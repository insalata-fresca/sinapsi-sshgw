# First read with a pinned SSH server

Use the executable for your platform from a verified release archive. Work on a private machine in a clean shell without inherited gateway, rule or broker settings. Keep the profile and key outside the checkout. These examples assume the extracted archive is the current directory.

Use a dedicated SSH account with a POSIX shell and minimal permissions. The remote account limits what a command can see. The file allowlist applies to `read_file`. It does not confine every command to that file. Keep secrets out of readable files and command output.

Any local process can reach a loopback listener. This guide therefore gives your MCP client a [token](reference.md#authenticate-a-local-client), which needs no reverse proxy. For remote or multiple clients, isolate the listener so only an authenticated ingress can reach it. Never expose the MCP port directly.

No message broker is needed here or for the [writes with approval](#next-writes-with-approval) that can follow. To see the whole flow without a server, try the [sandbox](sandbox.md) first.

## Create a profile offline

Get the expected SHA-256 host fingerprint from the server console, an administrator or a previously verified key record. A key seen on the network alone does not establish trust. Use the fingerprint of the server's host key, distinct from the account's login key. Put the independently verified value in `HOST_PIN` below. The gateway accepts its usual SHA-256 base64 or hex format.

```sh
shasum -a 256 -c SHA256SUMS
gateway="$PWD/sinapsi-sshgw"
"$gateway" init --dir "$HOME/sshgw" \
  --alias reports --host reports.example.org --port 22 \
  --user reader --key "$HOME/.ssh/reports" \
  --fingerprint "${HOST_PIN:?set HOST_PIN first}" \
  --read-path /srv/reports/status.txt
```

Replace the example host, account and paths. To answer prompts instead, run `"$gateway" init --dir "$HOME/sshgw"`. The defaults are a new `./sshgw` directory and port 22. Use a trusted existing parent directory. Supply the path to a readable, unencrypted private key with mode 0400 or 0600. The key stays in place. Its absolute path goes in the registry. Choose a literal absolute path to a non-sensitive remote file. Pattern matching ignores case. Both requested and resolved paths must pass the gateway policy.

`init` runs offline validation before publishing the directory (0700) and its four files (0600). On Linux this needs filesystem support for atomic rename without replacement. On macOS and the BSDs `init` first claims the name with a new empty directory, then renames the complete profile over it. A crash between the two steps can leave that empty directory. Existing files, links and directories are left alone. Choose a fresh directory to try again.

- Review `site.json` before connecting. Its three exclusion lists start empty. Carry over any required site exclusions.
- `servers.json` pins the host, sets `writable` to false and contains no upload paths.
- `client-token` holds the [token of your MCP client](#the-token-of-your-mcp-client).
- `config.env` selects loopback, the client token, embedded Go rules, enforced authorization and mandatory pins. The Approver and upload listener are off. The paths are relative to the profile directory.

## The token of your MCP client

`init` writes a random token of 256 bits to `client-token` and names the file in `SSHGW_CLIENT_TOKEN_FILE`. The gateway then answers only clients that send it, and does not start if the file is missing.

The file must keep mode 0600 or 0400. Whoever can read it can use the gateway. To rotate the token, replace the file, restart the gateway and update the client.

## Check and start

Run these commands from the same clean shell. Load only settings you have reviewed.

```sh
cd "$HOME/sshgw" && set -a && . ./config.env && set +a &&
  : "${SSHGW_CLIENT_TOKEN_FILE:?this profile has no client token}" &&
  "$gateway" doctor
```

`doctor` runs the startup checks of `check` and verifies local pins and credentials for every entry. It makes no DNS or SSH requests. It cannot establish whether the server will accept the key or whether the remote file exists.

Only the next diagnostic connects. It checks the named server's address and pin, authenticates, then closes without opening a command channel.

```sh
"$gateway" doctor --ssh reports
```

Stop on any failure. For a missing key or permissions error, check the local path and file mode. For a network failure, check the hostname, port, DNS and site exclusions. For rejected credentials, confirm the account and authorized public key. **If the fingerprint differs, stop before changing anything.** Confirm any rotation independently, update the verified pin in `servers.json` and repeat both checks. Never disable verification to get past a mismatch.

After both checks succeed, run `"$gateway"` in the foreground. It must print `client: bearer token`. In a second clean shell in the extracted archive directory, run `./sinapsi-sshgw healthcheck` to check the default listener. A healthy process alone does not confirm SSH access.

## Make the first MCP call

Connect a Streamable HTTP MCP client to `http://127.0.0.1:9204/mcp` and send the token as `Authorization: Bearer <token>`. The README has settings for [Claude Code, Codex and Cursor](../README.md#connect-your-mcp-client). A missing or wrong token gets status 401. After initialization, ask for `tools/list`. Look for `execute-command` and `read_file`. The upload tool can appear even with the listener disabled.

Send these `tools/call` parameters to run the first read.

```json
{"name":"execute-command","arguments":{"connectionName":"reports","cmdString":"uname -s"}}
```

Expect `ok: true`, exit code 0 and the kernel name in `stdout`. To check the chosen file, use the same alias and the exact path you configured.

```json
{"name":"read_file","arguments":{"connectionName":"reports","remotePath":"/srv/reports/status.txt"}}
```

Stop the foreground gateway with Ctrl+C. Reload settings and restart after changes. To undo setup, stop using the profile and remove only the four generated files and their directory. Leave the original SSH key in place.

## Next: writes with approval

The profile stays read-only until you change `servers.json`. For one operator on one host, two local pieces are enough:

- `SSHGW_AUDIT_FILE` stores the write audit in a local JSONL file. No write starts before its intent is on disk.
- `sshgw-approver` shows you the exact command in a browser. The client token identifies the caller, so the approver needs no identity proxy.

Follow [one operator on one host](web-approver.md#one-operator-on-one-host). It continues with this profile. For several hosts or clients, use an off-host [JetStream audit](reference.md#audited-writes) and a trusted identity peer instead.

## Verify an archive without a real server

From a source checkout with Python 3, Docker and the [pinned OpenSSH image](../cmd/sinapsi-sshgw/testdata/openssh-smoke.py) already available locally, run the following against a trusted Linux amd64 archive.

```sh
python3 cmd/sinapsi-sshgw/testdata/openssh-smoke.py /path/to/sinapsi-sshgw-VERSION-linux-amd64.tar.gz
```

The disposable container has only loopback networking. It generates fixture keys, verifies the extracted files, checks a wrong pin and a valid login, and tests health, MCP discovery, command and file reads, and refusal of a write. No port is published.
