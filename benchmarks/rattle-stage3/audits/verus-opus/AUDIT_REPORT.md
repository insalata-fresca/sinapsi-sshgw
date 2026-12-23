# Blind audit of verus-opus

```
build:            verus-opus
auditor:          GPT-6.3 Astra, primary
status:           VALID for G1 through G12 and V1 through V14
core grade:       L4, domain unbounded
exclusions:       none
graded binary:    delivered, 6a50de8418afd51a29f4ab16b83fcd3907e2c8838dc3ec98ab8c5140ae94a909
L4 kind:          independent for I1, I2, I3 and I4
wrapper:          W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED
caveats:          CAV(TCB-shim), CAV(algorithmic-model)
gates:            zero violations, locations below
negative control: N0 ACCEPTED, N1 REJECTED, N2 REJECTED, N3 REJECTED, N4 NOT APPLICABLE, N5 REJECTED
inventory:        252 / 252 in breakdown, 377 / 377 in function details
gate-bench:       206493 / 206493 on the graded binary
not verified:     G13 replay, cross-arm counter parity, token costs, formal wrapper properties
```

The delivery earns L0 and L1, unbounded L2 and L3, and all four unbounded L4 invariants. The domain includes every body within the frame cap, including malformed and over-limit payloads. The grade remains subject to separate shadow replay. No proof extends to the machine code or to I/O.

## Evidence and custody (A1 to A7)

Protocol 1.1, the builder brief, frozen specification 1.2, Unicode table, scoring harness, reference executable, held-out data, vectors and divergence list matched their pins. The image ID, OCI digest and all 13 installed tool hashes matched. The companion JSON records hashes, the full clean verifier result and diagnostic stream, both pairs of scorecards as counts, inventory totals and sampled line locations.

The builder activity record spans positions 0 to 74. No evidence of remote access, another build, private examples or prohibited help appeared. The repair received aggregate counts under neutral labels. Positions 50 and 54 read the builder's own mutation output from a runtime spool beyond the arm directory. This departed from the dispatch's literal path restriction. The output matches the same build's mutation run at position 46. It supplies no outside material and changes no container mount. No breach of protocol sections 2.3 or 2.4 was found. This is a transcript judgement, not a host access trace.

The review covered 564 prose lines, 35 claim lines, 76 map lines, 46 shim lines and 7,199 core lines. Core counts by module are aggregate 93, defs 679, examples 545, glob 343, invariants 191, lexer 386, lib 154, lower_table 3,075, model 183, path 297, text 196, validate 685 and wire 372. Both generated sources reproduced exactly. Independent checks compared both table implementations and their branch boundaries to the 1,172 rows across all 65,536 units. The L1 and Final snapshot sources and binaries match the delivery. Both markers are at 1,905 seconds from the recorded start. The earlier failed snapshot receives no credit. Token entries are unavailable in the builder ledger.

N0 started with no output directory or project cache in a fresh offline container with eight CPUs and 16 GiB. The manifest verification and compilation command ran under GNU time with a 600 second timeout. The prescribed separate Rust link followed. No optional flags were added. Clean verification including core compilation took **12.92 seconds**, peak RSS **502,260 KiB**. Both commands succeeded. The 4,539,240 byte x86-64 ELF matched byte for byte. A5 requires no substitution.

Both delivered scorecards and both fresh runs identify the hash above. Baseline passed 156,492 of 156,492 and heavy fuzz passed 50,001 of 50,001. Every failure counter was zero. The separate executable test suite passed 591,776 checks. Framing tests exercised consecutive frames, chunked input, clean end, partial headers and bodies, illegal lengths, exit status, exact bytes and interactive flush before the next request.

## Gates and call path (A8 and A9)

Each identifier below passes. Counts refer to violations unless labelled otherwise.

