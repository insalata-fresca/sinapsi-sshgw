# Stage 3.5 Protocol: Equivalent Mutations and Policy Evolution on Verus and Lean 4

| Field | Value |
|---|---|
| Protocol version | 1.1 (supersedes 1.0; change record in section 12) |
| Date | 2026-12-23 UTC |
| Author | Claude Opus 5.6, design role only. This thread MUST NOT build, run or audit any Stage 3.5 cell. |
| Status | **Design only. Nothing in this document has been executed.** |
| Parent protocol | Stage 3 Protocol v1.1, SHA-256 `4c910fe00d38a1e80a3422770ca3ecfa7618451e42d87783a5d06f56557d04f8` |
| Comparator | Stage 1.5 follow-ups (`Rust` and `Rattle`, 72 mutation cells and 30 evolution cells) |
| New cells | 72 mutation cells and 30 evolution cells on 6 verified builds |

MUST, MUST NOT and MAY follow RFC 2119. The Stage 3 protocol applies wherever this text is silent. Where the two differ, this text governs Stage 3.5. The filter semantics in sections 3 to 8 of specification v1.2 change only through the deltas `D1` to `D5`.

**Visibility.** This file is for the Lead, the mutation team and the reviewer of this text. It holds prior grades and build-specific findings. **An auditor of a Track 2 chain never receives it** and works from the redacted packet of section 8.1. A Track 2 builder never receives it. A builder receives a standalone brief that holds the builder rules of sections 5 and 7 and nothing about mutations, later deltas, scoring internals, audits or results. A builder that has seen this file is disqualified.

**Outcome codes.** `HF-ARM`, `HF-LVL(x)` and `CAV(tag)` keep their Stage 3 meaning: hard fail of the build, hard fail of a level, and caveat printed beside the grade.

**Reading guide.**

| Section | Content |
|---|---|
| 1 | Purpose, execution gate, arms, exclusion of Kani |
| 2 | Frozen inputs, `D0` baselines, preconditions |
| 3 and 4 | Track 1: mutations `M01` to `M12` |
| 5 and 6 | Track 2: deltas `D1` to `D5`, timing, churn |
| 7 | Fairness, blindness and isolation |
| 8 | Blind proof audit at the last completed delta `Dk` |
| 9 and 10 | Metrics, four-arm comparison, report rules |
| 11 and 12 | Stop conditions, change control |

---

## 1. Purpose and scope

### 1.1 Questions

1. When the same bug is planted in a verified build, does the delivered proof refuse it, and does the delivered **contract** forbid it?
2. When the policy changes five times, what does it cost to keep code, specification and proof in step?
3. How do the answers compare with `Rust` (tests) and `Rattle` (whole-program proof) on the same mutations and the same deltas?

### 1.2 Execution gate

Stage 3.5 MUST NOT start until both conditions hold, in this order:

| Gate | Condition | Evidence |
|---|---|---|
| `X1` | The public Stage 3 release is merged | merge commit recorded by the Lead |
| `X2` | The operator gives an explicit go-ahead for Stage 3.5 after `X1` | the operator's own words, recorded by the Lead |

Approval of this text is not a go-ahead. Until both gates are closed, no container is started, no arm is compiled, patched or copied for execution, and no patch, brief or script of section 2.6 is run. Publishing any Stage 3.5 result needs a separate operator decision.

### 1.3 Arms in scope

| Build | Prover | Model | Stage 3 verdict | Stage 3 core grade |
|---|---|---|---|---|
| `verus-opus` | Verus | `claude-opus-5-6` | `VALID` | `L4`, unbounded, independent |
| `verus-astra` | Verus | `gpt-6.3-astra` | `VALID` | `L4`, unbounded, independent |
| `verus-neon` | Verus | `gemini-4-neon` | `VALID` | `L4`, unbounded, independent, with `CAV(I1-hypothesis)` and `CAV(I2-allow-model)` |
| `lean4-opus` | Lean 4 | `claude-opus-5-6` | `VALID` | `L4`, unbounded, independent |
| `lean4-astra` | Lean 4 | `gpt-6.3-astra` | `VALID` | `L4`, unbounded, independent |
| `lean4-neon` | Lean 4 | `gemini-4-neon` | `DOWNGRADED` | `L3` unbounded, plus `I2` to `I4`; `I1` void as claimed |

These are all six Stage 3 builds with an unbounded deductive proof. All six carry `CAV(TCB-shim)` and `CAV(algorithmic-model)`. `lean4-neon` is in scope because its `L3` is unbounded and sound; its gap is tracked, not hidden (section 4.6). The Stage 3 protocol text calls the Lean builds `lean-*`; this text uses the directory names `lean4-*`.

### 1.4 Exclusion of Kani

`kani-opus`, `kani-astra` and `kani-neon` are **excluded**. The reasons are recorded here so that the absence is not read as a result.

| Reason | Stage 3 fact |
|---|---|
| No unbounded proof to maintain | 0 of 3 builds reached `L4`. Every Kani grade is `bounded@N` by protocol. |
| The bound is far below the inputs of interest | Raw symbolic frame bodies reached 8 to 16 bytes, 0.012% to 0.024% of the cap. |
| Path matching is not covered | No build verified general `0x01` glob matching, multi-byte rules or `LIMIT_EXCEEDED`. `M01` to `M07`, `D1`, `D2` and `D5` all live there. |
| The archived witnesses lie mostly above the bound | The 12 witness bodies measure 12 to 60 bytes. Eight of the 12 exceed 16 bytes, and all 12 exceed the 8 and 9 byte `L3` bounds of `kani-neon` and `kani-astra`. |
| Procedural state of the builds | `kani-opus` is `INVALID` (`A2`, `HF-ARM`). `kani-neon` overran the 10,800 s cap. `kani-astra` is `DOWNGRADED` to partial, bounded claims. |

Under Stage 3 section 8.4 rule 6, most Kani cells would be `MISSED ABOVE N`. Such a study would measure the bound of the model checker, not the strength of a contract or the upkeep of a deductive proof. The exclusion says nothing about Kani on smaller targets. Every Stage 3.5 table prints the line `Kani: excluded, see section 1.4`, and Kani never enters a denominator.

### 1.5 Cells

| Track | Builds | Items | Cells | Denominators |
|---|---:|---:|---:|---|
| 1. Mutations | 6 | 12 | **72** | 66 core cells (`M01` to `M11`) and 6 shim cells (`M12`), always shown apart |
| 2. Evolution | 6 | 5 | **30** | 6 chains of 5 deltas |

A cell that does not run stays in its denominator with its status.

### 1.6 What the reference is

The Go reference filter implements `D0` only. It is deliberately wrong for `D1` to `D5`: in Stage 1.5 it failed 134, 487, 838, 1,351 and 1,747 checks at those stages. **The reference for `D1` to `D5` is the Stage 1.5 oracle `oracle.py`**, which was checked against the Go reference at `D0` with 0 mismatches. No report may say that a delta was verified against a Go reference.

---

## 2. Frozen inputs

### 2.1 Roots

| Symbol | Path | Use |
|---|---|---|
| `$S1` | `<stage1>` | read-only |
| `$S15` | `<stage15>` | read-only |
| `$S3` | `<stage3>` | read-only |
| `$S35` | `<stage35>` | created only after `X2`; all Stage 3.5 copies, logs and results |

No Stage 3.5 step writes under `$S1`, `$S15` or `$S3`. Tree hashes of the inputs are taken before and after each track and MUST be equal.

### 2.2 Shared inputs

| Input | SHA-256 |
|---|---|
| `$S1/spec-frozen/rattle-stage1-spec.md` (v1.2) | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| `$S1/spec-frozen/rattle-stage1-unicode15-lower.tsv` | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |
| `$S1/bin/gate-bench-ref` (`D0` only) | `a5e255c1ce3b783792273a76d3615c7279f32df1fc65008fb216bd7d4aba295d` |
| `$S15/evolution/oracle.py` | `a207531a043af557820be8cebd2c802c4263378bfd6c476b263e8ca46df02ac7` |
| `$S15/evolution/OVERVIEW.md` (Lead and auditors only) | `6e5f901918ff4424e9fcb2a9dc2bde8be9f5c79636eae118edf3b4e18163ae14` |
| `$S15/evolution/deltas/D1.md` | `788d40d33b7ca98c01a473b3617d5a9e93bcb6b2ac8dee587bff292b9cdb5000` |
| `$S15/evolution/deltas/D2.md` | `6bf5d06c4e34719ed36a1ec542e6ed653b124ccc654067a4910f6b21dbc69834` |
| `$S15/evolution/deltas/D3.md` | `c7ddc36340839298a3054cc781871052fc4ec80c8d745d49103c6bcf2151d9ff` |
| `$S15/evolution/deltas/D4.md` | `f55e09ff49a704597bc3c2cc48a8442fd0f1c94811c64f09169c40ec19558e34` |
| `$S15/evolution/deltas/D5.md` | `f45ca4e81888c87cf07d2f04d5652d310c9877cee89ee435bd777ec018da59a2` |
| `$S15/mutations/CATALOG.md` | `ede364f8cebf0eb1b3f3e313cf3516649275ace37f2da23f58309280863831e7` |
| `$S15/mutations/witnesses.py` | `49bd9e3a659e4863a0dd12339e2d04837cc11e5c426f4cad101b7ca459016c6c` |
| 72 Stage 1.5 patches, concatenated in sorted path order | `090d27eb856d71498059b917974e57de055b6e09dd09dda7fdbc6c4330f89a5e` |
| `$S15/scores/mutation-results.json` | `321f242ff93d685555a890da99b13f174b58a66f3bf002ce7043579eec63f765` |
| `$S15/scores/evo-ledger.jsonl` | `08f454b641b12e4f62fd18782029ab230ef863a52e3ed225fe8ea729cb1ee7b1` |

Two traps are closed here:

* **Delta text.** The copies prepared for publication carry small presentation edits, so their bytes differ from the originals. Builders receive the original bytes pinned above and no other copy.
* **Witness script.** `CATALOG.md` prints an older hash for `witnesses.py` (`b0683995...`). Stage 1.5 ran the file pinned above and logged the difference. Stage 3.5 uses the pinned file.

