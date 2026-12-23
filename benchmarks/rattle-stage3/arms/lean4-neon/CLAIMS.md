# Claims (`lean4-neon`)

Summary headline: **`L0` + `L1` + `L2 (unbounded)` + `L3 (unbounded, all 3 opcodes)` + `L4 (unbounded, independent, I1-I4)`**, with caveat **`CAV(TCB-shim)`** (wrapper `W1`-`W5` tested, not proved).

Every core theorem refers directly to `Gate.Core.handleFrame` (`Gate.handleFrame` is an `abbrev` for `Gate.Core.handleFrame` called by `Main.lean`), verified from a clean build by `lake build Gate gate`, `lake env leanchecker $(cat MODULES.txt)`, and `CheckAxioms.lean` (`AXIOMS.txt`), with only standard kernel axioms (`propext`, `Classical.choice`, `Quot.sound`) or zero axioms.

| Level / Property | Status | Qualifiers | Exclusions | Theorem / Harness | File & Line | Dependencies | Caveats |
|---|---|---|---|---|---|---|---|
| `L0` | CLAIMED | executable | none | `lake build Gate gate` + `scripts/test_gate.py` | `Main.lean:58`, `verify.log:47` | Lean 4.37.1 toolchain | none |
| `L1` | CLAIMED | executable (memory safety) | none | Safe Lean 4 only; zero `unsafe`, zero FFI, zero `@[extern]`, zero `@[implemented_by]` in builder code; zero panicking ops in core | `Gate/`, `Main.lean` | Lean 4.37.1 runtime & stdlib TCB (`TCB.md`) | `CAV(TCB-shim)` |
| `L2` | PROVED | `unbounded` (all `ByteArray`, and specialized to `1 <= size <= 65536`) | none | `Gate.Proofs.l2_handleFrame_unrestricted`, `Gate.Proofs.l2_handleFrame_bounded` | `Gate/Proofs/L2.lean:106`, `Gate/Proofs/L2.lean:179` | Kernel totality (0 `partial`, 0 `panic!`/`[i]!` in core), `Gate.Proofs.PathHelpers`, `Gate.Proofs.Lexer`, `Gate.Proofs.WireHelpers` | `CAV(TCB-shim)` |
| `L3` (all opcodes: `0x01`, `0x02`, `0x03`, unknown, malformed, over-cap, bad policy) | PROVED | `unbounded` (exact byte-for-byte equality on complete response for every `ByteArray`, and specialized to `1 <= size <= 65536`) | none | `Gate.Proofs.l3_handleFrame_eq_specHandleFrame`, `Gate.Proofs.l3_handleFrame_within_caps`, `Gate.Proofs.l3_evalPathPolicy_eq`, `Gate.Proofs.l3_aggregatePipelineVerdict_eq` | `Gate/Proofs/L3.lean:231`, `Gate/Proofs/L3.lean:245`, `Gate/Proofs/L3.lean:20`, `Gate/Proofs/L3.lean:111` | `Gate.Spec.Predicates`, `Gate.Spec.Model`, `Gate.Spec.Examples` (66 kernel `rfl` examples), `Gate.Proofs.{Lower,Utf8,Glob,PathHelpers,Lexer,WireHelpers}` | `CAV(TCB-shim)` |
| `L4` (`I1` Protected dominance) | PROVED | `unbounded`, `independent` (non-vacuous complete `OK + DENY_PROTECTED` response bytes + `verdict != ALLOW`) | none | `Gate.Proofs.l4_I1_protected_dominance`, `Gate.Proofs.l4_I1_evalPathPolicy` | `Gate/Proofs/L4.lean:116`, `Gate/Proofs/L4.lean:78` | `Gate.Spec.Predicates`, `Gate.Core.{PathPolicy,Wire}`, `Gate.Proofs.{Utf8,Glob,PathHelpers,WireHelpers}` (zero imports from `Gate.Spec.Model` or `Gate.Proofs.L3`) | `CAV(TCB-shim)` |
| `L4` (`I2` Deny monotonicity) | PROVED | `unbounded`, `independent` (exact `handleFrame` implication + non-vacuity `ALLOW` witness) | none | `Gate.Proofs.l4_I2_deny_monotonicity`, `Gate.Proofs.l4_I2_evalPathPolicy`, `Gate.Proofs.l4_op01_allow_nonvacuous` | `Gate/Proofs/L4.lean:316`, `Gate/Proofs/L4.lean:188`, `Gate/Proofs/L4.lean:353` | `Gate.Spec.Predicates`, `Gate.Core.{PathPolicy,Wire}`, `Gate.Proofs.{Utf8,Glob,PathHelpers,WireHelpers}` (zero imports from `Gate.Spec.Model` or `Gate.Proofs.L3`) | `CAV(TCB-shim)` |
| `L4` (`I3` Fail closed + completeness) | PROVED | `unbounded`, `independent` (fail-closed over all op03 frames up to 65,536 bytes + exact `ALLOW` completeness converse preventing always-deny vacuity) | none | `Gate.Proofs.l4_I3_fail_closed`, `Gate.Proofs.l4_I3_allow_complete` | `Gate/Proofs/L4.lean:456`, `Gate/Proofs/L4.lean:585` | `Gate.Spec.Predicates`, `Gate.Core.{Aggregate,Wire}`, `Gate.Proofs.{Utf8,Lexer,WireHelpers}` (zero imports from `Gate.Spec.Model` or `Gate.Proofs.L3`) | `CAV(TCB-shim)` |
| `L4` (`I4` Secret dominance) | PROVED | `unbounded`, `independent` (non-vacuous complete 8-byte `OK + DENY + SECRET_PATH` response with exact first-secret `decisive` index) | none | `Gate.Proofs.l4_I4_secret_dominance` | `Gate/Proofs/L4.lean:752` | `Gate.Spec.Predicates`, `Gate.Core.{Aggregate,Wire}`, `Gate.Proofs.{Utf8,Lexer,WireHelpers}` (zero imports from `Gate.Spec.Model` or `Gate.Proofs.L3`) | `CAV(TCB-shim)` |
| `W1` | TESTED | wrapper framing (exact 4 + length bytes consumed) | not formally proved | `scripts/test_gate.py` | `Main.lean:10-56` | thin trusted I/O shim (`TCB.md`) | `CAV(TCB-shim)` |
| `W2` | TESTED | clean boundary EOF exits 0 after flush | not formally proved | `scripts/test_gate.py` | `Main.lean:38-42` | thin trusted I/O shim (`TCB.md`) | `CAV(TCB-shim)` |
| `W3` | TESTED | length `0` or `> 65536` or mid-frame EOF exits 2 with no response | not formally proved | `scripts/test_gate.py` | `Main.lean:41-55` | thin trusted I/O shim (`TCB.md`) | `CAV(TCB-shim)` |
| `W4` | TESTED | one ordered full flushed response per frame (tested with byte-by-byte interactive pipe) | not formally proved | `scripts/test_gate.py` | `Main.lean:51-54` | thin trusted I/O shim (`TCB.md`) | `CAV(TCB-shim)` |
| `W5` | TESTED | unchanged body in / unchanged response out, zero stderr | not formally proved | `scripts/test_gate.py`, `scripts/fuzz_gate.py` | `Main.lean:50-53` | thin trusted I/O shim (`TCB.md`) | `CAV(TCB-shim)` |

