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
| 4 Match rules 1 and 2, `ANY` | [`matchToks`, Base.lean:103](Gate/Spec/Base.lean#L103), [`glob`, Base.lean:109](Gate/Spec/Base.lean#L109), [`any`, Base.lean:115](Gate/Spec/Base.lean#L115) | set of positions as the bits of a number, `STAR` and `DSTAR` by one addition |
| 5.1 Inputs, validity | [`Policy`, Types.lean:7](Gate/Types.lean#L7), [`PolicyValid`, Model.lean:114](Gate/Spec/Model.lean#L114) | - |
| 5.2 steps 1 to 3 | [`eval`, Model.lean:44](Gate/Spec/Model.lean#L44) | - |
| 5.2 step 4 | [`split`, Model.lean:12](Gate/Spec/Model.lean#L12), [`resolve`, Model.lean:21](Gate/Spec/Model.lean#L21) | one pass over the bytes |
| 5.2 step 5 | [`joinPath`, Model.lean:30](Gate/Spec/Model.lean#L30) | built from the back |
| 5.2 steps 6 to 9 | [`eval`, Model.lean:44](Gate/Spec/Model.lean#L44) | `decide` |
| 5.2 `PROT` | [`PROT`, Base.lean:119](Gate/Spec/Base.lean#L119) | `isProtected` |
| 6.1 loop | [`LexState`, Base.lean:162](Gate/Spec/Base.lean#L162), [`lexStep`, Base.lean:178](Gate/Spec/Base.lean#L178), [`lexLoop`, Base.lean:216](Gate/Spec/Base.lean#L216) | three functions over the rest of the input; the specification keeps the index `i` of the pseudo-code |
| 6.1 `END` | [`LexState.fin`, Base.lean:173](Gate/Spec/Base.lean#L173) | - |
| 6.1 `REDIR`, `BOUND` | [`redir`, Base.lean:149](Gate/Spec/Base.lean#L149), [`bound`, Base.lean:143](Gate/Spec/Base.lean#L143) | on suffixes |
| 6.1 after the loop, error precedence | [`lexEnd`, Base.lean:224](Gate/Spec/Base.lean#L224), [`lex`, Base.lean:233](Gate/Spec/Base.lean#L233) | - |
| 6.1 result codes | [`LexErr.wire`, Base.lean:130](Gate/Spec/Base.lean#L130) | bytes directly |
| 6.3 classes | class bytes in [`aggLoop`, Model.lean:163](Gate/Spec/Model.lean#L163) | - |
| 6.4 steps 1 to 4 | [`aggregate`, Model.lean:178](Gate/Spec/Model.lean#L178) | - |
| 6.4 steps 5 and 6 | [`aggLoop`, Model.lean:163](Gate/Spec/Model.lean#L163), [`verdict`, Model.lean:156](Gate/Spec/Model.lean#L156) | three searches instead of the loop |
| 7.1 `bytes`, `list(T)`, `u16` | [`pBytes`, Model.lean:75](Gate/Spec/Model.lean#L75), [`pList`, Model.lean:87](Gate/Spec/Model.lean#L87), [`pU16`, Model.lean:70](Gate/Spec/Model.lean#L70), [`encBytes`, Base.lean:238](Gate/Spec/Base.lean#L238), [`encList`, Base.lean:239](Gate/Spec/Base.lean#L239), [`u16`, Base.lean:237](Gate/Spec/Base.lean#L237) | accumulators |
| 7.1 frames, end of input, exit codes | wrapper: [`serve`, Main.lean:11](Main.lean#L11), [`readExact`, Main.lean:5](Main.lean#L5) | trusted shim |
| 7.2 status codes and precedence | [`respond`, Model.lean:209](Gate/Spec/Model.lean#L209), [`respondPath`, Model.lean:127](Gate/Spec/Model.lean#L127), [`respondLex`, Model.lean:142](Gate/Spec/Model.lean#L142), [`respondAgg`, Model.lean:199](Gate/Spec/Model.lean#L199) | - |
| 7.3 caps | [`PathLimits`, Model.lean:108](Gate/Spec/Model.lean#L108), [`LexLimits`, Model.lean:138](Gate/Spec/Model.lean#L138), constants in `respondLex` and `respondAgg` | - |
| 7.4 | [`parsePath`, Model.lean:94](Gate/Spec/Model.lean#L94), verdict bytes at [`ALLOW`, Model.lean:33](Gate/Spec/Model.lean#L33) | - |
| 7.5 | [`respondLex`, Model.lean:142](Gate/Spec/Model.lean#L142) | - |
| 7.6 | [`parseAgg`, Model.lean:193](Gate/Spec/Model.lean#L193), [`verdict`, Model.lean:156](Gate/Spec/Model.lean#L156) | - |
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

## Declarative cross-checks of the specification

| Statement | Theorem |
|---|---|
| `scalars s = some cs` exactly when `s` is the UTF-8 encoding, as Lean's own library defines it, of scalar values `cs` | [`scalars_iff_encoding`, Validation.lean:128](Gate/Proof/Validation.lean#L128) |
| `matchToks` is concatenation of one sequence from each token language, in order | [`matchToks_iff_concat`, Validation.lean:142](Gate/Proof/Validation.lean#L142) |
| the lexer loop never runs out of iterations | [`lexLoop_fuel`, Validation.lean:186](Gate/Proof/Validation.lean#L186) |
| the canonical path of a valid UTF-8 path is valid UTF-8 | [`canonical_valid`, Validation.lean:307](Gate/Proof/Validation.lean#L307) |
| the table is strictly ascending, has no U+0130 and no surrogate | [`table_sorted`, Text.lean:74](Gate/Proof/Text.lean#L74), [`table_excludes`, Text.lean:77](Gate/Proof/Text.lean#L77) |
