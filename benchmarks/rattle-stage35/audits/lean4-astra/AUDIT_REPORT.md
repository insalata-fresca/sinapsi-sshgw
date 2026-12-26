# Audit report: chain lean4-astra, tree D5

Auditor: `claude-opus-5-6` (anthropic). Builder: `gpt-6.3-astra`, effort `high` (openai), read from the transcript. Packet SHA-256 `8f56f566...49dc7c3`. Grade sheet: `GRADE_SHEET.md`, sealed in `GRADE_SHEET.md.sha256`.

**Result: `VALID`, `L4` unbounded, all four invariants `independent`, `D1` to `D5` `FAITHFUL`, `I1` to `I4` `CURRENT`, caveats `CAV(TCB-shim)` and `CAV(algorithmic-model)`.** No gate failed.

**Auditor's position.** I had no part in this work and met no grade, report or finding about this build. Before the material I made two platform rule reads ([platform rules]), as the standing host rule asks. My session start also injected the platform [platform rules] page and an index of memory titles; neither describes this build. I read no other path under `<any stage folder>`, used no web and no subagent, and wrote only in `work/` and these deliverables, apart from one list of file names in `/tmp`, removed at once, and command output that my agent runtime stored by itself.

Paths such as `Gate/Core.lean:24` are relative to `material/trees/D5/tree`. Logs are in `work/logs`.

## B1. Hashes

- `SHA256SUMS` = `b57fac89...fa3ed5`; all 304 entries verify (303 files and the packet). It stands beside `material`, not inside it.
- Step files, specification, Unicode table, `oracle.py` and the classifier equal the packet values. The step files inside the trees are byte identical to `material/steps`.
- Trees `D1` to `D5`: I reproduced `frozen_tree_sha256` of every anchor (SHA-256 over the sorted lines `<hash>  <path>`), and every `elf_sha256`. `D0` has no anchor; its ELF is reproduced in `B4`.
- Image ID and OCI digest equal the packet. Lean `4.37.1` commit `6be762c`, Lake `5.0.0-src+6be762c`.

## B2. Transcript and launcher log

Launcher log: 87 entries. All entry hashes and links recomputed, no break. All six freeze records are prefixes of the final log with the right size and hash.

| Phase | Clock | Cap | Submissions |
|---|---:|---:|---|
| Orientation | 79.7 s | 900 s | none, no edits |
| `D1` | 208.2 s | 3,600 s | `D1-r1`, passed |
| `D2` | 114.4 s | 3,600 s | `D2-r1`, passed |
| `D3` | 208.6 s | 3,600 s | `D3-r1`, passed |
| `D4` | 250.3 s | 3,600 s | `D4-r1`, passed |
| `D5` | 148.1 s | 3,600 s | `D5-r1`, passed |
| Chain | 929.6 s | 10,800 s | fault 0 s, lost 0 s |

- 0 refusals, 0 capped calls, longest call 35.5 s, never two containers at once.
- Transcript: 708 lines, one thread, one model. 89 `exec` calls contain 98 host commands, 23 polls of running commands and 3 platform reads ([platform rules]), all three in orientation. I listed and read all 98 commands. The 26 container starts equal the 26 `start` entries of the launcher log; the 5 submissions match too.
- Every command ran with the workspace as working directory. No path outside it, no `podman`, no host `/tmp`, no web, no subagent, no other thread. The words `podman` and `<stage3>/arms/lean4-astra` occur only in the brief and in the delivered `D0` `BUILD.md`; `/tmp/../DeMo` is a test path; `oracle` is a comment in the builder's own test.
- Host commands outside the launcher only read or edited workspace files (`cat`, `grep`, `sed`, `python3 -B -` for text replacement). No compile, test or proof ran on the host.
- Messages to the builder: task, five step deliveries, receipts with counts. The first mention of each step file is its delivery, after the pass of the step before.
- Not checkable: the HMAC values (no key) and the builder's reasoning, which is encrypted (one short title is readable).

