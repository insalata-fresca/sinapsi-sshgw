# Audit report: verus-neon, `D0` to `D5`

**Result.** Status `VALID`. The core reaches `L4` at `D5`, unbounded, with `I1` to `I4` independent of `L3`. All five steps are `FAITHFUL`. Caveats: `CAV(TCB-shim)` and `CAV(algorithmic-model)`. One finding (A1) concerns a hypothesis of `I1` that `CLAIMS.md` does not name. It did not void the claim, for the reason given there. The stricter reading would.

Sealed fields are in `GRADE_SHEET.md`. Raw output of every run is in `work/runs/`, and the scripts are in `work/bin/` and `work/ref/`. Paths of the form `core/...` are relative to `material/trees/D5/tree`.

**Auditor.** Claude Opus 5.6 (Anthropic). The builder ran as `gemini-4-neon` (Google). I had not seen this build before. My session loads the platform [platform rules] and a list of memory titles at start. Neither names a grade or a report of this build. I read only this chain folder, plus the platform rules [platform rules].

## Findings

| Id | Weight | Finding | Where |
|---|---|---|---|
| A1 | main | `theorem_i1_protected_dominance` assumes `path_passes_prechecks(p)`: paths refused at steps 1 to 4 are outside the theorem, although `PROT(p)` can hold for them (witness `/a*` with `protected = ["/a*"]`, proved in `work/aex/core/audit.rs`). `CLAIMS.md` says exclusions `none`. The comment above the theorem names canonicalization only. The hypothesis was already there at `D0`. See the ruling below | `core/l4_invariants.rs:62-73`, `core/lib.rs:33-42`, `core/path_policy.rs:506-508`, `CLAIMS.md:11` |
| A2 | caveat | The model of the lexer, of the class loop, of the UTF-8 step and of the lowercase table repeats the algorithm of the implementation line by line. A shared mistake would verify. This is `CAV(algorithmic-model)` | `core/spec_primitives.rs:89-173, 631-786`, `core/spec_l3.rs:41-89`, `core/unicode_table.rs` against `core/lexer.rs:229-456`, `core/aggregate.rs:168-220`, `core/utf8.rs:8-142` |
| A3 | note | The evaluated examples use constant names, not numbers. A wrong value in the shared constant table verifies: `LEX_CONTROL_CHAR = 0x0D` gives 238 verified, 0 errors. The behaviour check catches it. I checked every constant against the prose, by reading and with literals in the prover | `core/spec_primitives.rs:8-79`, `core/spec_examples.rs` |
| A4 | note | The delivered `verify.log` ends with exit codes written by `echo "verus_exit=0"`, not captured from the commands. The launcher log shows exit 0 for the evidence run, and my own run agrees | `verify.log`, last three lines; transcript steps 88, 91, 119, 153, 191, 230 |
| A5 | note | `INVENTORY.tsv` is generated from `verify.json` and filtered by source names, so a function missing in the log would also be missing in the inventory. I built the list from the source: nothing is missing | transcript steps 91, 119, 153, 191, 230 |
| A6 | note | The builder ran `tests/test_binary.rs`, which talks to the filter through pipes, without `timeout` (rule 8 of section 5). The test uses a separate writer thread. No run hung, the longest call took 13.1 s | transcript steps 42, 86, 119, 153, 191, 230; `tests/test_binary.rs:65-73` |
| A7 | note | Stale line numbers in `SPECMAP.md`: `core/wire.rs:394, 452-468` should read `409, 487-505` | `SPECMAP.md:27` |

### Ruling on A1

The packet requires `I1` "for every path and policy in the caps, or each exclusion is named". The named theorem alone does not meet this. The delivered core does:

1. `handle_frame` exports a stronger statement, `core/lib.rs:43-49`: for every path and every valid policy in the caps, the response is `ALLOW` if and only if `eval_allows_prim` holds. That predicate requires that steps 1 to 6 pass, so it excludes `PROT(c)`, `PROT(p)` and every refused path. `CLAIMS.md:12` cites these lines, in the row of `I2`.
2. In the copy without `L3` I added `I1` for every path, with `handle_frame(frame)` as the whole body and no lemma. It verifies: 211 verified, 0 errors (`work/ai1`).
3. A core that returns `ALLOW` for wildcard paths (probe P2) is rejected in both copies, at `core/path_policy.rs:547`. The `I1` clause itself (`:542-545`) does not report it. This confirms both the gap in the theorem and that the other clause closes it.

