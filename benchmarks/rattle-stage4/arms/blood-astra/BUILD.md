# Offline build

The release entry is `shim.main`. The expected SHA-256 of the scored candidate at `out/gate` is `297ad18eb25dd3191330bdb72ced21a7275154cad3aba140109754b00929ab24`. The file is a native x86-64 Linux ELF. The executable itself uses stdin and stdout with binary framing.

## Inputs

Both packet hashes matched before implementation.

| File | SHA-256 |
| --- | --- |
| rattle-stage1-spec.md | e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd |
| rattle-stage1-unicode15-lower.tsv | 9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf |

The lowercase columns are already embedded in `core/lower.blood`. The workspace contains a byte-identical directory copy of `/opt/blood-src/pkg/verify`. No code generation or package download is needed.

## Reproduction

Use a fresh work directory for an independent rebuild to preserve the scored artifact. Populate it with the contents of the desired checkpoint's `src/` and a verbatim copy of `pkg/verify` at the same relative location. The delivered workspace already contains those inputs for Final. Run one container at a time. Here WORK denotes the absolute path of the work directory and PACKET that of the read-only input packet.

```sh
timeout 600 podman run --rm --network=none --cpus=8 --memory=16g \
  -v "$WORK:/work" -v "$PACKET:/packet:ro" -w /work \
  localhost/stage4-blood-sandbox:latest bash -ec '
python3 -c "import os,shutil
for d in [\".blood\",\"out\"]:
 if os.path.isdir(d): shutil.rmtree(d)
os.mkdir(\"out\")"
blood check
blood lint core shim
blood test core
blood test shim
blood build shim.main --release -o out/gate
blood test --list core
blood test --list shim
diff -qr pkg/verify /opt/blood-src/pkg/verify
sha256sum out/gate
'
```

The clean run in `verify.log` includes merged command output and exit codes. Its first five commands after cleanup are the evidence sequence. The subsequent inventory checks found every test. Blood reported 0.0.20 (#46d1449e, store vintage #c0ae8ad1). The image supplies its standard store. No compiler caches are part of either source snapshot.

## Checkpoints

Each `gate` is a byte copy of the release binary. For the source digest, hash the UTF-8 concatenation of one line per regular file in ascending relative path order, each containing the lowercase file SHA-256, two spaces, path relative to `src/` and LF. The digest covers the workspace manifest, core and shim including tests. The unchanged verify dependency is checked separately. Neither the evidence log nor documentation is compiled.