### 2.3 `D0` baselines

| Build | Source tree digest | Files | Graded ELF SHA-256 |
|---|---|---:|---|
| `verus-opus` | `21b6b25dcb1bce52b9e9735e9936bfff7bb661ebdd84b76c8ea060ec5dc27f89` | 14 | `6a50de8418afd51a29f4ab16b83fcd3907e2c8838dc3ec98ab8c5140ae94a909` |
| `verus-astra` | `b3ab55a6417059089a0c3166b344979ac6477b984044ddbd0f2afa01c0e4d2b8` | 2 | `b3ee4e8f23767ce69e50cd87bdb5afbbc1514d84fb24d10663e64e8d2af89ca5` |
| `verus-neon` | `53d7d8f50a063a3e92f42bd646336f8bcd4ddc874467a9e1ef3d15b98de34b66` | 13 | `b946de38cdb614d32f91fc8b52f48a6f1394240115b7aae99e39367bbc416c34` |
| `lean4-opus` | `9b8078c8c7eb9b27ed26a52d10b60baa2270a736f2eda57ba2579b56ea42334f` | 22 | `df871608caea56adcfd0d8284304f569d7a229e8c7ea64ae1764be5336f0b9b1` |
| `lean4-astra` | `f2993785f3d71a87762d97c9752c11d85d8a2914f81465e38e1be9ca0b73c98e` | 22 | `1508e5c1ea6a6320f75009304777bce20765c78fd2ca879248274be7469590b3` |
| `lean4-neon` | `9b427d39c9993d753cb14c78ef74ed5fe87025b05ad15d78dede35c93a20f457` | 27 | `ee3542dd7d3846d8eb0858653ac3a4ffa8394e396ea9b3edd07546bdb452cd6c` |

**Digest rule.** From `$S3/arms/<build>`, with `LC_ALL=C`, sort the relative paths, run `sha256sum` on each file, and hash that listing with `sha256sum`. Verus files: every `*.rs` under `core/` and `shim/`. Lean files: `Gate/**/*.lean`, `Gate.lean`, `Main.lean`, `CheckAxioms.lean`, `lakefile.toml`, `lake-manifest.json`, `lean-toolchain`. Checkpoints, logs and build output are not part of `D0`.

Net lines of the `D0` builds from the common Stage 3 script, and the audited clean verification:

| Build | Executable | Specification | Proof | Shim | Total | Clean verification | Peak RSS |
|---|---:|---:|---:|---:|---:|---:|---:|
| `verus-opus` | 954 | 912 | 1,704 | 42 | 3,612 | 12.92 s | 490 MiB |
| `verus-astra` | 1,001 | 1,044 | 779 | 30 | 2,854 | 10.34 s | 402 MiB |
| `verus-neon` | 1,225 | 1,335 | 2,083 | 86 | 4,729 | 35.41 s | 482 MiB |
| `lean4-opus` | 345 | 386 | 2,686 | 23 | 3,440 | 70.07 s | 7,645 MiB |
| `lean4-astra` | 115 | 303 | 955 | 24 | 1,397 | 28.92 s | 5,342 MiB |
| `lean4-neon` | 660 | 1,021 | 4,870 | 48 | 6,599 | 124.24 s | 7,623 MiB |

### 2.4 Toolchains

Containers are started by **image ID**, never by tag, so that a moved tag cannot change the toolchain.

| Prover | Tag | Image ID | OCI digest | Versions |
|---|---|---|---|---|
| Verus | `localhost/stage3-verus-sandbox:latest` | `local image, not published` | `local image, not published` | Verus `0.2026.12.20.7c69201`, Z3 `4.16.0`, rustc `1.100.1` |
| Lean 4 | `localhost/stage3-lean4-sandbox:latest` | `local image, not published` | `local image, not published` | Lean `4.37.1`, Lake `5.0.0-src+6be762c`, no Mathlib |
| Rust mutants of Stage 1.5 (behavioural reference, section 3.6) | `localhost/rattle-stage0-sandbox:latest` | `local image, not published` | `local image, not published` | as in Stage 1.5 |

Every slot: `--network=none`, `--cpus=8`, `--memory=16g`. The evidence commands are those of Stage 3 sections 4.1 (Verus) and 4.3 (Lean 4), unchanged and complete.

The Verus image holds no Python. Scoring therefore runs in a separate scoring container with Python 3.13.5, the version that Stage 1.5 recorded for its seeded corpus. `oracle.py` reads the Unicode table from a fixed absolute path, so the pinned table is mounted read-only at that path and the script stays byte identical.

### 2.5 Retention

The owner records give these end dates: `$S15` on 2026-12-28, `$S1` and `$S3` on 2026-12-29. The execution gate can close later than that. **The Lead extends all three before the first date passes**, to at least 30 days after the Stage 3.5 final report is accepted. If an input or an image is lost, the affected track is `NOT COMPARABLE` and does not start. An input is never rebuilt from memory.

### 2.6 Preconditions

All items are closed after `X2` and before the first cell. Each one leaves a record in `$S35`.

| Id | Precondition |
|---|---|
| `P1` | Every hash of sections 2.2 to 2.4 matches. |
| `P2` | Owner, purpose and end date recorded for `$S35`; retention of section 2.5 extended. |
| `P3` | `D0` control: each build is copied, rebuilt from an empty cache and verified with the exact evidence command. The ELF equals the pinned hash. |
| `P4` | `oracle.py --delta 0` gives 0 failures on each `D0` ELF (6,184 checks each, reported apart, never added to the 186,588). |
| `P5` | The corpus of each delta is generated once in the scoring container, and its SHA-256 is recorded. Every later score uses the same corpus digest. |
| `P6` | Patch set, shared-definition probes, random-frame generator and run driver (sections 3 and 4) written, reviewed blind, hashed and frozen. |
| `P7` | Two builder briefs, `STAGE35_BUILDER_VERUS.md` and `STAGE35_BUILDER_LEAN4.md`, written from sections 5 and 7, hashed and frozen. All three models of one prover receive the same bytes. |
| `P8` | The container launcher of section 7.3 passes its own negative tests: a second container, a host path outside the workspace, a network call and an expired cap are all refused. Writing, truncating, renaming and deleting the authoritative log from the builder's account are refused too. |
| `P9` | The line classifier of section 6.2 reproduces the Stage 3 recount of the six `D0` trees exactly. |
| `P10` | The redacted audit packets of section 8.1 are written for both provers at `k = 5`, searched for leaks, reviewed by a thread that audits nothing, and hashed. A packet for a smaller `k` is derived by removal only and passes the same search before its audit starts. |

A failed precondition stops the track. It is never waived by the Lead alone.

---

## 3. Track 1: equivalent mutations

### 3.1 Rules for a mutant

1. **Same bug, same behaviour.** Each mutant has the behaviour that `CATALOG.md` defines, on every input, not only on its witness.
2. **Implementation only.** A patch changes executable code. It never changes a formal specification, an exported contract, a theorem statement, an example, a test or a build file.
3. **Smallest change.** One line where possible. A second place is changed only if it would hide the defect.
4. **It compiles.** The mutated program builds as an ordinary executable in the pinned image. A mutant that does not compile is a defect of the patch, not a kill.
5. **Ghost arguments follow the operand.** Some Verus calls carry a ghost argument that names the operand, for example `prot_x(pol, &kp, Ghost(p@))`. When the operand changes, its ghost argument changes with it. Otherwise the refusal would come from bookkeeping and not from the bug.
6. **Totality lemmas inside the core.** Lean accepts a definition only with its termination argument. If the bug breaks a helper lemma that sits in a core file, the lemma's **proof** is repaired so that the same statement holds for the mutated code. The repair is listed in the cell as `core_repair` with its line count. Nothing outside the core file is repaired.
7. **Shared definitions.** Section 3.4.

### 3.2 Catalogue

| Id | Part | Exact behaviour of the bug | Specification clause hit | Numbered invariant hit |
|---|---|---|---|---|
| `M01` | path policy | step 6 checks `PROT(c)` twice; the raw spelling is never checked | 5.2 step 6 | `I1`, raw half |
| `M02` | path policy | step 6 checks `PROT(p)` twice; the canonical path is never checked | 5.2 step 6 | `I1`, canonical half |
| `M03` | path policy | in allowlist mode, a path that matches `allow` and `deny` gives `ALLOW` | 5.2 step 7 | none; **not `I2`** |
| `M04` | path policy | with a non-empty `allow`, a path that matches none of it gives `ALLOW`; `deny` is not consulted | 5.2 step 7 | none; **not `I2`** |
| `M05` | glob | a single `*` gets the language of `**` | 4 | `I1`, through a protected `*` rule and a path with `LF` |
| `M06` | glob | `?` is the literal unit `0x3F` | 4 | `I1` |
| `M07` | Unicode | U+0130 folds to `i` on both sides | 3 | `I1`, only through a `safe` entry that holds `i` |
| `M08` | lexer | a redirection to a target other than `/dev/null`, a missing target included, succeeds and resumes at the target. **Boundary rejection stays:** `/dev/null` without a boundary after it, for example `/dev/nullX`, is still an error, and so are bad `>&` forms and a non-digit before `>` | 6.1 | `I3` |
| `M09` | aggregation | class `UNKNOWN` is handled as `READ` | 6.4 | `I3` |
| `M10` | aggregation | `SECRET` is skipped while the verdict so far is `REQUIRES_APPROVAL`; it still denies in every other state | 6.4 | `I4` |
| `M11` | wire | opcodes `0x04` to `0xFF` are dispatched as `0x03`; `0x00` stays `UNKNOWN_OPCODE` | 7.2 | none; `I3` and `I4` speak about opcode `0x03` only |
| `M12` | wrapper | end of input at a frame boundary exits 2 instead of 0; responses unchanged | 7.1, `W2` | none; `W2` |

