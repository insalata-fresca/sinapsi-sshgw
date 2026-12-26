# Trusted computing base

## Written by the builder

| Item | File, lines | Reason |
|---|---|---|
| Shim | shim/main.rs:1-46 | framing, I/O and exit codes; ordinary Rust, never seen by Verus. Reads 4 bytes, checks the length, reads the body, calls `gate_core::handle` once, writes length and response, flushes |
| Formal definitions | core/defs.rs, core/model.rs, and the predicates of core/invariants.rs | a proof is only as good as its statement; validated in SPECMAP.md |
| Table generator | tools/gen_lower.pl, output core/lower_table.rs | not trusted by the proof of equality, but the table rows are part of the formal definition of LOWER; checked against the TSV through the executable |

The core has no `admit`, `assume`, `external_body`, `external`, `assume_specification`, `axiom`, `uninterp`, termination opt-out or function outside `verus! { ... }`. Search:

```sh
grep -nE 'admit|assume|external|axiom|uninterp|no_decreases|trusted|unsafe|extern' core/*.rs shim/*.rs
```

It finds only the two `#![forbid(unsafe_code)]` lines.

## Toolchain (pinned image)

Verus 0.2026.12.20.7c69201 with its erasure and its interpreter for `by (compute_only)`; Z3 4.16.0; the bundled `vstd` with its trusted specifications of `Vec`, `Option` and `std::mem::swap`; rustc 1.100.1 and the Rust standard library; allocator and kernel. Heap exhaustion aborts the process; memory is bounded by the 65,536-byte frame.
