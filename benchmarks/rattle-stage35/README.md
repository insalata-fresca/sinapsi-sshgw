# Rattle corridor, Stage 3.5

What happens to a proved filter when its rules change? Six builds of [Stage 3](../rattle-stage3/README.md), three with Verus and three with Lean 4, were tested in two ways:

* **Track 1:** the twelve small defects of [Stage 1.5](../rattle-stage1-followups/README.md) were put into each build. Does the proof refuse them?
* **Track 2:** the model that wrote a build got five rule changes, one after the other, against the clock. Does the build stay correct, and does the proof still say what it should?

**In short:** no behaviour error was seen in 30 of 30 steps. The proofs refused 64 of 66 defects in the core and accepted none; the defect in the unproved wrapper passed all six proofs, and the builds' own tests caught it. The weak point was what some proofs state. Results and limits are in [STAGE35_FINAL_REPORT.md](STAGE35_FINAL_REPORT.md).

Everything here is a benchmark artefact. The rule changes are synthetic. The gateway does not run any of it.

## Layout

| Path | Content |
|---|---|
| [`STAGE35_FINAL_REPORT.md`](STAGE35_FINAL_REPORT.md), [`STAGE35_TABLES.md`](STAGE35_TABLES.md), `stage35-summary.json` | Results; the tables hold clocks, line changes for each step, sizes, and Track 1 without the full model |
| [`STAGE35_PROTOCOL.md`](STAGE35_PROTOCOL.md), [`DEVIATIONS.md`](DEVIATIONS.md) | Rules, grades and audit method, version 1.1; what was done differently, and what went wrong |
| `STAGE35_BUILDER_{VERUS,LEAN4}.md` | The brief that each builder received |
| `STAGE35_AUDIT_PACKET_{VERUS,LEAN4}.md` | What each auditor received |
| `arms/evo-<build>/` | Sources, proofs and tests after `D5`, with the builder's own documents |
| `arms/evo-<build>/deltas/D1.patch` to `D5.patch` | The change of each step |
| `audits/<build>/` | Sealed grade sheet and report of each blind audit, by a model of another family |
| [`audits/RULE_QUESTION_ANSWER.md`](audits/RULE_QUESTION_ANSWER.md) | Second opinion on one rule that two audits read differently |
| `track1/patches/<build>/` | The 72 defects as patches on the Stage 3 builds, and one extra probe, `M08-S` |
| `track1/kprobes/<build>/`, `track1/repairs/`, `track1/selftest/` | Probes that ask whether a contract forbids the wrong answer; one proof repair; controls of the driver |
| `track1/track1.json`, `track1/track1-audit.json`, [`track1/TRACK1_AUDIT_REPORT.md`](track1/TRACK1_AUDIT_REPORT.md) | Raw results, audited results, audit. **Read the audited ones:** six cells were reclassified |
| `scripts/` | Clean rebuild of a final build; the line classifier, with the Stage 3 counting script that it uses and its baseline |
| `SOURCES.sha256` | Files in `arms/` that are byte for byte what the auditors had |

The rule changes themselves and the reference that scores them are public since Stage 1.5: [`evolution/deltas/`](../rattle-stage1-followups/evolution/deltas) and [`evolution/oracle.py`](../rattle-stage1-followups/evolution/oracle.py).

Build names are `verus` or `lean4`, followed by `opus` (`claude-opus-5-6`), `astra` (`gpt-6.3-astra`) or `neon` (`gemini-4-neon`).

The builder documents state what each builder claimed. The audits correct some of these claims, so read both.

## Reproduce

All commands start in `benchmarks/rattle-stage35`. They need Python 3.11 or later, and for a rebuild the pinned prover (versions in the briefs; the [Stage 3 pin manifest](../rattle-stage3/PIN_MANIFEST.json) says where they come from). No network is needed.

### Check the sources

```sh
sha256sum --quiet -c SOURCES.sha256 && echo same as audited
```

### Rebuild a final build with its proof, and score it

