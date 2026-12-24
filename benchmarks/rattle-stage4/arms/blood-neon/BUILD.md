# Build Instructions: Stage 4 Blood `v0.0.20`

## Toolchain & Container

- **Container image:** `localhost/stage4-blood-sandbox:latest` (local image, not published)
- **Language & compiler:** `blood 0.0.20 (#46d1449e, store vintage #c0ae8ad1)` (`BLOOD_STD_STORE=/opt/blood/std-store`)
- **C compiler / linker:** `clang 19.1.7`, `lld 19.1.7`, `GNU ld 2.44`
- **Network:** `--network=none` (strictly offline)
- **Resource envelope:** `--cpus=8 --memory=16g`

## Pinned Inputs Verified

- `rattle-stage1-spec.md`: `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`
- `rattle-stage1-unicode15-lower.tsv`: `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` (embedded offline as static `[u16; 1172]` tables in `core/unicode_table.blood`)
- `pkg/verify/`: unmodified byte-for-byte copy of `/opt/blood-src/pkg/verify` (declared solely in `test_deps`)

## Workspace Layout

- `workspace.blood`: `Workspace { members: ["pkg/verify", "core", "shim"] }`
- `core/package.blood`: pure library (`caps: []`, `deps: []`, `test_deps: [Dep { name: "verify" }]`, zero `needs { ... }` in non-test code)
- `shim/package.blood`: minimal framing binary (`entry: "shim.main"`, `caps: [.Stdio]`, `deps: [Dep { name: "core", caps: [] }]`, `test_deps: [Dep { name: "verify" }]`)

## Entry Symbol & Output Binary

- **Entry symbol:** `shim.main`
- **Output binary:** `out/gate`
- **Expected `out/gate` SHA-256:** `1e3a04e607a1b5947726d431444abc8fa2ee5274d6fb5e5539df548a81d61fa2`

## Clean Offline Verification & Build Commands

Run from `/work` inside the pinned container:

```sh
podman run --rm --network=none --cpus=8 --memory=16g \
  -v "$PWD":/work \
  -w /work localhost/stage4-blood-sandbox:latest bash -ec '
set -euo pipefail
rm -rf .blood out
mkdir -p out
blood check
blood lint core shim
blood test core
blood test shim
blood build shim.main --release -o out/gate
sha256sum out/gate
'
```

All five commands exit `0` (`ok: check`, `ok: 0 lint findings`, `core` 22/22 passed, `shim` 6/6 passed, `ok: built shim.main -> out/gate`). Complete output is recorded in `verify.log`.
