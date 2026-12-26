# Clause map: prose to formal specification

The specification files (`Gate/Spec/Base.lean`, `Gate/Spec/Model.lean`) do not import the executable core. The two share only plain data: the types in `Gate/Types.lean` and the rows of `Gate/Table.lean`.

| Prose | Formal definition | How the core differs |
|---|---|---|
| 3 Valid UTF-8 | [`scalars`, Base.lean:24](Gate/Spec/Base.lean#L24), [`ValidUtf8`, Base.lean:51](Gate/Spec/Base.lean#L51) | byte-range automaton with accumulator; the specification computes the value and tests shortest form, surrogates and maximum |
| 3 Units | [`units1`, Base.lean:55](Gate/Spec/Base.lean#L55) | fused, reversed fold |
| 3 Lower, four bullets | [`lower`, Base.lean:60](Gate/Spec/Base.lean#L60), [`lowerTable`, Table.lean:7](Gate/Table.lean#L7) | hash map; the specification searches the frozen rows in order |
| 3 Key | [`key`, Base.lean:68](Gate/Spec/Base.lean#L68) | `keyOf` |
| 3 Blank | [`isBlankScalar`, Base.lean:70](Gate/Spec/Base.lean#L70), [`Blank`, Base.lean:75](Gate/Spec/Base.lean#L75) | ASCII first |
| 4 Tokenize | [`Tok`, Base.lean:80](Gate/Spec/Base.lean#L80), [`tokenize`, Base.lean:85](Gate/Spec/Base.lean#L85) | no token list |
| 4 Token languages | [`inLang`, Base.lean:95](Gate/Spec/Base.lean#L95) | bit masks |
| 4 Match as replaced by D1: `L(T)` | [`matchToks`, Base.lean:103](Gate/Spec/Base.lean#L103) | set of positions as the bits of a number, `STAR` and `DSTAR` by one addition |
| D1 eligible suffix `U ++ [LIT(0x2F), DSTAR]`, `A(T)` | [`subtreePrefix`, Base.lean:109](Gate/Spec/Base.lean#L109), [`accepts`, Base.lean:114](Gate/Spec/Base.lean#L114) | the suffix is found on the units, not on tokens; one run gives the rows of `U` and of `T` |
| D1 `MATCH` (one free final `LF` for the whole match), `ANY` | [`glob`, Base.lean:120](Gate/Spec/Base.lean#L120), [`any`, Base.lean:126](Gate/Spec/Base.lean#L126) | both ends are read from the same set |
| 5.1 Inputs, validity | [`Policy`, Types.lean:7](Gate/Types.lean#L7), [`PolicyValid`, Model.lean:112](Gate/Spec/Model.lean#L112) | - |
| 5.2 steps 1 to 3 | [`eval`, Model.lean:44](Gate/Spec/Model.lean#L44) | - |
| 5.2 step 4 | [`split`, Model.lean:12](Gate/Spec/Model.lean#L12), [`resolve`, Model.lean:21](Gate/Spec/Model.lean#L21) | one pass over the bytes |
| 5.2 step 5 | [`joinPath`, Model.lean:30](Gate/Spec/Model.lean#L30) | built from the back |
| 5.2 step 6 | [`eval`, Model.lean:44](Gate/Spec/Model.lean#L44) | `decide` |
| 5.2 steps 7 to 9 as replaced by D5 (it supersedes the order of D2; also 5.1 roles of `globalDeny` and `globalAllowOverride`, 10 items 1 and 2) | [`eval`, Model.lean:44](Gate/Spec/Model.lean#L44), after `PROT` | `decide`, tests on booleans |
| 5.2 `PROT` | [`PROT`, Base.lean:130](Gate/Spec/Base.lean#L130) | `isProtected` |
| 6.1 loop | [`LexState`, Base.lean:179](Gate/Spec/Base.lean#L179), [`lexStep`, Base.lean:195](Gate/Spec/Base.lean#L195), [`lexLoop`, Base.lean:234](Gate/Spec/Base.lean#L234) | three functions over the rest of the input; the specification keeps the index `i` of the pseudo-code |
| 6.1 as amended by D3: control byte test before any branch, code `0x0C` with the byte as detail | [`isLexControlChar`, Base.lean:153](Gate/Spec/Base.lean#L153), first test of [`lexStep`, Base.lean:195](Gate/Spec/Base.lean#L195), [`LexErr.wire`, Base.lean:142](Gate/Spec/Base.lean#L142) | `isForbidden`, first test of each of the three functions |
| 6.1 `END` | [`LexState.fin`, Base.lean:190](Gate/Spec/Base.lean#L190) | - |
| 6.1 `REDIR`, `BOUND` | [`redir`, Base.lean:166](Gate/Spec/Base.lean#L166), [`bound`, Base.lean:160](Gate/Spec/Base.lean#L160) | on suffixes |
| 6.1 after the loop, error precedence | [`lexEnd`, Base.lean:242](Gate/Spec/Base.lean#L242), [`lex`, Base.lean:251](Gate/Spec/Base.lean#L251) | - |
| 6.1 result codes | [`LexErr.wire`, Base.lean:142](Gate/Spec/Base.lean#L142) | bytes directly |
| 6.3 classes | class bytes in [`aggLoop`, Model.lean:161](Gate/Spec/Model.lean#L161) | - |
| 6.4 steps 1 to 4, result `r` | [`aggregateBase`, Model.lean:176](Gate/Spec/Model.lean#L176) | - |
| 6.4 steps 5 and 6 | [`aggLoop`, Model.lean:161](Gate/Spec/Model.lean#L161), [`verdict`, Model.lean:154](Gate/Spec/Model.lean#L154) | three searches instead of the loop |
| D4 final rule on every return, status precedence kept | [`rawHitRule`, Model.lean:193](Gate/Spec/Model.lean#L193), [`aggregate`, Model.lean:201](Gate/Spec/Model.lean#L201) | the kind is chosen at each early return; `judge` tests the raw hit after the search for `SECRET` |
| 7.1 `bytes`, `list(T)`, `u16` | [`pBytes`, Model.lean:73](Gate/Spec/Model.lean#L73), [`pList`, Model.lean:85](Gate/Spec/Model.lean#L85), [`pU16`, Model.lean:68](Gate/Spec/Model.lean#L68), [`encBytes`, Base.lean:256](Gate/Spec/Base.lean#L256), [`encList`, Base.lean:257](Gate/Spec/Base.lean#L257), [`u16`, Base.lean:255](Gate/Spec/Base.lean#L255) | accumulators |
| 7.1 frames, end of input, exit codes | wrapper: [`serve`, Main.lean:11](Main.lean#L11), [`readExact`, Main.lean:5](Main.lean#L5) | trusted shim |
| 7.2 status codes and precedence | [`respond`, Model.lean:221](Gate/Spec/Model.lean#L221), [`respondPath`, Model.lean:125](Gate/Spec/Model.lean#L125), [`respondLex`, Model.lean:140](Gate/Spec/Model.lean#L140), [`respondAgg`, Model.lean:211](Gate/Spec/Model.lean#L211) | - |
| 7.3 caps | [`PathLimits`, Model.lean:106](Gate/Spec/Model.lean#L106), [`LexLimits`, Model.lean:136](Gate/Spec/Model.lean#L136), constants in `respondLex` and `respondAgg` | - |
| 7.4 | [`parsePath`, Model.lean:92](Gate/Spec/Model.lean#L92), verdict bytes at [`ALLOW`, Model.lean:33](Gate/Spec/Model.lean#L33) | - |
| 7.5 | [`respondLex`, Model.lean:140](Gate/Spec/Model.lean#L140) | - |
| 7.6 | [`parseAgg`, Model.lean:205](Gate/Spec/Model.lean#L205), [`verdict`, Model.lean:154](Gate/Spec/Model.lean#L154) | - |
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
| `scalars s = some cs` exactly when `s` is the UTF-8 encoding, as Lean's own library defines it, of scalar values `cs` | [`scalars_iff_encoding`, Validation.lean:128](Gate/Proof/Validation.lean#L128) |
| `matchToks` is concatenation of one sequence from each token language, in order | [`matchToks_iff_concat`, Validation.lean:142](Gate/Proof/Validation.lean#L142) |
| `MATCH` is membership in `A(T)` of D1, with one free final `LF` | [`glob_iff_concat`, Validation.lean:165](Gate/Proof/Validation.lean#L165) |
| the lexer loop never runs out of iterations | [`lexLoop_fuel`, Validation.lean:219](Gate/Proof/Validation.lean#L219) |
| the canonical path of a valid UTF-8 path is valid UTF-8 | [`canonical_valid`, Validation.lean:340](Gate/Proof/Validation.lean#L340) |
| the table is strictly ascending, has no U+0130 and no surrogate | [`table_sorted`, Text.lean:74](Gate/Proof/Text.lean#L74), [`table_excludes`, Text.lean:77](Gate/Proof/Text.lean#L77) |
