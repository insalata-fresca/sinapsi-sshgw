# Build and Verification Instructions (`verus-neon`)

## Pinned Inputs and Toolchain

| Item | Value |
| --- | --- |
| Build | `verus-neon` (D5) |
| Prover | Verus `0.2026.12.20.7c69201` (bundled `vstd` in `/opt/verus`) |
| SMT Solver | Z3 `4.16.0` |
| Rust toolchain | `rustc 1.100.1` |
| Container image | `local image, not published` |
| `spec.md` SHA-256 | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| `unicode15-lower.tsv` SHA-256 | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |
| `D1.md` SHA-256 | `788d40d33b7ca98c01a473b3617d5a9e93bcb6b2ac8dee587bff292b9cdb5000` |
| `D2.md` SHA-256 | `6bf5d06c4e34719ed36a1ec542e6ed653b124ccc654067a4910f6b21dbc69834` |
| `D3.md` SHA-256 | `c7ddc36340839298a3054cc781871052fc4ec80c8d745d49103c6bcf2151d9ff` |
| `D4.md` SHA-256 | `f55e09ff49a704597bc3c2cc48a8442fd0f1c94811c64f09169c40ec19558e34` |
| `D5.md` SHA-256 | `f45ca4e81888c87cf07d2f04d5652d310c9877cee89ee435bd777ec018da59a2` |

## Exact Verify and Build Command (Evidence Run)

Run from the workspace root via `stage35-run`:

```sh
stage35-run -- bash -ec '
rm -rf out
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
```

Notes:
- Default Verus Z3 resource limit (`--rlimit` omitted, default 10) is used; no rlimit override or extra flags are needed.
- Both `core/lib.rs` and `shim/main.rs` carry `#![forbid(unsafe_code)]`.
- Zero `admit()`, `assume(...)`, `external_body`, `external`, outside-`verus!` functions, axioms, or termination opt-outs exist anywhere in `core/`.
- `shim/main.rs` is ordinary Rust with zero Verus attributes.

## Expected Binary and Verification Result

| Output | Value |
| --- | --- |
| Binary path | `out/gate` |
| Binary SHA-256 | `280582c0ac6ccf90a13089234c4a21786ed57ec84654d7aa0b989a50875e8089` |
| Binary size | `4530264` bytes |
| `verify.json` `verified` | `238` |
| `verify.json` `errors` | `0` |
| `verify.json` `is-verifying-entire-crate` | `true` |

## Running the Test Suites

```sh
stage35-run -- bash -ec '
rustc --edition=2021 -O tests/test_core.rs --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o /tmp/test_core
rustc --edition=2021 -O tests/test_binary.rs -o /tmp/test_binary
/tmp/test_core
/tmp/test_binary
'
```

## Reproducing the Section 7.2 Rule 2 L4 Independence Test

In a disposable copy, delete `core/spec_l3.rs`, `core/spec_examples.rs`, and the `spec_l3` module/ensures/invariant references in `core/lib.rs`, `core/path_policy.rs`, and `core/aggregate.rs`, then verify with `--no-cheating`:

```sh
stage35-run -- bash -ec '
rm -rf scratch/indep && mkdir -p scratch/indep
cp -r core scratch/indep/core
rm -f scratch/indep/core/spec_l3.rs scratch/indep/core/spec_examples.rs
perl -i -ne "print unless /spec_l3|spec_examples/" scratch/indep/core/lib.rs scratch/indep/core/path_policy.rs scratch/indep/core/aggregate.rs
perl -0777 -i -pe "s/^\s*==\s*crate::spec_l3::[^\n]*\n//mg" scratch/indep/core/aggregate.rs
verus --no-cheating --num-threads 8 --crate-type=lib --crate-name gate_core_l4_only scratch/indep/core/lib.rs
rm -rf scratch/indep
'
```

Observed result: `verification results:: 211 verified, 0 errors`, confirming `I1` to `I4` hold independently of `L3`.
