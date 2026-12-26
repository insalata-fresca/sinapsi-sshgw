# Verus filter, D5

Run at the assigned workspace root. The frozen v1.2 text in `spec.md` is read with the replacement Match clause in `D1.md`, allowlist precedence in `D2.md`, the control-byte rule in `D3.md`, the final raw-hit rule in `D4.md` and server-denial priority in `D5.md`. The specification, Unicode table and step hashes were checked against the packet.

|Input|SHA-256|
|---|---|
|spec.md|e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd|
|unicode15-lower.tsv and rattle-stage1-unicode15-lower.tsv|9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf|
|D1.md|788d40d33b7ca98c01a473b3617d5a9e93bcb6b2ac8dee587bff292b9cdb5000|
|D2.md|6bf5d06c4e34719ed36a1ec542e6ed653b124ccc654067a4910f6b21dbc69834|
|D3.md|c7ddc36340839298a3054cc781871052fc4ec80c8d745d49103c6bcf2151d9ff|
|D4.md|f55e09ff49a704597bc3c2cc48a8442fd0f1c94811c64f09169c40ec19558e34|
|D5.md|f45ca4e81888c87cf07d2f04d5652d310c9877cee89ee435bd777ec018da59a2|

## Clean evidence build

The launcher pins the offline image and resources from BRIEF.md §5. Python removes only the generated output directory to comply with the shell restriction. The Verus and Rust commands use the prescribed arguments, default resource limit and default thread count.

```sh
python3 -c 'import shutil, pathlib; p=pathlib.Path("out"); p.exists() and shutil.rmtree(p)'
stage35-run -- bash -ec '
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
```

The expected SHA-256 of `out/gate` (4,520,528 bytes) is `8355800c4aaa7a96a382e07812a2b1835a283ea4c678c9ee2966a9cf7243f665`. The complete crate passed with 320 verified, zero errors and empty verifier stderr. Root `verify.log` contains the commands, stderr and successful exit codes. Root `verify.json` is identical to `out/verify.json`.

## Inventory and executable tests

```sh
cp out/verify.json verify.json
stage35-run -- bash -ec 'awk -f inventory.awk verify.json core/lib.rs >INVENTORY.tsv'
stage35-run -- bash -ec '
rustc --edition=2021 -O tests.rs -o out/tests
timeout 60 out/tests
'
```

The inventory maps all 97 executable, 208 proof and 15 recursive specification functions to the function breakdown and 114 other specification definitions to func-details. JSON line numbers refer to this run and may change on replay. The test driver sends one frame at a time with a separate writer thread and checks exact response bodies. It passed the updated §5.3 and §6.2 cases and remaining original cases, all 1,172 Unicode rows, stress and framing checks, and cumulative tests in `d1.inc`, `d2.inc`, `d3.inc`, `d4.inc` and `d5.inc`. During D3 an initial test assertion expected code 12 after a descriptor-only redirect and a pipe. The pipe rejects the empty stage first (code 5). The corrected test and its nonempty-stage companion passed on the same binary. No filter abort was observed.

## Independence replay

```sh
python3 strip.py
stage35-run -- timeout 600 verus --no-cheating --crate-type=lib --crate-name gate_core scratch/independent.rs
```

The editing script creates a disposable source copy without the eight L3 operation models, their equality clauses and loop facts, the D2 and D5 verdict characterizations, the D3 and D4 pipeline characterizations or the concrete example proofs. The gate security clause and I1 through I4 remain. This supplementary check passed with 130 verified and zero errors. The clean evidence build above uses the complete source.

## Interpretation

A final slash and two stars qualify only at a token boundary after at least one token. The prefix can consume zero units. The prefix row is an ordinary DP row, so the rule never applies recursively. Both eligible rows use the same end-column check. Exact safe comparisons still require the entire folded key. D2 applies global exclusions to canonical paths in both modes. D5 gives server denials priority after protection. Overrides affect global exclusions alone. The updated §5.3 and §6.2 cases and an extra D1 regression are documented in SPECMAP.md. All D1 table rows remain in force.

D3 rejects a forbidden byte only when the scan visits it. An immediate error at an earlier byte wins. UTF-8 validity and blankness still precede lexing for opcode 03. The superseded NUL example and new proofs are documented in SPECMAP.md.

D4 preserves all non-OK statuses. On an OK raw hit, only an aggregated SECRET_PATH retains its index. The class loop proves this is the first SECRET. Every other raw hit gets FFFF with its original cause and lexer code. The independent replay removes both s_original and s_pipeline. The executable tests cover every class triple on both flag values and the full range of first-SECRET positions.

D5 supersedes D2 rows 3 and 7 as recorded in SPECMAP.md. After refusals and protection, an explicit server match yields DENY_RULE in allowlist mode even on a membership miss, and DENY_DENYLIST in default mode even on a global override. The independent replay retains both I2 implications and both D4 I4 clauses.
