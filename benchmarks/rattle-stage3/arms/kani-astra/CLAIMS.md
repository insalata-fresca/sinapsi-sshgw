# Claims and exclusions

Candidate L0 and L1, L2 bounded@14 raw body bytes, L3 bounded@9 raw body bytes plus the separate restricted path and aggregation results below, L4 independent bounded@N on the specific families below. CAV(TCB-shim). These are separate domains. The end-to-end raw L2/L3 intersection is 1–9 bytes, with no well-formed path at those lengths. There is no joint all-policy or all-opcode security claim. No result covers the complete caps. Private conformance, scoring and replay are pending external evaluation.

## Claim register

The common executable target is gate_core::respond at src/lib.rs:83. Files below are relative to src/. Each named harness depends on active default checks, its unwind assertion and all its satisfied witnesses. Every L3 row also depends on validation::printed_examples at validation.rs:62 (unwind 32) and the prose map. No L4 result relies on a whole-response or verdict model.

| Level | Harness and definition | Domain and dependencies | Covered outcomes |
|---|---|---|---|
| L0, L1 candidate | main.rs:1–27, lib.rs:1–151, lex.rs:1–173, path.rs:1–220, lower.rs:1–1175 | Native release build. Safe Rust, forbid unsafe at both roots, no FFI or external crates. See TCB.md. | Local executable tests only pending private scoring |
| W1, W2, W3, W4, W5 TESTED | tests/spec.rs:36–267 | One request written, full expected length and body read before sending the next, exact output and termination checked. Partial headers, invalid lengths and truncated bodies follow previously completed frames. | All five tested, none formally checked |
| L2 bounded@R14 | proofs::raw_safety, proofs.rs:370, unwind 13 | All raw bodies 1–14. Nonempty response, zero safety or unwinding failures. | Raw variants below |
| L2 and L3 bounded@R9 | proofs::raw_response, proofs.rs:76, unwind 8 | All raw bodies 1–9. Exact response length and every byte vs model.rs:141. | Raw variants below |
| L2 and L3 bounded@P3 | proofs::three_byte_paths, proofs.rs:214, unwind 5 | Opcode 1, any three path bytes, all lists empty. Compares status, verdict, both length bytes and canonical bytes against policy_spec.rs:128. | OK, path 0–4 |
| L2 and L3 bounded@PS | proofs::policy_bytes, proofs.rs:186, unwind 7 | Opcode 1, fixed /. and singleton lists with and without allow. Both entire responses vs policy_spec.rs:302. | OK, BAD_POLICY, path 0 and 5–8 |
| L4 independent bounded@PA, I1 and I2 | proofs::protected_and_append, proofs.rs:155, unwind 4 | Paths /. or //, one-byte entries, allowlist mode. PROT directly on canonical slash. Compare ALLOW before and after simultaneous append to protected, globalDeny and deny. | ALLOW, protected, allow miss, rule deny, BAD_POLICY |
| L4 independent bounded@PD, I1 and I2 | proofs::default_append, proofs.rs:339, unwind 4 | Root /, one-byte entries, default mode. Same direct implications, with pre-existing entries in each extended list. | ALLOW including override, protected, denylist, BAD_POLICY |
| L4 independent bounded@C, I3 and I4 | proofs::fail_closed_and_secret, proofs.rs:7, unwind 5 | Opcode 3, arbitrary commands and valid flags/classes. Direct implications over returned status and fields using text and lexer in predicates.rs:3,96. | OK and mismatch, all decisions, tiers, deny kinds, causes and lex codes |
| L2 and L3 bounded@W19 | proofs::wide_pipeline, proofs.rs:239, unwind 39 | Fixed valid command with arbitrary flag bit and 19 arbitrary class bytes. Exact equality to MALFORMED or model.rs:37 fold. | MALFORMED, OK, aggregated only, all decisions, tiers and kinds |
| L4 independent bounded@W19, I3 and I4 | proofs::wide_pipeline, proofs.rs:239, unwind 39 | Same generator. The direct assertions precede the independently removable fold comparison. Validity, nonblank, lexer success and stage count are fixed by construction. | READ-only allow, secret dominance including last after first forbidden, other decisions and malformed |

