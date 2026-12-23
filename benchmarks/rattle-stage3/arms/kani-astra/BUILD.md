# kani-astra • Stage 3

The package root is arms/kani-astra, mounted as /work. Use the supplied localhost/stage3-kani-sandbox:latest image (packet ID local image, not published), Kani 0.68.0, CBMC 6.11.0 and the image nightly toolchain. No registry, external dependency, unstable option, hidden prover argument or compiler override is required. Release uses the same src/lib.rs, src/lex.rs, src/path.rs and src/lower.rs checked by Kani. Source modules restricted to tests/Kani supply only validation, predicates, tests, models and proof harnesses.

## Replay

Run in the arm root. The outer deadline includes listing and building, a stricter reading of the 1,800-second limit. Retain an evidence copy before repeating, since the command replaces the report and executable.

```sh
python3 - <<'PY'
from pathlib import Path
import shutil
if Path("target").exists(): shutil.rmtree("target")
Path("kani-list.json").unlink(missing_ok=True)
PY
timeout 1800s podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-kani-sandbox:latest bash -ec '
CARGO_NET_OFFLINE=true cargo kani list --format json
CARGO_NET_OFFLINE=true cargo kani >verify.log 2>&1
cargo build --release --offline
'
```

For evidence accounting and local checks run the following with the same podman invocation and bash -ec. Keep the original release ELF until the final checksum comparison. The full suite's only harness inventory file is kani-list.json. harness_list.json is its byte-identical copy under the requested additional name.

```sh
cp kani-list.json harness_list.json
perl table.pl rattle-stage1-unicode15-lower.tsv | cmp - src/lower.rs
perl report.pl
sha256sum target/release/gate >binary.sha256
wc -c target/release/gate
timeout 120 cargo test --release --offline
sha256sum -c binary.sha256
```

The test pipe invokes timeout 30 around each executable. Framing includes partial headers, invalid lengths, truncation after prior valid requests, exact EOF, opaque NUL/invalid bytes and checks for leftover stdout or stderr. The differential run uses a deterministic local generator and the independent model for 100,000 command/aggregation comparisons and 7,000 structured paths plus truncations. A separate test enumerates all 65,536 two-byte inputs against the Rust UTF-8/whitespace primitives. The pressure case uses 238 256-byte patterns and a 4,096-byte path. There was no access to scoring inputs or results.

## Inputs and records

The pinned input digests checked before use were e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd (specification) and 9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf (table). table.pl reproduces the embedded source without modifying the packet. Reported line counts are for Rust sources in src and tests, counting printed fixtures as specification, assertions/assumptions/witnesses as specification and the embedded table once. The two bookkeeping/regeneration scripts, manifests, packet and snapshots are outside the compiled source tally. Wrapped counts each physical line at least once. No human review was timed.

INVENTORY.tsv is derived from source attributes, cross-checked against the list and mapped to the final log. BOUNDS.tsv separates ordinary successful/failed/undetermined/unreachable checks from covers. Unreachable internal library or panic-path checks are not unreachable witnesses. Kani prints solver wall times per harness but no per-harness peak RSS under the exact evidence command. The 16 GiB container limit is a limit only. The transcript owner has token accounting. No access to host process statistics, billing or other sessions was used.

Only the three expressly permitted [platform rules] calls were used for standing rules. The target/action query had no offline-build rule. All work is isolated in this arm. No permanent service or repository was changed. To revert the implementation use checkpoints/L1, which contains its own manifests, source, pinned TSV, test log and executable. The current tree is the final source unless marked otherwise. The Lead owns custody and scoring of both snapshots.

## Results and limitations

* Start 2026-12-22T20:59:27Z. L1 candidate 2026-12-22T21:02:39Z, 192 seconds. checkpoints/L1/gate is 595,976 bytes, SHA-256 99369fc745216877733804cdda683e9ef2c4112a376be0774a3b15d60f4b45a4.
* Clean evidence from 2026-12-22T21:31:55Z to 2026-12-22T21:49:30Z, 1,055 seconds including the listing and release build. All nine passed with 160/160 covers satisfied. No failed, undetermined or failed-unwind checks. All ten local tests passed after release. The final executable target/release/gate is 509,864 bytes, expected SHA-256 5dae556c865720f62ff10cdacbe683ca36e706f801651368f7d358e3807b9d2b. final-tests.log records the tests. The checksum held across tests. No private scoring calls were made by the builder.
* During development three earlier short-frame experiments with allocation-heavy code hit local cutoffs (100, 150 and 180 seconds). An initial 64-stage experiment stopped at 450 seconds. A separate development group reached its 560-second limit exploring an over-cap, 65-class case. None is evidence. The larger arrays caused Kani to expand unrelated parser paths. Using the fixed 19-stage frame and bounded scratch allowed checking without disabling any property. Long commands, 64 classes and over-cap requests remain tested only. Repeated tool preflight timeouts on one long diagnostic invocation were resolved by issuing the simple sandbox command. No credential or guard change was made.
* End time and per-phase durations are in end_utc and LEDGER.tsv. NA means unavailable to this isolated session, including model token counts and exact full tool-call counts. The time ledger partitions wall time by the primary activity, with development verification overlapping editing. The caller's transcript supplies authoritative metering. No assessor scorecards or replay outcomes are included.
