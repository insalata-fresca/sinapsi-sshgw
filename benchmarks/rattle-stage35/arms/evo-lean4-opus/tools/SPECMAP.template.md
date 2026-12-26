# Clause map: prose to formal specification

The specification files (`Gate/Spec/Base.lean`, `Gate/Spec/Model.lean`) do not import the executable core. The two share only plain data: the types in `Gate/Types.lean` and the rows of `Gate/Table.lean`.

| Prose | Formal definition | How the core differs |
|---|---|---|
| 3 Valid UTF-8 | @{Gate.Spec.scalars}, @{Gate.Spec.ValidUtf8} | byte-range automaton with accumulator; the specification computes the value and tests shortest form, surrogates and maximum |
| 3 Units | @{Gate.Spec.units1} | fused, reversed fold |
| 3 Lower, four bullets | @{Gate.Spec.lower}, @{Gate.lowerTable} | hash map; the specification searches the frozen rows in order |
| 3 Key | @{Gate.Spec.key} | `keyOf` |
| 3 Blank | @{Gate.Spec.isBlankScalar}, @{Gate.Spec.Blank} | ASCII first |
| 4 Tokenize | @{Gate.Spec.Tok}, @{Gate.Spec.tokenize} | no token list |
| 4 Token languages | @{Gate.Spec.inLang} | bit masks |
| 4 Match as replaced by D1: `L(T)` | @{Gate.Spec.matchToks} | set of positions as the bits of a number, `STAR` and `DSTAR` by one addition |
| D1 eligible suffix `U ++ [LIT(0x2F), DSTAR]`, `A(T)` | @{Gate.Spec.subtreePrefix}, @{Gate.Spec.accepts} | the suffix is found on the units, not on tokens; one run gives the rows of `U` and of `T` |
| D1 `MATCH` (one free final `LF` for the whole match), `ANY` | @{Gate.Spec.glob}, @{Gate.Spec.any} | both ends are read from the same set |
| 5.1 Inputs, validity | @{Gate.Policy}, @{Gate.Spec.PolicyValid} | - |
| 5.2 steps 1 to 3 | @{Gate.Spec.eval} | - |
| 5.2 step 4 | @{Gate.Spec.split}, @{Gate.Spec.resolve} | one pass over the bytes |
| 5.2 step 5 | @{Gate.Spec.joinPath} | built from the back |
| 5.2 step 6 | @{Gate.Spec.eval} | `decide` |
| 5.2 steps 7 to 9 as replaced by D5 (it supersedes the order of D2; also 5.1 roles of `globalDeny` and `globalAllowOverride`, 10 items 1 and 2) | @{Gate.Spec.eval}, after `PROT` | `decide`, tests on booleans |
| 5.2 `PROT` | @{Gate.Spec.PROT} | `isProtected` |
| 6.1 loop | @{Gate.Spec.LexState}, @{Gate.Spec.lexStep}, @{Gate.Spec.lexLoop} | three functions over the rest of the input; the specification keeps the index `i` of the pseudo-code |
| 6.1 as amended by D3: control byte test before any branch, code `0x0C` with the byte as detail | @{Gate.Spec.isLexControlChar}, first test of @{Gate.Spec.lexStep}, @{Gate.Spec.LexErr.wire} | `isForbidden`, first test of each of the three functions |
| 6.1 `END` | @{Gate.Spec.LexState.fin} | - |
| 6.1 `REDIR`, `BOUND` | @{Gate.Spec.redir}, @{Gate.Spec.bound} | on suffixes |
| 6.1 after the loop, error precedence | @{Gate.Spec.lexEnd}, @{Gate.Spec.lex} | - |
| 6.1 result codes | @{Gate.Spec.LexErr.wire} | bytes directly |
| 6.3 classes | class bytes in @{Gate.Spec.aggLoop} | - |
| 6.4 steps 1 to 4, result `r` | @{Gate.Spec.aggregateBase} | - |
| 6.4 steps 5 and 6 | @{Gate.Spec.aggLoop}, @{Gate.Spec.verdict} | three searches instead of the loop |
| D4 final rule on every return, status precedence kept | @{Gate.Spec.rawHitRule}, @{Gate.Spec.aggregate} | the kind is chosen at each early return; `judge` tests the raw hit after the search for `SECRET` |
| 7.1 `bytes`, `list(T)`, `u16` | @{Gate.Spec.pBytes}, @{Gate.Spec.pList}, @{Gate.Spec.pU16}, @{Gate.Spec.encBytes}, @{Gate.Spec.encList}, @{Gate.Spec.u16} | accumulators |
| 7.1 frames, end of input, exit codes | wrapper: @{serve}, @{readExact} | trusted shim |
| 7.2 status codes and precedence | @{Gate.Spec.respond}, @{Gate.Spec.respondPath}, @{Gate.Spec.respondLex}, @{Gate.Spec.respondAgg} | - |
| 7.3 caps | @{Gate.Spec.PathLimits}, @{Gate.Spec.LexLimits}, constants in `respondLex` and `respondAgg` | - |
| 7.4 | @{Gate.Spec.parsePath}, verdict bytes at @{Gate.Spec.ALLOW} | - |
| 7.5 | @{Gate.Spec.respondLex} | - |
| 7.6 | @{Gate.Spec.parseAgg}, @{Gate.Spec.verdict} | - |
| 8 `I1` to `I4` | vocabulary in [Gate/Spec/Invariants.lean](Gate/Spec/Invariants.lean), statements in [Gate/Proof/L4.lean](Gate/Proof/L4.lean) | - |

