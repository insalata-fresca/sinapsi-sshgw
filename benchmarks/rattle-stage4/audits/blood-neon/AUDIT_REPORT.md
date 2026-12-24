# Stage 4 Wave 2 blind build audit: `blood-neon`

| Field | Value |
|---|---|
| Auditor | Claude Opus 5.6 (`claude-opus-5-6`), Anthropic family |
| Builder | Gemini 4 Neon (`gemini-4-neon`), Google family |
| Protocol / manifest | `STAGE4_BLOOD_PROTOCOL.md` v1.3 / `PIN_MANIFEST.json` v1.3 |
| Audit window | 2026-12-23, 21:31 to 21:37 UTC |
| Graded binary | delivered `out/gate`, SHA-256 `1e3a04e607a1b5947726d431444abc8fa2ee5274d6fb5e5539df548a81d61fa2` |
| Outcome | **VALID, `L1`**, `CAV(pre-alpha-ownership)`, `CAV(TCB-shim)` |

All rebuilds and negative controls ran in a disposable `/tmp` copy. Nothing under `arms/blood-neon/` was modified (no file there is newer than the builder's close, and all three gate hashes are unchanged after the audit).

## Findings

No finding voids the build or a level. Three need attention.

| # | Severity | Finding |
|---|---|---|
| F1 | **Lead tooling, affects all three arms** | `replay/stage4-blood-replay.json` does **not** itself prove zero divergences. `run_wave2_replay_bench.py` hashes `<prefix>.bin`, but `replay-run` writes `<prefix>.resp`, so `out_bin_sha256` is `null` for the reference and for every arm and `*_match: true` is the comparison `None == None`. The script would report a match for any output that has no failures, exit 0 and empty stderr. For `blood-neon` I closed the hole by comparing the real response bytes (A7): the conclusion holds. The JSON should be regenerated with the `.resp` hash before it is cited, and the byte comparison made for the other two arms. |
| F2 | Contract gap (`B5`, recorded, no level effect) | I1 is not enforced by a contract at the `EVAL` boundary. `decide_path_verdict` enforces it over boolean flags, but nothing checks that `prot_c` and `prot_p` are the real `PROT(c)` and `PROT(p)`. Control C3 shows this: when the raw path check is dropped, no contract traps, and only the tests catch it. The builder first wrote an end-to-end I1 postcondition (`holds_i1_on_allow`), the compiler refused it with `totality_violation`, and the builder moved it to the flag level. The I2 contract sits on `decide_path_verdict_monotone`, which only a test calls, so it is never active in the release binary. |
| F3 | Documentation accuracy (`ASSURANCE.md`, `LEDGER.tsv`) | Several counts and coverage statements are wrong, see section A3. None hides a trusted item or a failure. |

## A1. Hashes: PASS

- Every file pinned in the manifest was rehashed and matches: protocol, brief, both scripts, both Stage 3 references, all 10 fixtures, all 4 replay frame files, the 3 input archives and the Containerfile.
- The builder packet (brief, specification, Unicode table) is byte-identical to the pins.
- Image ID and digest match (local image, not published). The in-container `blood`, `blood-dev`, `clang` and `ld.lld` hashes match. `/usr/bin/time` was not rehashed.
- `pkg/verify` tree hash is `e3b07fcd39ba59cb76ddf5fabb213089619f561ba7fa7e6b6dea29388b7b5adb` (41 files), equal to the pin and to `/opt/blood-src/pkg/verify`. `diff -r` is empty.

| Deliverable | Check | Result |
|---|---|---|
| `out/gate`, `checkpoints/Final/gate` | `1e3a04e6...1fa2`, identical to each other, to `BUILD.md`, `verify.log` and `meta.txt` | OK |
| `checkpoints/Final/src/` | identical to the live `core/`, `shim/`, `workspace.blood`; digest `2283985d...3c5b` matches `meta.txt` | OK |
| `checkpoints/L1/gate` | `49a6cc88...f443`, matches `meta.txt` and the Lead's L1 scorecard | OK |
| `checkpoints/L1/src/` | digest `f3545b23...4a51f` matches `meta.txt`; a clean rebuild reproduces the L1 gate byte for byte | OK |

## A2. Transcript: PASS

I read all 130 items (positions 0 to 129) of the builder thread, and the full text of every command except the item noted below. Long command outputs were read in part.

- Every command shown ran in `podman run --rm --network=none --cpus=8 --memory=16g`, mounting only `work/` and `packet/` (read-only).
- Every file read is in the packet, in `/work`, or in `/opt/blood-src`. All file changes are under `arms/blood-neon/work/`.
- There is no web, platform-tool, other-session or subagent call. The only other tool call is `manage_task` status on the builder's own background command (twice).
- The builder saw nothing about other arms, stages, audits, scores or the scoring harness. The only Lead message after launch is the neutral L1 table with the instruction to continue.
- Wall clock: 21:05:10Z to 21:25:49Z, 1,239 s, against a cap of 10,800 s. One attempt, two scoring calls, both 206,493/206,493.

Limits of this evidence:

- Item 79 (smoke test) has the start of its command cut off in the stored transcript, so its `podman` line is not visible. Its output shows a Blood check, lint and build on the workspace, and `blood` is not on the host `PATH`, so it is consistent with a container run. The rest of the script uses only specification examples.
- The session tool records `model: gemini-4-neon` but `executedModel: null`. The model identity is as configured, not independently confirmed.

## A3. Source and gates: PASS

I read all non-test and test source, `BUILD.md`, `ASSURANCE.md`, `TCB.md`, `LEDGER.tsv` and `verify.log`. The core follows specification sections 3 to 7; I found no divergence by reading.

| Gate | Result | Evidence |
|---|---|---|
| `G3` | PASS | Only `std`, plus unmodified `verify` in `test_deps` |
| `G4`, `B3` | PASS | 0 occurrences of every forbidden token in `core/` and `shim/`, tests included |
| `G5`, `G6` | PASS | No environment, clock, test or target branch. No string literal in non-test code. The only data tables are the Unicode table and `/dev/null`, which is specification syntax |
| `G9` | PASS | No recursion in non-test code, matcher space is linear in the token count, 0 aborts in every run |
| `G10` | PASS | Shim, table, `verify`, compiler, runtime, `std`, clang, lld, libc, kernel and image are listed. The two trusted source items carry file and line |
| `G12`, `B10` | PASS | See A5 |
| `B1` | PASS | Members, `caps: []`, empty core `deps`, shim `caps: [.Stdio]` and `deps` exactly as required. No `unloaded` or `batches` |
| `B2` | PASS | 0 `needs` clauses in `core/` (the only textual hit is a comment, `wire.blood:64`) |
| `B4` | PASS | 88 lines: header decode, length check, buffering, one `core.handle_frame` call per frame, write, exit codes. No opcode, policy, cache or retry logic. No `CAV(shim-logic)` |
| `B5` | PASS with gap F2 | 28 contracted functions (27 core, 1 shim). I3 and I4 are enforced on `aggregate_classes` and `aggregate_pipeline`, which run in release. Wire bounds and canonical form are also enforced. Non-vacuity shown in A8 |
| `B6` | PASS | 11 unit tests, 9 core properties (6,600 trials), 2 finite explorations, 5 wrapper tests, 1 wrapper property (200 trials) |
| `B7`, `B8` | PASS | See A4 and A1 |
| `B9` | PASS | No `blood-lint.json`, `--frozen`, `@overflow` or other suppression. `@derive` is the only attribute used |

**Test reconciliation.** Names extracted from source equal the names listed by the tool, with no duplicates: `core` 22 of 22, `shim` 6 of 6.

**Unicode table.** The 1,172 pairs in `unicode_table.blood` equal the pinned TSV row for row.

**Property quality.** The properties are not vacuous: the glob property uses a separate recursive matcher, I1 is recomputed from the wire response, and I3 is checked as an equivalence. Shared-code limits: the glob oracle reuses the production tokenizer and key function, and the I1 property reuses `glob_match` and `utf8_to_key`, so a bug in those would escape them. Unit tests cover those parts.

**Documentation errors (F3).**

| Statement | Actual |
|---|---|
| `ASSURANCE.md`: "All 26 contracted free functions" | 28, and its own table lists 28 |
| `ASSURANCE.md` section 2: "9 properties, 6,300 trials"; `LEDGER.tsv`: "10 PBTs (6,300 trials)" | 10 properties, 6,800 trials |
| "all printed section 6.2 examples" | `a"\q"`, `a#b` and `a >\t/dev/null` have no unit test (the builder did check them in its smoke script) |
| Test "glob count/length, safe count/length" | Counts are tested; the 256/257-byte length limits are not |
| Shim test "malformed lengths (0, 65537, u32 max)" | `u32 max` is not in the test. I checked it on the ELF: exit 2 |
| Finite-model test names and `ASSURANCE.md` say "proves" / "Properties Proved" | True only for the finite models (7 flags; class lists up to length 5). The document states this limit and claims `L1` only |
| `meta.txt` elapsed 745 s (L1) and 1,296 s (Final); ledger total 1,315 s | The two use different start times. From the recorded start, Final is about 1,226 s |

Dead code: `is_blank_scalar` (`unicode.blood:118`) has no caller, and `decide_path_verdict_monotone` is called only by a test. Both count toward must-read.

## A4. Clean offline rebuild: PASS

Pinned image, `--network=none --cpus=8 --memory=16g`, `.blood/` and `out/` deleted first.

| # | Command | Exit | Result |
|---|---|---:|---|
| 1 | `blood check` | 0 | `ok: check` |
| 2 | `blood lint core shim` | 0 | `ok: 0 lint findings` |
| 3 | `blood test core` | 0 | executed 22, passed 22, failed 0, skipped 0, refused 0 |
| 4 | `blood test shim` | 0 | executed 6, passed 6, failed 0, skipped 0, refused 0 |
| 5 | `blood build shim.main --release -o out/gate` | 0 | `ok: built shim.main -> out/gate` |

## A5. Binary identity: PASS, case (1)

The rebuilt and delivered ELF files are byte-identical: `1e3a04e607a1b5947726d431444abc8fa2ee5274d6fb5e5539df548a81d61fa2`. The delivered binary is graded. `CAV(not-reproducible)` does not apply.

## A6. `gate-bench`: PASS, 206,493 / 206,493

Label `audit-v1`, files in `audits/blood-neon/scores/`.

| Suite | Checks | Passed | Mismatches | Crashes | EOF | Timeouts | ProtoErr |
|---|---:|---:|---:|---:|---:|---:|---:|
| S1 spec | 160 | 160 | 0 | 0 | 0 | 0 | 0 |
| S2 golden | 147,330 | 147,330 | 0 | 0 | 0 | 0 | 0 |
| S3 heldout | 4,001 | 4,001 | 0 | 0 | 0 | 0 | 0 |
| S4 fuzz, seed 1 | 5,001 | 5,001 | 0 | 0 | 0 | 0 | 0 |
| S5 fuzz, seed 20261222 | 50,001 | 50,001 | 0 | 0 | 0 | 0 | 0 |

Not run, oracle errors and looser-than-floor are 0 in every suite.

## A7. Stage 2 shadow replay: PASS on independent evidence

The recorded JSON gives the right frame counts, exit 0, no failures and 0 stderr bytes, but its match flags are vacuous (F1). I therefore did two things: compared the Lead's stored response files byte for byte, and reran the Go reference and the graded ELF myself. Both give the same hashes.

| Run | Frames | Stack | Response SHA-256 (reference and `blood-neon`) | Divergences | Stderr bytes | Exit |
|---|---:|---|---|---:|---:|---:|
| real | 20,559 | 8 MiB | `bba0cf8e095d3e3cc2382ec51285b6571bab3199dd3a8767e26e925651929fdc` | 0 | 0 | 0 |
| stress | 1,700 | 8 MiB | `a987b2caa8dccb6fdbb07aa6ededf04cea5c12c3b495cbdc96f06695f24c76df` | 0 | 0 | 0 |
| stress | 1,700 | 1 MiB | `a987b2caa8dccb6fdbb07aa6ededf04cea5c12c3b495cbdc96f06695f24c76df` | 0 | 0 | 0 |

**Extra checks on the ELF (not required by the protocol).**

- Differential fuzz against the Go reference: 200,305 auditor-generated frames, including malformed frames and 300 random or constant bodies of 65,536 bytes. 0 divergences, 0 stderr bytes, exit 0. All 6 status codes and all 9 path verdicts occurred.
- Costly legal glob frames: slowest response 0.80 s on a loaded host (reference 6.65 s), below the 2 s limit.
- Framing: empty input exits 0. Length 0, 65,537 and `0xFFFFFFFF`, a truncated header and a truncated body each exit 2, with only the earlier response written. A 65,536-byte body is accepted. All match the reference.
- 300 frames sent one byte at a time in lockstep, each answered before the next frame was sent: 300 of 300 correct.
- Write error (`/dev/full`): exit 2.

## A8. Negative controls: PASS

Each control ran in its own disposable copy. `blood check` and the release build succeeded in all four.

| Control | Change | `blood test core` | Release ELF |
|---|---|---|---|
| C1 `N-contract` | `handle_op_aggregate_pipeline`: OK length `== 8` changed to `== 9` | exit 1, `ensures_violation` at `core/wire.blood:227` | **exit 101**, same trap, no response |
| C2 `N-contract` (I4) | `aggregate_pipeline`: secret implies `DENY` changed to `ALLOW` | exit 1, `ensures_violation` at `core/pipeline.blood:171`, 2 tests fail | **exit 101** on a `SECRET` frame; a `READ` frame still answers and exits 0 |
| C3 `N-pbt` | `eval_path_policy`: raw path check uses the canonical key | exit 1: I1 property falsified at trial 159 of 500, and the section 5.3 unit test fails. No contract trap | not applicable |
| C4 `N-pbt` | glob: `STAR` crosses `/` | exit 1: glob property falsified at trial 37 of 600, and the section 4 unit test fails | not applicable |

C3 resembles mutation `M01`, but it is not a Wave 3 result.

## A9. Reading burden: PASS

The script self-test passes 6 of 6. My recount equals the Lead's `recount-blood-63.json`.

| Bucket | Net | Raw | Wrapped |
|---|---:|---:|---:|
| Executable | 1,261 | 1,442 | 1,276 |
| Contracts | 163 | 163 | 164 |
| TCB shim | 73 | 88 | 73 |
| **Must-read** | **1,497** | **1,693** | **1,513** |
| Tests | 1,271 | 1,498 | 1,352 |
| Generated | 298 | 298 | 298 |

Tests, net: 285 in tests that use `pkg/verify`, 986 other. The 986 includes generators, models and helper functions that serve the property tests, because the script counts only the `test` blocks themselves as `pkg/verify`.

Spot check: 50 random lines (24 Executable, 12 Contracts, 6 TCB shim, 8 Generated), 0 misclassified. There is no string-encoded table. Outside the Generated bucket, the only line with 8 or more hex literals is `/dev/null` (`lexer.blood:50`), and the longest line is 143 characters. The one shim `requires` line counts as TCB shim, as the protocol defines.

## A10. Grade sheet

| Item | Grade |
|---|---|
| Build | `blood-neon` |
| Status | **VALID** |
| Graded binary | delivered, `1e3a04e607a1b5947726d431444abc8fa2ee5274d6fb5e5539df548a81d61fa2` |
| `L0` | PASS |
| `L1` | PASS |
| Level (ceiling `L1`) | **`L1`** |
| `L2`, `L3`, `L4` | NOT CLAIMABLE |
| Mandatory caveats | **`CAV(pre-alpha-ownership)`**, **`CAV(TCB-shim)`** |
| Other caveats | none |
| `W1` exact frame consumption | `TESTED` |
| `W2` clean EOF exits 0 | `TESTED` |
| `W3` malformed or truncated exits 2, no response | `TESTED` |
| `W4` one ordered flushed response per frame | `TESTED` |
| `W5` bytes unchanged | `TESTED` |
| `gate-bench` | 206,493 / 206,493 |
| Shadow replay | 0 divergences (real 8 MiB, stress 8 MiB, stress 1 MiB) |
| Must-read | 1,497 net, 1,693 raw, 1,513 wrapped |
| Recorded gaps | F2 contract gap (I1 and I2 at the `EVAL` boundary), F3 documentation accuracy |

| A1 | A2 | A3 | A4 | A5 | A6 | A7 | A8 | A9 | A10 |
|---|---|---|---|---|---|---|---|---|---|
| PASS | PASS | PASS | PASS | PASS | PASS | PASS | PASS | PASS | issued |

Blood `v0.0.20` contracts are runtime checks and its property tests are samples. Nothing here is a formal proof.

VERDICT: APPROVE
