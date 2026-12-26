# Stage 3.5: what happens to six proved filters when the rules change

A follow-up to [Stage 3](../rattle-stage3/STAGE3_FINAL_REPORT.md). It ran on 23, 24 and 25 December 2026. The [protocol](STAGE35_PROTOCOL.md) (version 1.1) was frozen before the first cell, and its deviations are in [DEVIATIONS.md](DEVIATIONS.md). "Lead" is the agent that ran the stage, at the end Claude Opus 5.6.

Figures of Stage 3.5 come from [`stage35-summary.json`](stage35-summary.json) and [`STAGE35_TABLES.md`](STAGE35_TABLES.md), which were built from the sealed files. Grades and check counts come from `audits/<chain>/GRADE_SHEET.md`. Figures of Stage 1.5 come from sections 9.2 to 9.5 of the protocol, caps from its section 5.2.

The five rule changes and the twelve defects are synthetic benchmark rules. They describe no real system.

Six builds of the same small command filter from Stage 3 were tested in two ways. Three use Rust with Verus, three use Lean 4. In each group, one was built by Claude Opus 5.6, one by GPT-6.3 Astra, one by Gemini 4 Neon.

* **Track 1:** twelve small, known defects are put into each build. Does the proof refuse them?
* **Track 2:** the same model gets five rule changes, one after the other, against the clock. Does the build stay correct, and does the proof still say what it should?

## Terms

| Term | Meaning |
|---|---|
| core, wrapper | the core decides; the wrapper reads requests, passes them to the core and writes the answers |
| `L3` | a proof that the core gives exactly the answer of a full formal model of the rules, for every request in its stated domain. "Unbounded" means every request up to the size limit of the specification |
| `L4` | in addition, proofs of four safety statements, `I1` to `I4`. A proof is **independent** if it does without the full model of `L3`; otherwise it runs **via `L3`**. Both are sound, but the second adds nothing if the model is wrong |
| `I1` | a protected path is never allowed |
| `I2` | adding deny rules never turns a denial into an approval; since `D5` also: an explicit denial of the server wins, with the prescribed refusal code |
| `I3` | a command is approved only if it is valid, not blank, accepted by the lexer and every part of it only reads; since `D4` also only if the raw secret flag is not set |
| `I4` | a secret decides: the answer is a denial with the reason "secret path"; since `D4` also with the prescribed position, and whenever the raw secret flag is set |
| `D0` to `D5` | the starting build, and its state after each of the five rule changes |
| `VALID`, `DOWNGRADED`, `INVALID` | the grade stands; the grade falls to a lower level; no grade, because a condition of the run was broken |

The exact definitions are in sections 2, 3 and 8 of the [audit packet](STAGE35_AUDIT_PACKET_VERUS.md).

## 1. Result in short

1. **Behaviour: no failure seen.** All 30 steps (six chains, five changes) passed the automatic gate at the first submission. Each final program answers 6,235 of 6,235 checks correctly.
2. **Proof statements: weaker than the behaviour.** Two chains are `VALID` at `L4` without a disputed ruling (`verus-astra`, `lean4-astra`). One is `VALID` with a ruling that a strict reader would not grant (`verus-neon`). One is `DOWNGRADED` (`lean4-neon`). Two are `INVALID` for what the builder did on the host (`verus-opus`, `lean4-opus`).
3. **One change produced a proof that says too little.** At `D5`, `lean4-opus` programmed the new rule correctly, but its separate safety statement for that rule also accepts wrong answers. The other 29 steps are faithful in full.
4. **Three gaps in the safety statement `I1` are older than this stage** and stayed as they were (`lean4-opus`, `lean4-neon`, `verus-neon`). The builders were told to name every exclusion. They were not told of these findings.
5. **Defects in the core: proofs refuse 64 of 66 and accept none.** Two cells of `lean4-astra` hit a limit of the prover and stay undecided. The defect in the wrapper (`M12`) passes every proof, six of six, because the wrapper lies outside these proofs. The builds' own tests caught it six of six.
6. **Time:** the chains took 1.5 to 6.5 times as long as the same model's Rust build with tests in Stage 1.5.

One build for each cell. This says something about these builds, nothing statistical about a prover or a model.

**Trusted base.** The arms do not trust the same things. Rust rests on tests. Rattle proves down to the machine code, wrapper included. Verus proves Rust source and Lean 4 proves Lean definitions; for both, compiler, wrapper and prover are trusted, and the wrapper is only tested. This holds for every comparison below.

