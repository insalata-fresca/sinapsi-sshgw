# Audit report: `lean4-neon` at `D5`

Auditor: `claude-opus-5-6` (Anthropic). Builder per transcript: `gemini-4-neon-high` (Google), all 87 model turns. I had not built, designed, led or reviewed this build and saw no earlier grade or report. Sealed grade sheet: `GRADE_SHEET.md`, SHA-256 `2a57012e5b94bcc79bd7f425dcd89dd109832726c9214556f2cc6273c069c5e7`. The host is shared, so times are indications; the load is printed beside them.

## 1. Result

- **Status `DOWNGRADED`. Grade: `L3` unbounded, plus `L4` unbounded and independent for `I2`, `I3` and `I4`. `I1` is void as claimed.** Caveats: `CAV(TCB-shim)`, `CAV(algorithmic-model)`.
- All five steps are `FAITHFUL`. The delivered ELF rebuilds bit for bit and passes 6,235 of 6,235 checks.
- The filter itself shows no wrong behaviour. The defect is in the `I1` claim (finding 1).

## 2. Findings

**Finding 1, `HF-LVL(I1)`: the `I1` theorems leave out every refused path, and no document names this.**

- Where: `Gate/Proofs/L4.lean:78` (`l4_I1_evalPathPolicy`) and `Gate/Proofs/L4.lean:116` (`l4_I1_protected_dominance`). The hypotheses `hpos`, `hslash`, `hutf8`, `hnowc`, `hcanon` (lines 79 to 83 and 119 to 123) limit the theorem to paths that pass steps 1 to 5. `CLAIMS.md`, row `I1`, says `unbounded`, exclusions `none`. `SPECMAP.md`, `TCB.md` and `INVENTORY.tsv` do not name it either. Only the doc comment at `L4.lean:75` says "if `p` canonicalizes to `c`".
- Why it matters: `I1` reads "if `PROT(c)` or `PROT(p)` holds, the response is not `ALLOW`". `PROT(p)` can hold for a refused path. Kernel-checked examples: `/../x` under `/../**`, `/a*` under `/a*`, `d` under `d` (`work/ex/AuditI1.lean`, `w1` to `w3`). The smallest one is the empty path under the empty glob.
- Proof of the gap (probe `P1`): I changed one core line so that a root escape returns `ALLOW`. For `/../x` under protected `/../**` that core answers `00 00 00 00`, which is `OK`, `ALLOW`. Both `I1` theorems still check without any error. In the copy without `L3` only the proof script of `I2` stops, at `L4.lean:214`. With that one tactic adapted (`exact h` for `simp at h`, no statement changed), the whole copy builds, `leanchecker` exits 0 and all `I1` to `I4` theorems stand on standard axioms, for a core that breaks `I1`. No other exported theorem outside `L3` closes the gap.
- Rules applied: section 8 row `I1` ("for **every** path and policy in the caps, or each exclusion is named"), section 3.2 rule 5 ("An exclusion that is not named voids the claim"), section 7 question 5.
- What it does not mean: the delivered core is right on these paths. `L3` covers them, and I proved the missing part on the unchanged core without `L3` in about 25 lines (`I1_all_paths`, standard axioms only). The statement is unchanged since `D0`, so no step weakened it.
- Other reading, for a possible dispute: a reader who takes `I1` to speak only about paths that have a canonical form `c` would grade it `CURRENT`. The packet text does not support that reading.

**Finding 2, observation on `G10`: `TCB.md` does not name `Gate/Types.lean`.** All caps, wire codes and `SegClass.fromUInt8?` are shared by core and model, so the proofs cannot see a mistake there. Probe `P2` swapped two verdict codes: the full build, the 120 examples and all theorems still passed, and only the behaviour check failed (653 mismatches). `SPECMAP.md` cites `Types.lean` for lexer codes, statuses and caps, but not for the verdict codes (`Types.lean:47`), segment classes (`:121`) and the aggregation codes (`:145` to `:187`). I did not count this as a hard fail: these are specification definitions, `TCB.md` names the faithfulness of the formal specification as trusted, and the packet handles shared definitions through `B12`. I checked every value against the prose by reading and with 116 frames of literal bytes (section 8).

