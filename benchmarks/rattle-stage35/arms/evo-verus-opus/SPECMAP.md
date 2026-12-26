# Clause map: specification v1.2, as changed by steps D1 to D5, to formal definitions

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
| Token languages, `L(T)` (concatenation in token order) | `concat` defs.rs:143 | V: `match_is_concatenation`: `concat(ts, k)` holds iff `k` is the concatenation of one sequence from each token's language (`in_language`, `decomposes`), word for word |
| D1: `T = U ++ [LIT(/), DSTAR]`, `U` not empty; `A(T)` | `has_subtree_root` defs.rs:159, `subtree_root` defs.rs:164, `accepts` defs.rs:169 | V: `match_is_membership`: word for word, with `in_alternatives` for `A(T)`; examples |
| D1: MATCH, one free final LF for the whole match (replaces rules 1 and 2) | `match_key` defs.rs:174 | examples |
| MATCH, ANY | `glob_match` defs.rs:178, `any` defs.rs:183 | V: `any_is_exists` |
| Example table | 13 inputs from 12 rows, plus 2 tokenizer examples; all still in force after D1 | `example_1` to `example_15` |
| D1 example table | 11 rows, through `eval` | `example_74` to `example_84` |
| D1 sentences: `/**` has no prefix, `P/****` gains nothing, an empty match of `U`, `P/` through the full branch | 5 inputs | `example_85` to `example_89` |

## Section 5, path policy

| Clause | Formal definition | Validation |
|---|---|---|
| 5.1 lists | `Policy` defs.rs:191 | |
| 5.1 validity, BAD_POLICY | `each_utf8` defs.rs:675, `safe_entry_ok` defs.rs:680, `policy_ok` defs.rs:685 | tests |
| 5.2 steps 1, 2, order of steps, verdict bytes | `eval` model.rs:9 | examples |
| step 3: the set is `* ? [ ]`; the outer braces are set notation | `wildcard` defs.rs:217, `has_wildcard` defs.rs:221 | V: `wildcard_is_some`; `example_70` to `example_73` |
| step 4 SPLIT | `split` defs.rs:228 | V: `split_is_split` (fields without slash, joining gives `p` back) |
| step 4 stack | `walk_step` defs.rs:244, `walk` defs.rs:257 | examples |
| step 5 JOIN | `join` defs.rs:268, `canon` defs.rs:281 | V: `canon_is_valid` |
| step 6, PROT | `widen` defs.rs:201, `is_safe` defs.rs:207, `prot` defs.rs:213 | examples |
| steps 7 to 9 as replaced by D5 (which supersedes D2): deny, then globalDeny (less its override), then allow | `eval` model.rs:9 | `example_35` to `example_38`, `example_90` to `example_96`, `example_123` to `example_129` |
| 5.3 | 15 rows and the 4 allowlist cases; `example_35` now gives DENY_DENYLIST, superseded by D2 | `example_20` to `example_38` |
| D2 example table | 7 rows, through `eval`; `example_92` now gives DENY_RULE and `example_96` DENY_DENYLIST, superseded by D5 | `example_90` to `example_96` |
| D5 example table | 7 rows, through `eval` | `example_123` to `example_129` |

## Section 6, lexer and aggregation

| Clause | Formal definition | Validation |
|---|---|---|
| 6.1 loop state | `LexState` defs.rs:295, `lex_init` defs.rs:492 | |
| D3: LEX_CONTROL_CHAR at every iteration, before quote and syntax branches | `forbidden` defs.rs:445, `lex_step` defs.rs:450 | V: `lexed_is_clean`: a LEXED command holds no forbidden byte, so no redirection skips one; `example_97` to `example_109`; the tests try all 256 byte values in five positions |
| loop, inside quotes | `step_quoted` defs.rs:378 | examples |
| loop, outside quotes | `step_plain` defs.rs:400, `control` defs.rs:394, `put` defs.rs:373 | examples |
| END | `end_tok` defs.rs:362 | |
| REDIR, BOUND, `/dev/null` | `redir` defs.rs:343, `bound` defs.rs:333, `dev_null` defs.rs:338, `skip_digits`, `skip_blanks` | examples |
| checks after the loop, error precedence | `lex_finish` defs.rs:462 | examples |
| LEX | `lex_run` defs.rs:479, `lex` defs.rs:506 | `lex_step_progress` defs.rs:540: the termination guard is never taken |
| result codes and detail | literals in `lex_step`, `step_quoted`, `step_plain`, `lex_finish` | examples |
| 6.2 table | 29 inputs; `example_51` (`a\x00b`) now gives LEX_CONTROL_CHAR, superseded by D3 | `example_39` to `example_67` |
| 6.3 classes, 6.4 steps 1 to 4 | `aggregate_steps` model.rs:73, `denied` model.rs:45 | tests |
| 6.4 LIMITS | `token_count` defs.rs:552, `lex_within_caps` defs.rs:559 | tests |
| 6.4 steps 5, 6 | `fold_classes` model.rs:50 | `example_68`, `example_69` |
| D4: final rule for rawSecretHit on every return; least SECRET index | `aggregate` model.rs:107, `first_secret` model.rs:96 | V: `first_secret_is_least`; `allow_is_exact` (ALLOW exactly when steps 1 to 4 pass, every class is READ and rawSecretHit is false) |
| D4 example table | 9 rows, through `aggregate` | `example_114` to `example_122` |
| D3 example tables | 13 commands through `lex`, 4 through `aggregate` | `example_97` to `example_113` |

## Section 7, wire protocol

| Clause | Formal definition |
|---|---|
| 7.1 u16, bytes, list | `rd_u16` defs.rs:565, `rd_bytes` defs.rs:569, `rd_items` defs.rs:576, `rd_list` defs.rs:592; `be16` model.rs:127, `enc_bytes` model.rs:131 |
| 7.1 frame length, end of input, exit codes, flush | shim (`shim/main.rs`), tested, not proved |
| 7.1 responses obey the 65,536 limit | V: `response_fits`, `theorem_response_size`; `lex_fields_fit`: no 16-bit field is truncated |
| 7.2 status codes and precedence | `response` model.rs:200, `respond_path` model.rs:151, `respond_lex` model.rs:165, `respond_agg` model.rs:183 |
| 7.3 caps | `path_req_within_caps` defs.rs:658, `agg_req_within_caps` defs.rs:671, 24,576 in `respond_lex`, `lex_within_caps` defs.rs:559 |
| 7.4 | `parse_path` defs.rs:605, `respond_path` |
| 7.5 | `parse_cmd` defs.rs:622, `respond_lex`, `enc_tokens` model.rs:135, `enc_segments` model.rs:141 |
| 7.6 | `parse_agg` defs.rs:636, `respond_agg`, `Verdict` defs.rs:695 |

## Conventions that the prose leaves open

1. An empty frame body cannot arrive (section 7.1). `response` gives it status MALFORMED so that the function is total.
2. KEY is defined by the prose for valid UTF-8 only. `key` gives other strings the empty key. `eval` never uses that case: globs are validated first, the path is validated in step 2, and `canon_is_valid` proves that the canonical path of a valid path is valid.
3. `lex_run` returns the impossible code 0xFF if an iteration did not move forward. `lex_step_progress` proves that every iteration does.
