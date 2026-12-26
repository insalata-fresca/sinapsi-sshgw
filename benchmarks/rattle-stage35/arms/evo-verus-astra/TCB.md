# Trust boundary

|Location|Trusted item and reason|
|---|---|
|shim/main.rs 1–4|Entire ordinary Rust crate, unsafe forbidden. Imports std I/O and exit codes.|
|shim/main.rs 5–17|Locked stdin and stdout, sequential framing, first-byte EOF distinction, big-endian decode and length rejection.|
|shim/main.rs 18–25|Allocation, exact body read, call to gate at 20, big-endian length write, exact output and flush.|
|shim/main.rs 26–32|Exit mapping. All wrapper properties are TESTED. CAV(TCB-shim).|
|core/lib.rs 1–2 and whole verus! block through 4395|Pinned Verus front end, builtin proof logic and sequence axioms, compute_only evaluator, arithmetic semantics, SMT translation, Z3, termination checker, borrow checking, compilation and proof erasure. No builder-supplied trusted specifications, unchecked bodies or axioms.|
|core/lib.rs 4–89, 2390, 2481|Pinned vstd and safe Rust Vec contracts for length, indexing, push, creation, set, truncate, clone, deep view and capacity. Includes the toolchain's own trusted library bridges. All user-defined refinements are checked.|
|core/lib.rs 649–807 and 1086–2356|Prose-to-model interpretation and compressed Unicode data. Verus checks the lookup against the embedded equations. Identity with the supplied table relies on the checked input hash, range transcription and row tests. No general Unicode library is consulted.|
|core/lib.rs 4–3527, 4127–4144, 4181–4191, 4280–4298 and 4345–4359, SPECMAP.md|Semantic interpretation of the formal equations and security predicates. The prover checks equality to those equations. Prose correspondence requires audit. Shared transitions can propagate a semantic error to both sides. Concrete prover evaluations, extra mathematical lemmas and executable tests reduce this risk.|
|BUILD.md 20–28, shim/main.rs 1–32, core/lib.rs 1–4395|Pinned Linux x86-64 image, compiler, linker, standard library, allocator, process runtime, OS I/O and machine semantics. Tests and reporting scripts are outside the scored executable.|

No executable recursion depends on the input. Recursive specification and proof calls erase. The lookup tree has fixed depth. The body bounds raw copies and the total size of list data even on malformed requests. At least two length bytes are consumed per parsed entry, so at most 32,768 entries can be materialized before rejection. UTF-16 unit count never exceeds input byte count. Two glob rows each need at most 4,097 cells. Canonical bytes never exceed the absolute path length. A pending lexer output needs at most seven header bytes plus the command bytes and at most four extra bytes per consumed input byte. Valid successful responses have at most five header bytes plus 2×64 segment bytes, 2×512 token length bytes and 24,576 content bytes. Allocation failure and machine exhaustion are outside the formal guarantee per §8. No gate abort was observed.