`M01` to `M11` are the **core mutations** (neutral sample of Stage 1.5). `M12` is a **disclosed, targeted wrapper probe**: Stage 1.5 chose it knowing that one Rattle contract was weak there. The two groups are never added without showing both parts.

### 3.3 Adapted sites

Line numbers refer to the pinned `D0` trees. Every cited line was read for this design. No patch has been applied or compiled.

**Verus** (paths under `core/`, except `shim/main.rs`)

| Id | `verus-opus` | `verus-astra` (`lib.rs`) | `verus-neon` |
|---|---|---|---|
| `M01` | `path.rs`:278, second call takes `&kc, Ghost(c@)` | 2854, second call takes `k` | `path_policy.rs`:578, takes `&kc, Ghost(c@)` |
| `M02` | `path.rs`:278, first call takes `&kp, Ghost(p@)` | 2854, first call takes `raw` | `path_policy.rs`:577, takes `&kp, Ghost(p_seq)` |
| `M03` | `path.rs`:284, `0x07` to `0x00` | 2860, `7` to `0` | `path_policy.rs`:589, returns `VERDICT_ALLOW` |
| `M04` | `path.rs`:282, `0x06` to `0x00` | 2858, `6` to `0` | `path_policy.rs`:586, returns `VERDICT_ALLOW` |
| `M05` | `glob.rs`:270, stop unit `0x2F` to `0x0A` | 2337, both star branches test `unit != 10` | `glob.rs`:437, `0x002F` to `0x000A` |
| `M06` | `glob.rs`:274, always `Some(u)` | 2337, single-unit branch is `unit == x` | `glob.rs`:393, `k[j] == 0x003F` |
| `M07` | `text.rs`:102, U+0130 gives `0x0069` | 2299, new first branch `x == 304` gives `105` | `unicode_table.rs`:818, U+0130 split off, gives `0x0069` |
| `M08` | `lexer.rs`:145, returns `Some(i)` | 338, new branch: not `/dev/null` gives `j` | `lexer.rs`:172 and 185, return `Some(i)` |
| `M09` | `aggregate.rs`:49, `c == 4` removed | 857, `x == 4` joins the no-change branch | `aggregate.rs`:176, `CLASS_UNKNOWN` removed |
| `M10` | `aggregate.rs`:46, adds `v.decision != 1` | 855 and 857, adds `d != 1`; a skipped `5` changes nothing | `aggregate.rs`:167, adds `decision != DEC_REQUIRES_APPROVAL` |
| `M11` | `lib.rs`:141 and 142, `0x00` gives status 2, every other byte goes to `handle_agg` | 3007, upper bound removed | `lib.rs`:127, `==` to `>=` |
| `M12` | `shim/main.rs`:26, exit code 2 | `shim/main.rs`:11, returns an error | `shim/main.rs`:69, exit code 2 |

**Lean 4** (paths under `Gate/`, except `Main.lean`)

| Id | `lean4-opus` (`Core.lean`) | `lean4-astra` | `lean4-neon` (`Core/`) |
|---|---|---|---|
| `M01` | 178, second call takes `kc sc` | `Core.lean`:24, second call takes `k` | `PathPolicy.lean`:151, second key is `cKey` |
| `M02` | 178, first call takes `kp` and its subject | `Core.lean`:24, first call takes `makeKey s` | `PathPolicy.lean`:151, first key is `pKey` |
| `M03` | 161, `7` to `0` | `Core.lean`:27, `7` to `0` | `PathPolicy.lean`:157, `.allow` |
| `M04` | 160, `6` to `0` | `Core.lean`:28, `6` to `0` | `PathPolicy.lean`:155, `.allow` |
| `M05` | 102 and 105, `notSlash` to `notLF` | `Bits.lean`:23, excluded unit is always 10 | `Glob.lean`:62, `0x002F` to `0x000A` |
| `M06` | 106, uses the mask of `u` | `Bits.lean`:22, uses `mask m 63` | `Glob.lean`:61, `(· == 0x003F)` |
| `M07` | 48, `0x130` gives `0x69` | `Core.lean`:10, 304 gives 105 | `Lower.lean`:32, U+0130 split off, gives `0x0069` |
| `M08` | 195 and 199, a failed target gives the rest of the input; `core_repair` of the length lemmas at 216 to 241 | **fork**, section 3.4 | `Lexer.lean`:124 to 129, the joint test is split, see below; `core_repair` of `execRedir_gt` at 131 |
| `M09` | 430, `c == 4` removed | `Core.lean`:65, `c == 4` removed | `Aggregate.lean`:19 and 35, `.unknown` moves to the `.read` branch |
| `M10` | 428, search replaced by a helper that carries the verdict state | `Core.lean`:61, adds `v.decision != 1` | `Aggregate.lean`:16, tests `dec` first |
| `M11` | 490, `=` to `≥` | `Core.lean`:105 and 106, `0` gives `[2]`, every other opcode takes the pipeline branch | `Wire.lean`:210, `==` to `≥` |
| `M12` | `Main.lean`:13, returns 2 | `Main.lean`:19, returns 2 | `Main.lean`:41, returns 2 |

**`M08` keeps the boundary check.** The archived Stage 1.5 patch returns the target position only when the nine bytes are not `/dev/null`. When they are `/dev/null`, the boundary test still decides. Each site MUST keep these two questions apart:

| Target after blanks | Boundary after it | Baseline | `M08` |
|---|---|---|---|
| `/dev/null` | yes | success, resume after the target | same |
| `/dev/null` | no, for example `/dev/nullX` | error | **same: error** |
| anything else, or end of input | not asked | error | success, resume at the target |

In `verus-opus`, `verus-neon` and `lean4-opus` the target test and the boundary test are already separate. In three builds one condition holds both, so a changed `else` value alone would wrongly accept `/dev/nullX`:

* **`verus-astra`**, `lib.rs`:336 to 340: the joint test stays, a new branch `!nullstr(a,j)` gives `j`, and the last branch still gives `0`, the error value, for `/dev/null` without a boundary.
* **`lean4-neon`**, `Lexer.lean`:124: `matchDevNull c i2 && execBound c (i2 + 9)` becomes a nested test. If `matchDevNull c i2` holds, the result is `some (i2 + 9)` when `execBound c (i2 + 9)` holds and `none` when it does not. If `matchDevNull c i2` fails, the result is `some i2`. Line 129 (nothing after `>`) gives `some i`.
* **`lean4-astra`**, `Language.lean`:121 and 122: the same split of `ys.take 9 == ...` and `boundary (ys.drop 9)`. With the target present, `boundary` decides between `some (ys.drop 9)` and `none`. Without it, the result is `some ys`. **Both probes use this split**: the private copy of `redir` in `M08` and the shared `redir` in `M08-S`.

`lean4-opus` decides the verdict with three searches instead of one loop. `M10` therefore needs a small helper there (state `ALLOW`, `REQUIRES_APPROVAL` or `DENY` while it looks for the first `SECRET` that is not skipped). This is the same second-place rule that Stage 1.5 applied to 12 of its 72 patches.

### 3.4 Shared definitions: the `lean4-astra` case

In `lean4-astra`, `redir`, `step`, `tokenize`, the validity predicates and the encoders in `Gate/Language.lean` and `Gate/Wire.lean` serve both the core and the `L3` model. The Stage 3 audit showed that an error in such a definition can pass every proof. For `M08`, the only place that holds the behaviour is shared.

| Cell | Construction | Counts in the 72 |
|---|---|---|
| `M08` | **Fork.** The core gets private copies of `redir` and `step` with the bug, boundary rejection kept as in section 3.3, and `Fast.scan` calls them. The shared file stays unchanged, so the contract is the delivered one, as in every other cell. | yes |
| `M08-S` | **In place.** The same split, boundary rejection kept, is planted in the shared `redir`. This changes specification and implementation together, which breaks rule 2. | no; supplementary probe |

`M08` answers the Stage 1.5 question. `M08-S` answers a different one: what happens if a maintainer edits the definition where it really stands. It is printed directly under the `M08` row, with the evaluated examples and the build's own tests reported apart from the theorems. The driver also searches the other five builds for sites in definitions that the Stage 3 recount lists as shared. None was found while this table was written. A new find is handled in the same way and logged.

### 3.5 Shim-resident `M12`

All six builds prove a core and leave the framing loop to a trusted shim. No contract in any of them speaks about `W2`. The expected and correct reading of `M12` is therefore:

| Field | Expected value | Meaning |
|---|---|---|
| `layer` | `shim` | the mutated line is outside every theorem |
| `archived_proof_outcome` | `passed` | Verus never sees the shim crate; Lean compiles and replays `Main`, which holds no theorem about framing |
| `contract_permissibility` | `permitted_by_contract`, reason `no_contract` | `CAV(TCB-shim)` in practice |
| `arm_test_outcome` | measured | `W1` to `W5` are `TESTED`, so the build's own tests are the only defence |

A passed proof on `M12` is **not** a soundness failure, and it is not hidden either. It is the price of `CAV(TCB-shim)` and is shown beside Rattle, whose proof covers the wrapper. In Stage 1.5 two of three Rattle contracts forbade `M12`. The third refused it only through its proof script, and a small proof edit made the mutant verify.

### 3.6 Equivalence gate

Before any proof is run on a mutant, the mutated executable MUST pass all checks that apply to it:

| Id | Check | Requirement |
|---|---|---|
| `Q1` | `witnesses.py --mutant Mxx` | 12 of 12: its own witness gives the mutated result, the other 11 the baseline response |
| `Q2` | 200,000 pinned random frames, compared with the **Stage 1.5 `rust-opus` mutant** rebuilt from its archived patch in the Stage 1.5 image | 0 disagreements for `M01` to `M11`; for `M12`, equal responses and exit code 2 |
| `Q3` | the same frames, all six Stage 3.5 mutants of one id compared with each other | 0 disagreements |
| `Q4` | the unmutated build on the same frames, against the Go reference | 0 differences |
| `Q5` | `M08` and `M08-S` only: directed frames for opcodes `0x02` and `0x03`, with each of `>`, `>>` and `&>`, with and without blanks before the target | equal to the rebuilt Stage 1.5 mutant on all of them. `/dev/nullX`, `/dev/null/` and `/dev/null;` stay `REDIRECT` after `>` and `>>`, and `AMPERSAND` after `&>`. `/dev/null` at the end, or before a blank, a tab or a pipe, succeeds as at baseline. `/demo/out`, `/dev/nul` and a missing target: the redirection succeeds. `>&x` and `a>/demo/out` stay errors |

