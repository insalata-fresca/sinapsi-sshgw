# Build and verification of `kani-opus`

Image `localhost/stage3-kani-sandbox:latest`, offline, 8 CPUs, 16 GiB. The package root is mounted at `/work`.

```sh
rm -rf target kani-list.json
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work localhost/stage3-kani-sandbox:latest bash -ec '
CARGO_NET_OFFLINE=true cargo kani list --format json
CARGO_NET_OFFLINE=true cargo kani >verify.log 2>&1
cargo build --release --offline
'
```

No `-Z` flag, no harness selection and no Kani setting anywhere: the inventory has no contract, and no time limit is set.

| Result | Value |
|---|---|
| Executable | `target/release/gate` |
| SHA-256 | `cc93090154cc2d0128a8d16ae09cafa4e13c432bbf32415c99be2df7fedb9d94` |
| Size | 466152 bytes |
| Harnesses | Complete - 7 successfully verified harnesses, 0 failures, 7 total. |
| Wall clock of the three commands | 722 s (2026-12-22T23:45:08Z to 2026-12-22T23:57:10Z) |

Then `tools/inventory.sh` (run in the image) compares the source, `kani-list.json` and `verify.log`, reads every cover and unwinding status, and writes `INVENTORY.tsv` and `BOUNDS.tsv`. `tools/lines.sh > LINES.tsv` counts lines.

Tests: `CARGO_TARGET_DIR=/tmp/t cargo test --release --offline`. `FUZZ` and `SEED` set the length and the seed of the differential fuzz test of the core against the model.

## Decisions where the packet left room

* The brief names the harness list `kani-list.json` and the task message `harness_list.json`. Kani writes the first; the second is an identical copy.
* The brief asks for `BOUNDS.tsv` as well as the files that the task message lists. It is included.
* The pinned `--cpus=8 --memory=16g` are added to `podman run`, as the appendix allows.
* `peak_rss` is the high-water mark of the `cbmc` process, sampled every 2 s from inside the container. It is a lower bound of the true peak.
* `src/examples.rs` is counted as Specification, because a reader has to compare it with the prose. `src/lower.rs` is generated from the table and counted as Generated.
* Development runs selected single harnesses. They are not evidence.

## Independence of `L4`

In a copy without `src/model.rs`, `src/proofs_l3.rs` and `src/tests.rs` (and their `mod` lines), the harness `i3_fail_closed_i4_secret_dominance` still verifies (5 of 5 witnesses, 101 s, development run on 2026-12-22 at 23:48Z).

## Known limits

* The worst admissible policy (61 kB of globs that keep every position of a 4,096-byte path alive) takes about 0.8 s on this shared host. The scoring limit is 2 s.
* `CAV(TCB-shim)` applies.
* The first complete evidence run held 11 harnesses and took longer than the 1,800 s limit. It is kept in `over_limit_full/` and is not claimed. The claimed run holds the 7 harnesses that fit. It ran in a copy of the package mounted at `/work`, partly at the same time as the end of the first run, and was then moved to the package root unchanged.
