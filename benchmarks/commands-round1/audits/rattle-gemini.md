| Promise | Mark | Checked statement on the running functions and its limit. Paths below pkg/ |
|---|---|---|
| P1 | partly | eval/src/lib.rt:910-912 and eval/specs/Lib.antt:131-159,196-205,302-326,357-362. For a possible result the verb and directory match, each chain extension matches a word, option indices exist, referenced suffixes fit some declared argument and every index has a witness. No exact option spelling, complete cluster, current-node or slot-selection relation. |
| P2 | partly | eval/specs/Lib.antt:89-113,328-331. The class bounds every witnessed effect and is attained. Missing equality of those witnesses with the section 4 reading. |
| P3 | partly | eval/specs/Lib.antt:217-259,275-287,333-335. Exact expansion and marking of the argument references supplied as witnesses, strictly ordered and inside words. No guarantee these are all and only the required arguments with their correct bases and descriptors. |
| P4 | tested only | eval/proofs/P4.antt:1046-1050 proves preservation of Some e for eval_non_unknown (eval/specs/P4.antt:347-387). No such relation at eval/src/lib.rt:910-912. tests/diff_test.py:1143-1170 compares executable results. |
| P5 | partly | eval/specs/Lib.antt:337-339. At positive position every witnessed node and option lacks SENDS. The actual selection is missing. |
| P6 | partly | eval/specs/Lib.antt:289-299,341-354. Recursion matches witnessed flags. Either a leaf has PIPE_STDIN at positive position with no witnessed target, or no witnessed option follows links, a target exists and every such target has flag 1. Missing the exact leaf, options and target set of the required reading. |
| P7 | partly | wire/src/lib.rt:2,923-924, eval/src/lib.rt:2,1176-1189, eval/specs/Lib.antt:365-377. Total, panic-free core under the language assumptions. At most 5,235 bytes, either a one-byte status 1..4 or encoded OK with one entry per witnessed stage. No equality with the input stages, unique response or independence across wire requests. |
| W1 | proved | src/main.rt:35-57,75-98,143-146 and specs/Lib.antt:32-36,43-59. Each completed frame consumes exactly four header bytes and the decoded big-endian number of body bytes in 1..262144. This is a size property of completed transfers. |
| W2 | partly | src/main.rt:172-180, specs/Lib.antt:27-29,101-107, proofs/Lib.antt:267-277. On normal return without I/O failure a clean EOF, including empty input, gives 0. No proof the wrapper reaches that return. |
| W3 | partly | specs/Lib.antt:62-75,101-107 and proofs/Lib.antt:279-290,302-332. On return without I/O failure a bad length or either short tail gives 2 and output covers only completed frames. Missing eventual exit. |
| W4 | partly | specs/Lib.antt:48-59,80-94,101-107, src/main.rt:114-131 and proofs/Lib.antt:354-374. Ordered framed output at loop boundaries and normal exits, exact bytes on successful writes. No eventual write, and OnCourse alone permits arbitrary extra input while output is at a frame boundary. |
| W5 | partly | src/main.rt:75-98,155-158,194-196, specs/Lib.antt:50-59 and eval/specs/Lib.antt:365-377. Full reads fill the buffer exactly and frame_response preserves its argument. The stream relation accepts any CoreResponse, with no dependency on the bytes passed to the core. |
| Exact answers, sections 2-7 | partly | eval/src/lib.rt:188-191,284-451,471-482,508-509,804-841,874-892 and wire/src/lib.rt:942-959. Exact argument predicate, lookups, state updates, candidate expansion, merge and response encoding for their supplied inputs. Missing request decoding, status priority, full walk, checks and exact failure fields as one input-to-answer result. |

## Verdict and scope

CHANGES REQUESTED on proof claims for frozen rattle-gemini. No build commit was supplied. Binary SHA-256 `344656bcb90fab8f7d023f98c6f5b08f129cbf4c9eccfb0ea00141ccd9bd42e2`. The marks rate section 8 as written, including the required reading. A missing implication is a finding about proof coverage. Only deliberately changed copies produced the wrong answers described below.

