# Threat model

The gateway limits what an MCP client can do with an operator's SSH access. Assume the client may be compromised or may act on prompt injection. It can submit unexpected commands and paths, retry requests and disconnect at any time. Treat remote command output as untrusted as well. The protected assets include SSH and service credentials, remote files and system state, approval grants, and evidence of write attempts.

## Trust boundaries

| Component | Boundary and trust assumption |
| --- | --- |
| Agent and MCP client | Client-supplied commands, paths and approval identifiers are untrusted. The caller of an approval comes from identity headers or a client token. An authenticated peer must set the headers and prevent clients from supplying them directly. A client token identifies any local process that can read it, and a loopback address alone identifies nobody. Protect the MCP listener and any separate upload listener. |
| Go gateway | The gateway is trusted to apply decisions, check configured servers and runtime constraints, bind requests to approvals or upload tickets, enforce audit ordering and execute SSH operations. Its configuration, process and credentials are trusted. |
| Decision core | The embedded Go core runs in the gateway. External mode delegates the decision to a checksum-pinned child process with gateway permissions. Compare mode requires matching replies from Go and the external core. Missing, invalid or disagreeing replies fail closed where applicable. Treat external code as trusted executable code. |
| Approver | The gateway can open proposals and use grants through the machine API. A separate approver decides whether to grant them. Protect the operator login, machine credential and ledger separately from agent access. |
| Audit sink | For write intent, the gateway trusts a JetStream acknowledgement or successful local JSONL sync. The filesystem or broker, its administrators and its retention settings are separate trust assumptions. |
| SSH target | Host-key verification establishes the SSH peer's identity. The gateway relies on that peer's shell, tools, filesystem and reported exit status. A compromised target can lie about its state or results. |

## Guarantees under those assumptions

- The core checks the command grammar and applicable policy. A proposal cannot override a denial. With approval enabled, execution rechecks the request and binds the named step to the caller, command, server and server settings. A grant is single-use, including when a claim response is lost. Approving a proposal does not dispatch it. A matching standing permission can authorize a write without a grant.
- Command writes require a confirmed intent, a standard-output journal entry and a reserved completion slot before dispatch. Uploads require confirmed intent before connecting for the transfer. A missing or unavailable sink prevents dispatch. The gateway may make read-only SSH checks before the command intent in JetStream mode. These checks are part of preflight.
- When SSH loses a response after an operation may have started, the gateway can report `unknown_remote_outcome`. When it receives an exit status, it preserves that status even if output is incomplete or completion audit cannot be confirmed. An audit intent records an attempt, and a missing completion leaves the result unresolved. An approved batch advances only after the preceding step succeeds and the required completion acknowledgements arrive.

## Where the guarantees end

The [experimental Rattle core proofs](../cores/rattle/README.md#what-is-proved) cover the core's answers against its formal specification, including deterministic evaluation and specified properties of the command decision table. They depend on the formal model and Rattle toolchain. They do not prove the Go gateway, Go core, approver, audit sink, SSH transport or remote command effects. Compare mode checks agreement on evaluated inputs and cannot show that two matching answers are correct.

The gateway checks policy against command text and performs selected checks against remote state. The remote shell, programs, aliases and filesystem still govern execution. Paths, links and disks can change between a check and use. A permitted read can disclose data. A timeout or disconnected client can leave a remote command running. A recorded intent and a consumed grant do not establish exactly-once effects.

Local JSONL sync gives crash durability subject to the storage stack. A privileged host administrator can modify or delete the file. It is a write audit and does not cover every read or refusal. Off-host JetStream can separate retention and publisher privileges, subject to the broker's own administrators and configuration.

## Operator responsibilities

1. Use a dedicated, least-privilege remote account. Restrict its filesystem access and elevated commands on the target. Enable only the servers, command writes and upload paths needed.
2. Obtain host-key fingerprints through a trusted channel and require verified pins. Investigate a mismatch before changing a pin. Keep private SSH keys, MCP and approver tokens, and broker credentials out of source, commands and logs. Restrict their file permissions and the processes that can read them.
3. Give containers a stop timeout of at least 25 seconds, for example `--stop-timeout 25`. HTTP shutdown can take 10 seconds and the local audit worker can take another 12 seconds. A forced stop or stalled filesystem can still leave incomplete records.
4. Reconcile intent and completion by audit ID against the gateway journal, approver ledger when used, and actual target state. Investigate unconfirmed completions and `WRITE_AUDIT_BACKFILL_REQUIRED` before retrying or restoring writes. Preserve the log and stop the gateway before rotating local JSONL. Use a single writer per file and keep it outside command and upload write roots.

See [audited writes](reference.md#audited-writes), the [approver protocol](../spec/approver-http-v2.md) and the [Web Approver recovery guide](web-approver.md#storage-and-recovery).
