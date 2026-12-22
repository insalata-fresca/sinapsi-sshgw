# Rattle corridor, Stage 1.5 follow-ups

Two follow-ups to the [Stage 1 benchmark](../rattle-stage1/README.md), run on the same six builds of one [frozen specification](../../docs/rattle-stage1-spec.md):

* **Equivalent mutation testing.** The same 12 bugs were planted in every build, to compare what Rust tests and [Rattle](https://github.com/anthropics/rattle) proofs detect.
* **Policy evolution.** Five synthetic hidden benchmark rule changes, D1 to D5, were released to each build one at a time, to measure what each change costs.

Results and limits are in [STAGE15_FINAL_REPORT.md](STAGE15_FINAL_REPORT.md).

Everything here is a benchmark artefact. The gateway does not run any of it, and D1 to D5 are not changes to the gateway.

## Layout

| Path | Content |
|---|---|
| [`mutations/CATALOG.md`](mutations/CATALOG.md) | The 12 mutants, their sites and design rules |
| `mutations/patches/<arm>/M01.patch` to `M12.patch` | 72 patches against the Stage 1 builds |
| `mutations/witnesses.py` | One input per mutant that separates it from the specified behaviour |
| [`evolution/OVERVIEW.md`](evolution/OVERVIEW.md) | How the five rule changes combine and what the oracle checks |
| `evolution/deltas/D1.md` to `D5.md` | The rule changes, with minor presentation edits from the builder inputs (spelling, punctuation, and trimmed non-normative examples and cross-references) |
| `evolution/oracle.py` | Reference implementation and scorer for D0 (the frozen specification) to D5 |
| `arms/evo-rust-{opus,astra,neon}/` | Rust crates after D5 |
| `arms/evo-rattle-{opus,astra,neon}/stage1_gate/` | Rattle sources and proofs after D5 |
| `arms/evo-*/deltas/D1.patch` to `D5.patch` | The source change made for each rule change |
| [`scores/MUTATION_REPORT.md`](scores/MUTATION_REPORT.md), `scores/mutation-results.json` | Results of the 72 mutation cells |
| `scores/evo-ledger.jsonl` | The 30 evolution cells: time, churn, oracle result and binary SHA-256 |

Compiled binaries and raw logs are not published. The `mut-logs/` names in `mutation-results.json` refer to those logs. Builder sources are published as written.

## Requirements

The Python scripts need Python 3.11 or later and only the standard library. The toolchains are those of [Stage 1](../rattle-stage1/README.md): `rustc 1.99.0-nightly (d453bdd8f 2026-08-14)`, and Rattle at commit `3237c1496bb7`. The Rust crates have no external dependencies and build offline.

All commands below start in `benchmarks/rattle-stage1-followups` and work on copies in `/tmp/rattle-stage15`:

```sh
cd benchmarks/rattle-stage1-followups
export PKG="$PWD" WORK=/tmp/rattle-stage15
mkdir -p "$WORK"
```

## Reproduce the mutation tests

### Rust

Copy a Stage 1 crate, apply one patch, run the tests, then confirm that the bug is in the binary:

```sh
arm=rust-opus mutant=M05     # rust-opus, rust-astra or rust-neon; M01 to M12
cp -r "$PKG/../rattle-stage1/arms/$arm" "$WORK/$arm-$mutant"
cd "$WORK/$arm-$mutant"
patch -p1 < "$PKG/mutations/patches/$arm/$mutant.patch"
CARGO_TARGET_DIR="$PWD/target" cargo test --release --offline --no-fail-fast   # must fail: the mutant is caught
CARGO_TARGET_DIR="$PWD/target" cargo build --release --offline
python3 "$PKG/mutations/witnesses.py" target/release/gate-filter --mutant "$mutant"
```

The last command prints `12/12` when the mutant shows its own bug and no other. Without a patch, run `witnesses.py` without `--mutant`.

### Rattle

Prepare a Rattle checkout as in the [Stage 1 instructions](../rattle-stage1/README.md#rattle-builds), copy the arm's Stage 1 `stage1_gate/` into the inner `rattle/` directory, and check that it builds. Then, from that directory:

```sh
patch -d stage1_gate -p1 < "$PKG/mutations/patches/rattle-opus/M05.patch"
bazel test //stage1_gate/...     # must fail: the archived proof refuses the mutant
```

`rattle-astra` and `rattle-neon` have no test targets in Stage 1, so for them an unpatched run exits 4 after `Build completed successfully`. A refused mutant fails during the build.

A refused build shows only that the archived proof no longer fits the source. Whether the contract forbids the bug is a separate question, answered per cell in `scores/mutation-results.json`.

## Reproduce the policy evolution

### Build and score a D5 crate

```sh
arm=evo-rust-opus            # evo-rust-opus, evo-rust-astra or evo-rust-neon
cp -r "$PKG/arms/$arm" "$WORK/$arm"
cd "$WORK/$arm"
CARGO_TARGET_DIR="$PWD/target" cargo test --release --offline
CARGO_TARGET_DIR="$PWD/target" cargo build --release --offline
python3 "$PKG/evolution/oracle.py" --delta 5 --score target/release/gate-filter
```

A clean score ends with `mismatches=0` and exits 0.

### Replay D1 to D5

The patches apply in order to the Stage 1 build of the same arm. After `D5.patch` the sources equal those in `arms/`.

```sh
arm=rust-opus                # rust-opus, rust-astra or rust-neon
cp -r "$PKG/../rattle-stage1/arms/$arm" "$WORK/replay-$arm"
cd "$WORK/replay-$arm"
for k in 1 2 3 4 5; do
    patch -p1 < "$PKG/arms/evo-$arm/deltas/D$k.patch"
    CARGO_TARGET_DIR="$PWD/target" cargo build --release --offline
    python3 "$PKG/evolution/oracle.py" --delta "$k" --score target/release/gate-filter
done
```

For Rattle, apply `arms/evo-rattle-<name>/deltas/D<k>.patch` inside `stage1_gate/` with `patch -p1`, or copy the finished D5 `stage1_gate/` into the checkout. Then build and score the binary:

| Build | Command | Binary | D5 SHA-256 prefix |
|---|---|---|---|
| `evo-rattle-opus` | `bazel build //stage1_gate/filter:gate_filter //stage1_gate/filter:verdict_test` | `bazel-bin/stage1_gate/filter/gate_filter` | `526b1eb3f664` |
| `evo-rattle-astra` | `bazel build //stage1_gate:gate //stage1_gate:verdict_test` | `bazel-bin/stage1_gate/gate` | `6fdf793ca920` |
| `evo-rattle-neon` | `bazel build //stage1_gate/gate_filter:gate_filter` | `bazel-bin/stage1_gate/gate_filter/gate_filter` | `b2e07c65d8ce` |

### Check the oracle

Without `--score` the oracle is itself a filter that answers framed requests. Scoring it against itself checks its framing, flushing and determinism, not its reading of the rules:

```sh
for k in 0 1 2 3 4 5; do
    printf '#!/bin/sh\nexec python3 "%s/evolution/oracle.py" --delta %s\n' "$PKG" "$k" > "$WORK/oracle-d$k"
    chmod +x "$WORK/oracle-d$k"
    python3 "$PKG/evolution/oracle.py" --delta "$k" --score "$WORK/oracle-d$k"
done
```

For an independent check of D0, score any Stage 1 build with `--delta 0`.