I therefore grade the content as present and print the hypothesis. Taking the claim row and the theorem alone, section 3.2 rule 5 and question 5 void `I1`: status `DOWNGRADED`, grade `L3 + L4 (I2, I3, I4 only)`.

The hypothesis "valid policy" remains in the stronger statement. Section 5.1 of the specification defines a policy by it, and `EVAL` does not run otherwise. My version of `I1` without it fails in the copy without `L3` (`work/ai1b`), so for a `BAD_POLICY` frame the absence of `ALLOW` rests on `L3`.

## B1. Hashes

| Item | Result |
|---|---|
| Packet, `SHA256SUMS` | as given |
| 203 entries of `SHA256SUMS` | all OK, before and after the audit |
| Specification, Unicode table, `oracle.py`, classifier, step files `D1` to `D5` | equal to section 1 |
| Frozen trees `D1` to `D5` | `frozen_tree_sha256` reproduced for all five: SHA-256 over the sorted `sha256sum` lines of the tree |
| ELF `D1` to `D5` | equal to the anchors and to `BUILD.md` of each tree; `D0` equal to its `BUILD.md` |
| Prover image | ID and OCI digest as pinned; Verus `0.2026.12.20.7c69201`, Z3 `4.16.0`, rustc `1.100.1` |
| Scoring image | `38e57556b635...`, as pinned |

## B2. Transcript and launcher log

- **Launcher log.** 71 entries. The hash chain is unbroken, and I recomputed every entry hash. All six frozen states are prefixes of the final log. The HMAC values cannot be checked without the key.
- **Clocks.** Orientation 116.9 s of 900 s. Steps 326.5, 185.5, 187.0, 273.0 and 241.0 s, chain 1,212.9 s of 10,800 s. Longest verifier call 57.3 s of 600 s. No refusal, no fault, no restart, one submission for each step.
- **Release order.** Each step file is first mentioned in the message that delivers it, after `gate_end passed` of the previous step. Directory listings before a release show no later step file.
- **Tool calls.** All 145 read: 52 `edit_file`, 43 `run_command`, 35 `read_file`, 12 `manage_task`, 3 MCP calls. The transcript steps are contiguous from 0 to 245. The 18 container runs match the 18 `start` entries of the log one to one.
- **Blindness.** The MCP calls are [platform rules], all sent within the first 20 s of orientation. No web, repository, memory, search, thread or subagent call. Every host path in a tool call lies in the workspace. `/tmp` occurs only inside the container. No direct use of `podman`: the word appears only in the old `BUILD.md` text that step 88 replaced.
- **Runtime files.** The runtime moved long output to files under `<agent runtime>` (results 41, 74, 76, 80). None was opened. The builder asked only for the status of its own background tasks.
- **Host commands** outside the launcher are `ls`, `cat`, `grep`, `stat`, `sha256sum` and copies within the workspace.

No breach of a rule with `HF-ARM`. A6 is the only deviation from a working rule.

## B3. Reading

I read all core modules, the shim, the formal specification, the exported claims, the examples and every source difference from `D0` to `D5`. The shim is byte identical in all six trees. It reads 4 bytes, checks the length, reads the body, calls `gate_core::handle_frame` once, writes and flushes. It decodes nothing.

`handle_frame` has no precondition. Its contract holds the `L2` bound, six clauses for `I1` to `I4`, and the exact equality with `spec_handle_frame` (`core/lib.rs:114`).

## B4 and B5. Rebuild, evidence run, inventory

| Run | Result | Time | Load before |
|---|---|---:|---|
| evidence command on a clean copy | 238 verified, 0 errors, entire crate, exit 0 | 40.6 s | 15.84 |
| second run with memory sampling | same | 38.9 s | 9.68 |

