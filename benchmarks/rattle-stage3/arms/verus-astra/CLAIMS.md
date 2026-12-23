# verus-astra claims

All line numbers refer to the submitted sources. These are local claims for the two candidate binaries. Acceptance, including the private 206,493 checks and shadow replay, remains with the scoring service.

|Level|Qualifier|Exclusions|Theorem or harness and location|Dependencies|
|---|---|---|---|---|
|L0|native ELF, locally tested|private score pending|shim/main.rs 5–32, tests.rs 1–99|clean build and Rust runtime|
|L1|safe Rust, CAV(TCB-shim)|allocator and toolchain trusted|gate at core/lib.rs 3000, all core functions in INVENTORY.tsv, shim/main.rs 1–32|safe std and vstd, Rust type and borrow checking, no builder FFI or unsafe|
|L2|unbounded|resource exhaustion as in §8|gate at core/lib.rs 3000 and every transitive exec call|whole-crate arithmetic, indexing, call precondition and decreases checks|
|L3|unbounded, all three operations|none within frame domain, framing separate|gate at core/lib.rs 3000–3019 ensures r@ == s_gate(a@), model at 2982|all helper refinements, §3–7 mapping and prover examples in SPECMAP.md|
|L4 I1|unbounded, independent|none within §8|gate ensures security at 3000–3003, i1_protected 3153|path_safe, justified, s_prot, s_key, s_canon, policy decoder|
|L4 I2|unbounded, independent|none within §8|gate 3000, i2_monotone 3161|two instances of security, path_extension 3135, any_extension 3114, prefix 3109|
|L4 I3|unbounded, independent|none within §8|gate 3000, i3_fail_closed 3184|wire_safe, pipeline_safe, aggregate loop at 834, s_key, s_lex, class bytes|
|L4 I4|unbounded, independent|none within §8|gate 3000, i4_secret_dominance 3194|same helpers as I3, no_secret invariant, ready predicate for steps 1–4|
|W1|TESTED|no wrapper proof|shim/main.rs 9–19, tests.rs check and finish|framed multi-request tests|
|W2|TESTED|no wrapper proof|shim/main.rs 10–12,27–32|empty input, boundary EOF after responses|
|W3|TESTED|no wrapper proof|shim/main.rs 13–19,27–32|short headers and bodies, zero, 65537, u32 max, prior response preserved|
|W4|TESTED|no wrapper proof|shim/main.rs 20–23|interactive check reads each complete response before sending next request|
|W5|TESTED|no wrapper proof|shim/main.rs 18–23|exact body assertions, binary data, EOF and stderr checks|

The core has no input precondition. L3 equality uses the complete byte sequence including status. It covers malformed and oversized payloads inside the framing cap, bad policies, unknown opcodes and every evaluation result. The class-loop precondition of at most 64 classes and starting index zero is discharged at the call. The 256-entry prefix condition in I2 is the per-list consequence of the aggregate glob cap. Both compared policies must be valid as in §8. Prechecks and malformed inputs cannot manufacture a pipeline allow.

For independence, the second postcondition on gate constrains the actual return vector. The four lemmas are universal consequences of this postcondition, used twice in I2. The justification relation excludes blockers for a grant and requires an applicable blocker for a denial on an evaluable path. It specifies neither the exact denial verdict nor any canonical payload. The class-loop invariants say no secret has been passed and an allow state has seen only READ. The stripped check removed the seven whole-operation models, all their equality contracts, associated loop facts and all example proofs. All four lemmas and the direct gate contract still passed. See independent.log and strip.py.
