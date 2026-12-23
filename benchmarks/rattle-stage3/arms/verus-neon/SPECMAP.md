# Specification Clause Map and Verified Examples (`verus-neon`)

This document maps every clause of Sections 3 to 7 of `rattle-stage1-spec.md` (v1.2) to its formal Verus specification definition and lists every printed example from Sections 3, 4, 5.3, 6.2, and 6.4 verified directly by Verus on the formal specification (`core/spec_examples.rs`).

## 1. Clause-by-Clause Map (Sections 3 to 7)

| Spec Clause | Prose Requirement | Formal Verus Definition | Location |
| --- | --- | --- | --- |
| §3 Valid UTF-8 | RFC 3629 shortest form, no surrogates U+D800..U+DFFF, no scalar > U+10FFFF | `utf8_decode_step`, `is_valid_utf8_from`, `is_valid_utf8` | `core/spec_primitives.rs:88-191` |
| §3 Units (`UNITS(s)`) | UTF-16 encoding: `c <= 0xFFFF` -> `[c]`; `c > 0xFFFF` -> surrogate pair `(0xD800 + (c-0x10000)>>10, 0xDC00 + (c-0x10000)&0x3FF)` | `scalar_to_units`, `units_from`, `units_spec` | `core/spec_primitives.rs:193-217` |
| §3 Lower (`LOWER(u)`) | U+0130 unchanged, surrogates unchanged, 1,172-row Unicode 15 table (SHA-256 `9a0541cc...`) | `lower_u16`, `lower_chunk_0`..`lower_chunk_5` | `core/unicode_table.rs:8-806` |
| §3 Key (`KEY(s)`) | `UNITS(s)` with `LOWER` applied to every unit | `lower_units_spec`, `key_spec` | `core/spec_primitives.rs:219-225` |
| §3 Blank | Exact 25 Unicode 15 whitespace scalars; empty string blank; U+180E and U+200B not blank | `is_blank_scalar`, `is_blank_from`, `is_blank_spec` | `core/spec_primitives.rs:227-258` |
| §4 Glob tokenize | Left-to-right scan of `KEY(glob)`: `**` -> `DSTAR`, `*` -> `STAR`, `?` -> `QMARK`, else `LIT(u)` | `GlobTok`, `tokenize_units_from`, `tokenize_glob` | `core/spec_primitives.rs:262-290` |
| §4 Token languages | `LIT(u)`, `QMARK` (not `/`), `STAR` (0+ non-`/`), `DSTAR` (0+ non-`LF`) | `in_token_lang`, `match_tokens_concat`, `match_tokens_spec` | `core/spec_primitives.rs:293-337`; equivalence proved in `core/glob.rs:53` (`lemma_match_tokens_equiv`) |
| §4 Match & Any | Rule 1 exact match or Rule 2 one free trailing `LF`; `ANY(list, s)` | `match_glob_key_spec`, `match_glob_spec`, `any_glob_spec` | `core/spec_primitives.rs:339-353` |
| §5.1 Policy inputs | Six lists; every glob valid UTF-8; every `safe` entry bytes `0x20..0x7E` excluding `A..Z` | `PolicySpec`, `is_valid_safe_entry`, `all_valid_utf8`, `all_valid_safe`, `is_valid_policy_spec` | `core/spec_primitives.rs:357-387` |
| §5.2 `PROT(s)` | `KEY(s)` not equal to any `safe` entry (ASCII units) and `ANY(protected, s)` | `ascii_units`, `is_safe_key_spec`, `prot_spec` | `core/spec_primitives.rs:407-417` |
| §5.2 Steps 1-3 | Relative check, UTF-8 check, wildcard bytes `{ * ? [ ] }` | `spec_eval` branches 1-3, `is_wildcard_byte`, `has_wildcard_byte` | `core/spec_l3.rs:9-15`; `core/spec_primitives.rs:419-425` |
| §5.2 Steps 4-5 | Stack canonicalizer splitting on `/`, skipping `""`/`.`, popping `..` (escape -> refusal), joining with `/` | `next_slash`, `split_slashes_from`, `split_slashes`, `stack_process_segs`, `join_slash`, `canonicalize_spec` | `core/spec_primitives.rs:427-508` |
| §5.2 Steps 6-9 | Protected check on both `c` and `p`, allowlist mode (ignores `globalDeny`/`globalAllowOverride`), default denylist mode (`globalAllowOverride` exempts both `globalDeny` and `deny`), final allow | `spec_eval` | `core/spec_l3.rs:9-40` |
| §6.1 `BOUND` and `REDIR` | Boundary `{ SP, TAB, |, EOF }`; `>&digits` (only if `allowFD`), optional `>`, skip SP/TAB, `/dev/null` with bounds check | `bound_spec`, `skip_digits_spec`, `skip_sp_tab_spec`, `is_dev_null_at`, `redir_spec` | `core/spec_primitives.rs:537-590` |
| §6.1 `LEX` state machine & error precedence | Byte-wise lexer with quotes, `\"`/`\\` inside `"`, `$`/`` ` `` expansion in `"`, `&>` redir, `;`, `|`, `>` with digit-only unquoted FD drop, `#`, 10 control bytes, `*`/`?`/`[`/`~` deferred expansion; post-loop order: unterminated quote, empty final stage, path expansion | `LexResultSpec`, `LexStateSpec`, `all_digits_spec`, `end_tok_seg`, `lex_step_spec`, `lex_init_state`, `lex_spec` | `core/spec_primitives.rs:512-770` |
| §6.3-6.4 Aggregation | Steps 1-4 (UTF-8, blank, lex error with `PATH_EXPANSION` or `rawSecretHit` -> `SECRET_PATH`, empty segs -> `NO_SEGMENTS`, output caps -> `LIMIT_EXCEEDED`, class count -> `CLASS_COUNT_MISMATCH`); Steps 5-6 loop (`SECRET` dominates immediately, first `FORBIDDEN`/`UNKNOWN` fixes classification deny, approvals keep irreversible tier and last decisive index, all `READ` -> `ALLOW`) | `spec_agg_loop`, `spec_aggregate` | `core/spec_l3.rs:43-150` |
| §7.1-7.2 Framing & status precedence | `1..=65536` frame body; status precedence `UNKNOWN_OPCODE` -> `MALFORMED` (full structural + enum check) -> `LIMIT_EXCEEDED` (input caps) -> `BAD_POLICY` -> Evaluation (output caps after lex, then `CLASS_COUNT_MISMATCH`) | `spec_handle_frame`, `decode_op01_spec`, `decode_op02_spec`, `decode_op03_spec` | `core/spec_l3.rs:153-216`; `core/spec_primitives.rs:788-933` |
| §7.3 Caps | Frame 65,536; path 4,096; glob 256; total globs 256; safe 32 x 256; cmd 24,576; segs 64; tokens 512; classes 64 | `MAX_*` constants, `op01_within_caps_spec`, `total_tokens_spec`, `lex_within_limits_spec` | `core/spec_primitives.rs:8-16, 392-405, 772-784` |
| §7.4-7.6 Wire encodings | Big-endian `u16` lengths, opcode `0x01`/`0x02`/`0x03` request decode and response encode | `read_u16_spec`, `read_bytes_spec`, `read_list_bytes_spec`, `encode_u16_be_prim`, `encode_seg_prim`, `encode_segs_prim`, `spec_handle_frame` | `core/spec_primitives.rs:788-933`; `core/wire.rs:394, 452-468`; `core/spec_l3.rs:153-216` |

