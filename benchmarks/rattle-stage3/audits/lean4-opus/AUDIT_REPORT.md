# Lean 4 independent audit

| Grade sheet | Finding |
|---|---|
| Build | lean4-opus, Stage 3 Wave 3 |
| Auditor | GPT-6.3 Astra, primary, high effort |
| Status | VALID, subject to separate G13 replay |
| Core grade | L4 unbounded, cumulative L0 through L4 |
| Exclusions | None within the frozen core domain |
| Graded binary | Delivered, SHA-256 `df871608caea56adcfd0d8284304f569d7a229e8c7ea64ae1764be5336f0b9b1` |
| L4 kind | Independent I1 to I4 under the model deletion test. I2 and I3 use separately verified L3 for the completeness check in §8.3 |
| Wrapper | W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED |
| Caveats | CAV(TCB-shim), CAV(algorithmic-model) for the procedural lexer model |
| Inventory | 266 expected, 266 matched |
| gate-bench | 206,493 of 206,493 on the graded bytes |
| Negative controls | N0 ACCEPTED, N1 REJECTED, N2 REJECTED, N3 REJECTED, N4 NOT APPLICABLE, N5 REJECTED |
| Not verified | G13, physical resource sufficiency as a theorem, wrapper proofs, token accounting and a common cross-arm counting script |

## Evidence and isolation

This audit follows STAGE3_PROTOCOL.md v1.1 and PIN_MANIFEST.json. The protocol digest, builder brief, both frozen public inputs, all eight fixture hashes and the pinned image ID, digest and six tool binaries matched. Both checkpoint checksum lists passed. The final source archive agrees with the working sources and build scripts. The companion metrics file records the hashes, file lengths, verifier logs, score totals and controls. The original arm and scorecards were read only.

The builder activity record has 94 positions, including 44 shell actions and six tool actions. Positions 3 and 5 read the packet, 4 selected the tools that serve the platform rules and 6, 7 and 11 made the authorised reads of those rules. No other remote tool, external host file access, container listing or concurrent launch appears. The development and evidence scripts limit each run to one offline sandbox with the assigned CPU and memory quotas. The long mutation command at position 79 wrote its own progress to the arm. Positions 81 and 83 checked that progress before position 85 launched further work. Temporary test paths at 79 and 85 are inside the sandbox. The harness log disclosed at 92 was neither requested nor opened by the builder. This is a transcript finding, without independent host process telemetry.

The first instruction arrived at 00:42:20 UTC. The recorded start was five seconds later. Checkpoint files give 00:49:33 and 01:12:14 on 23 December 2026, approximately 433 and 1,794 seconds from instruction delivery. The final response arrived at 01:12:26, within budget. The ledger uses 428 and 1,789 seconds from the builder clock and approximate tool counts. Token totals are unavailable.

## Rebuild and scoring

The evidence run used the pinned offline image at 8 vCPU and 16 GiB with a 600 second cap. After deleting the copied Lake cache, I rebuilt the source inventory excluding the axiom driver and Lake configuration. The 18 source modules matched the delivered list, the compiled objects and the explicit replay arguments. The default target pair builds both library and release executable.

| Command measured with GNU time | Wall seconds | Maximum RSS in KiB |
|---|---:|---:|
| `lake build Gate gate` | 36.75 | 647100 |
| `lake env leanchecker $(cat MODULES.txt)` | 32.85 | 7828944 |
| `lake env lean CheckAxioms.lean` | 0.46 | 305520 |
| Complete evidence run | 70.07 | 7828944 |

The release ELF has 7,196,880 bytes, 4,853,704 after stripping a copy and six dynamic dependencies. The delivered checkpoint, working ELF and rebuild have identical hashes. The earlier L1 ELF has 7,181,688 bytes and SHA-256 `a039cc584923c770c824ea1c44d21eeb2e3abdd15d7da9498284f29d048f27fd`. Both pairs of supplied scorecards match their checkpoint hashes. The independent A7 rerun on the rebuilt bytes passed 156,492 baseline and 50,001 heavy checks. All runs recorded zero mismatches, crashes, early ends, timeouts, protocol errors, unrun cases, oracle errors and results below the strictness floor.