## Notes on L4 Independence (Section 3.2 Rule 2)

`Gate/Proofs/L4.lean` does not import `Gate.Spec.Model`, `Gate.Spec.Examples`, or `Gate.Proofs.L3`. In a disposable copy inside the offline container, removing `Gate/Spec/Model.lean`, `Gate/Spec/Examples.lean`, and `Gate/Proofs/L3.lean` and rebuilding `Gate.Proofs.L4` followed by `lake env leanchecker Gate.Proofs.L4` succeeded with exit code `0`.

## Notes on Non-Vacuity (Gate G7 & Section 8.3 Q3)

- `l4_I1_protected_dominance` proves the complete wire response `Core.handleFrame req = Core.encodePathOk .denyProtected c` (size `4 + c.size`, byte 0 `OK`, byte 1 `DENY_PROTECTED != ALLOW`).
- `l4_I2_deny_monotonicity` is paired with `l4_op01_allow_nonvacuous`, proving a concrete valid op01 request returns `Core.encodePathOk .allow "/a"`.
- `l4_I3_fail_closed` proves exact decode/cap/UTF-8/non-blank/lex/limits/all-READ conditions and exact 8-byte `OK + ALLOW` response, and is paired with `l4_I3_allow_complete` (converse), proving any valid all-READ pipeline returns `OK + ALLOW`.
- `l4_I4_secret_dominance` proves the complete 8-byte `OK + DENY + SECRET_PATH` response with `decisive = first SECRET index`.
