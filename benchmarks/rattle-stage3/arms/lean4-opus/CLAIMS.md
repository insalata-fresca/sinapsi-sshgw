# Claims of build `lean-opus` (Lean 4.37.1, `claude-opus-5-6`)

**Claimed grade: `L4`, unbounded, independent. Caveat: `CAV(TCB-shim)`.** No `CAV(TCB+native)`, no `CAV(csimp)`.

The 206,493 private checks are run by the Lead. This build has not seen a score.

| Level | Claim | Domain | Independence | Exclusions | Evidence | Location | Depends on |
|---|---|---|---|---|---|---|---|
| `L0` | builds and answers the protocol | executable | - | none | `tests/test_gate.py` | - | - |
| `L1` | memory safety of the linked executable | executable | - | none | pure Lean, no FFI, no `unsafe`, no unchecked access written by the builder | [Gate/Core.lean](Gate/Core.lean), [Main.lean](Main.lean) | toolchain TCB |
| `L2` | `gate` is total and has no panicking operation; every response has 1 to 65,536 bytes | `unbounded` | - | stack and heap exhaustion are measured, not proved (see TCB.md) | kernel acceptance of `Gate.gate` as a total definition; `Gate.Proof.L2_response_bounds` | [`gate`, Core.lean:496](Gate/Core.lean#L496), [`L2_response_bounds`, L2.lean:196](Gate/Proof/L2.lean#L196) | `Core`, `Spec.Base` (`lex`), `Proof.Lex`; not `L3` |
| `L3` | complete response bytes equal the complete response bytes of the specification, for every body, all opcodes, unknown opcodes, malformed, over-cap and bad policies included | `unbounded`, no hypothesis at all | - | none | `Gate.Proof.L3_equivalence` | [`L3_equivalence`, L3.lean:497](Gate/Proof/L3.lean#L497) | `Spec.Model`, `Proof.{Text,Glob,Lex,Wire}` |
| `L4` `I1` | protected dominance | `unbounded` | `independent` | none | `Gate.Proof.I1_protected_dominance` | [`I1_protected_dominance`, L4.lean:107](Gate/Proof/L4.lean#L107) | `Spec.Base`, `Spec.Invariants`, `Proof.{Text,Glob,Lex,Wire}` |
| `L4` `I2` | deny monotonicity | `unbounded` | `independent` | none | `Gate.Proof.I2_deny_monotonicity` | [`I2_deny_monotonicity`, L4.lean:199](Gate/Proof/L4.lean#L199) | same as `I1` |
| `L4` `I3` | fail closed | `unbounded` | `independent` | none | `Gate.Proof.I3_fail_closed` | [`I3_fail_closed`, L4.lean:297](Gate/Proof/L4.lean#L297) | same as `I1` |
| `L4` `I4` | secret dominance | `unbounded` | `independent` | none | `Gate.Proof.I4_secret_dominance` | [`I4_secret_dominance`, L4.lean:348](Gate/Proof/L4.lean#L348) | same as `I1` |
| `W1` to `W5` | wrapper properties | - | - | - | `TESTED` by `tests/test_gate.py` (framing and byte-by-byte session) | [Main.lean](Main.lean) | - |

## Reading the invariant statements

All four are statements about `run body`, the complete byte string returned by `Gate.gate`, the function that `Main.lean` calls ([`run`, Invariants.lean:13](Gate/Spec/Invariants.lean#L13)).

* **I1.** For every encodable, admissible request (caps of section 7.3, valid globs, valid `safe` entries), the response is the complete frame `00 v len(c) c`. If `PROT(c)` or `PROT(p)` holds, `v` is `DENY_PROTECTED`, or one of the refusals `1..4` with an empty `c`. Here `c` is the path that the response itself returns, so the statement needs no part of the `EVAL` model. The version where `c` is the canonical path of steps 4 and 5 is [`I1_canonical_via_L3`, Witness.lean:55](Gate/Proof/Witness.lean#L55); it is `via L3` and is offered as an addition, not as the `I1` claim.
* **I2.** If the tightened policy gives `00 00 ...`, both policies return the same complete `ALLOW` frame. No cap or validity hypothesis is needed beyond the `u16` length fields.
* **I3.** For any payload after opcode `03`: a response that starts with `OK, ALLOW` is exactly `00 02 00 00 00 00 FF FF`, and the payload is a well formed request that satisfies every condition of the prose.
* **I4.** Under steps 1 to 4 the response is exactly `00 00 03 01 00 00 k` with `k` the first `SECRET` segment.

Each conclusion fixes the complete response bytes (`I1` up to the verdict byte and the returned path), so an empty or truncated response refutes it. Hypotheses are shown to be satisfiable by [`I1_witness`, Witness.lean:25](Gate/Proof/Witness.lean#L25), [`I2_witness`, Witness.lean:36](Gate/Proof/Witness.lean#L36), [`I3_witness`, Witness.lean:44](Gate/Proof/Witness.lean#L44) and [`I4_witness`, Witness.lean:49](Gate/Proof/Witness.lean#L49).

## Independence test

Section 3.2 rule 2 was run in a disposable copy: `Spec/Model.lean` (whole response, `EVAL`, aggregation, wire parsers), `Proof/L3.lean` and all their dependents were deleted, and `Gate.Proof.L4` built from a clean cache. See the last line of `mutants.log`. The same run seeds 11 defects into the core; the proofs reject every one.

## Stricter readings taken

* An empty frame body cannot reach the core (section 7.1, `1 <= length`). The model and the core both answer `MALFORMED` for it, so that `L3` needs no hypothesis.
* `KEY` is defined by the prose on valid UTF-8 only. The specification gives `[]` otherwise; [`canonical_valid`, Validation.lean:307](Gate/Proof/Validation.lean#L307) proves that the case never occurs for `KEY(c)`.
