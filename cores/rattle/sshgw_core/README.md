# The package

The verified filter of `docs/rattle-stage1-spec.md` v1.2, with `hello` of `spec/protocol.md`. `//sshgw_core/filter:gate_filter` is the executable.

| Crate | Specification section | Read its `specs/Lib.antt` for |
|---|---|---|
| `text` | 3 | `decode`, `lower`, `key`, `is_blank`, and `encode`, which `decode` inverts. `Table.antt` is the lowercase table. |
| `glob` | 4 | `matches`, and `Match`, the same as languages of tokens |
| `path` | 5 | `eval`, invariants I1 (`ProtectedDominance`) and I2 (`DenyMonotonicity`) |
| `lex` | 6.1 | `lex` |
| `wire` | 6.4, 7 | `core`, `aggregate`, `hello` (`HelloAnswers`, `HelloRefuses`), invariants I3 (`FailClosed`, `AllowsReads`) and I4 (`SecretDominance`), `ResponseFits` |
| `filter` | 7.1 | `Serving` and `Exits`, what is claimed of W1 to W5: the system calls so far at any time, and all of them if `main` returns |

To trust the executable, read those files and the contracts of `core` and `main`. `proofs/` needs no reading.

- Every crate but `filter` is `#![total]`: it terminates and can't panic. The core has no recursion.
- No crate calls foreign code or uses an axiom, so the build writes no `gate_filter.verdict.axioms`.
- The lexer's model differs from the specification's text in form: `skip` counts bytes already consumed where
  the text moves `i`, and `after_eq` stands for `c[i-1] == '='`.
- `filter` isn't total: nothing proves that it ends or goes on. `Serving` alone doesn't exclude that a whole next frame is read in one call
  while a response is unwritten. The loop in `filter/src/main.rt` writes first.
- A failed system call exits with 1, which the protocol leaves open.
- `text/src/table.rt` and `text/specs/Table.antt` were generated in Stage 1 from `docs/rattle-stage1-unicode15-lower.tsv`, by a script
  that is not in this repository. A proof says that they are equal.
