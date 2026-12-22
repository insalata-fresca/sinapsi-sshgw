# Equivalent mutation testing, M01 to M12

Run on 22 December 2026 by `claude-sonnet-5-6`. Data: [`mutation-results.json`](mutation-results.json). Mutants: [`../mutations/CATALOG.md`](../mutations/CATALOG.md). The raw logs (`mut-logs/`) are not published.

## Headlines

- **No escapes.** Rust tests caught 36/36. The archived Rattle proofs refused 36/36.
- **M01 to M11 (neutral): a tie.** Rust 33/33 caught; Rattle 33/33 refused and 33/33 forbidden by contract.
- **No mutant escaped Rust tests while a Rattle contract caught it.**
- **The one reverse case is M12 on Neon.** `rust-neon` tests catch it. `rattle-neon` refuses it only because of its proof script: its contract permits exit 2 at a clean end of input, and replacing one proof line and adding one import makes the mutant verify.
- M12 was a targeted probe chosen with knowledge of this gap (see CATALOG.md), not a neutral sample.
- A refusal alone overstates a contract: several Neon refusals (M05, M06, M09, M10) are tactic errors, and M12 shows a tactic-free-looking type mismatch can still be repairable.

## Totals

| Arm | Without M12 (11) | With M12 (12) |
|---|---|---|
| rust-opus | 11/11 caught | 12/12 caught |
| rust-astra | 11/11 caught | 12/12 caught |
| rust-neon | 11/11 caught | 12/12 caught |
| rattle-opus | 11/11 refused, 11/11 forbidden | 12/12 refused, 12/12 forbidden |
| rattle-astra | 11/11 refused, 11/11 forbidden | 12/12 refused, 12/12 forbidden |
| rattle-neon | 11/11 refused, 11/11 forbidden | 12/12 refused, 11/12 forbidden |
| **Rust total** | 33/33 caught | 36/36 caught |
| **Rattle total** | 33/33 refused, 33/33 forbidden by contract | 36/36 refused, 35/36 forbidden by contract |

## Rust matrix

Failing test names; `+n` means n more (full list in the JSON).

| Mutant | rust-opus | rust-astra | rust-neon |
|---|---|---|---|
| M01 raw path unchecked | caught (19s): `path_agrees_with_model_and_keeps_i1`, `path_safe_entry_compares_folded_units` +1 | caught (3s): `policy_examples`, `i1_i2_seeded_paths` | caught (16s): `invariant_i1_protected_dominance_10k`, `section5_3_all_examples_default_mode` |
| M02 canonical path unchecked | caught (16s): `path_agrees_with_model_and_keeps_i1` | caught (3s): `policy_precedence_and_bytes`, `i1_i2_seeded_paths` | caught (14s): `invariant_i1_protected_dominance_10k` |
| M03 deny ignored in allowlist | caught (16s): `path_agrees_with_model_and_keeps_i1`, `path_allowlist_mode` | caught (3s): `policy_examples`, `policy_precedence_and_bytes` | caught (13s): `section5_3_allowlist_mode_examples` |
| M04 allowlist default deny removed | caught (17s): `path_agrees_with_model_and_keeps_i1`, `path_allowlist_mode` | caught (3s): `policy_examples`, `policy_precedence_and_bytes` | caught (15s): `section5_3_allowlist_mode_examples` |
| M05 `*` behaves as `**` | caught (21s): `glob_agrees_with_model`, `glob_derived_from_its_input_matches` +4 | caught (3s): `small_globs_against_partition_search`, `spec_globs` | caught (14s): `section4_all_spec_examples`, `section4_glob_edge_cases` +1 |
| M06 `?` literal | caught (22s): `glob_agrees_with_model`, `glob_derived_from_its_input_matches` +4 | caught (3s): `small_globs_against_partition_search`, `spec_globs` | caught (16s): `section4_all_spec_examples`, `section4_glob_edge_cases` +1 |
| M07 U+0130 folds to i | caught (19s): `glob_agrees_with_model`, `glob_edges` +3 | caught (3s): `pinned_fold`, `spec_globs` | caught (16s): `section3_unicode_lowering`, `section4_all_spec_examples` |
| M08 redirect to file accepted | caught (21s): `aggregate_agrees_with_model_and_keeps_i3_i4`, `lexer_agrees_with_model` +3 | caught (3s): `lexer_errors_and_deferred_expansion`, `redirects_and_boundaries` | caught (17s): `section6_1_lexer_edge_cases`, `section6_2_all_spec_examples` |
| M09 UNKNOWN treated as READ | caught (22s): `aggregate_agrees_with_model_and_keeps_i3_i4`, `aggregate_all_class_triples_match_the_model` +1 | caught (3s): `decisive_index_and_sticky_tier`, `i3_i4_seeded_commands` +1 | caught (16s): `invariant_i3_fail_closed_10k` |
| M10 SECRET skipped after approval | caught (22s): `aggregate_agrees_with_model_and_keeps_i3_i4`, `aggregate_all_class_triples_match_the_model` | caught (3s): `i3_i4_seeded_commands` | caught (13s): `invariant_i4_secret_dominance_10k` |
| M11 opcodes >3 run as 3 | caught (22s): `arbitrary_and_mutated_frames_never_panic`, `large_frames_never_panic` +2 | caught (3s): `malformed_before_caps_and_semantics`, `w1_w2_w4_w5_interactive` | caught (15s): `section7_2_precedence_rules`, `wrapper_w1_to_w5_framing_and_exit_codes` |
| M12 clean EOF exits 2 | caught (19s): `answers_a_stream_and_exits_zero`, `each_response_is_flushed_before_the_next_read` +3 | caught (3s): `w1_w2_w4_w5_interactive`, `w3_bad_length_and_every_truncation` | caught (14s): `wrapper_w1_to_w5_framing_and_exit_codes`, `wrapper_w4_interactive_streaming_flush` |