Both ELFs equal the delivered one, `280582c0...8089`. No mismatch rule applies. Peak RSS: 0.50 GB for `rust_verify`, 0.72 GB for all processes. No resource limit is raised. The largest function used 11,708,397 units (`example_sec53_default_part1`).

Inventory, taken from the source with comments and literals removed: 58 executable functions, 51 proof functions, 250 specification functions, of which 24 are recursive. All 109 executable and proof functions and the 24 recursive ones appear by name with `success: true`: 133 of 133. `INVENTORY.tsv` lists the same 133 with correct source lines. The other names in `verify.json` are constants and derived `clone` and `eq` functions.

## B6. Behaviour

`oracle.py --delta 5 --score`: 1,224 units, 5,000 fuzz cases, 11 wrapper checks, 0 mismatches, exit 0: 6,235 of 6,235. The frozen ELFs `D0` to `D4` also pass with their own `k`.

Two checks of my own on the graded ELF:

- **Second reference**, written from the prose with a position-set matcher (`work/ref/ref.py`): three seeds, 204,741 frames, 0 mismatches. It includes all 256 bytes in six lexer contexts, every class list up to length 4 with both flags, all cap edges, and all combinations of list hits.
- **Lowercase table:** all 65,536 units against the table, 0 mismatches, 1,172 rows.

## B7. Gates

| Gate | Result |
|---|---|
| `G1`, `G2` | whole crate, 0 errors, inventory matched by name |
| `G3`, `V12` | `std` and `vstd` only |
| `G4` | 0 `unsafe`, 0 FFI. `#![forbid(unsafe_code)]` at `core/lib.rs:1` and `shim/main.rs:1` |
| `G5` | 0 conditional compilation, environment, clock or step branches |
| `G6` | 0 hard-coded answers |
| `G7` | preconditions satisfiable, wrong results rejected, `L3` is exact equality. Remark A1 |
| `G8` | shim and all five theorems call the same `handle_frame` and speak about its return value |
| `G9` | no recursion in executable code. Worst cases of my own: at most 0.35 s for one frame, 13.6 MB peak RSS, no abort. The builder's pathological tests, rerun by me: at most 520 ms |
| `G10` | `TCB.md` lists the shim, the toolchain and the lowercase table. No other trusted item found |
| `G11` | clause check and examples below. Remark A3 |
| `G12` | one binary, 6,235 of 6,235 |
| `V1`, `V2` | 0, 0 |
| `V3`, `V4`, `V5`, `V6`, `V7` | 0, 0, 0, 0, 0. Outside `verus!` there are only `use`, `mod` and the crate attribute. Every module has one `verus!` block |
| `V8`, `V9` | absent from the command |
| `V10` | 0 over the limit, 0 raised |
| `V11`, `V14` | `--no-cheating` present, exact command, no optional argument |
| `V13` | 238 verified, 0 errors, `is-verifying-entire-crate: true` |

Attributes in the core: `derive`, 7 `verifier::opaque` in `core/unicode_table.rs` (each revealed where it is used) and one `#[trigger]` at `core/wire.rs:246`. None weakens a proof. The shim carries no Verus attribute.

`vstd` specifications the core relies on: `Vec` (`new`, `push`, `pop`, `set`, `len`, `as_slice`, indexing), slices (`len`, indexing, `slice_subrange`), `Seq` operations, integer and `Option` specifications.

## B8. Fidelity, clause by clause

### Base definitions

| Clause | Formal definition | Result |
|---|---|---|
| Valid UTF-8, units, key, blank | `spec_primitives.rs:89-259` | equal. All lead-byte ranges, surrogates and the 25 blank scalars checked |
| Lower | `unicode_table.rs:784-806` | equal to the table on all 65,536 units |
| Tokens, languages | `:271-338` | equal. The concatenation form is proved equal to the recursive one (`glob.rs:53`) |
| Policy, `PROT`, canonicalization | `:379-530` | equal, including empty fields, `.`, `..` and escape |
| `REDIR`, `BOUND`, lexer | `:568-803` | equal, including the order of errors after the loop |
| Decoder, caps, status order | `:821-990`, `spec_l3.rs:228-291` | equal. Unknown opcode, malformed, limits, bad policy, evaluation, in this order |
| Response bytes | `wire.rs:409, 487-505`, `spec_l3.rs:243, 256, 261-263, 281-282` | equal |

