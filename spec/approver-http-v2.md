# SSH gateway approver HTTP contract

The `ssh.batch.v2` action grants a single use of each command in an ordered
batch. It separates proposal creation, approval, claim and completion. The
gateway executes a command only after a confirmed claim.

## Transport and version

All operations are HTTP POSTs to the paths below, relative to the configured
base URL. Send `Content-Type: application/json` and exactly one
`Authorization: Bearer <token>` header. The gateway reads the token from a
file. Use HTTPS or HTTP bound to a loopback address. The gateway must disable
redirects, bound the time for the entire request and limit both request and
response bodies to 512 KiB. The gateway rejects any command containing the
token before sending it. Endpoints return `Cache-Control: no-store`. JSON
and errors must never echo tokens. Errors carry a machine code only.

Requests are UTF-8 JSON objects. Every listed field is required. Requests
with unknown fields, duplicate member names (including escaped equivalents),
null fields, trailing JSON values or invalid UTF-8 or Unicode escapes are
invalid. Field names are case-sensitive. Numbers are decimal JSON integers
without a fraction or exponent. JSON whitespace, member order and equivalent
string escaping have no effect on the digest. A response must contain each
listed field exactly once with the indicated type. Clients can ignore
additional response members.

The action value in Open and the `/v2/approvals/` routes select this version.
A different action is rejected. Any change to the digest layout or grant
semantics requires a new version. A legacy client continues to use
`ssh.batch` and its existing routes and responses. In particular, the legacy
constraints object stays unchanged, with `server` as its only supported
constraint. v2 binds additional values with `request_digest`. It does not
extend legacy constraints. A client never falls back to v1 after a v2 error.

## IDs and digests

- The gateway generates `proposal_id` from 128 cryptographically random
  bits before computing hashes. It sends 32 lowercase hexadecimal digits.
- The approver generates `approval_id` in Open and associates it with the
  proposal. Neither this ID nor any approval decision is part of the digest.
- The gateway supplies a fresh audit `event_id` for each attempted execution.
  The approver generates an opaque `receipt_id` on a successful claim.
  Approval, event and receipt IDs are 1 to 256 ASCII bytes from
  `A–Z a–z 0–9 . _ : -`.
- `caller`, `server` and the server registry `revision` are nonempty UTF-8
  strings of at most 256 bytes. They exclude U+0000 through U+001F and
  U+007F. Compare exact decoded bytes without trimming, case folding or
  Unicode normalization. `tableId` is the gateway's 32-byte rules digest,
  sent as 64 lowercase hexadecimal digits.
- `step_digest` is SHA-256 of the exact decoded UTF-8 bytes of `command`.
  Spaces, line endings and Unicode composition matter. The gateway and
  approver compute it independently. Commands have no custom working
  directory.
- `request_digest` is SHA-256 of the canonical binary record below. Both
  digests are sent as 64 lowercase hexadecimal digits. The approver
  recomputes both digests and rejects any mismatch before storing a proposal.
  Any signed approval record must bind the request digest. The approver
  returns it in Open and Lookup.

The canonical record is the following byte sequence in order, with no
separators other than the zero byte after the action. `u32` and `u64` mean
unsigned big-endian integers of 4 and 8 bytes respectively.

| Bytes | Encoding |
| --- | --- |
| Action | ASCII `ssh.batch.v2` followed by byte `00` |
| Proposal ID | 16 bytes decoded from hex |
| Caller | `u32` byte length followed by exact UTF-8 |
| Server | `u32` byte length followed by exact UTF-8 |
| Server revision | `u32` byte length followed by exact UTF-8 |
| Table ID | 32 bytes decoded from hex |
| Expiry | `u64` `valid_until`, Unix seconds UTC |
| Step count | `u32` number of steps |
| Steps | Each step in array order, `u32` index followed by its raw 32-byte digest |

[Digest vectors](../internal/approver/testdata/digests-v2.json) contain complete
Open inputs and expected canonical bytes. The vector clock is Unix second
`2000000000`. The decoded command is never included directly in the canonical
record. Its digest binds it to the step index and the rest of the proposal.

## Operations

### Open · `/v2/approvals/open` · 201

Send the following object.

```text
{
  "action": "ssh.batch.v2",
  "proposal_id": <hex string>,
  "caller": <string>,
  "server": <string>,
  "revision": <string>,
  "tableId": <hex string>,
  "valid_until": <integer>,
  "steps": [{"index": <integer>, "command": <string>, "step_digest": <hex string>}, ...],
  "request_digest": <hex string>
}
```

The approver accepts 1 to 20 steps numbered from zero in order. Commands must
be nonempty. It accepts expiry 60 to 900 seconds after its current Unix
second, inclusive, and at most 16 concurrent open proposals per caller.
The gateway should allow for transit time and clock skew when choosing expiry.
Pending and approved proposals with remaining work count toward the limit.
Denial, expiry, all steps completed, or a confirmed failed or unknown step
frees a slot. The approver rejects reusing a proposal ID.

