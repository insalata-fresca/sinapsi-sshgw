# verus-astra offline build

Run from arms/verus-astra. The only mounted workspace is this directory. The first line performs the Appendix clean step with Python to comply with the host shell restriction. The evidence invocation uses the pinned CPU and memory options. No optional Verus flags, cache reuse, partial verification or raised limits.

```sh
python3 -c 'import shutil, pathlib; p=pathlib.Path("out"); p.exists() and shutil.rmtree(p)'
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -ec '
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
```

The image reference and ID are pinned by the packet to localhost/stage3-verus-sandbox:latest and local image, not published. The ID was not independently queried outside the sandbox. Verus reported 0.2026.12.20.7c69201 and Rust 1.100.1. Both packet inputs matched the SHA-256 values in §1.1 before use. No network, additional repository, other arm or hidden corpus was accessed. The standing [platform rules] calls were the sole platform reads under the explicit clarification.

|Candidate|SHA-256|Bytes|
|---|---|---:|
|checkpoints/L1/gate|122947b921bc3d8dbebad739c1c8fb13ae651e6afd354a9b53a3f020d9ee4c3e|4519920|
|out/gate|b3ee4e8f23767ce69e50cd87bdb5afbbc1514d84fb24d10663e64e8d2af89ca5|4519888|

The final source tree is core/lib.rs and shim/main.rs. No generator is needed. The first snapshot also includes its own core, shim, out/gate and verifier results. Rebuild that snapshot separately by using those source copies with the same command. The final binary adds preallocation and direct row pushes to reduce large-policy latency.

## Replay local tests and inventory

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -ec '
rustc --edition=2021 -O tests.rs -o out/tests
timeout 30 out/tests
awk -f inventory.awk verify.json core/lib.rs >INVENTORY.tsv
'
```

The root verify.json copies the final out/verify.json. The root verify.log includes the command, entire stderr (empty) and successful exit codes. For a fresh audit copy the newly generated JSON before rebuilding the inventory. All 93 exec, 143 proof and 15 recursive spec functions occur in the function breakdown. The other 104 nonrecursive spec definitions are named under func-details. The inventory records one-based JSON lines. The specification and implementation use the same pure transition descriptions, rendered as recursive sequence equations and iterative vector code. The executable refinement is checked even for the optimized row implementation.

For the independence replay, strip.py is a source editing script that creates independent.rs from the submitted core. It deletes the top-level models, dependent contracts, ghost loop equalities and example proofs in a disposable copy. Run the following from this workspace.

```sh
python3 strip.py
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest timeout 600 verus --no-cheating --crate-type=lib --crate-name gate_core independent.rs
```

This supplementary run gave 117 verified and zero errors. It is not the evidence build. Verification of both checkpoints and all executable tests used the prescribed offline sandbox. tests.log records final checksums and stress timings. The first exhaustive class-triple test had a seven-byte expected approval instead of eight. The harness assertion failed, the expected decisive high byte was restored and all 216 combinations passed. No filter abort occurred. Earlier development checks included syntax, termination, postcondition, trigger and computation fixes. No single obligation reached the retry stop rule. No private scoring calls were made by the builder.

LINES.tsv uses physical lines and non-comment net lines. The wrapped column sums the ceiling of non-comment line lengths divided by 100. Generated counts the compressed Unicode mapping cases. Declarations, contracts and dispatch code around those cases remain in the main buckets. Test counts include tests.rs and its three included fragments. Administrative scripts, input artifacts and duplicate snapshots are outside the delivered filter and test source count. No human review time was measured.

## Timing and accounting

start_utc is the first shell timestamp after the mandatory [platform rules] read. L1 submission is recorded in checkpoints/L1/l1_utc. end_utc marks the root tree as Final. Neither local timestamp includes a private harness run. checkpoint-replay.log records a second run of the expanded tests on the original L1 binary. LEDGER.tsv splits the measured total using estimated activity boundaries. Tool counts are hand-tallied outer calls, including [platform rules] setup. The subagent has no input, cached or output token telemetry. NA denotes unavailable values, not zero. The Lead can reconcile with harness telemetry. Local tests observed zero gate aborts at both checkpoints.