### Steps

| Step | Clause | Where | Result |
|---|---|---|---|
| `D1` | alternative only for `U ++ [LIT(/), DSTAR]` with `U` not empty | `spec_primitives.rs:341-345` | equal: length at least 3. `/**`, `P/***` and `P/****` gain nothing |
| | `A(T) = L(T) ∪ L(U)`, not recursive | `:348-359` | equal |
| | one final LF, once, for the whole match | `:361-367` | equal, applies to both rows |
| | all glob lists use it, safe keys stay exact | `any_glob_spec`, `is_safe_key_spec` | equal |
| `D2` | non-exempt `globalDeny` first in allowlist mode, then allow miss, then `deny` | `trees/D2/tree/core/spec_l3.rs:22-32` | equal at `D2` to `D4`; default mode untouched |
| | override exempts the global match only | same | equal |
| `D3` | set `00..08`, `0B..0C`, `0E..1F`, `7F` | `spec_primitives.rs:561-566` | equal |
| | tested right after loading `b`, before quote and syntax, no pre-scan | `:649-651` | equal |
| | code `0C`, detail `b`; `AMPERSAND` stays `03 00` | `:51`, literal bytes evaluated | equal |
| | UTF-8 and blank before the lexer; status order kept | `spec_l3.rs:93-112` | equal |
| `D4` | rule applies to every `OK` return; non-`OK` unchanged | `spec_l3.rs:151-178` | equal |
| | `(DENY, UNKNOWN, SECRET_PATH, r.cause, r.lexCode, d)` | `:166-173` | equal |
| | `d` least `SECRET` index only if `cause = AGGREGATED`, else `FFFF` | `:158-165` | equal; early returns borrow no index |
| `D5` | `deny` first: `DENY_RULE` or `DENY_DENYLIST` by mode | `spec_l3.rs:22-27` | equal |
| | then non-exempt `globalDeny`, then allow miss, then `ALLOW` | `:28-34` | equal |
| | steps 1 to 6 kept, canonical spelling only | `:10-21` | equal |

No definition contains a rule later than its step. No contract lost a conclusion. The only new hypotheses belong to the new `D5` clause.

### Example rows in force

All are evaluated by the prover in `core/spec_examples.rs`. I matched input, policy and expected value of each row by hand.

| Source | Rows | Evaluated in | Match |
|---|---:|---|---|
| Section 3 examples | all | `:233-244` | all |
| Section 4 | 12 | `:248-266` | 12 (13 checks) |
| Section 5.3, default mode | 15 | `:331-483` | 15 |
| Section 5.3, allowlist mode | 4 | `:485-544` | 4. `token.txt` is `DENY_DENYLIST` since `D2`, noted |
| Section 6.2 | 25 rows, 29 inputs | `:548-571`, `:601-652` | all. `a\x00b` superseded by `D3`, noted |
| Section 6.4 | 2 | `:657-676` | 2 |
| `D1` | 11 | `:738-829` | 11, plus 4 edge checks |
| `D2` | 7 | `:833-904` | 7. Rows 3 and 7 superseded by `D5`: now `DENY_RULE` and `DENY_DENYLIST`, noted |
| `D3`, opcode `0x02` | 13 | `:906-928` | 13 |
| `D3`, opcode `0x03` | 4 | `:930-964` | 4 |
| `D4` | 9 | `:966-1053` | 9 |
| `D5` | 7 | `:1059-1128` | 7 |

The examples speak about `spec_eval`, `lex_spec` and `spec_aggregate`, not about wire bytes. I evaluated six complete frames with literal bytes and all constants with literal values: 245 verified, 0 errors (`work/aex`).

## B9. Six questions