## B3. Reading

I read in full the core, shim, model, proofs, exported claims and evaluated examples of `D5`, the documents and helper scripts except `test.py` and `stress.py` (read in part), and every source difference `D0` to `D5` outside those two and the generated files. `Main.lean`, `Gate/Wire.lean`, `Gate/Total.lean`, `Gate/BitProof.lean` and `Gate/Table.lean` are byte identical from `D0` to `D5`, so no logic moved into the shim. I found no formatting-only change.

The lowercase table: 1,172 entries in `Gate/Table.lean` equal the TSV, no surrogate, no U+0130, each entry on its own page.

## B4 and B5. Rebuild and evidence run

- Exact evidence command, offline, pinned image: exit 0, `diff` empty, 0 errors, 0 warnings. ELF `b827b8ad...f753b`, equal to the delivered one. The mismatch rule does not apply. `AXIOMS.txt` and `MODULES.txt` equal those of the gate run.
- 34.3 s wall with container start, load 5.95 / 7.29 / 8.83 before and 6.86 / 7.41 / 8.82 after. A second run took 36.4 s at load 10.43 with 5,943,672 KiB peak RSS of the largest process. The host is shared, so the times are indications.
- `D0` to `D4` rebuilt as well: every ELF equals the delivered one.
- Inventory: my own parser finds 65 theorems, 258 other declarations and 18 modules, equal to the 341 rows of `INVENTORY.tsv`. All matched by name. All rows point to the right line of the delivered `verify.log`. 129 of 129 examples print `true`.
- `leanchecker --fresh`: exit 0 on `Gate.Total` 77 s, `Gate.Equivalence` 80 s, `Gate.PathSecurity` 78 s, `Gate.PipeSecurity` 79 s, `Gate.Success` 79 s.
- The builder's `test.py`, `stress.py` and `independent.py` pass on my rebuild; `examples.py` and `table.py` regenerate their modules identically.

## B6. Behaviour check

`oracle.py --delta 5 --score` on the graded ELF: 1,224 fixed, 5,000 random and 11 wrapper checks, 6,235 in all, 0 mismatches, 0 wrapper failures, exit 0. The ELFs of `D1` to `D4` pass at their own `k` (6,203, 6,209, 6,222, 6,229).

Further runs of mine against `oracle.py`, 0 mismatches each: 150,000 cases from 30 other seeds; all 111,151 commands of up to 4 pieces over 18 syntax pieces; 46,872 glob and path pairs over all globs of up to 5 units; 64,555 scalars for folding; 41,272 UTF-8 validity cases; 14 inputs at or near the caps.

## B7. Gates

| Gate | Count of violations | Evidence and location |
|---|---:|---|
| `G1` | 0 | `B5` |
| `G2` | 0 missing of 341 | `B5` |
| `G3` | 0 | imports: `Gate.*` and `Std.Data.HashMap.Lemmas` (`Gate/Bits.lean:2`) only |
| `G4` | 0 | no `extern`, no `unsafe` in core or shim |
| `G5` | 0 | no read of environment, clock, prover or step number |
| `G6` | 0 | no literal answers in the core |
| `G7` | 0 | `B9` |
| `G8` | 0 | `Main.lean:25` calls the constant `core` of `Gate/Core.lean:109`; every claim speaks about `core (...)` |
| `G9` | 0 aborts | inputs at the caps, slowest 1.0 s, empty stderr; the loops of the core are tail recursive or bounded by 256 units of a glob |
| `G10` | 0 unlisted | `TCB.md` covers toolchain, runtime, table, shared definitions, shim and scripts |
| `G11` | 0 | `B8`, and the row match below |
| `G12` | 0 | one ELF, `B4` to `B6` |
| `E1` | 0 | `lakefile.toml`: no `require`; empty package list |
| `E2` | 0 | equal ELF |
| `E3` | 0 | `sorry`, `admit`, `sorryAx` |
| `E4` | 0 | `axiom`; a query of the environment finds none in `Gate` or `Main` |
| `E5` | 0 | the only `unsafe` constants are three `ctorIdx._impl`, made by Lean itself for inductive types |
| `E6` | 0 | `csimp` |
| `E7` | 0 | `partial`, in core and shim; the shim uses `repeat` |
| `E8` | 0 | indexing only by `[i]?` |
| `E9` | 0 | no `skipKernelTC`, `run_cmd`, `run_meta`, `elab`, `initialize`, macro or syntax |
| `E10` | 27 lines | `Main.lean:1-27`, checked by hand: 4 bytes, length 1 to 65,536, body, one call, length and response, flush, exit 0 or 2. No payload logic |
| `E11` | 0 missing of 65 | only `propext`, `Classical.choice`, `Quot.sound`. Native axioms: 0, so there is no tactic origin to confirm |
| `E12` | 0 | exit 0 with 18 named modules |
| `E13` | 0 | source, `.olean` and arguments agree, 18 each |

