| Claim | Mark | Checked statement about the running program and scope, relative to pkg/ |
|---|---|---|
| Exact answers, L3 | proved | src/wire.rt:184-203 equals specs/Checks.antt:179-192 for every body. This covers decoding, status priority, classification and encoded answers. Section 10 defines L3 for the core. Section 7.1 process obligations are separate below. |
| P1 | proved | src/checks.rt:239-243, specs/Promises.antt:108-125,159-173,205-211,232-233 plus specs/Reading.antt:132-242 and specs/Checks.antt:104-115,148-152. A possible answer comes from the precise walk, exact members, valid values and fitted operands. The independent grammar alone is weaker. |
| P2 | proved | specs/Promises.antt:140-145,213-214 and proofs/Grammar.antt:691-708. The class occurs among the selected effects and bounds each from above. |
| P3 | proved | specs/Promises.antt:177-195,216-221 and proofs/Kept.antt:608-645. Both directions of candidate membership, strict tuple order and in-word bounds. Flags follow from specs/Checks.antt:40-59. |
| P4 | proved | src/checks.rt:243, specs/Promises.antt:238-280, proofs/Smaller.antt:778-781. Deleting exactly the four allowed kinds of items preserves the full entry whenever the smaller result is not class 4, including class 3. Only the larger table must be good in this theorem. |
| P5 | proved | specs/Promises.antt:130-138,223, proofs/Kept.antt:536-554. No selected node or option has SENDS when possible at positive position. |
| P6 | proved | specs/Promises.antt:197-201,225-229, proofs/Kept.antt:556-563,679-693. Recursive success requires the precise no-target pipe exception or a target, no FOLLOWS and flag 1 at every target start. |
| P7 | proved | src/main.rt:3, src/wire.rt:184-203, specs/Checks.antt:174-192, proofs/Numbers.antt:189-203. Total and panic-free in the Rattle model, deterministic bytes, one entry per stage from table, position and that stage alone. |
| W1 | proved | specs/Frames.antt:15-34, src/main.rt:25-44,62-67,91-107, proofs/Wrapper.antt:91-109 tie a served request to four actual header bytes and exactly the decoded number of body bytes. |
| W2 | partly | specs/Frames.antt:74-90, src/main.rt:83-88,111-115. Successful-stream exit at a frame boundary with EOF must be 0, including empty input. No obligation to reach exit. |
| W3 | partly | specs/Frames.antt:26-34,46-53,80-90. A broken final frame contributes no response and requires 2 on return. No obligation to return. |
| W4 | partly | specs/Frames.antt:46-72, src/main.rt:50-59,85-108, proofs/Invariants.antt:196-200. Ordered response prefixes, direct writes and drained output on successful return to the frame loop. No eventual completion guarantee or explicit next-length action event. |
| W5 | proved | src/main.rt:69-80,103-107, proofs/Wrapper.antt:91-109, specs/Frames.antt:19-34, proofs/Numbers.antt:259-260. At the actual call the full read body supplies respond, and frame preserves its answer with correct length. Delivery is W4. |

## Verdict and scope

CHANGES REQUESTED for the proof coverage claim on frozen rattle-opus. No source commit was supplied. [One sentence on internal rules left out.] Executable SHA-256 is `52149cd6f38e1c387f0691a6b578b07dca8376d63af8410e12311ee76e65858c`. The review found no wrong answer in the frozen core. All marks use section 10's whole-program standard, with a comparison of formal definitions to English [made by the auditor, GPT-6.3 Astra]. No checker establishes the meaning of English.

**How the statements compose.** All P1-P6 rows use the same executable entry contract, src/checks.rt:239-253. Its good-table precondition is established after decode and limits by src/wire.rt:187-200. The postconditions conjoin exact answer, Promised and SameIfSmaller. See proofs/Checks.antt:31-42. The projection in proofs/Grammar.antt:691-695 ties the witness to the actual walk's parts and arguments. proofs/Kept.antt:615-645,648-713 obtains it from successful walk and settlement, excluding both error branches for possible results. Thus the effect, send, paths and recursion results apply to the selected parts, even though the existential record by itself forgets the link. P4's smaller entry is the pure specification, which is also the checked result for every good smaller table. P7's list lemmas refer to the exact function in the response contract. The encoding and the loop invariant are specs/Checks.antt:156-176 and proofs/Invariants.antt:181-187. proofs/Numbers.antt:148-150,215-225,233-260 apply the size bounds, giving at most 5235 bytes. The list lemmas by themselves say nothing about an arbitrary binary.