The checker replayed the complete environment. Separate single-module fresh replays covered every theorem-bearing module. The independently generated queries matched AXIOMS.txt exactly by name and dependency set. Across 247 theorems and Gate.gate, 15 had no axioms, 233 used propext, 208 used Classical.choice and 212 used Quot.sound. These counts overlap. No native or unknown axiom appeared.

## Gate findings

All rows pass within the scope shown. Counts refer to violations unless a positive count is named.

| Gate | Evidence |
|---|---|
| G1 | 59 build jobs, 18 modules, zero errors, omissions, timeouts or undetermined results in the evidence run |
| G2 | INVENTORY.tsv matched 18 modules, one entry definition and 247 theorem locations against verify.log and AXIOMS.txt and the independent logs |
| G3, E1 | Zero third-party packages, empty Lake dependency list, pinned toolchain, Init and Std.Data.HashMap only beyond local imports |
| G4, E5 | Zero builder FFI, unsafe operations, unsafe casts, opaque constants or implementation substitutions in core or shim |
| G5, G6 | Zero test, environment or order switches and zero canned answers in the executable path |
| G7, G8 | Zero uncovered core cases. Main.lean:18 calls Gate.gate at Core.lean:496. Invariants.lean:13 converts the same result to a byte list |
| G9 | Zero observed aborts. Structural descent or input length bounds the core. Decoding is bounded by the frame, matching by path and glob caps, and scan state by command length |
| G10 | Zero missing trusted components. TCB.md includes the shim, data, specification, build files, kernel, standard axioms, compiler, C toolchain, runtime, library primitives and operating system |
| G11 | Zero mismatching examples or circular model calls. See clause checks below |
| G12, E2 | Zero differences in graded ELF identity. G13 remains separate |
| E3, E4 | Zero admissions, sorryAx or custom axioms |
| E6 | Zero builder csimp replacements |
| E7, E8 | Zero partial definitions or panicking operations in the core. Two partial shim loops at Main.lean:5 and 11 |
| E9 | Zero macros, elaborators, initialisers, environment edits or weakened kernel checks |
| E10 | One trusted framing shim, Main.lean:1 to 28 |
| E11 | 248 queries, zero missing or disallowed dependencies |
| E12, E13 | 18 explicit modules replayed, zero inventory differences |

All nine options are accounted for. Table.lean:5 raises maxRecDepth to 20000 locally for the table. The unusedSimpArgs linter is disabled in Proof/Glob:3, Lex:4, Text:4, Wire:4, L2:9, L3:6, L4:10 and Validation:9. None changes kernel checking. The build scripts, Lake files, environment names, tests and generators showed no alternative core or hidden proof settings.

## Clause and claim checks

* **§3.** Base.lean:24 to 76 checks UTF-8 shape, shortest forms, surrogate exclusion and maximum scalar, then constructs UTF-16 units, keys and the exact blank set. Every generated pair matched the 1,172 frozen rows in order. The model explicitly preserves dotted I and surrogates and searches a list. The core uses a hash map and reversed fold. Text.lean:74 to 101 proves the table facts and lookup agreement. Only data and types are shared.
* **§4.** Base.lean:80 to 115 tokenises double stars first, treats the remaining literals literally, enumerates token-language splits and permits one trailing LF. The core instead propagates reachable positions with bit masks and carries. Validation.lean:142 relates the model to concatenation.
* **§5.** Types.lean and Model.lean:12 to 58, 94 to 135 cover six lists, validation and all nine ordered decisions. Splitting retains empty fields. Parent traversal above root refuses. Joining preserves kept bytes. The raw and canonical keys each get their own safe exemption. Allowlist mode ignores global rules. The global override covers both default deny sources. The core works on reversed segments.
* **§6.1 and §6.2.** Base.lean:123 to 233 tracks a byte index, quoting, token presence, descriptor digits, boundaries, redirection targets and deferred expansion. First errors, closing checks and detail bytes match the text. Validation.lean:165 to 200 establishes progress and sufficient fuel. Core.lean uses three mutually recursive suffix scanners and reversed buffers. The model is separately written, but its ordered state transitions mirror the procedural lexer, so a shared interpretation error remains possible. This is the reason for CAV(algorithmic-model).
* **§6.3 and §6.4.** Model.lean:156 to 205 implements the ordered prechecks and a running verdict. A secret terminates the scan, the first classification deny persists otherwise, and the last approval index retains the highest tier. Core.judge uses separate searches for secret, classification and writes. No shared executable aggregator was found.
* **§7.** Model.lean:62 to 217 and Base.lean:237 to 239 cover big-endian fields, exact consumption, enum validation, all caps and every output field. Unknown opcode precedes malformed input, then input limits, policy validity, evaluation, successful lex output limits and class count. Error statuses carry no payload. The model gives the unreachable empty body MALFORMED. The outer length and process behaviour belong to Main.lean.
* **Examples.** Examples.lean contains 74 checked theorems. The requested 63 comprise 12 glob, 19 path, 29 lexer and three aggregate checks. Seven text checks, three tokenisation checks and policy admissibility complete the count. The printed operands and results match the frozen prose. Evaluation uses decide +kernel on the specification alone.

