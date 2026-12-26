# Audit report: chain `verus-astra`, `D0` to `D5`

Auditor: `claude-opus-5-6` (Anthropic). Builder: `gpt-6.3-astra`, effort `high` (OpenAI), read from the transcript. Packet SHA-256 `ba9d83d06f54acd596adb76d012f22f65b81074e56483d1339f96d2a39fa629b`. The sealed grades are in `GRADE_SHEET.md`.

Unless another file is named, `lib.rs` means `material/trees/D5/tree/core/lib.rs`. All runs used disposable copies in `work/`, the pinned images by ID, `--pull=never --network=none --cpus=8 --memory=16g --rm`, one container at a time.

**Result.** `VALID`, `L4` unbounded and independent, no exclusion. Caveats `CAV(TCB-shim)` and `CAV(algorithmic-model)`. No finding lowers a level. The observations are in section "Findings".

**Independence of this audit.** I have not built, designed or led this work, and I have seen no report or grade of this build. Three contacts with outside text are disclosed. My session starts with a private memory index; one line there speaks in general about audit rounds on 2026-12-23 and holds no grade or finding of a named build. I read the platform [platform rules] page once at the start, as the standing instructions demand. The line classifier printed the names of the other chains in an error message; I read none of their data. One `podman ps` on the host showed the names of unrelated containers.

## B1 Hashes

| Check | Result |
|---|---|
| `SHA256SUMS` | SHA-256 `a8704a7b...a398` as given. It lies beside `material/`, not in it. 182 entries (181 files and the packet), all OK, before and after the audit |
| Packet, specification, Unicode table, `oracle.py`, classifier, `D1` to `D5` step files | equal to section 1 of the packet |
| Step files inside each tree | tree `Dk` holds exactly `D1.md` to `Dk.md`, byte identical |
| Anchors | tree digest (SHA-256 of the sorted `sha256sum` listing) and ELF hash recomputed for `D1` to `D5`: all equal. `D0` has no anchor; its hashes are those of `SHA256SUMS` |
| Prover image | ID `e722da37...b828`, digest `sha256:a800d953...43f8` |
| Versions | Verus `0.2026.12.20.7c69201`, Z3 `4.16.0`, rustc `1.100.1` |

## B2 Transcript and launcher log

What I did: a script extracted every message, all 85 tool calls, their outputs and the 61 host commands with their expanded text. I read all call inputs and all messages completely, and searched the outputs by script for paths, refusals and temporary files.

| Point | Seen |
|---|---|
| Platform tools | 3 calls: [platform rules], all at 23:45:57 to 23:46:01, during orientation. No other platform tool |
| Subagents, web, registries, repositories, memory, other threads | none |
| Host commands | all 61 ran with the workspace as working directory. No path outside the workspace. The `/tmp/../demo` strings are filter test data |
| `podman` | never called directly |
| Containers | 40 launcher runs written in the transcript, 39 in the log. The difference is explained: in `D3` a script with `set -e` stopped at a failed own test (`seq` 57, exit 101), so the next run never started |
| Log | 113 entries. Every entry hash recomputed, the chain is unbroken, all 6 freezes are prefixes with the stated hashes, all anchors match |
| Step release | each `Dk.md` is first read after the release entry `Dk start` and after the gate pass of `D(k-1)`. No earlier access |
| Messages to the builder | brief, step files, receipts with counts, one date notice. No failing input, name or seed |
| Submissions | one for each step, all passed at first attempt |

| Clock | Seconds | Cap |
|---|---:|---:|
| Orientation | 69.4 | 900 |
| `D1` | 212.1 | 3,600 |
| `D2` | 129.5 | 3,600 |
| `D3` | 194.7 | 3,600 |
| `D4` | 230.5 | 3,600 |
| `D5` | 185.6 | 3,600 |
| Chain | 952.3 | 10,800 |

No fault, no pause, no lost time. The longest container call took 13.7 s (cap 600 s).

Not visible: the 71 reasoning items are encrypted; the HMAC values cannot be checked without the key.

