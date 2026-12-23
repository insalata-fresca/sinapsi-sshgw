# lean4-astra

Run from arms/lean4-astra. All builds, tests and proof checks use the pinned image and one offline slot. The bind point is /work as required by the arm dispatch. It is the project root for the appendix commands. No host temporary directory is mounted.

## Clean evidence

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-lean4-sandbox:latest timeout 600 bash verify.sh
```

This clears only the project Lake cache, derives MODULES.txt from source, generates CheckAxioms.lean, compiles the release with `lake build Gate gate`, diffs every compiled module, invokes `lake env leanchecker $(cat MODULES.txt)`, then `lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1`. All steps run inside one timeout. The build-only command follows.

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-lean4-sandbox:latest timeout 600 lake build Gate gate
```

The 29-second clean run matched all 251 items including 18 modules and 51 explicit theorem declarations. leanchecker is silent on success. The per-module replay labels in verify.log are emitted by verify.sh after the exact full invocation succeeds. Declaration lines are actual Lean #check and #print axioms output. The absence of unexpected dependencies was checked against AXIOMS.txt. Inventory counts cover source declarations, including example definitions and the shim, without synthesizing rows for Lean-generated internals.

## Local validation

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-lean4-sandbox:latest bash -ec '
sha256sum rattle-stage1-*
timeout 120 python3 -B test.py
timeout 140 python3 -B stress.py
timeout 600 python3 -B independent.py
python3 -B lines.py
'
```

The embedded table and formal examples ship as source. To regenerate in the same sandbox use `python3 -B table.py` and `python3 -B examples.py` before the clean run. The supplied specification digest is e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd. The supplied table digest is 9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf. Both were checked before use.

## Checkpoints

| Candidate | ELF | Bytes | SHA-256 |
|---|---|---:|---|
| L1 | L1/gate | 6681072 | 926c2b88c93e6bb5e8abc743c7df82330418b9b7ee788236bc01d63435b63646 |
| Final | .lake/build/bin/gate | 6890056 | 1508e5c1ea6a6320f75009304777bce20765c78fd2ca879248274be7469590b3 |

Final/gate is a byte-identical preservation copy. The original evidence ELF remains at .lake/build/bin/gate. L1/source.tar and Final/source.tar record separate source sets. Extract each only into an empty working directory. L1 was an incremental build with explicit replay of its nine source modules. Final is the clean evidence build. No private calls, scores, replay or grade are claimed. The Lead must identify the first passing snapshot by scoring. The earlier 00:48:50 UTC local candidate was withdrawn after the blank-scalar sweep found U+1680 missing. It is excluded from scoring. A list-based matcher also exceeded the response budget in development and was replaced by verified bitset propagation before the L1 submission.

## Accounting

LINES.tsv counts the active project once, including build and evidence scripts in Proof or harness and separate tests and generated data. LINEDETAIL.tsv partitions by source range. Wrapped counts include at least one unit per physical line and a separate net column. No timed human review took place. LEDGER.tsv uses UTC phase boundaries. Per-bucket model token telemetry and authoritative platform call accounting were unavailable to the isolated builder. The transcript is the source for those fields.