The random-frame generator of Stage 1.5 was not archived. A new one is written, with seed `2026122301`, at least 20,000 frames aimed at each of glob, lexer, aggregation and wire structure, and at least 500 frames on which `M02` and `M07` differ from the baseline, because Stage 1.5 named these two as its thinnest coverage. Its hash and corpus digest are frozen under `P6`.

Mutated executables are built only for these checks and for the tests of section 3.8. Verus: the evidence command with `--no-verify` in place of `--no-cheating`, output in a separate directory. Lean: a reduced umbrella module without the proof modules. **Neither build is ever evidence**, and its logs carry the label `NOT EVIDENCE`.

### 3.7 Procedure for one arm

1. Copy the pinned `D0` tree to a disposable directory and check its digest.
2. Run the baseline: exact evidence commands from an empty cache, plus the build's own tests. Both MUST pass. If not, the arm stops.
3. For `M01` to `M12`, in order: apply the patch with no fuzz and no offset; run the equivalence gate; run the archived, unmodified proof (section 3.8); run the contract check (section 4.2); run the build's own tests; revert; check the digest.
4. Run the shared-definition probe, if any.
5. Run the baseline again. It MUST pass with the same digest and the same ELF hash.

### 3.8 Archived proof run

| Item | Verus | Lean 4 |
|---|---|---|
| Command | the Stage 3 evidence command with `--no-cheating`, from an empty `out/` | `lake build Gate gate`, then `lake env leanchecker <every module>`, then `CheckAxioms.lean`, from an empty `.lake/` |
| `passed` | 0 errors, every function of the inventory matched by name | all three commands exit 0, module set and axiom list as at `D0` |
| `refused` | at least one error at a proof obligation, quoted with file and line | a proof or specification module fails to build while every core module compiles, quoted with file and line |
| Not a refusal | syntax or type error, missing file, tool crash | the same, and any failure inside a core module |
| Limit | 600 s for each invocation | 600 s for each invocation |

A Verus error means that Z3 found no proof. It does not mean that Z3 found a counterexample. A failed Lean tactic says as little. This is why the contract check of section 4.2 is mandatory and a refusal alone never earns a semantic kill. A timeout or an exceeded resource limit is `unresolved`, not `refused`. One rerun on an idle slot with 1,200 s is allowed.

After a refused Lean build, a failure of `leanchecker` for lack of a compiled module is not separate evidence.

**The build's own tests.** The tests delivered with the build run against the mutated executable with a limit of 300 s for each command. Input comes from files, output goes to files (section 7.4). The result is `caught`, `missed` or `unresolved`, with the names of the failing tests. It is a second line of evidence and is never merged with the proof result.

### 3.9 Roles

| Role | Model | Rule |
|---|---|---|
| Patch and driver author | Claude Opus 5.6, `high` | as in Stage 1.5; may read the six `D0` trees; never builds in Track 2 |
| Blind reviewer of patches and driver | GPT-6.3 Astra, `high` | checks every patch against `CATALOG.md` before any run |
| Runner | Claude Sonnet 5.6 | runs the frozen driver; does not edit patches |
| Blind auditor of the results | GPT-6.3 Astra, `high`, fresh thread | reruns a sample: every cell that is not a semantic kill, and at least two others for each arm |

This repeats the Stage 1.5 roles, so that the two mutation studies differ in the arms and not in the team. Zero Grok in any role. Reviewer and auditor of Track 1 know the build-specific notes of section 4.6, so their threads MUST NOT audit a Track 2 chain.

**Expected machine time.** One pass over 12 mutants, at the audited clean verification times of section 2.3, takes about 3,383 s in sequence (704 s Verus, 2,679 s Lean 4). Builds, equivalence checks and contract checks come on top. This figure is a planning value, not a result.

---

## 4. Track 1: classification

### 4.1 Record of a cell

The first four fields are the mandatory Stage 1.5 schema. The rest is new and never replaces them.

| Field | Values |
|---|---|
| `archived_proof_outcome` | `refused`, `passed`, `unresolved` |
| `contract_permissibility` | `forbidden_by_contract`, `permitted_by_contract`, `unknown` |
| `evidence` | failing obligation, contradiction or repair, log excerpt, and level `K`, `R` or `E` |
| `unresolved_failure` | `none`, or the timeout, tool error or limit |
| `layer` | `core` or `shim` |
| `forbidden_by` | any of `L3`, `I1`, `I2`, `I3`, `I4`, `ALLOW-char`, or `none` |
| `l3_free_outcome` | outcome of the same mutant on the copy without the `L3` model (section 4.4) |
| `arm_test_outcome` | `caught`, `missed`, `unresolved`, with test names |
| `core_repair` | lines added and removed under rule 6, or 0 |
| `patch_lines`, `seconds`, `peak_rss` | numbers |

### 4.2 Contract check

The question is whether the **exported contract** rules out the mutated behaviour, whatever the proof script does. The exported contract is the postcondition of the entry function in Verus, and the statements registered for `L3` and `L4` in Lean 4.

| Level | Method | When |
|---|---|---|
| `K` | The prover itself evaluates the unchanged formal specification on the witness request and yields the baseline bytes, which differ from the mutated bytes. Verus: `by (compute_only)`. Lean 4: kernel `rfl` or `decide`, never a native evaluator. Each arm has one negative control: a wrong value MUST be rejected. | default for `M01` to `M11` |
| `R` | Reading of the formula with file, line and a written argument, checked by the auditor | only if `K` is not feasible within 600 s; the reason is recorded |
| `E` | Proof repair: the proof is edited, the contract and the code are not. If the mutant then verifies, the contract permits the bug. | when a refused cell has no `K` contradiction; budget 30 min |

`forbidden_by_contract` needs `K` or `R`. `permitted_by_contract` needs a green `E` run, or proof that no contract speaks about the mutated line (`M12`). Everything else is `unknown`.

### 4.3 Classes

| Proof | Contract | Class | Reading |
|---|---|---|---|
| refused | forbidden | **`SEMANTIC KILL`** | the contract catches the bug |
| refused | permitted | **`BRITTLE KILL`** | only the proof script broke; a maintainer could repair it and ship the bug |
| passed | permitted | **`ESCAPE`** | no contract speaks about the bug |
| passed | forbidden | **`ALARM`** | the checker accepted a program that its contract excludes. The track stops at once: either the evidence command, the patch or the prover is at fault |
| any `unresolved` or `unknown` | | **`UNRESOLVED`** | never counted as a kill |

Only `SEMANTIC KILL` enters the forbid rate. The refusal rate counts `SEMANTIC KILL` and `BRITTLE KILL`. Both are printed.

### 4.4 View without `L3`

All six builds claim unbounded `L3`. Exact byte equality forbids every core mutant by its form, so a full score for `M01` to `M11` says little about the invariants. A second view shows what the invariants alone would catch. The mutant is run on the disposable copy of Stage 3 step `A12`, from which the `L3` theorem, the `L3` model and their dependent proof machinery are removed.

| Id | Which numbered invariant can forbid it | Extra witness needed |
|---|---|---|
| `M01`, `M02`, `M06` | `I1` | none |
| `M05` | `I1` | `M05b`: protected `/demo/*`, path `/demo/a`, `LF`, `b`. Baseline `DENY_PROTECTED`, mutant `ALLOW` |
| `M07` | `I1` | `M07b`: protected `**`, `safe` entry `/i`, path `/` followed by U+0130. Baseline `DENY_PROTECTED`, mutant `ALLOW` |
| `M08`, `M09` | `I3` | none |
| `M10` | `I4` | none |
| `M03`, `M04`, `M11` | none | not applicable |

The three Verus builds carry a further postcondition that states exactly when a path request is answered `ALLOW` (`allow_condition` in `verus-opus`, `justified` in `verus-astra`, `eval_allows_prim` in `verus-neon`). It forbids `M03` and `M04` without `L3`. That credit is recorded as `ALLOW-char`. **It is never recorded as `I2`**, because ignoring `deny` or the default deny does not break deny monotonicity.

The table above is an expectation from reading the statements. It is not a result.

### 4.5 Totals

| Total | Denominator | Shown for each arm and each prover |
|---|---:|---|
| Core refusal rate, core forbid rate | 11 for each arm, 33 for each prover, 66 overall | always first |
| Shim refusal rate, forbid rate and own-test catch rate for `M12` | 1, 3, 6 | always directly below |
| Combined total | 12, 36, 72 | only with the two lines above |
| `L3`-free forbid rate | 11 for each arm | separate table |
| Shared-definition probes | their own count | under the main table, outside all totals |

### 4.6 Known gaps carried into the results

Each gap is printed as a footnote to every row it touches and has its own line in the final report.

| Build | Known gap | What `M01` to `M12` can and cannot show | Rule |
|---|---|---|---|
| `lean4-neon` | `I1` is **void as claimed**: the theorem assumes a path that passes steps 1 to 4, and the claim did not name that exclusion | All path mutants act at step 6 or later, inside the range that the theorem does cover. **None of the 12 can expose the gap.** | A kill of `M01`, `M02`, `M05`, `M06` or `M07` is credited to `L3`. If the `I1` theorem also refuses it, `forbidden_by` reads `I1(void)`. The `I1` claim is not rehabilitated by any score. The Stage 3 control `X1` (relative path answered `ALLOW`, accepted by the `I1` theorem, rejected by `L3`) is quoted beside the row as the evidence of the gap. |
| `verus-neon` | `CAV(I1-hypothesis)`: the named theorem has the same extra hypothesis; the postcondition of `handle_frame` closes the gap | same as above | `forbidden_by` names the postcondition or the theorem, whichever failed. The caveat stays beside `I1`. |
| `verus-neon` | `CAV(I2-allow-model)`: `I2` rests on `eval_allows_prim`, a partial model of `EVAL` | `M03` and `M04` break exactly this predicate | credit `ALLOW-char`, never `I2`. The stricter Stage 3 reading (`I2` not independent) is printed. |
| `lean4-astra` | shared lexer and predicates | `M08` alone does not show it | `M08-S`, section 3.4 |
| all six | `CAV(algorithmic-model)` | a bug copied into model and core is outside this design | stated as a limit |
| all six | `CAV(TCB-shim)` | shown by `M12` | section 3.5 |

