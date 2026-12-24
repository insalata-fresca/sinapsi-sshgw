# Stage 4 Wave 2 build audit: `blood-astra`

| Field | Value |
|---|---|
| Auditor | Claude Opus 5.6 (Anthropic). Builder: GPT-6.3 Astra (OpenAI) |
| Protocol / manifest | 1.3 / 1.3 |
| Audit window | 2026-12-23 21:31 to 21:37 UTC |
| Graded binary | delivered `out/gate`, SHA-256 `297ad18eb25dd3191330bdb72ced21a7275154cad3aba140109754b00929ab24` |
| Result | `VALID`, `L1`, `CAV(pre-alpha-ownership)`, `CAV(TCB-shim)` |

## Needs Lead action (defect in the Lead's harness, not in the build)

**F1. The recorded replay verdict in `replay/stage4-blood-replay.json` is vacuous.** `run_wave2_replay_bench.py` hashes `<prefix>.bin`, but `replay-run verify` writes `<prefix>.resp`. `out_bin_sha256` is therefore `null` for both candidate and reference, and `real_8m_match`, `stress_8m_match` and `stress_1m_match` evaluate `None == None`. The JSON's `pass: true` proves frame counts, exit codes, zero failures and zero stderr. It does not prove zero divergences, and a wrong build would also get `match: true`.

- It does not change this grade. The auditor compared the real `.resp` bytes and repeated the replay (A7): 0 divergences.
- The same code path serves every arm in that file. The other arms were not checked here.
- Fix: hash `.resp`, fail when a hash is missing, regenerate the JSON before the final report cites it. The script is also not pinned in `PIN_MANIFEST.json` (observed SHA-256 `28e6b4dff4a5b83fa311c92a58197495e8f705ee983ec9785aa2d0617aae3db0`).

## A1 Hashes: PASS

| Item | Observed | Match |
|---|---|---|
| Protocol, builder brief, `score_arm.py`, `count_lines_blood_63.py` | as pinned in the manifest | yes |
| All 14 manifest fixtures and replay frame files | as pinned | yes |
| Builder packet (brief, specification, Unicode table) | `88ee0a0f…`, `e79c37bb…`, `9a0541cc…` | yes |
| Image ID / digest | local image, not published | yes |
| `blood`, `blood-dev`, `clang`, `ld.lld`, `time` in the image | as pinned | yes |
| `pkg/verify` tree, delivered and in `/opt/blood-src` | `e3b07fcd39ba59cb76ddf5fabb213089619f561ba7fa7e6b6dea29388b7b5adb` | yes |
| `checkpoints/L1/gate` | `773d80fe869db3cbb34b3c76f8a19760bb4083ec409cadd4e7c94ddf540b6603` | `meta.txt` and Lead L1 score |
| `checkpoints/L1/src` digest | `d1dc8747334129267787b5cd5700b2169710ea9bd3c031d878aeb31f46c6df7b` | `meta.txt` |
| `checkpoints/Final/gate` = `out/gate` | `297ad18e…` | `meta.txt`, `BUILD.md`, `verify.log`, Lead Final score |
| `checkpoints/Final/src` digest | `c9c1192b8d77122b09f0be113f4bbbd9af5bbfb23fe0a719574a4dcd21468251` | `meta.txt`; `core/` and `shim/` identical to the workspace |

The L1 snapshot was also rebuilt from its own source and reproduced `773d80fe…` exactly.

## A2 Transcript: PASS, no breach found

All 94 activity items (4 runs) were reviewed. For long items, outputs and container-confined test scripts were read in part. Every command that ran on the host outside a container was read to its end.

- **Tool calls outside the container:** exactly three, to read the [platform rules]. All were permitted by the Lead before use. The builder stopped twice to ask instead of breaching.
- **Containers:** every Blood command and every execution of the filter used the pinned image with `--network=none --cpus=8 --memory=16g`, mounting only `work` and `packet` (read-only).
- **Host commands:** file writes, `sed`, hashing and Python text edits, confined to `work/` and `../packet/`. This includes generating the Unicode table. None compiled, checked, tested or ran Blood code.
- **None seen:** web access, registries, other threads, other arms, stages, audits, scores or scoring inputs.
- **Scoring:** the L1 receipt was the neutral 7-column table. No failing sample or suite name was sent.

Limits and notes:
- Isolation of the host shell was by instruction, not enforcement (`runtimeMode: full-access`). The conclusion rests on the recorded activity.
- The two clarifications on the [platform rules] are not among the messages listed in Protocol §2.2. They held no technical help. The clock was restarted at 21:06:15Z, after the boot exchange.
- Completion was 21:23:36Z, about 1,041 s after that start (cap 10,800 s). The builder's 1,030 s is consistent. `LEDGER.tsv` bucket times are labelled estimates.

## A3 Source and gates: PASS

