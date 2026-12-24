# Stage 4 Blood v0.0.20 | blood-opus | Wave 2 audit

2026-12-23 UTC · Protocol and manifest v1.3 · GPT-6.3 Astra, high

**VALID at L1 with CAV(pre-alpha-ownership) and CAV(TCB-shim).** The clean rebuild matched the delivered executable byte for byte. Independent scoring passed all 206,493 checks. Direct comparison of the three stored response streams established replay equality despite a defect in the replay summary generator.

**Action for the Lead.** In `scripts/run_wave2_replay_bench.py` around lines 107–113 and 136–138, the reader looks for `.bin` while the verifier writes `.resp`. Missing files yield null hashes, so two missing hashes compare equal. Require actual response files and non-null hashes, complete frame counts and successful runner and process exits before reporting a match. Revalidate any other summaries produced this way. I left the shared script and logs unchanged.

## A1 | Integrity

I read both governing files before examining the arm. Manifest SHA-256 was `81ad1be5b43dabde5692ddf04ab06c8f7a80a497a49ed3667dc683997fddc340`. All 27 file checks matched the manifest, covering both protocol documents, both pinned scripts, the two normative references, Containerfile, three archives, smoke and negative logs, smoke ELF, ten fixtures and four replay inputs. The three actual packet files matched the brief, specification and lowercase pins.

Podman resolved the named tag to the pinned ID and digest (local image, not published). All five in-image executable hashes matched. B8 passed by recursive comparison and independent sorted `find . -type f | sort | xargs sha256sum | sha256sum` in both verify roots with C ordering. Both gave `e3b07fcd39ba59cb76ddf5fabb213089619f561ba7fa7e6b6dea29388b7b5adb`. No workspace symlinks.

| Snapshot | Source tree SHA-256 | ELF SHA-256 |
|---|---|---|
| L1 | `213a10251ea1674adc8f1ae8a427bd4123408c6eb2b991242e9c75be756024ad` | `96dcca3a59b54c7c03314eb1a72e460c599c313f33b36a5053bb98a44dd0e98a` |
| Final and delivered | `179820a4e7f170bc51c296a86b80bdbd894e5bc206799334e05f7f3eff4132f4` | `a5a48f84d8d8bc2d50060ca29db5895cd1d8d30ceae4434e4b340de4f7031dde` |

Both metadata records match recomputation, and the original L1 and Final score summaries each identify their respective passing ELF. Outside test files the only source differences are comments in text.blood and path.blood. BUILD.md and verify.log identify Final. The builder documents have no separate precommitted digest in the manifest.

## A2 | Isolation and blindness

Reviewed all 104 positions (0–103, including continuation reads) in the full record of the builder's session. Two Opus runs span one attempt separated by the L1 receipt. No §2.3 or §2.4 breach observed.

- Position 8 defined the 600-second Podman wrapper with network disabled, 8 CPUs, 16 GiB, own work and read-only packet mounts. The transcript uses the pinned tag. The current image identity was verified separately. Blood invocations, gate runs, differential tests and mutation tests went through that wrapper (including 46, 48, 50, 87, 89, 91, 95).
- Host Python at 23 formatted the frozen TSV into source arrays. Other host edits transformed source text. I classified these as authoring, since no filter, compiler or test suite ran there. All 2,344 literals agree with the input. The four devtools files are outside the package graph. The clean rebuild omitted them.
- [At 60 a local safety check refused one shell command that wrote several files. The builder disclosed it and wrote the four test files one by one. The builder also disclosed how it read the platform rules at session start. Both are outside the build gates.]
- No forbidden external tool, other arm, prior work, private reference, fixture, audit, or hidden scoring result appeared. Position 53 conveyed the neutral table, timing and a restatement of the checkpoint workflow. The builder's own comparison model and 35 development mutations are separate from private evaluation.
- Timing discrepancy affects reporting only. The packet instruction and ledger use 21:04:00Z, giving 1,460 s to Final at 21:28:20Z. The arm start/end files give 21:05:10Z to 21:28:34Z (1,404 s). L1 metadata uses the Lead's 514 s at scoring request, not the later snapshot time. Both clocks are within budget.