## 2. Printed Specification Examples Proved by Verus (`core/spec_examples.rs`)

Every printed example in Sections 3, 4, 5.3, 6.2, and 6.4 is evaluated directly on the formal specification and proved by Verus (included in the clean evidence build `221 verified, 0 errors`):

| Spec Section | Examples Covered | Prover Proof Function | Location |
| --- | --- | --- | --- |
| §3 Lower & Blank | `'A'->'a'`, `U+212A->'k'`, `U+0130` unchanged, `U+10400` surrogate pair unfolded; empty blank, `U+180E` and `U+200B` non-blank | `example_sec3_lower_and_blank` | `core/spec_examples.rs:198-209` |
| §4 Globs | All 12 table rows (13 checks including empty glob vs `""` and `"\n"`) | `example_sec4_globs` | `core/spec_examples.rs:213-231` |
| §4 Token language equivalence | Formal proof that `match_tokens_spec(toks, u) <==> match_tokens_concat(toks, u)` for all `toks, u` | `lemma_match_tokens_equiv` | `core/glob.rs:53-163` |
| §5.3 Path policy (default mode, rows 1-6) | `/demo/dev/null`, `/DEMO/DEV/NULL`, `/demo/dev/null/`, `/demo/dev/./null`, `/demo/dev/null\n`, `/demo/x/../.demo-keys/../ok` | `example_sec53_default_part1` | `core/spec_examples.rs:296-368` |
| §5.3 Path policy (default mode, rows 7-15) | `/demo/secrets/token.txt`, `/demo/secrets/app/a/b.conf`, `/a//b/./c/`, `/a/..`, `/..`, `demo`, `\xFF`, `/x\xFF`, `/a]` | `example_sec53_default_part2` | `core/spec_examples.rs:370-448` |
| §5.3 Path policy (allowlist mode, all 4 cases) | `/demo/secrets/token.txt`, `/demo/private/x`, `/other`, `/demo/dev/tty` with `allow = ["/demo/**"]` | `example_sec53_allowlist_mode` | `core/spec_examples.rs:450-501` |
| §6.2 Lexer (21 inputs without `>` path) | `a "\\" b`, `a"\q"`, `a"\$"`, `a"b"c '' d`, `""#`, `#a`, `a#b`, `a &>/dev/null`, `a &>&1`, `"a">/dev/null`, `a\|\|b`, `\| a`, `a \|`, `ls * ;`, `ls *\|`, `ls ~`, `a=~`, `'x'~`, `ls \xFF\xFE`, `a\x00b`, `""` | `example_sec62_lexer_no_redir` | `core/spec_examples.rs:505-527` |
| §6.2 Lexer (8 inputs with `>` redirect path) | `cat f 2>/dev/null \| wc`, `a >\t/dev/null`, `a >>/dev/null\|b`, `a >&2`, `a x>/dev/null`, `a 1>2`, `a >/dev/null;`, `2>/dev/null` | `example_sec62_lexer_with_gt` | `core/spec_examples.rs:557-609` |
| §6.4 Aggregation | Both printed examples: `[READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE]` and `[UNKNOWN, WRITE_REVERSIBLE, SECRET]` | `example_sec64_aggregation` | `core/spec_examples.rs:613-632` |
| Gate G7 sanity | Non-vacuity and distinct output rejection on `spec_handle_frame` | `sanity_non_vacuous_and_distinct` | `core/spec_examples.rs:638-657` |
