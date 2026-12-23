# Claims of `kani-opus`

Every bound below is part of its claim. Kani is a bounded model checker: nothing here is proved above `N`. Percentages are of the caps of section 7.3 of the specification. Per-harness detail: [BOUNDS.tsv](BOUNDS.tsv).

Headline: **`L1` (by construction), `L2-bounded@N` (0x02, 0x03, unknown opcodes only), `L3-bounded@N` (0x02, 0x03, unknown opcodes only), `L4-bounded@N, independent` (I3, I4 only), `CAV(TCB-shim)`.** Opcode `0x01`, I1 and I2 are **not claimed**: see "Larger suite" below. The bounds are very small.

| Level | Statement | Bound `N` | Harness | Place |
|---|---|---|---|---|
| `L1` | Core and shim have `#![forbid(unsafe_code)]`, no FFI, no dependency. Whether the binary passes the 206,493 checks is for the scoring service. | none | none | `src/lib.rs:3`, `src/main.rs:2` |
| `L2` and `L3`, opcode `0x02` | No panic, termination, and response bytes equal to `model::respond` | body `sym<=10` (0.02%), hence command `sym<=7` (0.03%), segments `sym<=4` (6.25%), tokens `sym<=4` (0.78%) | `l3_lex_command` | `src/proofs_l3.rs:26` |
| `L2` and `L3`, opcode `0x03` | as above | body `sym<=13` (0.02%), hence command + classes `sym<=7` together (command 0.03%, classes 10.9%); an aggregated verdict covers at most 2 segments | `l3_aggregate_pipeline_verdict` | `src/proofs_l3.rs:50` |
| `L2` and `L3`, other opcodes | as above | body `sym<=16` (0.02%) | `l3_unknown_opcode` | `src/proofs_l3.rs:73` |
| `L4` I3, independent | `ALLOW` implies valid UTF-8, not blank, `LEXED`, at least one segment, one class for each segment, every class `READ` | body `sym<=12` (0.02%), hence command + classes `sym<=6` together | `i3_fail_closed_i4_secret_dominance` | `src/proofs_l4.rs:26` |
| `L4` I4, independent | Steps 1 to 4 pass and some class is `SECRET`: the answer is `DENY`, `SECRET_PATH` | as I3 | the same harness | the same |

The harnesses use raw symbolic bytes, so every combination of the dimensions inside one body length is covered together. For a combined claim over the three rows of `L2` and `L3` the smallest body bound counts: `bounded@{body=sym<=10 (0.02%)}`.

## Exclusions of `L3`

Malformed payloads are included (raw symbolic bytes). Excluded:

* opcode `0x01`;
* status `LIMIT_EXCEEDED`: over-cap input and the output caps are not reachable inside the bounds (tested in `tests::caps`);
* a redirection to `/dev/null` that the lexer accepts (needs a command of at least 10 bytes). Accepted descriptor redirections such as `>&2` are covered;
* aggregation of more than 2 segments.

Variants with a satisfied witness: lexer codes `0x00` to `0x0B`; decisions `ALLOW`, `REQUIRES_APPROVAL`, `DENY` (both kinds after aggregation); causes `0x00` to `0x04`; statuses `OK`, `MALFORMED`, `UNKNOWN_OPCODE`, `CLASS_COUNT_MISMATCH`.

I3 and I4 witnesses reach 1 and 2 segments.

## Larger suite, over the time limit

[over_limit_full](over_limit_full/STATEMENTS.md) holds a suite of 11 harnesses that adds opcode `0x01` (body `<=19`), I1 (body `<=21`), I2 (body `<=19`) and the examples of section 5.3. All 11 ended with success, 52 of 52 witnesses satisfied, but the one `cargo kani` invocation needed about 1,920 s on this shared host and the limit is 1,800 s. The brief counts a timeout as a failed attempt, so none of it is claimed. The core and the shim are byte-identical in both trees.

## Dependencies

* The harnesses of `0x03`, I3 and I4 do not use `LOWER`. `lower_is_the_table` and `examples_match` validate definitions that only opcode `0x01` needs; they stay in the suite as lemmas and carry no claim.
* `L3` uses `defs.rs` and `model.rs`, validated by `examples_lex_and_pipeline` and [SPECMAP.md](SPECMAP.md).
* `L4` uses `defs.rs` only. With `model.rs` and `proofs_l3.rs` deleted, the I3 and I4 harness still verifies (see [BUILD.md](BUILD.md)).

## Wrapper

`W1` to `W5`: **TESTED** (`tests/wire.rs`: `framing`, `flushes_after_each_frame`; `tests/final_binary.rs` on the released ELF). Not proved.