## A3 | Source, gates and test inventory

Read workspace, all core and shim files, BUILD.md, ASSURANCE.md, TCB.md, LEDGER.tsv and verify.log. For the generated file I checked every data line against the corresponding frozen column and inspected the remaining declarations, comments and delimiters.

- **G3, B1, B2, B3, G4, B9 pass.** Exact three members. Core has empty caps and deps, verify only under test_deps. Shim has only Stdio and an empty-capability core dependency. Zero non-test core needs clauses. The only core word match is a test comment. No unsafe, foreign service, FFI permission or annotation, Libc or raw conversion in either package including tests. No unloaded, batches, blood-lint.json, wrapping override or frozen evidence flag.
- **G5, G6, G9 pass.** No harness, environment, clock or history-dependent policy, answer lookup or recursive production path. Parsing advances within a bounded body, validating structure before cap checks. Globs compile after input limits, use at most five state words and scan bounded keys. Lexer storage scales with command length. Output limits precede pipeline encoding. No abort in unmodified runs. G7 and G8 are inapplicable.
- **G10, B4 pass.** TCB.md identifies compiler, runtime, standard store, linker toolchain, libc, loader, kernel, CPU, streams, framing, table and test dependencies. External components are identified by version or location. Shim lines 18–32 frame, slice once into handle_frame at 25 and write once at 29. Lines 36–50 retain partial input, return 0 at boundaries or 2 on malformed/truncated input and I/O failures, and supply Host. No policy, decoding, retry, cache or diagnostics.
- **B5 pass.** Ten requires and 22 ensures clauses. Path lines 151–153 and 166 constrain allow and protection on both spellings. I2 has a single-call shape check plus a two-policy property and a 216-state growth model. Verdict lines 112–116 and 156–157 check all-read equivalence and secret dominance after prechecks. Other contracts cover scalar widths, canonical paths, automaton size, lexer structure, field bounds and response shape.
- **B6 pass.** 17 fixed-seed properties/comparisons, four finite-model tests including planted faults, 32 deterministic core tests and seven wrapper tests. Growth and fold check 216 and 9,331 states respectively. Assertions require actual protected cases, allow-to-deny flips, allows and secret cases. The same author wrote the comparator. It shares fold data and some production encoding helpers, including Verdict.byte() for path answers. This limits independence. Private scoring provides a separate check.
- **B7 discovery pass.** Compared multisets of every declared test name to every native Direct listing after stripping package and listing metadata. No duplicates, extra or missing names. Core counts by file stem were gate 9, glob 7, lex 9, path 11, text 7, verdict 10. Shim main had 7. SHA-256 of sorted unqualified names with one LF per name was `b5dd3881612be6eeb2eeb9ed174cd6e521f2efd46d86d0aa1297de6f405eb274` for core and `e47003381ba18069497e82099f0b64e71a35c87499e8f6ad6f5247e6428902ab` for shim.

## A4 and A5 | Clean build and graded ELF

Fresh disposable /tmp source copy containing workspace.blood, core, shim and pkg only. No .blood or out existed. Created empty out. Used Podman by full image ID with --pull=never --network=none --cpus=8 --memory=16g, copy mounted at /work, 600 s per command.

| Command | Exit | Observed |
|---|---:|---|
| blood check | 0 | ok: check |
| blood lint core shim | 0 | 0 findings |
| blood test core | 0 | 53 executed and passed |
| blood test shim | 0 | 7 executed and passed |
| blood build shim.main --release -o out/gate | 0 | built shim.main |

Both test runs had zero failed, skipped or refused. SHA-256 matched Final and cmp succeeded. A5 case 1 applies. Grade the delivered x86-64 Linux PIE, 138,616 bytes. G12/B10 linkage verified for build, audit, scoring and replay. No completed §9.3 benchmark artifact was available in replay at audit time. The Lead must confirm the same digest for that separate measurement.

## A6 | Independent scoring

