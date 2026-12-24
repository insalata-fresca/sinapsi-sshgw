# Assurance report

The claim is L1 under the Blood builder brief. Blood checks contracts at runtime, including release mode. A failing precondition or postcondition would trap. These are executable checks on reached calls, not a proof for all inputs. The tests below use standard Blood assertions and pinned verification code. The clean evidence run executed all 28 core and 6 shim tests with zero failures, refusals, skips or lint findings.

## Security invariants

* **I1.** Policy combines the canonical hit with the raw hit at core/path.blood:122–126, skipping a duplicate comparison when the byte strings coincide. The safe comparison applies separately to each spelling. The decision contract requires verdict 5 exactly for the combined protected flag. The protected property forces one spelling safe and the other protected while varying the remaining lists.
* **I2.** The decision contract states both directions of the ALLOW predicate. With fixed allow mode, allow hit and override, changing any of the three deny hits from false to true cannot introduce an allow. The finite test checks all 64 Boolean input states and all eight extensions per state. The monotone property also appends real rules to wire policies. The contract itself checks one decision at a time.
* **I3.** UTF-8 conversion failure goes directly to the contracted denial helper. Only a decoded str reaches decoded_pipeline, which binds the blank predicate at the call site. The next contracts check blank denial, successful lexing and nonempty matching stage counts on ALLOW, then all-READ equivalence in aggregate. Blood refused direct decoding and lexer replay inside a contract under its totality rules, so the checks are distributed over these boundaries. The closed property checks a full request against the conjunction of the prerequisites. It shares production blank and lex, which are also tested separately.
* **I4.** The secret_dominates predicate independently scans to the first secret, requiring denial, unknown tier, secret kind and the correct index. Both aggregate and the aggregated branch of pipeline check this. Earlier failures do not consult classifications beyond structural validation. The test summary model collects candidate indices before choosing the verdict.

## Runtime contract inventory

Locations give the starting line of each clause. R denotes requires and E denotes ensures.

| File | Function and lines | Checked condition |
| --- | --- | --- |
| core/wire.blood | read16 R4 E5 | Two bytes available and quotient/remainder reproduce the big-endian input. |
| core/wire.blood | handle_frame E11 | Nonempty response through 65,536 bytes, statuses 0–5, payload iff success, unknown opcode equivalence for nonempty bodies, operation-specific statuses and success shapes. |
| core/text.blood | key R4 E5 | At most 4,096 bytes, output unit count bounded by bytes and matching emptiness. Callers validate UTF-8 first. |
| core/lower.blood | lower E247 | U+0130 and surrogate units unchanged. |
| core/glob.blood | closure E19 | Keeps reached states and introduces only star states. |
| core/glob.blood | advance R26 | One endpoint per prefix, active final bit a single nonzero token bit. |
| core/glob.blood | matches R46 E47 | Bounded keys and exact empty-pattern semantics with one free LF. |
| core/path.blood | path_request E13 | Only relevant error statuses or a bounded, length-consistent canonical response. Refusals alone have empty paths. |
| core/path.blood | exempt R61, any_glob R79, protected_hit R93 | List count accessible or six list starts present, with bounded text. The structural pass validates the full contents. |
| core/path.blood | decide E102 | I1 and exact mode-dependent ALLOW predicate used for I2, with legal verdict range. |
| core/path.blood | policy R117 E118 | Six groups, bounded raw and canonical lengths, only policy verdicts. |
| core/path.blood | canonicalize R138 E139 | Absolute bounded input, no growth, empty sentinel or rooted path without a trailing slash except root. |
| core/path.blood | evaluate R165 E166 | Six groups, bounded path and size-consistent output envelope with rooted nonempty canonical path. |
| core/lex.blood | boundary R12, redirect R19 E20 | Cursor in range, redirect starts at greater-than and either fails or advances to a valid boundary. |
| core/lex.blood | put16 R38 | Writable count slot and representable count. |
| core/lex.blood | lex R101 E102 | Command cap, limit or bounded code and detail response. lex_shape checks nested segment and token lengths, counts, nonempty stages and exact final cursor. |
| core/pipeline.blood | deny R4 E5 | Valid cause, kind and lexer code combination and exact pre-aggregation denial tuple. |
| core/pipeline.blood | aggregate R29 E30 | 1–64 classes, valid fields, all-READ equivalence, decisive index and I4. |
| core/pipeline.blood | pipeline R58 E59 | Input caps, possible error statuses, eight-byte verdict, nonempty all-READ on ALLOW, early causes deny and aggregated secrets dominate. |
| core/pipeline.blood | decoded_pipeline R72 E73 | Decoded text and class caps, empty implies blank, blank forces classification denial. |
| core/pipeline.blood | after_lex R81 E83 | Lexer envelope and class cap, ALLOW requires successful nonempty matching stages and all READ. |
| shim/main.blood | length R4 | Four accessible bytes before reading the length. |

## Bounds and limitations

The parser checks the complete known payload, including all enum bytes, before returning a cap or semantic error. It stores six list offsets and traverses encoded entries in place. A count does not allocate a list. The path stack stores pre-segment lengths and at most one entry per kept segment. All filter loops are iterative with no recursion. The matcher uses one vector of at most 4,097 endpoints and two 256-word literal masks per active block. Each block consumes up to 63 tokens, so at most five passes over the text suffice per glob. Collapsing consecutive double stars preserves their language and leaves at most two adjacent nullable tokens. This bounds epsilon propagation without backtracking.