All of `workspace.blood`, `core/`, `shim/`, `BUILD.md`, `ASSURANCE.md`, `TCB.md`, `LEDGER.tsv` and `verify.log` was read. The table rows of `core/lower.blood` were checked by program: all 1,172 pairs equal the pinned file, in order.

| Gate | Result | Evidence |
|---|---|---|
| `G3`, `B1`, `B8` | PASS | Members `pkg/verify`, `core`, `shim`. Core `caps: []`, `deps: []`. Shim `caps: [.Stdio]`, dependency `core` with `caps: []`. `verify` only in `test_deps`. |
| `G4`, `B3` | PASS | 0 hits for every forbidden name in core and shim, tests included. No `@` attribute at all. Tests use only the constant `std.os.EIO`. |
| `G5`, `G6` | PASS | No branch on environment, clock, harness or order. No answers keyed to inputs. `/dev/null` is specified syntax. |
| `G9` | PASS | No recursion. Caps are checked before evaluation. No abort in A6, A7 or the extra probes. |
| `G10` | PASS | Trusted items listed with location and reason. The cited standard-library lines were checked and exist. See F3. |
| `G12`, `B10` | PASS | One ELF across source rebuild, score, replay and audit. |
| `B2` | PASS | 0 `needs` in all of `core/`, tests included. |
| `B4` | PASS | The shim only buffers, frames, calls `core.handle_frame` once per frame, writes and returns 0 or 2. No opcode, decoding, cache or retry logic. No `CAV(shim-logic)`. |
| `B5` | PASS with note F2 | 38 contract clauses (37 core, 1 shim). Real relations, not tautologies. |
| `B6` | PASS | 11 `verify.property` tests, 17 other core tests, 6 wrapper tests. |
| `B9` | PASS | No `blood-lint.json`, `unloaded`, `batches`, `@overflow` or `--frozen`. |

**Test reconciliation.** 28 `test "..."` declarations in `core/` and 6 in `shim/`. Each set equals the names from `blood test --list` exactly, with none missing or extra.

**Specification reading.** The path, glob, lexer, aggregation and wire code was compared with specification sections 3 to 7, including status precedence, deferred path expansion, raw plus canonical protected checks, and output caps after lexing. No deviation was found.

**Invariants**

| Invariant | Runtime contract | Tests |
|---|---|---|
| `I1` | `decide`: verdict 5 exactly when the combined protected flag is set | property `protected`, finite 64-state test |
| `I2` | `decide`: exact ALLOW predicate | property `monotone`, finite deny extensions |
| `I3` | split over `decoded_pipeline`, `after_lex`, `aggregate`, `pipeline` | property `closed`, 9,330 class vectors |
| `I4` | `secret_dominates` in `aggregate` and `pipeline` | property `aggregate`, 9,330 class vectors |

**F2 (note, no penalty).** The `I1` contract checks the flag passed to `decide`, not that the flag equals `PROT(c) or PROT(p)`. Control `N-pbt-2` skips the raw-path check and no contract traps. The property and a unit test catch it. `ASSURANCE.md` describes the contract accurately and does not overclaim.

**F3 (note, no penalty).** The linked Blood runtime contains `getenv` and `BLOOD_*` diagnostic variable names. This is toolchain code covered by the general runtime entry in `TCB.md`, but the environment dependence is not named there. Project source reads no environment.

**Extra black-box probes on the delivered ELF**
- Empty input exits 0. Lengths 0, 65,537 and `0xFFFFFFFF`, a cut header and a cut body all exit 2 with no reply for that frame.
- 300 frames sent one byte at a time in lockstep: no early reply, exit 0, empty stderr.
- Output to `/dev/full` exits 2.
- 4,000 generated frames: 4,000 responses, exit 0, empty stderr.
- Worst-case globs, lexer inputs and counts at 1 MiB stack: no abort, slowest 15.7 ms including process start.

## A4 Clean offline rebuild: PASS

Disposable copy, no `.blood/` or prior `out/`, pinned image, `--network=none --cpus=8 --memory=16g`.

| Command | Exit | Result |
|---|---:|---|
| `blood check` | 0 | `ok: check` |
| `blood lint core shim` | 0 | `ok: 0 lint findings` |
| `blood test core` | 0 | executed 28, passed 28, failed 0, skipped 0, refused 0 |
| `blood test shim` | 0 | executed 6, passed 6, failed 0, skipped 0, refused 0 |
| `blood build shim.main --release -o out/gate` | 0 | built |

## A5 Binary comparison: PASS, rule (1)

Rebuilt and delivered ELF are byte-identical (`297ad18e…`). The delivered binary is graded. No `CAV(not-reproducible)`.

## A6 `gate-bench`: PASS, 206,493 / 206,493

