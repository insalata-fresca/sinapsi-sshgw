# Build `verus-opus`

| Item | Value |
|---|---|
| Image | `localhost/stage3-verus-sandbox:latest`, ID `local image, not published` |
| Expected `out/gate` SHA-256 | `6a50de8418afd51a29f4ab16b83fcd3907e2c8838dc3ec98ab8c5140ae94a909` |
| Size | 4539240 bytes |
| Verification | 282 verified, 0 errors, `is-verifying-entire-crate: true`, about 12 s |
| Optional arguments | none: default `--rlimit` and `--num-threads` |
| L1 checkpoint | `checkpoints/L1/gate`, the same binary (SHA-256 `6a50de8418afd51a29f4ab16b83fcd3907e2c8838dc3ec98ab8c5140ae94a909`), 2026-12-22T18:43:03Z; not yet scored |

## Verify and build (one command)

From this directory:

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

`./build.sh` runs exactly this. Repeated builds gave the same SHA-256.

## Other scripts

| Script | Purpose | Last result |
|---|---|---|
| `evidence.sh` | `build.sh`, then `verify.log`, `verify.json`, `INVENTORY.tsv`, `LINES.tsv` | exit 0; every function found by name and verified |
| `test.sh` | compiles and runs `tests/spec_tests.rs` on `out/gate` | 591,776 checks, 0 failed: 165 examples, caps and framing; 191,611 LOWER; 400,000 random against a naive oracle |
| `independence.sh` | independence test of L4 in a disposable copy | 165 verified, 0 errors |
| `mutate.sh` | 16 wrong versions of the core, each must fail verification | 16 rejected |

`core/lower_table.rs` and `core/examples.rs` are generated (`perl tools/gen_lower.pl < rattle-stage1-unicode15-lower.tsv`, `perl tools/gen_examples.pl`) and are part of the source tree.
Slowest frame found in the tests: about 0.5 s (238 globs of 256 bytes against a 4,096-byte path).

## Readings taken where a rule was open

1. The frame body cannot be empty (section 7.1). The core answers MALFORMED if it is; the shim never passes one.
2. I/O errors in the shim (unreadable stdin, unwritable stdout) end with exit code 2 and no message.
3. The three modelling conventions listed at the end of SPECMAP.md.
4. `LINES.tsv` comes from `tools/lines.pl`, a self-count. Contracts of `pub` functions count as Specification although only `handle` is called from outside, so the Specification figure is high rather than low. `tools/` and the scripts count as Tests.

## Repair after scoring call 1

Scoring call 1 on `c82e3d88...` gave 462 mismatches in 206,493 checks. Rereading the specification clause by clause found one error: section 5.2 step 3 writes "a byte in { * ? [ ] }", where the outer braces are set notation, as in `{ < ( ) { } ... }` and `{ SP TAB | }` of section 6.1. The formal definition `wildcard` (core/defs.rs:203), the executable `wildcard_x` (core/path.rs:36) and the test oracle had all read `{` and `}` as members.

The proofs of the first build were green with this error, because the formal definition itself was wrong: no printed example has a brace in a path. The definition, the executable and the oracle now use `* ? [ ]`; tests for braces and four evaluated examples (`example_70` to `example_73`) were added. Whether this explains all 462 mismatches is for scoring call 2 to show. The first build is kept in `checkpoints/superseded-1/`.