## Bound vectors

Percentages use the original §7.3 caps. Fixed values describe exclusions, never symbolic coverage up to a cap. Dimensions absent from an opcode have no inputs (fixed 0 in BOUNDS.tsv). Encoded lengths and counts in raw bytes can have arbitrary bit patterns. A declared field that cannot be fully decoded does not count as a valid input of that size.

* **R14** body ≤14 (0.02136%), command ≤11 (0.04476%) on 02 or ≤8 (0.03255%) on 03, segments ≤6 (9.375%), tokens ≤6 (1.172%), classes ≤8 (12.5%). On 03 segments/tokens ≤4 (6.25%/0.78125%), command plus classes ≤8.
* **R9** body ≤9 (0.01373%), command ≤6 (0.02441%) on 02 or ≤3 (0.01221%) on 03, segments ≤3 (4.6875%), tokens ≤3 (0.586%), classes ≤3 (4.6875%). On 03 segments/tokens ≤2 (3.125%/0.390625%), command plus classes ≤3.
* **Both raw domains** cover unknown opcodes, malformed including truncated fields, trailing bytes and invalid flags/classes, OK and class-count mismatch. Opcode 1 is always malformed. All lexer codes 0–11, decisions 0–2, tiers 0–3, kinds 0–2 and causes 0–4 are witnessed. All rule, safe and complete path dimensions are absent. LIMIT_EXCEEDED and BAD_POLICY are unreachable.
* **P3** fixed body 18 (0.02747%), path 3 (0.07324%), rules, globs, safe entries and lengths fixed zero.
* **PS** fixed path 2 (0.04883%). Either fixed body 32 (0.04883%) with 4 globs (1.5625%) split 1/1/1/0/1, or 35 (0.05341%) with 5 (1.953125%) split 1/1/1/1/1.
* **PA** fixed path 2 (0.04883%) restricted to two spellings. Before, 26 bytes (0.03967%) with 2 globs (0.78125%) split 0/0/1/1/0. After, 35 bytes (0.05341%) with 5 globs (1.953125%) split 1/1/1/1/1.
* **PD** fixed path 1 (0.02441%). Before, 31 bytes (0.04730%) with 3 globs (1.171875%) split 1/1/1/0/1. After, 40 bytes (0.06104%) with 6 globs (2.34375%) split 2/2/1/0/2.
* **PS, PA, PD** each use one safe entry (3.125%) and every glob and safe entry is exactly one arbitrary byte (0.390625%). Splits follow protected/globalDeny/globalAllowOverride/allow/deny. The append claims exclude all other extensions, rule counts, contents longer or shorter than one byte and path spellings. The two frames are checked together. BOUNDS.tsv prints the smaller fixed dimensions and records the second shape in the generator.
* **C** body 6–11 (up to 0.01678%), command 0–3 (0.01221%), segments ≤2 (3.125%), tokens ≤2 (0.390625%), classes 0–2 (3.125%) jointly, each class generated modulo 6. No malformed payloads.
* **W19** fixed body 62 (0.09460%), command 37 (0.15055%), exactly 19 stages and 19 classes (29.6875% each), 19 tokens (3.71094%). Only the flag and class bytes vary. Malformed class bytes included. No truncated or trailing payloads.

No harness claims structurally complete over-cap inputs. Tests of those inputs do not expand any bound. The concrete example harness has zero symbolic dimensions. All unsupported combinations, including larger commands, general glob matching and arbitrary independent rule-list splits, remain outside the respective claims. W1–W5 and every larger-domain observation are tests. For the two append rows there is no claim about policy intent or about invalid policy entries satisfying PROT.
