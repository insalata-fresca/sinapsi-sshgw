# Stage 2 Track A: Offline Shadow Replay Report

Date: 2026-12-22. This report holds aggregates and synthetic examples only.

## Result

1. **All six Stage 1 builds matched the Go reference on every frame.** 20,559 frames built from real traffic gave 0 divergences per build (123,354 comparisons). A further 1,700 stress frames per build, derived from the same traffic, also gave 0.
2. **No crash, abort, early end of output, stderr output or non-zero exit occurred** in any D0 or D5 build. The longest real command is 8,193 bytes, far below the 24,576 byte cap, so real traffic alone does not test the caps.
3. **Rattle is slower than Rust on path policy and close to it on commands.** Median path round trip: Rust 36 to 42 µs, Go 69 µs, Rattle 124 to 170 µs. Median command round trip: Rust 8 to 9 µs, Rattle 10 to 15 µs, Go 18 µs.
4. **D5 changes 200 of 20,559 frames, identically in all six builds.** Delta D4 would refuse 16 read-only commands because of false positives in the raw hit input (section 5). This needs a decision before D4 is adopted anywhere.

## 1. Corpora

| | Corpus 1: audit stream | Corpus 2: session logs |
| --- | --- | --- |
| Source | Recorded authorisation decisions | Full tool inputs from three overlapping local session stores |
| Span | 2026-12-16 to 2026-12-22 | 2026-10-14 to 2026-12-22 |
| Records | 1,730 events after filtering | 12,956 command records and 114 file read records before filtering |
| Filtered, resembles a credential | 0 | 209 |
| Filtered, not a string | 0 | 2 |
| Unique inputs | 922 command strings | 6,381 commands, 68 paths |
| Truncated at 240 units | 76 events (64 unique) | none |
| Redacted at source | 81 events (25 unique) | none |

* The query tool limits its lookback to seven days, so Corpus 1 is the complete history that was available.
* The audit stream holds no file read or path events. It records command decisions only.
* Deduplication is by exact bytes of the command or path. 829 commands occur in both corpora. The replay set is **6,474 unique commands**.
* Out-of-scope and credential-like records were filtered out before replay, and raw source pages were deleted after filtering. The table is not a full breakdown of filtered records. The credential filter is a set of heuristics and drops some harmless commands.
* The records in Corpus 2 overlap between stores, so 12,956 is not a count of distinct calls.

Command size in bytes: p50 146, p95 790, p99 1,664, maximum 8,193. Seven commands exceed 4,096 bytes. No command exceeds the 24,576 byte cap and no frame exceeds 65,536 bytes. The largest successful lex has 10 segments and 54 tokens. 61 commands span several lines.

## 2. Method

| Opcode | Real frames | Input |
| --- | ---: | --- |
| `0x01` path policy | 7,611 | 2,537 paths under three policies |
| `0x02` lexer | 6,474 | every unique command |
| `0x03` aggregation | 6,474 | every unique command with the raw hit flag and segment classes from the real Go classifier |

* Paths: 68 are real file read inputs. The other 2,469 are absolute path tokens taken from real commands, because file reads are rare.
* Policies: the built-in default rules, the same rules with a generic allowlist, and the same rules with a generic server deny list. The last two lists are invented. No live server policy was used.
* Stress frames: 1,700 frames made by joining real commands and paths up to and beyond the caps. They are not real traffic and are always reported apart.
* Every build ran in a container without network, with read-only binaries and no capabilities.
* The rebuilt Go reference is byte identical to the archived Stage 1 reference.
* The runner was tested with a program that dies by signal on each frame. It reported 100 of 100 failures.

**Limit of opcode `0x03`.** The segment classes come from Go. The replay tests the lexer and the aggregation of each build, not segment classification, which no Stage 1 build implements.

## 3. Agreement (D0)

| Build | Real frames | Divergences | Stress frames | Divergences |
| --- | ---: | ---: | ---: | ---: |
| `rust-opus` | 20,559 | 0 | 1,700 | 0 |
| `rust-astra` | 20,559 | 0 | 1,700 | 0 |
| `rust-neon` | 20,559 | 0 | 1,700 | 0 |
| `rattle-opus` | 20,559 | 0 | 1,700 | 0 |
| `rattle-astra` | 20,559 | 0 | 1,700 | 0 |
| `rattle-neon` | 20,559 | 0 | 1,700 | 0 |

The comparison covers the full response bytes. The Go reference also matched the complete Go authoriser on decision, tier and deny kind for all 6,474 commands. In the stress set, 395 frames correctly returned `LIMIT_EXCEEDED`.

### Against the recorded live verdicts

All builds give the same answers here, so one table serves for the Go reference and the six D0 builds.

