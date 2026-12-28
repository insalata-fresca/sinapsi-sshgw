# Commands Module Report (Rattle)

## Levels Reached & Gaps
- **L0, L1, L2:** **Proved** for every input (`wire` & `eval` `#![total]`, `commands` `#![never_panics]`, O3 `whole_program = True` verdict passed).
- **L3 (exact spec):** **Partially proved**: proved for `arg_fits` (Sec. 3.1), path candidate extraction & `RECURSIVE` marking (Sec. 4.5), all 12 walk/lookup/state helpers + `merge_args`, `encode_ok`/`encode_error` (Sec. 7.2), and framing (Sec. 7.1). Full wire decoder (`scan_payload`/`parse_request`) and `eval_stage` error-code equivalence are **tested, not proved**.
- **L4 Promises (11/12 proved for every input, 1/12 tested):**
  - **P1** (valid chain, verbDirs, used options, `arg_fits_spec`, every word accounted for): **Proved** on `eval::eval_stage` -> `eval::process_request` -> `commands::main`.
  - **P2** (exact max effect of chain & used options): **Proved** on `eval::eval_stage` -> `process_request` -> `main`.
  - **P3** (exact Sec. 4.5 candidates, sorted `(word, offset)`, in-bounds, non-empty): **Proved** on `eval::eval_stage` -> `process_request` -> `main`.
  - **P4** (smaller table never allows more): **Tested, not proved** on `eval_stage`. Monotonicity `p4_monotonic` is proved for a pure model `eval_non_unknown` (`eval/proofs/P4.antt`), but connecting `eval_stage`'s 18 early `UNKNOWN` returns was stopped to respect the time budget; 500 random shrinking pairs (507 non-UNKNOWN entries) pass differential testing.
  - **P5** (no `SENDS` after pipe): **Proved** on `eval::eval_stage` -> `process_request` -> `main`.
  - **P6** (bounded walks: `PIPE_STDIN`+pipe+no target, or no `FOLLOWS`+target+all targets marked `RECURSIVE`): **Proved** on `eval::eval_stage` -> `process_request` -> `main`.
  - **P7** (total, panic-free, deterministic, valid `CoreResponse` `<= 5235` bytes, 1 entry/stage): **Proved** on `eval::process_request` (with `wire::decode_request`/`encode_ok`/`encode_error`, `eval::eval_stage`) -> `commands::main`.
  - **W1–W5** (4-byte BE32 length + body, clean EOF exit 0, bad length/truncation exit 2 with no response, IO error exit 1, per-frame ordered output, unchanged core body/response): **Proved** on `commands::main` (with `read_header`, `read_body`, `write_all_fd`, `decode_u32_be`, `frame_response`) via `always io { Own OnCourse io.log }` and `ensures io { Exits result (all_calls io.log) }`.

## Whole-Program Check & Per-Function Status (59/59 Checked)
- **Whole-program verdict (`//commands:commands`, O3):** **PASSED.** Zero `#[unconfined]`, zero axioms, zero `proved = False`, zero skipped/timed-out proofs, zero foreign code.
- `wire` (24/24 checked, `#![total]`): `bytes_eq`, `path_eq`, `read_u8`, `read_u16`, `skip_bytes`, `read_bytes`, `scan_arg`, `scan_payload`, `parse_arg`, `parse_request`, `is_visible`, `is_ascii_alnum`, `is_opt_name_char`, `valid_verb_dir`, `valid_node_path_word`, `valid_option_name`, `valid_arg`, `valid_opt`, `validate_table`, `validate_stages`, `decode_request`, `push_u16`, `encode_error`, `encode_ok`.
- `eval` (29/29 checked, `#![total]`): `unknown_entry`, `forbidden_entry`, `to_u16_sat`, `is_single_dash`, `is_double_dash`, `is_option_like`, `scheme_eq_lower`, `is_url_byte`, `is_host_byte`, `arg_fits`, `find_last_slash`, `find_first_eq`, `verb_dir_matches`, `find_verb_node`, `path_matches_sub`, `find_sub_node`, `find_long_opt`, `find_short_opt`, `record_node_state`, `record_opt_state`, `reset_used`, `take_separate_value`, `parse_long_option`, `parse_cluster_option`, `contains_byte`, `collect_arg_cands`, `merge_args`, `eval_stage`, `process_request`.
- `commands` (6/6 checked, `#![never_panics]`): `read_header`, `read_body`, `write_all_fd`, `decode_u32_be`, `frame_response`, `main`.

## Trusted Base
Rattle compiler/MIR/x86-64 backend, AnTT proof kernel, Rattle `core`/`alloc`/`std` runtime, `Rattle.std.specs.System.Io` Linux `read(0)`/`write(1)` stream model, and the Linux kernel/CPU.

## Tests, Planted Bugs & Measurements
- **Tests (`check.sh`):** All 128 Sec. 9.2, 10 Sec. 9.3, 11 Sec. 9.4, Sec. 9.5 framing cases, 200 fuzz frames (`spec_test.py`); 40 exact Sec. 7.4 limit & Sec. 3.2 bad-table edge cases, 1,500 random multi-stage differential tests vs independent Python oracle (21/22 codes hit), 500 P4 shrinking pairs, W1–W5 1-byte-read & per-frame-flush tests (`diff_test.py`).
- **Planted bugs (4/4 caught by Rattle proofs):** omitting `SENDS_AFTER_PIPE` (P5), omitting `FOLLOWS_LINKS` (P6), dropping `PF_RECURSIVE` (P3/P6), and accepting `frame_len == 0` (W3) all failed `bazel build` at theorem checking.
- **Size & speed:** `out/commands` = 182,936 B (179 KiB static-pie x86-64 ELF); 2,000 multi-stage frames (1.5 MiB) in 21–25 ms = ~80–97k frames/s (~59–72 MiB/s).
- **LOC:** 2,369 code (`.rt`), 979 specs (`.antt`, incl. 387 P4 model), 4,850 proofs (`.antt`, incl. 1,147 P4 model), 2,056 tests (`.py`).
- **Time (UTC, 152 min total):** reading 4m, code 9m, proof 122m, tests 13m, report/final verify 4m (details in `LEDGER.tsv`).