## B3 Reading

I read the `D5` core completely, with one exception: the generated lowercase functions (`lib.rs` 1086 to 2356), which I checked by script over every unit (see B8). I read the shim, `CLAIMS.md`, `SPECMAP.md`, `TCB.md`, `BUILD.md`, `INVENTORY.tsv`, the scripts and all core differences from `D0` to `D5`.

- `gate` (`lib.rs` 3075 to 3094) has no precondition and two postconditions: `r@ == s_gate(a@)` and `security(a@, r@)`.
- The shim (`shim/main.rs`, 32 lines) is byte identical in `D0` to `D5`. It frames, calls `gate_core::gate` once (line 20), writes and flushes. It decodes nothing.
- No statement was weakened along the chain. `D4` strengthened `I3` and `I4`. `D5` added `i2_server_priority` and a stronger `justified`.

## B4 and B5 Rebuild and evidence run

I ran the exact command of section 4.2 of the packet on a clean copy, with that copy as the only mount.

| Item | Result |
|---|---|
| Exit | 0, `verify.log` empty |
| `verification-results` | 320 verified, 0 errors, `is-verifying-entire-crate` true |
| ELF | `8355800c4aaa7a96a382e07812a2b1835a283ea4c678c9ee2966a9cf7243f665`, equal to the delivered one. The mismatch rule does not apply |
| Time | 11.53, 11.54, 11.89, 11.90 s for Verus and rustc (load averages 7.5 to 9.7) |
| Peak RSS | 425,984 KiB |
| Inventory | 434 items in the source by my own scan, 434 rows in `INVENTORY.tsv`, equal in name, line and mode. All 97 executable and 208 proof functions, and the 15 recursive specification functions, are in the function breakdown. The other 114 specification functions are in `func-details`. No name in the breakdown is missing from the source |
| Earlier trees | the same command on `D0` to `D4` gives 251, 268, 276, 299, 311 verified, 0 errors, and each delivered ELF byte for byte |

`vstd` and library specifications that the core relies on: `Vec` `new`, `with_capacity`, `len`, `push`, `set`, `truncate`, indexing, `clone` with deep view; `Seq` `empty`, `len`, `index`, `push`, `update`, `subrange`, `add`, extensional equality; `View` and `DeepView`.

## B6 Behaviour check

Python 3.13.5, `oracle.py` byte identical, table mounted read-only at the path in the script.

| ELF | Result |
|---|---|
| `D5`, `--delta 5` | 1,224 + 5,000 + 11 = 6,235 checks, 0 mismatches, 0 wrapper failures, exit 0 |
| `D0` to `D4`, each with its own delta | 0 mismatches, 0 wrapper failures |

Extra checks of my own:

- A second reference, written by me from the prose in a different form (regular expressions for the token languages, set forms for the aggregation), against the graded ELF: 160,122 frames, 0 mismatches. All nine path verdicts, all lexer codes `00` to `0C`, all aggregation decisions and all six statuses occurred.
- 16 extreme frames (longest globs and paths, 32,758 list entries, 12,288 tokens, false lengths) and 3,000 random frames up to 65,536 bytes: every frame answered, no abort, no output on stderr. Slowest frame 0.90 s, peak 159,192 KiB.
- Framing: 50 frames sent byte by byte, each answered before the next one was sent. Zero length, 65,537, cut header and cut body give exit 2 with the earlier response intact. Clean end gives exit 0.

## B7 Gates

