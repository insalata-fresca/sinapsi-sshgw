# Build and Verification Instructions (`verus-neon`)

## Pinned Inputs and Toolchain

| Item | Value |
| --- | --- |
| Build | `verus-neon` |
| Prover | Verus `0.2026.12.20.7c69201` (bundled `vstd` in `/opt/verus`) |
| SMT Solver | Z3 `4.16.0` |
| Rust toolchain | `rustc 1.100.1` |
| Container image | `localhost/stage3-verus-sandbox:latest` (`local image, not published`) |
| `rattle-stage1-spec.md` SHA-256 | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| `rattle-stage1-unicode15-lower.tsv` SHA-256 | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |

## Exact Verify and Build Command (Evidence Run)

Run from the workspace root `arms/verus-neon` with `out/` deleted first:

```sh
rm -rf out
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -ec '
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
| Binary SHA-256 | `b946de38cdb614d32f91fc8b52f48a6f1394240115b7aae99e39367bbc416c34` |
| Binary size | `4528720` bytes |
| `verify.json` `verified` | `221` |
| `verify.json` `errors` | `0` |
| `verify.json` `is-verifying-entire-crate` | `true` |
| `checkpoints/L1/gate` SHA-256 | `1a6ebf17f802cfd9cb3314d4dbb1bd8352f4e1a55c5dbfdd1ccfde42c5334cdf` |

## Running the Test Suites

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -ec '
rustc --edition=2021 -O tests/test_core.rs --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o /tmp/test_core
rustc --edition=2021 -O tests/test_binary.rs -o /tmp/test_binary
/tmp/test_core
/tmp/test_binary
'
```

## Reproducing the Section 3.2 Rule 2 L4 Independence Test

In a disposable copy, delete `core/spec_l3.rs`, `core/spec_examples.rs`, and the `spec_l3` module/ensures/invariant references in `core/lib.rs`, `core/path_policy.rs`, and `core/aggregate.rs`, then verify with `--no-cheating`:

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-verus-sandbox:latest bash -ec '
rm -rf scratch_indep && mkdir -p scratch_indep
cp -r core scratch_indep/core
rm -f scratch_indep/core/spec_l3.rs scratch_indep/core/spec_examples.rs
perl -i -ne "print unless /spec_l3|spec_examples/" scratch_indep/core/lib.rs scratch_indep/core/path_policy.rs scratch_indep/core/aggregate.rs
perl -0777 -i -pe "s/^\s*==\s*crate::spec_l3::[^\n]*\n//mg" scratch_indep/core/aggregate.rs
verus --no-cheating --num-threads 8 --crate-type=lib --crate-name gate_core_l4_only scratch_indep/core/lib.rs
rm -rf scratch_indep
'
```

Observed result: `verification results:: 204 verified, 0 errors`, confirming `I1` to `I4` hold independently of `L3`.