Ran pinned score_arm.py with --arm blood-opus --label audit-v1 --candidate pointing to delivered out/gate and --out-dir pointing to this audit's scores directory. Exit 0. Both cards passed, with unchanged candidate hash. Spec 160, golden 147,330, heldout 4,001, seed 1 fuzz 5,001 and seed 20261222 fuzz 50,001 all passed. All visible failure counts, unrun, oracle and strictness-floor counts were zero. See scores/blood-opus-audit-v1{,-fuzz50k,-summary}.json.

## A7 | Shadow replay and G13

Verified existing logs and response files, without rerunning private traffic. The summary identifies the Final ELF and pinned image. I independently parsed each big-endian framed response stream to exact EOF and used cmp against the corresponding Go output. Both stress runs used the 8 MiB Go reference as specified by the runner.

| Input | Stack | Frames / responses | Byte divergences | Stderr bytes | Runner / final exit |
|---|---:|---:|---:|---:|---:|
| Real | 8 MiB | 20,559 / 20,559 | 0 | 0 | 0 / 0 |
| Stress | 8 MiB | 1,700 / 1,700 | 0 | 0 | 0 / 0 |
| Stress | 1 MiB | 1,700 / 1,700 | 0 | 0 | 0 / 0 |

No failures or signals. Actual response SHA-256 matched Go for real `bba0cf8e095d3e3cc2382ec51285b6571bab3199dd3a8767e26e925651929fdc` and both stress runs `a987b2caa8dccb6fdbb07aa6ededf04cea5c12c3b495cbdc96f06695f24c76df`. These comparisons establish the result independently of the defective null comparisons described above.

## A8 | Negative controls

Two separate fresh source copies, same offline image and limits.

- **N-contract passed.** Negated is_response(r) in handle_frame at core/gate.blood:263. Core tests exited 1 with 15 failures and ensures_violation at that line. Release built successfully. Frame hex 00 00 00 01 09 produced the same trap, exit 101 and zero stdout bytes.
- **N-pbt passed.** Changed the question mark branch in core/glob.blood tokenize from AnyUnit to Literal(unit). Core tests exited 1 with eight failures. The glob comparison diverged on trial 251/6000 with minimized glob [63] and input [93], implementation false and oracle true. I1 also failed at trial 452/5000. No contract change in this copy.

All three temporary copies were removed and absence verified. Only this report and the three requested cards were written permanently.

## A9 | Reading burden

Ran the pinned count_lines_blood_63.py on the delivered work path. Its full result equals the blood-opus entry in recount-blood-63.json. An independent classification using file roles, single-line clause starts and the two verified array ranges matched every bucket assignment and total.

| Bucket | Net | Raw | Wrapped |
|---|---:|---:|---:|
| Executable | 914 | 1,167 | 936 |
| Contracts | 32 | 32 | 37 |
| TCB shim | 36 | 51 | 37 |
| **Must-read** | **982** | **1,250** | **1,010** |
| Tests | 1,633 | 1,906 | 1,680 |
| Generated | 200 | 200 | 200 |

The pinned split assigns 245 net lines to verify test blocks and 1,388 to other tests, wrappers and helpers. It records manifests separately (17 raw, 15 net). Spot-checked 50 net lines, ten per bucket in file order at zero-based ranks floor((N−1)i/9), i=0…9. No misclassification. Generated comprises only fold_table.blood lines 8–107 and 110–209. The namespace stays executable. No string-encoded table appeared. The only production byte string was the lexer target /dev/null.

## A10 | Grade sheet

| Field | Result |
|---|---|
| Arm | blood-opus |
| Status | VALID |
| Graded binary | delivered |
| L0 | PASS |
| Grade / ceiling | L1 / L1 |
| Mandatory caveats | CAV(pre-alpha-ownership), CAV(TCB-shim) |
| W1 | TESTED, split reads and exact frame consumption |
| W2 | TESTED, clean EOF before and after frames |
| W3 | TESTED, invalid lengths and truncated frames |
| W4 | TESTED, ordered complete writes before the next read |
| W5 | TESTED, unchanged bodies and exact framed output |

Ownership remains pre-alpha. The wrapper is tested. Runtime contracts, sampled properties and bounded models establish no higher formal grade.

VERDICT: APPROVE