The common stage contract is eval/src/lib.rt:910-912. It takes ValidTable and ValidStage. StagePromises limits the class and path count and makes forbidden and unknown paths empty. PossiblePromises applies below class 3, with code and detail 0 and word 65535. The proof actually picks the loop's chain, used options, merged arguments, leaf and recursion bit (eval/proofs/Lib.antt:1647-1706). The concern is what the checker requires those values to mean. In particular, a lookup proved exact for its argument does not prove the caller supplied the right argument.

## Reproduction and trust

The frozen specification SHA-256 matched `b70a91b60704e18c077020696f7c3c552011d05f8159c24ba7c66e89b55159a4`. From an empty audit directory with only the frozen package, launch files, report and spec copied, no previous output, ran `nice -n 15 ./check.sh` via the supplied offline runner. Bazel built //commands/... (six targets), including theorem checks of wire, eval and commands and the binary verdict before publication. Standard toolchain cache hits occurred. Both cmp and SHA-256 matched the frozen 182,936-byte out/commands. Section 9.2/3/4 passed 128/10/11 cases, plus lengths, framing, 200 fuzz frames, 40 limit/table cases, 1,500 differential requests (21/22 codes), 500 shrinking pairs (507 non-UNKNOWN comparisons) and streaming/bad-tail checks. Byte-at-a-time writes by the test do not force one-byte kernel reads.

Inspected all three BUILD.bazel files and package file types. Counted 24 wire, 29 eval and 6 wrapper functions with `rg -c '^(pub )?fn ' pkg -g '*.rt'`. Checked attributes, imports and source for axioms, proof holes, foreign interfaces and opt-outs. No package axioms, foreign code, exemptions, skipped proofs or timeouts found. Only local crates and std, no unproved modules or proved=False. In the mounted toolchain bazel/rules.bzl:240-250,410-417,463-485, proved builds default to the verdict path. whole_program=True selects O3 optimization, not proof coverage. The verdict printed no axioms. The mounted docs/THREAT_MODEL_DETAILS.md:69,83,91,266 describe the foreign and logical axiom lists, rejection of holes and dependency checks. No separate 59-item verifier log is claimed.

Trust includes the supplied Rattle compiler, proof kernel, standard library and runtime, Linux stream model and machine. docs/GUIDE.md:93-97 and docs/THREAT_MODEL_DETAILS.md:27,162 qualify totality by scheduling and resources and always-IO by completed calls. No independent proof of memory/stack sufficiency, kernel or compiler correctness. The wrapper assumes working streams as in section 8.

## Findings against REPORT.md

**Blocking, lines 6-9 and 11-13.** “L4 Promises (11/12 proved for every input, 1/12 tested)” overstates the connection to the request. For example, line 8 says “**P2** (exact max effect of chain & used options): **Proved** on `eval::eval_stage` -> `process_request` -> `main`.” The maximum is exact over the lists the proof supplies. ValidUsedOpts checks bounds alone. WordAccounted accepts an option witness anywhere at the given index. ValidArgRef checks a suffix against an existing descriptor, without selecting the required slot. Even the parser postconditions (eval/src/lib.rt:605-626,711-732) need only some used option at that word on success. Add a relation from the actual words to the complete section 4 reading, including every cluster letter, option value, operand slot and end marker. Use that relation for all five possible-entry promises. Until then qualify them as partial.

**Blocking, lines 13-14.** “**P7** (total, panic-free, deterministic, valid `CoreResponse` `<= 5235` bytes, 1 entry/stage): **Proved**” conflates the internal stage count with the input count. The process loop really does track its decoded stages (eval/proofs/Invariants.antt:291-303 and eval/proofs/Lib.antt:466-501). But CoreResponse never uses its body parameter. Both one-byte answers 1 and 2 satisfy it for every body. ValidRequest (wire/specs/Lib.antt:20-80) enforces selected structural bounds and uniqueness, without any byte-to-field correspondence. Determinism and locality are plausible from the pure code and the arguments at eval/src/lib.rt:1185. The predicate proves neither. Specify decoding as a function of the actual bytes, each entry as a function only of table, stage and index, and bind the output to that composition.