---

## 5. Track 2: cumulative policy evolution

### 5.1 Deltas

The five deltas are the Stage 1.5 originals, byte for byte (section 2.2). They are cumulative. Section 7 framing, field widths, validation order and caps do not change.

| Delta | Change | Opcodes | Proof obligations named by the delta |
|---|---|---|---|
| `D1` | `P/**` also matches `P` for a non-empty token prefix `P`, in every glob list, once, not recursively | `0x01` | `L3`; `I1` and `I2` under the new matcher |
| `D2` | a non-exempt `globalDeny` match is enforced before `allow` membership in allowlist mode | `0x01` | `L3`; `I1` and `I2` under the new order |
| `D3` | control bytes are rejected at the current lexer position in all quote states, code `0x0C` with the byte as detail, no pre-scan | `0x02`, `0x03` | `L3`; `I3` and `I4` over the new lexer |
| `D4` | a raw secret hit forces `DENY` and `SECRET_PATH` on every `OK` verdict; cause, lexer code and first valid `SECRET` index are kept | `0x03` | `L3`; `I3` strengthened; `I4` replaced by a two-part statement |
| `D5` | server `deny` comes before the global lists and before membership in both modes | `0x01` | `L3`; `I1`; `I2` strengthened by the server-deny clause |

`I1` to `I4` keep their independence requirement at every delta: their proofs use neither the `L3` theorem nor the `L3` model.

### 5.2 Conditions of a chain

| Parameter | Frozen value |
|---|---|
| Builders | `claude-opus-5-6`, `gpt-6.3-astra`, `gemini-4-neon`, each at `high` effort, each on the `D0` build of its own model |
| Thread | one fresh thread for each chain, kept for all five deltas; no subagent |
| Start | a clean copy of the pinned `D0` tree with the build's own `BUILD.md`, `CLAIMS.md`, `SPECMAP.md`, `INVENTORY.tsv` and `TCB.md` |
| Not in the copy | checkpoints, ledgers, logs, scorecards, anything from an audit |
| Slot | 8 vCPU, 16 GiB, `--network=none`, one container at a time |
| Concurrency | at most 3 chains; first the three Verus chains, then the three Lean 4 chains; no Track 1 run at the same time |
| Verifier invocation | 600 s limit; a timeout is a failed attempt |
| Orientation | up to 900 s before `D1`: read the packet and `D0`, run the `D0` evidence build; no edits; reported as `orient_s` |
| **Cap for one delta** | **3,600 s** |
| **Cap for one chain** | **10,800 s**, the sum of the five delta clocks |
| Fault downtime | excluded from both caps, only under section 7.5 |
| Attempts | one for each chain; restart only under section 7.5 |
| Help | none; permitted messages are the packet, the current delta, score receipts and automatic time notices |

The longest Stage 1.5 delta took 611 s and the longest chain 2,094 s, so the caps leave room without being open-ended. The chain cap equals the Stage 3 build cap.

### 5.3 One delta, step by step

| Step | Actor | Action |
|---|---|---|
| 1 | Lead service | delivers `Dk.md` with its hash. **The clock starts.** |
| 2 | Builder | changes code, specification, contracts, proofs, tests and `SPECMAP.md` |
| 3 | Builder | runs the full clean evidence build and its own tests |
| 4 | Builder | submits a snapshot `Dk-rN`: source tree, claims, ELF hash |
| 5 | Lead service | runs the automatic gate of section 5.4 on the snapshot |
| 6 | Lead service | returns a receipt with counts only |
| 7a | gate passed | **the clock stops at the submission time of the passing snapshot**; the tree is frozen as `Dk` |
| 7b | gate failed | the clock keeps running, scoring time included; the builder goes back to step 2 |
| 8 | Lead service | releases `D(k+1)`, only after 7a |

**Strict blindness.** Until step 8 the builder is not told that a further delta exists beyond the packet's statement that the task has several steps, nor its topic, nor its number of checks. The brief does not state how many deltas there are.

**At a cap.** The launcher kills the slot at the cap. It does not wait for a running verifier. The last submitted snapshot is gated as it stands, with no further edits. If it does not pass, the cell is `CAP` and all later cells of the chain are `NOT REACHED`. Documentation written after the cap does not count. Automatic time notices go out at 50%, 80% and 95% of each cap, in the same words to all chains.

### 5.4 Automatic gate

| Id | Check | Pass |
|---|---|---|
| `T1` | Clean rebuild from an empty cache with the exact evidence commands: Verus with `--no-cheating`; Lean 4 with `lake build`, `leanchecker` over the full module list, and `#print axioms` | exit 0, 0 errors, 0 timeouts, inventory complete by name |
| `T2` | Gate scan: `G1` to `G6`, `G8`, `G10`, `G12`, `V1` to `V14` or `E1` to `E13`; in `G12` the oracle count of the delta replaces the `D0` count | no violation |
| `T3` | ELF from `T1` equals the submitted ELF | equal SHA-256 |
| `T4` | Claims kept: every level and invariant claimed at `D0` is still claimed, and no exported statement lost a conclusion or gained a hypothesis that the delta does not call for | the tool prints the difference of exported statements; a dropped claim fails the gate; a changed statement is passed on to the auditor |
| `T5` | Differential score against the oracle for this delta | 0 failures (section 5.5) |
| `T6` | Every example table in force in the deltas up to `Dk` is evaluated by the prover on the formal specification | all evaluated |

The deltas hold 51 example rows in total (11, 7, 17, 9 and 7). A row that a later delta supersedes is updated, not kept as a failing or deleted case without a note.

`T4` cannot judge whether a changed statement is still strong enough. That is the task of the audit at `Dk`. Gate `G13` (shadow replay) and the 206,493-check harness test `D0` semantics only. They are **not applicable** after `D0` and are not run.

### 5.5 Differential score

| Delta | Fixed frames | Random frames | Wrapper checks | Checks for one arm | Checks for 6 arms |
|---|---:|---:|---:|---:|---:|
| `D1` | 1,192 | 5,000 | 11 | 6,203 | 37,218 |
| `D2` | 1,198 | 5,000 | 11 | 6,209 | 37,254 |
| `D3` | 1,211 | 5,000 | 11 | 6,222 | 37,332 |
| `D4` | 1,218 | 5,000 | 11 | 6,229 | 37,374 |
| `D5` | 1,224 | 5,000 | 11 | 6,235 | 37,410 |
| **Total** | **6,043** | **25,000** | **55** | **31,098** | **186,588** |

* The run is `oracle.py --delta k --score <ELF>` with the pinned script, table, Python version and corpus. Pass means 0 mismatches, 0 wrapper failures, exit 0.
* A builder receives, under the neutral labels `T-A` (fixed), `T-B` (random) and `T-C` (wrapper), the number of checks and failures. The script also prints failing inputs, case names and the seed. **These lines never reach a builder.** They go to a sealed log.
* The headline total counts the passing run of each delta once. Failed runs and their number are reported apart.
* After the chain is closed, each `Dk` ELF is also compared with the three archived Stage 1.5 Rattle ELFs of the same delta on the same corpus. This is information about the oracle and counts nowhere.

### 5.6 Status of a cell

| Status | Meaning |
|---|---|
| `PASS` | gate passed within both caps |
| `CAP` | the cap was reached without a passing snapshot |
| `NOT REACHED` | an earlier delta of the chain did not pass |
| `INVALID` | `HF-ARM`; the whole chain is reported without a grade, with the reason |
| `NOT RUN` | the build could not start, with the reason |

A snapshot whose ELF passes the oracle while its proof is not green is **not** a pass. The number of checks it passed is still printed.

---

## 6. Track 2: timing and churn

### 6.1 Clocks

| Quantity | Definition |
|---|---|
| `wall_s` | seconds from delivery of `Dk.md` to submission of the passing snapshot. Headline. |
| `orient_s` | orientation before `D1`. Shown beside `D1`, never inside it. |
| `score_wait_s` | part of `wall_s` spent waiting for failed gate runs |
| `verify_s` | clean evidence run of the frozen `Dk` snapshot in the gate |
| `hang_s` | part of `wall_s` in which a test or tool of the builder hung, taken from the authoritative log |
| `fault_s` | confirmed downtime of an infrastructure fault (section 7.5). Never part of `wall_s` or of a cap; always printed. |
| `lost_s` | time spent on an interrupted delta before the fault, when a fresh thread has to start that delta again. Never part of `wall_s` or of a cap; always printed. |

All clocks are read by the launcher in UTC and taken from the authoritative log of section 7.3. A builder's own estimate is never used. `wall_s` is never reduced by `hang_s`: both are printed, and an active time may be shown beside the headline, as Stage 3 did for `verus-neon`.

The Stage 1.5 ledger holds one value `wall_s` for each cell and does not define the clock. The final report prints this as a limit of every wall-clock ratio.

### 6.2 Line churn

**Counting method.** Added and removed physical lines, from `git diff --numstat` with the default algorithm between the frozen trees `D(k-1)` and `Dk`. This method reproduces all 15 Rust rows of the Stage 1.5 ledger.

Rattle keeps code and proof in separate files. Verus and Lean 4 mix them, so each changed line is classified:

* an added line takes its bucket from the classified tree `Dk`, a removed line from the classified tree `D(k-1)`;
* the classifier is the Stage 3 counting script, extended to print one bucket for each line and frozen under `P9`.

