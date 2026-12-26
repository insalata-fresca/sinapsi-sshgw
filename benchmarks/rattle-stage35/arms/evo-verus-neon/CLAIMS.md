# Guarantee Claims (`verus-neon`)

Headline claim: **`L0`, `L1`, `L2-unbounded`, `L3-unbounded`, `L4-unbounded independent`** with standard wrapper caveat **`CAV(TCB-shim)`** (`W1` to `W5` `TESTED`).

| Level | Qualifiers | Exclusions | Theorem / Artifact | File and Line | Dependencies |
| --- | --- | --- | --- | --- | --- |
| `L0` | executable | none | `out/gate` native ELF speaking Section 7 protocol | `shim/main.rs:58`, `core/lib.rs:28` | `rustc 1.100.1`, `verus --compile` |
| `L1` | executable | none | `#![forbid(unsafe_code)]`, std + pinned `vstd` only, zero FFI | `core/lib.rs:1`, `shim/main.rs:1` | Rust memory safety, `vstd` |
| `L2` | `unbounded` | none (every frame body `0..=65536` bytes) | `gate_core::handle_frame` termination, panic freedom, and `1 <= out.len() <= 65536` | `core/lib.rs:28-31` | Verus `--no-cheating`, `vstd`, Z3 `4.16.0` |
| `L3` | `unbounded` | none (all opcodes `0x01..=0x03`, unknown opcodes, malformed, over-cap, bad policy) | `gate_core::handle_frame` postcondition `out@ == spec_l3::spec_handle_frame(frame@)` | `core/lib.rs:28, 114`; `core/spec_l3.rs:228` | `L2`, `spec_primitives`, `spec_l3`, `spec_examples` (`SPECMAP.md`) |
| `L4` (`I1` Protected dominance) | `unbounded`, `independent` | none | `gate_core::l4_invariants::theorem_i1_protected_dominance` (direct over `handle_frame` output bytes) | `core/l4_invariants.rs:62-77`; `core/lib.rs:33-42` | `L2`, `spec_primitives`, `path_policy` (zero dependency on `spec_l3`) |
| `L4` (`I2` Deny monotonicity + D5 server-deny priority) | `unbounded`, `independent` | none | `gate_core::l4_invariants::theorem_i2_deny_monotonicity`, `gate_core::l4_invariants::theorem_i2_server_deny_priority` (direct relational + single-frame explicit server-deny priority over `handle_frame` output bytes) | `core/l4_invariants.rs:88-171`; `core/lib.rs:44-62` | `L2`, `spec_primitives`, `path_policy` (zero dependency on `spec_l3`) |
| `L4` (`I3` Fail closed, D4) | `unbounded`, `independent` | none | `gate_core::l4_invariants::theorem_i3_fail_closed` (direct over `handle_frame` output bytes, incl. `rawSecretHit == 0`) | `core/l4_invariants.rs:181-205`; `core/lib.rs:64-81` | `L2`, `spec_primitives`, `aggregate` (zero dependency on `spec_l3`) |
| `L4` (`I4` Secret dominance, D4 conjunction) | `unbounded`, `independent` | none | `gate_core::l4_invariants::theorem_i4_secret_dominance` (direct over `handle_frame` output bytes: rawSecretHit dominance + SECRET class least-index dominance) | `core/l4_invariants.rs:214-249`; `core/lib.rs:83-112` | `L2`, `spec_primitives`, `aggregate` (zero dependency on `spec_l3`) |
| `W1` | `TESTED` (`CAV(TCB-shim)`) | shim is trusted ordinary Rust | Each frame consumes `4 + length` bytes | `shim/main.rs:58-96`; `tests/test_binary.rs` | `shim/main.rs` |
| `W2` | `TESTED` (`CAV(TCB-shim)`) | shim is trusted ordinary Rust | Clean EOF at frame boundary exits 0 after flushing earlier responses | `shim/main.rs:14-29, 68`; `tests/test_binary.rs` | `shim/main.rs` |
| `W3` | `TESTED` (`CAV(TCB-shim)`) | shim is trusted ordinary Rust | Length 0, length > 65536, or mid-frame EOF exits 2 with no response for that frame | `shim/main.rs:69-81`; `tests/test_binary.rs` | `shim/main.rs` |
| `W4` | `TESTED` (`CAV(TCB-shim)`) | shim is trusted ordinary Rust | One ordered, fully written, flushed response per complete frame | `shim/main.rs:83-94`; `tests/test_binary.rs` | `shim/main.rs` |
| `W5` | `TESTED` (`CAV(TCB-shim)`) | shim is trusted ordinary Rust | Unchanged frame body to `handle_frame`, unchanged response bytes to stdout, empty stderr | `shim/main.rs:83-87`; `tests/test_binary.rs` | `shim/main.rs` |

## Independence Confirmation (Section 7.2 Rule 2)

Removing `core/spec_l3.rs`, `core/spec_examples.rs`, and all `spec_l3` references from `core/lib.rs`, `core/path_policy.rs`, and `core/aggregate.rs` in a disposable copy yields `211 verified, 0 errors` under `verus --no-cheating`, with all five theorems `theorem_i1_protected_dominance`, `theorem_i2_deny_monotonicity`, `theorem_i2_server_deny_priority`, `theorem_i3_fail_closed`, and `theorem_i4_secret_dominance` verified intact under the D1+D2+D3+D4+D5 rules.