**Blocking, line 14.** “**W1–W5** (4-byte BE32 length + body, clean EOF exit 0, bad length/truncation exit 2 with no response, IO error exit 1, per-frame ordered output, unchanged core body/response): **Proved**” overstates W5. The empty-slice experiment below passed. Require an input/output graph for the actual core in FramedStream, or track its call arguments and result explicitly, independently of full decoder correctness.

**Should fix, line 14.** Exits constrains return, always io constrains completed calls. Neither forces progress. At specs/Lib.antt:86 any input with empty output can select the empty completed prefix, even after multiple complete frames. The other branch allows a prefix of framed output. The actual loop and successful write contracts give stronger boundary evidence than that disjunction. src/main.rt:134-140 drops the number written. The stream model gives an upper bound, without a positive lower bound (library/std/specs/System/Io.antt:138-145). Even granting positive progress for working writes, the wrapper has no checked termination measure. State W2-W4 conditionally, or prove progress under explicit stream assumptions and relate each read/write phase to the next completed exchange.

**Note, lines 5 and 10.** “Full wire decoder (`scan_payload`/`parse_request`) and `eval_stage` error-code equivalence are **tested, not proved**.” Agreed. The gap extends to successful selections too. scan_payload only promises a status at most 4 (wire/src/lib.rt:280-281), parse_request has no functional postcondition (496), and unknown_entry and forbidden_entry pin only class and empty paths (eval/src/lib.rt:95-108). “**P4** (smaller table never allows more): **Tested, not proved** on `eval_stage`.” Agreed. The model theorem is real, imported at eval/proofs/Lib.antt:5. It needs a proved correspondence in both directions for non-UNKNOWN results. L0 was observed and the safety and core totality checks support L1/L2 within the stated trust limits.

## Changes to the audit copy only

Each trial changed one .rt line relative to the frozen package, without touching specifications, proof scripts or build options. In the supplied ./run container, ran `bazel --output_user_root=/work/.cache/bazel build --jobs=4 //commands:commands` for each trial. A refusal means the changed implementation failed theorem checking. It does not imply a complete statement. For successful builds compared actual framed outputs with the unchanged program on invented section 9 data.

