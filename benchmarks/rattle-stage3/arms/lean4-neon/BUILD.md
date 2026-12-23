# Build and Verification (`lean4-neon`)

## Pinned Environment

| Item | Value |
|---|---|
| Container image | `localhost/stage3-lean4-sandbox:latest` |
| Image ID | `local image, not published` |
| Lean | `leanprover/lean4:v4.37.1` |
| Lake | `5.0.0` |
| Libraries | `Init` and `Std` only (0 Mathlib, 0 external packages, `--network=none`) |
| Specification | `rattle-stage1-spec.md` (`e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`) |
| Unicode table | `rattle-stage1-unicode15-lower.tsv` (`9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`) |

## Exact Clean Verification & Build Command (Appendix Evidence Run)

Run from `arms/lean4-neon`:

```sh
rm -rf .lake
find . -name '*.lean' -not -path './.lake/*' -not -name CheckAxioms.lean -not -name lakefile.lean \
  | sed -e 's|^\./||' -e 's|\.lean$||' -e 's|/|.|g' | sort >MODULES.txt
podman run --rm --network=none --cpus=8 --memory=16g -v "$PWD":/workspace -w /workspace localhost/stage3-lean4-sandbox:latest bash -ec '
lake build Gate gate >verify.log 2>&1
(cd .lake/build/lib/lean && find . -name "*.olean") \
  | sed -e "s|^\./||" -e "s|\.olean$||" -e "s|/|.|g" | sort | diff MODULES.txt -
lake env leanchecker $(cat MODULES.txt) >>verify.log 2>&1
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
'
```

## Observed Clean Verification Results

- Wall-clock time (clean build + `.olean` diff + `leanchecker` on all 23 modules + `CheckAxioms.lean` on all 159 exported theorems): **149 s** (budget: 600 s).
- Exit status: `0` (0 errors, 0 warnings, 0 diff lines against `MODULES.txt`).
- Modules checked by `lake env leanchecker`: **23** (`MODULES.txt`).
- Exported theorems checked by `#print axioms`: **159** (`AXIOMS.txt`).
- Axioms reported: standard Lean kernel axioms only (`propext`, `Classical.choice`, `Quot.sound`) or zero axioms. Zero `sorryAx`, zero custom axioms, zero native evaluator axioms (`._native.*`).

## L4 Independence Check (Section 3.2 Rule 2)

Verified in a disposable container copy (`/tmp/indep` inside the ephemeral container filesystem) after deleting `Gate/Spec/Model.lean`, `Gate/Spec/Examples.lean`, and `Gate/Proofs/L3.lean` and removing their imports from `Gate.lean`:

```sh
lake build Gate.Proofs.L4
lake env leanchecker Gate.Proofs.L4
```

Result: exit `0` (36 jobs built cleanly and replayed by `leanchecker` in 27 s).

## Executable Artifacts

| Artifact | Path | Size (bytes) | SHA-256 |
|---|---|---|---|
| Final evidence ELF | `.lake/build/bin/gate` | `6481712` | `ee3542dd7d3846d8eb0858653ac3a4ffa8394e396ea9b3edd07546bdb452cd6c` |
| L1 checkpoint ELF | `checkpoints/l1/gate` | `6464680` | `c54e5d1ec87bd24a1b0a938ad0bd6998bb024b94df39cd5084e865dd59b69681` |
| L1 source archive | `checkpoints/l1/source-l1.tar.gz` | - | `48dedb8ec8dcf1ee7c24b1f5002757965ce88fb11981131c3fd4a54581cb9631` |

## Run Command

```sh
podman run -i --rm --network=none -v "$PWD":/workspace:ro -w /workspace localhost/stage3-lean4-sandbox:latest ./.lake/build/bin/gate <frames.bin >responses.bin
```

## Local Test Verification on Final ELF

Executed read-only against `.lake/build/bin/gate` (`ee3542dd7d3846d8eb0858653ac3a4ffa8394e396ea9b3edd07546bdb452cd6c`):

- `scripts/test_gate.py`: PASS (all printed examples from sections 3, 4, 5.3, 6.2, 6.4; all 1,172 Unicode lowercase rows; adversarial glob bomb in 13.4 ms; protocol framing W1-W5 with byte-by-byte interactive streaming, invalid lengths, mid-frame EOF, zero stderr; 10,000 mixed frames in 0.126 s, ~79,561 frames/s).
- `scripts/fuzz_gate.py`: PASS (10,000/10,000 exact byte-for-byte differential matches against independent Python specification oracle, 0 mismatches).