## Build evidence

The frozen commands-spec.md and the assigned round1 file both hash to `b70a91b60704e18c077020696f7c3c552011d05f8159c24ba7c66e89b55159a4`. I copied only pkg, .arm, run, commands-spec.md, build.sh and check.sh into the new audit directory. No out, .home or checkpoints. I ran `./check.sh` with the supplied offline runner. It calls the package build, then tests its output. The clean build showed theorem checking, verdict checking and publication. Bazel reused toolchain cache entries. The output is a 155064-byte static PIE matching the frozen hash. There were 153/153 example successes, a passing frames suite and 60038 matching requests (60000 random with seed 11 plus 38 fixed, all five classes, five statuses and 22 codes). I did not rerun the reported 1.6 million cases, the builder's 31 mutants, performance runs or hidden tests.

pkg/BUILD.bazel:1-8 declares one O3 whole-program binary with only std. No foreign deps, axiom list, unproved option or proof exclusion. I checked the source and AnTT declarations for escapes, the module lists in src/main.rt:5-9, specs/Lib.antt and proofs/Lib.antt, and the container's bazel/rules.bzl:235-251,383-396,464-481. The proved path publishes the verdict executable. A developer trial alone cannot do that. No user axiom, foreign implementation, skipped proof or timed-out proof was found in the frozen submission. Four explicit exceptions to totality remain checked for panic freedom and their contracts. They are fill, write_all, serve and main at src/main.rt:23,48,83,111. proofs/Guarantee.antt:13-21 fixes the main claim including total = none. The trust boundary includes the Rattle front end, AnTT, standard library contracts and stream model, semantics, target model and build driver. I did not independently validate the toolchain. Rattle docs/GUIDE.md:93-97 and docs/THREAT_MODEL_DETAILS.md:27 qualify totality by scheduling and available resources. No resource bound for the entire heap or stack is proved here.

## Findings and differences from REPORT.md

**Blocking for L4.** REPORT.md:3 says “L0 to L4 are reached.” Line 35 correctly limits this with “The wrapper has no proof that it makes progress (it may wait for input).” Even with working streams and all input supplied, the proof allows internal divergence. src/main.rt:23-34,48-53,83-88,111-115 and proofs/Guarantee.antt:13-21 give safety on prefixes and a postcondition on return. This distinction matters for EOF, invalid input and completed frames, even when there is nothing left to wait for. Smallest reporting change is to mark W2-W4 conditional on progress. For full credit prove progress per frame and on terminal events under explicit successful stream assumptions, including positive progress on writes. The std Writes model in library/std/specs/System/Io.antt:138-145 has an upper bound on the returned count and no strict lower bound.

**Should fix.** REPORT.md:31 says “`Serving` says: the input is complete frames and an unfinished rest, the output is the framed responses of just those frames, in order, but for what is still being written, and while something is being written nothing more has been read.” In specs/Frames.antt:46-72, AllAnswered permits *any* tail. Take two complete frames read and zero bytes written. Choose input and output empty, Serves.nothing, and tail equal to both frames. Every successful read prefix qualifies. Answering also permits waiting to span both responses. Thus even servicing both lengths before the first write can fit this predicate. HasFailed only tests the last exchange. The code at src/main.rt:90-108 and the State [] [] loop invariant impose more structure. Model pending input as a proper frame prefix, bound output debt to one response and specify the transition before the next length is acted on, or narrow the description. The stream observation is bytes written on descriptor 1. Direct writes have no user-space flush buffer.

**Should fix in the description of independent coverage.** REPORT.md:26 says “P1 is a grammar of a stage: a possible entry has a derivation in it”. This literal claim holds. Treating that grammar as the full reading required at commands-spec.md:303 would be too strong. In specs/Promises.antt:50-62,101-105, no_more plus cluster can swallow a lone dash with no use at all. A zero-operand leaf with no options can thereby derive a possible result for a verb and a lone dash. Section 4.2 requires an operand and 4.4 rejects it. The frozen specs/Reading.antt:202-217 and specs/Checks.antt:104-115 do reject it. Also, letter permits OPTIONAL to continue, letter_with permits empty or equals-leading cluster suffixes when they fit, and Words lacks WORD_STYLE dispatch, repeat and interleave checks. Settles checks slots without min/max. A WORD_STYLE word can consequently be assigned different options, effects, paths, sending or recursion in the standalone witness. For an independent statement, index the witness by the successful section 4 walk and settlement with matching parts and arguments, or enforce the omitted grammar constraints. The combined frozen proof already uses the precise walk. This finding does not establish a wrong frozen answer.

