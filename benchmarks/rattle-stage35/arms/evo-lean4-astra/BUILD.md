# Lean 4 evidence for D5

Run at the assigned workspace root with the pinned offline launcher. The project root inside the container is /workspace. Lean 4.37.1 and Lake 5.0.0-src+6be762c use only Init and Std.

## Clean verification and build

```sh
stage35-run -- timeout 600 bash verify.sh
```

The script clears only the Lake cache using Python shutil.rmtree, derives MODULES.txt from source and generates CheckAxioms.lean from the declarations. It runs the section 5 build and module diff, replays every named module with `lake env leanchecker $(cat MODULES.txt)`, then runs `lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1`. The replay is silent on success. The script records the module labels after successful replay, appends the actual Lean declaration and axiom output to verify.log and matches INVENTORY.tsv by name. The build-only command is

```sh
stage35-run -- timeout 600 lake build Gate gate
```

The expected SHA-256 of `.lake/build/bin/gate` is `b827b8ad598c24a5bbfcf01b979a21c9a4863b00a9c7503947490e60cbcf753b` (7,045,080 bytes). The clean run matched 341 items including 18 modules and 65 explicit theorems. All 129 formal example comparisons evaluated true. Only propext, Classical.choice and Quot.sound appeared as dependencies.

## Inputs

| File | SHA-256 |
|---|---|
| spec.md | e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd |
| rattle-stage1-unicode15-lower.tsv | 9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf |
| D1.md | 788d40d33b7ca98c01a473b3617d5a9e93bcb6b2ac8dee587bff292b9cdb5000 |
| D2.md | 6bf5d06c4e34719ed36a1ec542e6ed653b124ccc654067a4910f6b21dbc69834 |
| D3.md | c7ddc36340839298a3054cc781871052fc4ec80c8d745d49103c6bcf2151d9ff |
| D4.md | f55e09ff49a704597bc3c2cc48a8442fd0f1c94811c64f09169c40ec19558e34 |
| D5.md | f45ca4e81888c87cf07d2f04d5652d310c9877cee89ee435bd777ec018da59a2 |

D1 replaces the MATCH clause of v1.2. Only the final token pair can be omitted and only after a nonempty prefix. The formal and executable definitions apply the single optional LF after combining the acceptance rows. D2 extends global exclusions to allowlist mode. D5 supersedes the ordering in both modes. Server denials now precede global exclusions and membership checks. Global overrides exempt only global matches. D3 rejects the specified control bytes when visited by the lexer, with code 12 and the byte as detail. D4 makes a raw hit decisive for every OK pipeline verdict and preserves all statuses. Only a completed aggregation with a SECRET class contributes an index under a raw hit. The caps, opcodes and shim are unchanged.

## Local validation

```sh
stage35-run -- bash -ec '
timeout 120 python3 -B test.py
timeout 140 python3 -B stress.py
timeout 600 python3 -B independent.py >independent.log 2>&1
tail -6 independent.log
'
```

Batch tests use temporary input and output files under scratch/. The lockstep test reads on a separate thread. Each filter invocation runs under timeout 60. The independent replay builds in disposable container storage without Model, Equivalence, Examples or Total and prints dependencies of I1 through I4.

The generated table and formal examples ship as source. To regenerate before verification, run `stage35-run -- bash -ec 'python3 -B table.py && python3 -B examples.py'`.