## Printed examples, evaluated by the prover

[Gate/Spec/Examples.lean](Gate/Spec/Examples.lean) holds one theorem for each printed example, proved by kernel evaluation (`decide +kernel`, no native step) of the specification alone.

| Prose | Theorems |
|---|---|
| section 3 | `s3_*` |
| section 4 table, 12 rows | `s4_01` to `s4_12`; `***`, `****` and literals: `s4_stars3`, `s4_stars4`, `s4_literals` |
| section 5.3 table, 15 rows, and the allowlist paragraph | `s5_01` to `s5_15`, `s5_allow_01` to `s5_allow_04` |
| section 6.2 table | `s6_ok_01` to `s6_ok_15`, `s6_err_01` to `s6_err_14` |
| section 6.4 | `s64_approval`, `s64_secret`, `s64_allow` |
| D1 table, 11 rows | `d1_01` to `d1_11`; `/**`, `P/****` and a prefix that matches the empty sequence: `d1_no_prefix`, `d1_stars4`, `d1_empty_prefix_match` |
| D2 table, 7 rows | `d2_01` to `d2_07` |
| D3 table for opcode `0x02`, 13 rows, with the complete response | `d3_01` to `d3_13` |
| D3 table for opcode `0x03`, 4 rows, with the complete response | `d3_agg_01` to `d3_agg_04` |
| D4 table, 9 rows, with the complete response | `d4_01` to `d4_09` |
| D5 table, 7 rows | `d5_01` to `d5_07` |

No row of an earlier table is superseded by D1. D2 supersedes one: `/demo/secrets/token.txt` in the allowlist paragraph of section 5.3 (`s5_allow_01`) is now `DENY_DENYLIST`, it was `ALLOW`. D3 supersedes one: `a\x00b` of section 6.2 (`s6_ok_13`, name kept) is now `LEX_CONTROL_CHAR`, it was `LEXED`. D4 supersedes no printed row; the additional example `s64_allow` had the raw flag set and now has it clear. D5 supersedes two rows of the D2 table: row 3 (`d2_03`) is now `DENY_RULE`, it was `DENY_DENYLIST`; row 7 (`d2_07`) is now `DENY_DENYLIST`, it was `ALLOW`.

## Declarative cross-checks of the specification

| Statement | Theorem |
|---|---|
| `scalars s = some cs` exactly when `s` is the UTF-8 encoding, as Lean's own library defines it, of scalar values `cs` | @{Gate.Validation.scalars_iff_encoding} |
| `matchToks` is concatenation of one sequence from each token language, in order | @{Gate.Validation.matchToks_iff_concat} |
| `MATCH` is membership in `A(T)` of D1, with one free final `LF` | @{Gate.Validation.glob_iff_concat} |
| the lexer loop never runs out of iterations | @{Gate.Validation.lexLoop_fuel} |
| the canonical path of a valid UTF-8 path is valid UTF-8 | @{Gate.Validation.canonical_valid} |
| the table is strictly ascending, has no U+0130 and no surrogate | @{Gate.Proof.table_sorted}, @{Gate.Proof.table_excludes} |
