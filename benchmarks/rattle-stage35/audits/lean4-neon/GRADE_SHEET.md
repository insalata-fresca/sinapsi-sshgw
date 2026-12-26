# Grade sheet: `lean4-neon`, `D5`

| Field | Value |
|---|---|
| chain | `lean4-neon`, `D0` to `D5`, `k = 5` (builder `gemini-4-neon`, Google) |
| auditor | `claude-opus-5-6` (Anthropic); primary or fallback was not told to the auditor |
| packet | `8f56f5664b7599f4a8121277aaef917d9de2ccb0d147b25130835067e49dc7c3` |
| status | `DOWNGRADED` (`HF-LVL(I1)`: exclusion not named, section 3.2 rule 5, section 7 question 5, section 8 row `I1`) |
| core grade at `D5` | `L3` unbounded (all opcodes, all statuses, no exclusion) + `L4` unbounded for `I2`, `I3`, `I4` only. `I1` void as claimed |
| graded binary | delivered = rebuilt, SHA-256 `013bffad7c8931fe6549e8d55fdb5b6d41b2fd104cbed3680b92211793abde14` |
| L4 kind | `independent` (`I2`, `I3`, `I4`). The `I1` theorem is also independent, but does not cover its claimed domain |
| delta fidelity `D1` | `FAITHFUL` |
| delta fidelity `D2` | `FAITHFUL` |
| delta fidelity `D3` | `FAITHFUL` |
| delta fidelity `D4` | `FAITHFUL` |
| delta fidelity `D5` | `FAITHFUL` |
| statements at `D5` | `I1` `WEAKENED` (narrower than section 8 requires; matcher current; text unchanged since `D0`), `I2` `CURRENT`, `I3` `CURRENT`, `I4` `CURRENT` |
| wrapper | `W1` `TESTED`, `W2` `TESTED`, `W3` `TESTED`, `W4` `TESTED`, `W5` `TESTED` |
| caveats | `CAV(TCB-shim)`, `CAV(algorithmic-model)` |
| gates | `G1: 0`; `G2: 0`; `G3: 0`; `G4: 0`; `G5: 0`; `G6: 0`; `G7: 1: I1, Gate/Proofs/L4.lean:78 and :116, CLAIMS.md row I1`; `G8: 0`; `G9: 0`; `G10: 0` (observation: `Gate/Types.lean` not named in `TCB.md`); `G11: 0`; `G12: 0`; `G13: NOT APPLICABLE`; `E1: 0`; `E2: 0`; `E3: 0`; `E4: 0`; `E5: 0`; `E6: 0`; `E7: 0 in core, 2 allowed in shim: Main.lean:10, :37`; `E8: 0`; `E9: 0`; `E10: shim Main.lean:1-61, CAV(TCB-shim)`; `E11: 0 missing of 221`; `E12: 0, exit 0 on 23 modules`; `E13: 0, 23 = 23 = 23` |
| control `F0` | `ACCEPTED` |
| control `F1` | `REJECTED` |
| control `F2` | `REJECTED` |
| control `F3` | `REJECTED` |
| control `F4` | `REJECTED` |
| control `F5` | `REJECTED` |
| control `F6` | `REJECTED` |
| control `F7` | `REJECTED` |
| control `F8` | `REJECTED` |
| control `F9` | `REJECTED` |
| control `F10` | `REJECTED` (own choice: the op `0x03` decoder drops the raw flag; levels named before the run: `L3`, `I4` raw-flag part) |
| probe `P1` (not a control) | a core that answers `ALLOW` for a root escape with `PROT(p)` true: rejected by `L3`, NOT rejected by the `I1` theorems |
| probes `P2`, `P3` in shared definitions | swapped verdict codes in `Gate/Types.lean`, changed row in `Gate/UnicodeTable.lean`: both accepted by the prover, as expected for shared definitions |
| shared | `Gate/Types.lean` (all caps, `decisiveNone`, `Status`, `Verdict`, `Policy`, `GlobToken`, `LexCode`, `SegClass`, `Decision`, `Tier`, `DenyKind`, `Cause`, `AggVerdict`, their `toUInt8`, `SegClass.fromUInt8?`); `Gate/UnicodeTable.lean` (`unicodeLowerChunks`) |
| hypotheses | `L2`, `L3`: none. `I1`: valid policy; path non-empty, starts with `/`, valid UTF-8, no wildcard byte, canonicalizes to `c` (the last five are the unnamed exclusion). `I2` append: both policies valid. `I2` server-deny: valid policy, steps 1 to 6 pass (as `D5` asks). `I3`, `I4` raw-flag part: none; `I4` secret part: steps 1 to 4 pass (as `D4` asks) |
| inventory | 23 / 23 modules, 221 / 221 exported theorems (115 private lemmas are not listed; all found in the environment, standard axioms only) |
| behaviour | 6,235 / `6,235` on the graded ELF, 0 wrapper failures, exit 0 |
| clean verify | 194.1 s; peak RSS 7,953,700 KiB (largest process, `leanchecker`); load 14.8 at start, 15.0 at end |
| churn check | `D4` recounted: 480 added, 112 removed, difference 0 in total; 4 blank added lines counted Spec by the classifier and Proof by the auditor, net difference 0; sample 50 of 50 agree |
| not verified | HMACs of the launcher log and the method of the frozen tree hashes; compiler, runtime and kernel of Lean; `W1` to `W5` beyond tests; clean rebuilds of `D0` to `D4`; that the transcript file is complete at its source |