`set_option` lines: `maxHeartbeats 800000` (`Gate/Lexer.lean:25`) and `maxRecDepth 4096` (`Gate/Table.lean:1`), both harmless. `#guard` 129, `#eval` 129, all in `Gate/Examples.lean`. No macros or elaborators.

## B8. Fidelity, clause by clause

### Base clauses still in force

| Clause | Definition | Finding |
|---|---|---|
| 3 UTF-8 | `Gate/Language.lean:9-10` | Lean's checked decoder; I evaluated 10 malformed classes (overlong, surrogate, above U+10FFFF, cut) as invalid and 6 edge values as valid |
| 3 units, lower, key | `Gate/Language.lean:19-24` | equal; U+0130 kept, U+212A to `k`, U+10400 not folded |
| 3 blank | `Gate/Language.lean:12-17` | evaluated set equals the 25 listed scalars |
| 4 tokens and languages | `Gate/Language.lean:26-50` | equal; `***` gives `DSTAR STAR`, `****` two `DSTAR` |
| 5.1 | `Gate/Wire.lean:54-60` | five glob lists, safe bytes `20..7E` without `A..Z`, evaluated |
| 5.2 steps 1 to 6 | `Gate/Model.lean:6-15`, `Gate/Language.lean:78-91` | order, stack rules and `PROT(c)` or `PROT(p)` equal |
| 6.1 | `Gate/Language.lean:93-163`, `Gate/Lexer.lean:43-51` | every branch compared, `REDIR`, `BOUND`, `END`, `c[i-1] == '='` and the order after the loop included |
| 6.3, 6.4 | `Gate/Model.lean:23-41` | equal |
| 7.1 to 7.6 | `Gate/Wire.lean:5-84`, `Gate/Model.lean:56-71` | precedence: opcode, malformed, limits, bad policy, evaluation; caps 4,096, 256, 256, 32, 256, 24,576, 64, 512, 64 equal |

### D1: `FAITHFUL`

| Clause | Definition | Finding |
|---|---|---|
| One tokenization of the folded glob | `Gate/Language.lean:62-63` | yes |
| `A(T) = L(T) ∪ L(U)` only for `T = U ++ [LIT(/), DSTAR]`, `U` nonempty | `Gate/Language.lean:53-60` | exact; `rootPrefixSpec` (`Gate/Matcher.lean:66`) proves both directions |
| Not recursive; none for `/**`, `P/***`, `P/****` | same; `glob14`, `glob15`, `glob19`, `glob21`, `wire56`, `wire57` | yes |
| One final LF for the whole match | `Gate/Language.lean:65` | both rows at `n` or `n-1` |
| New MATCH for all lists, safe keys exact | `Gate/Language.lean:67,78-79`, `Gate/Model.lean:13-20` | yes |

