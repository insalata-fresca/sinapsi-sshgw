# Stage 1.5 final report: equivalent mutation testing and policy evolution

* **Date:** 22 December 2026 (UTC)
* **Baseline:** the six [Stage 1](../rattle-stage1/STAGE1_FINAL_REPORT.md) builds of the [frozen specification v1.2](../../docs/rattle-stage1-spec.md), by `claude-opus-5-6`, `gpt-6.3-astra` and `gemini-4-neon`, each at `high` effort. `grok-4.7` was left out because of its quota.
* **Scope:** the two conditional follow-ups named in section 9.4 of the specification, run offline.
* **Status of the builds:** benchmark artefacts. The gateway does not run them. D1 to D5 are five synthetic hidden benchmark rule changes, not changes to the gateway.

## Summary

1. **Mutation testing, 12 mutants in 6 builds (72 cells).**
   * **11 neutral mutants, M01 to M11: a tie.** Rust tests caught 33 of 33. The archived Rattle proofs refused 33 of 33, and the Rattle contracts forbid 33 of 33. No mutant escaped the Rust tests while a Rattle contract caught it.
   * **One targeted wrapper probe, M12: the reverse case.** M12 makes a clean end of input exit 2. It was chosen knowing that it probes one build, so it is not a neutral sample. Rust tests caught 3 of 3. The archived proofs refused 3 of 3, but only 2 of 3 contracts forbid the bug. In `rattle-neon`, replacing one proof line and adding one import was enough for the mutated program to pass full verification, with every specification file and the contract of `main` unchanged.
   * **Lesson:** a refused proof script does not show that the contract is strong. Whether the contract forbids the defect must be checked separately.
2. **Policy evolution, 5 cumulative rule changes in 6 builds (30 cells).**
   * **Correctness:** 0 mismatches in 186,588 oracle checks, 31,098 per build.
   * **Cost:** over the five changes, Rattle took 2.14 to 2.84 times as long as Rust, depending on the model. Single changes ranged from 1.24 to 3.94 times.
   * **Proofs:** all three D5 Rattle binaries were rebuilt bit for bit by blind auditors, with 0 user axioms, 0 FFI and 0 holes. Each audit still recorded limits on what the proofs establish.

## Follow-up A: equivalent mutation testing

`claude-opus-5-6` designed the mutants and `claude-sonnet-5-6` ran them. `gpt-6.3-astra` reviewed both steps blind. The mutants are in [`mutations/CATALOG.md`](mutations/CATALOG.md) and the full results in [`scores/MUTATION_REPORT.md`](scores/MUTATION_REPORT.md).

| Build | Neutral M01 to M11 (11) | With targeted M12 (12) | Notes |
|---|---|---|---|
| `rust-opus` | 11 caught | 12 caught | One failing test only: M02 |
| `rust-astra` | 11 caught | 12 caught | One failing test only: M10 |
| `rust-neon` | 11 caught | 12 caught | One failing test only: M02, M03, M04, M09, M10 |
| `rattle-opus` | 11 refused, 11 forbidden | 12 refused, 12 forbidden | Tight W1 to W5 wrapper contract |
| `rattle-astra` | 11 refused, 11 forbidden | 12 refused, 12 forbidden | Tight W1 to W5 wrapper contract |
| `rattle-neon` | 11 refused, 11 forbidden | 12 refused, **11 forbidden** | `FailedNoResponse = ReadingState` permits M12 |

"Refused" means that the unmodified archived proof no longer verifies the mutated source. "Forbidden" means that the formal contract rules the mutated behaviour out.

## Follow-up B: policy evolution

`gpt-6.3-astra` designed the rule changes and the oracle, and `claude-opus-5-6` reviewed them blind. The review moved `LEX_CONTROL_CHAR` from code `0x03` to `0x0C`, because `0x03` collided with `AMPERSAND`. Each builder received the changes strictly one at a time:

1. **[D1](evolution/deltas/D1.md):** `P/**` also matches `P` itself, for a nonempty token prefix `P`. The rule is not recursive.
2. **[D2](evolution/deltas/D2.md):** in allowlist mode, a `globalDeny` match without an override decides before `allow`.
3. **[D3](evolution/deltas/D3.md):** the lexer rejects control bytes `00..08`, `0B..0C`, `0E..1F` and `7F` in every quote state, with code `0x0C` and the byte as detail.
4. **[D4](evolution/deltas/D4.md):** `rawSecretHit` turns every `OK` verdict into `DENY` with `SECRET_PATH`, keeping `cause` and `lexCode`. This strengthens I3 and I4.
5. **[D5](evolution/deltas/D5.md):** the server `deny` list decides before `globalAllowOverride` and `globalDeny` in both modes. This strengthens I2.

All 30 cells are in [`scores/evo-ledger.jsonl`](scores/evo-ledger.jsonl). For each change, the oracle runs 1,192 to 1,224 fixed frames, 5,000 seeded fuzz frames and 11 wrapper checks.

### Build time, D1 to D5 together

