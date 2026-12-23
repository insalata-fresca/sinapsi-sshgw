# Claims of build `verus-opus`

Headline: **`L4-unbounded, independent` with `L3-unbounded`, `L2-unbounded` and `L1`, `CAV(TCB-shim)`.**

"Unbounded" means that the theorem quantifies over every frame body. `handle` has no `requires` clause, so there is no size hypothesis, no excluded opcode and no excluded status.

| Level | Qualifiers | Exclusions | Theorem or evidence | Where | Depends on |
|---|---|---|---|---|---|
| `L0` | | none | `test.sh` | tests/spec_tests.rs | executable |
| `L1` | | none | `#![forbid(unsafe_code)]` in both crates, no FFI, standard library and `vstd` only | core/lib.rs:2, shim/main.rs:2 | rustc, std |
| `L2` | unbounded | none | verification of `handle` and every function it calls: overflow, index and precondition checks, a `decreases` measure on every loop, no recursion in executable code | core/lib.rs:127 | Verus, Z3, `vstd` |
| `L3` | unbounded | none: opcodes 0x01, 0x02, 0x03, unknown opcodes, malformed, over-cap and bad-policy bodies | `theorem_l3`: `out@ == model::response(body@)`, equality of the complete response bytes | core/lib.rs:148 | contract of `handle`; model.rs, defs.rs, lower_table.rs |
| `L4` I1 | unbounded, independent | none | `theorem_i1` | core/invariants.rs:108 | contract clause `i1_protected_dominance` of `handle`; defs.rs |
| `L4` I2 | unbounded, independent | none | `theorem_i2` (two runs of `handle`; entries appended to deny, globalDeny and protected, all at once or any one) | core/invariants.rs:120 | contract clause `allow_condition` of `handle`; defs.rs |
| `L4` I3 | unbounded, independent | none | `theorem_i3` | core/invariants.rs:151 | contract clause `i3_fail_closed` of `handle`; defs.rs |
| `L4` I4 | unbounded, independent | none | `theorem_i4` | core/invariants.rs:162 | contract clause `i4_secret_dominance` of `handle`; defs.rs |
| Response size | unbounded | none | `theorem_response_size`: 1 to 65,536 bytes | core/validate.rs:589 | `L3` |

All theorems take `call_ensures(handle, (&body,), out)` as hypothesis: they speak about the value that the function called by the executable returns.

## Independence of L4

`./independence.sh` makes a disposable copy, deletes `model.rs` (EVAL, aggregation, whole response), `validate.rs`, `examples.rs`, `theorem_l3` and every line marked `// [L3]` (contract clauses, invariants, assertions, imports), and verifies the rest with `--no-cheating`. Result: see BUILD.md. The remaining definitions are those that I1 to I4 name (PROT, KEY, MATCH, canonical path, valid UTF-8, blank, LEX, class list) and the request decoding.

**For the auditor, on I2.** I2 compares two runs, and Verus sees a function only through its contract. The contract therefore states when a path request is answered ALLOW (`allow_condition`, `no_rule_blocks`, `lists_pass`, core/invariants.rs), written directly in PROT and ANY. It is separate from `eval` and does not use it, but it does describe the ALLOW region of the same algorithm. I1, I3 and I4 need no such predicate.

## Wrapper

| Property | Grade | Evidence |
|---|---|---|
| `W1` | TESTED | frames in sequence, chunked writes |
| `W2` | TESTED | empty input and end at a boundary: exit 0 |
| `W3` | TESTED | length 0, 65,537, 0xFFFFFFFF, partial head, partial body: exit 2, no response for that frame |
| `W4` | TESTED | interactive run: each response is read before the next request is written |
| `W5` | TESTED | byte comparison of every response |