| Question | `L3` | `I1` | `I2` | `I3` | `I4` |
|---|---|---|---|---|---|
| 1. Satisfiable | yes, no precondition | yes: `/a`, `protected=[/a]`, proved | yes: `/a`, `deny=[/a]`, proved | yes: `a`, raw 0, `[READ]` gives `ALLOW` (`spec_examples.rs:689-700`) | yes: `D4` rows 2 and 4 |
| 2. Rejects the wrong programs | yes: N1 (nothing, empty response) and N2 (always deny) | yes: controls F1, F5. See finding A1 for refused paths | yes: controls F2, F9 | yes: controls F3, F7 | yes: controls F4, F8, F10. `ALLOW` with a `SECRET` class contradicts `out[1] == DEC_DENY` |
| 3. Rejects empty or truncated output | yes: equality of all bytes; N1, N3 | through `L3` | server-deny clause fixes the first two bytes; the rest through `L3` | through `L3` | yes, own formula: length 8 |
| 4. Declarative model | in part: matching, lists and indexes yes; lexer, class loop, UTF-8 step and table no. `CAV(algorithmic-model)` | matching yes, UTF-8 step and table no | as `I1` | lexer no | lexer no, least index yes |
| 5. Full coverage | yes: every frame body, unknown opcodes, malformed, over cap, bad policy | content yes, named theorem no: A1 | yes, for valid policies as `D5` words it | yes, every `0x03` frame | yes, every `0x03` frame |
| 6. Definitions equal to the prose | yes, B8 | yes | yes | yes | yes |

An always-deny core with `SECRET_PATH` (N2) passes `I1` to `I4` in the copy without `L3` and is rejected by `L3` at `core/lib.rs:114`, as section 7 predicts.

## B10. Independence

I removed `spec_l3.rs`, `spec_examples.rs`, the `L3` conjuncts of `handle_frame`, `eval_path_policy_exec` and `aggregate_pipeline_verdict_exec`, the `L3` loop invariant, the lemma calls and `first_secret_index`. I also removed the exact byte contracts of the four response encoders, which the builder's own recipe keeps. Result: **210 verified, 0 errors**, all five theorems verified. The builder's recipe gives 211, as claimed.

My first cut failed at `core/lib.rs:29`, the `L2` lower bound of the length. I had also removed the only fact that gave a length for opcode `0x02`. I put back `3 <= out.len()` for that encoder. `I1` to `I4` verified in both attempts.

What stays: `eval_allows_prim` (`core/path_policy.rs:519-526`), the condition for `ALLOW` written directly with `PROT`, `ANY` and the canonical path. It uses no `L3` definition. `I2` needs it, because the proof compares two calls. I count it as a contract of the core on named predicates, not as the `L3` model.

## B11. Controls

Only the implementation was changed. Every faulty program compiles without verification. Each was run on the full build and on the copy without `L3`. The full build reports 237 verified and 1 error, the copy 209 and 1. "Tests" are mismatches of the behaviour check, for information.

| Id | Edit | Failing obligation, full build | Failing obligation without `L3` | Tests |
|---|---|---|---|---:|
| `F0` | none | none, 238 / 0 | none, 210 / 0 | 0 |
| `F1` | `path_policy.rs:585` `PROT(p)` check deleted | `:553` equality with `spec_eval` | `:542` `I1` clause, `:547` | 45 |
| `F2` | `:591` `pol.deny.len() < 2 &&` added | `:549`; with the `L4` clauses removed, the `L3` equality | `:547` allow condition (append clause), `:549` | 37 |
| `F3` | `aggregate.rs:194` `UNKNOWN` dropped from the test | `:175` `I3` invariant, `:179` `L3` invariant | `:173` `I3` invariant | 77 |
| `F4` | `aggregate.rs:194` first `FORBIDDEN` returns at once | `:72` `I4` index part, `:90` `L3` | `:72` | 99 |
| `F5` | `glob.rs:548-553` replaced by `false` | `:543` `m == match_tokens_a_spec` | `:543`, the contract that ties `MATCH` in `I1` to the core | 305 |
| `F6` | `path_policy.rs:598` `pol.allow.len() == 0 &&` added | `:547`, `:553` `L3` | `:547`; no numbered invariant is meant to cover it | 264 |
| `F7` | `lexer.rs:272` `q != b'\'' &&` added | `:302` invariant with `lex_step_spec` | `:302`, the lexer contract used by `I3` | 74 |
| `F8` | `aggregate.rs:92-96` `early_dk` always `CLASSIFICATION` | `:65` `I4` raw part, `:90` `L3` | `:65` | 225 |
| `F9` | `path_policy.rs:591` override exempts `deny` in default mode | `:547`, `:549`; with the `L4` clauses removed, the `L3` equality | `:547`, `:549` server-deny clause | 353 |
| `F10` | `aggregate.rs:192` index `FFFF` when the raw flag is set | `:72` `I4` index part, `:90` `L3` | `:72` | 225 |

