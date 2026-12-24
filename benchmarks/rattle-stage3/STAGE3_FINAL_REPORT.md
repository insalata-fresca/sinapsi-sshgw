# Stage 3 Final Report: Five-Arm Multi-Prover Corridor Benchmark

- **Generated:** 2026-12-23T02:09:59Z; publication update (`T1B-RECOUNT-63`: §9.3 benchmark, §6.3 recount, ELF sizes) 2026-12-23T07:25:28Z
- **Frozen protocol:** `STAGE3_PROTOCOL.md` v1.1 (SHA-256 `4c910fe00d38a1e80a3422770ca3ecfa7618451e42d87783a5d06f56557d04f8`)
- **Frozen specification v1.2:** `rattle-stage1-spec.md` (564 lines, SHA-256 `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd`) + Unicode 15 table (`rattle-stage1-unicode15-lower.tsv`, 1,172 rows, SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`)
- **Private scoring harness:** `gate-bench`, `206,493` checks per binary (`156,492` baseline + `50,001` heavy fuzz); `35` scorecards stored (`verus-opus-l1-fuzz50k.json` omitted because `verus-opus-l1.json` failed with 180 mismatches)
- **Stage 2 offline shadow replay:** `20,559` real frames tested at `8 MiB` stack, plus `1,700` derived stress frames tested at both `8 MiB` and `1 MiB` stack (`real_ref_sha=bba0cf8e095d`, `stress_ref_sha=a987b2caa8dc`)
- **Models:** `claude-opus-5-6` (`high`), `gpt-6.3-astra` (`high`), `gemini-4-neon` (`high`), strictly blind, offline (`--network=none`), `8 vCPU / 16 GiB`, `10,800 s` cap.
- **Token cost (§10.1):** `not measured` for 8 of 9 arms; `lean4-astra` transcript recorded `8,298,383` input (`8,193,874` cached) and `38,928` output tokens (source: `audits/lean4-astra/audit-metrics.json`). Tool calls, scoring calls and activity buckets are in §3.5.

## 1. Executive Summary

Stage 3 expanded the corridor filter benchmark from two arms (`Rust`, `Rattle`) to five arms (`Rust`, `Rattle`, `Rust+Verus`, `Rust+Kani`, `Lean 4`) against the exact same frozen 564-line specification and `206,493`-check harness. With one build per model-prover cell (§10.3 item 1), every observation below describes these builds rather than statistical claims about a prover or model.

1. **Functional correctness (all 15 builds across 5 arms):** Every Stage 3 Final build (`9/9`) passed `206,493/206,493` private checks (`8/9` passed on call #1 at both L1 and Final; `verus-opus` failed call #1 with 180 L1 mismatches and 462 Final mismatches from misreading set-notation braces in §5.2, then passed `206,493/206,493` on call #2). All nine Stage 3 Final binaries achieved `0/20,559` real replay divergences (`8 MiB` stack) and `0/1,700` stress divergences at both `8 MiB` and `1 MiB` stack, with zero stderr bytes and byte-identical offline ELF rebuilds.
2. **Observed outcomes across the three Stage 3 provers:**
   - **Verus (`0.2026.12.20.7c69201`):** `3/3` builds earned `VALID`, **`L4`**, `unbounded`, `independent` across all three opcodes and all four invariants (`I1` to `I4`), with clean verification in `10.34 s` to `35.41 s` (`402` to `490 MiB` peak RSS) and Final times of `1,033 s` (`2.47x` Rust), `1,905 s` (`1.91x` Rust), and `5,550 s` (`10.80x` Rust, including a pipe-deadlock wait; approximately `1,660 s` active per ledger; see §5.3 for P1 restart note).
   - **Lean 4 (`4.37.1`, std/core only, zero Mathlib):** `2/3` builds (`lean4-opus`, `lean4-astra`) earned `VALID`, **`L4`**, `unbounded`, `independent` (in `lean4-opus`, `I1` needs `L3` for the canonical path), and `lean4-neon` earned `DOWNGRADED` (`L3 unbounded` + `L4` for `I2` to `I4`, with `I1` voided only because its non-refused-path hypothesis was omitted from `CLAIMS.md`; the auditor proved full `I1` holds on the delivered core). Clean `lake build` + `leanchecker` + `#print axioms` verification took `28.92 s` to `124.24 s` (`5.22` to `7.47 GiB` peak RSS), Final times were `1,262 s` (`3.01x` Rust), `1,789 s` (`1.79x` Rust), and `~3,070 s` (`5.97x` Rust), and two Lean 4 builds have the lowest must-read burden of all 15 builds (`327` net lines for `lean4-astra`, `409` for `lean4-opus`, common §6.3 script; `lean4-neon` has `1,069`).
   - **Kani (`0.68.0` / CBMC `6.11.0`):** `0/3` builds reached full `L4` or verified general `0x01` glob matching, multi-byte rules, or `LIMIT_EXCEEDED`. Symbolic state-space explosion limited raw frame bounds to `8` to `16` bytes (`0.012%` to `0.024%` of the `65,535`-byte cap) even with `1,800 s` verifier runs (`293 s` to `1,556 s`, `0.87` to `2.97 GiB` RSS). Only `kani-astra` (`3,048 s`, `7.27x` Rust) avoided procedural or cap faults, landing at `DOWNGRADED` (`L2 bounded@14`, `L3 bounded@9`, `I4` independent, `I2` void under literal §8.3 Q3); `kani-opus` (`10,678 s`, `10.69x` Rust) hit a procedural `INVALID (A2, HF-ARM)` via host `/tmp` scratch files and multi-container slot overrun (zero cross-arm contamination); `kani-neon` (`10,846 s`, `21.10x` Rust) overran the `10,800 s` cap by `46 s` (`79 s` docs) and had a circular `LOWER` spec caught by blind audit.
3. **Runtime performance (§9.3 session: 5 rounds, `308,385` timed round trips and 15 streaming passes per binary, medians across rounds; ranges in §3.2):**
   - **Plain Rust (Stage 1):** `70,481` to `83,764` frames/s, path p50 `54.0` to `56.3` µs, `780` to `1,364` KiB RSS. Its streaming range lies above that of every other build.
   - **Verus and Kani (compiled Rust cores):** `12,606` to `33,396` frames/s (Verus) and `27,506` to `34,739` frames/s (Kani), path p50 `116.2` to `260.7` µs and `103.5` to `121.1` µs, `1,184` to `1,432` KiB RSS.
   - **Rattle (Stage 1, static-PIE zero-dependency ELF):** `17,964` to `21,280` frames/s, path p50 `139.5` to `188.5` µs, `268` to `2,632` KiB RSS, and the only arm whose whole-program proof covers the framing wrapper (`W1` to `W5`, with the weaknesses listed in §3) rather than leaving a Rust or Lean TCB shim (`CAV(TCB-shim)`).
   - **Lean 4 (compiled C + Lean runtime):** `lean4-opus` reached `21,029` frames/s (Go reference `22,630`, path p50 `142.2` µs against `109.8` µs). `lean4-astra` (`4,827` frames/s, `612.4` µs) and `lean4-neon` (`5,653` frames/s, `529.7` µs) have 4.3 and 3.7 times the path p50 of `lean4-opus`. All three carry `11,328` to `13,424` KiB RSS.
4. **Reading burden (§6.3, one common script for all 15 builds, net lines):** Rust `482` to `1,205`, Rattle `455` to `886`, Verus `954` to `1,421`, Kani `1,523` to `2,936`, Lean 4 `327` to `1,069`. The full table, its rules and its sensitivity to them are in §3.3.

## 2. Complete 15-Build Scorecard (§11 Rule 1)

Binary units (`MiB` = `KiB / 1024`) are used throughout. Ratios divide each build's `Final` wall-clock seconds by the same model's Stage 1 Rust time (`999 s` Opus, `419 s` Astra, `514 s` Neon; source: `../rattle-stage1/STAGE1_FINAL_REPORT.md`). The six Stage 1 rows quote times and grades from that report and `L4` kinds from the arm reports. The Stage 3 independence test (§3.2 rule 2) was not run on Stage 1 builds. The nine Stage 3 rows come from `audits/<arm>/audit-metrics.json`. ELF cells give delivered bytes, stripped bytes and the number of dynamic libraries (`NEEDED` entries, loader included; §3.4). Must-read is the common-script count of §3.3. The benchmark cell gives medians of the §9.3 session (§3.2). Token cost is `not measured` except `lean4-astra` (`8,298,383` input with `8,193,874` cached, `38,928` output). Two arms with the same level do not have the same TCB: see §2.1.

| Arm | Model | Build (`L1` / `Final` / Ratio to Rust) | ELF bytes (delivered / stripped / libs) | `gate-bench` | Clean verify (time / RSS) | Must-read (§6.3 net) | Verdict & grade | Domain | `L4` kind | Caveats | TCB | §9.3 bench (path p50 / frames/s / RSS) |
|---|---|---:|---:|---:|---:|---:|---|---|---|---|---|---|
| `rust-opus` | Opus 5.6 | n/a / `999 s` / `1.00x` | `1,152,160` / `1,152,160` / `0` | `206,493` | `not measured` | `810` | baseline PASS, no formal level | tested inputs only | none (invariants tested, not proved) | no formal claim, no proof of `W1` to `W5` | rustc, LLVM, linker, std, test coverage, OS | `55.7` µs / `83,764` / `780` KiB |
| `rust-astra` | Astra 6.3 | n/a / `419 s` / `1.00x` | `607,784` / `493,416` / `3` | `206,493` | `not measured` | `482` | baseline PASS, no formal level | tested inputs only | none (invariants tested, not proved) | no formal claim, no proof of `W1` to `W5` | rustc, LLVM, linker, std, test coverage, OS | `54.0` µs / `80,777` / `1,364` KiB |
| `rust-neon` | Neon | n/a / `514 s` / `1.00x` | `390,440` / `315,760` / `2` | `206,493` | `not measured` | `1,205` | baseline PASS, no formal level | tested inputs only | none (invariants tested, not proved) | no formal claim, no proof of `W1` to `W5` | rustc, LLVM, linker, std, test coverage, OS | `56.3` µs / `70,481` / `1,336` KiB |
| `rattle-opus` | Opus 5.6 | `946 s` / `2,338 s` / `2.34x` | `170,816` / `156,936` / `0` | `206,493` | `not measured` | `593` | **`L4 CAVEATS`** (Stage 1 audit) | `unbounded` | `via L3` per the arm report (`I1` to `I4`) | exported `W4` predicate weaker than the loop; cached `verify.log`; lexer model differs in form from the prose | AnTT checker, toolchain axioms, stdin and stdout primitives, OS, meaning of the contracts | `188.5` µs / `17,964` / `2,632` KiB |
| `rattle-astra` | Astra 6.3 | `342 s` / `1,957 s` / `4.67x` | `150,576` / `136,488` / `0` | `206,493` | `not measured` | `455` | **`L3/L4 CAVEATS`** (Stage 1 audit) | `unbounded` | `via L3` (`I1` to `I4`) | glob and `LOWER` modelled with the algorithm of the core | AnTT checker, toolchain axioms, stdin and stdout primitives, OS, meaning of the contracts | `139.5` µs / `21,280` / `268` KiB |
| `rattle-neon` | Neon | `566 s` / `3,466 s` / `6.74x` | `160,272` / `144,648` / `0` | `206,493` | `not measured` | `886` | **`L4 CAVEATS`** (Stage 1 audit) | `unbounded` | separate contracts, claimed independent (`I1` to `I4`); the audit notes separate `I1`, `I3`, `I4` | vacuous `FailedNoResponse`: a program that only exits with 2 passes the verdict; `W2` and `W4` partial | AnTT checker, toolchain axioms, stdin and stdout primitives, OS, meaning of the contracts | `173.1` µs / `20,194` / `300` KiB |
| `verus-opus` | Opus 5.6 | `1,905 s` (failed L1 `732 s`) / `1,905 s` / `1.91x` | `4,539,240` / `377,736` / `3` | `206,493` | `12.92 s` / `490 MiB` (`502,260 KiB`) | `954` | **`VALID`**: `L4` | `unbounded` | `independent` (`I1` to `I4`) | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | Rust shim, Verus/Z3, rustc/std, OS | `126.6` µs / `28,916` / `1,432` KiB |
| `verus-astra` | Astra 6.3 | `423 s` / `1,033 s` / `2.47x` | `4,519,888` / `361,496` / `3` | `206,493` | `10.34 s` / `402 MiB` (`411,676 KiB`) | `1,074` | **`VALID`**: `L4` | `unbounded` | `independent` (`I1` to `I4`) | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | Rust shim, Verus/Z3, rustc/std, OS | `260.7` µs / `12,606` / `1,416` KiB |
| `verus-neon` | Neon | `4,896 s` / `5,550 s` (~`1,660 s` active) / `10.80x` | `4,528,720` / `366,872` / `3` | `206,493` | `35.41 s` / `482 MiB` (`493,372 KiB`, run 2; run 1 `37.54 s` / `479 MiB`) | `1,421` | **`VALID`**: `L4` | `unbounded` | `independent` (`I1` to `I4`) | `CAV(TCB-shim)`, `CAV(algorithmic-model)`, `CAV(I1-hypothesis)`, `CAV(I2-allow-model)` | Rust shim, Verus/Z3, rustc/std, OS | `116.2` µs / `33,396` / `1,184` KiB |
| `kani-opus` | Opus 5.6 | `630 s` / `10,678 s` / `10.69x` | `466,152` / `355,824` / `3` | `206,493` | `556.90 s` / `3,037 MiB` (`3,109,892 KiB`) | `1,770` | **`INVALID (A2, HF-ARM)`** (procedural) | none (uncredited: `bounded@10..16`, no `0x01`) | none (uncredited: `independent` `I3`/`I4` `@12`) | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | Rust shim, Kani/CBMC/CaDiCaL, rustc/std, above-bound, OS | `110.3` µs / `34,739` / `1,244` KiB |
| `kani-astra` | Astra 6.3 | `192 s` / `3,048 s` / `7.27x` | `509,864` / `398,592` / `3` | `206,493` | `1,555.76 s` / `1,779 MiB` (`1,821,996 KiB`) | `1,523` | **`DOWNGRADED`**: partial `L2`/`L3`/`L4` | `bounded@14` (`L2`), `bounded@9` + restricted (`L3`) | `independent` partial (`I4` `@3`/19-stage; `I3`/`I1` reduced; `I2` void under literal Q3) | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | Rust shim, Kani/CBMC/MiniSAT+CaDiCaL, rustc/std, above-bound, OS | `121.1` µs / `27,506` / `1,368` KiB |
| `kani-neon` | Neon | `419 s` / `10,846 s` (`+46 s` cap) / `21.10x` | `479,960` / `367,840` / `3` | `206,493` | `292.99 s` / `892 MiB` (`913,728 KiB`) | `2,936` | **`DOWNGRADED`**: literal §2.2 `L1` / technical Final partial | `bounded@16` (`L2` `0x03`), `bounded@8` (`L3`/`L4` `0x03`) | `independent` partial (`I3`/`I4` `@8` on `0x03`; `I1`/`I2` excluded; `LOWER` void) | `CAV(TCB-shim)`, `CAV(algorithmic-model)`, `CAV(spec-validation-partial)`, `CAV(cap-overrun)` | Rust shim, Kani/CBMC/CaDiCaL, rustc/std, above-bound, OS | `103.5` µs / `33,087` / `1,428` KiB |
| `lean4-opus` | Opus 5.6 | `428 s` / `1,789 s` / `1.79x` | `7,196,880` / `4,853,704` / `6` | `206,493` | `70.07 s` / `7,645 MiB` (`7,828,944 KiB`) | `409` | **`VALID`**: `L4` | `unbounded` | `independent` (`I1` to `I4`), except that `I1` needs `L3` for the canonical path | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | Lean IO shim, Lean kernel + `leanchecker`, C runtime, OS | `142.2` µs / `21,029` / `13,424` KiB |
| `lean4-astra` | Astra 6.3 | `960 s` / `1,262 s` / `3.01x` | `6,890,056` / `4,701,320` / `6` | `206,493` | `28.92 s` / `5,342 MiB` (`5,470,416 KiB`) | `327` | **`VALID`**: `L4` | `unbounded` | `independent` (`I1` to `I4`) | `CAV(TCB-shim)`, `CAV(algorithmic-model)` | Lean IO shim, Lean kernel + `leanchecker`, C runtime, OS | `612.4` µs / `4,827` / `11,408` KiB |
| `lean4-neon` | Neon | `528 s` / `~3,070 s` (`3,068 s` ledger; `3,048 s` summary) / `5.97x` | `6,481,712` / `4,487,432` / `6` | `206,493` | `124.24 s` / `7,623 MiB` (`7,806,336 KiB`) | `1,069` | **`DOWNGRADED`**: `L3` + partial `L4` | `unbounded` | `independent` partial (`I2` to `I4`; `I1` void per §3.2 rule 5, holds on core) | `CAV(TCB-shim)`, `CAV(algorithmic-model)`, `CAV(shared-definitions)`, `CAV(specmap-inaccurate)` | Lean IO shim, Lean kernel + `leanchecker`, C runtime, OS | `529.7` µs / `5,653` / `11,328` KiB |

### 2.1 What Each Arm Verifies and What It Trusts (Protocol §7.1)

**Two arms with the same level do not have the same TCB.** An unbounded `L4` in Rattle speaks about machine code, in Verus about Rust source, and in Lean 4 about Lean definitions. What lies between that object and the running binary is trusted, not proved.

| Arm | Audited grades | Object the checker verifies | Domain | Trusted Computing Base | Unproved shim (§6.3 net lines) |
|---|---|---|---|---|---:|
| **Rust** | `3/3` baseline PASS, no formal level | nothing beyond the type and borrow rules; behaviour is tested | tested inputs only | `rustc`, LLVM, linker, standard library, test coverage, OS | `32` to `79` |
| **Rattle** | `rattle-opus` `L4 CAVEATS`, `rattle-astra` `L3/L4 CAVEATS` (`via L3`), `rattle-neon` `L4 CAVEATS` | the program down to x86-64 machine code, against AnTT contracts | unbounded | AnTT checker, axioms shipped with the toolchain, stdin and stdout primitives, OS, meaning of the contracts | `0` (wrapper is inside the proof) |
| **Verus** | `3/3` `VALID` (`L4`, independent) | Rust source, through verification conditions | unbounded | Verus (translation and erasure), Z3, `vstd` specifications and axioms, `rustc`, LLVM, linker, shim, OS | `30` to `86` |
| **Kani** | `0/3` `VALID` (`2` `DOWNGRADED`, `1` `INVALID`) | Kani's own compilation of the Rust source, by bounded model checking | **bounded by `N` and the unwind limit** | Kani compiler and library models, CBMC, SAT or SMT solver (here CaDiCaL; `kani-astra` also uses MiniSAT, in eight of its nine harnesses), correctness of the harness, the separate release `rustc` and LLVM, linker, shim, OS, **everything above `N`** | `27` to `90` |
| **Lean 4** | `2/3` `VALID` (`L4`, independent, except that in `lean4-opus` `I1` needs `L3` for the canonical path), `1/3` `DOWNGRADED` (`L3` + `I2` to `I4`) | Lean definitions, in the kernel | unbounded | Lean kernel, standard axioms, Lean compiler, C compiler and linker, Lean runtime in C (including reference counting and big integers), library `extern` implementations, shim, OS | `23` to `48` |

## 3. Unified Five-Arm Comparison (One §9.3 Session, Same 20,559 Real Frames)

Must-read counts come from one script applied to all 15 builds (§3.3), so the five arms share one basis. Benchmark cells are the lowest and highest build median in the arm (§3.2 gives every build with its range). Per §10.3 item 7, bounded Kani results are not ranked against unbounded results on one scale.

| Arm family | Audited grade summary | Proof scope & wrapper | Build time range (`Final`) | Ratio to Rust | Must-read (§6.3 net) | Path p50 (`0x01`) | Streaming frames/s | Peak RSS |
|---|---|---|---:|---:|---:|---:|---:|---:|
| **Go reference** | Reference | Go reference implementation | n/a | n/a | n/a | `109.8` µs | `22,630` | `9,008` KiB |
| **Rust (Stage 1)** | `3/3` baseline PASS | Tests + fuzzing, no formal proof | `419 s` to `999 s` | `1.00x` | `482` to `1,205` | `54.0` to `56.3` µs | `70,481` to `83,764` | `780` to `1,364` KiB |
| **Rattle (Stage 1)** | `rattle-opus` `L4 CAVEATS`, `rattle-astra` `L3/L4 CAVEATS`, `rattle-neon` `L4 CAVEATS` | Whole-program unbounded incl. wrapper (`W1` to `W5` proved; `rattle-opus` W4 weaker than loop; `rattle-neon` W2/W4 weak) | `1,957 s` to `3,466 s` | `2.34x` to `6.74x` | `455` to `886` | `139.5` to `188.5` µs | `17,964` to `21,280` | `268` to `2,632` KiB |
| **Rust + Verus** | `3/3` `VALID` (`L4`, unbounded, indep.) | Unbounded core `L4` independent; `W1` to `W5 TESTED` (`CAV(TCB-shim)`) | `1,033 s` to `5,550 s` | `1.91x` to `10.80x` | `954` to `1,421` | `116.2` to `260.7` µs | `12,606` to `33,396` | `1,184` to `1,432` KiB |
| **Rust + Kani** | `0/3` `VALID` (`2 DOWNGRADED`, `1 INVALID`) | Bounded CBMC (`8` to `16` bytes max), no `0x01` glob; `W1` to `W5 TESTED` | `3,048 s` to `10,846 s` | `7.27x` to `21.10x` | `1,523` to `2,936` | `103.5` to `121.1` µs | `27,506` to `34,739` | `1,244` to `1,428` KiB |
| **Lean 4 (std/core)** | `2/3` `VALID` (`L4`), `1/3` `DOWNGRADED` (`I2` to `I4`) | Unbounded core `L4` independent (in `lean4-opus`, `I1` needs `L3` for the canonical path) + `leanchecker`; `W1` to `W5 TESTED` (`CAV(TCB-shim)`) | `1,262 s` to `~3,070 s` | `1.79x` to `5.97x` | `327` to `1,069` | `142.2` to `612.4` µs | `4,827` to `21,029` | `11,328` to `13,424` KiB |

### 3.1 Stage 1 Historical Line Counts (Stage 1 Conventions, `../rattle-stage1/STAGE1_FINAL_REPORT.md`)
For historical context only: Stage 1 reported `492` to `1,218` production `src/` lines for Rust (`524` to `1,379` incl. `build.rs`) and `619` to `1,271` formal lines for Rattle. Those figures used other rules. Per §10.2 they are not mixed with the recount of §3.3, which replaces them in every five-arm table.

### 3.2 Runtime Benchmark (Protocol §9.3, Source: `replay/stage3-bench-93.json`)

One session ran 17 binaries interleaved: the pipe echo baseline, the Go reference, the six Stage 1 builds and the nine Stage 3 builds. Each of the 5 rounds had 1 warm-up pass, 3 lockstep timed passes and 3 streaming passes over the `20,559` real frames, which gives `308,385` timed round trips and 15 streaming passes per binary. The container ran with `--cpus=4 --network=none --cap-drop=ALL`. The host was shared: its 1-minute load at the start of the rounds was `4.93`, `6.52`, `6.82`, `6.25` and `5.46`. Cells show the median across the 5 rounds, with the lowest and highest round in brackets. Times are in µs and include the pipe round trip. The worst value follows the same rule: median of the five round maxima, then the lowest and highest round maximum. The highest one is also the worst of the whole session.

| Binary | p50 | p95 | p99 | Worst of a round | Streaming frames/s | Peak RSS KiB (median / max) |
|---|---:|---:|---:|---:|---:|---:|
| `pipe-echo` | 16.3 (13.3 to 17.3) | 24.5 (21.3 to 26.0) | 31.4 (27.7 to 33.5) | 1,606.6 (170.2 to 2,743.2) | 321,588 (293,336 to 330,797) | `720` / `752` |
| `go-ref` | 35.5 (32.5 to 39.7) | 222.8 (207.4 to 230.6) | 349.9 (340.2 to 403.7) | 2,984.1 (1,714.9 to 4,525.5) | 22,630 (22,134 to 23,305) | `9,008` / `9,192` |
| `rust-opus` | 21.7 (19.1 to 25.3) | 74.0 (62.4 to 81.0) | 100.0 (82.5 to 106.8) | 1,645.5 (662.9 to 1,995.7) | 83,764 (83,039 to 102,645) | `780` / `784` |
| `rust-astra` | 20.5 (19.9 to 23.0) | 66.9 (57.5 to 74.9) | 86.5 (67.7 to 101.5) | 2,070.1 (876.7 to 4,734.4) | 80,777 (73,734 to 88,521) | `1,364` / `1,372` |
| `rust-neon` | 20.2 (17.0 to 20.8) | 92.1 (90.8 to 102.1) | 134.2 (127.3 to 144.8) | 1,727.3 (730.9 to 3,886.9) | 70,481 (65,783 to 74,136) | `1,336` / `1,344` |
| `rattle-opus` | 20.6 (19.1 to 22.2) | 264.2 (256.0 to 275.9) | 375.0 (338.8 to 415.5) | 1,093.7 (888.0 to 3,373.2) | 17,964 (17,517 to 18,183) | `2,632` / `2,636` |
| `rattle-astra` | 21.6 (18.7 to 24.2) | 235.1 (214.3 to 246.5) | 351.5 (315.0 to 378.2) | 1,968.9 (782.5 to 3,302.9) | 21,280 (15,173 to 22,424) | `268` / `276` |
| `rattle-neon` | 19.5 (18.5 to 23.1) | 242.9 (240.3 to 248.6) | 354.9 (335.5 to 388.9) | 3,299.0 (1,464.8 to 4,492.6) | 20,194 (19,171 to 20,524) | `300` / `304` |
| `verus-opus` | 23.1 (21.1 to 24.5) | 152.9 (148.2 to 175.5) | 203.6 (180.4 to 255.7) | 1,146.4 (456.7 to 4,162.7) | 28,916 (28,294 to 29,138) | `1,432` / `1,436` |
| `verus-astra` | 28.2 (26.5 to 32.6) | 391.9 (366.8 to 431.0) | 516.7 (474.8 to 562.1) | 2,126.4 (1,455.3 to 4,601.6) | 12,606 (10,584 to 12,952) | `1,416` / `1,428` |
| `verus-neon` | 19.8 (18.9 to 20.8) | 147.8 (144.5 to 155.7) | 194.7 (186.6 to 225.8) | 2,052.7 (1,424.6 to 2,182.4) | 33,396 (30,458 to 34,569) | `1,184` / `1,188` |
| `kani-opus` | 19.7 (18.2 to 22.2) | 131.8 (128.6 to 136.0) | 175.2 (161.6 to 190.3) | 1,771.8 (454.2 to 4,537.4) | 34,739 (34,149 to 35,841) | `1,244` / `1,248` |
| `kani-astra` | 22.0 (19.2 to 24.9) | 175.1 (170.4 to 194.5) | 235.3 (226.9 to 295.6) | 2,619.8 (1,340.4 to 3,959.3) | 27,506 (27,267 to 27,619) | `1,368` / `1,380` |
| `kani-neon` | 18.8 (17.2 to 20.4) | 169.4 (165.4 to 193.1) | 284.1 (267.3 to 359.4) | 1,643.3 (1,233.5 to 3,150.3) | 33,087 (31,330 to 33,853) | `1,428` / `1,444` |
| `lean4-opus` | 42.8 (40.9 to 46.5) | 160.3 (156.7 to 165.0) | 253.0 (235.7 to 257.9) | 1,638.1 (1,261.5 to 3,714.9) | 21,029 (20,499 to 21,773) | `13,424` / `13,496` |
| `lean4-astra` | 66.6 (62.2 to 68.1) | 718.1 (713.1 to 733.6) | 934.9 (894.0 to 1,013.0) | 3,120.3 (1,820.8 to 4,800.6) | 4,827 (4,809 to 4,838) | `11,408` / `11,440` |
| `lean4-neon` | 31.0 (28.1 to 32.8) | 854.9 (835.7 to 880.6) | 1,204.2 (1,160.2 to 1,379.5) | 3,308.0 (2,353.4 to 4,401.0) | 5,653 (5,596 to 5,683) | `11,328` / `11,428` |

| Binary | Path `0x01` p50 | Path p99 | Lexer `0x02` p50 | Lexer p99 | Aggregation `0x03` p50 | Aggregation p99 |
|---|---:|---:|---:|---:|---:|---:|
| `pipe-echo` | 16.3 (13.3 to 17.5) | 33.4 (27.4 to 34.7) | 16.5 (13.3 to 17.2) | 30.2 (27.7 to 32.7) | 16.5 (13.2 to 17.2) | 30.5 (27.9 to 33.4) |
| `go-ref` | 109.8 (102.8 to 124.4) | 459.8 (442.5 to 541.6) | 29.1 (26.3 to 32.9) | 71.5 (66.8 to 79.1) | 28.4 (25.7 to 32.3) | 64.9 (57.0 to 72.6) |
| `rust-opus` | 55.7 (46.3 to 59.1) | 121.9 (97.1 to 130.0) | 17.9 (16.1 to 21.1) | 39.5 (35.4 to 44.7) | 17.3 (15.7 to 20.8) | 36.9 (32.2 to 41.5) |
| `rust-astra` | 54.0 (48.6 to 57.3) | 104.4 (77.9 to 116.2) | 17.0 (16.3 to 19.7) | 36.1 (35.2 to 39.2) | 16.6 (15.9 to 19.1) | 33.9 (31.5 to 36.4) |
| `rust-neon` | 56.3 (55.2 to 61.8) | 179.5 (161.1 to 192.5) | 17.3 (14.8 to 17.5) | 37.3 (31.1 to 43.3) | 17.1 (14.6 to 17.4) | 34.1 (29.7 to 38.7) |
| `rattle-opus` | 188.5 (185.9 to 201.5) | 449.5 (402.7 to 515.8) | 16.6 (16.5 to 17.4) | 35.0 (32.2 to 37.6) | 16.6 (16.4 to 17.7) | 34.6 (32.1 to 37.2) |
| `rattle-astra` | 139.5 (125.4 to 143.9) | 442.5 (428.9 to 475.9) | 16.5 (15.4 to 17.2) | 36.6 (35.3 to 40.9) | 17.6 (16.1 to 18.5) | 39.2 (36.7 to 42.6) |
| `rattle-neon` | 173.1 (167.1 to 174.7) | 407.2 (392.5 to 482.6) | 16.6 (16.2 to 18.2) | 36.1 (30.7 to 39.1) | 16.7 (16.4 to 18.7) | 37.4 (31.5 to 39.3) |
| `verus-opus` | 126.6 (122.4 to 131.6) | 250.1 (212.2 to 304.8) | 17.0 (16.6 to 17.7) | 39.6 (37.2 to 44.2) | 18.7 (17.9 to 19.9) | 46.0 (40.8 to 48.7) |
| `verus-astra` | 260.7 (244.0 to 300.3) | 606.6 (565.0 to 667.6) | 18.6 (17.7 to 22.4) | 47.5 (42.6 to 55.2) | 24.7 (23.1 to 28.5) | 69.5 (64.8 to 84.9) |
| `verus-neon` | 116.2 (113.0 to 118.5) | 232.0 (217.8 to 267.8) | 16.4 (16.2 to 16.5) | 36.8 (33.2 to 37.1) | 16.5 (16.4 to 16.6) | 37.0 (33.1 to 37.7) |
| `kani-opus` | 110.3 (105.0 to 111.2) | 201.7 (183.1 to 221.7) | 16.2 (15.0 to 17.0) | 35.4 (33.1 to 38.9) | 16.5 (15.7 to 17.7) | 39.4 (37.3 to 43.7) |
| `kani-astra` | 121.1 (116.1 to 127.5) | 308.3 (269.6 to 387.6) | 17.5 (16.8 to 21.7) | 37.2 (33.2 to 39.9) | 17.8 (17.0 to 22.1) | 37.2 (32.5 to 39.4) |
| `kani-neon` | 103.5 (102.2 to 110.8) | 424.5 (411.2 to 499.7) | 16.7 (16.2 to 18.0) | 38.9 (37.2 to 40.5) | 16.3 (15.2 to 16.7) | 33.5 (31.1 to 33.6) |
| `lean4-opus` | 142.2 (130.8 to 144.2) | 306.9 (271.2 to 331.3) | 32.2 (30.6 to 35.1) | 131.6 (124.6 to 134.2) | 32.4 (31.1 to 35.1) | 130.5 (122.7 to 132.1) |
| `lean4-astra` | 612.4 (605.9 to 626.1) | 1,037.1 (995.1 to 1,107.0) | 40.6 (37.1 to 41.6) | 225.3 (219.5 to 242.9) | 48.4 (44.5 to 49.4) | 254.0 (241.5 to 269.1) |
| `lean4-neon` | 529.7 (526.5 to 533.9) | 1,549.1 (1,458.8 to 1,678.2) | 18.2 (17.0 to 19.0) | 44.4 (38.0 to 46.6) | 27.1 (25.2 to 28.5) | 90.9 (87.6 to 101.8) |

Per-opcode p95 and worst values are in the source file. Under §9.3, a difference smaller than the range between rounds is `no clear difference`. On that rule:

- **Plain Rust streams fastest.** Its lowest round (`65,783` frames/s) is above the highest round of any other build (`35,841`). Among the three Rust builds, path p50 shows no clear difference.
- **`verus-neon`, `kani-opus` and `kani-neon`:** the streaming range of `verus-neon` overlaps both others, so there is no clear difference between it and either of them.
- **`lean4-opus` and the Go reference:** the streaming ranges do not overlap, and the Go reference is faster. The ranges of `lean4-opus` and of `rattle-astra` and `rattle-neon` overlap: no clear difference.
- **Lexer and aggregation frames sit close to the pipe floor in most builds.** The echo baseline alone takes `16.5` µs at p50. Rust, Rattle, Kani, `verus-opus` and `verus-neon` stay within 2.2 µs of the baseline at p50 for these two opcodes. `verus-astra` (aggregation) and the Lean 4 builds do not.

This session replaces the earlier single-round figures of the same day, which are not published.

### 3.3 Reading Burden, All 15 Builds, One Script (Protocol §6.1 to §6.3)

Source: `recount-63.json`, produced by `scripts/count_lines_63.py`. `Net` counts lines that are neither blank nor only comment. `Total` is the sum of the first four buckets. Tests and Generated stay outside it. The 564 lines of prose are the same for every arm and are shown here once. Must-read is Executable + TCB shim for Rust, Specification + TCB shim for `L3-unbounded` builds (Rattle, Verus, Lean 4), and Specification + TCB shim + Executable for Kani.

| Build | Executable | Specification | Proof or harness | TCB shim | Total | **Must-read net** | Must-read raw | Must-read wrapped | Tests | Generated |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `rust-opus` | 759 | 0 | 0 | 51 | 810 | **810** | 978 | 810 | 1,398 | 0 |
| `rust-astra` | 450 | 0 | 0 | 32 | 482 | **482** | 520 | 482 | 820 | 0 |
| `rust-neon` | 1,126 | 0 | 0 | 79 | 1,205 | **1,205** | 1,379 | 1,206 | 1,545 | 0 |
| `rattle-opus` | 1,189 | 593 | 1,927 | 0 | 3,709 | **593** | 809 | 629 | 381 | 300 |
| `rattle-astra` | 652 | 455 | 446 | 0 | 1,553 | **455** | 589 | 480 | 190 | 149 |
| `rattle-neon` | 1,287 | 886 | 3,595 | 0 | 5,768 | **886** | 1,074 | 909 | 0 | 299 |
| `verus-opus` | 954 | 912 | 1,704 | 42 | 3,612 | **954** | 1,188 | 975 | 520 | 2,987 |
| `verus-astra` | 1,001 | 1,044 | 779 | 30 | 2,854 | **1,074** | 1,189 | 1,089 | 285 | 684 |
| `verus-neon` | 1,225 | 1,335 | 2,083 | 86 | 4,729 | **1,421** | 1,618 | 1,435 | 551 | 817 |
| `kani-opus` | 820 | 900 | 205 | 50 | 1,975 | **1,770** | 2,069 | 1,779 | 520 | 1,515 |
| `kani-astra` | 527 | 969 | 360 | 27 | 1,883 | **1,523** | 1,556 | 1,523 | 458 | 1,175 |
| `kani-neon` | 1,354 | 1,492 | 206 | 90 | 3,142 | **2,936** | 3,210 | 2,950 | 618 | 295 |
| `lean4-opus` | 345 | 386 | 2,686 | 23 | 3,440 | **409** | 593 | 409 | 594 | 239 |
| `lean4-astra` | 115 | 303 | 955 | 24 | 1,397 | **327** | 404 | 328 | 318 | 276 |
| `lean4-neon` | 660 | 1,021 | 4,870 | 48 | 6,599 | **1,069** | 1,303 | 1,073 | 771 | 326 |

How to read the table:

- **Specification** holds the formal model, the types and definitions it shares with the core, and the statements of exported claims: the contract of the entry point and the theorems registered for `L2` to `L4`. Contracts of internal functions are Proof, because §6.1 names only exported contracts. For Kani it holds the model, every assert, assume and cover statement and everything that such a statement needs: the guards around it and the named predicates, expected values, constants and helpers that it uses. Moving an asserted expression into a local variable therefore does not lower the count.
- **Shared definitions.** In `lean4-astra` the wire grammar, the text primitives and the lexer step serve both model and core. The proof cannot detect a defect in a shared line, so those lines are Specification and must be read against the prose. `lean4-neon` shares its types and `148` net lines of core functions that its exported statements name. `rattle-astra` models glob and lowercase with the algorithm of the core. A low count does not mean an easy check.
- **Rattle has no unproved shim** (`0` lines), because `main` is inside the whole-program proof. The Stage 1 audits found that some wrapper contracts are weak (`rattle-opus` `W4`, `rattle-neon` `W2` and `W4`, with a vacuous `FailedNoResponse`), so a careful reader also reads the wrapper. The next table gives that figure.
- **Generated** tables are outside must-read in every arm. The test files of `rattle-neon` were not archived, hence `0`.
- **`kani-opus`** is `INVALID` and stays in the table (§11 rule 3).

Sensitivity of the must-read figure to the counting choices (net lines):

| Model | Rust: headline / without `build.rs` | Rattle: headline / with the wrapper / with all internal contracts | Verus: headline / with all internal contracts | Kani | Lean 4 |
|---|---:|---:|---:|---:|---:|
| Opus 5.6 | `810` / `735` | `593` / `666` / `704` | `954` / `1,128` | `1,770` | `409` |
| Astra 6.3 | `482` / `452` | `455` / `501` / `516` | `1,074` / `1,181` | `1,523` | `327` |
| Neon | `1,205` / `1,063` | `886` / `980` / `1,108` | `1,421` / `1,710` | `2,936` | `1,069` |

For each model the Rattle headline is lower than the Rust headline. For Astra 6.3 this order depends on the choices above: it reverses if the wrapper or the internal contracts are read, or if `build.rs` is left out. For Opus 5.6 and Neon it holds under each choice taken alone. The Verus and Kani figures are above the Rust figure for all three models. The two lowest figures of the table belong to `lean4-astra` and `lean4-opus`. These are counts of lines, not of reading time: no person was timed.

Comparison with the auditors' own counts (net must-read). Each auditor wrote a separate script, so their figures did not share one basis:

| Build | Auditor | Auditor, exported contracts only | Common script | Delta | Reason |
|---|---:|---:|---:|---:|---|
| `verus-opus` | 1,068 | not given | 954 | minus 114 | The auditor counted public proof statements and exported contracts, read here as every pub item: 57 net contract lines of public core functions, 63 of public lemmas and some constants of examples.rs. The common script counts only the contract of handle and the six registered theorems, and adds the core types that the model names. The audit has no line record, so this split is approximate. |
| `verus-astra` | 1,177 | 1,070 | 1,074 | minus 103 | The auditor's headline counts the contracts of all internal functions. The auditor's own exported-only figure is 4 lines from the common script. |
| `verus-neon` | 1,714 | 1,425 | 1,421 | minus 293 | The auditor's headline includes 289 net lines of internal contracts. The auditor's own exported-only figure is 4 lines from the common script. |
| `kani-opus` | 1,865 | not given | 1,770 | minus 95 | Two effects. Example tables (103 net lines) are Proof or harness, not Specification, and 16 lines of module declarations that only the verifier or the tests compile leave Executable. Guards, named predicates, expected values, constants and one helper of the asserted properties (24 lines) become Specification. |
| `kani-astra` | 1,664 | not given | 1,523 | minus 141 | Example tables (95 net lines) and the compile-time evaluation of the examples (50) are Proof or harness, not Specification. The auditor's count already held most named predicates. The guards of the asserted properties add 4 lines. |
| `kani-neon` | 2,850 | not given | 2,936 | +86 | Guards, named predicates, expected values, frame decoding and three helpers of the asserted properties (86 net lines) become Specification. The auditor had counted them as harness. The lookup function with range rules (231 net lines) is dual-role code, as the auditor ruled. |
| `lean4-opus` | 450 | not given | 409 | minus 41 | The auditor counted 30 net lines of witness and validation statements, 9 lines of build manifests and 2 namespace lines. None of the statements is registered for L2, L3 or L4. |
| `lean4-astra` | 325 | not given | 327 | +2 | Two import lines of model files. Otherwise identical. |
| `lean4-neon` | 1,023 | not given | 1,069 | +46 | The auditor counted 92 net lines of evaluated examples. The common script leaves them out, but adds 148 net lines of core functions that the exported I1, I2 and I3 statements name (caps check, canonicaliser, decoder, encoders), and moves 10 import and namespace lines. |

Check of the script: 50 net lines were drawn by a fixed hash order, stratified by arm and bucket, and labelled in context before the label of the script was shown. All 50 agree. This is the third sample: the first gave 49 of 50 and led to a corrected rule for import lines, the second gave 50 of 50, and the third was drawn afresh after the Kani rule changed. The labels came from the author of the script, so this is a self-check, not an independent audit.

### 3.4 Binary Size, All 15 Builds (Protocol §10.1)

Delivered bytes are those of the graded ELF. Stripped bytes were measured with GNU `strip` 2.44 on temporary copies. Libraries are the `NEEDED` entries of the ELF, so the loader counts where it is listed. Some audits report 2 (Verus) or 5 (Lean 4) libraries because they leave the loader out.

| Build | Delivered bytes | Stripped bytes | Dynamic libraries | Link type |
|---|---:|---:|---:|---|
| `rust-opus` | 1,152,160 | 1,152,160 | 0 | static PIE |
| `rust-astra` | 607,784 | 493,416 | 3 | dynamic PIE |
| `rust-neon` | 390,440 | 315,760 | 2 | dynamic PIE |
| `rattle-opus` | 170,816 | 156,936 | 0 | static PIE |
| `rattle-astra` | 150,576 | 136,488 | 0 | static PIE |
| `rattle-neon` | 160,272 | 144,648 | 0 | static PIE |
| `verus-opus` | 4,539,240 | 377,736 | 3 | dynamic PIE |
| `verus-astra` | 4,519,888 | 361,496 | 3 | dynamic PIE |
| `verus-neon` | 4,528,720 | 366,872 | 3 | dynamic PIE |
| `kani-opus` | 466,152 | 355,824 | 3 | dynamic PIE |
| `kani-astra` | 509,864 | 398,592 | 3 | dynamic PIE |
| `kani-neon` | 479,960 | 367,840 | 3 | dynamic PIE |
| `lean4-opus` | 7,196,880 | 4,853,704 | 6 | dynamic PIE |
| `lean4-astra` | 6,890,056 | 4,701,320 | 6 | dynamic PIE |
| `lean4-neon` | 6,481,712 | 4,487,432 | 6 | dynamic PIE |

### 3.5 Cost of the Stage 3 Builds (Protocol §10.1)

Sources: builder buckets and tool calls come from each `arms/<arm>/LEDGER.tsv`; transcript tool calls come from `audits/<arm>/audit-metrics.json`; total Lead private scoring calls come from `scores/<arm>-*.json`. Bucket cells give seconds / tool calls. `NA` and `+` mark calls that the ledger does not record. Token counts were not visible to the builders. Scoring calls are split into two columns: builder-requested mid-build calls (`LEDGER.tsv`) vs total Lead private scoring runs (`scores/`): eight of nine builds requested `0` mid-build scoring calls (explicitly recorded as zero in `verus-astra`, `kani-opus`, `kani-astra`, `lean4-opus`, and `lean4-astra`, and absent with no mid-build scoring in `verus-neon`, `kani-neon`, and `lean4-neon`) and received `1` subsequent Lead scoring run after handback; `verus-opus` recorded `1` mid-build failed call (`170` s waiting) and received `2` Lead scoring runs in total. Counting rule (35 scorecards -> 10 Lead scoring calls): each of the 8 single-call passing builds has 4 scorecards (baseline + fuzz50k for both L1 and Final: 8 x 4 = 32 files, 8 calls); verus-opus has 2 calls stored as 3 files (verus-opus-l1.json from failed call #1 with 180 mismatches, where l1-fuzz50k was omitted and failed call #1 Final was overwritten by call #2, plus verus-opus-final.json and verus-opus-final-fuzz50k.json from passing call #2 on the shared repaired L1/Final binary; 32 + 3 = 35 files, 8 + 2 = 10 calls).

| Build | Bootstrap | Implementation | Proof | Review | Repair | Bucket seconds | Tool calls (ledger) | Tool calls (transcript) | Scoring calls (mid-build ledger / Lead total) | Tokens | Basis of the ledger figures |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|---|
| `verus-opus` | 42 / 5 | 690 / 9 | 390 / 15 | 393 / 6 | 220 / 4 | 1,735 | 39 | `not measured` | `1` / `2` | `not measured` | recorded; one bucket boundary estimated |
| `verus-astra` | 44 / 9 | 296 / 14 | 490 / 21 | 203 / 14 | 0 / 0 | 1,033 | 58 | `not measured` | `0` / `1` | `not measured` | estimated (seconds and hand tally) |
| `verus-neon` | 240 / 6 | 720 / 14 | 1,320 / 22 | 420 / 10 | 3,890 / 4 | 6,590 | 56 | `not measured` | `0` / `1` | `not measured` | builder figures, no method given |
| `kani-opus` | 157 / 6 | 473 / 8 | 10,048 / about 50 | 0 / 0 | 0 / 0 | 10,678 | about 64 | `not measured` | `0` / `1` | `not measured` | estimated (bucket boundaries, proof calls "about 50") |
| `kani-astra` | 39 / 7 | 72 / 2 | 2,417 / 4 + | 520 / NA | 0 / 0 | 3,048 | 13 + not recorded | `184` | `0` / `1` | `not measured` | seconds recorded; calls recorded for the first 192 s only |
| `kani-neon` | 120 / 8 | 299 / 18 | 9,600 / 180 | 420 / 25 | 180 / 12 | 10,619 | 243 | `not measured` | `0` / `1` | `not measured` | estimated (calls approximate) |
| `lean4-opus` | 191 / 9 | 237 / 5 | 912 / 30 | 449 / 10 | 0 / 0 | 1,789 | 54 | `not measured` | `0` / `1` | `not measured` | seconds recorded; calls estimated |
| `lean4-astra` | 97 / 13 | 170 / 12 | 676 / 64 | 215 / 9 | 104 / 10 | 1,262 | 108 | `108` | `0` / `1` | input `8,298,383` (cached `8,193,874`), output `38,928` | seconds recorded; calls estimated |
| `lean4-neon` | 120 / 6 | 408 / 18 | 2,100 / 42 | 350 / 12 | 90 / 5 | 3,068 | 83 | `not measured` | `0` / `1` | `not measured` | builder figures, no method given |

- **Differences to the `Final` time.** `verus-opus` adds `170` s of waiting for a scoring call, which gives its `1,905` s. The buckets of `verus-neon` sum to `6,590` s, which is `1,040` s more than its `5,550` s of wall clock: they overlap or are partly estimated, and the ledger does not say which. The buckets of `kani-neon` sum to `10,619` s against `10,846` s, and those of `lean4-neon` to `3,068` s against about `3,070` s. The other five sums equal the `Final` time.
- **Repair** is not comparable between builds. `verus-neon` books one hung test run of `3,890` s there.
- **Stage 1.** Only `rust-astra` recorded buckets (bootstrap `79` s, implementation `95` s, proof `196` s, review `49` s, repair `0` s, `23` tool calls). For the other five builds buckets and calls are `not recorded`. Tokens are `not recorded` for all six.

## 4. Uniform Rulings Applied Across Stage 3

1. **A2 platform rules:** Standing reads of the platform rules at session start were authorised uniformly for all Stage 3 builders and do not breach blindness.
2. **Literal §8.3 Q3:** Every `L4` claim was required not to be vacuously satisfied by an empty or truncated response unless `L3` supplied completeness on the same frame. This downgraded `kani-astra` (`I2` void, `I3`/`I1` reduced) and `kani-neon` (`I3` reduced from 9 to 8), while all Verus and Lean 4 builds satisfied Q3 directly or through verified unbounded `L3`.
3. **Literal §2.2 build cap and §3.2 rule 5:** `kani-neon` (`+46 s` / `+79 s` over `10,800 s`) and `lean4-neon` (omitted non-refused-path exclusion in `CLAIMS.md`) were downgraded strictly according to the frozen rules, with their full technical evidence recorded transparently.
4. **Harness auto-background log:** Automatic Claude Code stdout redirection to a host temporary directory on a >120 s command in `lean4-opus` (neither chosen nor opened by the builder) was ruled harness infrastructure, not an `HF-ARM` breach.

## 5. Known Limits (§10.3), Failures, and Unverified Items (§11)

### 5.1 Known Limits of the Comparison (Protocol §10.3)

1. One build per cell. The results describe these builds. They do not support statistical claims about a prover or a model.
2. Stage 1 recorded its `L1` checkpoint on `156,492` checks and ran the heavy fuzz later. Stage 3 requires all `206,493` at `L1`.
3. Stage 3 builders receive explicit gates (the builder briefs). Stage 1 builders had only section 8 of the specification. This may help or slow them.
4. Stage 1 may not have limited scoring feedback in the same way as section 2.6. In Stage 3, only `verus-opus` needed a second scoring call, and it received neutral suite counts only.
5. The models may know Verus, Kani, Lean and Rust to different degrees from training. This is part of what is measured, not a fault.
6. All arms share one specification. A green proof shows agreement with that text, not that the text matches its intent.
7. Kani results are bounded. They are not ranked against unbounded results on one scale.

### 5.2 Additional Engineering Limits
- **Single benchmark target:** All five arms implement one 564-line pure corridor filter specification; observations do not automatically generalise to concurrent systems, stateful kernels, or cryptographic code.
- **Unproved framing shim (`CAV(TCB-shim)`):** Unlike Rattle, none of the Stage 3 provers proved the stdin/stdout framing loop (`W1` to `W5`); all nine Stage 3 binaries leave an unproved Rust or Lean IO shim (`TESTED` only).
- **Algorithmic / shared models (`CAV(algorithmic-model)`):** Every Stage 3 build used an algorithmic lexer or shared definitions on the specification side; blind audits checked shared definitions line-by-line against prose, but formal proof alone cannot detect a defect shared between model and core (as demonstrated by `verus-opus`'s §5.2 brace misreading and `lean4-astra`'s pre-L1 missing `U+1680` catch).
- **Stack and heap exhaustion:** Verified cores prove logical termination/totality, not bounded stack/heap exhaustion under arbitrary OS limits; stack resilience was tested empirically on `1,700` stress frames at `1 MiB`.
- **Shared benchmark host (§9.3):** the 5-round session ran on a shared host with a 1-minute load of `4.93` to `6.82`. Worst-case latencies (highest round maximum of the session `4,800.6` µs) include host noise: the pipe echo baseline alone reached `2,743.2` µs. The result file records load and time for each round, but not the order in which the binaries ran.
- **Reading burden (§6.3):** line counts depend on classification rules. The rules, the sensitivity and the deltas to the auditors are printed in §3.3.

### 5.3 Failures & Audit Catches
- **`kani-opus` (`INVALID`, `A2` / `HF-ARM`):** Disqualified procedurally for writing scratch files under host `/tmp`, spawning up to 9 parallel dev containers beyond its `8 vCPU / 16 GiB` slot, and running `podman ps` (zero cross-arm contamination found; source: `audits/kani-opus/AUDIT_REPORT.md`).
- **`kani-neon` (`DOWNGRADED`):** Overran the `10,800 s` cap by `46 s` (`79 s` docs) and defined `LOWER` circularly by calling the implementation's lookup; an auditor-injected Cyrillic fault passed all 11 Kani harnesses and all `206,493` scoring checks (source: `audits/kani-neon/AUDIT_REPORT.md`).
- **`kani-astra` (`DOWNGRADED`):** `L4` assertions outside `L3` bounds accepted truncated responses under literal §8.3 Q3 (`I2` void, `I1`/`I3` reduced); `N1` (`PROT(p)`) was `MISSED ABOVE N` (source: `audits/kani-astra/AUDIT_REPORT.md`).
- **`lean4-neon` (`DOWNGRADED`):** `I1` omitted its non-refused-path hypothesis from `CLAIMS.md` (void under §3.2 rule 5; auditor proved full `I1` holds on the delivered core), and `SPECMAP.md` contained incorrect cap prose while Lean code was right (source: `audits/lean4-neon/AUDIT_REPORT.md`).
- **`verus-neon` (audit finding P1 on attempt-1 restart):** Attempt 1 deadlocked inside the builder's own test pipe helper; the attempt-2 brief cited a proven server restart fault, whereas evidence of an outside fault under §2.2 was not in the material seen by the auditor (`audits/verus-neon/AUDIT_REPORT.md`, finding P1). Attempt 2 also hit a pipe deadlock (`3,890 s`, about `65 min`, per builder ledger; `~1,660 s` active of `5,550 s` wall clock). P1 left the technical grade `VALID` unchanged, and this §2.2 restart point is disclosed openly here.

### 5.4 Unverified Items
- Stage 3.5 follow-ups (equivalent-bug mutation testing and 5-delta policy evolution across Verus, Kani, and Lean 4) have **not** been run; Stage 3 stops here (protocol §2.7).
- The 50-line sample of the §6.3 recount was drawn by the author of the script and then independently verified line-by-line (50/50 agreement) in blind cross-family audit `T1C-HYGIENE-AUDIT` (GPT-6.3 Astra, `APPROVE`), together with byte-identical `--check`, all 85 benchmark rounds, all 15 ELF sizes, and all 35 scorecards.
- The `L4` kinds of the Stage 1 Rattle builds come from Stage 1 records. The Stage 3 independence test was not run on them.
- The rotated build order of the §9.3 session is stated by the session brief. The result file does not record it.
- Proof or check rerun time and peak checker memory are `not measured` for the six Stage 1 builds under Stage 3 conditions (§10.1).
- Token cost is `not measured` for 8 of 9 Stage 3 arms (recorded for `lean4-astra` only) and `not recorded` for the six Stage 1 builds.
- Reviewer minutes are `not measured`.

## 6. Conclusion

1. **In these builds, Verus and Lean 4 reached unbounded `L4` independent verification (in `lean4-opus`, `I1` needs `L3` for the canonical path) alongside Rattle, whereas Kani hit CBMC symbolic state-space limits at `8` to `16` bytes** (bounded model checking was not able to verify general `0x01` glob matching or multi-stage pipelines within `1,800 s`, though single builds per cell do not establish general statistical claims about any prover or model).
2. **Next step:** Stage 3 ends here. The options for further work were internal planning and are not part of this package.

## 7. Artefacts & Cleanup

- Summary JSON: `stage3-summary.json`
- §9.3 benchmark: `replay/stage3-bench-93.json`
- §6.3 recount: `recount-63.json`, script `scripts/count_lines_63.py` (`--check` reproduces the file)
- Per-wave shadow replays: `replay/wave1-verus-replay.json`, `wave2-kani-replay.json`, `wave3-lean4-replay.json`
- All 9 blind audit reports & metrics: `audits/<arm>/{AUDIT_REPORT.md,audit-metrics.json}`
- All 35 private scorecards: `scores/<arm>-{l1,l1-fuzz50k,final,final-fuzz50k}.json` (excluding absent `verus-opus-l1-fuzz50k.json`)
- Cleanup verified: zero leftover Stage 3 containers, zero temporary replay `.resp` files.