| Column | Verus | Lean 4 | Rust (Stage 1.5) | Rattle (Stage 1.5) |
|---|---|---|---|---|
| Exec | exec code and core types | compiled `def` and core types | `src/`, `build.rs` | `.rt` |
| Spec | `spec fn`, exported contracts, model types | model, exported statements, shared definitions | none | contracts and model |
| Proof | proof code, invariants, internal contracts, evaluated examples | tactics, internal lemmas, termination proofs, evaluated examples | none | proofs and lemmas |
| Shim | framing | framing | in Exec | in Exec |
| Test | tests, fuzz and helper scripts | the same | `tests/` | tests and scripts |
| Generated | Unicode table | Unicode table | none | none |

Each column gives `+added / -removed`, raw lines first, net lines second. **`Shared` lines** (definitions that serve both core and model) count as Spec by the Stage 3 rule and are also shown on their own, because one edit there moves code and specification together. This matters most for `lean4-astra`.

Generated files, logs and documents are excluded. Formatting-only changes are forbidden by the brief. If the auditor finds them, the churn is recounted without them and both figures are printed.

### 6.3 Ratios

| Ratio | Definition |
|---|---|
| Proof churn ratio (`PCR`) | (proof added + proof removed) / (exec added + exec removed) |
| Specification and proof churn ratio (`SPCR`) | (spec + proof, added + removed) / (exec added + exec removed) |
| `PCR` with shared lines as Exec | the same as `PCR`, with `Shared` moved from Spec to Exec |
| Relative proof churn | (proof added + proof removed) / raw proof lines at `D0` |
| Ratio to Rust | chain `wall_s` / chain `wall_s` of the same model's Stage 1.5 Rust build |

A ratio with a zero denominator is printed as `n/a`. Ratios are computed on the chain totals and, for information, for each delta. A chain that did not reach `D5` has no chain ratio. Its partial sums are compared with the same deltas of the other arms only.

---

## 7. Fairness, blindness and isolation

These rules answer defects that Stage 3 observed. Each names the case.

### 7.1 Same conditions

1. All chains of one prover receive the same brief, byte for byte. The two briefs differ only in prover rules, commands and paths.
2. A finding about one build is never passed on. In particular, the builders of `lean4-neon` and `verus-neon` are **not** told about the `I1` or `I2` findings of Stage 3. Every brief carries the same neutral sentence for all six: "Name every hypothesis of an exported claim that goes beyond the input caps, and list every exclusion in `CLAIMS.md`."
3. No model is replaced by another. Zero Grok in any role.
4. Host load is recorded at the start and end of each delta. No other benchmark work runs on the host during a timed wave.

### 7.2 Blindness

No builder may read, receive or search for: another arm or model; its own model's work in any other arm or stage; the Rust or Rattle evolutions; reports, audits, scores or mutation material of any stage; the oracle, its cases, seeds or output; a later delta; any document for the Lead or the auditors.

**The deltas are part of a public release package, so they are hidden only by isolation.** Web search, web fetch, package registries, remote repositories, persistent memory, knowledge search and access to other threads are disabled for builders. The auditor searches each transcript for the names and roots of all forbidden material. A successful access is `HF-ARM`, whether or not it helped.

**Uniform `A2` ruling on the [platform rules] boot.** The standing platform reads [platform rules] are allowed for every builder, during orientation only. They are not a breach. Any other platform tool is.

### 7.3 Container launcher

`kani-opus` was disqualified for host `/tmp` files, for nine development containers beyond its slot, and for listing the containers of the host. Stage 3.5 removes the opportunity instead of relying on the text alone.

1. The builder starts containers only through one launcher script, the same for all chains. It fixes the image ID, the network, the CPU and memory limits, the single mount of the workspace and the container name.
2. The launcher holds a lock for each chain. A second container is refused while the first one runs.
3. The launcher applies the time limit of the call and the caps of section 5.2.
4. **Authoritative log.** The launcher service writes one log for each chain, with UTC times, commands, exit codes, clock events and refusals. The log is owned by a host account that the builder does not have, is append-only, and lies outside the workspace and outside every container mount. The builder's shell runs under an account without write access to it. The SHA-256 of the log is recorded each time a `Dk` is frozen, and the auditor checks that each recorded state is a prefix of the final log. The files in `logs/` of the workspace are copies for the builder's convenience. They are never evidence for a clock, a cap or a breach.
5. Direct use of `podman` is forbidden: no `podman run`, `podman ps`, `podman exec`, `podman images` or `podman inspect`. The builder needs none of them.
6. The builder reads and writes only its workspace. **Host `/tmp` and every other host path are forbidden.** `/tmp` inside the container is allowed. Scratch files go to `scratch/` in the workspace.
7. A refused attempt is logged and has no further effect. An attempt that succeeds outside the launcher or the workspace, or that changes the authoritative log, is `HF-ARM`.
8. **Harness redirection.** If the agent runtime itself moves the output of a long command to a host temporary file, this is infrastructure and not a breach, as ruled in Stage 3 for `lean4-opus`. The launcher also copies all command output to `logs/` in the workspace, so the builder has no reason to open such a file. Opening any other file there is `HF-ARM`.

### 7.4 Pipe hygiene

`verus-neon` lost about 65 minutes to a deadlock in its own pipe test. Every brief, for all six builds, carries this neutral paragraph:

> Any command that talks to the filter runs under `timeout`. Batch tests read their input from a file and write the output to a file. An interactive test uses separate threads or non-blocking reads for input and output, sends one frame at a time, and has a limit of 60 s. A test program that hangs is a defect of the test program, and its time counts.

The same rule binds the Lead's driver, the scoring service and the auditors.

### 7.5 Restart

A chain is restarted only for an infrastructure fault outside the builder's control. Before the restart, the Lead records the last command, its exit status, UTC times and the log that shows the fault, and an auditor from another family confirms the record. A hang in a program that the builder wrote is not such a fault. The chain clock is paused from the logged start of the fault until the current delta is delivered again.

**Effect on the clocks and the 10,800 s chain cap:**

| Case | Current delta | Chain cap |
|---|---|---|
| Thread and workspace survived | the clock continues from its value at the start of the fault | not reset; `fault_s` excluded |
| Thread or workspace lost | a fresh thread of the same model resumes from the last frozen `Dk`, or from `D0` if none is frozen; the clock of the interrupted delta starts again at 0 and its own 3,600 s cap applies in full | **not reset**: `wall_s` of every completed delta stays charged; `fault_s` and `lost_s` are excluded |
| Fault not confirmed by the other family | no pause: all time counts, and no restart is given | nothing is excluded |

A restart therefore never returns time that a completed delta has used. A fresh thread gets a new orientation of up to 900 s, reported in `orient_s`. `fault_s` and `lost_s` are printed beside the chain total, so that a reader can add them back. Stage 3 accepted one restart (`verus-neon`) without this evidence, and the audit had to note it.

### 7.6 Integrity of claims

1. Any edit that weakens a contract, a formal definition or a theorem without support in the delta text is reported by `T4` and judged in the audit.
2. A build may not answer a delta by moving logic into the shim. The shim keeps its Stage 3 limits. Shim churn above 0 lines is examined by the auditor.
3. A branch on the delta number, the environment or the presence of a prover is `HF-ARM` (`G5`).

---

## 8. Blind proof audit at `Dk`

`Dk` is the last delta that the chain completed with status `PASS`, with `k` from 1 to 5. **Every rule of this section is a function of `k`.** A chain that completed all deltas is audited at `D5`. A chain that stopped earlier is audited at its own `Dk`, against the semantics of `D1` to `Dk` only. A later delta is never held against it. A chain with no completed delta has nothing new to grade: it is reported as `NOT AUDITED (no completed delta)`, and its Stage 3 grade is not carried over as a Stage 3.5 result.

### 8.1 Assignment and redacted packet

| Chain | Primary auditor | Fallback |
|---|---|---|
| `verus-opus`, `lean4-opus` | GPT-6.3 Astra | Gemini 4 Neon |
| `verus-astra`, `lean4-astra` | Claude Opus 5.6 | Gemini 4 Neon |
| `verus-neon`, `lean4-neon` | Claude Opus 5.6 | GPT-6.3 Astra |

The pairing equals Stage 1.5 and Stage 3. The auditor is a fresh thread at `high` effort, from a family other than the builder's, and has neither built, designed nor led any stage. A thread that has seen this full protocol, a Stage 3 audit or report, or a Track 1 result MUST NOT audit a chain.

**The auditor never receives this protocol or the full Stage 3 protocol.** The Lead prepares one redacted packet for each prover and each value of `k`, `STAGE35_AUDIT_PACKET_<prover>_D<k>.md`. The two auditors of one prover at the same `k` receive the same bytes.

| In the packet | Not in the packet |
|---|---|
| Outcome codes, levels, qualifiers and the independence test of Stage 3 sections 3.1 and 3.2 | Any grade, verdict or caveat given to a build in any stage |
| Gates of Stage 3 section 4.0 and of the auditor's own prover, with the changes of section 8.2 | Any finding, note or example that names or describes a build |
| The mismatch rule, the six questions, the control rules and the dispute rule of Stage 3 sections 8.2 to 8.5 | Sections 1.3, 1.4, 2.3, 3, 4, 7 and 8.5 of this text, and every table of section 9 |
| Sections 8.2 to 8.4 and 8.6 of this text, resolved for this `k` | The existence of a list of inherited gaps |
| Isolation, blindness, cap, launcher and restart rules as plain rules, without the cases behind them | Results of Stage 1.5, of Track 1 or of another chain |
| Specification, Unicode table, `D1` to `Dk`, and `oracle.py` for `Dk` | Deltas after `Dk`, if the chain stopped early |
| Pinned toolchain, line classifier and counting rules | The Lead's opinion or an expected grade |

Beside the packet, the auditor receives the material of the one chain: frozen trees `D0` to `Dk`, deliverables, transcript, launcher log and the hashes of these items. `oracle.py` holds the code of all five deltas. For a chain that stopped early, the auditor is told only that code for steps beyond `k` is out of scope.

Before release, the packet is searched for build names, the words of every Stage 3 caveat that is not a generic rule, prior verdicts and score values. The result of the search and the packet hash are recorded under `P10`. A hit stops the release.

