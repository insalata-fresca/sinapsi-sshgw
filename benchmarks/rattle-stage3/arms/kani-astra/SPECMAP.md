# Specification correspondence

All locations below are in src/. “Model” means the definitions checked under Kani and exercised by the local differential tests. The comparison uses only the frozen text and the supplied lowercase table. Domain restrictions are in CLAIMS.md and BOUNDS.tsv. This map does not extend them.

| Frozen clause | Model and validation | Executable |
|---|---|---|
| §3 RFC 3629 | predicates.rs:3 text recognizes the legal lead, second-byte ranges and remaining continuations. E0, ED, F0, F4 are distinct. | lib.rs:13 reconstructs scalars, checks minima, maximum and surrogate gap |
| §3 UNITS, LOWER, KEY | policy_spec.rs:4–64 parses the pinned hexadecimal rows, searches by unit, preserves U+0130 and surrogates, expands a supplementary scalar before comparing. All calls take valid input. | path.rs:6 uses encode_utf16 and lower.rs generated directly from the table |
| §3 blank | predicates.rs:3–39 matches the exact UTF-8 spellings of the listed scalars, including NEL, NBSP, U+1680 and U+3000. Empty is vacuously blank. | lib.rs:13 tests decoded scalar values |
| §4 tokens | policy_spec.rs:65 language greedily pairs adjacent stars, interpreting any other non-question unit literally, including brackets and backslash. | path.rs:9 |
| §4 languages, anchoring, LF, ANY | For each reachable prefix end, language enumerates every legal next end. STAR excludes slash, DSTAR excludes LF, QMARK excludes slash. The accepting positions are the full input and, only with terminal LF, one shorter. any at :99 is existential. | path.rs:9 updates the DP row in place, :90 uses the leading-slash restriction for 0/1-byte rules |
| §5.1 lists and policy validity | policy_spec.rs:197 response parses lists in wire order, then checks all caps, then UTF-8 and the two permissible safe ranges. | path.rs:117,162 accumulate errors and hits without publishing them until the whole body is consumed |
| §5.2 steps 1–5 | policy_spec.rs:128 eval checks relative, UTF-8, wildcard, then stores surviving component intervals, refusing excess pops. It joins them under a single leading slash. Refusal returns empty bytes. | path.rs:47 canonical uses the emitted prefix as the stack |
| §5.2 PROT and step 6 | policy_spec.rs:109 compares each safe ASCII unit sequence with the full key. eval tests both spellings. | path.rs:90,117,162 maintains separate hits and exemptions |
| §5.2 steps 7–9 | eval chooses mode by allow-list cardinality. In default mode override suppresses the union of both denies. In allow mode the allow hit is required before testing server deny. | path.rs:162 |
| §5.3 | validation.rs:16 passes the printed policy with the allowlist added only for the last four examples. | tests/spec.rs:69 |
| §6.1 LEX | predicates.rs:96 lexer concatenates token data, records token end offsets and stage cuts. Quote entry starts even an empty word. Inside double quotes, backslash pairs collapse, escaped quote fails, dollar/backtick report detail. Single quotes protect all content. | lex.rs:3 emits reserved length fields and token bytes directly |
| §6.1 END, controls and expansion | The finish macro closes a token on SP/TAB, pipe or successful ampersand redirect. Empty stage, comments at token start, semicolon, controls with detail and redirection errors return immediately. Expansion marks * ? [ and initial or post-equals tilde. Unterminated quote precedes empty final stage, then deferred expansion. Other bytes are opaque. | lex.rs:3 |
| §6.1 REDIR and BOUND | predicates.rs:41,44 check digit suffix, optional second greater-than, SP/TAB, literal /dev/null, boundary at EOF/SP/TAB/pipe. N is at least command length plus one, so N ≤ 10 rules out a ten-byte file redirect. Descriptor digits are rolled back, ampersand syntax preserves the word. | lex.rs:3 destination states track whitespace, literal, boundary and digits |
| §6.2 | validation.rs:25 evaluates lexer and model.rs:69 encode, including all paired examples and both zero-segment cases. | tests/spec.rs:69 |
| §6.3, §6.4 steps 1–4 | model.rs:108 pipeline applies text, lexer, zero segments, output limits and count in order. Earlier returns ignore classifications after wire validation. Expansion or raw hit selects secret on lexer failure. | lib.rs:83 |
| §6.4 steps 5–6 | model.rs:37 fold selects the lowest secret index, otherwise lowest classification block, otherwise highest writer index and maximum tier by reverse scan. READ-only selects ALLOW and no index. model.rs:25 builds all eight bytes including status. | lib.rs:58 forward fold stops at the first secret |
| §7.1 | model.rs:138,141 use network order, slice by declared length, and distinguish payload from trailer. The input is a nonempty body. Process framing is outside this model. | main.rs:1–27, lib.rs:6–12,83 |
| §7.2 precedence | model.rs:141 and policy_spec.rs:197 select unknown before known-op parsing, malformed before limits, bad policy before evaluation. Class and flag validation precede prechecks. Nonzero status uses Answer::start alone. | lib.rs:83 and path.rs:162 |
| §7.3 | model.rs:69,108,141 and policy_spec.rs:197 check 24,576 command bytes, 64 classes, 64 segments, 512 tokens, 4,096 path bytes, 256 globs/bytes and 32 safe entries of at most 256 bytes each. Caller enforces 1..65,536. | same dispatch, lex.rs:3, path.rs:117 |
| §7.4 | policy_spec.rs:197 serializes the verdict and canonical bytes. The finite singleton specialization at :265–330 groups the 128 one-byte UTF-8 values by MATCH and KEY, checks that no rule matches raw /., and evaluates both policy modes by eval on class representatives. Invalid bytes remain BAD_POLICY. | path.rs:162 |
| §7.5 | model.rs:69 encodes code/detail, then segment, token and byte counts only for code 0. | lex.rs:3 |
| §7.6 | model.rs:25,37,108,141 implement flag and class enums, all decision, tier, deny kind, cause and lexer codes and big-endian index including 65535. | lib.rs:58,83 |

## Printed examples

The triplets and full expected bytes are transcribed in examples.rs:1–95. The Kani Rust frontend evaluates the finite model using const functions for these concrete inputs. CBMC checks the resulting values against the independently transcribed expectations in validation::printed_examples (validation.rs:39–86). The comparisons themselves run in the harness. This relies on frontend constant evaluation, including for the singleton truth tables. No precomputed answer table enters the executable.

* §4 gives F T T F T T F T T F T T T, splitting the final row into two. Three additional literal/star checks give T F T.
* §5.3 gives 0 0 5 5 5 5 8 0 0 0 4 1 1 2 3, then 0 7 6 5. Every canonical byte and length is compared.
* §6.2 gives codes 0 0 2 0 0 7 0 0 0 0 0 0 3 6 6 6 6 5 5 10 4 10 11 11 0 0 0 0 0. The comparison includes status, detail (including dollar), counts, lengths, empty tokens, NUL and invalid UTF-8.
* §6.4 gives complete bodies 00 01 02 00 00 00 00 02 and 00 00 03 01 00 00 00 02 for the two printed class sequences.

## Independence

I1 and I2 use direct response predicates on pairs of actual frames. On the stated one-byte domain a single token cannot consume a leading slash except a literal slash. The canonical key is slash. Neither // nor /. admits a one-token match and neither ends in LF. For / the two keys coincide. These facts suffice to state PROT independently. I3 and I4 use predicates.rs, the class list and the returned bytes. The fixed 19-stage command is ASCII, nonblank and consists of 19 nonempty single-token stages. Deleting model.rs, policy_spec.rs, validation.rs, their dependent tests and harnesses and the fold equality in wide_pipeline leaves the direct assertions intact. No such deletion changes release code.
