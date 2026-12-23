# Clause map: specification v1.2 to formal definitions

The formal side is executable Rust under `cfg(any(kani, test))`: `src/defs.rs` (D) holds the notions that the specification names, `src/model.rs` (M) the whole response. Both were written from the prose; the core has a different structure (see the last section).

| Section | Clause | Formal definition |
|---|---|---|
| 3 | Valid UTF-8 (RFC 3629, shortest form, no surrogates, max U+10FFFF) | D `scalar_at` (value, minimum for each length, exclusions), `key` second result, `utf8_and_blank().0` |
| 3 | `UNITS` | D `key` (one unit, or the pair by the printed formula) |
| 3 | `LOWER`: U+0130 and surrogates fixed, table, otherwise unchanged | D `lower_by_table`; `lower` is proved equal to it |
| 3 | `KEY` | D `key` |
| 3 | Blank | D `utf8_and_blank().1` |
| 4 | Tokenize (`**`, `*`, `?`, literal; left to right) | D `matches`, computation of `token` and `double` at glob position `g` |
| 4 | Token languages (`QMARK`, `STAR` exclude `/`; `DSTAR` excludes `LF`) | D `matches` with `Subject::not_slash`, `not_lf` |
| 4 | Match rules 1 and 2, total anchoring | D `Subject::end`, result bit 0 of `matches` |
| 4 | `ANY` | D `Policy::any` |
| 5.1 | Lists, bytes allowed in `safe`, UTF-8 globs | D `Request`, `Policy`, `Request::policy` |
| 5.2 | Steps 1 to 3 | M `eval`, marked 1, 2, 3 |
| 5.2 | Steps 4, 5 (SPLIT, stack, JOIN) | M `canonical` (stack of segment bounds) |
| 5.2 | Step 6, `PROT` | D `Policy::is_safe`, `Policy::prot`; M `eval`, marked 6 |
| 5.2 | Steps 7, 8, 9 | M `eval`, marked 7, 8, 9 |
| 6.1 | `LEX` main loop, error precedence, deferred path expansion | D `lex` (branch order of the pseudocode) |
| 6.1 | `END` | D macro `end!` in `lex` |
| 6.1 | `REDIR`, `BOUND` | D `scans`, `redir`, `bound` |
| 6.1 | Codes and details | D `lex`, fields `code`, `detail` |
| 6.3 | Classes | M `aggregate` |
| 6.4 | Steps 1 to 4 | M `pipeline` |
| 6.4 | Steps 5, 6 | M `aggregate`: first `SECRET`, else first `FORBIDDEN` or `UNKNOWN`, else last approval, else `ALLOW` |
| 7.1 | Integers, `bytes`, `list` | D `u16_at`, `decode_policy`; M `Response`, `put_segments` |
| 7.1 | Frame length, end of input, exit codes | wrapper; tests in `tests/wire.rs` |
| 7.2 | Status codes and precedence | M `respond`, `path_policy`, `lex_command`, `pipeline` (order of the returns) |
| 7.3 | Caps | M `over_caps`, `lex_command`, `pipeline` |
| 7.4 | Opcode `0x01` encoding | D `decode_policy`; M `path_policy` |
| 7.5 | Opcode `0x02` encoding | M `lex_command`, `put_segments` |
| 7.6 | Opcode `0x03` encoding, enum ranges | M `pipeline` |

Section 2 (scope) and section 7.1 (I/O) have no formal counterpart in the core.

## Printed examples evaluated by the prover

| Section | Examples | Harness | Data |
|---|---|---|---|
| 3 | `LOWER` examples (6 units) | `lower_is_the_table` | `examples::LOWER` |
| 4 | 12 table rows, 13 cases (the last row has two inputs) | `examples_match` | `examples::MATCH` |
| 5.3 | 15 table rows and the 4 allowlist cases | `examples_path_policy`, **only in the larger suite `over_limit_full`** (over the time limit); in the claimed suite these are unit tests, and opcode `0x01` is not claimed | `examples::EVAL` |
| 6.2 | 25 table rows, 29 cases | `examples_lex_and_pipeline` | `examples::LEX` |
| 6.4 | 2 aggregation examples | `examples_lex_and_pipeline` | `examples::PIPELINE` |

Each harness asserts the printed result on the formal definition. The unit test `printed_examples` asserts the same results on the core and on the model.

## How core and formal specification differ

| Topic | Core | Formal specification |
|---|---|---|
| UTF-8 | byte automaton with a continuation range | scalar by position, value checks |
| Glob matching | forward position set, one glob byte at a time | backward recursion over glob positions |
| Policy | one pass over the encoded bytes | decoded list of entries |
| Canonicalizer | in place, segments staged behind the stack | stack of segment bounds, then a join |
| Lexer | one-pass automaton for quotes and redirections, output written in place | pseudocode with `REDIR` as a separate function, token table, then encoding |
| Aggregation | running verdict | closed form |

Reading decisions: none of the clauses needed an interpretation beyond the text. An empty frame body cannot reach the core; the core answers `UNKNOWN_OPCODE` if it is called with one.