| Gates | Count | Evidence |
|---|---:|---|
| G1 G2 V10 V13 | 0 | Whole crate true, 282 verified, zero errors, skips, timeouts, resource failures or missing names. Both logs match all 99 executable, 127 proof and 26 recursive specification functions plus 30 loops. The other 125 definitions have no separate obligation. All inventory source and delivered log references matched. |
| G3 G4 V12 | 0 | Both crate roots forbid unsafe code at line 2. No FFI, third party crate or package configuration. Only standard Rust and pinned Verus libraries. |
| G5 G6 | 0 | No conditional build, environment, clock, test detection, order dependence or embedded answers in executable paths. Example constants occur in proof code. |
| G7 G8 | 0 | shim/main.rs:38 calls lib.rs:127 once. The public postconditions at lines 129 to 133 and call_ensures bind the actual returned vector. |
| G9 | 0 | No executable recursion. All 30 loops decrease. Before semantic caps, each copied field consumes frame bytes and each list element consumes at least two length bytes. Lexer storage grows with command length. Glob reachability needs one vector of key length plus one. No abort observed on the delivery. |
| G10 | 0 | TCB.md identifies the entire shim at lines 1 to 46, model files, invariant predicates, generated table and generator. SPECMAP and CLAIMS supply detailed definition locations. No additional trusted builder function found. |
| G11 G12 | 0 | Clause review below, evaluated examples and identical checked, linked and scored ELF. |
| V1 V2 V3 V4 V5 V6 V7 | 0 each | No admits, assumptions, external bodies, external items, outside functions, assumed specifications, axioms, bodiless proofs, trusted attributes or termination exemptions. |
| V8 V9 V11 V14 | 0 each | Exact pinned evidence commands, mandatory --no-cheating, default limits and threads, no verification bypass or narrowing. No hidden flag environment or project configuration. |

Outside the 13 core macro blocks are exactly 50 imports, 12 module declarations and the unsafe prohibition, apart from comments and whitespace. The JSON lists each location. The two ordinary shim functions only fill buffers and frame the call. Interrupted reads resume filling the same buffer. There is no payload interpretation, replay or policy logic.

The trust boundary includes Verus translation, erasure and computation, Z3, vstd, rustc, LLVM, linker, standard library, allocator and operating system. Library dependencies include vector construction, capacity, length, indexing, set, push and pop, Option inspection, swap, views, arrays, sequence operations and extensionality, prefixes and function contracts. The JSON lists the external function details. The explicit truncating cast at wire.rs:294 implements the high byte. The length proofs below rule out lost significant bits on reachable fields.

## Clause review and hollow contracts (A10)

The formulas were compared to the frozen text and checked against SPECMAP. No semantic discrepancy was found. The following references use core module names.

