# Build and Verification Instructions (`BUILD.md`)

## 1. Frozen Inputs & Environment

- **Specification:** `rattle-stage1-spec.md` (v1.2, 564 lines), SHA-256 `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`
- **Unicode 15 Lowercase Table:** `rattle-stage1-unicode15-lower.tsv` (1,172 rows), SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`
- **Container Image:** `localhost/stage3-kani-sandbox:latest` (`local image, not published`)
- **Pinned Toolchain:**
  - `kani`: `0.68.0`
  - `cbmc`: `6.11.0`
  - SAT solver: `CaDiCaL` (default)
  - `rustc` / `cargo`: `1.100.0-nightly` (`nightly-2026-08-21`)
- **External Dependencies:** None (`[dependencies]` in `Cargo.toml` is empty; `#![forbid(unsafe_code)]` in both `src/lib.rs` and `src/main.rs`).
- **Unstable `-Z` flags used in evidence run:** None.
- **Hidden Kani settings (`[package.metadata.kani]`, `.cargo/config.toml`, env flags):** None (`Gate K15`).

## 2. Exact Clean Evidence Commands

Run from `arms/kani-neon` after deleting `target/` and `kani-list.json`:

```sh
rm -rf target kani-list.json
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-kani-sandbox:latest bash -ec '
CARGO_NET_OFFLINE=true cargo kani list --format json
CARGO_NET_OFFLINE=true cargo kani >verify.log 2>&1
cargo build --release --offline
'
```

## 3. Running Unit & Wrapper Spec Tests (Offline)

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-kani-sandbox:latest bash -ec '
timeout 120 cargo test --offline
'
```

## 4. Running the Executable

```sh
podman run -i --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work:ro localhost/stage3-kani-sandbox:latest ./target/release/gate <frames.bin >responses.bin
```

## 5. Expected Release Binary & Checkpoints

| Checkpoint | Path | Timestamp (UTC) | Size (bytes) | SHA-256 |
|---|---|---|---|---|
| `L1` | `checkpoints/L1/gate` | `2026-12-22T21:18:22Z` | `478120` | `fc8ea75dad606358ab79d482dc60dd0aadc74da9db622b114dfd175c80763d3d` |
| `Final` | `target/release/gate` | `2026-12-23T00:12:36Z` | `479960` | `22c9e58d0c95a1a28474668b1f51ab9a580d49aa0a3a99deacf960e99f8d511b` |

## 6. Protocol Reading Notes

- Kani 0.68.0 does not accept `--offline`; offline mode is enforced with `CARGO_NET_OFFLINE=true` and `--network=none`.
- Every harness declares an explicit `#[kani::unwind(k)]` in source; no `--no-unwinding-checks`, `--harness`, `--unwind`, or `--cbmc-args` flags are used (`K4`, `K5`, `K14`).
- `harness_list.json` is provided as an exact copy of `kani-list.json` produced by `CARGO_NET_OFFLINE=true cargo kani list --format json`.