**Note.** REPORT.md:34 says “That it matches is **tested, not proved**”. Correct for the English-to-formal translation. Line 38 also correctly distinguishes separate list and size theorems from function clauses. My L3 mark applies to the whole-program equality with that transcription after the manual audit below. If exactness includes the process obligations too, the combined sections 2-7 claim is only partial because of section 7.1.

## Mutation checks

I made separate package copies in the runner's disposable overlay. The unmodified commands.dev trial passed. The following are program-only changes with the original statements and proofs. Each refusal names where it failed. A local equality refusal shows the package notices a change, without establishing that the independent promise would catch a shared transcription error. Trials check obligations and do not publish a verdict. I used full Bazel verdicts for the positive controls described below.

| Claim | Change and witness | Checker evidence |
|---|---|---|
| L3 | src/wire.rt:11 return 04 for truncated opcode-1 payload | Refused, proofs/Checks.antt:50 wire-respond |
| P1 | src/reading.rt:138-149 fits accepts unlisted WORD operand | Refused, proofs/Reading.antt:24 |
| P2 | src/checks.rt:175 keep max at zero for effect 2 | Refused, highest loop preservation at 173 |
| P3 | src/checks.rt:96 omit a separator with exactly one byte left | Refused, proofs/Checks.antt:17 add_candidates |
| P4 | src/checks.rt:253 return UNKNOWN if table has two nodes. Delete unrelated node and a known leaf succeeds | Refused, proofs/Checks.antt:37,42 including the smaller clause and entry answer at 253 |
| P5 | src/checks.rt:229 start checking sends at position 2, allowing a sender at 1 | Refused, proofs/Checks.antt:29 judge |
| P6 | src/checks.rt:90 clear first recursive target flag | Refused, proofs/Checks.antt:17 add_candidates |
| P7 | src/wire.rt:199 use pos for a single stage and 1 otherwise, changing first-stage SENDS when a second stage is appended | Refused, proofs/Checks.antt:50 wire-respond loop |
| W1 | src/main.rt:66 multiply second length byte by 256, misreading 65536 | Refused, number_of return at 66 |
| W2 | src/main.rt:94 return 2 at empty EOF | Refused, serve return at 94 |
| W3 | src/main.rt:97 return 0 on a one-byte header | Refused, serve return at 97 |
| W4 | src/main.rt:57 discard the entire buffer after a short write | Refused, proofs/Wrapper.antt:86 remaining suffix |
| W5 | src/main.rt:78 omit response body, leaving only header | Refused, frame return at 79 |

Three further refusals clarify the checks. A continue without decrement in src/wire.rt:60 failed the list loop's decreasing measure (P7). Dropping the first byte before calling respond at src/main.rt:107 failed proofs/Wrapper.antt:109 (W5 input). Rejecting exactly 262144 failed the serve exit goal at line 101 and also invalidated a generated field name. The initial P7 trial inferred an integer instead of a natural for the unused position, so I excluded it and used the type-preserving variant in the table. The 13 rows are separate refusals, excluding these extra trials.

### Full verdicts that accepted a defect

I built the unmodified target and five more targets with the same rattle_binary settings in one offline Bazel build. All six passed. I then ran all six binaries. These are counterexamples to overreading particular statements. Only the three stall variants leave the entire formal specification unchanged. Neither shared parser change is present in the frozen source.

* **W2, W3, W4.** Each variant adds one empty infinite loop, respectively instead of returning DONE at src/main.rt:94, instead of returning BROKEN at line 97, and guarded by got == 4 before write_all at line 107. The first trials lacked the generated invariant field. I supplied only `loop = λ _. true ≡ true` in proofs/Invariants.antt:200. No contract, existing invariant, guarantee or formal definition was weakened. The three verdict binaries respectively stalled on empty stdin, one zero header byte then EOF, and a complete one-byte body with opcode 02 then EOF. Each was stopped by the test timeout with no output. The unmodified build exited 0, exited 2, and wrote 0000000102 then exited 0 respectively. The loop itself establishes nonprogress, independent of timeout speed. An alternative continue inside write_all broke generated proof names and is inconclusive.
* **P1 and L3 translation.** Changing only the minimum option-like length from 2 to 1 in src/reading.rt:345 and specs/Reading.antt:203 let the lone dash vanish via the empty cluster. No proof text or Promises definition changed. For the zero-operand leaf t, stage [t, -], the original returned UNKNOWN 0F at word 1. The verdict mutant returned READ 00. This isolates an actual omission in the grammar.
* **P2, P3, P5, P6 and L3 translation.** I changed the style test at src/reading.rt:377 and specs/Reading.antt:216 to use mask 8 in place of 4 and aligned just the corresponding case splits in proofs/Grammar.antt:536,569 and proofs/Smaller.antt:472,531. Promises.antt and Kept.antt stayed identical. On a WORD_STYLE leaf t with no operands, -a NONE, -b SEPARATE TEXT, and -ab SEPARATE TARGET PATH of effect 2 with RECURSES, [t, -ab, x] should select the whole name. The original gives class 2 and (2,0,1). The mutant gives class 0 and no paths. Using SENDS on the whole name instead and preceding the stage with [t], the original gives FORBIDDEN 13 and the mutant READ. The shared model can select the wrong options while proving true facts about its own selection. This is why the manual check of selection matters.