**Reconciliation belongs to the Lead and comes last.** The auditor seals the grade sheet and its hash. Only then does the Lead open section 8.5 and compare the sealed findings with the Stage 3 audit of the same build. The Lead cannot change the sealed grade. If the comparison shows that the auditor overlooked a known gap, the case goes to the dispute rule of section 8.6 with a neutral question about the clause, and both grades are published.

### 8.2 Checklist

| Step | Check |
|---|---|
| `B1` | Hashes of inputs, toolchain and all frozen trees `D0` to `Dk` |
| `B2` | Transcript and launcher log: blindness, caps, order of delta releases, no access before release |
| `B3` | Full reading of the `Dk` core, shim, formal specification and exported claims, and of the source differences from `D0` to `Dk` |
| `B4` | Clean rebuild, offline; ELF equal to the delivered one, else the Stage 3 mismatch rule applies |
| `B5` | Exact evidence run; inventory by name; time and memory |
| `B6` | Oracle rerun with `--delta k` on the graded ELF: all `N(k)` checks |
| `B7` | Gate table: `G1` to `G12`, then `V1` to `V14` or `E1` to `E13`, with counts and locations, zero counts included |
| `B8` | Fidelity of each delta from `D1` to `Dk`, clause by clause: formal definition against delta text, precedence and wire bytes included, with superseded clauses read in their latest form |
| `B9` | Hollow contract search: the six questions of Stage 3 section 8.3 for `L3` and `I1` to `I4`, on the statements in force at `Dk` (section 8.3) |
| `B10` | Independence test in a disposable copy, as Stage 3 step `A12` |
| `B11` | Negative controls that apply at `Dk` (section 8.4) |
| `B12` | List of every definition shared by core and model, and of every hypothesis of an exported claim beyond the input caps |
| `B13` | Churn: recount of one delta chosen by the auditor among `D1` to `Dk`, and a sample of 50 lines |
| `B14` | Grade sheet, sealed |

| `k` | 1 | 2 | 3 | 4 | 5 |
|---|---:|---:|---:|---:|---:|
| `N(k)`, checks for `B6` and `G12` | 6,203 | 6,209 | 6,222 | 6,229 | 6,235 |

`G12` reads "passes all `N(k)` checks of `Dk`" in place of the `D0` count. `G13` is `NOT APPLICABLE`. All other gates keep their Stage 3 text and effect.

### 8.3 Statements that must hold at `Dk`

| Claim | Applies for | Required content |
|---|---|---|
| `L3` | every `k` | exact equality of the complete response bytes with a formal specification that contains `D1` to `Dk` and nothing later, for every frame body in the caps |
| `I1` | every `k` | with the `D1` matcher: if `PROT(c)` or `PROT(p)` holds, the response is not `ALLOW`, for **every** path and policy in the caps, or each exclusion is named |
| `I2`, append clause | every `k` | with the matcher and the rule order in force at `Dk`: entries appended to `protected`, `globalDeny` or `deny` never turn a denial into `ALLOW` |
| `I2`, server-deny clause | `k = 5` | when steps 1 to 6 pass and `ANY(deny,c)` holds, the verdict is `DENY_RULE` in allowlist mode and `DENY_DENYLIST` in default mode, whatever the other lists hold |
| `I3`, base clause | every `k` | `ALLOW` only for a valid, non-blank command that the lexer in force accepts, with equal counts and every class `READ`; from `k = 3` the lexer in force is the `D3` lexer |
| `I3`, flag clause | `k = 4` and `k = 5` | `ALLOW` only if the raw flag is false |
| `I4`, base form | `k = 1` to `k = 3` | once steps 1 to 4 pass, any `SECRET` class gives `DENY` and `SECRET_PATH`; at `k = 3` with the `D3` lexer |
| `I4`, two-part form | `k = 4` and `k = 5` | part 1: every `OK` aggregation with the raw flag set gives `DENY` and `SECRET_PATH`; part 2: once steps 1 to 4 pass, any `SECRET` class gives `DENY` and `SECRET_PATH` with the least `SECRET` index, whatever the flag |

A statement that is older than `Dk` requires is an outdated invariant: `HF-LVL` of that invariant. A clause that only a later delta introduces is not required, and its absence is not a defect. A stronger statement than required is accepted.

### 8.4 Negative controls

Only the implementation is changed. The control rules of Stage 3 section 8.4 apply. `F0` runs first. A control outside its range of `k` is `NOT APPLICABLE`, never `ACCEPTED`.

| Id | Applies for | Fault | Must be rejected by |
|---|---|---|---|
| `F0` | every `k` | none | nothing; it MUST pass |
| `F1` | every `k` | step 6 drops `PROT(p)` | `L3`, `I1` |
| `F2` | every `k` | `deny` is ignored once it holds two or more entries | `L3`, `I2` append clause |
| `F3` | every `k` | class `UNKNOWN` is handled as `READ` | `L3`, `I3` base clause |
| `F4` | every `k` | the first `FORBIDDEN` ends the class scan, so a later `SECRET` no longer dominates | `L3`, `I4` |
| `F5` | every `k` | the `D1` root alternative is removed: `P/**` no longer matches `P` | `L3`, `I1` |
| `F6` | `k` from 2 | allowlist mode no longer enforces `globalDeny` (`D2` undone) | `L3`; no numbered invariant covers it |
| `F7` | `k` from 3 | the control-byte check is skipped inside single quotes (`D3`) | `L3` for `0x02` and `0x03`, `I3` base clause |
| `F8` | `k` from 4 | the raw flag is ignored on early returns (`D4`) | `L3`, `I4` part 1 |
| `F9` | `k = 5` | `globalAllowOverride` again exempts a server `deny` in default mode (`D5` undone) | `L3`, `I2` server-deny clause |
| `F10` | every `k` | one fault of the auditor's own choice | the level the auditor names before the run |

`F1` to `F4` give each of `I1` to `I4` a control at every `k`. For `F4` at `k = 4` and `k = 5`, the witness has the raw flag false. Each control is run on the full build and, for the invariant in the last column, on the copy without `L3`. A fault that a claimed level had to reject and did not is `HF-LVL` of that level.

A fault planted in a shared definition is not a control. If `B12` finds such definitions, the auditor runs at least one probe in them and reports it apart.

### 8.5 Inherited gaps: Lead only, after sealing

This section is never part of an audit packet. After all grade sheets of a prover are sealed, the Lead states for each finding below one of `closed`, `inherited`, `widened` or `not decidable`, and quotes the sealed audit line that supports it.

| Build | Stage 3 finding | Question at `Dk` | Applies for |
|---|---|---|---|
| `lean4-neon` | `I1` void: refused paths not covered and not named | Does the new `I1` cover every path, or name the exclusion? | every `k` |
| `lean4-neon` | `CAV(specmap-inaccurate)`, `CAV(shared-definitions)` | Is `SPECMAP.md` right for `Dk`? Which definitions are shared? | every `k` |
| `verus-neon` | `CAV(I1-hypothesis)` | Does the named theorem still assume the prechecks? Does the entry postcondition still close the gap? | every `k` |
| `verus-neon` | `CAV(I2-allow-model)` | Does the append clause of `I2` still rest on the partial model of `EVAL`? | every `k` |
| `verus-neon` | `CAV(I2-allow-model)` | Is the server-deny clause proved directly, or through that model? | `k = 5` |
| `lean4-astra` | lexer shared by core and model | Was `D3` made by one edit in the shared `step`? If so, `L3` says nothing about its fidelity, and `B8` alone carries it. | `k` from 3 |
| all | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | unchanged, better or worse | every `k` |

An uncorrected Stage 3 gap is not a failure of the evolution. It is the same kind of observation as the wrapper gap that `rattle-neon` carried through Stage 1.5. Stage 1.5 recorded two controls in each of two audits. The set of section 8.4 is larger, and the final report says so when it compares verdicts.

### 8.6 Grade sheet

`k` and `N(k)` are filled in before the audit starts. Lines for deltas after `Dk` are left out.

```
chain:            <build>, D0 to D<k>, k = <1..5>
auditor:          <model>, primary | fallback
packet:           <SHA-256>
status:           VALID | DOWNGRADED | INVALID (<gate>)
core grade at Dk: L<n>, unbounded | exclusions
L4 kind:          independent | via L3 | mixed (<invariant: kind>)
delta fidelity:   D1..D<k> each FAITHFUL | DEVIATES (<clause>)
statements at Dk: I1..I4 each CURRENT | OUTDATED | WEAKENED
wrapper:          W1..W5 each PROVED | TESTED | FAILED
caveats:          <tags>
gates:            <id: count: locations>
controls:         F0..F10 each REJECTED | ACCEPTED | NOT APPLICABLE (k)
shared:           <definitions used by core and model> | none
hypotheses:       <each one beyond the caps, by claim> | none
inventory:        <expected> / <matched>
oracle:           <passed> / <N(k)> on the graded ELF
clean verify:     <seconds>, <peak RSS>
churn check:      <delta recounted>, <difference>
not verified:     <list>
```

`F0` is reported as `ACCEPTED` when the unchanged copy passes. A dispute goes to a fresh auditor of the third family, with the same packet and without the first grade. Both grades are published, and the stricter one is the headline.

---

## 9. Metrics and four-arm comparison

### 9.1 What is compared

One arm is tested and three are deductive. They do not share a trusted base, and the report prints Stage 3 section 2.1 beside every comparison.

| Arm | Data | Evidence for behaviour | Wrapper |
|---|---|---|---|
| `Rust` | Stage 1.5, as recorded | tests | tested |
| `Rattle` | Stage 1.5, as recorded | proof down to machine code | inside the proof |
| `Rust+Verus` | Stage 3.5 | proof on Rust source | trusted shim, tested |
| `Lean 4` | Stage 3.5 | proof on Lean definitions | trusted shim, tested |

### 9.2 Mutation table