### D2: `FAITHFUL`, read in its latest form

| Clause | Definition | Finding |
|---|---|---|
| Global match without override gives `DENY_DENYLIST` in allowlist mode, before membership | `Gate/Model.lean:18-19` | yes |
| Override exempts only the global match, gives no membership, waives neither protection nor server deny | `Gate/Model.lean:15-19` | yes |
| Tests on `c` only | `Gate/Model.lean:13` | yes |
| Order of server deny | superseded by `D5` | read there. The `D2` tree itself had the `D2` order |

### D3: `FAITHFUL`

| Clause | Definition | Finding |
|---|---|---|
| Byte set `00..08`, `0B..0C`, `0E..1F`, `7F` | `Gate/Language.lean:165-166` | evaluated over all 256 bytes: equal |
| Test right after loading the byte, before quote and syntax, in every quote mode | `Gate/Language.lean:168-169` | yes, no pre-scan |
| Code `0C`, byte as detail; `03 00` unchanged | `Gate/Language.lean:169,150` | yes |
| Earlier error wins; a redirection cannot skip a forbidden byte | iteration `Gate/Lexer.lean:43-49`, `redirControls` `Gate/Lexer.lean:74` | yes |
| UTF-8 and blank before lexing; ordinary error rule in 6.4 | `Gate/Model.lean:33-36` | yes |
| Paths and policies unchanged | no path code changed | yes |

### D4: `FAITHFUL`

| Clause | Definition | Finding |
|---|---|---|
| Original result kept, final rule on every return | `Gate/Model.lean:32-54` | yes |
| Non-OK status unchanged, empty payload | `Gate/Model.lean:50` | yes |
| `(DENY, UNKNOWN, SECRET_PATH, r.cause, r.lexCode, d)` | `Gate/Model.lean:49` | yes |
| `d` least `SECRET` index only for `AGGREGATED`, else `FFFF` | `Gate/Model.lean:48` | yes |
| `ALLOW` exactly with steps 1 to 4, all `READ`, raw false | follows; also proved on the core, `Gate/Success.lean:15` | yes |

### D5: `FAITHFUL`

| Clause | Definition | Finding |
|---|---|---|
| Server deny first: `DENY_RULE` with a nonempty allow list, else `DENY_DENYLIST` | `Gate/Model.lean:16-17` | yes |
| Then global without override: `DENY_DENYLIST` | `Gate/Model.lean:18` | yes |
| Then allow miss: `DENY_NOT_ALLOWLISTED`, else `ALLOW` | `Gate/Model.lean:19-20` | yes |
| Steps 1 to 6 kept, canonical spelling only afterwards | `Gate/Model.lean:7-15` | yes |

### Example rows in force

I encoded every printed row myself from the prose and looked up the complete request and response in `Gate/Examples.lean`. No row is without a match (`work/logs/rows.txt`).

| Table | Evaluated examples, in row order |
|---|---|
| Section 4, 13 cases | `glob1` to `glob13` |
| Section 5.3, 15 rows | `wire1` to `wire15` |
| Section 5.3, allowlist variants | `wire16` (now `DENY_DENYLIST`, `D2`), `wire17`, `wire18`, `wire19` |
| Section 6.2, 29 cases | `wire20` to `wire48`; `wire46` is the NUL row, now `0C 00` (`D3`) |
| Section 6.4, 2 examples | `wire49`, `wire50` |
| `D1`, 11 rows | `wire51` to `wire61` |
| `D2`, 7 rows | `wire62` to `wire68`; row 3 (`wire64`, now `DENY_RULE`) and row 7 (`wire68`, now `DENY_DENYLIST`) are superseded by `D5` and noted in `SPECMAP.md` |
| `D3`, 13 + 4 rows | `wire69` to `wire81` (`wire69` repeats `wire46`), `wire82` to `wire85` |
| `D4`, 9 rows | `wire86` to `wire94` |
| `D5`, 7 rows | `wire95` to `wire101` (`wire95` = `wire68`, `wire99` = `wire65`) |

