# Specification Map (`SPECMAP.md`)

Independent formal specification modules:
- `Gate/Spec/Predicates.lean` (never imports `Gate.Core.*`): list-based RFC 3629 UTF-8 decoder, UTF-16 `UNITS`, frozen-table `LOWER`, `KEY`, `BLANK`, inductive + structurally recursive glob matcher (`SpecMatchesTokens` / `specMatchTokensBool` proved iff), `MATCH`, `ANY`, policy validation, path canonicalization, `PROT`, fuel-based structurally recursive `LEX`, output caps, and list-based wire codecs.
- `Gate/Spec/Model.lean` (never imports `Gate.Core.*`): `EVAL` (`specEvalPathPolicy`), `AggregatePipelineVerdict` (`specAggregatePipelineVerdict`), and complete frame handler (`specHandleFrameList` / `specHandleFrame`).
- `Gate/Spec/Examples.lean` (never imports `Gate.Core.*`): evaluates all 66 printed examples from sections 3, 4, 5.3, 6.2, and 6.4 strictly inside Lean's kernel via `rfl` (zero axioms, zero `native_decide`).

## 1. Clause-by-Clause Mapping (Sections 3 to 7)

| Spec Clause | Prose Requirement | Formal Definition | File & Line |
|---|---|---|---|
| §3 UTF-8 | Strict RFC 3629 UTF-8 decoding (no overlongs, no surrogates, `<= U+10FFFF`) | `specUtf8Decode`, `SpecValidUtf8` | `Gate/Spec/Predicates.lean:15`, `:60` |
| §3 `UNITS(s)` | UTF-16 code unit sequence (BMP 1 unit, supplementary surrogate pair) | `specScalarUnits`, `specUnits` | `Gate/Spec/Predicates.lean:64`, `:72` |
| §3 `LOWER(u)` | Frozen Unicode 15 lowercase table lookup, leaving `U+0130` and surrogates `0xD800..0xDFFF` unchanged | `specLower`, `specLower_eq_list_find?` (proved equal to `unicodeLowerList.find?`) | `Gate/Spec/Predicates.lean:76`, `:95` |
| §3 `KEY(s)` | `LOWER` applied to every code unit of `UNITS(s)` | `specKeyScalars`, `specKey` | `Gate/Spec/Predicates.lean:106`, `:109` |
| §3 `BLANK(s)` | Every scalar is Unicode `White_Space` (all 25 Unicode 15 code points) | `specBlankScalar`, `specIsBlank`, `SpecBlank` | `Gate/Spec/Predicates.lean:113`, `:126`, `:131` |
| §4.1 Glob tokenization | Left-to-right greedy `**` -> `DSTAR`, `*` -> `STAR`, `?` -> `QMARK`, else `LIT(u)` | `specTokenize` | `Gate/Spec/Predicates.lean:137` |
| §4.2 Glob matching | Declarative semantics (`LIT`, `QMARK` 1 unit != `/`, `STAR` 0+ units != `/`, `DSTAR` 0+ units != `LF`) + optional one trailing `LF` | `SpecMatchesTokens`, `specMatchTokensBool`, `specMatchTokensBool_iff`, `SpecMatchKey`, `specMatchKeyBool_iff`, `SpecMatch`, `SpecAny` | `Gate/Spec/Predicates.lean:145`, `:169`, `:212`, `:267`, `:279`, `:306`, `:320` |
| §5.1 Policy validation | Valid UTF-8 across all 6 lists; `safe` entries start with `/`, ASCII printable `0x20..0x7E`, no wildcards `* ? [ ]` | `specIsValidSafeByte`, `SpecValidSafeEntry`, `SpecValidPolicy`, `specIsValidPolicy` | `Gate/Spec/Predicates.lean:333`, `:336`, `:342`, `:350` |
| §5.2 Step 1-3 Path checks | Non-empty starting with `/`, valid UTF-8, no wildcard bytes `* ? [ ]` | `specEvalPathPolicy` | `Gate/Spec/Model.lean:11-21` |
| §5.2 Step 4 Canonicalization | Split on `/`, ignore empty & `.`, pop on `..` (escape root -> `none`), join with `/` (`/` when empty) | `specSplitSlash`, `specStackFold`, `specJoinSlash`, `specCanonicalize` | `Gate/Spec/Predicates.lean:379`, `:383`, `:396`, `:401` |
| §5.2 Step 5 `PROT(s)` | `ANY(protected, s)` and `KEY(s)` not equal to `KEY(e)` for any `e` in `safe` | `SpecProt`, `specProtBool`, `specProtBool_iff` | `Gate/Spec/Predicates.lean:405`, `:410`, `:417` |
| §5.2 Step 6-8 Decision order | Protected check on `c` and raw `p`; allowlist mode (`allow` non-empty -> `DENY_NOT_ALLOWLISTED` / `DENY_RULE` / `ALLOW`); default mode (`globalDeny` or `deny` unless `globalAllowOverride` -> `DENY_DENYLIST` / `ALLOW`) | `specEvalPathPolicy` | `Gate/Spec/Model.lean:22-39` |
| §6.1 Lexer codes | Result codes `0x00`..`0x0F` and detail byte conventions | `LexCode`, `LexCode.toUInt8` | `Gate/Types.lean:51-87` |
| §6.2 Byte-level shell lexer | Single/double quotes, `\"`/`\\` unescape vs `\x` literal vs `\$/\`/newline` errors, `#` comments at token start, `\|` pipeline split, `&` vs `&>/dev/null`, `>/>>`/`&1`/`&2`/`/dev/null` redirections with digit-only FD discard, `~` path expansion at token start or after `=`, forbidden control/metachar bytes | `devNullBytes`, `specIsDigit`, `specIsSpace`, `specIsControl`, `specBound`, `specRedir`, `specLexLoop`, `specLex` | `Gate/Spec/Predicates.lean:440-599` |
| §6.3 Output limits | `<= 64` segments, `<= 256` total tokens | `specTotalTokens`, `SpecSegLimits`, `specCheckSegLimits` | `Gate/Spec/Predicates.lean:600-608` |
| §6.4 Aggregation | Steps 1-4 (UTF-8 -> `INVALID_UTF8`, blank -> `BLANK`, lex error -> `LEX_ERROR` with `SECRET_PATH` on `PATH_EXPANSION` or `rawSecretHit`, empty segs -> `NO_SEGMENTS`, output caps -> `LIMIT_EXCEEDED`, class len mismatch -> `CLASS_COUNT_MISMATCH`); Steps 5-6 (`SECRET` immediate `(DENY, UNKNOWN, SECRET_PATH, k)`, `FORBIDDEN`/`UNKNOWN`, `WRITE_REVERSIBLE`/`WRITE_IRREVERSIBLE`, `READ`) | `specAggClassesLoop`, `specAggClasses`, `specAggregatePipelineVerdict` | `Gate/Spec/Model.lean:42-104` |
| §7.1-7.2 Framing & status codes | Status codes `0x00..0x05`, big-endian `u16`, `bytes`, `list(bytes)`, `list(list(bytes))` | `Status`, `specEncodeU16BE`, `specEncodeBytes`, `specEncodeBytesList`, `specEncodeSegs`, `specReadU8`, `specReadU16BE`, `specReadBytes`, `specReadBytesList` | `Gate/Types.lean:25-39`, `Gate/Spec/Predicates.lean:611-715` |
| §7.3 Input & output caps | `maxFrameBody=65536`, `maxPathLen=4096`, `maxGlobLen=256`, `maxRulesPerList=64`, `maxTotalRules=256`, `maxCmdLen=8192`, `maxClasses=64`, `maxSegments=64`, `maxTotalTokens=256` | `Gate/Types.lean:10-18`, `specCheckPathCaps`, `specCheckSegLimits`, `specHandleFrameList` | `Gate/Types.lean:10-18`, `Gate/Spec/Predicates.lean:358`, `:606`, `Gate/Spec/Model.lean:107-146` |
| §7.4 Opcode `0x01` | Decode `(path, 6 rule lists)`, check caps (`LIMIT_EXCEEDED`), check policy (`BAD_POLICY`), encode `OK + verdict + canon` | `specDecodeOp01`, `specEncodePathOk`, `specHandleFrameList` | `Gate/Spec/Predicates.lean:728`, `:647`, `Gate/Spec/Model.lean:111-122` |
| §7.5 Opcode `0x02` | Decode `cmd`, check `<= 8192`, lex, check output limits, encode `OK + code + detail [+ segs]` | `specDecodeOp02`, `specEncodeLexErr`, `specEncodeLexOk`, `specHandleFrameList` | `Gate/Spec/Predicates.lean:742`, `:650`, `:653`, `Gate/Spec/Model.lean:123-134` |
| §7.6 Opcode `0x03` | Decode `(cmd, rawSecretHit <= 1, classes <= 5)`, check caps, aggregate, encode `OK + 7-byte verdict` (8 bytes total) | `specDecodeOp03`, `specEncodeAggOk`, `specHandleFrameList` | `Gate/Spec/Predicates.lean:747`, `:656`, `Gate/Spec/Model.lean:135-146` |
| §7.2 Unknown opcode | Empty body or opcode not in `{0x01, 0x02, 0x03}` returns `[0x02]` (`UNKNOWN_OPCODE`) | `specHandleFrameList` | `Gate/Spec/Model.lean:109`, `:146` |

## 2. Kernel-Evaluated Printed Examples (`Gate/Spec/Examples.lean`)

All 66 printed examples from the specification are evaluated in Lean's kernel by pure `rfl` (0 axioms; verified in `AXIOMS.txt` and `INVENTORY.tsv`):

- **Section 3 (`LOWER` edge cases — 3 theorems):** `ex_s3_lower_A` (`:19`), `ex_s3_lower_kelvin` (`:20`), `ex_s3_lower_I_dot` (`:21`).
- **Section 4 (Glob matching table — 13 theorems):** `ex_s4_01` through `ex_s4_12b` (`Gate/Spec/Examples.lean:23-35`).
- **Section 5.3 (Path evaluation default & allowlist tables — 19 theorems):** `ex_s53_01` through `ex_s53_15` (`:52-66`) and `ex_s53_allow_01` through `ex_s53_allow_04` (`:68-71`).
- **Section 6.2 (Lexer examples — 29 theorems):** `ex_s62_01` through `ex_s62_25b` (`Gate/Spec/Examples.lean:75-103`).
- **Section 6.4 (Pipeline aggregation examples — 2 theorems):** `ex_s64_01` (`:107`), `ex_s64_02` (`:113`).
