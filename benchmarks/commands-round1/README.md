# Commands, round 1

One small module, built twelve times: by three models (Claude Opus 5.6, GPT-6.3 Astra, Gemini 4 Neon) in four languages (Go, Rust, [Blood](https://github.com/anomalyco/blood) `v0.0.20`, [Rattle](https://github.com/anthropics/rattle)), from one [frozen specification](commands-spec.md). The module reads a table of invented commands and a pipeline, and says for each command whether it only reads, writes, is forbidden or is unknown.

**All twelve programs passed all 606,017 scored questions. What is known about them still differs a lot.** 32 mistakes were planted in each build, and the proofs of the three Rattle builds were audited. All three pass the same proof checker, but of the 32 planted mistakes the proofs noticed 8 (Astra), 20 (Gemini) and 31 (Opus). For Opus the checker refused all 32, but one refusal is inconclusive. The results and their limits are in [REPORT-round1.md](REPORT-round1.md).

**Read the results with these limits:**

* There is one build for each pair of model and language. This does not rank languages or models.
* The expected answers come from one reference by one author.
* The machine was shared. No time or speed in any file here counts as a measurement.

Everything here is a benchmark artefact. The gateway in this repository does not run any of it.

## Layout

| Path | Content |
|---|---|
| [`REPORT-round1.md`](REPORT-round1.md) | Results |
| [`commands-spec.md`](commands-spec.md) | The frozen specification, SHA-256 `b70a91b60704e18c077020696f7c3c552011d05f8159c24ba7c66e89b55159a4` |
| [`packet/`](packet/README.md) | The order that each builder received, and the container |
| `builds/<language>-<model>/` | Sources, proofs and tests of the twelve builds, each with its builder's `REPORT.md` |
| [`reference/`](reference/README.md) | The reference program with the questions and the scoring |
| [`planted/`](planted/README.md) | The two lists of planted mistakes, every change as a diff, and the results |
| `audits/` | One audit of the proofs for each Rattle build: `rattle-astra` by Claude Opus 5.6, `rattle-opus` and `rattle-gemini` by GPT-6.3 Astra |
| [`results/`](results/README.md) | Scores, checksums of the twelve programs and the line counter |

"Lead" is the AI agent that ran the round. "By hand" and "manual" in the reports and audits describe work of AI agents, too. The builders' reports state what each builder claimed. The audits correct some of these claims, so read both.

## Rebuild a program

Copy a build to an empty directory, add the specification (some tests read it), and make the scripts executable:

```sh
cp -r builds/go-opus /tmp/go-opus && cp commands-spec.md /tmp/go-opus/ && cd /tmp/go-opus
chmod +x *.sh
```

Then run `./build.sh` or `./check.sh` in the container of the language, see [`packet/README.md`](packet/README.md). The program is `out/commands`. Compare its SHA-256 with [`results/SHA256SUMS`](results/SHA256SUMS).

**What was repeated for this package,** on 26 December 2026, from the files here and in the images of the round:

| Repeated | Result |
|---|---|
| The nine builds in Go, Rust and Blood | byte for byte the programs that were scored |
| The tests of the reference, and a short scoring of `go-opus` (`-n 5000`) | pass |
| All 392 diffs in `planted/`, applied to their builds without building them | each one applies |
| The line counts for programs and tests | the same as in the report |

**Not repeated from this package:** the builds in Rattle, the full scoring, the builders' own checks, the planted mistakes and the audits. Each audit of a Rattle build rebuilt its program and got the same file, byte for byte.

## Edits made for publication

Recorded results and hashes are unchanged. Two line counts of tests and the count of mistakes noticed by the proof of `rattle-opus` were corrected. These are the changes:

| File | Edit |
|---|---|
| `REPORT-round1.md` | The table of times, a note on the draft and the names of unpublished files left out. Corrected: B14 in `rattle-opus` counts as inconclusive (31 instead of 32 noticed by the proof), test lines of `rust-opus` (2,113 before) and `rust-gemini` (2,194 before), the description of the 11,250 extra questions. Added: the invariant in the three stalling trials, and what the line count leaves out |
| `builds/rust-opus/REPORT.md` | Two lines shortened: names of internal tools |
| `builds/rattle-gemini/REPORT.md` | One long dash replaced |
| `builds/rust-gemini/tests/properties.rs`, `builds/blood-astra/tests/generated.py`, `builds/blood-gemini/core/src/prop_tests.blood` | Wording of one comment each, in test files only |
| `audits/rattle-opus.md` | One sentence on internal rules left out. The comparison with the English text was called human, it was made by the auditor, GPT-6.3 Astra |
| `audits/rattle-astra.md` | Paths of unpublished tools and logs replaced |
| `planted/PLANTED_BUGS_HARD.md` | A host path and the name of a file replaced |
| `results/position-mutants.txt` | Two last lines of terminal output removed |
| `results/loc.py` | Finds the builds in this directory. One path that never existed removed. Two paths of test code added: `tests/common/` of `rust-gemini` and `mutants/` of `rust-opus` |
| The `README.md` files and `results/SHA256SUMS` | Written for this package |

**Left out:** the programs themselves, raw logs, time ledgers, checkpoints, the script `run` that started the containers, and copies of the languages' own documents. Reports and audits mention some of these files. The Blood builds need `pkg/verify` from the Blood release, which is not included.
