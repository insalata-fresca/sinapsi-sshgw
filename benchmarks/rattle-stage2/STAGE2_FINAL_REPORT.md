# Stage 2 final report: offline shadow replay and Maraca evaluation

* **Date:** 22 December 2026 (UTC)
* **Baseline:** the six [Stage 1](../rattle-stage1/STAGE1_FINAL_REPORT.md) builds (D0) and the same six builds after the [Stage 1.5](../rattle-stage1-followups/STAGE15_FINAL_REPORT.md) rule changes D1 to D5 (D5).
* **Scope:** two evaluations, both run offline in containers without network. No build enforced anything, and the running gateway was not changed.
* **Track A, shadow replay of recorded SSH traffic:** [report](track-a/SHADOW_REPLAY_REPORT.md) and [metrics](track-a/replay-metrics.json). Run by `claude-opus-5-6`, audited blind by `gpt-6.3-astra`.
* **Track B, evaluation of [`apenugon/maraca`](https://github.com/apenugon/maraca):** [report](track-b/MARACA_EVAL_REPORT.md) and [metrics](track-b/maraca-metrics.json). Run by `gpt-6.3-astra`, audited blind by `claude-opus-5-6`.
* **Status of the builds:** benchmark artefacts. The gateway does not run them.

## Summary

1. **All six D0 builds matched the Go reference on real traffic:** 0 divergences in 123,354 comparisons, and no crash or abort in any of the twelve builds.
2. **Real traffic exposed a gap that the proofs could not.** Rule change D4 refuses 16 of the 1,748 read commands that D0 allows (0.9%), all of them harmless. All six D5 builds implement D4 as specified, and every proof and test stayed green.
3. **Maraca v0.1.3 did not detect a weak contract** in the three questions tested with its built-in checks. Couplet, the separate checker that targets this kind of gap, was not tested.

## Track A: shadow replay

### Agreement

* The replay set holds 6,474 unique commands and 2,537 paths. Of the paths, 68 are real file read inputs and the rest are path tokens taken from commands.
* They give **20,559 real frames per build**: 7,611 path, 6,474 lexer and 6,474 aggregation frames. A further 1,700 stress frames per build were derived by joining real inputs up to and beyond the caps.
* All six D0 builds, three in Rust and three in Rattle, returned the same bytes as the Go reference on every real and every stress frame.

### Stability

* There were 0 crashes, 0 non-zero exits and 0 stderr bytes across the six D0 and six D5 builds.
* The 20,559 real frames ran at the default 8 MiB stack. The 1 MiB stack limit was applied to the **derived stress frames only**, with bodies of up to 43,635 bytes.
* Peak resident memory over seven passes was 276 KiB for `rattle-astra`, 300 KiB for `rattle-neon`, 784 to 1,556 KiB for the Rust builds, 2,636 KiB for `rattle-opus` and 9,380 KiB for the Go reference.

### Latency (D0, full round trip over pipes, shared host)

| | Rust | Rattle | Go reference |
|---|---:|---:|---:|
| Path policy, median µs | 35.7 to 41.9 | 123.6 to 169.7 | 69.4 |
| Lexer and aggregation, median µs | 8.4 to 9.4 | 10.0 to 14.5 | 17.6 to 17.7 |
| Streaming, frames per second | 50,511 to 58,627 | 14,823 to 18,374 | 28,906 |

A pipe echo alone reaches 543,802 frames per second. Against the same model's Rust build, the Rattle median for path policy is 3.2 to 4.8 times as long.

### Recorded verdicts

* A digest of the full command matched 1,638 recorded events to their untruncated text. 1,550 agree with the replay and 88 differ.
* Older gate revisions, from before 19 December, explain 79 of the 88. The other 9 date from the shadow period and remain unexplained.
* After the last mismatch, 471 of 471 events agree.
* Audit strings alone are not enough for a replay: 76 were truncated and 81 redacted at source.

### Specification against intent: D4

[D4](../rattle-stage1-followups/evolution/deltas/D4.md) makes the raw secret hit decisive. The caller computes that flag with a detector that ignores quotes and was written to refine a refusal, not to decide one.

* All six D5 builds changed the same 200 frames: 111 command frames and 89 path frames.
* D4 turned 16 allowed read commands into refusals. All 16 are false positives, raised by a wildcard character such as `?` or `[` in a URL query or a search pattern.
* Two synthetic commands reproduce it: `curl -fsS 'http://demo.invalid/items?page=1'` and `cat /demo/log | grep -E '^/demo/[a-z]+' | head -5`.

## Track B: Maraca

Maraca is an independent toolchain and package manager for Rattle, licensed under Apache-2.0. The version evaluated is v0.1.3 at commit [`8a98421a`](https://github.com/apenugon/maraca/tree/8a98421a6e18f0b3a24fbfed9b8015ab0cfb5693). The findings describe that commit on three sets of sources and may not hold for later versions.

### Source inspection

All 166 dependencies come from crates.io. There is no repository build script, and the static review found no covert telemetry or malicious behaviour. Maraca was built from source with `--frozen`. All 201 measured invocations ran without network, against a locally bootstrapped Rattle selected with `MARACA_RATTLE_DIR`.

### Can it detect a weak contract?

**No, for the three questions tested with the built-in checks:** `audit`, `shake --mutate`, `shake --recheck-core` and `diff`.

> **Couplet was not tested.** Couplet is a separate third-party contract uniqueness checker. `shake` runs it by default when it is installed, and JSON output does not report that it was skipped. Couplet targets contracts that admit more than one result, which is the form of the M12 gap. It was not installed or inspected, so its behaviour on M12 is unknown.

* **`rattle-neon`, M12:** the wrapper contract permits exit 2 at a clean end of input. With the proof repaired around that bug, the binary passed `shake --mutate` with exit 0. Maraca generated 0 mutants for the wrapper, because it mutates public functions with postconditions and the entry point is private. `diff` raised 0 flags against D0.
* **`rattle-opus`, W4 and L4:** neither the flush ordering gap nor the reliance of L4 on L3 semantics received a diagnostic.
* **`rattle-astra`, glob:** the specification mirrors the algorithm of the implementation. This was not flagged.

### Observations that may help upstream

* **Kill classification.** Maraca reported 138 of 138 library mutants killed over 29 runs. A control with an empty toolchain directory also reported 9 of 9 kills, in 6.3 ms, because any error counts as a kill. The 138 kills therefore cannot be separated from infrastructure failures. Recording the reason for each kill and running an unmutated baseline would settle this.
* **Named clauses.** The strength grader does not recognise `ensures value { ... }`, a valid Rattle form, and reports such contracts as missing.
* **Textual diff.** Adding one comment line to a specification trips `diff --fail-on-weakening`.
* **Kernel recheck.** All 42 `--recheck-core` runs stopped at input validation: Maraca passes a single `.oantt` file where the pinned `antt-core` accepts a directory, a core text or an archive. No independent kernel result was obtained.
* **Binary reproducibility.** Native builds of `rattle-astra` and `rattle-neon` equal the Bazel builds byte for byte. Both `rattle-opus` builds differ. The manifest does not reproduce the complete Bazel configuration of that arm, but the cause was not isolated.

## Takeaway

* **Replaying real traffic finds what proofs of the specification cannot:** places where the specification itself misses its intent.
* **Maraca is useful for repeatable native proof builds, public API inventory and spotting specification changes.** Its built-in checks do not replace a blind contract review or executable witnesses.

## Limits

* The traffic comes from cooperating agents of one operator, not from attackers. It holds only 68 distinct real file read paths, and the rule changes D3 and D5 affected no frame.
* Agreement with the Go reference shows equivalence, not that the shared policy is right.
* Latency was measured on a shared, busy host. Small differences are not meaningful.
* The recorded traffic is private and not published, so the Track A totals cannot be recomputed from this package. The synthetic reproducers and the replay runner can be run by anyone.
