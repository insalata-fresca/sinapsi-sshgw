# Trusted computing base

| # | Trusted item | Where | Reason |
|---|---|---|---|
| 1 | I/O shim | [src/main.rs](src/main.rs), all lines | Framing, exit codes, buffer allocation, one call of `respond` per frame. No decoding, no opcode test, no retry. `W1` to `W5` are tested, not proved (`CAV(TCB-shim)`). |
| 2 | Buffer sizes passed by the shim | `src/main.rs`, `serve` | `respond` needs `MAX_PATH` key units, `MAX_PATH + 1` row positions and `MAX_BODY` response bytes. The harnesses pass buffers that fit their own bound, so the full-size fit rests on the argument below and on the cap tests. |
| 3 | rustc 1.100.0-nightly (8925ea358), LLVM, linker, `std` | image | Kani checks its own compilation of the source, not the ELF. |
| 4 | Kani 0.68.0, CBMC 6.11.0, CaDiCaL 3.0.0 | image | The proof tools. No harness selects another solver. |
| 5 | Formal definitions | [src/defs.rs](src/defs.rs), [src/model.rs](src/model.rs) | Statement of `L3` and `L4`. Validated in `SPECMAP.md` against the prose and by the example harnesses. |
| 6 | Embedded lowercase table | [src/lower_table.rs](src/lower_table.rs) | Compared with the frozen TSV by the unit test `table_is_the_frozen_file` (not by Kani). Harness `lower_is_the_table` proves the code of `src/lower.rs` equal to this table on all 65,536 units. |
| 7 | Everything above the bounds | `BOUNDS.tsv` | Kani says nothing about longer inputs. Unit tests and fuzzing cover them as tests only. |

Not used: FFI, `unsafe`, stubs, function contracts, loop contracts, `should_panic`, `cfg` on core behaviour, third-party crates, any `-Z` flag, any Kani setting in `Cargo.toml`, `.cargo/config.toml` or the environment.

## Definitions shared by core and formal specification

`defs::lower` calls `crate::lower::lower`, the function of the core. This is the only shared code. Harness `lower_is_the_table` proves that function equal to the frozen table (`defs::lower_by_table`) for every `u16`, in the same run.

## Output buffer argument (item 2)

* `0x02`, `0x03`: each command byte adds at most 2.5 response bytes (`a|` gives a segment header, a token header and one byte). 5 + 2.5 x 24,576 = 61,445 < 65,536. Test `caps` runs these worst cases.
* `0x01`: 4 bytes and a canonical path that is never longer than the raw path (or `/`), at most 4,100 bytes.
* Folding gives at most one unit for each byte.

## Resource bounds (`G9`)

No recursion, no heap use in the core. The shim allocates five fixed buffers once (about 156 KiB). The stack holds only scalars.
