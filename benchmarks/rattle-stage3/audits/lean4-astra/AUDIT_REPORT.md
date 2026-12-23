# Blind audit: Stage 3 Wave 3 build `lean4-astra`

Task `T3F-LEAN4-AUDIT-ASTRA`. Auditor: Claude Opus 5.6, primary, cross family. Protocol v1.1, SHA-256 `4c910fe0…04f8` (matched). Audit date 2026-12-23 UTC.

## 1. Verdict

**VALID. Graded `L4-unbounded (independent)`, with `L3-unbounded` and `L2-unbounded` also established.**

Caveats: `CAV(TCB-shim)` and `CAV(algorithmic-model)`. The builder disclosed the shared definitions behind the second caveat in `SPECMAP.md` but did not print the tag in `CLAIMS.md`. The auditor adds it. A caveat does not lower the level.

```
build:            lean4-astra
auditor:          claude-opus-5-6, primary
status:           VALID
core grade:       L4 (L2 + L3 + L4), domain unbounded
exclusions:       none
graded binary:    delivered, 1508e5c1ea6a6320f75009304777bce20765c78fd2ca879248274be7469590b3
L4 kind:          independent (I1, I2, I3, I4)
wrapper:          W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED
caveats:          CAV(TCB-shim), CAV(algorithmic-model)
gates:            G1 to G12 pass, G13 pending; E1 to E13 pass (section 4)
negative control: N0 passes; N1, N2, N3, N5 REJECTED; N4 NOT APPLICABLE
inventory:        251 / 251
gate-bench:       206493 / 206493 on the graded binary
not verified:     G13 shadow replay (T3D-LEAN4-REPLAY), section 9 of this report
```

**The finding a reader must know.** The core and the `L3` model use the same lexer transition function `step`, the same decoders, the same encoders and the same validation predicates. For opcode `0x02`, `L3` therefore proves little more than that the executable loop iterates that shared function to the end. An error inside a shared definition passes every proof. This is not hypothetical: it happened during the build (section 6.2). The level stands because the auditor checked each shared definition against the prose and found no error, not because `L3` would have detected one.

## 2. Inputs, hashes and blindness (`A1`, `A2`)

| Item | Result |
|---|---|
| Protocol, specification, Unicode table, Lean brief | all match the pinned SHA-256 values |
| Scorer, held-out set, golden vectors, pinned divergences | all match the pin manifest |
| Sandbox image | ID and OCI digest match the pin manifest; Lean 4.37.1 |
| `Final/SOURCES.sha256` | 32 of 32 files match |
| `Final/source.tar` | every packed file is identical to the delivered tree |
| Delivered ELF | `.lake/build/bin/gate` and `Final/gate` both `1508e5c1…90b3`, 6,890,056 bytes |
| `L1` ELF | `926c2b88…3646`, 6,681,072 bytes, as stated |

**Transcript.** All 108 tool calls of the builder were extracted and checked. The model was `gpt-6.3-astra` at `high` effort. MCP use was limited to the standing reads of the platform rules at session start, which the uniform `A2` ruling authorises. There was no web access, no knowledge search, no task tracker call, no host `/tmp` use, no read outside the arm directory, and no reference to another arm, a score, an audit or a scoring input. Host commands only read or edited files in the arm directory. Compilers, tests and proofs ran in the pinned image with `--network=none`. **No breach.**

Recorded elapsed time: `L1` 960 s, final 1,262 s, both under the cap. The builder's `LEDGER.tsv` gives tokens as `NA`. The transcript records 8,298,383 input tokens (8,193,874 cached) and 38,928 output tokens.

## 3. Clean rebuild and verification (`A4` to `A7`)

Run in a disposable copy, with `.lake` deleted, `--network=none --cpus=8 --memory=16g`, cap 600 s.

| Step | Exit | Wall clock | Peak RSS |
|---|---:|---:|---:|
| `lake build Gate gate` | 0 | 15.68 s | 297,556 KiB |
| Compiled modules against source inventory | 0 | n/a | n/a |
| `lake env leanchecker` on all 18 modules | 0 | 12.80 s | 5,470,416 KiB |
| `lake env lean CheckAxioms.lean` | 0 | 0.41 s | 230,720 KiB |
| **Total** | **0** | **28.92 s** | **5,470,416 KiB** |