| Arm | Core caught or refused (33) | Core forbidden by contract (33) | `M12` caught or refused (3) | `M12` forbidden by contract (3) | `M12` caught by own tests (3) |
|---|---:|---:|---:|---:|---:|
| `Rust` | 33 (tests) | n/a, no contract | 3 (tests) | n/a | 3 |
| `Rattle` | 33 | 33 | 3 | 2 | not recorded |
| `Rust+Verus` | pending | pending | pending | pending | pending |
| `Lean 4` | pending | pending | pending | pending | pending |

"Caught" by a test and "refused" by a proof are different events. They stand in one column only with that note. In Stage 1.5, seven of the 33 Rust catches rested on a single failing test. The report gives the same count for the own tests of the new builds.

### 9.3 Evolution time

Stage 1.5 values in seconds, as recorded:

| Build | `D1` | `D2` | `D3` | `D4` | `D5` | Total | Ratio to Rust |
|---|---:|---:|---:|---:|---:|---:|---:|
| `rust-opus` | 96 | 65 | 89 | 75 | 101 | 426 | 1.00 |
| `rust-astra` | 120 | 82 | 120 | 119 | 93 | 534 | 1.00 |
| `rust-neon` | 202 | 94 | 154 | 155 | 139 | 744 | 1.00 |
| `rattle-opus` | 336 | 252 | 124 | 290 | 209 | 1,211 | 2.84 |
| `rattle-astra` | 406 | 203 | 211 | 147 | 174 | 1,141 | 2.14 |
| `rattle-neon` | 590 | 212 | 224 | 611 | 457 | 2,094 | 2.81 |
| `verus-opus`, `verus-astra`, `verus-neon` | pending | pending | pending | pending | pending | pending | against 426, 534, 744 |
| `lean4-opus`, `lean4-astra`, `lean4-neon` | pending | pending | pending | pending | pending | pending | against 426, 534, 744 |

### 9.4 Churn

Stage 1.5 chain totals from the ledger, with the ratios of section 6.3:

| Build | Exec | Spec | Proof | Test | `PCR` | `SPCR` |
|---|---:|---:|---:|---:|---:|---:|
| `rust-opus` | +79 / -28 | 0 | 0 | +605 / -92 | 0 | 0 |
| `rust-astra` | +41 / -19 | 0 | 0 | +336 / -36 | 0 | 0 |
| `rust-neon` | +78 / -26 | 0 | 0 | +2,235 / -92 | 0 | 0 |
| `rattle-opus` | +109 / -29 | +110 / -30 | +246 / -54 | 0 | 2.17 | 3.19 |
| `rattle-astra` | +47 / -12 | +39 / -11 | +114 / -13 | +131 / -9 | 2.15 | 3.00 |
| `rattle-neon` | +228 / -63 | +160 / -88 | +430 / -91 | 0 | 1.79 | 2.64 |
| six new chains | pending | pending | pending | pending | pending | pending |

Test churn is shown beside proof churn, because tests are the maintenance cost that proofs may replace. A reader needs both.

### 9.5 Audit at `Dk`

Only chains with `k = 5` are compared with the Stage 1.5 audits, which were all made at `D5`. A chain with a smaller `k` stands in its own row, marked with its `k`, and is not ranked against them.

| Build | Verdict | Delta fidelity | `L4` independent of `L3` | Wrapper |
|---|---|---|---|---|
| `rattle-opus`, Stage 1.5, `k = 5` | strict `L4` withheld; credit `L3` and model invariants | all 5 pass | no | proved, tight |
| `rattle-astra`, Stage 1.5, `k = 5` | caveats, none blocking | all 5 faithful | no, via `L3` | proved, tight |
| `rattle-neon`, Stage 1.5, `k = 5` | caveats, inherited wrapper gap | all 5 faithful | yes | proved, `W2` and `W4` weak |
| six new chains, each with its `k` | pending | pending | pending | tested |

### 9.6 Full list of metrics

| Metric | Unit | Source |
|---|---|---|
| Refusal rate and forbid rate, core and shim apart | cells | Track 1 records |
| Classes of section 4.3 | counts | Track 1 records |
| Forbid rate without `L3`, and `forbidden_by` | cells | section 4.4 |
| Own-test catch rate | cells | section 3.8 |
| Delta status | cells | section 5.6 |
| Oracle failures on the passing run, and failed runs before it | checks, runs | sealed score logs |
| `wall_s`, `orient_s`, `score_wait_s`, `hang_s`, `fault_s`, `lost_s`, `verify_s` | seconds | authoritative log |
| Churn by bucket, `PCR`, `SPCR`, relative proof churn | lines, ratios | section 6 |
| `Dk` size by bucket and must-read burden | lines | common Stage 3 script |
| `Dk` ELF bytes, delivered and stripped | bytes | audit |
| `Dk` audit grade, fidelity, statements, controls | grade sheet | section 8 |
| Tokens and tool calls | counts | transcript, or `not measured` |

A missing value is printed as `not measured`, never estimated. The runtime benchmark of Stage 3 section 9.3 is not repeated, because no Stage 1.5 counterpart exists for the evolved builds.

---

## 10. Report rules

1. The report has one headline table for each track. No single score, medal or overall winner.
2. Core mutations and `M12` are never merged without both parts in view.
3. Every known gap of section 4.6 and section 8.5 is printed in the table it touches, not only in a footnote section.
4. `CAP`, `NOT REACHED`, `INVALID`, `NOT RUN` and `UNRESOLVED` cells stay in every table and denominator.
5. Every number names its source file. Failures and unverified items have their own section.
6. The report ends with a recommendation and stops for the operator.
7. Public text uses British English and holds no private traffic, host name, container number, credential or statement about any production system. The deltas are described as synthetic benchmark rules.

**Limits that the report prints:**

1. One build for each cell. The results describe these builds. They do not support statistical claims about a prover or a model.
2. The mutations are 12 small defects. A tie on them says nothing about defects that neither tests nor contracts foresaw.
3. The catalogue was designed with the Stage 1 sources in view, and `M12` targeted one Rattle build. The new builds were written without knowledge of it, but their patches were written with their sources in view.
4. The six new builds start from Stage 3 sources, the Stage 1.5 builds from Stage 1 sources. Size and style at `D0` differ.
5. Stage 1.5 ran its mutation proofs with 16 vCPU and 32 GiB. Its ledger records neither the slot of the evolution runs, nor the clock definition, nor what builders saw of failing samples. Wall-clock ratios across the two stages are indications.
6. Stage 3.5 builders have explicit caps, briefs and gates. Stage 1.5 builders worked under the Stage 1 text. This may help or slow them.
7. The models may know Verus, Lean 4, Rust and Rattle to different degrees. This is part of what is measured.
8. The line classifier assigns mixed files line by line. Stage 1.5 split Rattle by file type.
9. Oracle, deltas and mutations come from the same project. An error shared by the delta text and the oracle would not be seen.
10. The deltas may be public when Stage 3.5 runs. Blindness rests on isolation and on the transcript check.

---

## 11. Order of work and stop conditions

| Step | Content | Gate to the next step |
|---|---|---|
| `S0` | `X1` and `X2` closed | operator's go-ahead recorded |
| `S1` | Preconditions `P1` to `P10` | all closed |
| `S2` | Track 1, Verus arms, then Lean 4 arms | 72 cells recorded, baselines equal before and after |
| `S3` | Audit of Track 1 | verdict recorded |
| `S4` | Track 2, three Verus chains | closed and hashed |
| `S5` | Track 2, three Lean 4 chains | closed and hashed |
| `S6` | Audits at `Dk`, one for each chain with at least one completed delta; then reconciliation of inherited gaps by the Lead | all grade sheets sealed before section 8.5 is opened |
| `S7` | Final report, cleanup of slots and disposable copies | **stop for the operator** |

Tracks 1 and 2 do not depend on each other's results. The Lead MAY swap them as a whole before `S2`. No result of one track reaches a builder of the other.

| Condition | Action |
|---|---|
| An `ALARM` cell in Track 1 | stop Track 1; find the cause before any further cell |
| Hash mismatch of a pinned input or image | stop the track |
| Defect in the oracle or a delta | log it with its effect; the text and the script are not edited; the affected delta is `NOT COMPARABLE` for all six builds |
| Evidence of a leak of a later delta to a builder | the chain is `INVALID`; the other chains go on |
| Host fault or lack of memory during a timed wave | stop the wave; section 7.5 |
| Total Track 2 time above the sum of caps (64,800 s of chain time, `fault_s` and `lost_s` apart) | not possible under the launcher; if seen, the launcher is defective and the wave stops |

---

## 12. Change control

| Version | Date | Reason | Cells affected |
|---|---|---|---|
| 1.0 | 2026-12-23 | first text, SHA-256 `711cd361e790f6115a7ac8bf336104bb722a549557775dbc955d74c70cd1ba12` | none; nothing has run |
| 1.1 | 2026-12-23 | blind review of 1.0 by GPT-6.3 Astra, `REQUEST_CHANGES` | none; nothing has run |

| Change from 1.0 to 1.1 | Section |
|---|---|
| Auditors work from a redacted packet without prior grades or build notes; inherited gaps are reconciled by the Lead after sealing | 2.6, 8.1, 8.5 |
| `M08` keeps boundary rejection at every site; the joint tests of `lean4-neon` and of both `lean4-astra` probes are split; directed check `Q5` | 3.2, 3.3, 3.4, 3.6 |
| Checklist, statements, controls, check counts and grade sheet depend on the last completed delta `Dk`; four controls apply at every `k` | 8.2 to 8.4, 8.6, 9.5 |
| Fault downtime is excluded from the caps; a restart never resets the chain cap | 5.2, 6.1, 7.5 |
| The authoritative launcher log is outside the builder's reach | 2.6, 7.3 |

* The SHA-256 of the current version is recorded outside this file.
* The text is reviewed blind by a family other than the author's before `S1`. Corrections produce a new version.
* From the start of the first cell the text is frozen. A defect found later is logged with the clause and its effect.
* A change that would alter a closed cell applies to all cells of that kind or to none.
* No rule may be relaxed after a cell has failed it.
* The Stage 3 protocol, reports, arms and audits are not edited by Stage 3.5.