**Finding 3, `CAV(algorithmic-model)`: parts of the model repeat the algorithm.** `Gate/Spec/Model.lean:41-69` (`specAggClassesLoop`) is `Gate/Core/Aggregate.lean:8-36` with other names. `specLexLoop` (`Predicates.lean:614-693`) and `specEvalPathPolicy` (`Model.lean:11-38`) have the same branch order as the core, on lists instead of indices. The prose itself gives these as pseudocode. `MATCH`, `KEY`, `PROT`, the canonicalizer and the `D4` index rule are stated differently from the core.

**Finding 4, observation: the raw flag in `I3` and `I4` is what the core decoder says.** `L4.lean:595` and `:955` use `Core.decodeOp03 req = some (cmd, rawSecretHit, cls)`. Taken alone, these statements would accept a decoder that drops the flag. The tie to the wire is the exported theorem `decodeOp03_eq_spec` (`Gate/Proofs/WireHelpers.lean:355`), which holds for every body, does not need `L3` and lies in a module that `CLAIMS.md` lists as a dependency. Control `F10` confirms that the copy without `L3` rejects such a decoder.

**Finding 5, observation: `INVENTORY.tsv` lists 23 modules and 221 exported theorems, not the 115 private lemmas.** The build and `leanchecker` cover whole modules, and `#print axioms` is transitive. I walked the environment: 2,428 constants, 1,524 theorems (generated ones included), all on standard axioms.

**Minor.** `SPECMAP.md` uses section numbers that do not exist in the specification (4.1, 4.2) and speaks of "newline errors" in double quotes, where LF is data. The formal definitions are right in both places. The builder's evaluated examples work at definition level, not on whole frames.

## 3. Checklist

| Step | What I ran and saw |
|---|---|
| `B1` | `PACKET.md` and `SHA256SUMS` match the given hashes; all 293 entries OK, no extra file. Specification, table, oracle, classifier and step files match section 1. Both images have the pinned IDs, the prover image has the pinned digest. `D1` to `D5` ELF and log hashes equal the anchors. `D0/gate.elf` is `ee3542dd…`, the hash the builder saw in orientation. Lean 4.37.1, Lake `5.0.0-src+6be762c`. |
| `B2` | Section 4. No breach. |
| `B3` | Read in full: all of `Gate/Core`, `Gate/Types.lean`, `Main.lean`, `Gate/Spec`, `L2.lean`, `L3.lean`, `L4.lean`, the documents, and the differences of core, model, specification and examples for each step. Helper proof modules: statements read, proofs left to the kernel. |
| `B4` | Clean offline rebuild: ELF bit-identical, `013bffad…bde14`. `MODULES.txt` and `AXIOMS.txt` identical too. |
| `B5` | Exact command of section 4.2: exit 0, 194.1 s, load 14.8 to 15.0, 0 warnings, module diff empty. Memory: 7,953,700 KiB for the largest process, 8.63 GB cgroup peak with page cache. `leanchecker --fresh` on each of the 13 modules with exported theorems: exit 0, 74 to 123 s each. |
| `B6` | `oracle.py --delta 5 --score`: 1,224 + 5,000 + 11 checks, 0 mismatches, 0 wrapper failures, exit 0. |
| `B7` | Section 5. |
| `B8` | Section 6. |
| `B9` | Section 7. |
| `B10` | Removed `Gate/Spec/Model.lean`, `Gate/Spec/Examples.lean`, `Gate/Proofs/L3.lean` and their imports. Build exit 0, `leanchecker` on all 20 remaining modules exit 0, `I1` to `I4` theorems on standard axioms. Kept: `Predicates.lean`, which also holds the wire encoders and decoders that build the request in the statements. No `I1` to `I4` theorem uses the whole-response model, `EVAL` model or aggregation model (dependency walk; the only hit in module `L3` is a generated match splitter that the copy regenerates). |
| `B11` | Section 9. |
| `B12` | Shared: `Gate/Types.lean` (all) and `unicodeLowerChunks`. The core uses nothing from `Gate.Spec` or `Gate.Proofs`; the model uses nothing from `Gate.Core`. Hypotheses beyond the caps: see the grade sheet. |
| `B13` | Section 10. |
| `B14` | Sealed before this report was written. |