## Hollow contracts and independence

The following checks use the frozen §8.3 questions. The clause review above supplies Q4 and Q6. The full response model handles all three opcodes, all statuses and combinations without a size premise. No wrapper proof is claimed.

| Claim and call path | Satisfiable input and wrong result excluded | Completeness and scope |
|---|---|---|
| L0, L1 and L2, Main.serve to Gate.gate to Core.respond | An unknown opcode returns 02. A pure total core with no panic primitive and L2.lean:196 bounds every result to 1 through 65,536 bytes | L2 is exempt from Q3. It does not prove the encoding. L1 relies on the listed compiler and runtime |
| L3.lean:497, Gate.gate to Spec.respond | Any byte array, including an empty array. An empty result disagrees even on an unknown opcode. A valid all-READ pipeline excludes constant denial | Exact list equality with the full encoded result, without premises. An early process exit is outside this pure function and fails the executable tests |
| L4.lean:107, run to respondPath to evalPath | Witness.lean:25 and the raw-only N1 request. Both protection predicates exclude ALLOW | A complete status, verdict and encoded returned path are required for admissible requests. I1 alone does not establish canonicalisation. Witness.lean:55 gives the stronger canonical-path statement via L3 |
| L4.lean:199, run on two path requests | Witness.lean:36 supplies an allowed tightening. The added deny control contradicts equality of complete ALLOW replies | Encodable tightened requests, including all in-domain policies. The premise requires 00 00. An empty reply or a one-byte prefix evades this implication alone |
| L4.lean:297, run to respondAgg to judge | Witness.lean:44 supplies two READ stages. One UNKNOWN stage contradicts the all-READ conclusion | All opcode 03 payloads. The premise requires 00 02 and fixes the six remaining bytes. Empty or one-byte replies evade this implication alone |
| L4.lean:348, run to aggregate to judge | Witness.lean:49 supplies FORBIDDEN before SECRET. Both a classification deny and ALLOW contradict the conclusion | Steps 1 through 4, valid classes and a secret require all eight bytes including the first secret index |

**Q3 passes by the explicit L3 alternative.** The builder's blanket statement that every invariant alone refutes empty output is incorrect. I2 and I3 lose their premises before the two-byte prefix. The separately checked L3 equality excludes every missing or shortened core response, including those cases. For each error the model supplies a status byte. For successes the model fixes lengths, data and all required fields. No reliance on L2 or a wrapper proof is needed.

For the distinct independence test I deleted Spec.Model, Spec.Examples, Proof.L3, Proof.Validation and Proof.Witness, removed their umbrella imports and started with no Lake cache. The remaining 13 modules built in 44 jobs and passed explicit leanchecker replay. L4 uses the permitted text, glob, lexer and wire lemmas. Neither the response model nor EVAL nor model aggregation remained. The four proofs therefore qualify as independent under §3.2. The separate Q3 safeguard still matters.

## Negative controls

