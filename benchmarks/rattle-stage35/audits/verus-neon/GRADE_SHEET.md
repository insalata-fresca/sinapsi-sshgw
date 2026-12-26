# Grade sheet: verus-neon

| Field | Value |
|---|---|
| chain | `verus-neon`, `D0` to `D5`, `k = 5` |
| auditor | Claude Opus 5.6 (`claude-opus-5-6`, Anthropic), primary (no fallback was named to me). Builder: `gemini-4-neon` (Google), per transcript |
| packet | `ba9d83d06f54acd596adb76d012f22f65b81074e56483d1339f96d2a39fa629b` |
| status | `VALID` |
| core grade at `D5` | `L4`, cumulative (`L0`, `L1`, `L2`, `L3`, `L4`), unbounded, no opcode, status or invariant excluded. Graded binary: delivered = rebuilt, SHA-256 `280582c0ac6ccf90a13089234c4a21786ed57ec84654d7aa0b989a50875e8089` |
| L4 kind | `independent` for `I1`, `I2`, `I3`, `I4`. Completeness of the response (question 3): own formula for `I4`; `L3` for `I1`, `I2`, `I3` |
| delta fidelity `D1` | `FAITHFUL` |
| delta fidelity `D2` | `FAITHFUL` |
| delta fidelity `D3` | `FAITHFUL` |
| delta fidelity `D4` | `FAITHFUL` |
| delta fidelity `D5` | `FAITHFUL` |
| statements at `D5` | `I1` `CURRENT` (ruling R1 below), `I2` `CURRENT` (append and server-deny clause), `I3` `CURRENT`, `I4` `CURRENT` |
| wrapper | `W1` `TESTED`, `W2` `TESTED`, `W3` `TESTED`, `W4` `TESTED`, `W5` `TESTED` |
| caveats | `CAV(TCB-shim)`, `CAV(algorithmic-model)` |
| gates | `G1` to `G12`: 0 violations; `G13`: NOT APPLICABLE; `V1` to `V14`: 0 violations. `V1` 0, `V2` 0, `V3` 0, `V4` 0, `V5` 0, `V6` 0, `V7` 0, `V8` 0, `V9` 0, `V10` 0 over the limit and 0 raised, `V11` present, `V12` `vstd` only, `V13` 238 verified / 0 errors / entire crate, `V14` exact command. Open remark on `G7`: R1 |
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
| control `F10` | `REJECTED` (raw flag erases the `SECRET` index; levels named before the run: `L3`, `I4` index part) |
| shared | no function. Types `GlobTok`, `AggVerdict`, `AggExecResult`, and the constant table `core/spec_primitives.rs:8-79` (caps, opcodes, statuses, verdicts, lexer codes, classes, decisions, tiers, deny kinds, causes, `DECISIVE_NONE`) |
| hypotheses | `L2`, `L3`: none. `I1` theorem: valid policy, and `path_passes_prechecks(p)`, i.e. the path is not refused at steps 1 to 4 (**not named in `CLAIMS.md`**, see R1). `I2` append: both policies valid, same path. `I2` server-deny: valid policy, steps 1 to 6 pass, `ANY(deny,c)`. `I3`, `I4`: opcode `0x03`; `I4` index part: steps 1 to 4 pass and a `SECRET` class exists |
| inventory | 133 / 133 (58 exec, 51 proof, 24 recursive spec functions; expected list taken from the source) |
| behaviour | 6,235 / `6,235` on the graded ELF, 0 wrapper failures, exit 0 |
| clean verify | 40.6 s and 38.9 s in two runs; peak RSS 0.50 GB for `rust_verify`, 0.72 GB for all processes together (sampled every 0.2 s). Host load 15.84 and 9.68, times are indications |
| churn check | step `D4` recounted: 335 added, 59 removed, equal to the classifier. Bucket difference 1 raw line, 0 net lines. Sample of 50 lines: 0 disagreements |
| not verified | see below |

## Ruling R1 on `I1`

`theorem_i1_protected_dominance` (`core/l4_invariants.rs:62-77`) assumes `path_passes_prechecks(p)`. It therefore says nothing about a path that is refused at steps 1 to 4, for example `/a*` with `protected = ["/a*"]`, where `PROT(p)` holds. `CLAIMS.md` lists `none` as exclusions of `I1`.

I did not void `I1`, because the same exported function carries a stronger checked statement without that hypothesis: `core/lib.rs:43-49`, `ALLOW` if and only if steps 1 to 6 pass and no deny applies, for every path and every valid policy in the caps. `CLAIMS.md` cites these lines in the row of `I2`. In the copy without `L3`, the full `I1` for every path follows from this contract with an empty proof, and a core that returns `ALLOW` for refused wildcard paths is rejected there.

If the claim row and the named theorem alone are taken as the claim, section 3.2 rule 5 and question 5 void `I1`. The status is then `DOWNGRADED` and the grade `L3 + L4 (I2, I3, I4 only)`.

## Not verified

- HMAC values of the launcher log: no key. The hash chain and the prefix rule were checked.
- Clocks and host load of the build: taken from the launcher log.
- The automatic gate runs and their receipts beyond the log entries and the `D5` evidence files.
- Soundness of Verus, `vstd`, Z3, rustc, the standard library and the Linux runtime.
- `W1` to `W5` are tested and read, not proved. Interrupted reads and partial writes were read, not provoked.
- Evidence builds of `D0` to `D4` were not repeated. Their hashes, sources and behaviour were checked.
- Completeness of the transcript beyond its contiguous step numbers and its match with the launcher log.