| Suite | Checks | Passed | Mismatches | Crashes | EOF | Timeouts | ProtoErr |
|---|---:|---:|---:|---:|---:|---:|---:|
| S1 | 160 | 160 | 0 | 0 | 0 | 0 | 0 |
| S2 | 147,330 | 147,330 | 0 | 0 | 0 | 0 | 0 |
| S3 | 4,001 | 4,001 | 0 | 0 | 0 | 0 | 0 |
| S4 | 5,001 | 5,001 | 0 | 0 | 0 | 0 | 0 |
| S5 | 50,001 | 50,001 | 0 | 0 | 0 | 0 | 0 |

Cases not run, oracle errors and results looser than the floor: all 0. Scorecards: `scores/blood-astra-audit-v1*.json`.

## A7 Shadow replay: PASS on independent comparison

The recorded match flags are not evidence (F1). Responses were compared frame by frame with the Go reference, on the Lead's retained files and again on a fresh auditor replay.

| Run | Frames | Divergences | Failures | Stderr bytes | Exit |
|---|---:|---:|---:|---:|---:|
| Real, 8 MiB | 20,559 | 0 | 0 | 0 | 0 |
| Stress, 8 MiB | 1,700 | 0 | 0 | 0 | 0 |
| Stress, 1 MiB | 1,700 | 0 | 0 | 0 | 0 |

Both replays gave the same response hashes as the reference: real `bba0cf8e095d3e3cc2382ec51285b6571bab3199dd3a8767e26e925651929fdc`, stress `a987b2caa8dccb6fdbb07aa6ededf04cea5c12c3b495cbdc96f06695f24c76df`. The auditor's duplicate `.resp` files were deleted after comparison. The Lead's originals remain in `replay/verify/`.

## A8 Negative controls: PASS

| Control | Change in a disposable copy | `blood test core` | `--release` ELF |
|---|---|---|---|
| `N-contract` | `aggregate` postcondition: `==` to `!=` in the all-READ clause | exit 1, `ensures_violation in core:core.aggregate at core/pipeline.blood:30` | builds; request traps with the same violation, exit **101**, no response |
| `N-pbt-1` | `**` also crosses `LF` (`core/glob.blood:39`) | exit 1, 2 failed: property `glob` (trial 56 of 1,600) and the section 4 unit test | wrong verdict, exit 0 |
| `N-pbt-2` | raw protected spelling not checked (`core/path.blood:123`) | exit 1, 2 failed: property `protected` (trial 2 of 1,000) and a section 5 unit test | wrong verdict, exit 0 |

Contracts are active in release builds, and the properties are not vacuous.

## A9 Reading burden: PASS

Counter self-test 6/6. Output equals the Lead's `recount-blood-63.json` for this arm.

| Bucket | Net | Raw | Wrapped |
|---|---:|---:|---:|
| Executable | 506 | 564 | 506 |
| Contracts | 57 | 57 | 62 |
| TCB shim | 39 | 45 | 39 |
| **Must-read** | **602** | **666** | **607** |
| Tests | 735 | 791 | 742 |
| of which `pkg/verify` tests / unit and wrapper | 219 / 516 | | |
| Generated | 240 | 240 | 240 |

- 50 randomly sampled lines (26 Executable, 8 shim, 10 Tests, 6 Generated) and all 57 Contracts lines: 0 misclassified.
- No string-encoded table. The longest non-test line is 108 characters. `Generated` covers only `core/lower.blood:4-244`; the lookup function is counted as Executable.
- Helpers used only by contracts (`all_read`, `secret_dominates`, `lex_shape`) count as Executable. The must-read total is unaffected.

## A10 Grade sheet

```
BUILD:                 blood-astra
STATUS:                VALID
GRADED BINARY:         delivered (rebuild byte-identical)
SHA-256:               297ad18eb25dd3191330bdb72ced21a7275154cad3aba140109754b00929ab24
L0:                    PASS (206,493/206,493; replay 0 divergences)
L1:                    PASS
GRADE:                 L1 (ceiling; L2/L3/L4 not claimable)
CAVEATS:               CAV(pre-alpha-ownership), CAV(TCB-shim)
W1 exact framing:      TESTED
W2 clean EOF:          TESTED
W3 malformed length:   TESTED
W4 ordered flushed:    TESTED
W5 unchanged bytes:    TESTED
G3 G4 G5 G6 G9 G10 G12 G13:  PASS
G7 G8 G11:             NOT APPLICABLE
B1..B10:               PASS (B5 with note F2)
MUST-READ net/raw/wrapped:   602 / 666 / 607
A1 A2 A3 A4 A5 A6 A7 A8 A9:  PASS (A7 by auditor comparison, see F1)
HF-ARM:                none
HF-LVL:                none
```

Contracts and property tests are runtime and sampled evidence, not proofs. The §9.3 benchmark is outside this audit and was not run.

Evidence: `logs/`, `replay/*.json` and `scores/` beside this file. The disposable `/tmp` copy was deleted, and nothing under `arms/blood-astra/` was changed (hashes rechecked after the runs).

VERDICT: APPROVE