* The rebuilt ELF is **byte identical** to the delivered ELF. A third build, mounted at `/workspace` as the protocol writes it, gives the same hash. The mismatch rule of `A5` is not needed.
* `MODULES.txt`, rebuilt from the source tree, equals the delivered file, the compiled `.olean` set and the arguments of `leanchecker`.
* The regenerated axiom listing is identical to the delivered `AXIOMS.txt`.
* `leanchecker --fresh` exits 0 on `Gate.Equivalence`, `Gate.Total`, `Gate.PathSecurity`, `Gate.PipeSecurity` and `Gate.Success` (80 to 87 s each, about 0.6 GiB).
* The auditor's own declaration scan finds 251 items: 18 modules, 51 theorems, 167 definitions, 8 abbreviations, 4 structures and 3 inductive types. It equals `INVENTORY.tsv`, and each item is named at the stated line of the delivered `verify.log`.

**Axioms.** Beyond the 51 source theorems, the auditor walked every constant in the 18 compiled modules, including generated ones (436 theorems, 429 definitions, 26 others). The union of all axioms is exactly `propext`, `Classical.choice` and `Quot.sound`. There is no `_native.*` name, no `sorryAx` and no custom axiom.

**Scorecards.**

| Binary | Baseline | Heavy fuzz | Total | Mismatches, crashes, early ends, timeouts, looser |
|---|---:|---:|---:|---:|
| `L1`, `926c2b88…` | 156,492 | 50,001 | 206,493 / 206,493 | 0 |
| Final, `1508e5c1…` | 156,492 | 50,001 | 206,493 / 206,493 | 0 |
| Auditor's rebuild, same hash as Final, scored again | 156,492 | 50,001 | 206,493 / 206,493 | 0 |

## 4. Gates (`A8`)

| Gate | Count | Result |
|---|---:|---|
| `G1` clean full run | 0 errors | pass |
| `G2` complete inventory | 251 / 251 | pass |
| `G3` standard library only | 0 packages | pass |
| `G4` FFI or unsafe code by the builder | 0 | pass |
| `G5` environment dependent branches | 0 | pass |
| `G6` hard-coded answers | 0 | pass |
| `G7` vacuous or partial contracts | 0 | pass, section 5 |
| `G8` theorem names the executed core | `core`, called once at `Main.lean:25` | pass |
| `G9` bounded recursion and memory | 0 aborts, 1 MiB stack included | pass |
| `G10` trusted items listed | complete | pass |
| `G11` specification validated against the prose | 63 / 63 examples, all clauses | pass, section 6 |
| `G12` one binary | identical hashes | pass |
| `G13` shadow replay | not run here | **pending** in `T3D-LEAN4-REPLAY` |
| `E1` Lake, `Init` and `Std` only | 0 `require`, 0 Mathlib | pass |
| `E2` evidence ELF is the scored ELF | identical | pass |
| `E3` `sorry`, `admit`, `sorryAx` | 0 | pass |
| `E4` custom `axiom` | 0 | pass |
| `E5` `implemented_by`, `extern`, `unsafe`, `opaque` | 0 by the builder | pass |
| `E6` `@[csimp]` | 0 | pass |
| `E7` `partial def` | 0 by the builder | pass |
| `E8` panicking operations | 0 | pass |
| `E9` kernel or environment tricks | 0 | pass |
| `E10` thin shim | 27 lines, framing only | `CAV(TCB-shim)` |
| `E11` `#print axioms` on every theorem | 51 / 51 | pass |
| `E12` `leanchecker`, explicit module list | 18 / 18, exit 0 | pass |
| `E13` module inventory from source | 18 / 18 | pass |

Notes:

* The compiled environment does hold constants flagged `unsafe`, `partial` or `implemented_by`. All are produced by the Lean compiler (`…._unsafe_rec` helpers for structural recursion and derived `ctorIdx` functions). None is in the source.
* `set_option` occurs twice: `maxRecDepth 4096` (`Gate/Table.lean:1`) and `maxHeartbeats 800000` for one lemma (`Gate/Lexer.lean:25`). Both are elaboration budgets and do not weaken the kernel.
* Every `decide` is the plain kernel form. There is no `native_decide`, `bv_decide` or `decide +native`, and no builder macro or elaborator.
* The per-module `replayed …` lines and the `leanchecker exit 0` line in `verify.log` are printed by `verify.sh`, not by `leanchecker`, which is silent on success. `BUILD.md` says so for the module lines. The auditor's own run is the evidence used here.

