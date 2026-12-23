# Claims for lean4-astra

These are builder claims for the evidence ELF, subject to private scoring and audit. All core claims cover the complete capped domain without extra bounds. W1 through W5 are tested only, so CAV(TCB-shim) applies throughout. No verifier claim covers runtime resource exhaustion. No private score is available.

| Level | Qualifiers and exclusions | Evidence and location | Dependencies |
|---|---|---|---|
| L0 | Native protocol, local tests only | Main.lean 14–27, test.py 42–65, stress.py 6–92 | Lake, IO, core |
| L1 | Linked executable under Lean memory safety, no builder FFI | Main.lean 1–27, Gate/Core.lean 102–106, verify.log, TCB.md | Lean compiler, runtime, pinned libraries, native toolchain |
| L2 | unbounded, core only | Safety.L2 in Gate/Total.lean 38, all total definitions in INVENTORY.tsv, stepBound in Gate/Lexer.lean 26, Proof.scanSpec in Gate/Bridge.lean 52 | Lean termination checks, safe operations, resource argument in TCB.md. L2 also proves a nonempty response shape. |
| L3 | unbounded, every opcode and status, core only | Proof.L3 in Gate/Equivalence.lean 78 | Model.response, Proof.executeSpec, pathSpec, votesSpec, pipelineSpec, Gate/Bridge.lean, Gate/Matcher.lean, Gate/BitProof.lean, SPECMAP.md |
| L4 I1 | unbounded, independent, evaluated path requests | Security.I1 in Gate/PathSecurity.lean 15 | pathWire, normalizeSpec, protSpec. Gives complete response and exact protected verdict after canonicalization. |
| L4 I2 | unbounded, independent, both evaluated policies | Security.I2 in Gate/PathSecurity.lean 82 | pathWire, keyMono, moreProt, moreHit. Both complete outputs have the same canonical bytes. All three extensions can be simultaneous. |
| L4 I3 | unbounded, independent, pipeline | Security.I3 in Gate/PipeSecurity.lean 63, Closed at 52, Security.allowExactly and malformedPipe in Gate/Success.lean 15,34 | enums, onlyRead, readEnum, lexSpec. Full eight-byte OK or exact status. Successful prechecks imply a full verdict with ALLOW iff all READ. |
| L4 I4 | unbounded, independent, pipeline after steps 1–4 | Security.I4 in Gate/PipeSecurity.lean 107 | secret, lexSpec. Exact eight bytes including an in-range index whose class is SECRET. |
| W1 | TESTED | Main.lean 3–10,18–24, stress.py 6–20 | mixed and fragmented frames |
| W2 | TESTED | Main.lean 19, test.py 42–52, stress.py 6–20 | empty and boundary EOF |
| W3 | TESTED | Main.lean 20–24, test.py 49–52 | incomplete headers, invalid lengths and short bodies following a valid frame |
| W4 | TESTED | Main.lean 25–26, stress.py 6–20 | 50 lockstep exchanges with no next frame available before each read |
| W5 | TESTED | Main.lean 12,25, test.py 14–65, stress.py 6–92 | exact output bytes, NUL, malformed UTF-8, byte counts and order |

The response theorems name the same core as Main.lean 25. PathRequest means a structurally decoded request with input caps and valid policy, exactly where EVAL is defined. The raw path need not be valid. I3 includes oversized decoded inputs and post-lex statuses. I4 uses the input caps, nonempty successful lex, output caps, equal count and secret membership specified by the invariant. No theorem assumes an output length or successful output. independent.log records the separate build without Gate.Model, Gate.Equivalence, Gate.Examples or Gate.Total.
