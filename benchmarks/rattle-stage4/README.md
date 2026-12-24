# Blood corridor, Stage 4

The filter of the [Stage 1 benchmark](../rattle-stage1/README.md), built three more times from the same [frozen specification](../../docs/rattle-stage1-spec.md), this time in [Blood](https://github.com/anomalyco/blood) `v0.0.20`, a new systems language with ownership, declared capabilities and contracts that are checked at run time. Three model families wrote one build each. Then the 12 bugs of [Stage 1.5](../rattle-stage1-followups/README.md) were planted in every build.

**One planted bug got through, and it is worth a look** if you maintain Blood or rely on property tests: an exhaustive model, a contract and a property all covered the broken rule, and all three passed. [What happened, why, and how to repeat it](STAGE4_FINAL_REPORT.md#3-the-bug-that-got-through).

**Read the results with these limits:**

* Blood `v0.0.20` is an early pre-alpha, and its ownership checker has known gaps.
* Its contracts are run-time checks and its property tests are samples. Nothing here is a proof.
* There is one build for each model. This does not rank a language or a model.

All results are in [STAGE4_FINAL_REPORT.md](STAGE4_FINAL_REPORT.md). Everything here is a benchmark artefact. The gateway in this repository does not run any of it.

## Layout

| Path | Content |
|---|---|
| [`STAGE4_FINAL_REPORT.md`](STAGE4_FINAL_REPORT.md), `stage4-summary.json` | Results |
| [`STAGE4_BLOOD_PROTOCOL.md`](STAGE4_BLOOD_PROTOCOL.md) | Rules, gates and audit method, fixed before the first build |
| [`STAGE4_BUILDER_BLOOD.md`](STAGE4_BUILDER_BLOOD.md) | The brief that each builder received |
| `PIN_MANIFEST.json` | Versions, hashes and limits |
| `Containerfile` | A sandbox with the public compiler, to repeat the work |
| `arms/<build>/` | Sources and tests of the three builds, with each builder's own documents |
| `mutations/patches/<build>/M01.patch` to `M12.patch` | The planted bugs |
| `mutations/mutation-matrix.json`, `mutations/supplementary.json` | Result of all 36 cells, and the extra probes of report section 3 and 4 |
| `mutations/run_matrix.py`, `mutations/strip_contracts.py` | Repeat any cell and compare it with the recorded result |
| `mutations/escape/` | Changes to the `blood-neon` tests that show why `M02` got through |
| `audits/<build>/`, `audits/mutations/` | Audit of each build, and the six audit rounds on the planted bugs |
| `scores/` | 12 scorecards of the evaluation harness |
| `replay/` | Speed test, replay results and check times |
| `recount-blood-63.json`, `scripts/count_lines_blood_63.py` | Line counts, and the script that made them |

Build names are `blood-opus` (`claude-opus-5-6`), `blood-astra` (`gpt-6.3-astra`) and `blood-neon` (`gemini-4-neon`). "Lead" is the agent that ran the stage. In the audits of the planted bugs, "classifier" is the script that sorts the results of the mutants. It has nothing to do with the command classes of the filter.

The builder documents state what each builder claimed. The audits correct some of these claims, so read both. `ASSURANCE.md` of `blood-neon`, for example, counts 26 functions with contracts and 9 properties. There are 28 and 10.

**The replay frames are private and withheld,** as in Stages 2 and 3. They derive from recorded SSH traffic of a private network. Only counts, timings and hashes are published, so the replay and speed results cannot be recomputed from this package.

## Repeat the work

Build the sandbox once. This step needs the network, everything after it does not. Start in this directory:

```sh
podman build -t blood-stage4 -f Containerfile .
```

The image takes about 1 GB. If the build cannot set up a network of its own, add `--network=host` to this command.

Then open a shell in it from the repository root, with the network off:

```sh
cd ../..
podman run --rm -it --network=none -v "$PWD:/repo:ro" blood-stage4 bash
```

The commands below run inside that shell, in `/work`. Use a new container for each part, because each part expects an empty `/work`.

### Rebuild and test a build

```sh
S4=/repo/benchmarks/rattle-stage4 arm=blood-neon       # or blood-opus, blood-astra
cp -r "$S4/arms/$arm/." . && mkdir -p pkg out && cp -r /opt/blood-src/pkg/verify pkg/
blood check
blood lint core shim
blood test core
blood test shim
blood build shim.main --release -o out/gate
sha256sum out/gate
```

| Build | Core tests | Wrapper tests | SHA-256 of `out/gate` |
|---|---:|---:|---|
| `blood-opus` | 53 | 7 | `a5a48f84d8d8bc2d50060ca29db5895cd1d8d30ceae4434e4b340de4f7031dde` |
| `blood-astra` | 28 | 6 | `297ad18eb25dd3191330bdb72ced21a7275154cad3aba140109754b00929ab24` |
| `blood-neon` | 22 | 6 | `1e3a04e607a1b5947726d431444abc8fa2ee5274d6fb5e5539df548a81d61fa2` |

### Repeat the escaped bug

Plant `M02` in `blood-neon`. All tests pass, and the last command confirms that the bug is in the binary:

```sh
S4=/repo/benchmarks/rattle-stage4
W=/repo/benchmarks/rattle-stage1-followups/mutations/witnesses.py
cp -r "$S4/arms/blood-neon/." . && mkdir -p pkg out && cp -r /opt/blood-src/pkg/verify pkg/
patch -p1 < "$S4/mutations/patches/blood-neon/M02.patch"
blood test core                                          # 22 of 22 pass
blood test shim                                          # 6 of 6 pass
blood build shim.main --release -o out/gate
python3 "$W" out/gate --mutant M02                       # 12/12: M02 is there, and no other bug
```

**The same property with more trials.** It fails at trial 1,233:

```sh
patch -p1 < "$S4/mutations/escape/i1-5000-trials.patch"
blood test core -k "I1 protected dominance"
patch -R -p1 < "$S4/mutations/escape/i1-5000-trials.patch"
```

**How much luck it takes.** This file holds three measurements: one million single trials, 200 separate runs of 500 trials, and 200 of 5,000. They pass when they give the numbers of the report, 766, 61 and 196:

```sh
cp "$S4/mutations/escape/escape_rate_tests.blood" core/
blood test core -k "escape rate" --timeout 580
rm core/escape_rate_tests.blood
```

**Neighbouring seeds repeat trials in `v0.0.20`.** This test passes, which shows that the seeds 1 and 2 share all their trials but one. Blood has changed this since, see [the report](STAGE4_FINAL_REPORT.md#35-three-notes-for-blood):

```sh
cp "$S4/mutations/escape/neighbouring_seeds_tests.blood" core/
blood test core -k "neighbouring seeds"
rm core/neighbouring_seeds_tests.blood
```

**The gap is visible without any bug.** Take `M02` out again, and let the property count its cases:

```sh
patch -R -p1 < "$S4/mutations/patches/blood-neon/M02.patch"
patch -p1 < "$S4/mutations/escape/i1-count-the-cases.patch"
blood test core -k "I1 protected dominance"              # fails without any bug: one direction was never seen
```

### Repeat the planted bugs

```sh
python3 /repo/benchmarks/rattle-stage4/mutations/run_matrix.py --arms blood-neon --cells BASE M02
python3 /repo/benchmarks/rattle-stage4/mutations/run_matrix.py
```

Without options it runs all 36 cells and the three builds without a bug, twice each: as written, and with every contract removed. With 4 CPUs on a busy machine this took 21 minutes. Each line ends with `same` when outcome, failing tests and binary hash equal the recorded ones.

### Recount the lines

From this directory, on any machine with Python 3.11 or later:

```sh
python3 scripts/count_lines_blood_63.py arms/blood-opus arms/blood-astra arms/blood-neon | grep -v arm_dir > /tmp/recount.json
grep -v arm_dir recount-blood-63.json | diff - /tmp/recount.json && echo same
```

### Score a build

The harness is public. [Stage 1](../rattle-stage1/README.md#run-the-harness) describes how to build it and how to run the 206,493 checks on any filter. The recorded scorecards used the corpus as it was before publication, so the inputs differ while the check counts are the same.

## What was repeated for this package

On 2026-12-24 the image was built from the `Containerfile` here, and the commands above ran in it without network, on a copy of this repository with this directory added:

| Repeated | Result |
|---|---|
| Compiler, `clang` and linker in the new image | the same files as in the original image, by SHA-256 |
| The three builds, with check, lint and all tests | byte for byte the binaries that were scored |
| The escaped bug, with every command of its section | as described |
| All 36 cells and the 3 builds without a bug, each with and without contracts | 39 of 39 equal the recorded matrix in outcome, failing tests and binary hash |
| The line counts | the same |

**Not repeated from this package:** the 206,493 checks with the public harness, the replay, the speed test and the audits. The first two were done on these same binaries during the stage. Other machines, other processor types and other container tools were not tried.

## Edits made for publication

Results, counts, hashes of builds and timings are as recorded. Every `.blood` file and every patch is byte for byte the original. Builder documents keep their own wording. Apart from that, only these changes were made:

| File | Edit |
|---|---|
| `STAGE4_BLOOD_PROTOCOL.md` | Identifiers of internal work items and sessions, host paths and internal reporting steps removed or shortened. The part of section 7.3 on another benchmark on the same machine reworded. Sections 9.2 and 10 no longer name studies and channels that are not public. No rule, gate or number changed |
| `STAGE4_BUILDER_BLOOD.md` | Identifier of the local container image replaced, long dashes replaced |
| `PIN_MANIFEST.json` | Host paths replaced by `<stage1>`, `<stage1.5>`, `<stage2>`, `<stage3>` and `<private>`. Image identifiers and internal references removed. The hashes of protocol and brief are those of the issued files, so the published copies do not match them |
| `BUILD.md` and `TCB.md` of `blood-neon`, `LEDGER.tsv` of `blood-astra` | Image identifier and host path replaced. The name of an internal rule set replaced by `[platform rules]` |
| `ASSURANCE.md` and `BUILD.md` of `blood-neon` | 13 long dashes replaced by colons, 12 and 1 |
| Audits | Image identifiers, links to sessions, work items and the name of the internal rule set and its tools removed or replaced, with square brackets where a sentence was reworded |
| `scores/`, `replay/`, `recount-blood-63.json`, `stage4-summary.json` | Host paths, image identifiers and internal references replaced or removed. System load cut to the three averages |
| `scripts/count_lines_blood_63.py` | One path in a comment |
| `mutations/strip_contracts.py` | Finds the line counter next to it instead of at a fixed path. The stripping is unchanged |
| `mutations/run_matrix.py`, `mutations/escape/`, `Containerfile` | Written for this package |

**Left out:** binaries, raw logs, checkpoints, the copy of `pkg/verify`, and the scripts that drove the private scoring and sorted the results. The audits of the planted bugs quote those scripts by file and line. They need the raw logs, so they would not run here. `run_matrix.py` repeats what they decided, from the sources.

## Licences

* The builds and scripts are under the [MIT licence](../../LICENSE) of this repository.
* **No Blood source is included.** `pkg/verify` and the compiler come from the Blood release (MIT, Copyright (c) 2026 Anomaly). The builds were compared line by line with the Blood source: they share short idioms, and no block of code.
* `core/fold_table.blood`, `core/lower.blood` and `core/unicode_table.blood` hold a lowercase table made from the Unicode 15 character data, Copyright (c) 1991-2026 Unicode, Inc., under the [Unicode License V3](UNICODE-LICENSE.txt).
