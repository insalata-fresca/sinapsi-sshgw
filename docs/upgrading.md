# Upgrading

## To v0.2.0

Nothing to do if you run v0.1.0 and don't choose a core: the Go answers, the health response and the log lines stay the same.

- The new settings are `SSHGW_CORE`, `SSHGW_CORE_PATH`, `SSHGW_CORE_SHA256`, `SSHGW_CORE_TIMEOUT_MS` and `SSHGW_CORE_COMPARE`. An unknown setting starting with `SSHGW_CORE` stops startup and names the setting.
- External cores are compared with Go by default. A wrong core can allow too much and the [exam cannot find every mistake](../conformance/README.md). Only `SSHGW_CORE_COMPARE=false` turns comparison off. Either explicit value requires `SSHGW_CORE=external`.
- Only an external core adds `external` to `GET /healthz` and `external=…` to the `listening on` line. The health object contains `name`, `version`, `compare`, `running`, `state`, `restarts`, `agreements`, `disagreements`, `busy` and `failures`. The `cores` map identifies the core or pair for each operation.
- `SSHGW_CORE_TIMEOUT_MS` limits each question (default 1000, range 10 to 5000). If the external core sends a malformed reply or misses its own deadline, the gateway refuses new questions for its operations and returns 503 from `/healthz` until recovery. `failures` also counts non-OK replies other than `LIMIT_EXCEEDED`, disagreements and caller cancellations after a question starts. A caller cancellation while waiting for a slot does not count. On their own, a valid non-OK reply, a disagreement between well-formed replies or a caller cancellation refuses only that question and does not trigger backoff. The gateway attempts at most five restarts per minute with growing pauses.
- `busy` counts only questions refused with `decision core busy` after waiting 10 seconds for a free slot. Caller cancellations and earlier deadlines do not count.
- With comparison off, startup logs `decision core <name> decides alone for <operations>` and health reports `compare: false`.
- External failures add `decision core op=… kind=…` log lines. On disagreement the log and event include `question_sha256`.
- To go back to Go alone, unset all five settings and restart. To go back to v0.1.0, start the old program with your old settings. It ignores the settings that start with `SSHGW_CORE` and always uses Go.

## To v0.1.0

Nothing to do if you run `13cd5ad5`, your requests and policies fit the limits below, and your monitoring accepts new fields and extra audit records.

### Before replacing the binary

- Save the current binary or image, settings and alert rules for rollback.
- Keep the executable name `sinapsi-sshgw`. Runtime settings and defaults are unchanged, including `SSHGW_CONFIG_FILE`, `SSHGW_SITE_FILE` and host key pinning.
- On Linux x86-64, follow the [download and startup checks](https://github.com/insalata-fresca/sinapsi-sshgw/blob/v0.1.0/README.md#try-v010-on-linux-x86-64) for the pre-release. Verify the archive checksum and the extracted `SHA256SUMS`.
- Run `./sinapsi-sshgw version` to check the version, `commit=` and `rules_sha256=`.
- If you parse usage errors, expect `usage: sinapsi-sshgw [healthcheck|version]`.
- For container builds, set `VERSION` and `COMMIT` to override the build defaults `dev` and `unknown`.
- To change [the rules](../rules/README.md), rebuild the binary. Editing the extracted `rules.json` has no effect.

### Commands and file reads

- Shorten commands above 64 stages or 512 words in total. Even in `SSHGW_AUTHZ_MODE=shadow`, the gateway refuses them with `command exceeds a limit (64 stages, 512 words)`.
- Keep each `read_file` path within 4,096 bytes. Check for `path exceeds a limit (4096 bytes)`.
- Check the resolved path against the same limit when the error starts with `symlink target blocked: `.
- Treat `decision core refused` as a refusal. Check the gateway before retrying a failed core request.

### Server policies

- If startup stops with `policy for server`, check the named server's lists.
- Keep `readFilePolicy.allow` and `readFilePolicy.deny` within 180 globs combined, each at most 256 bytes. Built-in rules use 76 of 256 slots.
- If an entire folder should be denied, merge individual deny globs under it into `/folder/**`.
- Limit `writeAllow`, `writeUnits`, `writeRoots`, `writeDenyTokens` and site `deniedWords` to 1,024 entries per list and 4,096 bytes per entry.
- Count `deniedWords` and `writeDenyTokens` together too. Their combined maximum is 1,024 entries.
- Leave space for the command and directory. All lists share the 262,144-byte write request, so a policy that passes startup may still exceed the limit with a large command.

### Health and logs

- Accept `cores` and `rules_sha256` alongside `status` and `registry_loaded` on a successful `GET /healthz`.
- Allow the suffix `rules_sha256=… cores=map[…]` on the `listening on` log line.
- Check that `cores` reports `go` for `paths`, `words`, `verdict`, `commands`, `writes`, `names`, `uploads` and `parents`.

### Decisions and write audits

- Read the rules digest from `data.rules_sha256` in command decision events.
- Read top-level `rules_sha256` in write audit events and their JSON lines on stdout.
- Handle command limits and core failures as `deny` decisions with `tier=unknown`, `enforced=true` and a `reason` when publishing is enabled.
- Count one refusal when a writable server or a server with `writeDenyTokens` sends both a decision event and a write audit event for a limit or failed core.
- Collect stdout even without a broker. Each write audit produces a JSON line and, without a broker, a `WRITE_AUDIT_BACKFILL_REQUIRED` log entry.
- Keep counting ordinary denials and approval requests on token-only servers as single decisions. A refusal by the token filter itself remains a write audit.
- Keep secrets out of commands. Decision events hide recognized assignments such as `password=...` in `data.command` only. The same text can still appear in `data.verb` and `data.reason`, and a password inside a URL can stay visible.

### Large core messages

Check the [protocol](../spec/protocol.md#limits) if a large request fails. The gateway still applies its input checks first.

- Keep each message body within 65,536 bytes for `paths`, `words` and `verdict`, or 262,144 bytes for other operations.
- Limit each command, stage word and returned write path to 24,576 bytes.
- Return at most 512 paths in a `writes` reply.
- For `commands` through `parents`, limit each request's `directory`, `path`, `file` and `parent` to 12,288 bytes.
- Keep each `rawPath`, `directoryReason`, `reason` and `refusal` within 65,535 bytes.

### Rollback

- Stop the new process and restore the saved binary or image, settings and alert rules.
- Restart with the original listener settings and run `sinapsi-sshgw healthcheck`. Check for exit code 0.