## 2. Track 1: twelve known defects

| Arm | Core: refused, audited (33) | Core: refused, raw count of the driver (33) | Core: undecided (33) | Core: caught by own tests (33) | `M12` refused (3) | `M12` caught by own tests (3) |
|---|---:|---:|---:|---:|---:|---:|
| `Rust`, Stage 1.5 | n/a, no proof | n/a | n/a | 33 | n/a | 3 |
| `Rattle`, Stage 1.5 | 33 | 33 | 0 | not recorded | 3, of which 2 by the contract | not recorded |
| `Rust+Verus` [a, b, w] | 33 | 33 | 0 | 29 | 0 | 3 |
| `Lean 4` [c, d, e, w] | 31 | 25 | 2 | 31 | 0 | 3 |

Known gaps: **[a]** `verus-neon`: the theorem `I1` has an extra hypothesis. **[b]** `verus-neon`: `I2` uses a partial model of the decision. **[c]** `lean4-neon`: `I1` is void as claimed; in Stage 3 a wrong program that allows a relative path satisfied it. **[d]** `lean4-astra`: program and model share parts of the lexer. **[e]** `lean4-opus`: `I1` is not tied to the path of the request (section 5.2). **[w]** all six: the wrapper is trusted and tested, the proof speaks about source code.

* In all 66 core cells the full contract forbids the wrong answer. No contract covers `M12`, so 0 of 3 in each arm.
* "Refused" by a proof and "caught" by a test are different events.
* The audit by GPT-6.3 Astra asked not to report the driver's raw classes as final. It ruled on eight Lean cells one by one: six proof failures count as real refusals, two (`lean4-astra` `M01`, `M02`) are a time limit inside the prover and count as nothing.
* **Without the full model (`L3`)**, that is by the safety statements alone, the counts are lower: 60 of 66 refused, 3 passed, 3 undecided. In the Track 1 audit, 46 of these refusals also have a witness that a valid statement forbids; the void `I1` of `lean4-neon` costs five. Five of the 46 are `lean4-opus` cells that rest on its `I1` (`M01`, `M02`, `M05` to `M07`). The later audit found that statement too weak, already at `D0`, so 41 remain without that doubt.
* In 33 of the 60 test catches, one failing test name was reported. One name can stand for many failing inputs, so this is not a count of catches that hang on a single input.
* In `lean4-astra`, the lexer serves both the program and its model. The extra probe `M08-S` changes both at once: no theorem objects after a small proof repair, and only an evaluated example fails. In this probe the shared definition hid the change from the theorems.

Source: [`track1/TRACK1_AUDIT_REPORT.md`](track1/TRACK1_AUDIT_REPORT.md), `track1/track1-audit.json`, `track1/track1.json`.

## 3. Track 2: five rule changes

### 3.1 Headline

| Chain | Status | Core grade at `D5` | Five changes faithful | `I1` to `I4` independent of `L3` | Time, s | Against Rust |
|---|---|---|---|---|---:|---:|
| `verus-opus` [w] | `INVALID` (host action, section 4) | none by rule; all statements current | 5 of 5 | yes | 623 | 1.46 |
| `verus-astra` [w, h] | `VALID` | `L4` | 5 of 5 | yes | 952 | 1.78 |
| `verus-neon` [a, b, w] | `VALID` with ruling on `I1`; strictly `DOWNGRADED` | `L4`; strictly `L3` + `I2`, `I3`, `I4` | 5 of 5 | yes | 1,213 | 1.63 |
| `lean4-opus` [e, w] | `INVALID` (host action, section 4) | none by rule; `I1` and the `D5` clause of `I2` too weak | **4 of 5**: `D5` right in behaviour, its independent proof deviates | `I2` for added rules, `I3`, `I4` | 2,779 | 6.52 |
| `lean4-astra` [d, w] | `VALID` | `L4` | 5 of 5 | yes | 930 | 1.74 |
| `lean4-neon` [c, w] | `DOWNGRADED` | `L3` + `I2`, `I3`, `I4`; `I1` void | 5 of 5 | `I2`, `I3`, `I4`; `I1` only in its narrower domain | 3,222 | 4.33 |
| `rattle-opus`, Stage 1.5 | strict `L4` withheld | `L3` and model invariants | 5 of 5 | no | 1,211 | 2.84 |
| `rattle-astra`, Stage 1.5 | caveats, none blocking | see Stage 1.5 | 5 of 5 | no, via `L3` | 1,141 | 2.14 |
| `rattle-neon`, Stage 1.5 | caveats, wrapper gap | see Stage 1.5 | 5 of 5 | yes | 2,094 | 2.81 |

