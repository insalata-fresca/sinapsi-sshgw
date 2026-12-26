# Build and Verification (`lean4-neon`, Step `D5`)

## Pinned Environment

| Item | Value |
|---|---|
| Image ID | `local image, not published` |
| Lean | `leanprover/lean4:v4.37.1` |
| Lake | `5.0.0-src+6be762c` |
| Libraries | `Init` and `Std` only (0 Mathlib, 0 external packages, no network) |
| Specification | `spec.md` (`e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`) |
| Step files | `D1.md` (`788d40d33b7ca98c01a473b3617d5a9e93bcb6b2ac8dee587bff292b9cdb5000`), `D2.md` (`6bf5d06c4e34719ed36a1ec542e6ed653b124ccc654067a4910f6b21dbc69834`), `D3.md` (`c7ddc36340839298a3054cc781871052fc4ec80c8d745d49103c6bcf2151d9ff`), `D4.md` (`f55e09ff49a704597bc3c2cc48a8442fd0f1c94811c64f09169c40ec19558e34`), `D5.md` (`f45ca4e81888c87cf07d2f04d5652d310c9877cee89ee435bd777ec018da59a2`) |
| Unicode table | `rattle-stage1-unicode15-lower.tsv` (`9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`) |

## Exact Clean Verification & Build Command (BRIEF.md Section 5)

Run from the workspace root via `stage35-run`:

```sh
stage35-run -- bash -ec '
rm -rf .lake
find . -name "*.lean" -not -path "./.lake/*" -not -name CheckAxioms.lean -not -name lakefile.lean \
  | sed -e "s|^\./||" -e "s|\.lean$||" -e "s|/|.|g" | sort >MODULES.txt
lake build Gate gate >verify.log 2>&1
(cd .lake/build/lib/lean && find . -name "*.olean") \
  | sed -e "s|^\./||" -e "s|\.olean$||" -e "s|/|.|g" | sort | diff MODULES.txt -
lake env leanchecker $(cat MODULES.txt) >>verify.log 2>&1
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
'
```

## Observed Clean Verification Results (`D5`)

- Wall-clock time (clean build + `.olean` diff + `leanchecker` on all 23 modules + `CheckAxioms.lean` on all 221 exported theorems): **251 s** (budget: 600 s).
- Exit status: `0` (0 errors, 0 warnings, 0 diff lines against `MODULES.txt`).
- Modules checked by `lake env leanchecker`: **23** (`MODULES.txt`).
- Exported theorems checked by `#print axioms`: **221** (`AXIOMS.txt`).
- Axioms reported: standard Lean kernel axioms only (`propext`, `Classical.choice`, `Quot.sound`) or zero axioms. Zero `sorryAx`, zero custom axioms, zero native evaluator axioms (`._native.*`).

## L4 Independence Check (BRIEF.md Section 7.2 Rule 2)

Verified in a disposable container copy (`/tmp/indep` inside the ephemeral container filesystem) after deleting `Gate/Spec/Model.lean`, `Gate/Spec/Examples.lean`, and `Gate/Proofs/L3.lean` and removing their imports from `Gate.lean`:

```sh
lake build Gate.Proofs.L4
lake env leanchecker Gate.Proofs.L4
```

Result: exit `0` (36 jobs built cleanly and replayed by `leanchecker`).

## Executable Artifacts

| Artifact | Path | Size (bytes) | SHA-256 |
|---|---|---|---|
| Final `D5` evidence ELF | `.lake/build/bin/gate` | `6482960` | `013bffad7c8931fe6549e8d55fdb5b6d41b2fd104cbed3680b92211793abde14` |

## Run Command

```sh
stage35-run -- bash -ec 'timeout 60 ./.lake/build/bin/gate <scratch/frames.bin >scratch/responses.bin'
```

## Local Test Verification on Final `D5` ELF

Executed against `.lake/build/bin/gate` (`013bffad7c8931fe6549e8d55fdb5b6d41b2fd104cbed3680b92211793abde14`):

- `scripts/test_gate.py`: PASS (all printed examples from sections 3, 4, 5.3 [D2/D5 updates], 6.2 [D3 NUL update], 6.4 [D4 rawSecretHit update]; all 11 printed `D1` examples + boundary cases; all 7 printed `D2` examples [D5 updates]; all 17 printed `D3` examples + exhaustive 255-byte single-quoted control-byte sweep; all 9 printed `D4` examples + status/index precedence checks; all 7 printed `D5` examples + collision checks; all 1,172 Unicode lowercase rows; adversarial glob bomb in 9.5 ms; protocol framing W1-W5; 10,000 mixed frames in 0.156 s).
- `scripts/fuzz_gate.py`: PASS (10,000/10,000 exact byte-for-byte differential matches against independent Python D1–D5 oracle, 0 mismatches).
