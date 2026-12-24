# Assurance Inventory: Stage 4 Blood `v0.0.20`

## Honest Classification (`L1`)

Blood `v0.0.20` is evaluated at **`L1`** (compiled systems baseline with ownership checking, typed capabilities `caps: []` / `caps: [.Stdio]`, checked integer arithmetic, runtime contracts `requires`/`ensures`, and `pkg/verify` property-based testing + finite model checking). This build does **not** claim machine-checked formal proofs (`L2`/`L3`/`L4`).

- **`requires`/`ensures` contracts** are runtime assertions checked even in `--release` builds (`RequiresViolation` / `EnsuresViolation` trap with exit 101; `ensures` is skipped if a function exits via `fail`). Functions called inside contract clauses are statically checked for totality by Blood (`totality_violation` check).
- **`pkg/verify` PBT** (`verify.property`) tests bounded randomized inputs with deterministic seeds and shrinking; it provides empirical assurance, not universal quantification over unbounded inputs.
- **`pkg/verify` finite model checks** (`verify.spec(...).explore(...)`) exhaustively check every reachable state within their explicitly bounded finite state spaces (128+ decision states and 9,331 pipeline class sequences up to length 5).

---

## 1. Runtime Contracts (`requires` / `ensures`) Inventory

All 26 contracted free functions across `core/` and `shim/`:

| File | Line(s) | Function | Kind | Checked Invariant / Spec Clause |
|---|---:|---|---|---|
| `core/unicode_table.blood` | 309–315 | `lower_unit` | `ensures` | §3: `U+0130` unchanged; surrogates `0xD800..=0xDFFF` unchanged; ASCII `A..Z` folds to `a..z`. |
| `core/unicode.blood` | 87–89 | `utf8_to_key` | `requires`, `ensures` | §3: input is valid UTF-8; output UTF-16 unit length `<= bytes.len`. |
| `core/glob.blood` | 18–19 | `tokenize_key` | `ensures` | §4: tokenized glob length `<= key.len`. |
| `core/glob.blood` | 47–49 | `tokenize_glob` | `requires`, `ensures` | §4: valid UTF-8 glob; token count `<= glob_bytes.len`. |
| `core/glob.blood` | 56–57 | `epsilon_close` | `requires` | DP state vector length equals `tokens.len + 1`. |
| `core/glob.blood` | 132–133 | `glob_match` | `requires` | §4: both glob and input are valid UTF-8. |
| `core/path_policy.blood` | 93–94 | `key_matches_any_safe` | `requires` | All `safe` spans are within `body` bounds. |
| `core/path_policy.blood` | 109–110 | `key_matches_any_glob` | `requires` | All glob spans are within `body` bounds and valid UTF-8. |
| `core/path_policy.blood` | 126–127 | `is_protected_key` | `requires` | `safe` and `protected` spans valid and in bounds. |
| `core/path_policy.blood` | 148–158 | `canonicalize_path` | `requires`, `ensures` | §5.2 steps 4–5: input starts with `/`; `.Some(c)` has `1 <= c.len <= path.len`, starts with `/`, and never ends with `/` unless `c == "/"`. |
| `core/path_policy.blood` | 239–259 | `decide_path_verdict` | `ensures` | **I1 (Protected dominance)** (`prot_c \|\| prot_p ==> DENY_PROTECTED && != ALLOW`, `ALLOW ==> !prot_c && !prot_p`) plus exact §5.2 steps 6–9 allowlist and default denylist rules. |
| `core/path_policy.blood` | 279–287 | `decide_path_verdict_monotone` | `requires`, `ensures` | **I2 (Deny monotonicity)**: tightening `prot_c`, `prot_p`, `in_deny`, or `in_gdeny` preserves `stricter == ALLOW ==> base == ALLOW`. |
| `core/path_policy.blood` | 295–320 | `eval_path_policy` | `requires`, `ensures` | §5.1–5.2: all policy lists valid; verdict in `0x00..=0x08`; refusal verdicts (`0x01..=0x04`) return empty canonical; non-refusals return normalized canonical `1 <= len <= path.len` starting with `/`; `ALLOW` implies absolute valid UTF-8 path (I1 discharged through `decide_path_verdict`). |
| `core/lexer.blood` | 57–58 | `is_redir_bound` | `requires` | Index `j <= c.len`. |
| `core/lexer.blood` | 88–95 | `parse_redir` | `requires`, `ensures` | §6.1 `REDIR`: `c[s] == '>'`; `.Some(j)` satisfies `s < j <= c.len`. |
| `core/lexer.blood` | 158–167 | `lex_command` | `ensures` | §6.1: every `.Lexed` segment is non-empty; `.Err` code in `0x01..=0x0B`; `detail == 0x00` unless `DQUOTE_EXPANSION` or `CONTROL`. |
| `core/pipeline.blood` | 89–108 | `aggregate_classes` | `requires`, `ensures` | **I3 (Fail closed)** (`ALLOW ==> all READ`, `tier == READ`, `denyKind == NONE`, `decisive == 0xFFFF`) and **I4 (Secret dominance)** (`any SECRET ==> DENY`, `tier == UNKNOWN`, `denyKind == SECRET_PATH`, `decisive` points to a `SECRET` segment). |
| `core/pipeline.blood` | 168–189 | `aggregate_pipeline` | `requires`, `ensures` | **I3 (Fail closed)** (`ALLOW ==> cause == AGGREGATED && valid UTF-8 && !blank && non-empty all-READ classes`) and **I4 (Secret dominance)** (`cause == AGGREGATED && any SECRET ==> DENY && SECRET_PATH`), plus field bounds and `lex_code == 0` when `cause != LEX_ERROR`. |
| `core/wire.blood` | 25–26 | `read_u8` | `requires` | Cursor `pos <= buf.len`. |
| `core/wire.blood` | 36–37 | `read_u16_be` | `requires` | Cursor `pos <= buf.len`. |
| `core/wire.blood` | 48–49 | `read_bytes_span` | `requires` | Cursor `pos <= buf.len`. |
| `core/wire.blood` | 60–61 | `read_list_spans` | `requires` | Cursor `pos <= buf.len`. |
| `core/wire.blood` | 90–92 | `error_response` | `requires`, `ensures` | §7.2: non-`OK` status in `0x01..=0x05`; response is exactly 1 byte (empty payload). |
| `core/wire.blood` | 97–105 | `handle_op_path_policy` | `requires`, `ensures` | §7.1–7.4: body in `1..=65536`; response in `1..=65536`; status `<= 0x05`; non-`OK` has 0 payload bytes; `OK` has `>= 4` bytes. |
| `core/wire.blood` | 172–180 | `handle_op_lex_command` | `requires`, `ensures` | §7.1–7.5: body in `1..=65536`; response in `1..=65536`; status `<= 0x05`; non-`OK` has 0 payload bytes; `OK` has `>= 3` bytes. |
| `core/wire.blood` | 224–232 | `handle_op_aggregate_pipeline` | `requires`, `ensures` | §7.1–7.6: body in `1..=65536`; response in `1..=65536`; status `<= 0x05`; non-`OK` has 0 payload bytes; `OK` is exactly 8 bytes. |
| `core/wire.blood` | 273–280 | `handle_frame` | `requires`, `ensures` | §7.1–7.2: top-level pure wire entry; body and response in `1..=65536`; status `<= 0x05`; non-`OK` has empty payload. |
| `shim/main.blood` | 6–7 | `decode_u32_be` | `requires` | Header slice has at least 4 bytes from `pos`. |