| Model | Rust | Rattle | Rattle / Rust | Stage 1 ratio | Oracle mismatches, both builds |
|---|---:|---:|---:|---:|---:|
| Opus 5.6 | 426s (7m 06s) | 1,211s (20m 11s) | **2.84x** | 2.34x | 0 of 62,196 |
| Astra 6.3 | 534s (8m 54s) | 1,141s (19m 01s) | **2.14x** | 4.67x | 0 of 62,196 |
| Gemini 4 Neon | 744s (12m 24s) | 2,094s (34m 54s) | **2.81x** | 6.74x | 0 of 62,196 |

### Build time per rule change, in seconds

Ratios in brackets are against the same model's Rust build.

| Build | D1 | D2 | D3 | D4 | D5 | Total |
|---|---:|---:|---:|---:|---:|---:|
| `rust-opus` | 96 | 65 | 89 | 75 | 101 | 426 |
| `rust-astra` | 120 | 82 | 120 | 119 | 93 | 534 |
| `rust-neon` | 202 | 94 | 154 | 155 | 139 | 744 |
| `rattle-opus` | 336 (3.50x) | 252 (3.88x) | 124 (1.39x) | 290 (3.87x) | 209 (2.07x) | 1,211 (2.84x) |
| `rattle-astra` | 406 (3.38x) | 203 (2.48x) | 211 (1.76x) | 147 (1.24x) | 174 (1.87x) | 1,141 (2.14x) |
| `rattle-neon` | 590 (2.92x) | 212 (2.26x) | 224 (1.45x) | 611 (3.94x) | 457 (3.29x) | 2,094 (2.81x) |

### Lines added and removed, D1 to D5 together

| Build | Code (`.rs`, `.rt`) | Specs (`.antt`) | Proofs and lemmas (`.antt`) | Tests and scripts | Lines after D5 (Rattle) |
|---|---:|---:|---:|---:|---:|
| `rust-opus` | +79 / -28 | 0 | 0 | +605 / -92 | n/a |
| `rust-astra` | +41 / -19 | 0 | 0 | +336 / -36 | n/a |
| `rust-neon` | +78 / -26 | 0 | 0 | +2,235 / -92 | n/a |
| `rattle-opus` | +109 / -29 | +110 / -30 | +246 / -54 | 0 | 4,995 (1,681 `.rt`, 986 spec, 2,328 proof) |
| `rattle-astra` | +47 / -12 | +39 / -11 | +114 / -13 | +131 / -9 | 2,125 (989 `.rt`, 558 spec, 578 proof) |
| `rattle-neon` | +228 / -63 | +160 / -88 | +430 / -91 | 0 | 7,340 (2,210 `.rt`, 1,020 spec, 4,110 proof and lemma) |

### Blind audits of the D5 proofs

Each auditor came from a different model family than the builder.

| Build | Auditor | Rebuild and trust base | D1 to D5 fidelity | L4 independence | Wrapper W1 to W5 | Result |
|---|---|---|---|---|---|---|
| `evo-rattle-opus` | `gpt-6.3-astra` | Bit-identical, 0 axioms, 0 FFI, 0 holes | All 5 pass, declarative D1 glob | Model theorems, transferred to the binary through L3 | Pass, unchanged from Stage 1 | Strict L4 `FAIL`, credited as L3 with model invariants |
| `evo-rattle-astra` | `claude-opus-5-6` | Bit-identical, 0 axioms, 0 FFI, 0 holes; 2 of 2 negative controls rejected | All 5 faithful, D1 glob still algorithmic | Proved on the L3 specifications, transferred through L3 | Pass, unchanged from Stage 1 | `CAVEATS`, none blocking |
| `evo-rattle-neon` | `claude-opus-5-6` | Bit-identical, 0 axioms, 0 FFI, 0 holes; 2 of 2 mutation controls rejected | All 5 faithful, declarative D1 glob | Independent: the L4 proofs survived deleting all L3 clauses and proofs | W2 and W4 gap inherited from Stage 1 | `CAVEATS`, W2 and W4 |

The three builds show a trade-off between proof architecture and cost:

* **`evo-rattle-astra`**, one crate with algorithmic specifications, was the fastest (1,141s) and the smallest (2,125 lines).
* **`evo-rattle-opus`**, six crates with declarative specifications, sat in the middle (1,211s, 4,995 lines). Its L4 invariants depend on L3.
* **`evo-rattle-neon`**, seven crates with declarative specifications, was the slowest (2,094s) and the largest (7,340 lines). It is the only build whose L4 proofs do not depend on L3, and the only one with a known wrapper contract gap.

## Limits

* **Sample:** one run per model and build, one operator, one filter, 12 small mutants and five rule changes. Five changes are too few to predict how proof cost grows over a longer life.
* **Neutrality:** the mutants were designed with the sources, contracts and some of the tests in view. M12 was chosen to probe a known gap, so totals are given with and without it.
* **Evidence:** six of the 36 contract judgements rest on reading the specification, one on a proof repair and 29 on a kernel check.
* **Oracle:** the oracle checks are finite tests. Beyond D0 there is no second full implementation of the rules to compare it with.
* **Toolchain:** Rattle is an unaudited research preview.