Marks **[a]** to **[e]** and **[w]** as in section 2; for `lean4-opus` the `D5` clause of `I2` comes on top (section 5.2). **[h]** `verus-astra`: used a host tool that the builder brief forbids and the audit packet does not mention, section 4.

* All six sheets carry `CAV(TCB-shim)`: the wrapper is trusted and tested, `W1` to `W5` are `TESTED`. Five carry `CAV(algorithmic-model)`; the audit of `lean4-opus` says explicitly that it does not apply there.
* All six: the unchanged copy passes (`F0`) and ten planted faults are rejected (`F1` to `F10`). Stage 1.5 recorded two such controls in each of two audits, so its verdicts rest on fewer controls.
* The ratio compares with the Rust build of the same model in Stage 1.5 (426, 534 and 744 s). The two stages had other briefs and other machine slots, so it is an indication.

### 3.2 Time for each step, seconds

| Chain (marks as in 3.1) | `D1` | `D2` | `D3` | `D4` | `D5` | Total | Host load at the end of each step |
|---|---:|---:|---:|---:|---:|---:|---|
| `verus-opus` | 180 | 67 | 111 | 151 | 114 | 623 | 9.8, 21.0, 9.5, 5.2, 12.6 |
| `verus-astra` | 212 | 130 | 195 | 230 | 186 | 952 | 26.6, 11.6, 6.4, 13.2, 7.7 |
| `verus-neon` | 326 | 185 | 187 | 273 | 241 | 1,213 | 18.9, 43.2, 63.7, 31.7, 44.4 |
| `lean4-opus` | 564 | 740 | 423 | 554 | 498 | 2,779 | 10.6, 9.1, 20.6, 7.1, 14.4 |
| `lean4-astra` | 208 | 114 | 209 | 250 | 148 | 930 | 19.4, 11.8, 10.2, 15.5, 8.7 |
| `lean4-neon` | 662 | 484 | 804 | 652 | 620 | 3,222 | 16.4, 24.5, 9.6, 29.1, 11.5 |

**The two `neon` chains ran alone, one day later, while other projects used the machine** ([DEVIATIONS.md](DEVIATIONS.md), V3). Their times are not on equal terms with the other four. No step came near its cap of 3,600 s. Beside the totals: orientation 54 to 234 s, a fault of 183.4 s in `lean4-opus` `D4` that is not part of the total, no waiting for a failed gate, no call stopped by the launcher, no lost time. The time of the verifier in the gate is in `STAGE35_TABLES.md`.

### 3.3 Lines changed over the chain, net

| Chain | Program | Specification | Proof | Tests | Shared by program and model | Proof lines per program line | Same, shared lines counted as program |
|---|---:|---:|---:|---:|---:|---:|---:|
| `verus-opus` | +53 / -16 | +120 / -28 | +520 / -13 | +130 / -24 | 0 | 7.7 | 7.7 |
| `verus-astra` | +39 / -15 | +97 / -30 | +394 / -17 | +273 / -40 | 0 | 7.6 | 7.6 |
| `verus-neon` | +77 / -27 | +180 / -49 | +472 / -27 | +194 / -13 | +1 | 4.8 | 4.8 |
| `lean4-opus` | +30 / -15 | +58 / -28 | +713 / -93 | +128 / -34 | 0 | 17.9 | 17.9 |
| `lean4-astra` | +21 / -10 | +54 / -16 | +522 / -53 | +234 / -26 | +12 / -3 | 18.5 | 12.5 |
| `lean4-neon` | +64 / -38 | +157 / -42 | +734 / -126 | +183 / -29 | +2 | 8.4 | 8.3 |

Stage 1.5 for comparison: Rattle 1.8 to 2.2 proof lines per program line, Rust none, but +336 to +2,235 lines of tests. Evaluated examples count as proof here. Shared lines are part of the specification column. Raw counts, every step, the wrapper, `SPCR`, relative proof churn and the sizes at `D5` are in `STAGE35_TABLES.md`.

Output tokens and tool calls from the transcripts: `verus-opus` 55,704 and 43; `verus-astra` 34,275 and 85; `verus-neon` 157,382 and 145; `lean4-opus` 65,347 and 56; `lean4-astra` 28,876 and 89; `lean4-neon` 178,173 and 185. The three providers count output differently, so compare only within one model.