## Rattle matrix

`archived_proof_outcome` / `contract_permissibility` [evidence level], then the first failing goal or proof site. `unresolved_failure` is `none` in all 36 cells.
K = the kernel checked the unchanged spec on the witness. R = read from the spec text. E = proof repair run.

| Mutant | rattle-opus | rattle-astra | rattle-neon |
|---|---|---|---|
| M01 raw path unchecked | refused / forbidden [K] (9s): `returns` | refused / forbidden [K] (27s): `returns` | refused / forbidden [R] (15s): `returns-then-not-any_glob_match_key-clause-l3_equiv` |
| M02 canonical path unchecked | refused / forbidden [K] (10s): `returns-then-not-any` | refused / forbidden [K] (18s): `returns` | refused / forbidden [R] (15s): `returns-then-not-any_glob_match_key-clause-l3_equiv` |
| M03 deny ignored in allowlist | refused / forbidden [K] (9s): `returns-then-any` | refused / forbidden [K] (29s): `returns-then-denied` | refused / forbidden [R] (9s): `returns-then-any_glob_match_key-clause-i2_allow_iff` |
| M04 allowlist default deny removed | refused / forbidden [K] (9s): `returns-then-not-any` | refused / forbidden [K] (17s): `returns-then-not-allowed-1` | refused / forbidden [R] (10s): `returns-then-not-any_glob_match_key-clause-i2_allow_iff` |
| M05 `*` behaves as `**` | refused / forbidden [K] (11s): `loop-i-preserved-2` | refused / forbidden [K] (27s): `returns-then-t-eq42` | refused / forbidden [K] (9s): `glob/proofs/Lib.antt:65:29` |
| M06 `?` literal | refused / forbidden [K] (9s): `loop-i-preserved-3` | refused / forbidden [K] (20s): `returns-then-t-eq63` | refused / forbidden [K] (7s): `glob/proofs/Lib.antt:89:36` |
| M07 U+0130 folds to i | refused / forbidden [K] (10s): `text/proofs/Lib.antt:64:36` | refused / forbidden [K] (15s): `returns-then-u-eq304` | refused / forbidden [K] (8s): `returns-then-u-eq304` |
| M08 redirect to file accepted | refused / forbidden [K] (15s): `returns-then-not-is_null` | refused / forbidden [K] (15s): `returns-then-at-x` | refused / forbidden [K] (15s): `returns-then-c-eq108-clause-exact` |
| M09 UNKNOWN treated as READ | refused / forbidden [K] (19s): `loop-k-preserved-3` | refused / forbidden [K] (23s): `returns-then-class-eq4` | refused / forbidden [K] (14s): `aggregate/proofs/Lib.antt:55:19` |
| M10 SECRET skipped after approval | refused / forbidden [K] (10s): `loop-k-preserved-3` | refused / forbidden [K] (22s): `returns-then-class-eq5-2` | refused / forbidden [K] (7s): `aggregate/proofs/Lib.antt:61:19` |
| M11 opcodes >3 run as 3 | refused / forbidden [K] (9s): `returns-then-opcode-ge3` | refused / forbidden [K] (27s): `returns-then-wrapping_add-len` | refused / forbidden [K] (12s): `returns-clause-l3_equiv` |
| M12 clean EOF exits 2 | refused / forbidden [R] (10s): `filter/proofs/Lib.antt:112:34` | refused / forbidden [R] (20s): `proofs/Lib.antt:235:57` | refused / **PERMITTED** [E] (14s): `gate_filter/proofs/Lib.antt:217:40` |