---

## 2. `pkg/verify` Property-Based Tests (9 properties, 6,300 trials total)

| Package / File | Test Name | Seed | Trials | Property Verified |
|---|---|---:|---:|---|
| `core/verify_pbt_tests.blood` | `pbt utf8 validator matches std.bytes.is_valid_utf8` | `1001` | 1,000 | Differential check: `core.is_valid_utf8` matches `std.bytes.is_valid_utf8` over biased 1–4 byte sequences. |
| `core/verify_pbt_tests.blood` | `pbt glob DP matches independent recursive reference oracle` | `2002` | 600 | Differential check: linear-space DP `glob_match` matches independent recursive reference matcher (`ref_glob_match`). |
| `core/verify_pbt_tests.blood` | `pbt glob trailing LF rule2 and ASCII case-folding symmetry` | `2003` | 500 | §4 case-folding symmetry and Rule 2 (one trailing `LF` is free). |
| `core/verify_pbt_tests.blood` | `pbt canonicalize_path is idempotent and normalized` | `3003` | 500 | §5.2 canonicalizer idempotence (`canon(canon(p)) == canon(p)`) and absence of `//`. |
| `core/verify_pbt_tests.blood` | `pbt I1 protected dominance holds regardless of allow or override` | `4001` | 500 | **I1** end-to-end on opcode `0x01` wire frames with `allow = ["**"]` and `globalAllowOverride = ["**"]`. |
| `core/verify_pbt_tests.blood` | `pbt I2 deny monotonicity on appending to protected, deny, or globalDeny` | `4002` | 500 | **I2** end-to-end on opcode `0x01`: appending random globs to `protected`/`deny`/`globalDeny` never turns non-`ALLOW` into `ALLOW`. |
| `core/verify_pbt_tests.blood` | `pbt lexer totality, non-empty segments, and token length conservation` | `6001` | 1,000 | §6.1 lexer totality, non-empty segments, total token bytes `<= cmd.len`, detail byte rules. |
| `core/verify_pbt_tests.blood` | `pbt I3 fail-closed and I4 secret dominance on aggregate_pipeline` | `6401` | 1,000 | **I3** (`ALLOW` iff valid UTF-8, non-blank, non-empty `LEXED`, all-`READ`) and **I4** (`AGGREGATED` + any `SECRET` ==> `DENY`/`SECRET_PATH`). |
| `core/verify_pbt_tests.blood` | `pbt wire handle_frame deterministic and total on arbitrary and max-size frames` | `7001` | 1,000 | `G9` + determinism on arbitrary random frames including 65,536-byte max frames. |
| `shim/shim_tests.blood` | `pbt W1..W5 shim framing under random multi-frame streams and arbitrary chunk boundaries` | `8001` | 200 | **W1..W5** over random multi-frame streams split into arbitrary chunk sizes (`1..=17` bytes) via deterministic `MockStdio`. |