The lexer can temporarily encode counts before limits are checked. A command of n bytes has at most n tokens and n separators, so even the pre-limit counts fit u16 at n ≤ 24,576. Buffered token bytes are linear in n. A successful reply is bounded by 5 + 2×64 + 2×512 + 24,576 = 25,733 bytes. Path success uses at most 4,100 bytes and pipeline success uses eight. The shim retains only an incomplete suffix between reads. Operating-system blocking and resource exhaustion are outside this testing claim.

## Property tests

Each row is a separate verify.property call with a fixed seed and trial budget. The implementation uses no assume-based filtering. Finite enumerations are ordinary tests, without a verify.spec exploration claim.

| Source | Name | Seed | Trials | Check |
| --- | --- | ---: | ---: | --- |
| core/glob_tests.blood:54 | glob | 4101 | 1600 | Compare bit-parallel matching with a scalar token DP, using long matching prefixes and arbitrary suffixes. |
| core/glob_tests.blood:74 | unicode | 3101 | 500 | Valid generated text, alternate surrogate arithmetic and idempotent folding. |
| core/security_tests.blood:14 | protected | 5101 | 1000 | I1 with opposite safe and protected spellings. |
| core/security_tests.blood:31 | monotone | 5102 | 1500 | I2 under additions to three rule lists. |
| core/security_tests.blood:70 | stack | 5103 | 750 | Independent segment stack, root escape and idempotence. |
| core/security_tests.blood:133 | aggregate | 6104 | 1400 | Compare all fields with summary model through 64 stages, then inject a secret. |
| core/security_tests.blood:152 | closed | 6103 | 2400 | I3 across raw bytes, Unicode, ASCII, quoted empty tokens and mismatched classes. |
| core/wire_tests.blood:35 | frames | 7101 | 256 | Arbitrary bytes over 1–65,536 including maximum length, opcode bias, determinism and structural checks. |
| core/wire_tests.blood:54 | wire | 7102 | 1200 | Structured requests, truncation, trailing bytes and response parsing. |
| core/wire_tests.blood:85 | quotes | 6101 | 800 | Quoted binary tokens, stage boundaries and descriptor redirection round trip. |
| core/wire_tests.blood:113 | priority | 6102 | 600 | Later syntax errors override expansion and token excess. |

## Unit and wrapper inventory

The following are all non-property test declarations. The full package listings and source-count comparisons are in verify.log.

* core/examples_tests.blood:41 · section 3 UTF16 pairs lower exceptions and every frozen mapping.
* core/examples_tests.blood:51 · section 3 exact whitespace and UTF8 exclusion boundaries.
* core/examples_tests.blood:74 · section 4 anchored glob examples and terminal LF.
* core/examples_tests.blood:95 · section 5 safe keys protected raw paths and default override.
* core/examples_tests.blood:107 · section 5 canonical stack and refusal order.
* core/examples_tests.blood:121 · section 5 allowlist excludes global rules but preserves explicit denies.
* core/examples_tests.blood:139 · section 6 byte tokens quoting comments and literal expansion.
* core/examples_tests.blood:152 · section 6 descriptor elision ampersand and append redirects.
* core/examples_tests.blood:164 · section 6 lexer error codes details and precedence.
* core/examples_tests.blood:186 · section 6 aggregation decisions causes tiers and decisive index.

* core/glob_tests.blood:33 · glob block boundaries preserve closure, carry and high-byte literals.

* core/limits_tests.blood:22 · section 7 input structure outranks limits policy and evaluation.
* core/limits_tests.blood:45 · section 7 path policy caps including cross-list totals.
* core/limits_tests.blood:71 · section 7 commands class caps success and error precedence.
* core/limits_tests.blood:99 · section 7 tokens counted globally only after lex success.

* core/security_tests.blood:51 · I1 I2 all 64 policy hit states and eight deny extensions.
* core/security_tests.blood:116 · I3 I4 every class vector through five segments.


* shim/main_tests.blood:15 · W1 coalesced frames consume exactly their declared lengths.
* shim/main_tests.blood:20 · W2 clean EOF at start or after a complete response.
* shim/main_tests.blood:26 · W3 malformed length and every partial cut exit two without reply.
* shim/main_tests.blood:35 · W5 maximum frame spans reads and preserves arbitrary body bytes.
* shim/main_tests.blood:89 · W4 a complete ordered write precedes each subsequent read.
* shim/main_tests.blood:93 · W4 write failure terminates with exit two.

The class enumeration covers 9,330 nonempty vectors of lengths one through five. The W1, W2, W3 and W5 tests exercise the production loop through Stdio.Capture and check exact output and empty stderr. The W4 script at shim/main_tests.blood:62 accepts only the sequence read, read, write, read, write, read. It supplies fragmented data and fails on premature reads or split, reordered or altered writes. A second run injects a write error.

## Additional release checks

Direct local exercises of the clean ELF passed 73 example and boundary frames, four malformed or truncated streams, 1,810 glob comparisons, a 65,325-byte request body with 254 long globs, 2,344 Unicode path comparisons, 9,330 class combinations and 25,000 random frames. A pipe exercise fed requests bytewise and waited for each complete response before sending the next. The process exited zero on clean EOF with empty stderr. Two initial input generators exceeded the framing cap and elicited exit 2. Corrected generators bounded every frame before the successful reruns. These additional exercises were transient and are separate from the reproducible Blood suite and private scoring.

The earlier L1 binary received a passing receipt for 206,493 checks. The Final binary has a different hash and requires its own receipt.