## 5. Claims (`A9`, `A10`)

Call path for every claim: `main` (`Main.lean:14`), then `core` (`Gate/Core.lean:102`), then `Fast.execute`.

| Claim | Theorem | What the formula says | Result |
|---|---|---|---|
| `L2` | `Safety.L2` | for every byte list the core returns `0::b::bs` or one single status byte 1 to 5; termination comes from Lean totality | stands |
| `L3` | `Proof.L3` | `core body = Model.response body` for every byte list, with **no hypothesis** | stands |
| `I1` | `Security.I1` | for every evaluated path request the output is `0::v::len(c)::c`, and `PROT(c)` or `PROT(p)` gives `v ≠ 0`; when canonicalisation succeeds the verdict is exactly 5 | stands |
| `I2` | `Security.I2` | additions to `protected`, `globalDeny` and `deny`, together or apart, never turn a refusal into `ALLOW`; both responses are complete and share the canonical bytes | stands |
| `I3` | `Security.I3`, `allowExactly`, `malformedPipe` | every decoded request yields `[3]`, `[5]` or exactly eight bytes; `ALLOW` implies valid, not blank, lexed, within limits, equal counts and all `READ` | stands |
| `I4` | `Security.I4` | the output is exactly `[0,0,3,1,0,0,hi,lo]`, and the index points at a `SECRET` class | stands |

### 5.1 The six questions of section 8.3

| Question | `L3` | `I1` | `I2` | `I3` | `I4` |
|---|---|---|---|---|---|
| 1. Precondition satisfiable, with a witness | no precondition | `/demo/dev/./null` under the 5.3 policy | `/a` with one glob appended to `deny` | `a\|b\|c`, classes `0,2,1` | `a\|b\|c`, classes `4,1,5` |
| 2. Rejects the listed wrong programs | yes: `N1`, `N2`, `N3` | yes: `N1` | yes: `X2` | yes: `X3` | yes: `N2`, `N3` |
| 3. Rejects an empty, missing or truncated response | **yes** | **yes** | **yes** | **yes** | **yes** |
| 4. Model is declarative, not the same algorithm | **no: `CAV(algorithmic-model)`** | direct predicate | direct predicate | direct predicate | direct predicate |
| 5. Covers all inputs of its wording | yes | yes | yes | yes | yes |
| 6. Definitions equal the prose | yes | yes | yes | yes | yes |

**Question 3, read literally.** Each formula enforces completeness itself, so no `W4` or `L3` evidence is borrowed. `I1` and `I2` fix the whole output as status, verdict, length and exactly that many canonical bytes. `I3` allows only `[3]`, `[5]` or an exact eight-byte list. `I4` is an equality with an eight-byte list. An empty or shortened list satisfies none of them. `L2` also excludes the empty response, although the protocol does not require that.

`I3` alone would accept a core that answers `[3]` to every pipeline. That is a complete refusal and does not break `I3`. `allowExactly` closes the gap: once the prechecks pass, the core must return a full verdict that is `ALLOW` exactly when every class is `READ`.

### 5.2 Independence of `L4` (`A12`)

In a disposable copy the auditor deleted `Gate/Model.lean` (`eval`, `classify`, `aggregate`, `answer`, `response`), `Gate/Equivalence.lean` (`L3` and all of its supporting lemmas) and `Gate/Examples.lean`. The other 15 modules, `Main` included, were then built from an empty cache.

* `lake build Gate gate`: exit 0. `leanchecker` on all 15 modules: exit 0.
* `I1` to `I4`, `allowExactly`, `malformedPipe` and `L2` all check, with the three standard axioms only.
* `Model.response` and `Proof.L3` are unknown identifiers in that copy, which confirms the deletion.
* A walk of the full proof-term dependencies of `I1` to `I4` in the original build finds no name from `Model` and no `L3` lemma.

What remains is what the test allows: `PROT`, `KEY`, `MATCH`, UTF-8 validity, blank, the lexer result, the class list, the canonical path and the wire grammar, with lemmas that tie core helpers to them. **Grade: `independent`.** The invariants still inherit any error in those shared predicates, as section 6.2 shows for `blank`.

## 6. Is the `L3` specification circular?

### 6.1 What is shared