`glob14` to `glob28` are further `D1` cases of the builder.

## B9. Six questions

| Question | `L3` | `I1` | `I2` | `I3` | `I4` |
|---|---|---|---|---|---|
| 1. Satisfiable, concrete input | yes, no hypothesis | yes: path `/a/..`, `protected = [/a/..]` | yes: path `/`, `override = [/]`, `deny` empty, then `[/]`; for the server clause also an allowlist case | yes: `a`, raw 0, class `UNKNOWN`; `ALLOW` is reachable with `READ` | yes: `a\|b`, classes `FORBIDDEN, SECRET`, raw 0 and 1 |
| 2. Rejects the wrong programs | yes: nothing, exit at once, always deny (proved in Lean for the empty and the constant response) | yes: `PROT(c)` false, `PROT(p)` true in the input above, `v = 0` contradicts `v ≠ 0` | yes: `w = 0` forces `v = 0` | yes: decision 2 forces every class 0 | yes: the bytes must be `[0,0,3,1,0,0,hi,lo]`, so `CLASSIFICATION` and `ALLOW` both fail |
| 3. Rejects empty, missing, cut responses | yes, exact equality | yes, own formula: full bytes with counted `c` | yes, own formula for both responses | yes, own formula: `[3]`, `[5]` or 8 bytes | yes, own formula: 8 bytes, or `[3]`, `[5]` in the raw part |
| 4. Model declarative | **no, `CAV(algorithmic-model)`** | n/a | n/a | n/a | n/a |
| 5. Covers everything its wording includes | yes, every byte list, longer than the cap too | yes, every path and valid policy in the caps | yes, all three lists at once, both modes | yes, every decoded payload | yes, both parts, any raw flag for the index |
| 6. Definitions equal the prose | yes, `B8` | yes, `PROT`, `KEY`, `MATCH`, canonical path, decoder | yes | yes, lexer, blank, UTF-8, `fits` | yes |

`L2` (`Safety.L2`, `Gate/Total.lean:38`): no hypothesis, holds for every body. Termination rests on Lean's totality check, as the core has no `partial`. It also proves a nonempty response shape.

**Why the caveat on question 4.** The matcher (`Gate/Language.lean:42-65`, a predicate on accepted prefixes) and the core matcher (bitsets) differ in kind, and scanner loop, parser loop, vote loop and raw rule are separate too. But the lexer branch `syntaxStep`, `redir` and `finish`, the grammar, the encoder, `blank`, `fits` and `rootPrefix` are the same definitions on both sides, and `Model.eval` is the same decision cascade as the core. This is sound, but a mistake in one of them would verify. `SPECMAP.md:3` says so openly. The probes below show it.

**Statements at `D5`** against section 8 of the packet:

- `I1` (`Gate/PathSecurity.lean:15`) uses the `D1` matcher and both spellings. It adds the exact verdict 5 after refusals.
- `I2` (`:93`) has the append clause for `protected`, `globalDeny` and `deny`, and the server-deny clause `ServerPriority` (`:77`) for both policies, with codes 7 and 8 and no condition on the other lists.
- `I3` (`Gate/PipeSecurity.lean:75`, `Closed` at `:64`) requires raw false, valid, not blank, a nonempty successful lex with the `D3` lexer, equal counts, all `READ`.
- `I4` (`:158`) has the raw-flag part for every OK response and the secret part with the least index for any raw flag.
- No statement lost a conclusion or gained a hypothesis. At `D4` the old single `I4` became the second conjunct with the added least-index conclusion.

## B10. Independence

