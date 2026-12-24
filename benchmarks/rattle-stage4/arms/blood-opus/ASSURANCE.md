# Assurance

Level claimed: **L1**. Nothing here is a formal proof of the filter. Contracts are runtime checks,
properties are random samples with fixed seeds, and the two finite models are exhaustive only over the
small state spaces described below.

## 1. Runtime contracts

All are active in the release binary; a violation traps with exit 101. No contract was violated in any
passing test. Predicates called in a clause must be accepted by the checker as total, so they use bounded
`for` loops and allocate nothing.

### Security invariants

| Invariant | Function | Clause at | What is checked on every call |
|---|---|---|---|
| I1 | `core.path.judge` | `core/path.blood:166` | `Allow` implies neither `KEY(c)` nor `KEY(p)` is protected, recomputed from the real `protected` and `safe` lists |
| I1 | `core.path.decide` | `core/path.blood:151` | `Allow` implies the protected flag is clear |
| I2 (shape) | `core.path.decide` | `core/path.blood:152` | `Allow` implies the deny flags are clear, or the override is set outside allowlist mode |
| I3 | `core.verdict.resolve` | `core/verdict.blood:156` | Allow **if and only if** the command is valid UTF-8, not blank, lexed within the caps into as many segments as classes (at least one), and every class is `READ` |
| I3 | `core.verdict.fold` | `core/verdict.blood:113` | Allow if and only if every class is `READ` |
| I4 | `core.verdict.resolve` | `core/verdict.blood:157` | A `SECRET` class with steps 1 to 4 passed gives `(DENY, SECRET_PATH)` |
| I4 | `core.verdict.fold` | `core/verdict.blood:114` | The deny kind is `SECRET_PATH` if and only if some class is `SECRET` |

I2 compares two policies, so no single call can check it. It is covered by the shape clause above, the
property `I2` and the finite model `growth`.

### Core and wire invariants

| Function | Clauses at | Meaning |
|---|---|---|
| `core.gate.handle_frame` | `core/gate.blood:262`, `:263` | Body is 1 to 65,536 bytes (guaranteed by the shim); response is 1 to 65,536 bytes, status `0x00..0x05`, and has a payload exactly when the status is `OK` |
| `core.gate.encode_pipeline` | `core/gate.blood:189`, `:190` | Input within the output caps; exact encoded length |
| `core.gate.encode_verdict` | `core/gate.blood:221` | Always 8 bytes |
| `core.gate.push_field` | `core/gate.blood:160` | Field length fits its `u16` prefix |
| `core.path.evaluate` | `core/path.blood:181` | A refusal has an empty canonical path; any other verdict has a canonical one no longer than the input |
| `core.path.canonicalize` | `core/path.blood:83`, `:84` | Absolute input; output has no empty, `.` or `..` segment |
| `core.path.decide` | `core/path.blood:153` | Never answers a refusal verdict |
| `core.path.refusal` | `core/path.blood:194` | Only built from a refusal verdict |
| `core.lex.lex` | `core/lex.blood:155` | Every stage has a token, token ends are ordered and cover the text, text no longer than the command |
| `core.lex.redirect_end` | `core/lex.blood:122`, `:123` | Offset in range; result is past the `>` and at a `BOUND` position |
| `core.verdict.fold` | `core/verdict.blood:112`, `:115`, `:116` | Nonempty input; a deny kind exactly on deny; the decisive index is in range, and absent only for allow |
| `core.glob.compile`, `build` | `core/glob.blood:65`, `:74`, `:75` | At most 256 bytes and tokens (guaranteed by the glob cap); the automaton fits its 5 state words |
| `core.glob.tokenize` | `core/glob.blood:46` | No more tokens than units |
| `core.text.scalar_at` | `core/text.blood:18`, `:19` | Offset in range; result is a Unicode scalar value that fits in the remaining bytes |
| `core.text.lower` | `core/text.blood:60` | U+0130 and surrogates never fold |
| `core.text.key_of` | `core/text.blood:80` | A key has no more units than the string has bytes |

## 2. Property tests (`pkg/verify`)

"Reference" is `core/reference_tests.blood`: a slow second implementation of sections 3 to 7 that shares
only the fold table and the output types with the core. It was written by the same author as the core, so
a common misreading of the specification would escape it.