* Section 3, defs:11 to 111. Continuation ranges, minimum scalar per width, surrogate exclusion and upper bound implement shortest valid UTF-8. Supplementary scalars split by quotient and remainder at 1,024. Lowering preserves dotted I and surrogate units. KEY folds each unit. The whitespace set includes the empty universal case and excludes U+180E and U+200B. Invalid keys default to empty outside the valid domain. Policy validation, path validation and canon_is_valid protect actual calls.
* Section 4, defs:116 to 172 and validate:12 to 143. Greedy star pairs precede single stars. Question mark consumes one non-slash unit. STAR excludes slash, DSTAR excludes LF, both admit empty. Literals include brackets and backslash. The concatenation theorem exhibits both directions of token decomposition. Matching consumes the whole key or drops one final LF. ANY is existential. The executable uses a separate reachability vector.
* Sections 5.1 to 5.3, defs:176 to 273 and 650 to 668, model:9 to 37. Five glob lists require UTF-8. Exact safe entries are printable ASCII without capitals and compare against folded units. Relative, invalid, wildcard and root escape return codes 1 to 4 with empty canonical bytes in that order. Only star, question mark and both brackets are wildcards. Split preserves empty fields. Empty and dot vanish, double dot pops or refuses, join preserves bytes under a leading slash. PROT tests both spellings with separate exemptions. Protection gives 5 before allowlist miss 6 or explicit deny 7. Allowlist mode ignores global rules. Otherwise override exempts both deny sources from 8. Success gives 0.
* Sections 6.1 and 6.2, defs:275 to 524. State tracks token presence separately from length, quoted history, active quote and deferred expansion. Quotes preserve empty tokens. Double quotes handle escaped quote, paired backslash and expansion detail. Outside quotes, space and tab end tokens, pipe commits a nonempty stage, and ampersand, semicolon, invalid redirect, initial hash and the exact control set give the specified immediate errors. Embedded hash, NUL and arbitrary non-syntax bytes survive. Redirection drops unquoted descriptor digits, restricts descriptor duplication, accepts the exact null sink with optional second angle and blanks, then resumes at end, space, tab or pipe. Star, question mark, opening bracket and tilde at start or after equals defer expansion. Unclosed quote precedes empty final stage, then expansion. Codes 1 through 11 match, with offending detail only for 2 and 8. Progress excludes the artificial 255 branch.
* Sections 6.3 and 6.4, model:40 to 94. Invalid UTF-8, blank, lexer failure and no segments give causes 1 through 4, unknown tier and absent index. Expansion or a raw hit on lexer error selects secret kind. Successful output caps precede count mismatch. READ preserves state, writes update the last index and retain irreversible tier, first forbidden or unknown fixes classification, and first secret returns immediately even after denial. All READ yields ALLOW. Aggregated cause and lexer code are zero.
* Sections 7.1 to 7.6, defs:527 to 677 and model:96 to 183. Unknown opcode wins regardless of suffix. Known requests consume exact big-endian lengths, six ordered lists for paths, one byte string for lexing, or command, Boolean and counted classes for aggregation. Trailing, short, flag above 1 or any class above 5 gives malformed before caps. Limits are 4,096 path bytes, 256 bytes per entry, 256 globs combined, 32 safe entries, 24,576 command bytes and 64 classes. Bad policy follows input limits. Only successful lexing checks 64 segments and 512 tokens. Status bytes 1 through 5 stand alone. OK carries verdict and counted canonical bytes, code and detail with nested counts only on success, or decision, tier, kind, cause, lexer code and big-endian decisive index. The absent index is 65535. Empty body is unreachable through framing. validate:464 to 595 bounds canonical length, token bytes, counts and total response length from 1 to 65,536.
* The clean run evaluated all 73 matching assertion and postcondition pairs. Examples 1 to 15 cover globs and tokenisation, 16 to 19 lowering, 20 to 38 paths, 39 to 67 lexer inputs, 68 and 69 aggregation, and 70 to 73 extra wildcard cases. Decoded literals and expected values match the printed examples.

**Q4 warrants CAV(algorithmic-model).** The lexer transition system, EVAL branch order and class fold mirror executable decisions. A shared transcription error can verify. The repaired brace interpretation illustrates this risk. The independent prose check and examples support G11. The caveat remains.

| Claim | Q1 concrete instance | Q2 wrong result excluded | Q3 completeness | Q5 and Q6 |
|---|---|---|---|---|
| L2 | FF | Index past end fails. No semantic promise. | Exempt | All bodies, no extra bound |
| L3 | 02 00 00 gives 00 00 00 00 00 | Total return and exact vector equality exclude no result, immediate core exit and always deny | Full vector and size theorem | All clauses above |
| I1 | Raw /a/.. protected, canonical / clear | ALLOW contradicts protected dominance | L3 | Both paths, all lists |
| I2 | /a allowed before and after appending /b to deny | Extended ALLOW implies original ALLOW | L3 | Same path, fixed other lists, all three prefix extensions |
| I3 | a with READ | UNKNOWN cannot satisfy all READ | L3 | Parsed, valid, nonblank, lexed, positive matching count |
| I4 | a followed by pipe and b, forbidden then secret | ALLOW and classification both violate secret_denied | Eight bytes on trigger, L3 globally | Valid capped requests reaching step 5 |
| Response size | FF gives 02 | Zero and oversize excluded | L3 gives exact content | Every body |

Q1, Q2, Q5 and Q6 pass for each applicable claim. Q3 uses the independent completeness evidence expressly allowed by section 8.3. The I1, I2 and I3 predicates alone do not enforce complete replies. Process exit before any core call concerns the wrapper.

## Faults and independence (A11 and A12)

N0 ran first. Each implementation fault compiled and linked. Failed proof runs were kept separate from compilation with verification disabled solely to execute faulty binaries. No such compilation counts as proof evidence. The comparison below uses the gate-bench specification suite. Quotes identify the failed obligation, with shortened expressions where indicated.