```sh
arm=verus-astra; work=$(mktemp -d)        # or any other build
bash scripts/rebuild.sh evo-$arm "$work"
bin="$work/out/gate"                      # Lean 4: "$work/.lake/build/bin/gate"
python3 ../rattle-stage1-followups/evolution/oracle.py --delta 5 --score "$bin"
```

A clean score ends with `mismatches=0`. With the pinned tools on x86-64 the program has the SHA-256 that `stage35-summary.json` gives as `elf_sha256`.

### Replay the five steps

The patches apply in order to the Stage 3 build of the same name. Afterwards the sources equal those in `arms/`; a few Stage 3 files that the chains did not carry, such as `LEDGER.tsv`, stay as they were.

```sh
arm=verus-astra; work=$(mktemp -d)
cp -R ../rattle-stage3/arms/$arm/. "$work"
for k in 1 2 3 4 5; do patch -d "$work" -p1 -s < arms/evo-$arm/deltas/D$k.patch; done
rm -r "$work"/LEDGER.tsv "$work"/LINES.tsv
diff -r "$work" arms/evo-$arm
```

The only lines left are `Only in arms/evo-<build>: deltas` and, for some builds, Stage 3 scripts that the chain did not carry: `build.sh`, `evidence.sh`, `independence.sh`, `mutate.sh` and `test.sh` (`verus-opus`), `clean-build.sh` (`verus-astra`), `dev.sh` and `verify.sh` (`lean4-opus`), `LINEDETAIL.tsv` (`lean4-astra`).

### Try a defect

```sh
arm=verus-astra; id=M05; work=$(mktemp -d)
cp -R ../rattle-stage3/arms/$arm/. "$work"
patch -d "$work" -p1 -s < track1/patches/$arm/$id.patch
cd "$work" && mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib
```

Verus ends with exit status 1: 250 verified, 1 error. With `M12`, which changes the wrapper, it ends with 0. For Lean 4, run `lake build Gate gate` in the folder instead.

### Count the changed lines again

Replay four steps into one folder and all five into another, as above, then:

```sh
python3 -B scripts/classify_lines_35.py --churn $arm /path/to/D4 /path/to/D5
```

The ratios under `net` are those of the row `D5` in `STAGE35_TABLES.md`.

### What cannot be repeated from here

The clocks, the launcher and its log, the transcripts and the automatic gate are not published. The clocks are measurements; the rest belongs to the environment in which the builders ran. `stage35-run`, which the briefs, some scripts and the builder documents name, is that launcher: it started the pinned container without network and kept the clock. `scripts/rebuild.sh` replaces it here.

## Edits made for publication

Every `.rs`, `.lean`, `.py`, `.sh` and `.tsv` file in `arms/` (without `deltas/`), every patch in `track1/` and every probe has the bytes that were run and audited. Texts by builders and auditors keep their own spelling and punctuation. The other files were changed only as follows:

| File | Edit |
|---|---|
| Protocol, briefs, packets, audits, builder documents, Track 1 results, path constants in `scripts/count_lines_63.py` | Host paths replaced by `<stage1>`, `<stage15>`, `<stage3>`, `<stage35>`, `<any stage folder>` and `<agent runtime>`; identifiers of the local container images by `local image, not published`; the names of an internal rule set and its tools by `[platform rules]`. The builders were allowed to read these rules at the start. Two rows with internal work numbers removed from the head of the protocol |
| Report, deviations | Written again for publication: names of internal tools, threads and work items, and the options for further work, are left out |
| `audits/RULE_QUESTION_ANSWER.md`, `STAGE35_TABLES.md` | References to unpublished records removed |
| `arms/evo-*/deltas/`, `scripts/rebuild.sh`, `SOURCES.sha256` | Made for this package: the patches from the frozen trees of each step, the script from the evidence commands of the briefs |

The hashes of the protocol, the grade sheets, the audit reports and the transcripts in `stage35-summary.json` are those of the unedited originals, so an edited file does not match them. File permissions were not kept.

Copies of the specification, the Unicode table, the brief and the step files were left out of `arms/`, as were prover logs and build output.