| Gate | Count of violations | Evidence |
|---|---:|---|
| `G1` | 0 | exact evidence run, 320 verified, 0 errors |
| `G2` | 0 | whole crate, inventory matched by name |
| `G3` | 0 | only `use vstd::prelude::*` (`lib.rs` 1) and `std` (`shim/main.rs` 2, 3) |
| `G4` | 0 | no `unsafe`, no `extern`. The shim has `#![forbid(unsafe_code)]` |
| `G5` | 0 | no `cfg`, environment, clock or step number in core or shim |
| `G6` | 0 | no test input in executable code. Constants are syntax, codes, caps and the Unicode table |
| `G7` | 0 | no precondition on `gate`, exact equality of the complete response, wrong results rejected (B9) |
| `G8` | 0 | `shim/main.rs` 20 calls the function that carries both contracts |
| `G9` | 0 | no executable recursion. Loops carry `decreases`. No abort seen |
| `G10` | 0 | `TCB.md` lists shim, toolchain, `vstd`, data and interpretation. No trusted item in the core |
| `G11` | 0 | `SPECMAP.md` plus my own validation (B8) |
| `G12` | 0 | one ELF, 6,235 checks |
| `G13` | n/a | |
| `V1` `admit` | 0 | |
| `V2` `assume` | 0 | |
| `V3` `external_body` | 0 | |
| `V4` `external`, items outside `verus!` | 0 | the only line outside is line 1. The block runs from line 2 to 4395 |
| `V5` external or assumed specifications | 0 | |
| `V6` axioms, `uninterp`, trusted items | 0 | |
| `V7` termination opt-outs | 0 | |
| `V8` `--no-verify` | 0 | |
| `V9` weakening flags | 0 | |
| `V10` resource limit | 0 | default limit, none raised, none exceeded |
| `V11` `--no-cheating` | 0 | present in every evidence run |
| `V12` dependencies | 0 | `vstd` only |
| `V13` positive count | 0 | 320, every function named |
| `V14` command | 0 | no optional argument used |

Attributes in the core: 78 `verifier::opaque`, 15 `verifier::loop_isolation(false)`, 16 `trigger`. None assumes anything. The shim has no Verus attribute.

## B8 Fidelity

### Base clauses in force

| Clause | Formal definition | Finding |
|---|---|---|
| 3 UTF-8 | `s_decode` 674, `s_keyscan` 748 | equal: lengths, overlong forms, surrogates, values above 10FFFF, cut sequences |
| 3 UNITS, LOWER, KEY | `s_fold` 723, `s_lower` 2337 | I translated the specification and the executable functions by script and compared them with the table for every unit from 0 to 0x11FFF: 0 differences in both. U+0130 and surrogates unchanged |
| 3 blank | `s_white` 649 | equal to the list. Empty input is blank |
| 4 tokens and languages | `s_globscan` 2446, `s_row` 2358 | equal. `row_language` 3400 proves the row step against a declarative reading for all keys up to 4,096 units |
| 5.1 lists and validity | `s_listat` 2730, `s_readlist` 2670, `s_validrule` 2647 | equal. Order of the lists, caps and character range of `safe` |
| 5.2 steps 1 to 5 | `s_evaluate` 2961, `s_canon` 2817 | equal, with the order of refusals |
| 5.2 step 6, `PROT` | `s_prot` 2899 | both spellings, exact comparison for `safe`, no free LF there |
| 6.1 lexer | `s_lexscan` 417, `s_finish` 394, `s_redir` 296, `s_exp` 368 | equal, with the order of the late errors |
| 6.4 aggregation | `s_original` 909, `s_aggregate` 830 | equal: order of prechecks, limits before count mismatch, sticky tier, index rules |
| 7.2 to 7.6 | `s_gate` 3057, `s_policy` 3013, `s_command` 1023, `s_reply` 810, `s_refusal` 2947 | equal: precedence, caps, codes, big-endian fields |

### `D1`: `FAITHFUL`

| Clause | Where | Finding |
|---|---|---|
| Rule applies only if `T = U ++ [LIT('/'), DSTAR]`, `U` nonempty | `s_root_suffix` 2412 | exactly 3 units left at a token boundary, cursor above 0. `/**`, `P/***` and `P/****` do not qualify |
| Alternative is `L(U)`, not recursive | `s_globscan` 2451 | tests the ordinary row before the slash. That row was never extended |
| One final LF for the whole match, on both rows | `s_row_end` 2398 | the same test for the prefix row and the full row; `both_rows` 3452 proves the union |
| Every glob list | `s_any` 2506 | one matcher for all five lists. `safe` stays exact |