| Name | File | Trials | Seed | Property |
|---|---|---:|---:|---|
| `text` | `core/text_tests.blood` | 4,000 | 301 | Keys, UTF-8 validity and blankness equal versions built on the standard library decoder |
| `glob` | `core/glob_tests.blood` | 6,000 | 401 | Automaton equals the naive matcher |
| `long_glob` | `core/glob_tests.blood` | 3,000 | 402 | Same, for globs up to 256 bytes spanning several state words |
| `self_match` | `core/glob_tests.blood` | 1,000 | 403 | A wildcard-free glob matches itself |
| `evaluate` | `core/path_tests.blood` | 6,000 | 501 | `EVAL` equals the reference; each of the 9 verdicts seen more than 5 times |
| `canonical` | `core/path_tests.blood` | 3,000 | 502 | Canonicalization is idempotent |
| `I1` | `core/path_tests.blood` | 5,000 | 503 | `DENY_PROTECTED` exactly when a spelling is protected; more than 500 protected cases |
| `I2` | `core/path_tests.blood` | 9,000 | 504 | Appending to `deny`, `globalDeny` or `protected` never creates an allow; more than 300 allows and 300 allow-to-deny flips |
| `lex` | `core/lex_tests.blood` | 12,000 | 601 | Lexer equals the reference; each of the 12 result codes seen more than 5 times |
| `lex_bytes` | `core/lex_tests.blood` | 4,000 | 602 | Same on uniform random bytes |
| `quote_round_trip` | `core/lex_tests.blood` | 2,000 | 603 | Single-quoted tokens come back unchanged |
| `aggregate` | `core/verdict_tests.blood` | 8,000 | 701 | Opcode `0x03` equals the reference; every cause and decision reached |
| `I3` | `core/verdict_tests.blood` | 6,000 | 702 | Allow exactly for clean, nonempty, all-read input; more than 300 allows |
| `I4` | `core/verdict_tests.blood` | 4,000 | 703 | A planted `SECRET` always gives `(DENY, SECRET_PATH)`; more than 1,000 cases |
| `frame` | `core/gate_tests.blood` | 12,000 | 801 | Whole frames, some damaged, equal the reference; statuses 0, 1, 2, 4 and 5 reached |
| `short_bodies` | `core/gate_tests.blood` | 12,000 | 802 | Arbitrary bodies up to 25 bytes equal the reference |
| `large_bodies` | `core/gate_tests.blood` | 400 | 803 | Bodies up to 65,536 bytes equal the reference; the maximum size and status 3 are reached |

Large bodies repeat a short drawn pattern; they are not uniformly random.

## 3. Finite models (`verify.spec`, exhaustive)

| Name | File | Space | Checked |
|---|---|---|---|
| `growth` | `core/path_tests.blood` | 216 states: all 64 combinations of the six findings, then any appended matching deny-side rule | I1 and I2 on `decide` |
| `fold` | `core/verdict_tests.blood` | 9,331 states: every class sequence up to length 5 | I3, I4, no lifted deny, and the approval tier on `fold` |

`growth` covers `decide` on flags, not glob matching. `fold` does not cover sequences longer than 5. Each
model has a companion test with a planted bug that must be caught.

## 4. Unit tests

53 tests in `core` (17 properties, 4 model tests, 32 unit tests) and 7 in `shim`. The unit tests cover:

- every row of the tables in sections 4, 5.3 and 6.2, and the examples of sections 3 and 6.4;
- `LOWER` on all 65,536 units, the fold table digest, and UTF-8 boundary cases;
- refusal order, redirections, quoting, deferred expansion and every control byte;
- each cap of section 7.3 at and just past its limit (the frame body cap is tested in `shim`), and the
  status precedence of section 7.2;
- the costliest policy that fits a frame.

## 5. Wrapper tests (`shim/main_tests.blood`)

They run `shim.serve` over in-memory streams. Each also asserts that stderr is empty, except the lockstep test.

| Obligation | Test |
|---|---|
| W1, W4, W5 | Seven frames from 1 to 65,536 bytes, with reads split into 1, 2, 3, 5, 7, 4,096, 65,540 and 1,000,000 bytes |
| W2 | End of input with no frame and after one frame |
| W3 | Lengths 0, 65,537, `0x80000001` and `0xFFFFFFFF`, alone and after a good frame; a complete 65,537-byte frame; input cut at every offset inside a header or body |
| W4 | A stream that fails the read unless every earlier response is already written in full |
| Errors | Failed read and failed write exit 2 |

`shim.main` itself only wires the host streams. It was exercised by hand on the release binary: a
1,000-frame request/response lockstep, `/dev/full` as stdout, and a closed stdin.

## 6. Development aids (not part of the evidence commands)

`devtools/` holds what was used while building. Nothing in the workspace depends on it.

- `model.py`, `edges.py`: a Python model written from the specification and compared with the binary.
  The final binary agreed on 300,000 generated frames plus the edge sets. The slowest frame found took
  about 80 ms.
- `mutants.py`: plants 35 single bugs one at a time. The first run caught 33. The two survivors showed
  missing tests (one list left out of the glob cap, and an off-by-one frame limit); tests were added and
  both are now caught. The other 33 were not rerun after that; no test was removed.
- `evidence.sh`: wrote `verify.log`.

## 7. Known limits

- Properties sample; they do not show absence of defects.
- Termination and memory bounds of the core are argued from its structure (bounded loops, no recursion,
  input caps before any glob is compiled), not proved.
- A failed contract, a failed bounds or overflow check, or memory exhaustion aborts the process.
