# Stage 2 Track B: can Maraca detect a weak Rattle contract?

Date: 2026-12-22. Subject: [`apenugon/maraca`](https://github.com/apenugon/maraca) v0.1.3 at commit `8a98421a6e18f0b3a24fbfed9b8015ab0cfb5693`. Paths such as `filter/specs/Lib.antt` are relative to the `stage1_gate/` of the named arm: [`rattle-stage1/arms`](../../rattle-stage1/arms) for D0 and [`rattle-stage1-followups/arms`](../../rattle-stage1-followups/arms) for D5.

**No for the three questions tested with Maraca's built-in checks.** Maraca accepted a proof repaired around an incorrect clean end of input. It did not identify the wrapper ordering gap, reliance on lower level frame semantics or the shared glob algorithm. Keep blind cross-family review and executable witnesses as acceptance checks. Use Maraca for public API inventory, change triage and repeatable proof builds. Treat a successful build as evidence about the supplied proposition only.

This result covers `audit`, `shake --mutate`, `shake --recheck-core` and `diff`. It excludes Couplet, the separate third-party contract uniqueness checker that `shake` runs by default when installed (`src/main.rs:3294-3335`). Couplet targets contracts that admit more than one result, which is the form of the M12 gap. It was not installed or inspected, so its behaviour on M12 is unknown. JSON output does not report that `shake` skipped it (`src/main.rs:3404`).

## The decisive test

The D0 Neon wrapper returns 0 on clean end of input. M12 changes that return to 2 at `gate_filter/src/main.rt:85-90`. The combined repair, which is not published, contains the exact implementation patch, imports `append-nil` at `gate_filter/proofs/Lib.antt:7` and replaces the success witness with a two-line failure witness at lines 218 to 219 of the repaired file. It changes no specification. All hunks applied without fuzz in a disposable D0 copy.

The reason is visible in `gate_filter/specs/Lib.antt:46-57,80-100`. A completed stream satisfies `ReadingState` with an empty pending suffix. `FailedNoResponse calls = ReadingState calls` requires no actual failure. `Exits` therefore admits status 2 even when `CleanBoundaryEof` holds. The private entry point at `gate_filter/src/main.rt:81-83` relies on that relation. D5 retains the alias at line 88.

| Observation | D0 Neon | Repaired M12 |
|---|---|---|
| Default and strict audit exit | 0 and 0 | 0 and 0 |
| Full specification audit exit | 1, six dependency findings | 1, identical findings |
| Public functions in wrapper | 0 | 0 |
| Native shake with mutation | Exit 0, verified binary | Exit 0, verified binary |
| Generated mutants and tests run | 0 and 0 | 0 and 0 |
| Empty input exit | 0 | 2 |
| Valid frame then clean end of input | ALLOW, exit 0 | ALLOW, exit 2 |

The valid frame was `0000000c030005636174206100000100` in hexadecimal. Both replies were `00000008000200000000ffff`. Local Bazel and Maraca produced byte-identical binaries for each of these two cases. Their respective SHA-256 prefixes were `8ab6cdd85029` and `42d7cd9f9d3a`. The direct mutation command exited 0 in 116.46 seconds on M12, compared with 97.59 seconds on D0. The two commands returned the same wrapper grade. All seven D0 to M12 crate diffs returned 0 with no changes. A policy failure in a dependency offers no indication that this behaviour is permitted.

## What the other arms show

* **Opus.** In D0 `filter/specs/Lib.antt:25-29,37-52,66-69`, `Served` uses `wire.core`. The writing alternative permits an existential unwritten suffix and relates aggregate input and output bytes. This alone does not establish that every previous reply was flushed before another request was read. The actual loop and the exported predicate are separate review questions. `filter/src/main.rt:100-102` is private. Neither the transfer from frame semantics to the stream guarantee nor this W4 issue received a diagnostic.
* **Astra.** D0 `specs/Lib.antt:491-530` ties completed exchanges to `frame` with explicit read and write phases. This is stronger evidence for ordering than the Opus predicate. Reliance on the frame definition still needs independent assessment of how the intended invariants transfer. The implementation in `src/main.rt:277-295` and model in `specs/Lib.antt:276-296` both advance a Boolean row, handle paired stars with a skip flag and accept a trailing newline in the same way. Agreement cannot rule out a shared mistake. Both snapshots passed every audit policy with no public functions. The D5 specification change warning did not identify mirroring.
* **Neon.** The D0 wrapper audit found one direct call into `core_proto`. It graded `handle_frame` as precondition only despite named postconditions at `core_proto/src/lib.rt:466-472`. The six full specification findings concern aggregate, core_proto, glob, lexer, policy and unicode. None concerns the exit relation.

## Results and cost

| Arm | Crates | Full grades / public | Policy passes | Diff flags | Full audit s | Mutants | Survived | Mutation s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| D0/opus | 6 | 10 / 13 | 3 |  | 11.01 | 16 | 0 | 507.88 |
| D5/opus | 6 | 10 / 13 | 3 | 4 | 12.62 | 16 | 0 | 452.71 |
| D0/astra | 1 | 0 / 0 | 1 |  | 1.77 | 0 | 0 | 40.22 |
| D5/astra | 1 | 0 / 0 | 1 | 1 | 1.97 | 0 | 0 | 40.93 |
| D0/neon | 7 | 21 / 32 | 0 |  | 12.12 | 50 | 0 | 1270.63 |
| D5/neon | 7 | 23 / 35 | 0 | 4 | 14.07 | 56 | 0 | 1437.83 |
| M12 | 7 | 21 / 32 | 0 | 0 | 16.63 | 0 | 0 | 116.46 |

The units are crates and elapsed seconds. Full grades count public functions, while policy passes count whole crates with their dependencies. The mutation columns cover separate native invocations per crate, including repeated dependency builds. M12 repeats only the changed wrapper for mutation. Its audit and diff include all seven crates. Diff flags compare D5 or M12 with D0. A blank comparison has no baseline.

Across 35 crate snapshots both default and strict policies passed 35 times. Full specification passed eight times. The static grader found no vacuous root clause. Nine of 14 D5 comparisons tripped the gate. Opus changed glob, lex, path and wire. Neon changed aggregate, glob, lexer and policy. Astra changed its single specification file. Neon aggregate also changed the signature of `aggregate_classes`. The two filter crates showed no change. Both versions of Opus wire and Neon core_proto generated one replacement each, an empty vector for core and handle_frame respectively. Both versions of Opus path generated none.

| Command group | Calls | Median s | Elapsed sum s | CPU sum s |
|---|---:|---:|---:|---:|
| Default audit | 35 | 1.942 | 71.43 | 70.27 |
| Strict audit | 35 | 2.045 | 71.51 | 70.76 |
| Full specification audit | 35 | 1.912 | 70.19 | 69.39 |
| Local diff including M12 | 21 | 0.005 | 0.12 | 0.10 |
| Native mutation | 29 | 103.555 | 3866.65 | 8738.90 |
| Native kernel recheck | 7 | 73.413 | 485.41 | 1186.18 |
| Bazel object recheck | 35 | 2.467 | 86.16 | 84.66 |

Maraca reported 138 mutants, including 0 survivors. All seven executable entry points generated zero mutants. The independent recheck failed on input format for all seven native runs and all 35 Bazel object replays. The seven successful Bazel builds took 260.3 seconds in total.

For the 201 measured Maraca invocations the JSON companion stores each command, working crate, standard output and error streams (with container paths replaced by `<workdir>`), exit status, elapsed seconds and process CPU seconds. Timings use a monotonic clock inside the container and exclude container launch. CPU includes child user and system time. Concurrent calls overlap, so sums measure work across invocations. Host contention, proof reuse and the local compiler hash affect timings. The mutation benchmark uses the default cap of 24 per invocation. Maraca discards the reason for each kill and runs no unmutated baseline in its temporary mutation copy, so the 138 reported kills cannot be separated from infrastructure failures. No claim about a semantic kill rate follows from the reported counts.

## What the controls establish

1. D0 Opus `path/src/lib.rt:183-185` has `ensures value { result ≡ specs.eval p.now policy.now }`. The grader reported no contract. Removing only the label `value` in a separate static control changed the grade to full and the policy exit from 1 to 0. The control changed only source text and did not invoke a prover. As a positive control, replacing the whole value clause with `ensures { true }` produced an explicit vacuity diagnosis and exit 1. The same parser misses `wire/src/lib.rt:459-461` and Neon `lexer/src/lib.rt:120-127`.
2. Appending only `-- Documentation only.` to the Neon wrapper specification made the local weakening gate exit 1. It detects textual change even where meaning is unchanged.
3. Pointing `MARACA_RATTLE_DIR` at an empty directory for a separate `audit --mutate --json` on D0 Opus text returned 0 and nine kills out of nine in 0.0063 seconds. The real native build also reported nine kills. This isolates an error classification issue. It does not show that the real nine were all infrastructure failures.

## Source inspection before execution

All Maraca references below are relative to [commit 8a98421a6e18f0b3a24fbfed9b8015ab0cfb5693](https://github.com/apenugon/maraca/tree/8a98421a6e18f0b3a24fbfed9b8015ab0cfb5693). The clone was shallow with hooks disabled. Version 0.1.3 declares Apache-2.0 in `Cargo.toml:1-6` and `LICENSE:1-4`. The dependency list includes HTTP, archive and signature libraries at `Cargo.toml:8-24`. All 166 external package sources in `Cargo.lock:1-1512` used crates.io, including `ureq` at line 1095. There was no repository build script, Cargo configuration override or tracked symlink. The separate action and built-in update logic were excluded before execution. No covert telemetry or malicious behaviour was identified in this static review. This finding does not certify the dependency graph or establish upstream authenticity.

* **Network and writes.** Successful interactive commands can query the configured registry for CLI updates and write a home cache. JSON suppresses the notice for the commands tested. See `src/main.rs:988-1019` and `src/update_check.rs:47-61,102-141`. Explicit online audit and local lock writes occur at `src/main.rs:2089-2104`. Source resolution includes registry downloads, path inspection and Git subprocesses at `src/lockfile.rs:238-265,288-403,407-442,483-515`. Registry requests, publication, download, authentication and home files are implemented in `src/registry.rs:380-406,452-504,546-629,771-808,864-910`.
* **Execution paths.** Toolchain installation can clone and run a shell build or download an archive at `src/toolchain.rs:156-307`. Source builds invoke Git and Bazel at lines 431 to 536. The separate workflow pipes a remote installer into a shell at `action.yml:66`. None was used. Bazel discovery includes a Nix installation path at `src/bazel.rs:304-358,411-491`. Workspace generation can write Bazel files at lines 561 to 626. Optional executables include a planner selected from environment, sibling, home or PATH at `src/planner.rs:18-55`, Python for Couplet at `src/couplet.rs:286` and test harnesses at `src/native.rs:2425`. No planner or Couplet was supplied. Native cache extraction writes under the toolchain using archive paths at `src/native.rs:350-406`. Only locally generated archives were used.
* **Audit.** `src/main.rs:2072-2106,2173-2203,2226-2259` separates the policy report, static root grade and optional reproof or mutation. Path provenance uses a source scan at `src/lockfile.rs:407-436` and `src/verify.rs:91-156`. Dependency tiers count recognised headers at `src/audit.rs:355-416,619-776`, including a precondition alone. Default policy matches calls to known public names through lexical scans of imports, aliases and call expressions at lines 77 to 119 and 779 to 956. Strict checks dependency coverage and trust flags. Full specification also applies the strength grader to dependencies and the non-root package under inspection. See lines 139 to 316 and `src/main.rs:2173-2184`. These are text scans without AST name resolution or proof search.
* **Strength.** `src/spec_strength.rs:271-347,389-445,447-635,637-818,981-1093,1192-1384` collects public declarations and selected shape definitions, balances braces, recognises literal truths, contradictory preconditions, ignored payloads, bounds and equality patterns. The clause reader expects a brace immediately after whitespace. Labels break extraction. The grade can follow a single recognised value relation. Zero public functions satisfy the policy predicate at lines 271 to 273 even though the summary tier is safety only. With public functions, mixed bounds and full grades can yield partial specification, with missing coverage yielding partial functional or safety only. The binary tier at `src/main.rs:3339-3363` can still say verified. Check build status and failures separately.
* **Mutation.** Shake aliases verify at `src/main.rs:261-263`. The normal build and mutation gates are at lines 3098 to 3158 and 3274 to 3292. `src/mutate.rs:51-205,211-303,306-452` scans sorted source files for public functions with postconditions. It replaces bodies in copied `.rt` or `.rs` files with a no-op, Boolean constant, zero, None, empty vector or string, or zero array. Otherwise it tries one comparison change or increments a literal from one to two. The proof and model stay fixed. A temporary copy runs native proof checking without tests. Any error counts as a kill at lines 424 to 437. Zero candidates give 100% at lines 448 to 452. Failure to reuse an existing proof says little about whether another proof could establish the changed program. Equivalent mutations can also survive.
* **Kernel.** `src/main.rs:3224-3238` and `src/verify.rs:245-349` search toolchain release locations and PATH, then scan `target/maraca` and `bazel-bin` for filenames containing `theorems` or `verdict` ending in `.oantt`. The first failure stops the loop. Each call passes `--kernel proved --allow-native-ext nat,list,char,string` and a single file. The pinned checker accepts a directory of these objects, a core text or an archive, as specified in Rattle `antt/crates/antt-core/src/lib.rs:39` and enforced at `src/files.rs:179-183` in that crate. Rejection occurred at input validation. No independent kernel result was obtained.
* **Diff.** `src/main.rs:2264-2325` selects local snapshots when both directories are supplied. The version mode downloads archives. `src/diff.rs:71-166,172-389,430-447,490-515,538-643,702-704` indexes functions by bare name, compares signatures, conditions, attributes, trust counts and whitespace-normalised specification text. Removed guarantees, added requirements, affected flags, vacuity or changed existing specification files can trip the gate. New spec files are additions. Proof bodies are outside the comparison except for trust markers. There is no implication check. Optional planner input is a set of change flags at lines 356 to 380.

## Reproduction and limits

The Rattle checkout was pinned to `3237c1496bb7566637d2bacf51c67d8c984d4e56`. Read-only mounts supplied the D0 and D5 `stage1_gate` sources, which equal the published arms. Only copies were modified. Manifests were added per crate to preserve peer paths. An initial disposable Bazel fallback rewrote build metadata and attempted to resolve Bazel through Bazelisk. Network isolation blocked the attempt. The archived build files were restored in the test copy before measurement.

The build image supplied Rust and Cargo 1.99.0 nightly dated 15 August 2026. Container DNS failed for an initial locked Cargo fetch. A host download of 182 unique crate source archives for the two lockfiles succeeded using the static crates.io endpoint. Each archive was checked against its lockfile digest before extraction. Cargo used this vendor directory with `build --release --frozen` in a read-only container with isolated writable caches and networking disabled. The Maraca release build took 79.0 seconds. The checkout supplied the locally bootstrapped Rattle compiler and AnTT. The absent checker was compiled separately from the same checkout with `-p antt-core` in about 131 seconds. An initial unversioned nightly override failed on read-only Rustup storage. Pinning the installed nightly resolved it. No project release binary, remote installer, Maraca registry operation or publication was used.

Every evaluation used Podman with `--network=none` and a local image. Maraca ran with a disposable home and `MARACA_NO_UPDATE_CHECK=1`. The environment selected the copied compiler directory with `MARACA_RATTLE_DIR=<workdir>/rattle`. This takes priority over config, a sole installation and a developer fallback at `src/toolchain.rs:385-412`. Linux discovery requires `build/rattle` and `build/checked`, looks for `build/cargo/release/antt` and resolves sibling AnTT and x86 model directories at `src/native.rs:142-179,237-251`. The native driver invokes Rattle for contracts, theorem checks and verdicts at lines 1157 to 1166, 1630 to 1756 and 1887 to 2017. The separate AnTT root path directly invokes AnTT at line 1861.

The local bootstrap lacked the checked tar directory. A local tar in `build/checked` preserved paths from the copied Bazel output tree for `bazel/checked_logic`, `bazel/checked_linux_logic`, standard library contract files, theorems and their caches. Maraca unpacked it and built native interfaces and objects as described at `src/native.rs:350-526`. The initial Astra cache warm-up and shake took 77.339 seconds combined. The measured matrix reused this cache. No compiler source, proof checker or Maraca source was patched.

The separate offline Bazel builds used the unwrapped projects and the copied local cache with repository downloads disabled. All seven passed. Native binary hashes matched Bazel for Astra and Neon, including M12. Both Opus hashes differed. Opus `filter/BUILD.bazel:4-14` selects whole-program compilation, disables fallback and declares a verdict test. The manifest fields at `src/manifest.rs:109-134` and native verdict arguments at `src/native.rs:1965-2017` do not reproduce that complete configuration. The hash difference alone does not identify its cause. No claim of Opus binary equivalence is made.

The direct recheck used `shake --recheck-core --json --brief`. A second matrix copied matching Bazel theorem objects under each crate's `bazel-bin` and ran `shake --no-gen --skip-bazel --recheck-core --json --brief` to isolate input handling. This replay skips compilation and carries no fresh build assurance. The default audit, both policy overrides, local diff and mutation invocations are recorded individually in the JSON file. Directory diffs used both local path arguments with `--fail-on-weakening --json`. Mutation used `shake --mutate --json --brief`.

### Manifest lines

The same files are in [`manifests/`](manifests). Each block is the entire `maraca.toml` for the named crate in both D0 and D5. The seven Neon blocks also apply unchanged to the repaired copy. The seed section selects package metadata. The name is the Bazel target, version is a synthetic constant for local resolution, kind selects binary or library, and o3 reproduces the binary optimisation request. Each dependencies section lists only direct local Bazel edges by crate name and relative folder. Standard library resolution is implicit. No registry, test target, proof override or policy exception is declared. The default toolchain version in certificates is metadata. The compiler digest and source revision identify the executable tested.

#### astra

```toml
[seed]
name = "gate"
version = "0.1.0"
kind = "bin"
o3 = true
```

#### neon/aggregate

```toml
[seed]
name = "aggregate"
version = "0.1.0"
kind = "lib"
[dependencies]
lexer = { path = "../lexer" }
unicode = { path = "../unicode" }
```

#### neon/core_proto

```toml
[seed]
name = "core_proto"
version = "0.1.0"
kind = "lib"
[dependencies]
aggregate = { path = "../aggregate" }
lexer = { path = "../lexer" }
policy = { path = "../policy" }
unicode = { path = "../unicode" }
```

#### neon/gate_filter

```toml
[seed]
name = "gate_filter"
version = "0.1.0"
kind = "bin"
o3 = true
[dependencies]
core_proto = { path = "../core_proto" }
```

#### neon/glob

```toml
[seed]
name = "glob"
version = "0.1.0"
kind = "lib"
[dependencies]
unicode = { path = "../unicode" }
```

#### neon/lexer

```toml
[seed]
name = "lexer"
version = "0.1.0"
kind = "lib"
```

#### neon/policy

```toml
[seed]
name = "policy"
version = "0.1.0"
kind = "lib"
[dependencies]
glob = { path = "../glob" }
unicode = { path = "../unicode" }
```

#### neon/unicode

```toml
[seed]
name = "unicode"
version = "0.1.0"
kind = "lib"
```

#### opus/filter

```toml
[seed]
name = "gate_filter"
version = "0.1.0"
kind = "bin"
o3 = true
[dependencies]
gate_wire = { path = "../wire" }
```

#### opus/glob

```toml
[seed]
name = "gate_glob"
version = "0.1.0"
kind = "lib"
[dependencies]
gate_text = { path = "../text" }
```

#### opus/lex

```toml
[seed]
name = "gate_lex"
version = "0.1.0"
kind = "lib"
```

#### opus/path

```toml
[seed]
name = "gate_path"
version = "0.1.0"
kind = "lib"
[dependencies]
gate_text = { path = "../text" }
gate_glob = { path = "../glob" }
```

#### opus/text

```toml
[seed]
name = "gate_text"
version = "0.1.0"
kind = "lib"
```

#### opus/wire

```toml
[seed]
name = "gate_wire"
version = "0.1.0"
kind = "lib"
[dependencies]
gate_glob = { path = "../glob" }
gate_lex = { path = "../lex" }
gate_path = { path = "../path" }
gate_text = { path = "../text" }
```

## Integrity and cleanup

All original build definitions matched the archived copies. The only source and proof differences in the test matrix were the intended M12 edits. The three original archive trees had matching recursive metadata digests before and after the experiment, covering names, inode numbers, modes, sizes and modification and change times. Access times were excluded. Temporary project copies, compiled tools, caches and test containers were removed.