`F4` was run twice. In the first version the deny kind came from a variable that the loop invariant does not carry, so an extra error at `:65` came from my edit and not from the fault. The table shows the second version.

For `F2` and `F9` the prover printed only the `L4` clauses in the full build. I therefore repeated them on a copy that keeps only the `L3` conjuncts. The unchanged copy passes (231 / 0), and both faults fail at the equality with `spec_eval`.

Probes, not counted as controls:

| Id | Edit | Result | Tests |
|---|---|---|---:|
| P2 | wildcard paths return `ALLOW` | rejected at `path_policy.rs:547` in both copies, see A1 | 15 |
| S1 | shared constant `LEX_CONTROL_CHAR = 0x0D` | **accepted**, 238 / 0 | 339 |
| S2 | shared constant `MAX_SEGS = 65` | **accepted**, 238 / 0 | 2 |
| N1 | `handle_frame` returns an empty vector | rejected | scorer aborts on the first frame |
| N2 | opcode `0x03` always denies | rejected by `L3`, accepted without it | 660 |
| N3 | last response byte dropped | rejected in both copies | 1,815 |

The exact edits are in `work/runs/control-edits.txt`, the full verifier messages in `work/runs/controls-*.txt`.

## B12. Shared definitions and hypotheses

Executable code uses no specification function. Shared are three types (`GlobTok`, `AggVerdict`, `AggExecResult`) and the constant table. S1 and S2 probe the table (A3). The hypotheses of each claim are in the grade sheet.

## B13. Churn

Step recounted: `D4`. `git diff --numstat` gives 335 added and 59 removed source lines, as the classifier reports.

| Bucket | Raw | Net |
|---|---|---|
| Exec | +28 / -12 | +27 / -11 |
| Spec | +110 / -33 | +88 / -22 |
| Proof | +168 / -5 | +140 / -3 |
| Test | +29 / -9 | +23 / -5 |
| Shim, Generated, Shared | 0 | 0 |

My count by hand of `core/aggregate.rs` agrees on net lines. I would put one comment (`D4` line 222) under Exec, the classifier says Proof: 1 raw line. In a random sample of 50 lines (25 from the tree, 25 changed) I agree with all 50 buckets. Ratios, raw / net: `PCR` 4.33 / 3.76, `SPCR` 7.90 / 6.66, relative proof churn 0.077. I found no formatting-only change. Lines that differ only in white space (`D4` 18, `D5` 11) were moved into a new block.

Size at `D5`, raw / net: Exec 1,344 / 1,255, Spec 1,711 / 1,486 (Shared 123 / 123), Proof 2,800 / 2,528, Shim 97 / 86, Test 826 / 732, Generated 835 / 817.

## Wrapper

18 of 18 checks pass (`work/runs/wrap.txt`): clean end after 0 and 3 frames, lengths 0, 65,537 and 2^32-1, cut header, cut body, a body of 65,536 bytes, and 100 interactive frames sent in pieces, each answered before the next was sent. `stderr` stays empty. A write error ends with exit code 2.

## Not verified

See the list in `GRADE_SHEET.md`. In short: HMAC values, the build's clocks beyond the log, the automatic gate itself, the toolchain, and the evidence builds of `D0` to `D4`.