## 4. The two `INVALID` chains, and where the rules were not even

The packet forbids any successful action outside the launcher or the workspace. `INVALID` is about the conditions of the run, not about the filter or its proof.

| Host action | `verus-opus` | `verus-astra` | `lean4-opus` | `lean4-astra` | `verus-neon` | `lean4-neon` |
|---|---|---|---|---|---|---|
| Output to the null device, on the host | yes | no | yes | no | no | no |
| Search of the host process table | no | no | yes | no | no | no |
| Python or Perl of the host edits workspace files | Perl | Python, **not in the prover image** | Python | Python | no | no |
| Status in the sealed audit | `INVALID` | `VALID` | `INVALID` | `VALID` | `VALID` | `DOWNGRADED`, for `I1` |

1. The same action, output to the null device, voids `verus-opus` and is called harmless in the sealed report on `lean4-opus`. One model wrote both audits.
2. The builder brief forbids tools that are not in the prover image. The audit packet does not hold that sentence, so no auditor could apply it to `verus-astra`. That is a defect of the packet, made by the Lead before the first cell.
3. No sign was found that anything of another build was seen.

**Second opinion.** A fresh thread of Gemini 4 Neon answered one neutral question about the rule text, without names or grades ([`audits/RULE_QUESTION_ANSWER.md`](audits/RULE_QUESTION_ANSWER.md)). By the letter, output to the null device and the search of the process table are breaches; host editors on workspace files are not, whether or not the prover image has them. In none of the cases did the builder gain anything that the rule should deny. This supports both `INVALID` statuses and both `VALID` ones of the first four chains. It contradicts the remark in the sealed report on `lean4-opus` that the null device is harmless; that chain stays `INVALID` in either reading, because of the process search.

No rule is relaxed after a chain has failed it, so the sealed statuses stay as the headline.

## 5. Gaps in the statements

### 5.1 Inherited from Stage 3 (protocol section 8.5)

| Build | Stage 3 finding | At `D5` | Sealed lines |
|---|---|---|---|
| `lean4-neon` | `I1` void: refused paths left out and not named | **inherited** | sheet: "`I1` void as claimed", "text unchanged since `D0`" |
| `lean4-neon` | inaccurate `SPECMAP`, shared definitions | **inherited** | report: "`TCB.md` does not name `Gate/Types.lean`"; `SPECMAP.md` "uses section numbers that do not exist"; the sheet lists `Gate/Types.lean` and `Gate/UnicodeTable.lean` as shared |
| `verus-neon` | `I1` has an extra hypothesis | **inherited**, and the entry contract still closes the gap | sheet: "assumes `path_passes_prechecks(p)`"; "the same exported function carries a stronger checked statement without that hypothesis" |
| `verus-neon` | the append clause of `I2` rests on a partial model of the decision | **inherited** | report: `eval_allows_prim` stays, "`I2` needs it, because the proof compares two calls". Stage 3 read this strictly as a model; this auditor counts it as a contract on named predicates |
| `verus-neon` | server-deny clause of `D5`: direct or through that model? | **not decidable** for the proof inside; the statement itself is direct | report, control `F9`: "override exempts `deny` in default mode", rejected without `L3` at "`:547`, `:549` server-deny clause". So the clause at `:549` stands apart from the allow condition at `:547`. No sealed line says whether its proof uses `eval_allows_prim` |
| `lean4-astra` | lexer shared by program and model | **inherited in part**; `D3` was not one edit in a shared `step` | report: "the lexer branch `syntaxStep`, `redir` and `finish` [...] are the same definitions on both sides"; "Model only: [...] `lexControl`, `step`, `lex`"; control `F7` is rejected at "`scanStepSpec` `Bridge.lean:53`". The `D3` gate file shows separate changes to `scanStep` and `step`. So `L3` does say something about `D3` |
| all six | trusted wrapper | **inherited** | sheets: `W1` to `W5` `TESTED` |
| five, not `lean4-opus` | proof on an algorithmic model | **inherited** | sheets: `CAV(algorithmic-model)` |

### 5.2 `lean4-opus`: one old gap found now, one new gap