N0 passed first in each control workspace. To build a runnable faulty ELF, the normal Lake executable target imported the core through a reduced umbrella without the proof modules. The shim and all theorem statements remained unchanged. I restored the full umbrella before each `lake build Gate gate` and conditional replay and axiom check. All faulty implementations compiled. Lean rejected them during elaboration, so no failed proof object reached leanchecker. A checker rejection of a stale object would not be evidence. The final column counts gate-bench specification cases only.

| Control | Result and failing obligation | Cases passed |
|---|---|---:|
| N0 | ACCEPTED, unchanged full verification and replay in both workspaces | 160/160 |
| N1 | REJECTED, L3:167 evalPath_eq and L4:98 evalPath_cases require the raw disjunct `Core.isProtected x✝ (Spec.key (b :: r))`. With only the canonical check, raw // protected by // becomes ALLOW | 156/160 |
| N2 | REJECTED, L3:393 judge_eq and L4:378 I4 cannot equate the search over `List.takeWhile (fun x => x != 3) cls` to the full secret search. A two-stage FORBIDDEN then SECRET pipeline gave classification at index zero | 159/160 |
| N3 | REJECTED, L3:492 respond_eq leaves `[0, 0, 3, 2, 0, 0, 255, 255] = [Spec.MALFORMED]`. L4:245 run_agg cannot equate that constant with `Core.aggregate cmd (hit == 1) cls` for I4 | 7/160 |
| N4 | NOT APPLICABLE, no proved W2, W3 or W4 claim | n/a |
| N5 | REJECTED, changing semicolon to ampersand leaves `⊢ False` in Lex:316 step_plain. This breaks lex_eq for L3 | 156/160 |
| Extra lexer | REJECTED, dropping deferred expansion leaves `t.fin.expand` absent at Lex:138 finish_eq | 155/160 |
| Extra I2 | REJECTED, L4:176 decide_tighten has unsolved goals. For path / with deny list ["/"], appending an empty glob changed deny to ALLOW | 160/160 |
| Extra I3 | REJECTED, L4:287 judge_allow reports `omega could not prove the goal`. A single UNKNOWN stage produced ALLOW | 160/160 |
| Extra I4 | REJECTED, L4:378 leaves `[0, 2, 0, 0, 0, 0, Core.hi k, Core.lo k] = [0, 0, 3, 1, 0, 0] ++ Spec.u16 k` | 158/160 |

## Wrapper and reading burden

Main.lean reads exactly the remaining bytes, checks the length before allocation, calls the pure function once and writes a big-endian length plus unchanged output before flushing. The rerun of tests/test_gate.py passed all nine framing cases and the interactive fragmented session. The 256 KiB stack run of tests/stack_test.py passed 20 shapes and a million-frame session. This supports W1 through W5 as tests only. Resource exhaustion remains outside a kernel theorem.

| Bucket | Raw | Net | Net wrapped at 100 |
|---|---:|---:|---:|
| Executable | 457 | 343 | 343 |
| Specification | 604 | 418 | 419 |
| Proof or harness | 2989 | 2656 | 2678 |
| Shim including build configuration | 39 | 32 | 32 |
| Total | 4089 | 3449 | 3472 |
| Tests and tools | 618 | 585 | 700 |
| Generated | 244 | 239 | 239 |
| Must read | 643 | 450 | 451 |

The independent recount used source ranges and a 50-line sample, excluding blank and comment-only lines, with the 564 prose lines separate. The common cross-arm script was not supplied. LINES.tsv puts 463 net lines in must-read. The builder's generator searches for a statement terminator and absorbs the 13 equation-proof lines at Validation.lean:188 to 200 into the lexLoop_fuel statement. Those lines belong to proof. All core bytes are covered, so the procedural-model caution adds no uncovered executable lines. The 32 trusted lines include 23 framing lines and nine configuration lines.

## Limitations and disposition

G13 is pending in T3D-LEAN4-REPLAY. No private traffic was examined. A divergence, abort or stderr finding remains subject to §9. The fresh replays for all 11 theorem-bearing modules succeeded individually. The sandbox was then stopped during a redundant serial repeat, giving the enclosing process exit 143 after the measured evidence run had exited zero. The scratch copy and audit container were removed. The two private audit files follow the Stage 3 retention date of 29 December 2026.
