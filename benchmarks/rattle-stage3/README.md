# Rattle corridor, Stage 3

The filter of the [Stage 1 benchmark](../rattle-stage1/README.md), built nine more times from the same [frozen specification](../../docs/rattle-stage1-spec.md): by three model families, each with three provers.

* **[Verus](https://github.com/verus-lang/verus)** `0.2026.12.20.7c69201`: Rust with deductive proofs.
* **[Kani](https://github.com/model-checking/kani)** `0.68.0`: Rust with bounded model checking.
* **[Lean 4](https://github.com/leanprover/lean4)** `4.37.1`: Lean with kernel checked proofs, standard library only.

The report compares them with the six Stage 1 builds in Rust and [Rattle](https://github.com/anthropics/rattle). Results and limits are in [STAGE3_FINAL_REPORT.md](STAGE3_FINAL_REPORT.md).

Everything here is a benchmark artefact. The gateway does not run any of it.

Compiled binaries, checkpoints, prover logs (`verify.log`, `verify.json`) and other build output are not included. The audits, the inventories and some builder documents refer to them.

**The replay frames are private and withheld.** They derive from recorded SSH traffic of a private network and can contain real commands, paths and host details. Only counts, timings and the SHA-256 values of the frame and response files are published. The replay and latency results can therefore not be recomputed from this package.

## Layout

| Path | Content |
|---|---|
| [`STAGE3_FINAL_REPORT.md`](STAGE3_FINAL_REPORT.md), `stage3-summary.json` | Results of all 15 builds |
| [`STAGE3_PROTOCOL.md`](STAGE3_PROTOCOL.md) | Rules, gates, grades and audit method, frozen before the first build |
| `STAGE3_BUILDER_{VERUS,KANI,LEAN4}.md` | The brief that each builder received |
| `PIN_MANIFEST.json` | Pinned versions, hashes, limits and evidence commands |
| `arms/<build>/` | Sources, proofs, tests and scripts of the nine builds, with each builder's own documents: `BUILD.md`, `CLAIMS.md`, `SPECMAP.md`, `TCB.md`, `LEDGER.tsv`, `INVENTORY.tsv`, `LINES.tsv` and, for Kani, `BOUNDS.tsv` |
| `audits/<build>/` | `AUDIT_REPORT.md` and `audit-metrics.json` of each blind audit, by a model of another family |
| `scores/` | 35 scorecards of the evaluation harness |
| `replay/stage3-bench-93.json` | The performance session of protocol section 9.3, with 17 binaries |
| `replay/wave{1,2,3}-*-replay.json` | Shadow replay of each wave against the Go reference |
| `recount-63.json`, `scripts/count_lines_63.py` | Line counts of all 15 builds, and the script that made them |

Build names are `verus`, `kani` or `lean4`, followed by `opus` (`claude-opus-5-6`), `astra` (`gpt-6.3-astra`) or `neon` (`gemini-4-neon`). The protocol writes `lean-` for `lean4-`. "Lead" is the agent that ran the stage. Labels such as `T2D-KANI-REPLAY` name steps of the work.

The builder documents state what each builder claimed. The audits correct some of these claims, so read both: `kani-neon`, for example, claims an independent proof of `LOWER` that its audit voids.

## Pin manifest

| Entry | Content |
|---|---|
| `protocol` | SHA-256 of the protocol and the three briefs, as issued |
| `resource_limits` | 8 vCPU, 16 GiB and 10,800 s for each build, and the verifier timeouts |
| `fixtures` | SHA-256 of the specification, the Unicode table, the harness and its inputs |
| `stage2_replay_frame_hashes` | Size and SHA-256 of the withheld frame files |
| `waves` | For each prover: versions, source commit, base image, tool hashes and the exact evidence commands |

The pinned `vectors.jsonl.gz` and `divergences.jsonl` are the corpus as it was before publication. The [public corpus](../../internal/gate/testdata/golden) replaces deployment names with fictional examples, so its hashes differ while the check counts are the same.

## Reproduce

All commands start in `benchmarks/rattle-stage3` and need Python 3.11 or later, standard library only.

### Check the scorecards

```sh
python3 - <<'EOF'
import glob, json
for path in sorted(glob.glob('scores/*.json')):
    card = json.load(open(path))
    cases = sum(s['cases'] for s in card['suites'])
    passed = sum(s['passed'] for s in card['suites'])
    print(f"{path[7:-5]:28} {passed:7} of {cases:7} {'pass' if card['pass'] else 'FAIL'}")
EOF
```

34 cards pass. `verus-opus-l1` fails with 156,312 of 156,492: it records the first scoring call of that build, before its repair. No heavy fuzz run was made on that binary, so there are 35 cards and not 36.

### Recount the lines

The script reads the sources in `arms/` and in the Stage 1 package. The nine Stage 3 builds:

```sh
python3 scripts/count_lines_63.py --stage3-dir arms --build \
    verus-opus verus-astra verus-neon kani-opus kani-astra kani-neon lean4-opus lean4-astra lean4-neon
```

Every row ends with `same`, each build ends with `complete entry identical`, and the exit code is 0. The comparison covers every number and every file hash of the build in `recount-63.json`.

The Stage 1 builds `rust-opus`, `rust-astra`, `rust-neon`, `rattle-astra` and `rattle-neon` give the same result. `rattle-opus` does not: its test scripts were not published, so its `Tests` row is `DIFFERENT` and the exit code is 1. For the same reason `--check`, which compares all 15 builds at once, fails on the published sources.

### Verify and rebuild a Stage 3 build

Work on a copy, and add the two inputs that every builder had in the project root:

```sh
build=verus-opus
mkdir -p /tmp/rattle-stage3
cp -r "arms/$build" /tmp/rattle-stage3/
cp ../../docs/rattle-stage1-spec.md ../../docs/rattle-stage1-unicode15-lower.tsv "/tmp/rattle-stage3/$build/"
cd "/tmp/rattle-stage3/$build"
```

Then run the evidence commands of the matching brief, in a sandbox without network. The sandbox images are not published. `PIN_MANIFEST.json` names their base images, tool releases and tool hashes. Scripts are published without the executable bit (`0644`); restore it in the working copy (`find . -name '*.sh' -exec chmod +x {} +`) before running them, as wrappers such as `arms/verus-opus/evidence.sh` invoke sibling scripts directly.

For this package, all nine builds were compiled again from the published files in the original images. Each binary is byte for byte the one that was scored (`candidateSha256` in `scores/<build>-final.json`). The Verus and Lean 4 proofs were checked in the same runs. The Kani proofs and `leanchecker` were not run again.

### Score or build a filter

* The harness is public. [Stage 1](../rattle-stage1/README.md#run-the-harness) describes how to build it and how to run the 206,493 checks on any filter.
* The [Stage 2 replay runner](../rattle-stage2/README.md#run-the-replay-runner) works on any filter, with synthetic frames.
* To repeat the experiment, give a builder the specification, the Unicode table and one brief. This gives a new build, not a copy of an archived one.

## Edits made for publication

Grades, counts, hashes of builds and timings are as recorded. `STAGE3_PROTOCOL.md` is byte for byte the frozen version 1.1, with the SHA-256 that the pin manifest and the audits quote. Every `.rs` and `.lean` file is byte for byte the builder's. Builder documents keep their own wording and punctuation. The other files were changed only as follows:

| File | Edit |
|---|---|
| Briefs, `PIN_MANIFEST.json`, `audit-metrics.json`, `BUILD.md`, `TCB.md` | Identifiers and digests of the local container images replaced by `local image, not published`. The briefs therefore no longer match their pinned SHA-256; that table row is the only difference |
| `BUILD.md` of six builds, `arms/verus-astra/clean-build.sh`, `arms/lean4-opus/dev.sh` | Host paths replaced by `"$PWD"` or `arms/<build>`. `recount-63.json` holds the SHA-256 of the two scripts as published; their line counts are unchanged |
| `PIN_MANIFEST.json`, `recount-63.json`, report | Host paths replaced by relative paths or by `<stage1>`, `<stage2>`, `<private>`, `<stage1-arms>` and `<stage3-arms>` |
| `PIN_MANIFEST.json`, `stage3-summary.json`, report | Identifier of the internal work item removed. In the manifest, one note on a failed image build shortened |
| Audits, `stage3-summary.json`, report, `BUILD.md` and `LEDGER.tsv` | The name of an internal rule set, its tools and its revision replaced by `platform rules`, in square brackets inside quotations and builder documents. The builders were allowed to read these rules at session start. The name of an internal task tracker replaced |
| `scores/verus-opus-l1.json` | The 30 printed failing samples removed, because some come from the corpus before publication. All counts are kept |
| Report | Section 6 cut to its conclusion: the internal options for further work are left out. Statements on the publication status removed, and the label of the Go reference row reworded. References to a superseded benchmark record, which is not published, adjusted (also in `stage3-summary.json`) |
| `scripts/count_lines_63.py` | Source directories are arguments instead of fixed paths, and `--build` was added. The counting rules are unchanged: on the original sources the script reproduces `recount-63.json`, apart from the two script hashes above |
| Some JSON files outside `arms/` | Newline added at the end of the file |

Copies of the specification, the Unicode table and the briefs were left out of `arms/`, as were duplicates, build output and the unclaimed `arms/kani-opus/over_limit_full/` archive (the relative link to it in `arms/kani-opus/CLAIMS.md` therefore does not resolve inside this repository). The report also mentions a later check of the figures, `T1C-HYGIENE-AUDIT`. Its record is not included.
