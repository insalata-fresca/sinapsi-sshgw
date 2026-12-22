# Rattle corridor, Stage 2

Two offline evaluations of the builds from [Stage 1](../rattle-stage1/README.md) and [Stage 1.5](../rattle-stage1-followups/README.md), which implement one [frozen SSH policy specification](../../docs/rattle-stage1-spec.md) in Rust and in [Rattle](https://github.com/anthropics/rattle):

* **Track A, shadow replay.** Recorded SSH traffic was replayed through all twelve builds, to compare them with the Go reference and to see what the rule changes D1 to D5 do to real commands.
* **Track B, Maraca.** [`apenugon/maraca`](https://github.com/apenugon/maraca) v0.1.3 at commit `8a98421a` was run on the three Rattle arms, to see whether its built-in checks detect a weak contract.

D0 means the Stage 1 builds. D5 means the Stage 1.5 builds, after all five rule changes. Results and limits are in [STAGE2_FINAL_REPORT.md](STAGE2_FINAL_REPORT.md).

Everything here is a benchmark artefact. The gateway does not run any of it.

**The recorded traffic is private and not published.** This package holds only sanitised aggregate metrics, the reports, the replay runner, synthetic reproducers, and the Maraca manifests and metrics. The Track A totals can therefore not be recomputed from it.

## Layout

| Path | Content |
|---|---|
| [`track-a/SHADOW_REPLAY_REPORT.md`](track-a/SHADOW_REPLAY_REPORT.md) | Method and results of the replay |
| `track-a/replay-metrics.json` | Aggregate counts and latencies |
| `track-a/replay-run/` | Replay and latency runner, Go standard library only |
| `track-a/synthetic-reproducers.py` | Five invented commands with their D0 and D5 verdicts |
| [`track-b/MARACA_EVAL_REPORT.md`](track-b/MARACA_EVAL_REPORT.md) | Method and results of the Maraca evaluation |
| `track-b/maraca-metrics.json` | Every measured invocation with its output, exit status and timing |
| `track-b/manifests/` | The 14 `maraca.toml` files that were added to the arms |

The runner is the one used for the replay, with argument and error checks added. In `maraca-metrics.json`, container paths are replaced by `<workdir>/...` and the identifier of the local container image is removed. Everything else is as recorded.

## Requirements

Python 3.11 or later, Go 1.24.13 and the toolchains of [Stage 1](../rattle-stage1/README.md): `rustc 1.99.0-nightly (d453bdd8f 2026-08-14)`, and for Track B a bootstrapped Rattle at commit `3237c1496bb7`.

All commands below start in `benchmarks/rattle-stage2` and work in `/tmp/rattle-stage2`:

```sh
cd benchmarks/rattle-stage2
export PKG="$PWD" WORK=/tmp/rattle-stage2
mkdir -p "$WORK"
```

## Reproduce Track A

### Build one D0 and one D5 filter

```sh
arm=rust-astra               # rust-opus, rust-astra or rust-neon
cp -r "$PKG/../rattle-stage1/arms/$arm" "$WORK/$arm"
cp -r "$PKG/../rattle-stage1-followups/arms/evo-$arm" "$WORK/evo-$arm"
(cd "$WORK/$arm" && CARGO_TARGET_DIR="$PWD/target" cargo build --release --offline)
(cd "$WORK/evo-$arm" && CARGO_TARGET_DIR="$PWD/target" cargo build --release --offline)
D0="$WORK/$arm/target/release/gate-filter"
D5="$WORK/evo-$arm/target/release/gate-filter"
```

Rattle binaries work the same way. Build them as described for [Stage 1](../rattle-stage1/README.md#rattle-builds) and [Stage 1.5](../rattle-stage1-followups/README.md#replay-d1-to-d5).

### Run the synthetic reproducers

```sh
python3 "$PKG/track-a/synthetic-reproducers.py" "$D0"
python3 "$PKG/track-a/synthetic-reproducers.py" "$D5" --rules D5
```

Each run ends with `5/5` and exits 0. Reproducers 1 to 3 are refused under both rule sets. Reproducers 4 and 5 are the D4 false positives: harmless reads with `?` in a URL query and `[` in a search pattern, which change from `ALLOW` to `DENY / SECRET_PATH`. Running the D5 build without `--rules D5` shows the difference as two failures.

### Run the replay runner

The runner takes a file of request frames in the framing of section 7 of the specification. The reproducers can write one:

```sh
(cd "$PKG" && go build -o "$WORK/replay-run" ./track-a/replay-run)
python3 "$PKG/track-a/synthetic-reproducers.py" --write-frames "$WORK/frames.bin"
"$WORK/replay-run" verify "$D0" "$WORK/frames.bin" "$WORK/d0"
"$WORK/replay-run" verify "$D5" "$WORK/frames.bin" "$WORK/d5"
cmp "$WORK/d0.resp" "$WORK/d5.resp"          # differs: D4 changes reproducers 4 and 5
"$WORK/replay-run" bench "$D0" "$WORK/frames.bin" "$WORK/d0-bench" 1000
```

`verify` stores every response in `d0.resp` and a summary in `d0.json`. It restarts the filter after a failure, records it and exits 1. Two builds agree when their `.resp` files are equal. `bench` stores latency percentiles in microseconds and streaming throughput. Five synthetic frames do not reproduce the published latencies, which come from 20,559 real frames.

To compare a build with the Go reference, build `gate-bench-ref` as described for [Stage 1](../rattle-stage1/README.md#run-the-harness) and pass it to `verify`. It implements D0 only.

## Reproduce Track B

Maraca and Rattle are third-party research software. Run them in a sandbox, without network after the downloads. The complete evaluation took about 80 minutes of summed command time and needs the bootstrapped toolchain, which took about four hours to build in Stage 1.

### Build Maraca

```sh
git clone https://github.com/apenugon/maraca.git "$WORK/maraca"
cd "$WORK/maraca"
git checkout 8a98421a6e18f0b3a24fbfed9b8015ab0cfb5693
cargo fetch --locked
cargo build --release --frozen
export PATH="$PWD/target/release:$PATH" MARACA_NO_UPDATE_CHECK=1
```

### Prepare the toolchain

`MARACA_RATTLE_DIR` names the inner `rattle/` directory of the bootstrapped checkout. Maraca also expects a tar in `build/checked`, which a local bootstrap does not create. It holds the checked logic and the standard library contracts and theorems from the Bazel output tree. After one Rattle arm has been built with Bazel, so that `bazel-bin` is filled:

```sh
export MARACA_RATTLE_DIR=/path/to/rattle/rattle
cd "$MARACA_RATTLE_DIR"
mkdir -p build/checked
tar -C bazel-bin --mode=u+w -cf build/checked/local.tar bazel/checked_logic bazel/checked_linux_logic library
```

The exact `tar` command of the evaluation was not recorded. This one follows the description in the report and was not run again for this package.

### Add the manifests

The directories in `track-b/manifests/` match those of each `stage1_gate/`, and the same manifests serve D0 and D5:

```sh
mkdir -p "$WORK/arms/D0" "$WORK/arms/D5"
for name in opus astra neon; do
    cp -r "$PKG/../rattle-stage1/arms/rattle-$name/stage1_gate" "$WORK/arms/D0/$name"
    cp -r "$PKG/../rattle-stage1-followups/arms/evo-rattle-$name/stage1_gate" "$WORK/arms/D5/$name"
    cp -r "$PKG/track-b/manifests/$name/." "$WORK/arms/D0/$name/"
    cp -r "$PKG/track-b/manifests/$name/." "$WORK/arms/D5/$name/"
done
```

### Run the checks

Run Maraca inside one crate, for example the Neon wrapper. For Astra the crate is `arms/D0/astra` itself.

```sh
cd "$WORK/arms/D0/neon/gate_filter"
maraca audit --json                                  # default policy
maraca audit --json --level strict
maraca audit --json --level full_spec                # exits 1 here: six dependency findings
maraca shake --mutate --json --brief                 # exits 0 with 0 mutants
maraca shake --recheck-core --json --brief           # exits 1 at input validation
maraca diff --old-dir "$WORK/arms/D0/neon/lexer" --new-dir "$WORK/arms/D5/neon/lexer" --fail-on-weakening --json
```

The `argv` and `crate` fields in `maraca-metrics.json` give every invocation. Compare exit status, grades and counts; timings depend on the host.

The M12 mutant is [`rattle-neon/M12.patch`](../rattle-stage1-followups/mutations/patches/rattle-neon/M12.patch) from Stage 1.5. The proof repair that makes it verify is described in the [report](track-b/MARACA_EVAL_REPORT.md#the-decisive-test) but not published as a patch.

Couplet, the separate checker that `shake` runs when it is installed, was not part of this evaluation. Installing it changes what `shake` does.