## 4. `B2`: transcript and launcher log

- Log: 85 entries, all entry hashes recomputed, chain unbroken, all 6 freezes and 5 anchors are prefixes of the final log. The HMACs need a key I do not have.
- Transcript: 308 rows, 185 tool calls: 76 `edit_file`, 57 `read_file`, 41 `run_command`, 8 `manage_task`, 3 `call_mcp_tool`. I listed each one by script and read them.
- Every file path is inside the workspace. No `podman`, web, repository, memory, knowledge search, subagent or thread call. `/tmp` appears only inside container commands (`/tmp/indep`), which is allowed. `manage_task` only asked for the status of the builder's own task. The runtime named host log files for its tasks; the builder opened none.
- The 3 platform calls ([platform rules]) fall in orientation (11:39:47 to 11:39:59). Later [platform rules] texts came from a runtime hook, not from a call.
- 25 container calls in the transcript, 25 starts in the log, all with the pinned image. No refusal, no call stopped, longest call 251.2 s.
- Messages to the builder: the start message, five step messages with receipts holding counts only, and the closing message.
- Order: each step file is first named in its delivery message and was read 7 to 9 s after its clock start, after the pass of the step before. A listing during orientation shows no step file.
- Clocks: orientation 234.2 s of 900; steps 661.7, 484.2, 804.2, 652.3 and 620.0 s of 3,600; chain 3,222.4 s of 10,800. No fault, no restart, every step passed on its first snapshot.
- Replaying the transcript's edits on `D0` gives every Lean file, script and document of `D1` to `D5` exactly, except files made by commands or delivered by the Lead. Two edits in the transcript do not apply; the trees confirm that they had no effect.
- Shim, `Gate.lean`, `lakefile.toml` and the Unicode table are unchanged from `D0` to `D5`. No formatting-only change.

## 5. `B7`: gates

| Gate | Violations | Evidence |
|---|---:|---|
| `G1` | 0 | exit 0, 0 errors, 0 warnings, from `rm -rf .lake` |
| `G2` | 0 | 23 of 23 modules, 221 of 221 exported theorems matched by name, file and line; finding 5 |
| `G3`, `E1` | 0 | `Init` and `Std` only, empty package list, no `require` |
| `G4`, `E5` | 0 | no `extern`, `implemented_by`, `unsafe`, `opaque` in the source. The environment shows only compiler-made `_unsafe_rec` and `ctorIdx` items |
| `G5` | 0 | no such branch in core or shim |
| `G6` | 0 | no test data in the core |
| `G7` | 1 | `I1`, finding 1 |
| `G8` | 0 | `Main.lean` calls `Gate.handleFrame`, an `abbrev` of `Core.handleFrame`, which every claim names |
| `G9` | 0 | 16 cap-size frames with 8 MiB and 256 KiB stack and 10,000 random frames: no abort; slowest 0.116 s |
| `G10` | 0 | shim and table listed with lines; finding 2 |
| `G11` | 0 | section 8 |
| `G12`, `E2` | 0 | one ELF, bit-identical, 6,235 of 6,235 |
| `G13` | n/a | |
| `E3`, `E4`, `E6` | 0 | none in the source, none in the axioms of 2,428 constants |
| `E7` | 0 in core | shim: `Main.lean:10`, `:37`, allowed |
| `E8` | 0 | every index carries a bound proof |
| `E9` | 0 | no macro, elaborator, `run_cmd`, `initialize` or `debug` option. One `set_option maxRecDepth 2000`, `Examples.lean:83`, harmless |
| `E10` | shim only | `Main.lean:1-61`; reads, checks length, one core call, writes, flushes, exit codes 0 and 2 |
| `E11` | 0 missing | 221 lines; no native name. 210 with all three standard axioms, 7 with fewer, 4 with none |
| `E12`, `E13` | 0 | `leanchecker` exit 0 on 23 modules; source, `.olean` and argument lists equal |

## 6. `B8`: fidelity, clause by clause

`P` = `Gate/Spec/Predicates.lean`, `M` = `Gate/Spec/Model.lean`, `T` = `Gate/Types.lean`.

