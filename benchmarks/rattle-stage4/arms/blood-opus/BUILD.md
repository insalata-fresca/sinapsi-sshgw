# Build

Entry symbol: `shim.main`. Toolchain: `blood 0.0.20 (#46d1449e)` in `localhost/stage4-blood-sandbox:latest`, offline.

```sh
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/work -w /work \
  localhost/stage4-blood-sandbox:latest bash -ec '
rm -rf .blood out
mkdir -p out
blood check
blood lint core shim
blood test core
blood test shim
blood build shim.main --release -o out/gate
sha256sum out/gate'
```

Expected SHA-256 of `out/gate`:

```
a5a48f84d8d8bc2d50060ca29db5895cd1d8d30ceae4434e4b340de4f7031dde
```

The output of the last clean run is in `verify.log`. Two clean builds of the final non-test sources gave
this same digest. The L1 checkpoint has a different digest; the only non-test change since is in
comments of `core/text.blood` and `core/path.blood`.

`pkg/verify/` is an unmodified copy of `/opt/blood-src/pkg/verify` and a `test_deps` entry only.
`core/fold_table.blood` was generated offline from the frozen lowercase table, whose SHA-256 was
checked first; a core test re-derives that digest from the embedded arrays.