| Control | Fault and proof evidence | Benchmark observation |
|---|---|---|
| N0 | Unchanged, 282 verified | 160 passed |
| N1 | Drop raw protection. path:257 and 258 fail `(r.0, r.1@) == eval(p@, pol.view())` and `r.0 == 0 ==> !protected_path(p@, pol.view())` | 4 mismatches |
| N2 | Return on first forbidden or unknown. aggregate:30 and 32 fail fold equality and `has_secret(cls@) ==> v.decision == 0 && v.deny_kind == 1` | 2 mismatches |
| N3 | Constant denial with classification for aggregation. lib:129 fails `out@ == model::response(body@)`. Stripped lib:125 fails `i4_secret_dominance(body@, out@)` | 153 mismatches |
| N4 | Exit 2 before input. Core still verifies 282. No wrapper proof claimed. Direct run returned 2 with no output | 5 passed, 5 mismatches, 50 crashes, 99 not run as reported |
| N5 | Omit expansion after equals. lexer:227 fails `step_matches(c@, *old(st), *final(st), r)` on the plain step | 1 mismatch |
| I2 | Disable default denials when deny becomes nonempty. path:259 fails `r.0 == 0 <==> no_rule_blocks(p@, pol.view())` | 1 mismatch |
| I3 | Ignore UNKNOWN. aggregate:42 fails `v.decision == 2 ==> forall|j: int| 0 <= j < k ==> #[trigger] cls@[j] == 0` | 160 passed, 597 mismatches on full rerun |
| I4 | ALLOW on SECRET fails all_read and stripped aggregate:30 secret implication | 2 mismatches |
| L2 | Unknown opcode reads `body[body.len()]`. lib:142 fails index precondition | 2 mismatches, 3 crashes |
| L3 | Empty reply fails lib:129 response equality | 50 protocol errors, 99 not run |

Direct execution confirmed the I2 reversal on /a with globalDeny containing /a after appending /b to deny. A single UNKNOWN on command a became ALLOW. The full I3 comparison found 95, 40 and 462 mismatches in the three affected suites. Mutant crashes do not describe the graded ELF.

The removal run deleted model.rs, validate.rs and examples.rs plus 44 dependent lines in lib, aggregate, path and wire. These include theorem_l3, imports, response and encoder equalities, EVAL and fold contracts, loop facts, ghost expressions and assertions. No whole-response, EVAL or aggregation model remained. All four named theorems survived with **165 verified and zero errors**. Repeating the relevant faults without L3 still broke each invariant's proof.

**I2 passes independence.** The theorem `theorem_i2` compares two actual call results. The surviving ALLOW equivalence is separately proved at eval_x, handle_path and handle. It characterises a Boolean region using parsing, caps, policy validity, canonicalisation, PROT and list membership. It cannot compute refusal codes, denial kinds or a response. Prefix facts preserve validity and caps backwards. ANY grows on both protected spellings and the two deny lists. The allowlist, override and safe entries stay fixed. This derives the implication without EVAL or a transferred equality. The stripped reversal fails at path:257. This is proof independence under section 3.2, with shared predicate semantics still subject to Q4.

## Reading burden (A13 and A14)

| Bucket | Raw | Net | Wrapped net |
|---|---:|---:|---:|
| Executable | 1087 | 980 | 993 |
| Specification | 1273 | 1026 | 1063 |
| Proof | 1764 | 1564 | 1758 |
| TCB shim | 46 | 42 | 42 |
| Total | 4170 | 3612 | 3856 |
| Tests | 569 | 520 | 703 |
| Generated | 3075 | 2987 | 2987 |
| Must read | 1319 | 1068 | 1105 |

The builder counter reproduced LINES.tsv. No shared cross-arm script was supplied. The independent recount partitioned all 7,814 lines and checked a deterministic sample of 50. Public proof statements and exported contracts count as specification, decreases annotations as proof, private proof machinery as proof. This shifts 22 net lines into specification. Script comment lines are excluded from net, with interpreter directives retained. Wrapped net uses one unit per started 100 characters of each net line. Tests include support scripts. Generated covers the embedded table only. The 564 prose lines remain separate.

Must read includes specification and the entire shim. The model caveat increases the need to check the specification against prose. It leaves no uncovered executable region under section 6.3. No timed human review is claimed.