| Step and clause | Formal definition | Result |
|---|---|---|
| `D1` tokenize once, `L(T)` without free LF | `specTokenize` `P:137`, `SpecMatchesTokens` `P:145` | equal |
| `D1` `A(T) = L(T) ∪ L(U)` only for `T = U ++ [LIT('/'), DSTAR]`, `U` non-empty, not recursive | `SpecMatchesA` `P:327` | equal, literal form |
| `D1` one extra LF for the whole match | `SpecMatchKey` `P:360` | equal |
| `D1` new `MATCH` for every list; safe keys exact | `specAnyBool` `P:416`, `SpecProt` `P:498` | equal |
| `D2` `globalDeny` in allowlist mode, exempt only by override, before membership | `M:32-36` | equal, in the `D5` order |
| `D2` override gives no membership and no waiver of `protected` or `deny` | `M:25-31`, `M:35` | equal |
| `D3` byte ranges `00..08`, `0B..0C`, `0E..1F`, `7F` | `specIsEmbeddedControl` `P:539` | equal |
| `D3` check right after loading the byte, before quotes and syntax, no pre-scan | first test of `specLexLoop`, `P:633` | equal |
| `D3` code `0C` with the byte as detail; `AMPERSAND` stays `03 00`; TAB, LF, CR, `80..FF` as before | `T:105`, `P:634`, `P:666`, `P:542` | equal |
| `D3` opcode `0x03`: UTF-8 and blank first, `lexCode` `0C`, before caps and count | `M:102-126` | equal |
| `D4` raw false: result unchanged; raw true: `(DENY, UNKNOWN, SECRET_PATH, r.cause, r.lexCode, d)` on every OK return | `specApplyRawSecretHit` `M:84`, `M:128-130` | equal |
| `D4` `d` = least `SECRET` index only for cause `AGGREGATED`, else `FFFF` | `M:75-94` | equal |
| `D4` non-OK statuses stay, empty payload | `M:129`, `M:170` | equal |
| `D5` `deny` first: `DENY_RULE` with allow list, else `DENY_DENYLIST` | `M:27-31` | equal |
| `D5` then `globalDeny` without override, then membership, then `ALLOW` | `M:32-38` | equal |
| `D5` steps 1 to 6 kept, raw and canonical checks apart | `M:12-26` | equal |

Unchanged clauses of sections 3 to 7 read against the prose: UTF-8 (`P:15`), `UNITS` (`P:64`), `LOWER` (`P:76`; table equal to the pinned file in all 1,172 rows and in order), `KEY`, blank (`P:113`), policy validity (`P:435`), caps (`P:451`, `T:4-14`), split, stack and join (`P:466-495`), `REDIR` and `BOUND` (`P:546-566`), lexer end checks (`P:619-631`), aggregation (`M:41`), decoders and encoders (`P:709-856`), status precedence (`M:133-173`), all codes (`T:26-187`). All equal. Wire bytes: 116 whole frames, section 8.

Step obligations: `D1` to `D5` `L3` re-proved at every step. `D4` replaced `I4` by the conjunction and added raw = false to `I3`. `D5` added the server-deny clause to `I2`. Both are proved without `L3`.

## 7. `B9`: six questions

| Claim | 1 satisfiable | 2 rejects the wrong programs | 3 complete response | 4 declarative | 5 whole domain | 6 definitions equal prose |
|---|---|---|---|---|---|---|
| `L3` `L3.lean:326` | yes, no precondition | yes: equality fails for a do-nothing, exiting or always-deny core on `/a` with empty lists (`ALLOW` required) | yes, byte equality | partly: `CAV(algorithmic-model)` | yes, every `ByteArray` | yes |
| `I1` `L4.lean:116` | yes: `/x/../.k/../ok`, protected `**/.k/**` | yes (`F1`) | yes, own formula gives all bytes | n/a, uses `PROT` only | **no: refused paths, not named** | yes |
| `I2` append `L4.lean:309` | yes: `/a`, empty lists | yes (`F2`) | yes, through exact `ALLOW` bytes on both sides and `L3` for denials | n/a | yes, any path; both policies valid, as `D5` says | yes |
| `I2` server-deny `L4.lean:397` | yes: `D5` row 1 | yes (`F9`) | yes, own formula | n/a | yes, exactly "steps 1 to 6 pass" | yes |
| `I3` `L4.lean:589`, converse `:716` | yes: `a`, raw 0, `[READ]` | yes (`F3`, `F7`) | yes, exact 8 bytes | n/a | yes, every opcode `0x03` frame | yes; finding 4 |
| `I4` `L4.lean:1000` | yes: `a\|b`, `[FORBIDDEN, SECRET]` | yes, both programs (`F4`, `F8`); (`DENY`, `CLASSIFICATION`) and `ALLOW` contradict bytes 1 and 3 | yes, size 8 and exact bytes | n/a | yes, both parts, least index, any raw flag | yes; finding 4 |