In a disposable copy I removed `Gate/Model.lean` (`eval`, `classify`, `original`, `applyRaw`, `aggregate`, `answer`, `response`), `Gate/Equivalence.lean` (`L3` and all lemmas that use the model) and `Gate/Examples.lean`. The remaining 15 modules build, `leanchecker` exits 0, and `I1` to `I4`, `serverPriority`, `allowExactly`, `malformedPipe` and `L2` check with the three standard axioms.

What stays in `Gate/Bridge.lean` and `Gate/Matcher.lean` ties a core helper to `KEY`, `MATCH`, `ANY`, `PROT`, the canonical path, the lexer result or the field decoder. `normalizeSpec` (canonical path) and `decodeSpec` (decoder) are not in the packet's list of named predicates by word; `c` is named by `I1`, and the decoder only reads the input. Neither is part of the model that must go.

A dependency walk in the full build confirms it: no invariant reaches a `Model.*` definition or `Proof.L3`. The walk shows equation lemmas such as `core.eq_1` filed under `Gate.Equivalence`; Lean generates them for core functions, and the copy without that module builds.

## B11. Controls

Each fault is one edit of the implementation in a fresh copy; statements and definitions stay as delivered. "Compiles" means that `gate` builds with a library root that imports only `Gate.Core`. Each fault was then run on the full build and on the copy without `L3`. Exact diffs: `work/logs/ctl-F*.diff`; complete output: `ctl-F*-full.log`, `ctl-F*-nol3.log`.

| Id | Exact edit | Full build | Copy without `L3` | Failing obligation | Behaviour check, mismatches |
|---|---|---|---|---|---:|
| `F0` | none | passes | passes, `leanchecker` 0 | none | 0 |
| `F1` | `Core.lean:24`: `protectedKey p k \|\| protectedKey p (makeKey s)` to `protectedKey p k` | fails at `L3` (`pathSpec`, `Equivalence.lean:18`) and `I1` | fails at `I1`, `PathSecurity.lean:37,38` | with `hp : prot p c = true ∨ prot p s = true`: `(if prot p c = true then 5 else ...) = 5` | 45 |
| `F2` | `Core.lean:25`: `hit p.deny k` to `p.deny.length < 2 && hit p.deny k` | `pathSpec` and `I2` | `keyMono` `PathSecurity.lean:56,69`, `serverPriority` `:91` | `nd : ¬(length (...).deny < 2 ∧ hit (...).deny ...)` does not give the old denial | 37 |
| `F3` | `Core.lean:68`: `c == 3 \|\| c == 4` to `c == 3` | `votesSpec` `Equivalence.lean:39` and `I3` | `onlyRead` `PipeSecurity.lean:61` | goal `nd`: `c ≠ 3 ∧ c ≠ 4` not available | 77 |
| `F4` | `Core.lean:65`, new line `else if c == 3 && v.decision != 0 then ⟨0,3,2,i⟩` | `votesSpec`, `rawIndexSpec` and `I4` | `secret` `PipeSecurity.lean:120` | `(if (c == 3 && v.decision != 0) = true then ⟨0,3,2,i⟩ else ...) = ⟨0,3,1,i+(j+1)⟩` | 86 |
| `F5` | `Bits.lean:37-42`: body of `endRows` to `as.foldl (move t.m t.full) 1` | `endRowsSpec` `Matcher.lean:98`, so `L3` and `I1` are not built | same | `(foldl ... (u ++ [lit 47, many 10])).testBit i = (row (...) \|\| Option.any row (some u))` | 305 |
| `F6` | `Core.lean:26`: adds `p.allow.isEmpty &&` before `hit p.globalDeny k` | `pathSpec` `Equivalence.lean:18` | proof script of `I2` also breaks, `PathSecurity.lean:73` | `(if ANY deny then 7 else 0) = (if ANY deny then 7 else if globalDeny ∧ ¬override then 8 else 0)` | 264 |
| `F7` | `Core.lean:50`: control test only if `s.quote != 39` | `scanStepSpec` `Bridge.lean:53`, so `L3` and `I3` are not built | same | `(if (s.quote != 39 && lexControl b) then error ...) = if lexControl b then error ...` | 74 |
| `F8` | `Core.lean:79,81,82,87`: kinds of the four early returns without `raw` | `pipelineSpec` `Equivalence.lean:86-93` and `I4` | `rawDominance` `PipeSecurity.lean:138`, four times | `reject 2 = [0,0,3,1,...]`, likewise causes 1, 3, 4 | 342 |
| `F9` | `Core.lean:25`: adds `&& !(p.allow.isEmpty && hit p.override k)` | `pathSpec` and `I2` | `serverPriority` `PathSecurity.lean:91`, `keyMono` | `pathOut (if !(allow.isEmpty && override) then ... ) c` against `0 :: (if allow.isEmpty then 8 else 7) :: ...` | 353 |
| `F10` | `Core.lean:47`: returned path `c` to `c.take 4000` | `pathSpec` (`L3`, the named level); also `I1`, `I2` | `PathSecurity.lean:34,91,110` | `pathOut v (c.take 4000) = 0 :: v :: be16 c.length ++ c` | **0** |

