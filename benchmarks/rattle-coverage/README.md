# Benchmark results in the rattle-coverage format

The mutation results of [Stage 1.5](../rattle-stage1-followups/README.md) and two replay cases of [Stage 2](../rattle-stage2/README.md), written as [rattle-coverage](https://github.com/saromanov/rattle-coverage) v0.4 reports. AI agents wrote the exporter and ran the checks. This follows the discussion in [anthropics/rattle#355](https://github.com/anthropics/rattle/issues/355).

| Path | Content |
|---|---|
| `reports/mutations/` | One report for each Rattle build, 12 planted bugs each |
| `reports/replay/` | Two harmless commands before and after rule change D4, with witnesses |
| `reports/replay/counts-draft.json` | An idea for replay totals. Not part of v0.4 |
| `evidence/kernel-check.*.antt` | The unchanged specification evaluated on the input that shows each bug |
| `evidence/d3-d4-builds.json` | Offline rebuild of both replay builds, proofs included, 24 December 2026 |
| `evidence/m12-repair.*` | Bug M12 with a proof-only repair, and the rerun of 24 December 2026 |
| `reach.py` | Counts how often replayed requests reach a rule change, and how often it changes the answer |
| `export.py` | Writes `reports/mutations/` and `reports/replay/` from the published data |
| `always-clause.patch` | Prototype for rattle-coverage `7d71892`: reads `always` clauses |

## What the reports show

| Build | Rejected | `contract_violation` | `verified_after_repair` | No follow-up |
|---|---:|---:|---:|---:|
| `rattle-opus` | 12 of 12 | 11 | 0 | 1 |
| `rattle-astra` | 12 of 12 | 11 | 0 | 1 |
| `rattle-neon` | 12 of 12 | 7 | 1 | 4 |

- **`contract_violation`** rests on two halves. The kernel check evaluates the unchanged specification on an input, and the mutant gives another answer, recorded per bug in [`mutation-results.json`](../rattle-stage1-followups/scores/mutation-results.json). For 26 of the 29 the input is the same request in both halves. For M05 to M07 of `rattle-neon` the kernel check covers only the exact contract of the changed helper: `tokenize_glob` for [M05](../rattle-stage1-followups/mutations/patches/rattle-neon/M05.patch) and [M06](../rattle-stage1-followups/mutations/patches/rattle-neon/M06.patch), `lower_u16` for [M07](../rattle-stage1-followups/mutations/patches/rattle-neon/M07.patch).
- **No follow-up** means that the judgement rests on reading the specification, which the format does not count as evidence.
- **M12** was chosen to probe a known gap, so it is not a neutral sample.
- **Replay:** both commands are allowed after rule changes D1 to D3 and refused after D4. Both builds verify. A revision such as `36a683e7...+D1-D4` means that commit with the published patches applied.

## Reached and changed

| Rule change | Cases | Reached | Changed |
|---|---:|---:|---:|
| D3 control bytes | 6,474 commands | 0 | 0 |
| D4 raw secret hit | 6,474 commands | 866 | 111 |
| D5 server deny first | 7,611 path requests | 39 | 0 |

A request reaches a rule change when it passes validation and meets the condition of that rule, whether or not the answer changes. D3 and D5 both changed nothing. Only D5 was put to the test, 39 times. Of the 111 changes by D4, 16 turn an allowed command into a refusal, out of 1,748 allowed. The recorded commands are private, so only these totals are published. The path requests use partly invented policies. `reach.py` runs on any frame file, for example the synthetic one that `synthetic-reproducers.py --write-frames` writes.

## Check it

With Bash, jq, Python `jsonschema` and a checkout of rattle-coverage at `7d71892` in `$RC`:

```sh
for f in reports/mutations/*.json reports/replay/{before,after}.json; do
  python3 -m jsonschema -i "$f" "$RC/report.schema.json" && jq -e -f "$RC/scripts/check.jq" "$f" && "$RC/scripts/witness" check "$f"
done
for c in url-query search-pattern; do
  "$RC/scripts/witness" compare "reports/replay/before-$c.json" "reports/replay/after-$c.json"
done
```

Each comparison prints `{"comparable": true, "before": "match", "after": "mismatch"}`.

To write the mutation reports again, run `python3 export.py ../.. OUTPUT_DIR`. The replay cases also need the two `rattle-neon` binaries, built as in [Stage 1.5](../rattle-stage1-followups/README.md#replay-d1-to-d5).

To repeat M12, copy `../rattle-stage1/arms/rattle-neon/stage1_gate/` into a Rattle checkout as in [Stage 1](../rattle-stage1/README.md#rattle-builds), apply `evidence/m12-repair.diff` with `patch -p1` inside it and build. The build passes with the bug in place.