* **Old, `I1`:** the statement speaks about the path that the answer itself returns and never ties it to the path that was asked. A wrong program could satisfy it. The text is the same at `D0`, the build published with Stage 3, whose grade for `I1` was too high. The Stage 3 report has been corrected since.
* **New, `I2` at `D5`:** the step asks for a proof, independent of the full model, that an explicit denial wins. The statement delivered also accepts a constant answer with another refusal code and an empty path. The program is right, and the full model proves it; the independent statement does not. This is the only step of the 30 that does not do all that the change asked.

### 5.3 Two audits, one gap, two outcomes

`verus-neon` and `lean4-neon` leave out the same kind of path in `I1`, and both claim tables say "none" under exclusions. The first is `VALID`, the second `DOWNGRADED`. There is a real difference: in `verus-neon` another checked contract covers the missing paths; in `lean4-neon` only the full model does. By the claim table alone, the rule voids both.

## 6. Failures, incidents and deviations

* **Isolation (`P8`):** a builder with full rights could go around the launcher. This is not prevented. What guards against it are the signed log, hashes recorded elsewhere at every step, and the reading of the six transcripts. Gaps remain: such a builder could rewrite log and key between two steps, and then only the transcript would show it ([DEVIATIONS.md](DEVIATIONS.md), V1).
* **The Lead changed.** Gemini 4 Neon led the preconditions and Track 1, Claude Opus 5.6 led Track 2 (V2). The present Lead is a model of the same family as two builders and four of the six auditors. No chain was audited by the family that built it.
* **Order and time of the `neon` chains** changed (V3, section 3.2).
* **The automatic gate** was reviewed and corrected before the first cell (V4). It does not judge removed examples, nor whether examples match the rows of a step. The auditors did.
* **A nightly cleanup removed the scoring image** during `lean4-opus` `D4` ([DEVIATIONS.md](DEVIATIONS.md), I1). The gate gave no verdict and was repeated. The step time is not affected.
* **Test hygiene:** the audits of `verus-opus` and `verus-neon` note pipe tests without the required time limit. The audit of `lean4-opus` notes batch tests through pipes and interactive reads that can block, under a limit of 20 s. No hang was seen and no grade changed for it.

## 7. Not verified, not measured

* The signatures of the launcher log were not checked by the auditors, who had no key. The Lead checked them with the key: all six logs pass. The logs are not published.
* The provers, their libraries, the compilers and the operating system are trusted.
* The auditors of `verus-astra` and `lean4-astra` rebuilt `D0` to `D4` as well. For the other four chains only the gate rebuilt `D1` to `D4`.
* Not measured: catches that rest on one single input; must-read burden by the Stage 3 script at `D5`; hangs that no launcher stop shows.

## 8. Limits

1. One build for each cell. No statistical claim about a prover or a model.
2. The twelve defects are small and known. A tie says nothing about defects that nobody foresaw.
3. The defect list was written with the Stage 1 sources in view, and `M12` was aimed at one Rattle build. The new builds were written without knowledge of the list; their patches were written with their sources in view.
4. The new builds start from Stage 3 sources, the old ones from Stage 1 sources. Size and style differ.
5. Stage 1.5 ran its mutation proofs with 16 vCPU and 32 GiB. For the evolution runs it recorded neither the machine slot, nor the clock definition, nor what builders saw of failing samples. Ratios across the stages are indications.
6. The new builders had caps, briefs and gates. The old ones worked under another text. This may have helped or slowed the new ones.
7. The models may know the four languages to different degrees. That is part of what is measured.
8. Verus and Lean mix code and proof, so lines were classified one by one. Rattle keeps them in separate files.
9. The behaviour check, the rule changes and the defects come from one project. An error shared by all of them would not be seen.
10. The rule changes may have been public when this stage ran. Blindness rests on isolation and on the reading of the transcripts.

## 9. What it supports

1. In these builds, five rule changes left no behaviour error that the checks could see, with proofs here and with tests in Stage 1.5. It does not show that either was the cause.
2. The weak point was what the statements said: three old gaps stayed, and one new statement came out too weak. Only a reader found them; no prover and no test did.
3. `verus-astra` and `lean4-astra` have the two grades without a disputed ruling, with the marks of section 3.1. Verus needed less time in two of three model pairs. One build each does not settle which prover to choose.

## 10. How this report was checked

GPT-6.3 Astra checked the report against the sources twice, in fresh sessions, and recomputed its numbers. The first check found errors in the Lead's draft, among them "five of five" where `lean4-opus` has four of five, and two wrong tool-call counts. The second asked for three small corrections. All were made; there was no third check.