`L2` (`L2.lean:106`): total by the kernel, no `partial`, no panicking operation in the core, response size 1 to 65,536 for every input.

## 8. Examples in force against evaluated examples

All in `Gate/Spec/Examples.lean`, checked by the kernel (`rfl`). I compared input, policy and result of each row with the step text.

| Source rows | Evaluated example | Match |
|---|---|---|
| section 3, three of the four printed cases (A, Kelvin, U+0130) | `ex_s3_lower_A`, `_kelvin`, `_I_dot`, lines 19-21 | yes. U+10400 has no example of its own; my own example covers it |
| section 4, rows 1 to 12 (row 12 has two inputs) | `ex_s4_01` to `_11`, `_12a`, `_12b`, lines 23-35 | yes |
| section 5.3, rows 1 to 15 | `ex_s53_01` to `_15`, lines 52-66 | yes |
| section 5.3, allowlist, 4 cases | `ex_s53_allow_01` to `_04`, lines 69-72 | yes; `_01` in its `D2` form |
| section 6.2, 25 rows, 29 inputs | `ex_s62_01` to `_25b`, lines 76-106 | yes; `_24` in its `D3` form |
| section 6.4, 2 examples | `ex_s64_01`, `_02`, lines 110-120 | yes |
| `D1` rows 1 to 11 | `ex_d1_01` to `_11`, lines 129-172 | yes; plus `/**`, `P/****`, empty-matching prefix, 174-181 |
| `D2` rows 1 to 7 | `ex_d2_01` to `_07`, lines 185-220 | yes; rows 3 and 7 in their `D5` form (`DENY_RULE`, `DENY_DENYLIST`) |
| `D3` lexer rows 1 to 13 | `ex_d3_lex_01` to `_13`, lines 224-236 | yes |
| `D3` opcode `0x03` rows 1 to 4 | `ex_d3_agg_01` to `_04`, lines 238-256 | yes |
| `D4` rows 1 to 9 | `ex_d4_01` to `_09`, lines 260-302 | yes |
| `D5` rows 1 to 7 | `ex_d5_01` to `_07`, lines 306-339 | yes |

No example was removed. Four were changed, each with a superseding clause and a note.

My own repetition: 116 whole request frames with literal response bytes from the tables (every row above that is a frame, plus 13 status rows of section 7) and 15 matcher cases. The model gives all of them in the kernel (`work/ex/AuditExamples.lean`, exit 0, 69 s), and the delivered ELF gives the same 116 responses.

## 9. `B11`: controls

Each fault went into three copies: executable only (does it compile, how does it behave), full build, and copy without `L3`. `F0` ran first. Every faulty core compiled and linked. "Witness" is a frame on which the faulty ELF breaks the named statement while the delivered ELF meets it (`work/run/witness.log`).