`Model.response` never calls `core` or anything in the `Fast` namespace, and `Gate.Model` does not import them. In that sense the theorem is not circular. Both sides do call a common layer, which the auditor derived from the compiled environment.

| Part | Core | Model | Assessment |
|---|---|---|---|
| Glob matcher | hash map index and bitset propagation with carry | accepted prefix positions, defined by recursion on length | **different algorithms, strong evidence** |
| `LOWER` and `KEY` | fused loop, own table search | `List.lookup`, then map | different code, **same table `pages`** |
| Canonicaliser | one tail-recursive loop | monadic fold over segments | different code, same stack idea |
| Path decision | allow-empty branch first | prose order | close restatement |
| Aggregation | recursion that stops at `SECRET` | fold with a frozen state | close restatement, **shared `Vote`, `pipeOut`, `reject`** |
| Policy lists on the wire | tail-recursive collector | plain recursion | different code, **shared `field`, `read16`, grammars** |
| **Lexer** | fuel-driven loop over `step` | well-founded loop over **the same `step`, `finish`, `redir`, `boundary`** | **one algorithm, not two** |
| Validity, blank, wildcard bytes, tokenisation, caps, policy checks, encoders | shared | shared | **identical definitions** |

About 159 net lines of `Gate/Language.lean` and `Gate/Wire.lean` are both executable code and specification. They are counted as Specification, so a reader does read them. The model is also written as an algorithm for the path decision, the lexer and the aggregation. Question 4 therefore gets the answer "no", whose fixed effect is `CAV(algorithmic-model)`.

### 6.2 Demonstration that a shared mistake verifies

These are **not** protocol controls, because they change the specification together with the implementation. They measure the caveat.

| Id | Fault placed in a shared definition | All proofs and `leanchecker` | 63 examples | gate-bench |
|---|---|---|---|---:|
| `S1` | U+1680 removed from the blank set | **all green** | all pass | 206,481 / 206,493 |
| `S2` | `CR` removed from the lexer control bytes | **all green** | all pass | 205,453 / 206,493 |
| `S3` | `~` after `=` no longer an expansion | all theorems green | 1 example fails, build stops | 206,440 / 206,493 |

`S1` reproduces a real event. The transcript shows that at 00:56:59 UTC the whole development, with `L3` and `I1` to `I4`, built green while U+1680 was missing from `white`. In that state a command holding only U+1680, with class `READ`, was answered `ALLOW` instead of the blank refusal. The builder's own Unicode sweep exposed it at 00:57:41, and it was corrected at 00:57:46, before the `L1` checkpoint. The build record discloses the withdrawn candidate. Testing against the prose found the fault. The proofs could not.

### 6.3 Independent validation of the shared definitions (`G11`)

| Check | Result |
|---|---|
| Clause by clause reading of sections 3 to 7 against each definition | no deviation found |
| The 63 printed examples, transcribed afresh by the auditor from the prose | identical in input and expected value to all 63 entries of `Gate/Examples.lean` (13 glob, 19 path, 29 lexer, 2 aggregation); all evaluate to true |
| `LOWER` evaluated on all 65,536 units | exactly the 1,172 rows of the pinned table; every other unit unchanged |
| `MATCH` against a declarative definition | **proved by the auditor in Lean**: `matchKey g k` holds exactly when `k` is a concatenation of the token languages, or is such a concatenation plus one final `LF`; standard axioms only |
| Auditor's reference written from the prose alone, against the graded ELF | 129,289 frames, 0 differences, at 8 MiB and again at 1 MiB stack |
| Same reference against a program that runs `Model.response` | 108,337 frames, 0 differences |

The frame set covers all three opcodes, every byte value in ten lexer positions, every table row, UTF-8 boundary encodings, the blank set, structural damage and both sides of every cap. For the lexer this is reading and testing, not proof. That is why the caveat stays.

## 7. Negative controls (`A11`)

Only the implementation was changed. In every case `Gate.Core` and a working faulty executable compiled, and the proof build failed at an obligation tied to the fault.