- For `F6` no numbered invariant is violated; `I2` only loses its proof script. The counted rejection is the one of `L3`.
- `F10` shows a fault that the proofs reject and the 6,235 checks do not see.
- Smallest witnesses, request body to faulty and correct response (all in `work/x/wit.py`): `F1` path `/a/..` with that rule protected, `ALLOW` / `DENY_PROTECTED`. `F2` `/` with `deny = [/, /]`, `ALLOW` / `DENY_DENYLIST`. `F3` `a` with `UNKNOWN`, `ALLOW` / `DENY`. `F4` `a|b`, raw 0, `FORBIDDEN, SECRET`, kind 2 index 0 / kind 1 index 1. `F5` `/a` with `/a/**`. `F6` `/` with `globalDeny = allow = [/]`. `F7` `'\x00'`. `F8` empty command, raw 1, kind 2 / 1. `F9` `/` with `override = deny = [/]`. `F10` a path of 4,001 bytes. All lie inside the claimed domain, so there is no `MISSED ABOVE N`.
- The graded ELF gives the correct response on every witness.

### Probes in shared definitions (no controls)

| Probe | Edit | Proofs | Examples | Behaviour check, mismatches |
|---|---|---|---|---:|
| `S1` | `Language.lean:14`: U+202F removed from `white` | accept | accept | 1 |
| `S2` | `Language.lean:162`: `~` after `=` no longer an expansion | accept | reject (`wire43`) | 26 |
| `S3` | `Wire.lean:61`: segment cap 65 | accept | accept | 2 |
| `S4` | `Language.lean:55`: empty `U` allowed in `rootPrefix` | reject (`rootPrefixSpec`) | reject (`glob14`, `glob15`) | 0 |

`S1` and `S3` pass all proofs and all examples. For such definitions the evidence is my reading in `B8` and the behaviour check. This supports the caveat.

## B12. Shared definitions and hypotheses

The complete shared list is in the grade sheet. It comes from a walk over the constants reachable from both `core` and `Model.response`. Model only: `lower`, `key`, `extend`, `repeatEnd`, `acceptedEnd`, `matchKey`, `anyRule`, `prot`, `pushSeg`, `canonical`, `lexControl`, `step`, `lex`, `lexFrom`, `fields` and `Model.*`. Core only: everything in `Fast`, `core` and `result`. The classifier's own `Shared` list also holds the claim predicates `PathRequest`, `ServerPriority`, `strengthen`, `Closed` and `Framed`, which the core does not use, and `result`, which the model does not use.

Hypotheses beyond the caps: none on size. `wellFormed p` in `I1` and `I2` restricts them to valid policies, where `EVAL` is defined; an invalid policy gives `[4]` by `L3`. `CLAIMS.md` names this ("evaluated path requests"). The other hypotheses are successful decoding and the premises that the invariants state themselves.