| Promise | Changed line under pkg/ | Observation |
|---|---|---|
| W1 | src/main.rt:152, weight 255 for header byte 2 | Refused at decode_u32_be-returns. Length 256 would become 255. |
| W2 | src/main.rt:180, clean EOF returns 2 | Refused at proofs/Lib.antt:275, needed 2 = 0. |
| W3 | src/main.rt:190, truncated body returns 0 | Refused at proofs/Lib.antt:327, needed 0 = 2. |
| W4 | src/main.rt:196, pass empty slice to write_all_fd | Refused at write_all_fd-requires and proofs/Lib.antt:370. A full request would have no response. |
| W5 output | src/main.rt:167, append zero instead of each response byte | Refused at frame_response loop preservation. |
| W5 input | src/main.rt:194, process_request gets [0..0] | **Accepted.** All seven samples, including the single demo stage, gave the one-byte MALFORMED body instead of OK entries. |
| P1, P2, P5, P6 | eval/src/lib.rt:740, use constant letter a as the short lookup key | **Accepted.** Added synthetic no-value options m (effect 2), s (SENDS), r (RECURSES) to the demo fixture for both runs. An unlisted z, m, s at position 1 and r without a target all became class 0. Baseline class/code pairs in hex were 04/05, 02/00, 03/13 and 03/15. The unchanged helper still looked up its supplied key exactly. |
| P3 | eval/src/lib.rt:1073, ignore FILLS_FIRST when assigning slots | **Accepted.** The section 9 scan stage with separate pattern and one path kept class 0 and lost its only path (word 3, offset 0). |
| P7 input count | wire/src/lib.rt:615, divide decoded stage count by two | **Accepted.** Six one-stage samples gave OK with zero entries (body 00 0000), the two-stage sample gave just one. |
| Exact encoding | wire/src/lib.rt:966, emit class in place of code | Refused at encode_ok loop-p-init, line 970. A class 2 success would carry code 2. |
| P1 | eval/src/lib.rt:920, reject a directory mismatch only when the slash is at zero | Refused at eval/proofs/Lib.antt:1115, directory-match evidence missing for a non-root prefix. |
| P2 | eval/src/lib.rt:1168, always output class 0 on success | Refused at eval/proofs/Lib.antt:1705, maximum witnesses no longer type-check for class 0. Also changed generated fields at 1207-1214. |
| P3 | eval/src/lib.rt:1161, force offset 0 | Refused at eval/proofs/Lib.antt:1635, appended path no longer matches the candidate for a nonzero offset. |
| P5 | eval/src/lib.rt:1135, check only positions above 1 | Refused at eval/proofs/Lib.antt:1711, missing the no-send fact at position 1. |
| P6 | eval/src/lib.rt:1141, check FOLLOWS only without a target | Refused at eval/proofs/Lib.antt:1726 on any_follows = false. The tactic hit its lemma-instance limit on this mutant. This is a failed proof, not an independently generated counterexample. |
| P7 progress | eval/src/lib.rt:1187, advance position by zero | Refused at eval/proofs/Lib.antt:488 and process_request loop-pos-smaller, line 1184. A nonempty stage list would lose the decreasing measure. |
| Exact error | eval/src/lib.rt:26, change UNKNOWN_VERB from 1 to 2 | **Accepted.** The missing-verb sample returned class 4 code 2 instead of class 4 code 1. |

In total, 12 of 17 changed programs failed theorem checking and five built with observed wrong answers. These are targeted checks of the statements, not an estimate of error rates or a rerun of the builder's four historical edits. No private cases, external scoring, speed claim or builder time ledger were audited.

After restoration, a fresh binary verdict passed again, cmp matched the initial executable, and diff -qr found no package changes against the frozen source.

## Line counts and readability

Physical lines including comments and blanks, excluding tests and build files from the three categories. By file location the builder's line 29 totals reproduce exactly, 2,369 .rt, 979 specs, 4,850 proofs and 2,056 tests. Counting inline contracts, proof marks and ghost imports as specification moves 352 .rt lines. This gives **2,017 program, 1,331 specification, 4,850 proof**. The two P4 files contribute 387 specification and 1,147 proof lines. The proof count includes invariants. No generated code.

```sh
wc -l pkg/{,eval/,wire/}{src/*.rt,specs/*.antt,proofs/*.antt} pkg/tests/*.py
awk '
  FILENAME ~ /\/specs\// { spec++; next }
  FILENAME ~ /\/proofs\// { proof++; next }
  /^#!?\[(total|never_panics)\]/ { spec++; next }
  depth || /^[[:space:]]*(ghost|requires|ensures|always)[[:space:]]/ {
    depth += gsub(/{/,"{") - gsub(/}/,"}")
    spec++; next
  }
  { program++ }
  END { print program, spec, proof }
' pkg/{,eval/,wire/}{src/*.rt,specs/*.antt,proofs/*.antt}
```

A reader new to Rattle can find the numbered comments beside PossiblePromises and FramedStream and follow the short main loop. The difficult part is seeing what the names leave open. Reading ValidUsedOpts, WordAccounted and CoreResponse alongside the comments reveals the missing links. A short index mapping each promise to its entry point, hypotheses, witnesses and remaining gaps would make the report easier to verify without learning the proof tactics.