| Replayed input | Events | Agree | Differ |
| --- | ---: | ---: | ---: |
| Audit string, neither truncated nor redacted | 1,573 | 1,481 | 92 |
| Audit string, truncated | 76 | 59 | 17 |
| Audit string, redacted | 81 | 10 | 71 |
| **Audit string, total** | **1,730** | **1,550** | **180** |
| **Full command, joined by request digest** | **1,638** | **1,550** | **88** |

The request digest covers the full command, so 1,638 events could be matched to their untruncated text. The equal agreement counts of 1,550 are a coincidence.

* **Truncation.** 16 of the 17 truncated mismatches fail with an unterminated quote, because the cut falls inside a quoted argument. All 73 truncated events that could be joined to their full command agree once the full text is used.
* **Redaction and summaries.** A redacted string is not the command that was judged. Four further events inside the 1,573-event row carry a short summary string in place of the command. Replaying either says nothing about the gate.
* **Code drift.** The 88 joined mismatches all predate the gate revision of 19 December, which changed these verdicts. Replaying the older revisions explains 79 of them. The other 9 match no Go revision. They fall in the shadow period and probably come from the earlier implementation, which was not verified.
* **After the last mismatch, 471 of 471 joined events agree** with the current revision and therefore with all six builds.
* **Shadow or enforce mode** changes whether a verdict blocks, not the verdict. It explains none of the mismatches.

The source revision was replayed. Whether the running service is built from exactly that revision was not checked.

## 4. Crashes and resource limits

| Check | D0 (6 builds) | D5 (6 builds) |
| --- | ---: | ---: |
| Failures on real frames | 0 | 0 |
| Failures on stress frames, 8 MiB stack | 0 | 0 |
| Failures on stress frames, 1 MiB stack | 0 | 0 |
| Non-zero exits, signals, stderr bytes | 0 | 0 |

The 1 MiB stack limit was applied to the derived stress frames only. The 20,559 real frames ran at the default 8 MiB. The largest stress frame body is 43,635 bytes.

Peak resident memory over seven passes of the real workload: `rattle-astra` 276 KiB, `rattle-neon` 300 KiB, `rust-opus` 784 KiB, `rust-neon` 1,536 KiB, `rust-astra` 1,556 KiB, `rattle-opus` 2,636 KiB, Go 9,380 KiB. Seven passes added at most 124 KiB over one pass, or 404 KiB for Go.

## 5. D5 builds, reported apart

D5 is an intended policy change, so a difference from D0 is not an error. All six D5 builds returned identical bytes on every frame.

| Delta | Frames changed | Kind |
| --- | ---: | --- |
| D1 subtree root | 30 | path |
| D2 global deny before allowlist | 59 | path |
| D3 control bytes | 0 | none in the corpus |
| D4 raw hit is decisive | 111 | command |
| D5 server deny first | 0 | none in the corpus |
| **Total** | **200** | |

Attribution uses the archived Rattle builds for each step, which agree with each other at every step. The Rust builds were only available at D5.

* **Commands (111 of 6,474, 1.7%).** 78 change only the deny kind. 17 move from approval to deny. 16 move from allow to deny.
* **Paths (89 of 7,611, 1.2%).** 70 move from allow to deny, 10 change the deny reason, and 9 move from deny to allow. All 89 use path tokens taken from commands. None comes from a real file read input. The D2 count depends on the invented allowlist.

**D4 finding.** All 33 commands that lose an allow or approval contain a wildcard byte in the fragment that raised the raw hit. Replacing the wildcard bytes removed the raw hit in all 33. In the 16 allowed commands that byte belongs to a URL query or a search pattern, not to a path. The raw detector splits the command text without regard to quotes and was written to refine a refusal, not to decide one. D4 makes it decisive and so refuses harmless reads: 16 of 1,748 allowed commands, 0.9%. The six builds implement D4 as specified. The gap lies between the specification and its intent, and proofs of the specification cannot reveal it.

## 6. Latency and throughput (D0)

Setup: Intel Xeon E5-2680 v4 at 2.40 GHz, four logical CPUs assigned to the container, five rounds with rotated order. Each round has one warm-up pass, three timed passes and three streaming passes. Each build has 308,385 timed samples. Values are medians across rounds, in microseconds, for a full round trip over pipes.

| Build | p50 | p95 | p99 | Worst max | Frames/s, streaming |
| --- | ---: | ---: | ---: | ---: | ---: |
| Pipe echo baseline | 8.2 | 14.2 | 20.4 | 2,370 | 543,802 |
| Go reference | 23.3 | 120.9 | 183.8 | 4,774 | 28,906 |
| `rust-opus` | 12.7 | 47.2 | 64.6 | 753 | 58,627 |
| `rust-astra` | 11.6 | 49.5 | 68.4 | 812 | 50,849 |
| `rust-neon` | 10.6 | 70.2 | 99.7 | 3,781 | 50,511 |
| `rattle-opus` | 14.6 | 230.0 | 316.1 | 4,269 | 14,823 |
| `rattle-astra` | 21.6 | 209.6 | 283.9 | 3,665 | 18,374 |
| `rattle-neon` | 15.2 | 218.1 | 294.8 | 6,702 | 16,707 |