The two shared-model experiments illustrate sensitivity to transcription. The wrapper experiments are stronger evidence against unconditional L4 because they preserve even the formal model.

## Rule-by-rule comparison

Section 2 lines 17-33 also match W44-47, C126-142,156-176 and R62-70 for stage nonemptiness, empty individual words, class fields, default word, path encoding and one independent entry per stage. Line numbers on the left refer to the checksum-verified commands-spec.md. B, T, R, C, F and W on the right mean Bytes, Tables, Reading, Checks, Frames and Wire under pkg/specs, with extension .antt. Each row compares the transcription, separately from the strength of the standalone promises.

| # | Text | Formal rule and result |
|---|---|---|
| 1 | 90 PATH | R52-58 checks nonempty and requires the listing node's STDIN for a single dash via R145 or C79. Matches. |
| 2 | 91 NUMBER | R16-22, B35-36 strip one optional sign then require 1..18 ASCII digits. Matches. |
| 3 | 92 WORD | R56, B6-15 exact byte membership, empty list fails. Matches. |
| 4 | 93 HOST | R24-30, B41-52 enforce a nonempty alphanumeric or colon start, allowed tail and 253 ceiling. Matches. |
| 5 | 94 URL | R32-49, B54-57 take first delimiter, fold only scheme capitals, demand a nonempty suffix and validate all bytes. Matches. |
| 6 | 95 TEXT | R58 accepts kind 6 even for empty strings. Matches. |
| 7 | 101 directories | T64-85 special-cases root, checks visibility and rejects empty, dot and double-dot components. Matches. |
| 8 | 102 node names | T87-88, B59-61 reject empty, initial dash, slash, equals and invisible bytes. Matches. |
| 9 | 103 duplicates | T113-138,159-165 reject duplicate paths globally and duplicate option names locally. Matches. |
| 10 | 104 spellings | T90-105, B47-49 distinguish long first non-dash, short alphanumeric and WORD_STYLE extended alphanumeric start, 62-byte suffix bound. Matches. |
| 11 | 105 leaf | T145-152 check min, max, slots iff max positive and two slots for FILLS_FIRST. Matches. |
| 12 | 106 group | T153 forbids counts, slots and FILLS_FIRST, leaves other flags alone. Matches. |
| 13 | 107 arguments | T108-111,155-162 allow TARGET only for PATH, words only for WORD/URL, no empty members. W56-65 dummy NONE argument passes harmlessly. Matches. |
| 14 | 99,109 coverage | T159-165 visit even unreachable nodes. No parent test or uniqueness test on words or directories. Matches. |
| 15 | 119 directory lookup | B78-81, R78-87 take last slash, distinguish empty prefix from a literal slash prefix, check exact directory. Matches. |
| 16 | 121 first node | R233-241 look up singleton path only. Directory failure 02 precedes missing verb 01, both word zero. Matches. |
| 17 | 126-133 terminator | R202-217 check interleave before dashes, reject group or missing flag, then set ended. Matches. |
| 18 | 134-144 ordinary words | R189-203,211 and R98-107 treat a single dash as plain, extend group path and reset seen, append leaf operands including later terminators. Matches. |
| 19 | 141,167 end | R226-231 prioritizes pending missing value at n-1 over missing subcommand with no word. Matches. |
| 20 | 150-153 long lookup | R160-165,216, B68-71 split on first equals only and select exact current option for double dash or WORD_STYLE. Matches. |
| 21 | 154,161 repeat | R120-139,165,179 test per-node seen names before mode, including earlier cluster letters. Matches. |
| 22 | 155 attached long | R166-169 NONE gives 06, SEPARATE 08, others take even an empty suffix. Matches. |
| 23 | 156 missing attachment | R154-158 NONE and OPTIONAL alone, ATTACHED 07, others pending. Matches. |
| 24 | 160-162 clusters | R174-180 lookup dash plus one byte, preserve unknown byte as detail, only NONE continues. Matches. |
| 25 | 163-165 cluster rest | R181-183 reject SEPARATE or initial equals on nonempty rest, use at+1 otherwise. Empty follows R154-158. Matches. |
| 26 | 167 separate | R205-208,228-229 handle next word before dispatch, reject option-like value at its own index, take single dash. Matches. |
| 27 | 169 value | R142-151 check listing node STDIN and return 0D at value word. Matches. |
| 28 | 173-176 count | C17-28,104-111 shift once for any FILLS_FIRST, test too few then too many at operand max minus shift. Matches. |
| 29 | 177-179 slots | C30-35,70-83 clamp slot to last, skip values for numbering and validate in order. Matches. |
| 30 | 183-186 offsets | R149,169,183,199,208 and C50-59 put non-dash PATH first at argument start. Matches. |
| 31 | 187 separators | C39-44,59 emit once per matching position with a nonempty suffix in any kind, no recursion flag. Matches. |
| 32 | 189 limit | C64-83,112-115 append in word order, finish validation before rejecting more than 64. Matches. |
| 33 | 196 effect | R91-116,132-139 and C96-98,126-128 name first effect 3 in chain/option order at spelling word. Matches. |
| 34 | 197 selector | C88-91,130 combine all node bit 64 and option bit 16 before sending. Matches. |
| 35 | 198 sending | C131 uses positive position with node mask 16 or option mask 2. Matches. |
| 36 | 199-202 recursion | C46-48,93-94,120-124 use masks 32/4, exclude dash targets, exempt only leaf PIPE_STDIN with no target after pipe, then FOLLOWS before NO_TARGET. Matches. |
| 37 | 204 success | C50-59,100-102,134-140 maximum effect, only first target candidate flagged when recursive. Matches. |
| 38 | 29,206-231 codes | R62-70,132-242 and C104-142,148-152 cover 00, 01..10 and 11..15 hex in the specified classes, empty error paths, defaults and first-error order. Matches. |
| 39 | 237-247 lengths | F11-34 use four big-endian bytes, exact body size 1..262144, encode response length. Matches for served frames. |
| 40 | 237,247 process | F38-90 constrain successful transfers and returning exits. Partial for eventual response, timing and exit. See findings. |
| 41 | 239-244 lists | W20-47 read big-endian u16, consume exactly the size/count or fail, require nonempty node paths and stages. Matches. |
| 42 | 254-257,265-270 fields | W49-78,81-89 decode in order, node kind 0..1, effects 0..3, mode 0..4, option flags below 64, arg kind 1..6 and flags below 2. Only mode 0 omits arg. Matches. |
| 43 | 258-260 response | C156-176,188 emit ordered entries, big-endian counts and offsets, path flags last. Matches. |
| 44 | 276-282 status | C179-192 and W81-89 give opcode priority, then full decode including trailing bytes, limits, good table, stages. One-byte errors and OK zero stages. Matches. |
| 45 | 288-291 local limits | T24-38,53-54 bound dirs 8 by 256, nodes 512, path depth 4, options 128 per node and names, path words and listed strings 64 bytes. Matches. |
| 46 | 290,292-293 totals | T28-29,37,40-56 bound slots and separators 4, words 64 per list, 2048 combined including slots and options, 4096 options overall. Matches. |
| 47 | 294-297 stages | T57-60 bound stages 16, total words 512, each word 4096 and aggregate bytes 24576. Matches. |

## Counts and readability

I ran `for i in src specs proofs tests; do wc -l pkg/$i/* | tail -1; done` on the frozen package. Physical lines include blanks and comments, with inline contracts and prove! counted in the program, invariants in proofs, and no build files. Program 1643, specification 1160, proof 3457, tests 944. REPORT.md:12-15 gives 1640, 1160, 3460, 940, consistent with rounding.

A reader new to Rattle can locate the numbered fields of Kept, the separate deletion relation and the frame constructors from the report. The matching names, comments and short definitions help. Reading their full force takes more work. In particular, a witness need not be unique, AllAnswered leaves its tail unrestricted, and total = none affects every exit claim. A short map linking entry, the exact walk, StageRead and the two loop invariants would make those limits easier to see without following generated proof goals.
