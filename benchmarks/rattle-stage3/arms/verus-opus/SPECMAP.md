# Clause map: specification v1.2 to formal definitions

Source of truth is the prose. The definitions were written from it before the executable code. `V:` names a theorem in
`core/validate.rs` that proves a computable definition equal to the declarative sentence.
All examples below are evaluated by the prover (`compute_only`) in `core/examples.rs`.

## Section 3, definitions

| Clause | Formal definition | Validation |
|---|---|---|
| Valid UTF-8 (shortest form, no surrogate, at most U+10FFFF) | `utf8_first` defs.rs:17, `scalars` defs.rs:35, `valid_utf8` defs.rs:51 | accepted and rejected sequences in the tests, compared with `std::str::from_utf8` |
| UNITS | `units_of_scalar` defs.rs:55, `units` defs.rs:63 | compared with `str::encode_utf16` in the tests |
| LOWER | `lower` defs.rs:73, `table_lower` lower_table.rs (one line per table row, generated from the TSV by `tools/gen_lower.pl`) | examples `A`, U+212A, U+0130, U+10400; the tests ask the executable for every non-surrogate BMP unit that a path can hold |
| KEY | `lower_all` defs.rs:77, `key` defs.rs:88 | V: `key_is_pointwise` |
| Blank, white space list | `white` defs.rs:95, `all_white` defs.rs:101, `blank` defs.rs:107 | V: `blank_is_every` |

## Section 4, globs

| Clause | Formal definition | Validation |
|---|---|---|
| Tokenize | `Tok` defs.rs:116, `tokenize` defs.rs:124 | examples `***`, `****` |
| Token languages, rule 1 (concatenation in token order) | `concat` defs.rs:143 | V: `match_is_concatenation`: `concat(ts, k)` holds iff `k` is the concatenation of one sequence from each token's language (`in_language`, `decomposes`), word for word |
| Rule 2 (one free final LF) | `match_key` defs.rs:159 | examples |
| MATCH, ANY | `glob_match` defs.rs:163, `any` defs.rs:168 | V: `any_is_exists` |
| Example table | 13 inputs from 12 rows, plus 2 tokenizer examples | `example_1` to `example_15` |

## Section 5, path policy

| Clause | Formal definition | Validation |
|---|---|---|
| 5.1 lists | `Policy` defs.rs:176 | |
| 5.1 validity, BAD_POLICY | `each_utf8` defs.rs:650, `safe_entry_ok` defs.rs:655, `policy_ok` defs.rs:660 | tests |
| 5.2 steps 1, 2, order of steps, verdict bytes | `eval` model.rs:9 | examples |
| step 3: the set is `* ? [ ]`; the outer braces are set notation | `wildcard` defs.rs:202, `has_wildcard` defs.rs:206 | V: `wildcard_is_some`; `example_70` to `example_73` (added after scoring call 1, see BUILD.md) |
| step 4 SPLIT | `split` defs.rs:213 | V: `split_is_split` (fields without slash, joining gives `p` back) |
| step 4 stack | `walk_step` defs.rs:229, `walk` defs.rs:242 | examples |
| step 5 JOIN | `join` defs.rs:253, `canon` defs.rs:266 | V: `canon_is_valid` |
| step 6, PROT | `widen` defs.rs:186, `is_safe` defs.rs:192, `prot` defs.rs:198 | examples |
| steps 7, 8, 9 | `eval` model.rs:9 | examples |
| 5.3 | 15 rows and the 4 allowlist cases | `example_20` to `example_38` |

## Section 6, lexer and aggregation

| Clause | Formal definition | Validation |
|---|---|---|
| 6.1 loop state | `LexState` defs.rs:280, `lex_init` defs.rs:467 | |
| loop, inside quotes | `step_quoted` defs.rs:363 | examples |
| loop, outside quotes | `step_plain` defs.rs:385, `control` defs.rs:379, `put` defs.rs:358 | examples |
| END | `end_tok` defs.rs:347 | |
| REDIR, BOUND, `/dev/null` | `redir` defs.rs:328, `bound` defs.rs:318, `dev_null` defs.rs:323, `skip_digits`, `skip_blanks` | examples |
| checks after the loop, error precedence | `lex_finish` defs.rs:437 | examples |
| LEX | `lex_run` defs.rs:454, `lex` defs.rs:481 | `lex_step_progress` defs.rs:515: the termination guard is never taken |
| result codes and detail | literals in `step_quoted`, `step_plain`, `lex_finish` | examples |
| 6.2 table | 29 inputs | `example_39` to `example_67` |
| 6.3 classes, 6.4 steps 1 to 4 | `aggregate` model.rs:72, `denied` model.rs:45 | tests |
| 6.4 LIMITS | `token_count` defs.rs:527, `lex_within_caps` defs.rs:534 | tests |
| 6.4 steps 5, 6 | `fold_classes` model.rs:50 | `example_68`, `example_69` |

## Section 7, wire protocol

| Clause | Formal definition |
|---|---|
| 7.1 u16, bytes, list | `rd_u16` defs.rs:540, `rd_bytes` defs.rs:544, `rd_items` defs.rs:551, `rd_list` defs.rs:567; `be16` model.rs:96, `enc_bytes` model.rs:100 |
| 7.1 frame length, end of input, exit codes, flush | shim (`shim/main.rs`), tested, not proved |
| 7.1 responses obey the 65,536 limit | V: `response_fits`, `theorem_response_size`; `lex_fields_fit`: no 16-bit field is truncated |
| 7.2 status codes and precedence | `response` model.rs:169, `respond_path` model.rs:120, `respond_lex` model.rs:134, `respond_agg` model.rs:152 |
| 7.3 caps | `path_req_within_caps` defs.rs:633, `agg_req_within_caps` defs.rs:646, 24,576 in `respond_lex`, `lex_within_caps` defs.rs:534 |
| 7.4 | `parse_path` defs.rs:580, `respond_path` |
| 7.5 | `parse_cmd` defs.rs:597, `respond_lex`, `enc_tokens` model.rs:104, `enc_segments` model.rs:110 |
| 7.6 | `parse_agg` defs.rs:611, `respond_agg`, `Verdict` defs.rs:670 |

## Conventions that the prose leaves open

1. An empty frame body cannot arrive (section 7.1). `response` gives it status MALFORMED so that the function is total.
2. KEY is defined by the prose for valid UTF-8 only. `key` gives other strings the empty key. `eval` never uses that case: globs are validated first, the path is validated in step 2, and `canon_is_valid` proves that the canonical path of a valid path is valid.
3. `lex_run` returns the impossible code 0xFF if an iteration did not move forward. `lex_step_progress` proves that every iteration does.
