# Formal correspondence to frozen v1.2

The model imports only Gate.Wire and Gate.Lexer with their language and data dependencies. It has no import of the executable algorithm, bitset engine or equivalence proofs. The executable reuses the grammar, wire constructors, validation predicates, scalar conversion, tokenization and single lexer transition defined by the specification. Review these shared definitions against the prose. Equality does not detect a mistake common to both sides.

| Clause | Formal source and interpretation |
|---|---|
| 3 UTF-8 | Gate/Language.lean 9–10, utf and valid use the pinned Lean checked UTF-8 primitive on all bytes. No replacement decoding. |
| 3 UNITS, LOWER, KEY | Gate/Language.lean 19–24. BMP singleton or two base-1024 digits with surrogate offsets. LOWER is List.lookup by full unit in the corresponding high-byte page, defaulting to identity. Gate/Table.lean is generated from the verified TSV. U+0130 and surrogate rows are absent by construction. Gate/Core.lean 6–13 instead searches the page recursively and fuses conversion with folding. Proof.lookupSpec, lowerSpec and keySpec connect them. |
| 3 blank | Gate/Language.lean 12–17, inclusive ranges and enumerated scalars, including U+1680. List.all includes the empty string. Caller first requires valid input. |
| 4 tokenization | Gate/Language.lean 26–37, ordered two-star pattern before single star, then question mark and literal. The many argument is the excluded unit, LF or slash. |
| 4 token languages | Gate/Language.lean 39–50, extend acts on accepted prefix lengths. A literal or question mark consumes one matching unit. repeatEnd accepts at i by taking nothing at i or extending a shorter match by one permitted unit. Induction on i gives all permitted suffix lengths including zero. |
| 4 MATCH and ANY | Gate/Language.lean 52–57, fold from just position zero, query full length or the one immediately before an actual last LF. List.any gives existential matching. Proof.moveSpec and acceptsSpec refine this semantics with a text index and arbitrary-width bitsets. The carry proof in Gate/BitProof.lean propagates exactly along allowed runs. |
| 5.1 | Gate/Language.lean 59–69, Policy, exempt and prot. Gate/Wire.lean 54–60 collects exactly five glob lists, validates all and checks the sixth list byte by byte for printable non-uppercase ASCII. |
| 5.2 steps 1–5 | Gate/Model.lean 6–12 checks the raw leading slash before validity, then wildcard bytes, then canonical. Gate/Language.lean 71–81 splits at each slash, skips empty and dot, pops or fails on dot-dot, rejoins the reversed stack without altering retained bytes. Proof.resolveSpec verifies the separate tail loop. |
| 5.2 steps 6–9 | Gate/Model.lean 13–20 tests both spellings with the exact safe key exemption. In allow mode only membership and explicit denial remain. In default mode override applies to the union of global and explicit denial. Verdict numbers are those of 7.4. |
| 6.1 initialization, quotes, syntax, deferred errors | Gate/Language.lean 83–109,124–158. Cursor uses reversed accumulators. active preserves an empty quoted token and quoted disqualifies descriptors. step dispatches in byte order including backslash pairs, expansion detail, comment position and previous raw equals. finish checks quote, final stage and deferred expansion in order. LexResult keeps the error code and detail or all segments. |
| 6.1 END, REDIR, BOUND | Gate/Language.lean 98–102,111–122. Descriptor form requires digits, file form requires exactly the nine bytes then a boundary. The returned suffix still contains that boundary. The ampersand form disables descriptor targets. |
| 6.1 iteration | Gate/Lexer.lean 3–48. redirBound and stepBound make lexFrom well-founded on remaining bytes. Proof.scanSpec shows that the initial byte count suffices for the executable loop, including multi-byte skips. |
| 6.3, 6.4 | Gate/Wire.lean 48–52,73–84 and Gate/Model.lean 22–40. validate every class first. classify folds indexed classes, freezing a first secret, then retaining a classification deny until a secret. Approvals update the last index and keep tier 2 sticky. The executable stops at the first secret, justified by Proof.frozen. Earlier checks cover invalid, blank, expansion, other lexer errors with raw flag, no stages, output limits and count mismatch. |
| 7.1 | Bytes is List UInt8. Gate/Wire.lean 3–52 gives big-endian field and list grammar. fields consumes the declared count recursively. Proof.collectSpec checks the tail parser. Main.lean 1–27 owns the four-byte outer envelope and EOF, outside the model. |
| 7.2 | Gate/Model.lean 42–59 maps unknown opcode to 2 before parsing, failure of complete known grammar to 1, input overflow to 3, bad policy to 4, then evaluates. Gate/Wire.lean 32–52 requires empty suffixes and checks both enums. Nonzero statuses are singletons. |
| 7.3 | Main.lean 22 handles 1–65536. Gate/Wire.lean 54–61 bounds path 4096, combined globs 256, safe 32, each entry 256, stages 64 and tokens 512. Gate/Model.lean 42–49 bounds command 24576 and classes 64. Only successful lexes reach fits, before class mismatch 5. |
| 7.4 | Gate/Wire.lean 32–41,63–67 and Model.eval. Six lists in wire order, one verdict and a counted canonical field, empty for refusals. |
| 7.5 | Gate/Wire.lean 43–46,63–71. Only code zero includes the doubly counted token structure. Error detail comes directly from step or finish. |
| 7.6 | Gate/Wire.lean 48–52,73–84. Vote defaults to allow/read/none/index 65535. pipeOut includes status, decision, tier, kind, cause, lexCode and big-endian decisive. reject sets deny and unknown tier. |

## Prover evaluation

Gate/Examples.lean contains named Boolean comparisons, each checked with #guard and reported by #eval in verify.log. These evaluations are sanity checks outside the theorem dependencies. examples.py encodes the printed examples from test.py into complete request and expected response bytes. The matcher cases call only the formal matchKey and key, including empty inputs unreachable as canonical paths. The other cases call only Model.response.

| Printed table, in order | Names | Results |
|---|---|---|
| 4, expanding both empty-glob cases | glob1–glob13 | 13 true |
| 5.3, including four allowlist variants | wire1–wire19 | 19 true |
| 6.2, expanding paired inputs | wire20–wire48 | 29 true |
| 6.4, three stages with the given classes | wire49–wire50 | 2 true |

The two hashes and table conversion are reproducible with table.py and the commands in BUILD.md. Independent binary checks in stress.py also exercise every supplied lowercase row, all blank scalars, invalid encodings, and class products of lengths 1–5.