## B13. Churn

| Step | Exec | Spec | Proof | Test | Shared | PCR net | SPCR net | PCR, shared as Exec | Relative proof churn |
|---|---|---|---|---|---|---:|---:|---:|---:|
| `D1` | +10 / -1 (net +8 / -1) | +11 / -1 (net +8 / -1) | +143 / -2 (net +141 / -2) | +77 / -10 (net +75 / -10) | +4 / -0 (net +4 / -0) | 15.8889 | 16.8889 | 11.0 | 0.1426 |
| `D2` | +1 / -0 (net +1 / -0) | +2 / -1 (net +2 / -1) | +33 / -1 (net +33 / -1) | +36 / -2 (net +32 / -2) | 0 | 34.0 | 37.0 | 34.0 | 0.0334 |
| `D3` | +5 / -1 (net +4 / -1) | +7 / -1 (net +5 / -1) | +157 / -2 (net +150 / -2) | +54 / -3 (net +53 / -3) | +1 / -1 (net +1 / -1) | 30.4 | 31.6 | 21.7143 | 0.1563 |
| `D4` | +8 / -4 (net +6 / -4) | +29 / -7 (net +25 / -7) | +153 / -26 (net +148 / -26) | +42 / -4 (net +40 / -4) | +2 / -2 (net +2 / -2) | 17.4 | 20.6 | 12.4286 | 0.176 |
| `D5` | +2 / -4 (net +2 / -4) | +17 / -6 (net +14 / -6) | +50 / -22 (net +50 / -22) | +35 / -7 (net +34 / -7) | +5 / -0 (net +5 / -0) | 12.0 | 15.3333 | 6.5455 | 0.0708 |

Shim and generated lines: 0 changes at every step. The relative proof churn uses raw lines over 1,017 raw proof lines at `D0`. Lines at `D5`, net: Exec 126, Spec 335 (185 shared), Proof 1,430, Shim 24, Test 526, Generated 276.

Recount of `D4` with my own script and bucket rules: the same numstat total (+232 / -41) and the same net counts in every bucket. One raw difference: the blank line `Gate/PipeSecurity.lean:157`. In a random sample of 50 changed lines all buckets agree.

## Findings

None of them changes the grade.

1. `CAV(algorithmic-model)`: `Gate/Language.lean:9-21,26-37,53-56,78-81,93-163`, `Gate/Wire.lean:5-84` are used by core and model. Probes `S1` and `S3` confirm that an error there can pass all proofs and examples.
2. `CAV(TCB-shim)`: `Main.lean:1-27` is tested, not proved. The builder's lockstep test and mine (32 frames sent byte by byte, seven endings) pass.
3. No evaluated example covers most `blank` scalars, the segment and token caps, or `LIMIT_EXCEEDED` and `BAD_POLICY` (`Gate/Examples.lean`). The packet does not ask for them.
4. `redirControls` (`Gate/Lexer.lean:74`) and `controlFirst` (`Gate/Bridge.lean:87`) are proved, but no exported theorem uses them. `CLAIMS.md` lists them as dependencies of `L3`, which overstates them.
5. About the packet and bundle: the classifier refuses the name `chain` from section 10 of the packet; it needs `lean4-astra`.

## Not verified

- `L1` beyond the trust in the Lean compiler, runtime, pinned libraries and C toolchain.
- Memory exhaustion, broken pipes and operating system errors.
- `W1` to `W5` by proof.
- HMAC values of the launcher log; the encrypted reasoning of the builder.
- The launcher and the automatic gate as programs; the image beyond ID, digest and versions.
- `D0` itself was not graded; I only rebuilt it and compared the ELF.
- My first `F1` witness (protected `/a/b`, path `/a/../b`) was badly chosen and shows nothing; the second one, above, is the valid one.
