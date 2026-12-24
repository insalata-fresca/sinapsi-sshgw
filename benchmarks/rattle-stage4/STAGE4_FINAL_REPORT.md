# Stage 4 Final Report: Blood `v0.0.20` on the Same Filter

- **Run:** 2026-12-23, 20:31 to 23:42 UTC
- **Specification:** [v1.2](../../docs/rattle-stage1-spec.md), 564 lines, unchanged since Stage 1 (SHA-256 `e79c37bb...`)
- **Toolchain:** [Blood](https://github.com/anomalyco/blood) `v0.0.20`, commit `aca318dd`, `clang` 19.1.7, no network during the builds
- **Builders:** Claude Opus 5.6, GPT-6.3 Astra and Gemini 4 Neon, one build each, blind to every other build
- **Data:** [`stage4-summary.json`](stage4-summary.json)

## 1. Results

**Blood `v0.0.20` is an early pre-alpha, and nothing here is a proof.** Its [security policy](https://github.com/anomalyco/blood/blob/v0.0.20/.github/SECURITY.md) says: "Contracts: `requires` and `ensures` are checked while the program runs. They are not proofs." It also says that the ownership checker "still accepts some unsafe programs". In the terms of this benchmark every Blood build is level `L1`: compiled, tested, with checks at run time.

**There is one build for each model.** Three builds do not rank a language or a model. Every number below describes these three programs.

1. **All three builds are correct on every check.** Each passed 206,493 of 206,493 checks on its first scoring call. On 20,559 recorded frames and 1,700 stress frames the answers were byte for byte those of the Go reference.
2. **They took 1,041 to 1,404 seconds,** 1.41 to 2.48 times the plain Rust build of the same model.
3. **They caught 32 of 33 bugs planted in the core, and 3 of 3 in the wrapper.** Section 3 is about the one that got through. It is the most useful result of this stage.
4. **Contracts caught 20 of the 33 core bugs, and all 20 also stop the release binary** with exit code 101 instead of a wrong answer. Tests caught each of these 20 as well.
5. **They are fast.** They stream 48,503 to 76,690 frames per second. In the same session `rust-astra` reached 87,522 and the Go reference 21,306. `blood-astra` shows no clear difference from `rust-astra`. The other two reach a little more than half its rate.

## 2. Scorecard

| Build | Model | Auditor | Level | First pass / final | Ratio to Rust | Checks | Binary, stripped | Must-read lines |
|---|---|---|---|---:|---:|---:|---:|---:|
| `blood-opus` | Claude Opus 5.6 | GPT-6.3 Astra | `L1` | 514 s / 1,404 s | 1.41x | 206,493 | 138,608 B | 982 |
| `blood-astra` | GPT-6.3 Astra | Claude Opus 5.6 | `L1` | 340 s / 1,041 s | 2.48x | 206,493 | 144,960 B | 602 |
| `blood-neon` | Gemini 4 Neon | Claude Opus 5.6 | `L1` | 745 s / 1,239 s | 2.41x | 206,493 | 143,392 B | 1,497 |

- Each audit rebuilt the binary from source, without network, and got the same bytes.
- Every build carries two caveats: `CAV(pre-alpha-ownership)`, because memory safety rests on a young checker, and `CAV(TCB-shim)`, because the input and output wrapper is tested and not proved.
- The wrapper rules `W1` to `W5` are tested in all three builds.
- Token use was not measured.

## 3. The bug that got through

**`blood-neon` accepts bug `M02`, and all 28 of its tests pass.** It has a contract, an exhaustive model and a property for exactly the rule that `M02` breaks. Each of the three looks in the right direction and misses it for a different reason.

### 3.1 The rule and the bug

A request holds a path. The specification (section 5.2, step 6) checks it against the protected rules in two spellings: as the client wrote it, and in canonical form, with `.` and `..` resolved. If either one is protected, the answer is a denial. The specification calls this invariant `I1`.

`M02` checks the written spelling twice and the canonical one never:

```diff
-    let prot_c: bool = is_protected_key(key_c.view_of(), body, safe_spans, prot_spans)
+    let key_first: Vec<u16> = utf8_to_key(path)
+    let prot_c: bool = is_protected_key(key_first.view_of(), body, safe_spans, prot_spans)
```

With `/demo/dev/**` protected, the path `/demo/x/../dev/tty` must be denied, because it is `/demo/dev/tty`. The mutant allows it.

### 3.2 Three defences, three reasons

| Defence in `blood-neon` | What it checks | Why it stays silent |
|---|---|---|
| Contract on `decide_path_verdict` | if a "protected" flag is set, the verdict is a denial | The bug is in how the flag is computed. The function receives a false flag and decides correctly |
| Finite model, `pkg/verify` | all 128 combinations of the seven flags, and every tightening of them | It is exhaustive, and it starts from the same flags |
| Property `i1_protected_dominance`, 500 trials | recomputes both spellings from the request and compares the verdict | The rule is right. In 500 random trials no input ever separates the two spellings in this direction |

**The contract was meant to be stronger.** The audit of this build records that the builder first wrote a postcondition over the real rule lists. Blood refused it with `totality_violation`, because a contract clause may only call functions that the compiler accepts as total. Two open issues describe other contracts that this check refuses, [#2211](https://github.com/anomalyco/blood/issues/2211) and [#3668](https://github.com/anomalyco/blood/issues/3668). The builder then moved the contract down to the flags. `blood-opus` met the same rule and solved it the other way: it wrote the matching functions with bounded `for` loops that allocate nothing, so its contract recomputes both spellings from the real lists. That contract catches `M02`, also in the release binary.

**The property needed luck.** To show `M02`, one trial must draw a path whose canonical form differs from its written form, and a protected rule that matches only the canonical one. The property draws paths of up to 19 bytes from 9 symbols, and rules of up to 10 bytes from 10 symbols, independently of each other.

| Property for `I1` | How it builds its inputs | `M01`, written spelling unchecked | `M02`, canonical spelling unchecked |
|---|---|---:|---:|
| `blood-neon`, 500 trials | path and rules at random | trial 159 | not found |
| `blood-opus`, 5,000 trials | paths from segments such as `.`, `..` and `demo`, rules from pieces that resemble them | trial 340 | trial 243 |
| `blood-astra`, 1,000 trials | a coin toss between the two cases, written by hand | trial 2 | trial 1 |

With the same seed and more trials, the `blood-neon` property finds `M02` at **trial 1,233**. That was not bad luck:

| Measured on one million random trials of this property | Result |
|---|---:|
| Trials that show the bug | 766, about 1 in 1,305 |
| Separate runs of 500 trials that find it | 61 of 200 |
| Separate runs of 5,000 trials that find it | 196 of 200 |

**With 500 trials this test misses the bug about seven times in ten.** Nothing in its output says so.

### 3.3 What would have shown the gap

**Count the cases that matter.** `pkg/verify` already has the tool, `ReachTracker`. Two lines in the property record whether each direction was ever seen, and one line after it (`seen.assert_all()`) fails the test when a direction never came up:

```blood
let _ = seen.sometimes("only the raw path is protected", only_raw)
let _ = seen.sometimes("only the canonical path is protected", only_canonical)
```

With this change the test fails on the **correct** program, with no bug planted:

```text
[sometimes.only the canonical path is protected] sometimes 'only the canonical path is protected' was never true across 498 evaluation(s)
```

So the gap could be seen before any bug was there. The change is in [`mutations/escape/i1-count-the-cases.patch`](mutations/escape/i1-count-the-cases.patch).

Other ways that worked in these builds:

- **Build the rare input on purpose.** `blood-astra` needs one or two trials.
- **Put the contract on the real data,** as `blood-opus` does, not on flags computed before it.
- **Assert that the interesting case came up.** The `I1` property of `blood-opus` ends with `assert protected > 500`, a count of the trials that hit a protected rule. It does not tell the two directions apart, but it is the same idea, written by hand.
- **Do not read a passed property as a covered rule.** `blood-neon` has 100 percent of the flag states and 0 useful samples for one half of `I1`, and its report shows a pass for both.

### 3.4 Do it again

The commands are in the [README](README.md#repeat-the-escaped-bug). They need the public compiler, this package and about five minutes.

### 3.5 Three notes for Blood

These are observations on `v0.0.20`, the newest release when the run began. Where Blood has changed since, the note says so.

- **`ReachTracker` is hard to find.** It is described in the README of `pkg/verify`. The language guide (`docs/`) and the agent skill (`skills/`) in the same release do not mention it. All three builders had these documents. None used it.
- **Neighbouring seeds repeat the same trials.** In `verify.property` and `verify.check`, trial `k` of seed `s` draws from the tape `s + k`. Seeds 1 and 2 with 500 trials share 499 of them ([test](mutations/escape/neighbouring_seeds_tests.blood)). The first version of the measurement above fell for this: it used the seeds 1 to 200, looked like 200 runs and was little more than one. The example in the `pkg/verify` README passes the runner's seeds 0 to 7 into `verify.compare` with 64 trials. By this rule the seeds 1 to 7 give 70 different trials, not 448. Blood fixed this on `dev` on 24 December ([#3658](https://github.com/anomalyco/blood/pull/3658)), after `v0.0.22`: trial seeds are now mixed with SplitMix64. `v0.0.20` to `v0.0.22` behave as described.
- **The replay token gets cut.** When `verify.property` fails under `blood test`, the default output shortens the message, and the `bt1_` token at its end is usually lost. In the recorded logs no complete token was visible. This is the 200-byte limit on `std.test.fail_msg` messages reported in [#1208](https://github.com/anomalyco/blood/issues/1208) and fixed by [#1385](https://github.com/anomalyco/blood/pull/1385), in `v0.0.21`. Not re-tested here.

## 4. All planted bugs

The 12 bugs are those of [Stage 1.5](../rattle-stage1-followups/mutations/CATALOG.md), one at a time, in each build. `C` is a contract, `V` a `pkg/verify` property or model, `U` a unit or wrapper test. Each is measured on its own: `V` and `U` on a copy of the build with every contract removed. `stop` means that the contract also stops the release binary.

| Bug | What it does | `blood-opus` | `blood-astra` | `blood-neon` |
|---|---|---|---|---|
| `M01` | written path never checked against protected rules | C V U `stop` | V U | V U |
| `M02` | canonical path never checked against protected rules | C V `stop` | V | **not caught** |
| `M03` | `deny` ignored in allowlist mode | C V U `stop` | C U `stop` | C U `stop` |
| `M04` | a path outside the allowlist is allowed | C V U `stop` | C U `stop` | C U `stop` |
| `M05` | `*` behaves as `**` | V U | V U | U |
| `M06` | `?` matches only a question mark | V U | V U | U |
| `M07` | U+0130 folds to `i` | C U `stop` | C U `stop` | C U `stop` |
| `M08` | redirection to a file is accepted | C V U `stop` | C U `stop` | U |
| `M09` | class `UNKNOWN` treated as `READ` | C V U `stop` | C V U `stop` | C V `stop` |
| `M10` | a secret is skipped after an approval | C V `stop` | C V U `stop` | C V `stop` |
| `M11` | unknown opcodes run as opcode 3 | V U | C V U `stop` | U |
| `M12` (wrapper) | clean end of input exits 2 | U | U | V U |

| Part | Build | Caught | Contract | `pkg/verify` | Unit | Release stopped |
|---|---|---:|---:|---:|---:|---:|
| Core | `blood-opus` | 11 of 11 | 8 | 10 | 9 | 8 |
| Core | `blood-astra` | 11 of 11 | 7 | 7 | 10 | 7 |
| Core | `blood-neon` | 10 of 11 | 5 | 3 | 8 | 5 |
| **Core** | **all** | **32 of 33** | **20** | **20** | **27** | **20** |
| **Wrapper** | **all** | **3 of 3** | **0** | **1** | **3** | **0** |

`M12` was chosen in Stage 1.5 to aim at one Rattle build. It stays apart from the core.

- **Each cell holds the same bug in the three builds.** For every bug the builds fail the same number of checks in each of the five scoring suites. On 72,000 more random frames their answers were identical.
- **All 36 cells ran twice** from fresh copies. Binaries, failing tests and outcomes were the same.
- **The place of a bug can change who catches it.** `M05` and `M06` sit where a rule is split into tokens. The reference matcher of `blood-neon` uses the same tokenizer, so its property cannot see them there. Placed in the matcher, both are caught by the property too. The result of the cell stays "caught", and only the `pkg/verify` count would go from 20 to 22.

## 5. Speed

The speed test sends the 20,559 recorded frames to nine programs in one session: the three Blood builds, the Go reference, one build of four other arms, and `cat` as a plain echo. There are five rounds, each starting with another program. Each round has one warm-up pass, three timed passes with one frame at a time, and three passes that stream all frames. That gives 308,385 timed answers for each program, with no failure. The cells show the median of the rounds and the range between them. The contracts are active in the Blood builds, as delivered.

| Binary | p50 µs | p95 µs | p99 µs | Worst of a round µs | Streaming frames/s | Peak RSS KiB (median / max) |
|---|---:|---:|---:|---:|---:|---:|
| `pipe-echo` | 16.2 (15.0 to 17.2) | 25.1 (24.6 to 27.2) | 33.7 (31.2 to 36.7) | 1,370.1 (504.3 to 4,803.3) | 1,297,867 (562,982 to 1,565,455) | 1,084 / 1,100 |
| `go-ref` | 37.9 (34.5 to 38.2) | 238.3 (225.6 to 243.6) | 368.6 (362.4 to 390.5) | 2,673.0 (1,602.0 to 3,440.5) | 21,306 (20,871 to 24,069) | 8,964 / 9,196 |
| `rust-astra` | 19.7 (17.1 to 21.8) | 61.3 (57.8 to 66.4) | 80.5 (71.5 to 86.4) | 1,430.9 (484.2 to 4,205.6) | 87,522 (78,556 to 91,638) | 1,524 / 1,536 |
| `blood-opus` | 19.7 (17.8 to 20.2) | 91.7 (90.0 to 99.0) | 127.5 (108.8 to 131.6) | 1,335.7 (339.4 to 4,840.0) | 51,690 (49,399 to 52,154) | 1,240 / 1,272 |
| `blood-astra` | 20.4 (16.5 to 21.0) | 74.4 (64.6 to 80.5) | 106.8 (91.7 to 117.1) | 1,770.8 (353.4 to 4,771.8) | 76,690 (69,956 to 92,120) | 1,220 / 1,232 |
| `blood-neon` | 17.7 (16.2 to 18.9) | 116.1 (110.3 to 119.1) | 161.4 (147.6 to 173.6) | 4,446.6 (642.9 to 4,735.6) | 48,503 (45,943 to 50,027) | 1,292 / 1,316 |
| `verus-opus` | 22.3 (20.6 to 23.9) | 135.9 (132.3 to 140.0) | 183.9 (167.3 to 207.1) | 1,740.8 (452.0 to 3,130.3) | 31,905 (31,766 to 32,950) | 1,508 / 1,548 |
| `rattle-astra` | 18.1 (16.9 to 20.6) | 221.6 (214.1 to 236.5) | 339.8 (312.2 to 359.0) | 2,130.2 (1,136.5 to 3,775.2) | 21,672 (21,045 to 22,686) | 272 / 276 |
| `lean4-opus` | 45.6 (43.3 to 46.5) | 160.1 (154.8 to 165.4) | 238.3 (218.9 to 241.7) | 2,638.1 (1,699.8 to 4,017.0) | 21,175 (19,835 to 21,604) | 13,916 / 14,048 |

| Binary | Path `0x01` p50 µs | Lexer `0x02` p50 µs | Aggregation `0x03` p50 µs |
|---|---:|---:|---:|
| `pipe-echo` | 17.0 (16.6 to 17.8) | 16.1 (13.4 to 16.7) | 16.0 (13.5 to 16.6) |
| `go-ref` | 121.5 (118.0 to 130.2) | 31.6 (28.8 to 32.7) | 31.1 (28.2 to 32.1) |
| `rust-astra` | 51.4 (46.7 to 52.8) | 16.3 (14.6 to 16.9) | 16.2 (14.3 to 16.5) |
| `blood-opus` | 74.7 (73.4 to 77.4) | 15.6 (14.5 to 16.4) | 16.6 (15.7 to 16.7) |
| `blood-astra` | 55.9 (48.1 to 60.1) | 16.8 (14.7 to 17.6) | 17.0 (14.7 to 17.8) |
| `blood-neon` | 75.8 (70.5 to 76.6) | 14.5 (13.7 to 16.2) | 15.4 (14.2 to 16.5) |
| `verus-opus` | 112.0 (107.7 to 116.3) | 16.7 (16.3 to 17.1) | 18.0 (17.1 to 19.4) |
| `rattle-astra` | 132.4 (123.6 to 137.9) | 16.3 (14.4 to 16.9) | 16.3 (15.0 to 17.5) |
| `lean4-opus` | 140.3 (127.5 to 141.5) | 33.9 (31.8 to 34.2) | 34.1 (32.5 to 34.5) |

A difference smaller than the range between rounds counts as no clear difference:

- **`blood-astra` and `rust-astra`:** no clear difference, when streaming or in the median time of a path request. The same model wrote both.
- **`blood-opus` and `blood-neon`** stream at 0.59 and 0.55 times the rate of `rust-astra`. Between these two there is no clear difference.
- **All three Blood builds stream faster than the Go reference,** 2.28 to 3.60 times, and faster than the Rattle, Verus and Lean 4 builds in this session. That is one build of each of those arms, not all of them.
- **Lexer and aggregation requests take about as long as the echo.**
- **Peak memory** is 1,220 to 1,292 KiB in the median of the rounds. `rust-astra` takes 1,524 KiB.

**Compare within one session only.** The same programs in Stage 3 and now:

| Program | Stage 3 frames/s | Stage 4 | Change |
|---|---:|---:|---:|
| `go-ref` | 22,630 | 21,306 | -5.9% |
| `rust-astra` | 80,777 | 87,522 | +8.4% |
| `rattle-astra` | 21,280 | 21,672 | +1.8% |
| `verus-opus` | 28,916 | 31,905 | +10.3% |
| `lean4-opus` | 21,029 | 21,175 | +0.7% |

The echo program is the `cat` of the container image, and the two stages used different images. Its latency agrees with Stage 3 (16.2 µs against 16.3 µs). Its streaming rate does not, so it is no reference for streaming.

Load of the shared machine around each round:

| Round | Start load (1 min) | End load (1 min) | End time UTC |
|---:|---:|---:|---|
| 1 | 6.80 | 6.34 | 2026-12-23T23:31:20Z |
| 2 | 6.34 | 6.46 | 2026-12-23T23:32:15Z |
| 3 | 6.46 | 6.01 | 2026-12-23T23:33:09Z |
| 4 | 6.01 | 6.35 | 2026-12-23T23:34:04Z |
| 5 | 6.35 | 5.16 | 2026-12-23T23:34:58Z |

## 6. Reading and checking

**Must-read lines** are the lines a reviewer has to read to know what the program does: for Rust and Blood all code outside tests, contracts and wrapper included, without the Unicode table. Counted by [one script](scripts/count_lines_blood_63.py), without blank and comment lines.

| Build | Code | Contracts | Wrapper | **Must-read** | Tests | Table |
|---|---:|---:|---:|---:|---:|---:|
| `blood-opus` | 914 | 32 | 36 | **982** | 1,633 | 200 |
| `blood-astra` | 506 | 57 | 39 | **602** | 735 | 240 |
| `blood-neon` | 1,261 | 163 | 73 | **1,497** | 1,271 | 298 |

| Build | `blood check`, clean | Core tests, clean | Wrapper tests, clean | Release build | `blood check` after an edit |
|---|---:|---:|---:|---:|---:|
| `blood-opus` | 3.10 s | 5.66 s | 3.45 s | 3.83 s | 0.12 s |
| `blood-astra` | 2.94 s | 2.16 s | 3.31 s | 3.83 s | 0.11 s |
| `blood-neon` | 3.06 s | 2.38 s | 3.48 s | 3.81 s | 0.13 s |

Clean `blood check` peaked at 570 to 599 MiB. The machine was shared, so the times are indicative.

## 7. Beside the other builds of this filter

| Arm | Build time | Ratio to Rust | Must-read lines | Binary, stripped | Behind the result |
|---|---:|---:|---:|---:|---|
| Plain Rust | 419 to 999 s | 1.00x | 482 to 1,205 | 316 to 1,152 KB | tests |
| **Blood** | 1,041 to 1,404 s | 1.41x to 2.48x | 602 to 1,497 | 139 to 145 KB | tests, contracts at run time, capability checks |
| Rattle | 1,957 to 3,466 s | 2.34x to 6.74x | 455 to 886 | 136 to 157 KB | unbounded proof, wrapper included |
| Rust + Verus | 1,033 to 5,550 s | 1.91x to 10.80x | 954 to 1,421 | 361 to 378 KB | unbounded proof of the core |
| Rust + Kani | 3,048 to 10,846 s | 7.27x to 21.10x | 1,523 to 2,936 | 356 to 399 KB | bounded model checking |
| Lean 4 | 1,262 to 3,070 s | 1.79x to 5.97x | 327 to 1,069 | 4,487 to 4,854 KB | unbounded proof of the core |

The other rows come from the [Stage 3 report](../rattle-stage3/STAGE3_FINAL_REPORT.md), with the grades and caveats of each proof. For the arms with an unbounded proof, must-read means the specification and the wrapper, not the code.

**Planted bugs, where results are published:**

| Arm | Evidence | Core, `M01` to `M11` | Wrapper, `M12` |
|---|---|---:|---:|
| Plain Rust | tests | 33 of 33 | 3 of 3 |
| **Blood** | tests, properties and contracts at run time | **32 of 33** | **3 of 3** |
| Rattle | the contract forbids the bug, for every input | 33 of 33 | 2 of 3 |

The rows do not measure the same thing. A test or a run-time contract catches a bug only on an input that was run. On this measure Blood did not do better than plain Rust with tests. The Rust and Rattle rows come from [Stage 1.5](../rattle-stage1-followups/STAGE15_FINAL_REPORT.md).

## 8. How it was checked

- **Each build was audited by a model of another family,** from the full record of the builder's session and the sources: rules of the test, rebuild, all 206,493 checks, replay, negative controls and line counts. All three audits approved the build.
- **The planted bugs were written by Claude Opus 5.6 and audited by GPT-6.3 Astra,** in six rounds. No round changed a result. Rounds 1 to 5 asked for a stricter procedure and stricter scripts, and round 6 approved. The reports are in [`audits/mutations/`](audits/mutations).
- **A fault in the scripts was found by the audits.** The first replay summary compared two missing hashes and called them equal. It was fixed, and all answers were compared again byte for byte.

## 9. Limits and changes to the plan

- **One build for each model.** A second run could differ.
- **The bugs are a small set, and not blind.** Their patches were written with the sources in view. The set dates from Stage 1.5 and was not changed.
- **The author of the patches is the model that wrote `blood-opus`.** The auditor is from another family.
- **The builders' isolation rested on instructions** and on a review of their full sessions. The machine did not enforce it outside the build container.
- **Trusted and not tested:** the Blood compiler, its ownership checker, its runtime and standard library, `clang`, the C library and the kernel.
- **Changed load limit.** The [plan](STAGE4_BLOOD_PROTOCOL.md) allowed the speed test only below a system load of 1.0. The machine is shared and never got there in 30 minutes. The project owner raised the limit to 8 before the test. All five rounds ran at 5.16 to 6.80. Stage 3 ran at 4.93 to 6.82.
- **Changed coordinator.** Gemini 4 Neon ran the stage up to the build audits, Claude Opus 5.6 the planted bugs and the speed test. The planted bugs started before the speed test, which used binaries that were already final.
