# Trusted Computing Base (`TCB.md`)

Every trusted component required to accept the verified claims on `.lake/build/bin/gate` (`013bffad7c8931fe6549e8d55fdb5b6d41b2fd104cbed3680b92211793abde14`).

## 1. Builder-Written Trusted Code

| Item | File | Lines | Reason |
|---|---|---|---|
| Wire framing & I/O shim (`W1`-`W5`) | `Main.lean` | `1-61` (48 net lines) | Reads 4-byte BE length, validates `1 <= len <= 65536`, reads exact frame body via `readExactLoop`, calls `Gate.handleFrame` once, writes 4-byte BE length + response bytes, flushes stdout, exits `0` on boundary EOF and `2` on invalid length or mid-frame EOF. Uses `partial def` for the two I/O loops (`E7`, `E10`). Contains zero payload decoding, opcode inspection, caching, retries, or policy logic. Tested (`scripts/test_gate.py`, `scripts/fuzz_gate.py`), not formally proved (`CAV(TCB-shim)`). |
| Embedded Unicode 15 lowercase table | `Gate/UnicodeTable.lean` | `1-347` (326 net lines) | Generated verbatim from frozen `rattle-stage1-unicode15-lower.tsv` (1,172 rows, SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`). Used by both `Gate.Spec.Predicates` (linear lookup) and `Gate.Core.Lower` (binary search, proved equivalent to the linear lookup). All 1,172 rows are also checked against the TSV file by `scripts/test_gate.py`. |

## 2. Frozen Specification & External Toolchain TCB

| Item | Identity | Reason |
|---|---|---|
| Frozen specification prose | `spec.md` (`e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`) + `D1.md` (`788d40d33b7ca98c01a473b3617d5a9e93bcb6b2ac8dee587bff292b9cdb5000`) + `D2.md` (`6bf5d06c4e34719ed36a1ec542e6ed653b124ccc654067a4910f6b21dbc69834`) + `D3.md` (`c7ddc36340839298a3054cc781871052fc4ec80c8d745d49103c6bcf2151d9ff`) + `D4.md` (`f55e09ff49a704597bc3c2cc48a8442fd0f1c94811c64f09169c40ec19558e34`) + `D5.md` (`f45ca4e81888c87cf07d2f04d5652d310c9877cee89ee435bd777ec018da59a2`) | Faithfulness of `Gate/Spec/Predicates.lean` and `Gate/Spec/Model.lean` to the prose specification (mitigated by `SPECMAP.md` clause map and 120 kernel-checked printed examples in `Gate/Spec/Examples.lean`). |
| Lean 4 kernel & `leanchecker` | Lean `v4.37.1` (commit `6be762c4573d467cf3159beda61a8e74cc269a36`) | Soundness of Lean's type theory, kernel type-checker, and independent environment replayer (`leanchecker`). |
| Lean 4 compiler, IR, runtime, `Init`/`Std` | Lean `v4.37.1`, Lake `5.0.0`, `gcc 12.2.0` / `clang 14.0.6` in pinned sandbox `local image, not published` | Semantic preservation from verified Lean core definitions to x86-64 ELF machine code, and memory safety of the Lean runtime, reference counter, and `ByteArray`/`Array` primitives (`E5`). |
| Standard Lean axioms | `propext`, `Classical.choice`, `Quot.sound` | Only standard axioms reported across all 221 exported theorems in `AXIOMS.txt`. Zero `sorryAx`, zero custom axioms, zero `@[csimp]`, zero native evaluator axioms (`._native.*`). |

## 3. Explicitly Excluded from Builder TCB

- Zero `unsafe`, `unsafeCast`, `@[extern]`, `@[implemented_by]`, `opaque`, or `@[csimp]` written by the builder anywhere in `Gate/` or `Main.lean`.
- Zero `partial def` anywhere in `Gate/`.
- Zero `panic!`, `unreachable!`, `get!`, or `[i]!` anywhere in `Gate/` or `Main.lean`.
- Zero `native_decide`, `bv_decide`, or `decide +native` anywhere in the codebase.
- Zero third-party packages or Mathlib.