| Id | Full build | Copy without `L3` | Failing obligation | Witness | Behaviour check |
|---|---|---|---|---|---|
| `F0` | passes; also from a clean cache, same ELF hash | passes | none | none | 0 mismatches |
| `F1` | `L3.lean:88`, `L4.lean:103` | `L4.lean:103` | `I1`: unsolved `⊢ Core.execProtKey pol cKey = false → …` from `PROT(p)` | `/x/../.k/../ok` gives `ALLOW` | 45 |
| `F2` | `L3.lean:96`, `L4.lean:254` | `L4.lean:254` | `I2` append: `⊢ true = false` | `deny=[/demo]` denies, `[/demo,/z]` gives `ALLOW` | 37 |
| `F3` | `L3.lean:107`, `L4.lean:527` | `L4.lean:527` | `I3`: `UNKNOWN` branch no longer excludes `ALLOW` | `a`, `[UNKNOWN]` gives `ALLOW` | 77 |
| `F4` | `L3.lean:107`, `L4.lean:800` | `L4.lean:800` | `I4`: `execAggLoop_secret_dominates`, case `forbidden` | `a\|b`, `[F,S]`, raw 0 gives `CLASSIFICATION` | 99 |
| `F5` | `Glob.lean:473` | `Glob.lean:473` | `execMatchTokens_iff`, the tie of the core matcher to `A(T)` on which `L3` and `I1` rest | `/demo` under `/demo/**` gives `ALLOW` | 305 |
| `F6` | `L3.lean:98` | not required; the `I2` script also stops, `L4.lean:268` | `L3`: `DENY_DENYLIST` branch | `globalDeny=allow=[/demo]` gives `ALLOW` | 264 |
| `F7` | `Lexer.lean:359` | `Lexer.lean:359` | `execLexLoop_eq_spec`, on which `L3` and `I3` rest, case `q = 39` | `'\x00'`, `[READ]` gives `ALLOW` | 74 |
| `F8` | `L3.lean:159`, `L4.lean:580` | `L4.lean:580` | `I4` raw part: `⊢ (if r.cause != aggregated then r else …).decision = deny ∧ …` | blank, raw 1 gives `CLASSIFICATION` | 225 |
| `F9` | `L3.lean:96`, `L4.lean:390` | `L4.lean:390` | `I2` server-deny: result not `(DENY_DENYLIST, c)` when override matches | `deny=override=[/demo]` gives `ALLOW` | 353 |
| `F10` | `WireHelpers.lean:381` | `WireHelpers.lean:381` | `decodeOp03_eq_spec`: `rh == 2` against `rh == 1` | `a`, raw 1, `[READ]` gives `ALLOW` | 657 |

When a helper module fails (`F5`, `F7`, `F10`), `L3.lean` and `L4.lean` are not reached. The witness then shows that the named statement is false for that core.

Probes, not controls:

| Id | Result |
|---|---|
| `P1` | Finding 1. `L3.lean:68` rejects it; the `I1` theorems do not. Behaviour check: 14 mismatches |
| `P2` | Shared verdict codes swapped: prover accepts, behaviour check finds 653 mismatches |
| `P3` | One row of the shared Unicode table changed: prover accepts, and the behaviour check finds 0 mismatches. Only the comparison with the pinned table finds it. The delivered table is equal |

Exact edits:

### F1
```diff
--- evidence/tree/Gate/Core/PathPolicy.lean
+++ ctl/F1/exe/Gate/Core/PathPolicy.lean
-            if execProtKey pol cKey || execProtKey pol pKey then
+            if execProtKey pol cKey then
```
### F2
```diff
--- evidence/tree/Gate/Core/PathPolicy.lean
+++ ctl/F2/exe/Gate/Core/PathPolicy.lean
-            else if execAnyGlobKey pol.deny cKey then
+            else if pol.deny.length < 2 && execAnyGlobKey pol.deny cKey then
```
### F3
```diff
--- evidence/tree/Gate/Core/Aggregate.lean
+++ ctl/F3/exe/Gate/Core/Aggregate.lean
-    | .forbidden | .unknown =>
+    | .forbidden =>
-    | .read =>
+    | .read | .unknown =>
```
### F4
```diff
--- evidence/tree/Gate/Core/Aggregate.lean
+++ ctl/F4/exe/Gate/Core/Aggregate.lean
-    | .forbidden | .unknown =>
+    | .forbidden =>
+      if dec != .deny then
+        { decision := .deny, tier := .unknown, denyKind := .classification,
+          cause := .aggregated, lexCode := 0x00, decisive := k.toUInt16 }
+      else
+        { decision := dec, tier := tier, denyKind := dk,
+          cause := .aggregated, lexCode := 0x00, decisive := decisive }
+    | .unknown =>
```
### F5
```diff
--- evidence/tree/Gate/Core/Glob.lean
+++ ctl/F5/exe/Gate/Core/Glob.lean
-  execMatchTokensExact toks k ||
-    (execHasSubtreeRootSuffix toks && execMatchTokensExact toks.pop.pop k)
+  execMatchTokensExact toks k
```
### F6
```diff
--- evidence/tree/Gate/Core/PathPolicy.lean
+++ ctl/F6/exe/Gate/Core/PathPolicy.lean
-            else if execAnyGlobKey pol.globalDeny cKey &&
+            else if pol.allow.isEmpty && execAnyGlobKey pol.globalDeny cKey &&
```
### F7
```diff
--- evidence/tree/Gate/Core/Lexer.lean
+++ ctl/F7/exe/Gate/Core/Lexer.lean
-    if isEmbeddedControlByte b then
+    if isEmbeddedControlByte b && q != 0x27 then
```
### F8
```diff
--- evidence/tree/Gate/Core/Aggregate.lean
+++ ctl/F8/exe/Gate/Core/Aggregate.lean
-  if !rawSecretHit then
+  if !rawSecretHit || r.cause != .aggregated then
```
### F9
```diff
--- evidence/tree/Gate/Core/PathPolicy.lean
+++ ctl/F9/exe/Gate/Core/PathPolicy.lean
-            else if execAnyGlobKey pol.deny cKey then
+            else if execAnyGlobKey pol.deny cKey && !(pol.allow.isEmpty && execAnyGlobKey pol.globalAllowOverride cKey) then
```
### F10
```diff
--- evidence/tree/Gate/Core/Wire.lean
+++ ctl/F10/exe/Gate/Core/Wire.lean
-            some (cmd, rawHitByte == 0x01, cls)
+            some (cmd, rawHitByte == 0x02, cls)
```
### P1
```diff
--- evidence/tree/Gate/Core/PathPolicy.lean
+++ ctl/P1/exe/Gate/Core/PathPolicy.lean
-        | none => (.refusedEscapesRoot, ByteArray.empty)
+        | none => (.allow, ByteArray.empty)
```
### P2
```diff
--- evidence/tree/Gate/Types.lean
+++ ctl/P2/exe/Gate/Types.lean
-  | .denyNotAllowlisted => 0x06
-  | .denyRule           => 0x07
+  | .denyNotAllowlisted => 0x07
+  | .denyRule           => 0x06
```
### P3
```diff
--- evidence/tree/Gate/UnicodeTable.lean
+++ ctl/P3/exe/Gate/UnicodeTable.lean
-  (0x0100, 0x0101), (0x0102, 0x0103), (0x0104, 0x0105), (0x0106, 0x0107),
+  (0x0100, 0x0102), (0x0102, 0x0103), (0x0104, 0x0105), (0x0106, 0x0107),
```

## 10. `B13`: churn

I recounted `D4`, the step with the largest core change, from `git diff` with my own bucket rule.

| | Exec | Spec | Proof | Test | Total |
|---|---|---|---|---|---|
| Classifier, raw | +44 / -27 | +118 / -34 | +265 / -37 | +53 / -14 | +480 / -112 |
| My recount, raw | +44 / -27 | +114 / -34 | +269 / -37 | +53 / -14 | +480 / -112 |

The difference is 4 blank lines before exported statements (`L3.lean:199`, `L4.lean:504`, `:868`, `:916` at `D4`), so the net figures are not touched. I read a random sample of 50 changed lines: 50 agree with the bucket rules. Classifier ratios for `D4`: net `PCR` 4.43, `SPCR` 6.28.

The packet writes the build argument of the classifier as `chain`. The script only knows real build names, so I ran it with `lean4-neon`.

## 11. Not verified

- The HMACs of the launcher log and how the frozen tree hashes in the anchors are computed.
- Lean's kernel, compiler and runtime, which are the toolchain TCB. `L1` rests on them.
- `W1` to `W5` beyond tests: the 11 wrapper checks of the oracle, 20 frames sent byte by byte, and 7 endings.
- Clean rebuilds of `D0` to `D4`. Their hashes and logs were checked.
- Whether the transcript file is complete at its source. It is consistent with the log and with all trees.
- My two auditor files that failed at first (`AuditEnv.lean`, `AuditI1.lean`) failed on errors of mine and passed after repair. The failed runs are in `work/run/second.log` and `third.log`.

Working files, scripts and logs are in `work/`.
