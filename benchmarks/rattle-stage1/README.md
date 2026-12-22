# Rattle corridor, Stage 1 benchmark

One pure SSH policy filter, built twice by each of three model families from the same [frozen specification](../../docs/rattle-stage1-spec.md): once in Rust with tests and fuzzing, once in [Rattle](https://github.com/anthropics/rattle) with compiler-checked proofs. Results and limits are in [STAGE1_FINAL_REPORT.md](STAGE1_FINAL_REPORT.md).

The builds are benchmark artefacts. The gateway does not use them.

## Layout

| Path | Content |
|---|---|
| `arms/rust-{opus,astra,neon}/` | Rust crates, their tests and each builder's `ARM_REPORT.json` |
| `arms/rattle-{opus,astra,neon}/` | `stage1_gate/` Rattle sources and proofs, `verdict.axioms` and `ARM_REPORT.json` |
| `scores/` | JSON scorecards recorded during Stage 1 |
| [`../../cmd/gate-bench`](../../cmd/gate-bench) | Evaluation harness |
| [`../../docs/rattle-stage1-harness.md`](../../docs/rattle-stage1-harness.md) | Harness suites, flags and limits |

The builders were blind to each other and to the harness. Their code, comments and reports are published as written, apart from host paths in `ARM_REPORT.json`. Some reports mention logs or test scripts that are not published.

## Run the harness

Use Go 1.24.13. From the repository root:

```sh
go test -tags stage1oracle ./...
CGO_ENABLED=0 go build -tags stage1oracle -trimpath -o ./out/ ./cmd/gate-bench ./cmd/gate-bench-ref
./out/gate-bench --candidate ./out/gate-bench-ref   # reference against itself: 156,492 checks
```

Each build is scored with two runs, 206,493 checks in total:

```sh
./out/gate-bench --candidate /path/to/gate-filter --json score.json
./out/gate-bench --candidate /path/to/gate-filter --suites fuzz --fuzz-iters 50000 --fuzz-seed 20261222
```

The recorded scorecards used the corpus as it was before publication. The published corpus replaces deployment names with fictional examples, so the inputs differ from those of the recorded runs while the check counts are the same.

## Rust builds

The builds have no external crates. Stage 1 used `rustc 1.99.0-nightly (d453bdd8f 2026-08-14)` with stable features only; a stable toolchain was not checked.

Run Cargo from inside the crate directory, so that `rust-opus` picks up its `.cargo/config.toml` (static linking):

```sh
cd benchmarks/rattle-stage1/arms/rust-opus   # or rust-astra, rust-neon
export CARGO_TARGET_DIR=/tmp/rattle-stage1/rust-opus
cargo test --release
cargo build --release
```

Score `$CARGO_TARGET_DIR/release/gate-filter` with the commands above.

## Rattle builds

Bootstrap the toolchain at the pinned commit on x86-64 with AVX2, with Bazel 9.3.1 and Rust installed. The bootstrap took about four hours in Stage 1. Rattle is an unaudited research preview, so run it in a sandbox.

```sh
git clone https://github.com/anthropics/rattle.git
cd rattle
git checkout 3237c1496bb7
(cd antt && rustup target add x86_64-unknown-linux-musl)
cd rattle
./bootstrap.sh
```

Then copy one build's `stage1_gate/` into the inner `rattle/` directory. All three use the same package name, so use one at a time, in a fresh copy of the checkout or after moving the previous directory away.

```sh
cp -r /path/to/this/repository/benchmarks/rattle-stage1/arms/rattle-opus/stage1_gate ./stage1_gate
```

A successful build means the proofs were checked.

| Build | Command | Binary | SHA-256 prefix |
|---|---|---|---|
| `rattle-opus` | `bazel build //stage1_gate/filter:gate_filter //stage1_gate/filter:verdict_test` | `bazel-bin/stage1_gate/filter/gate_filter` | `977f85a78572` |
| `rattle-astra` | `bazel build //stage1_gate:gate` | `bazel-bin/stage1_gate/gate` | `a41919375bdc` |
| `rattle-neon` | `bazel build //stage1_gate/gate_filter:gate_filter` | `bazel-bin/stage1_gate/gate_filter/gate_filter` | `8ab6cdd85029` |

`rattle-opus/stage1_gate/README.md` mentions `tools/gen_table.py`. That generator is not published; the generated table and the proof that both copies are equal are.

Read [the audit findings](STAGE1_FINAL_REPORT.md#audit-findings-on-the-proofs) before relying on any of these proofs.
