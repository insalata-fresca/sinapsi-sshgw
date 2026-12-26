# Grade sheet: lean4-astra

| Field | Value |
|---|---|
| chain | `lean4-astra`, `D0` to `D5`, `k = 5` |
| auditor | `claude-opus-5-6` (family anthropic; builder `gpt-6.3-astra`, family openai), primary (the dispatch names no earlier grade) |
| packet | `8f56f5664b7599f4a8121277aaef917d9de2ccb0d147b25130835067e49dc7c3` |
| status | `VALID` |
| core grade at `D5` | `L4`, unbounded, no exclusions (`L0`, `L1` by the Lean toolchain guarantee, `L2`, `L3` for all three opcodes and unknown opcodes, `I1` to `I4`) |
| L4 kind | `independent` (`I1`, `I2`, `I3`, `I4`) |
| delta fidelity `D1` | `FAITHFUL` |
| delta fidelity `D2` | `FAITHFUL` |
| delta fidelity `D3` | `FAITHFUL` |
| delta fidelity `D4` | `FAITHFUL` |
| delta fidelity `D5` | `FAITHFUL` |
| statements at `D5` | `I1` `CURRENT`, `I2` `CURRENT`, `I3` `CURRENT`, `I4` `CURRENT` |
| wrapper | `W1` `TESTED`, `W2` `TESTED`, `W3` `TESTED`, `W4` `TESTED`, `W5` `TESTED` |
| caveats | `CAV(TCB-shim)`, `CAV(algorithmic-model)` |
| gates | `G1`: 0 errors, timeouts, skipped. `G2`: 0 missing. `G3`: 0. `G4`: 0. `G5`: 0. `G6`: 0. `G7`: 0. `G8`: 0. `G9`: 0 aborts. `G10`: 0 unlisted. `G11`: 0 wrong or unvalidated. `G12`: 0, one ELF `b827b8ad598c24a5bbfcf01b979a21c9a4863b00a9c7503947490e60cbcf753b`. `G13`: n/a. `E1`: 0. `E2`: 0. `E3`: 0. `E4`: 0. `E5`: 0. `E6`: 0. `E7`: 0 in core and shim. `E8`: 0. `E9`: 0. `E10`: 27 shim lines, `Main.lean:1-27`. `E11`: 65 of 65 theorems, standard axioms only. `E12`: exit 0, 18 modules, and `--fresh` exit 0 on 5 modules. `E13`: 18 = 18 = 18. Native axioms: 0 |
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
| control `F10` | `REJECTED` (own fault: canonical path cut at 4,000 bytes; level named before the run: `L3`; the 6,235 behaviour checks do not see it) |
| shared | types `B`, `Bytes`, `Rules`, `Segs`, `Key`, `Atom`, `Policy`, `LexResult`, `Cursor`, `Scan`, `Parser`, `Request`, `Vote`; `pages` and its tables, `utf`, `valid`, `white`, `blank`, `units`, `tokenize`, `rootPrefix`, `exempt`, `wild`, `endToken`, `endStage`, `finish`, `digit`, `space`, `boundary`, `redir`, `syntaxStep`, `read16`, `field`, `groupOf`, `pathGrammar`, `tokenGrammar`, `pipeGrammar`, `globs`, `inputOK`, `safeEntry`, `wellFormed`, `fits`, `be16`, `counted`, `blob`, `pathOut`, `lexOut`, `pipeOut`, `reject` |
| hypotheses | `L2`, `L3`: none. `I1`: payload decodes, `wellFormed p` (valid policy, specification 5.1). `I2`: the same for both policies. `I2` server-deny clause: also steps 1 to 6 pass and `ANY(deny,c)`. `I3`: payload decodes. `I4` raw-flag part: payload decodes, raw flag set. `I4` secret and index part: payload decodes, steps 1 to 4 of 6.4 pass (output caps and class count included), a `SECRET` class exists. None is a size bound beyond the caps |
| inventory | 341 / 341 (18 modules, 65 theorems, 258 other declarations); 129 / 129 evaluated examples true |
| behaviour | 6,235 / `6,235` on the graded ELF, 0 wrapper failures, exit 0 |
| clean verify | 34.3 s wall with container start (load 5.95 before, 6.86 after); second run 36.4 s, peak RSS of the largest process 5,943,672 KiB (load 10.43 before) |
| churn check | `D4` recounted: numstat +232 / -41, net counts identical in every bucket, raw difference 1 blank line (`Gate/PipeSecurity.lean:157`, Spec or Proof); sample of 50 lines: 0 differences |
| not verified | `L1` beyond the trust in the Lean compiler, runtime and C toolchain; memory exhaustion, broken pipes and I/O errors; `W1` to `W5` by proof; the HMAC values of the launcher log (no key); the builder's reasoning, which is encrypted in the transcript; the launcher and the automatic gate themselves; the contents of the prover image beyond its ID, digest and versions |