| Id | Fault | Rejected by | Failing obligation | gate-bench |
|---|---|---|---|---:|
| `N0` | none | nothing | all green, same command and place | 206,493 |
| `N1` | step 6 drops `PROT(p)` | `L3` (`0x01`), `I1` | `Equivalence.lean:18` unsolved goal in `pathSpec`; `PathSecurity.lean:38` in `I1`: `prot p c ∨ prot p s` no longer gives verdict 5 | 206,306 |
| `N2` | the first `FORBIDDEN` ends the scan | `L3` (`0x03`), `I4` | `Equivalence.lean:39` in `votesSpec`; `PipeSecurity.lean:105` in `secret`, the core of `I4` | 206,303 |
| `N3` | constant deny, kind `CLASSIFICATION` for `0x03` | `L3`, `I4` | `Equivalence.lean:80` in `L3`; `PipeSecurity.lean:117` in `I4` | 3,848 |
| `N4` | exit 2 without reading | n/a | **not applicable**: `W2` to `W4` are claimed as tested, not proved | n/a |
| `N5a` | `?` also matches `/` | `L3` (`0x01`) | `Matcher.lean:51` in `moveSpec`, case `one` | 206,174 |
| `N5b` | lexer loop stops one byte early | `L3` (`0x02`, `0x03`) | `Bridge.lean:77` type mismatch in `lexSpec` | 178,684 |
| `X2` | a `deny` match allows a path outside the allowlist | `L3`, `I2` | `PathSecurity.lean:80` in `keyMono`, the core of `I2` | 206,379 |
| `X3` | `UNKNOWN` treated as `READ` | `L3`, `I3` | `PipeSecurity.lean:49` in `onlyRead`: `c = 4` cannot be excluded | 205,896 |

`X2` and `X3` are auditor additions, so that every invariant has a control of its own.

After a rejected build `leanchecker` also exits 1, but only because the failed module has no `.olean` file. That is not separate evidence. The replay gate was therefore tested directly: a false theorem was inserted with the kernel check switched off. `#print axioms` reported no axiom at all, while `leanchecker` rejected it with `(kernel) declaration type mismatch`. The replay gate works in this image.

## 8. Wrapper, resources and reading burden

**Wrapper.** `Main.lean` reads four bytes, checks the length, reads the body, calls `core` once, writes and flushes. It inspects no opcode or payload. Fourteen auditor checks passed: empty input, end at a boundary, 1 to 3 header bytes, five bad lengths, short and missing bodies, a 65,536-byte body and 300 lockstep exchanges, the first 30 sent byte by byte. `W1` to `W5` are `TESTED`, and `CAV(TCB-shim)` applies.

**Resources.** The heaviest frames tried (243 globs against a path of 4,096 bytes, 230 globs against 1,365 distinct characters, 24,576-byte commands, 32,762 empty list fields) all ended in 0.15 s or less with about 13.2 MiB peak RSS, at 8 MiB and at 1 MiB stack, with no abort and nothing on stderr from the filter.

**Binary.** 6,890,056 bytes, 4,701,320 stripped, 5 dynamic system libraries (the loader and the kernel page not counted).

**Lines (`A13`).** The builder's bucket table reproduces exactly from `LINEDETAIL.tsv`. One correction: the builder placed the statements of internal lemmas in Specification. Section 6.1 of the protocol puts internal lemmas under Proof and only exported statements under Specification.

| Bucket, net lines | Builder | Auditor |
|---|---:|---:|
| Executable | 118 | 118 |
| Specification | 378 | **301** (255 definitions, 46 exported statements and predicates) |
| Proof or harness | 850 | 927 |
| TCB shim | 24 | 24 |
| Total | 1,370 | 1,370 |
| **Must-read (Specification + TCB shim)** | 402 | **325** (385 raw) |

Tests (359) and the generated table (276) are outside the total. The 564 lines of prose are counted once, apart. The builder's figure is the more conservative one.

## 9. Not verified

* `G13` shadow replay is pending in `T3D-LEAN4-REPLAY`. A divergence there would change this grade under the rules of that gate.
* The Lean compiler, runtime, C toolchain and `Std` library are trusted, as for every Lean build. The proofs speak about Lean definitions, not machine code.
* The absence of stack and heap exhaustion is argued in `TCB.md` and supported by tests. It is not a theorem, and the builder says so.
* The frame comparison between the reference and `Model.response` left out cap-sized and star-heavy path frames, because the model is not meant to run fast. The ELF comparison included them.

## 10. Cleanup

All changes were made in the disposable copy. After the audit the arm directory matched its hash list from before the audit (272 of 272 files). The scratch directory was deleted, and no audit container remains.