Median and p99 by opcode:

| Build | `0x01` path | `0x02` lexer | `0x03` aggregation |
| --- | ---: | ---: | ---: |
| Go reference | 69.4 / 242.4 | 17.7 / 52.7 | 17.6 / 50.5 |
| `rust-opus` | 35.7 / 74.3 | 9.4 / 29.2 | 8.8 / 25.5 |
| `rust-astra` | 38.8 / 77.4 | 8.9 / 28.2 | 8.5 / 25.8 |
| `rust-neon` | 41.9 / 124.8 | 8.7 / 28.0 | 8.4 / 25.7 |
| `rattle-opus` | 169.7 / 388.9 | 10.1 / 29.4 | 10.0 / 30.5 |
| `rattle-astra` | 123.6 / 365.0 | 14.5 / 38.5 | 13.4 / 39.6 |
| `rattle-neon` | 152.3 / 340.8 | 12.4 / 29.7 | 12.3 / 30.4 |

* The host was shared and busy (one minute load between 11 and 20 on 32 logical CPUs). Small differences between builds are not meaningful, and the maxima mostly reflect scheduling: the echo baseline alone reached 2.4 ms.
* For the lexer and aggregation, most of the time is the pipe itself.
* Every path frame carries its whole policy. The Go figure measures the reference harness, not the live service, which compiles its policy once.
* D5 figures are in [`replay-metrics.json`](replay-metrics.json). They are close to D0.

## 7. Structural observations

Verdicts for the 6,474 unique commands: allow 1,748 (27.0%), requires approval 460 (7.1%), classification deny 2,975 (46.0%), secret path deny 1,291 (19.9%). These are rates for unique commands over ten weeks, judged by the current gate. They are not live refusal rates.

| Lexer result | Commands | Share |
| --- | ---: | ---: |
| Lexed | 3,623 | 56.0% |
| Semicolon | 2,043 | 31.6% |
| Ampersand | 376 | 5.8% |
| Control character, mostly `$` and backslash | 168 | 2.6% |
| Redirection | 106 | 1.6% |
| Path expansion | 74 | 1.1% |
| Unterminated quote, all from truncated or redacted audit strings | 28 | 0.4% |
| Expansion inside double quotes | 26 | 0.4% |
| Empty pipeline stage | 19 | 0.3% |
| Escaped double quote | 11 | 0.2% |

* **Environmental: agents write scripts, the gate accepts one pipeline.** 44% of unique commands fail in the lexer. `;` and `&` account for 85% of those failures.
* **Environmental: length predicts refusal.** Of the 210 commands above 1,024 bytes, 2 are allowed. All 504 inline Python commands, all 432 nested shell commands and all 361 loops are denied.
* **Specification wider than service.** 62 commands (61 with line breaks, 1 over the length limit) would be refused by input validation before the gate sees them. The Stage 1 domain covers them on purpose.
* **Specification against intent.** The raw hit flag is safe as a refinement of a refusal and too coarse as a decision (section 5).
* **Evidence quality.** The audit stream cannot serve as a replay corpus on its own. Truncation and redaction together affect 157 of 1,730 events. The request digest made the comparison possible.

### Synthetic reproducers

Each was run on the Go reference and on all twelve builds. [`synthetic-reproducers.py`](synthetic-reproducers.py) repeats the run on any build.

| Command | Raw hit | D0 | D5 |
| --- | --- | --- | --- |
| `cat /demo/a; cat /demo/b` | no | deny, semicolon | deny, semicolon |
| `systemctl status demo && systemctl status demo2` | no | deny, ampersand | deny, ampersand |
| `grep 'pattern one' /demo/log \| grep 'patt…` (cut as in the audit stream) | no | deny, unterminated quote | deny, unterminated quote |
| `curl -fsS 'http://demo.invalid/items?page=1'` | yes | allow | deny, secret path |
| `cat /demo/log \| grep -E '^/demo/[a-z]+' \| head -5` | yes | allow | deny, secret path |

## 8. What this does not show

* The corpus comes from cooperating agents, not attackers. It holds no control bytes other than tab and line feed, so D3 was not exercised.
* Only 68 distinct real file read paths exist. The path results rest mainly on derived tokens and partly on invented policies.
* Agreement with the Go reference shows equivalence, not that the shared policy is right.