Return `{"proposal_id": ..., "request_digest": ..., "approval_id": ...}`. The
gateway checks the echoed ID and digest against its proposal before saving the
approval ID. The approver can add `approval_url`, a string of at most 2048
bytes with the page where a person decides. It must use HTTPS, or HTTP with a
literal loopback address, and no user information. The gateway shows it to the
caller and refuses the answer to Open if it is invalid. It is not part of the
digest and grants nothing. Open creates a pending approval. An authorized decision occurs
through the approver's own approval interface.

### Lookup · `/v2/approvals/lookup` · 200

Send `{"approval_id": ..., "step": ..., "caller": ...}`. `step` is the
zero-based step index. Return the same three fields plus `proposal_id`,
`request_digest`, `step_digest` and `valid_until`. This is the grant. It
identifies one eligible step of one approved batch for one caller. An
unknown approval, a different caller and an index absent from the proposal
give the same response. Lookup does not reserve or consume a step.

The gateway uses trusted identity settings for proposal and execution. It
accepts identity headers only from the configured trusted peer, with each
header present once and the configured role matching. Alternatively, on a
loopback listener, a client bearer token identifies the one configured
caller. The executing caller must match the proposer. Enabling HTTP approval
requires identity settings or a client token. The client token must differ
from the machine token of this contract.
The default setting is `SSHGW_APPROVER=none`. Set `SSHGW_APPROVER=http` to use the HTTP adapter.

The gateway verifies the grant against its bounded in-memory proposal store
and the current server revision and table ID. The ticket carries the exact
stored command text. For an explicit approval, pass precisely that one
ticket to the decision core and accept only `ALLOW` for ticket index 0.
Standing permission, a plain read and any other answer produce
`approval_mismatch`. A request without an approval ID carries zero tickets.
Approvals from before a gateway restart require a new proposal.

### Use · `/v2/approvals/use` · 200

Send the seven grant fields from Lookup plus `event_id` in the same JSON
object. The approver rechecks approval, caller, expiry, sequence and the
complete binding. Expiry starts at `now >= valid_until`. The approver
atomically claims the step under the key `(approval_id, step)` and records
the event ID with it. Persist the claim before replying. Parallel claims
with different event IDs and replays with an identical event ID both have one
winner. A replay returns an error, even if it supplies the winning event ID.

Return `{"receipt_id": ..., "approval_id": ..., "step": ..., "event_id": ...}`.
The gateway takes its local step before this request and starts execution
only with a valid receipt matching the attempted claim. A transport error,
timeout, 5xx or invalid response leaves `approval_state: unknown` and
`not_started`. The gateway never sends Use again for that step.

### Finish · `/v2/approvals/finish` · 204

Send the four receipt fields plus `outcome`. The approver verifies the exact
receipt and records the outcome atomically. A valid receipt can finish after
expiry. A repeat with the same receipt and outcome returns 204. A repeat with
a different outcome returns 409 and preserves the first outcome.

Use `succeeded` only after exit code zero and an acknowledged completion
record. Use `failed` after a confirmed nonzero exit with acknowledged
completion. Use `unknown` for a signal exit, `not_started` after claim or an
unconfirmed result. Failed and unknown outcomes halt the batch. An unstarted
step or one without a successful Finish cannot unlock its successor. The
gateway advances only after exit code zero, a completion ACK and a confirmed
successful Finish. A lost Finish response halts the batch at the gateway.

## Errors

An error is a JSON object with an `error` string. The following meanings
apply to the listed operations. Known non-success Use responses from this
table mean the current call did not claim the step. In particular,
`step_used` can indicate that another call already won.

| HTTP | Error | Meaning |
| --- | --- | --- |
| 400 | `invalid_request` | Invalid JSON, fields, limits or identifier syntax |
| 400 | `unsupported_action` | Open action version is unsupported |
| 401 | `unauthorized` | Missing or invalid bearer authentication |
| 403 | `approval_denied` | The approver refused the proposal |
| 404 | `approval_not_found` | Approval, caller or step does not match |
| 404 | `receipt_not_found` | Finish receipt does not match a claim |
| 404 | `route_not_found` | Unknown endpoint |
| 405 | `method_not_allowed` | Method other than POST |
| 409 | `duplicate_proposal` | Proposal ID already used |
| 409 | `approval_pending` | Decision still pending |
| 409 | `approval_mismatch` | Use grant differs from the stored binding |
| 409 | `step_used` | The step already has a claim |
| 409 | `step_blocked` | The preceding step lacks a successful finish |
| 409 | `finish_conflict` | Outcome differs from the recorded outcome |
| 410 | `approval_expired` | The proposal has expired |
| 413 | `body_too_large` | Body exceeds the byte limit |
| 415 | `unsupported_media_type` | Content type is missing or unsupported |
| 422 | `digest_mismatch` | The proposal or a step digest differs |
| 429 | `too_many_open` | Caller has 16 open proposals |

Treat undocumented errors as protocol failures. For Use, treat them as an
unknown claim state. No error authorizes execution.

## Local stand-in

`internal/approvertest.New` supplies an HTTP handler for a loopback test
server. Tests call `Decide` directly to approve or deny a pending proposal.
The fixture accepts a controlled clock and keeps the ledger in memory for the
lifetime of the fixture. Use an HTTP wrapper to simulate latency or discard
a reply after the handler commits a claim. The fixture implements the
contract for testing. A deployed approver needs durable claims and its own
authorized decision interface.