## Contradiction per mutant

| Mutant | Witness result |
|---|---|
| M01 | baseline/spec: DENY_PROTECTED b'/demo/ok'; exit 0 ; mutant: ALLOW b'/demo/ok'; exit 0 |
| M02 | baseline/spec: DENY_PROTECTED b'/demo/dev/tty'; exit 0 ; mutant: ALLOW b'/demo/dev/tty'; exit 0 |
| M03 | baseline/spec: DENY_RULE b'/demo/private/x'; exit 0 ; mutant: ALLOW b'/demo/private/x'; exit 0 |
| M04 | baseline/spec: DENY_NOT_ALLOWLISTED b'/other'; exit 0 ; mutant: ALLOW b'/other'; exit 0 |
| M05 | baseline/spec: DENY_DENYLIST b'/demo/a/b'; exit 0 ; mutant: ALLOW b'/demo/a/b'; exit 0 |
| M06 | baseline/spec: DENY_PROTECTED b'/demo/key1'; exit 0 ; mutant: ALLOW b'/demo/key1'; exit 0 |
| M07 | baseline/spec: DENY_DENYLIST b'/\xc4\xb0'; exit 0 ; mutant: ALLOW b'/\xc4\xb0'; exit 0 |
| M08 | baseline/spec: DENY tier=3 kind=2 cause=3 lex=6 decisive=none; exit 0 ; mutant: ALLOW tier=0 kind=0 cause=0 lex=0 decisive=none; exit 0 |
| M09 | baseline/spec: DENY tier=3 kind=2 cause=0 lex=0 decisive=0; exit 0 ; mutant: ALLOW tier=0 kind=0 cause=0 lex=0 decisive=none; exit 0 |
| M10 | baseline/spec: DENY tier=3 kind=1 cause=0 lex=0 decisive=1; exit 0 ; mutant: REQUIRES_APPROVAL tier=1 kind=0 cause=0 lex=0 decisive=0; exit 0 |
| M11 | baseline/spec: UNKNOWN_OPCODE; exit 0 ; mutant: ALLOW tier=0 kind=0 cause=0 lex=0 decisive=none; exit 0 |
| M12 | clean EOF after one valid frame: W2 requires exit 0, mutant exits 2 (responses unchanged) |

## Method

- Offline container without network access, 16 CPUs and 32 GB of memory.
- Rust: `cargo test --release --offline --no-fail-fast`, 180 s limit. `--no-fail-fast` was added so every failing test is listed. After each mutant a release build and `witnesses.py --mutant` confirmed the bug is in the binary: 36/36.
- Rattle: `bazel test //stage1_gate/... --jobs=16` in a copy of the sandbox, 300 s limit. `rattle-astra` and `rattle-neon` have no test targets, so a clean run is exit 4 with `Build completed successfully`; the verdict runs during the build.
- Each arm passed its baseline before and after its mutants (48, 19, 22 Rust tests; baseline binaries 12/12 witnesses). Patches applied with no fuzz; the source hash was checked after each revert.
- Kernel checks have a negative control per arm (a wrong value is rejected).

## Limits and discrepancies

- The `witnesses.py` used in the run (`49bd9e3a...`) did not match the hash that the catalogue recorded at design time (`b0683995...`). Framing and exit-code checks added in review would explain it; this was not verified. The published catalogue gives the hash of the copy used. The patch set hash matched.
- Six cells rest on reading the spec, not on a kernel check: `rattle-neon` M01 to M04 (relational spec), `rattle-opus` and `rattle-astra` M12.
- `rattle-neon` M05 to M07 kernel checks are on the sub-function spec (tokeniser, lowercasing), not on the whole response.
- `rattle-neon` and `rattle-astra` specs take the lowercase table from the program's own constant, so their contracts would not catch a wrong table entry. No mutant here tests that.
- The mutants were not blind to the arms (CATALOG.md), and all 12 are single-site, small defects. A tie here says nothing about defects neither the tests nor the specs anticipated.
- Rust catches that rest on a single failing test: rust-opus M02, rust-astra M10, rust-neon M02, rust-neon M03, rust-neon M04, rust-neon M09, rust-neon M10.
- The first Rattle run was cut by a shell timeout during `rattle-neon` M05. That arm was rerun in full from a clean copy; the other two had finished.
- The Stage 1 sources and the patches were byte-identical (SHA-256) before and after the run.