---

## 3. `pkg/verify` Exhaustive Finite Model Checks (2 models)

| File | Test Name | Model | Explored States | Exhausted | Properties Proved on Model |
|---|---|---|---:|:---:|---|
| `core/verify_model_tests.blood` | `model check path decision space exhaustively proves I1 and I2` | `PathDecisionModel` | `>= 128` (all 128 initial flag states + all monotone tightenings) | Yes (`.Proved`) | **I1** (`Protected dominance`) and **I2** (`Deny monotonicity`) over the complete 7-bit boolean decision space. |
| `core/verify_model_tests.blood` | `model check pipeline aggregation exhaustively proves I3 and I4 up to length 5` | `PipelineAggModel` | `9,331` (`1 + 6 + 36 + 216 + 1,296 + 7,776`) | Yes (`.Proved`) | **I3** (`ALLOW` iff all `READ`), **I4** (first `SECRET` dominates), first classification deny, last approval & irreversible tier upgrade for all pipelines of length `1..=5`. |

---

## 4. Deterministic Unit Tests (`core`, 11 tests) & Mandatory Wrapper Tests (`shim`, 5 tests + 1 PBT)

### `core/unit_tests.blood` (11 unit tests)
1. `section3 lower_unit special cases and boundaries`: ASCII, Kelvin `U+212A`, `U+0130`, all 2,048 surrogates `0xD800..=0xDFFF`, supplementary `U+10400`, fullwidth.
2. `section3 utf8 validation RFC 3629 edge cases`: valid 1..4-byte boundary scalars; overlongs, surrogates, `> U+10FFFF`, truncated and stray continuations.
3. `section3 blank predicate all 25 whitespace scalars and exclusions`: empty string, all 25 whitespace scalars, and non-blank `U+180E` / `U+200B`.
4. `section4 glob printed examples and tokenizer rules`: all 12 printed §4 examples, `***` (`DSTAR STAR`), `****` (`DSTAR DSTAR`), and `[` `]` `\` literals.
5. `section5_3 path policy default mode and allowlist mode examples`: all 15 default-mode + 4 allowlist-mode examples in §5.3 plus `globalAllowOverride` over `deny`.
6. `section6_2 lexer printed examples and all error codes`: all printed §6.2 examples and error codes `0x01..=0x0B` + error precedence.
7. `section6_2 all 10 control bytes and ] literal in lexer`: every byte in `< ( ) { } \` $ \ LF CR` and `]` literal.
8. `section6_4 aggregation examples and edge cases`: all §6.4 examples (`ALLOW`, `REQUIRES_APPROVAL`, `DENY`, `INVALID_UTF8`, `BLANK`, `LEX_ERROR`, `NO_SEGMENTS`).
9. `section7 wire precedence and exact cap boundaries`: `UNKNOWN_OPCODE` > `MALFORMED` > `LIMIT_EXCEEDED` (input) > `BAD_POLICY` > eval > `LIMIT_EXCEEDED` (output: 65 segs / 513 tokens) > `CLASS_COUNT_MISMATCH`; exact caps 4096/4097, 24576/24577, 64/65, 512/513.
10. `section7 glob count/length, safe count/length, and BAD_POLICY boundaries`: exact caps 256/257 globs, 32/33 safe entries, invalid UTF-8 glob, `0x1F`/`0x7F` safe bytes.
11. `section8 I2 decide_path_verdict_monotone contract exercised exhaustively`: invokes `decide_path_verdict_monotone` over all 128 × 4 monotone flag pairs.

### `shim/shim_tests.blood` (6 tests covering `W1`..`W5`)
1. `W2 clean EOF at empty stream exits 0 with empty stdout and stderr`
2. `W1 W2 W4 W5 byte-at-a-time and multi-frame chunks preserve exact framed core output`
3. `W3 malformed lengths (0, 65537, u32 max) and truncated header/body exit 2 with no response`
4. `W3 I/O errors on read_in or write_out exit 2 with empty stderr`
5. `W1 W3 exact max frame body 65536 succeeds cleanly across chunks`
6. `pbt W1..W5 shim framing under random multi-frame streams and arbitrary chunk boundaries` (200 `pkg/verify` trials)

All 22 `core` tests and 6 `shim` tests appear in `blood test --list core` and `blood test --list shim` and pass with `failed=0, refused=0, skipped=0`.