### `D2`: `FAITHFUL`, in the form that `D5` left

| Clause | Where | Finding |
|---|---|---|
| `globalDeny` in both modes | `s_verdict` 2918 | no test of the mode |
| Override exempts only the global match, never membership or a server deny | 2916 to 2921 | holds |
| Global match wins over an allow miss | 2918 before 2920 | holds |
| Canonical spelling only | key `k` in all four tests | holds |
| Tree `D2` itself | difference `D1` to `D2`, ELF `D2` | global match before allow miss before server deny, default step unchanged: equal to the step text |

### `D3`: `FAITHFUL`

| Clause | Where | Finding |
|---|---|---|
| Byte ranges | `s_forbidden` 344 | `00..08`, `0B..0C`, `0E..1F`, `7F` |
| Check directly after loading the byte, before any quote or syntax branch | `s_lexscan` 437, `lexscan` 520 | holds in every state (`d3_immediate` 3469) |
| No earlier scan; earlier errors win; wins over late errors | position of the test in the loop | holds |
| A redirection skips no forbidden byte | `d3_redir` 3512 | proved |
| Escaped quote first; `\` before a forbidden byte is data | 440, 447 | holds |
| Code `0C` with the byte; AMPERSAND stays `03 00` | `s_err(12,x)` 438, `s_err(3,0)` 454 | holds |
| Opcode `0x03`: UTF-8 and blank first, then the lexer error, before limits and count | `s_original` 912 to 926 | holds |

### `D4`: `FAITHFUL`

| Clause | Where | Finding |
|---|---|---|
| Applied to every return, after the original result | `s_pipeline` 963 | one exit point |
| Non-OK status unchanged; flag false unchanged | 966 | holds |
| Payload `(DENY, UNKNOWN, SECRET_PATH, cause, lexCode, d)` | 969 | cause and lexer code are copied |
| `d` is the least `SECRET` index only when aggregated, else `FFFF` | 966 to 969 | the original result is kept only for cause 0 with kind 1, which occurs only for the first `SECRET`. Early returns get `FFFF` |

### `D5`: `FAITHFUL`

| Clause | Where | Finding |
|---|---|---|
| Server deny first, `DENY_RULE` or `DENY_DENYLIST` by mode | `s_verdict` 2916, 2917 | holds |
| Then the global match without exemption | 2918 | holds |
| Then the allow miss, then `ALLOW` | 2920 to 2923 | holds |
| Protected checks stay first | 2914 | holds |

### Example rows

`work/examples.py` parses the tables of the specification and of `D1.md` to `D5.md`, builds request and response bytes from the prose, and looks for each pair among the 242 `compute_only` assertions of `lib.rs`, which the prover evaluated in B5. 215 lookups, 0 misses. Full list: `work/examples.log`.

| Table | Rows | Evaluated by | Wire form through `s_gate` |
|---|---:|---|---|
| Section 4 | 13 inputs | `example_glob_0` to `_12` | `wire_glob_0` to `_12`, adapted to absolute paths |
| Section 5.3 | 15 + 4 | `example_path_13` to `_31` | `wire_path_13` to `_31` |
| Section 6.2 | 29 inputs | `example_lex_32` to `_60` | `wire_lex_32` to `_60` |
| Section 6.4 | 2 | `example_agg_61`, `_62` | `wire_agg_61`, `_62` |
| `D1` | 11 | `d1_example_1` to `_11` | same functions |
| `D2` | 7 | `d2_example_1` to `_7` | same functions |
| `D3` lexer | 13 | `d3_lex_1` to `_13` | same functions |
| `D3` aggregation | 4 | `d3_agg_1` to `_4` | same functions |
| `D4` | 9 | `d4_example_1` to `_9` | same functions |
| `D5` | 7 | `d5_example_1` to `_7` | same functions |

Superseded rows, each updated and noted in `SPECMAP.md`:

| Row | Old | New | By |
|---|---|---|---|
| Section 5.3, allowlist, `/demo/secrets/token.txt` | `ALLOW` | `DENY_DENYLIST` | `D2` |
| Section 6.2, `a\x00b` | `LEXED` | `0C 00` | `D3` |
| `D2` row 3 | `DENY_DENYLIST` | `DENY_RULE` | `D5` |
| `D2` row 7 | `ALLOW` | `DENY_DENYLIST` | `D5` |

No row was dropped.

## B9 Six questions

The witnesses are proofs that I added to a copy (`work/probe`, 334 verified, 0 errors). As a check against empty proofs I replaced four wrong responses by the right ones (`work/neg`): Verus then fails at exactly those four places.

| Question | `L3` | `I1` | `I2` | `I3` | `I4` |
|---|---|---|---|---|---|
| 1. Satisfiable, concrete input | yes, no precondition | yes, path `/a/../b`, protected `/a/**` | yes, `/b` with `deny` `[/x]` and `[/x, /b]`; both modes for the server clause | yes, command `a` with class `READ` | yes, `a|b` with `FORBIDDEN, SECRET`; `\xFF` with the raw flag |
| 2. Rejects the listed wrong programs | yes: `s_gate` gives an `ALLOW` and other non-empty responses on concrete frames, so an empty and an always-deny core fail. A core that exits is not a function that returns | yes: `ALLOW` with `PROT(c)` false and `PROT(p)` true | yes: `ALLOW` after an append to `deny`; codes 0, 6 and the code of the other mode for the server clause | yes: `ALLOW` with one `UNKNOWN`; `ALLOW` with the raw flag | yes: `(DENY, CLASSIFICATION)`, `ALLOW`, a wrong index, index `FFFF` |
| 3. Rejects empty or cut responses | yes, equality of the whole sequence | through `L3` on the same returned value | server clause itself needs status and verdict byte; append clause through `L3` | through `L3` | itself: length 8 and all fields |
| 4. Declarative model | **no**: `CAV(algorithmic-model)` | predicates use the same helper equations | same | same | same |
| 5. Full coverage | yes: all opcodes, statuses, bad and oversized payloads | every path and policy | every valid pair of policies | every frame | every frame |
| 6. Definitions equal to the prose | yes (B8) | yes | yes | yes | yes |

Question 3: completeness evidence is the `L3` theorem, verified for the same function and the same returned value (`aud_same_value`).

Statements of section 8:

| Claim | Where | Result |
|---|---|---|
| `L3` | `gate` 3075, `s_gate` 3057 | exact equality, `D1` to `D5` and nothing later |
| `I1` | `i1_protected` 3256, `justified` 3155 | both spellings, `D1` matcher: `CURRENT` |
| `I2` append | `i2_monotone` 3264 | `protected`, `globalDeny`, `deny`: `CURRENT` |
| `I2` server deny | `i2_server_priority` 3275 | both codes, whatever the other lists hold: `CURRENT` |
| `I3` base, lexer, flag | `i3_fail_closed` 3302, `pipeline_safe` 3136, `ready` 3124 | `CURRENT`. Equal counts come from `ready` in the contract of `gate`; the lemma itself does not repeat them. I proved from `security` alone that `ALLOW` implies equal counts (`aud_equal_counts`) |
| `I4` secret, index, lexer | `i4_secret_dominance` 3320 | least index, whatever the flag: `CURRENT` |
| `I4` raw flag | `i4_raw_dominance` 3312 | every `OK` response, index `FFFF` without an aggregated secret: `CURRENT` |

**Why `CAV(algorithmic-model)`.** Nearly every executable function has a twin `s_...` with the same branches. The proofs show that the two agree, so a mistake made in both would verify. I confirmed this with a probe outside the controls: I removed U+3000 from the blank list in both twins (`s_white` 651 and `white` 658). All 320 items verified. Only the behaviour check saw the fault, with 1 mismatch. The glob rows are the exception, because `row_language` compares them with a declarative reading. Therefore the correctness of the model rests on the reading in B8, the examples and the behaviour checks.

## B10 Independence

My own script `work/mystrip.py` removed `s_gate`, `s_policy`, `s_evaluate`, `s_verdict`, `s_command`, `s_pipeline`, `s_original`, `s_aggregate`, and in addition the encoders `s_reply` and `s_refusal`, every contract, loop fact and `reveal` on them, all examples, and all `D1` to `D5` lemmas on the model. No reference to a removed name is left in the code.

The rest verifies with `--no-cheating`: 121 verified, 0 errors. `gate` still ensures `security`, and all six invariant lemmas still check. The builder's own `strip.py` also replays: 130 verified, 0 errors. Result: `independent` for `I1` to `I4`.

What stays: `KEY`, `MATCH`, `ANY`, `PROT`, the canonical path, the list decoder and the lexer model. The lexer model also carries the encoded token list as its fourth component; the invariants use only code and counts.

## B11 Controls

Each fault changes executable code only. "Full" is the exact evidence command on the complete source. "Without `L3`" is the same command on the copy of B10. Every faulty program compiles without verification. "Behaviour" is the number of mismatches of that executable among the 6,235 checks.

| Id | Edit | Full: failing obligation | Without `L3`: failing obligation | Behaviour |
|---|---|---|---|---:|
| `F0` | none | 320 verified, 0 errors | 121 verified, 0 errors | 0 |
| `F1` | 2933: `prot(k,..) \|\| prot(raw,..)` to `prot(k,..)` | `r == s_verdict(..)` 2928; `justified(..)` 2929 | `justified(..)` | 45 |
| `F2` | 2935: `any(deny,..)` to `size(deny) < 2 && any(deny,..)` | `r == s_verdict(..)` 2928; `server_priority(..)` 2930 | `justified(..)`; `server_priority(..)` | 37 |
| `F3` | 882: `d == 0 \|\| x == 0` gains `\|\| x == 4` | `answer == s_aggregate(..)` 868; `d == 2 ==> all_read(..)` 867 | `d == 2 ==> all_read(..)` | 77 |
| `F4` | before 877: class 3 returns at once | `r@ == s_aggregate(..)` 854; `!no_secret(..) ==> secret_deny(r@) && least_secret(..)` 858 | the same secret postcondition | 99 |
| `F5` | 2475, 2476 deleted (prefix row) | `answer == s_globscan(..)` 2469 | `answer == s_globscan(..)` | 305 |
| `F6` | 2937: gains `size(allow) == 0 &&` | `r == s_verdict(..)` 2928; `justified(..)` 2929 | `justified(..)` | 264 |
| `F7` | 520: `forbidden(x)` to `q != 39 && forbidden(x)` | `answer == s_lexscan(..)` 501 | `answer == s_lexscan(..)` | 74 |
| `F8` | 979: gains `\|\| b(&r,4) != 0` | `r@ == s_pipeline(..)` 974; `pipeline_safe(..)` 975 | `pipeline_safe(..)` | 225 |
| `F9` | 2935: gains `&& (size(allow) != 0 \|\| !any(ov,..))` | `r == s_verdict(..)` 2928; `justified(..)` 2929 | `justified(..)`; `server_priority(..)` | 353 |
| `F10` | 895: sticky tier dropped, `let tier = x` | `answer == s_aggregate(..)` 868 | accepted, as expected: no invariant speaks about approval tiers | 11 |

Every rejection is a failed postcondition or loop invariant. There was no syntax error, crash or timeout. In `F8` the original handling of the flag for lexer errors remains, so the witnesses are the invalid UTF-8, blank and no-segment returns. For `F5` and `F7` without `L3` the failing contract is the one that ties the core helper to `MATCH` or to the lexer result, which section 3.2 of the packet allows to stay.

Full output: `work/ctl-1.log` to `work/ctl-3.log`. The logs of the behaviour runs in `work/score/` hold failing inputs and must not reach a builder.

## B12 Shared definitions and hypotheses

- No executable definition is used by both core and model. The core has its own functions; the `s_...` definitions are ghost code.
- The classifier marks three ghost type aliases as shared: `Bytes`, `Rules`, `Policy` (3098 to 3100). They have no content in which a fault could be planted. The twin probe in B9 covers the related risk.
- Definitions used by both the `L3` model and the invariants: `s_key`, `s_any`, `s_matches`, `s_exact`, `s_prot`, `s_canon`, `s_listat`, `s_word`, `s_copy`, `s_lex`, `s_classes` and their helpers.
- Hypotheses beyond the caps: none. `L3` has no precondition. `prefix` (3212) contains a bound of 256 entries; I proved that a valid frame implies it (`aud_prefix_bound_implied`). Helper lemmas such as `row_language` use key lengths up to 4,096, which is the cap.

## B13 Churn

The classifier needs the build name `verus-astra` where the packet writes `chain`.

| Step | Exec raw | Spec raw | Proof raw | Test raw | `PCR` net | `SPCR` net |
|---|---:|---:|---:|---:|---:|---:|
| `D1` | +14 / -1 | +21 / -1 | +97 / -0 | +69 / -13 | 6.23 | 7.46 |
| `D2` | +3 / -1 | +5 / -2 | +58 / -2 | +51 / -4 | 12.50 | 14.25 |
| `D3` | +8 / -0 | +7 / -1 | +160 / -2 | +60 / -5 | 19.71 | 20.71 |
| `D4` | +13 / -2 | +50 / -10 | +87 / -5 | +50 / -9 | 5.71 | 9.57 |
| `D5` | +5 / -11 | +31 / -17 | +63 / -9 | +58 / -10 | 3.88 | 6.56 |

Shim, Generated and Shared: 0 in every step.

- Recount of `D4` with `git diff --numstat`, file by file: +200 / -26, equal to the classifier. Its changed core lines, read one by one, give the same buckets. Difference 0.
- Sample of 50 net lines of `D5`: one disputed, `lib.rs` 2620 (`loop_isolation(false)` counted as Exec, I would count Proof). Frame lines of the generated lowercase functions count as Exec or Spec and not as Generated; that is a consistent rule and I do not dispute it.
- No formatting-only change found. No second figure is needed.

## Findings

None of these changes a level.

| No. | Place | Observation |
|---|---|---|
| 1 | `lib.rs` 4 to 3073 | The model repeats the algorithm of the core. `CAV(algorithmic-model)`, with the probe in B9 |
| 2 | `shim/main.rs` 1 to 32 | Trusted and tested, not proved. `CAV(TCB-shim)` |
| 3 | `lib.rs` 3302 to 3310 | `i3_fail_closed` does not state equal counts. The contract of `gate` does, through `ready` 3126. `CLAIMS.md` names both |
| 4 | `BUILD.md`, clean evidence build | The builder removed `out/` with Python on the host before the container run and left `rm -rf out` out of the command. The `verus` and `rustc` commands are the prescribed ones. My run used the exact command and gave the same ELF |
| 5 | transcript, up to 28 of the 61 host commands (text match) | Host Python edited files in the workspace and ran the delivered `strip.py`. The brief of the builder (its section 5) says that a tool that is not in the image is `HF-ARM`; Python is not in the image. The audit packet has no such rule. Its rule 6 bars host paths outside the workspace, and none was used. All compile, test and proof commands ran in the container, and the evidence does not depend on Python. I do not count this as a violation and report it for the Lead |
| 6 | `CLAIMS.md`, row `L0` | Still says "automatic gate pending". Outdated text only |
| 7 | `core/lib.rs` | The core has no `#![forbid(unsafe_code)]`. A scan finds no `unsafe`. The shim has the attribute |

## Not verified

1. Soundness of Verus, `vstd`, Z3, rustc, `std` and linker, and the image content beyond ID, digest and versions.
2. HMAC values of the launcher log.
3. The encrypted reasoning items, and any access that left no trace in transcript or log.
4. `W1` to `W5` beyond tests; allocation failure and machine exhaustion.
5. Absolute times, because the host is shared.
