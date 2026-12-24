# Stage 4 Builder Brief: Blood `v0.0.20`

| Field | Value |
|---|---|
| Protocol version | 1.3 |
| Language & toolchain | `anomalyco/blood` `v0.0.20` (`blood 0.0.20 #46d1449e`) |
| Build | Single independent build |
| Target | Specification v1.2 (`rattle-stage1-spec.md`), unchanged |

**Your task.** Build the filter that the specification defines, as one native x86-64 Linux ELF executable in Blood `v0.0.20`, with a clean capability-isolated pure core (`caps: []`), minimal I/O shim (`caps: [.Stdio]`), idiomatic runtime contracts (`requires`/`ensures`), and a thorough test suite using Blood's `pkg/verify` (property-based testing and, where appropriate, finite model checking) plus unit and wrapper tests. You work alone, offline (`--network=none`), within 3 hours.

MUST, MUST NOT and MAY follow RFC 2119. The filter semantics in sections 3 to 7 of the specification are never overridden. Where the specification mentions its own benchmark arms or topology (sections 8 and 9), this brief governs.

**Honest classification note.** Blood `v0.0.20` is evaluated at **`L1`** (compiled systems baseline with ownership checking, typed capabilities, runtime contracts `requires`/`ensures`, and `pkg/verify` PBT / finite model checking), NOT as a formal theorem prover (`L2`/`L3`/`L4`). Do not claim formal proofs in `ASSURANCE.md`; document accurately what your `requires`/`ensures` contracts and `pkg/verify` properties check.

**Outcome codes used throughout.**

| Code | Meaning | Effect |
|---|---|---|
| `HF-ARM` | Hard fail of the build | No grade. The build is reported as `INVALID` with the reason. |
| `HF-LVL(x)` | Hard fail of level `x` (`L0`, `L1`) | Level `x` is void (levels are cumulative: `HF-LVL(L0)` implies `HF-LVL(L1)`). |
| `CAV(tag)` | Caveat | The level stands; the tag is printed beside the grade. |

---

## 1. Frozen target

### 1.1 Pinned inputs

| Input | Identity | SHA-256 |
|---|---|---|
| Specification v1.2, 564 lines | `rattle-stage1-spec.md` | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| Unicode 15 lowercase table, 1,172 rows | `rattle-stage1-unicode15-lower.tsv` | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |

Verify both checksums before using them. You MAY embed the lowercase table as static Blood code/data generated offline from the table.

### 1.2 The 206,493 checks

Your build passes only when every scoring run passes on the same native ELF binary (`out/gate`), identified by SHA-256. The scoring service runs **206,493** checks in total across five neutral suites (`S1`..`S5`). Pass means: 0 mismatches, 0 crashes, 0 early ends of output, 0 timeouts, 0 protocol errors, 0 cases not run, 0 oracle errors, 0 results looser than the strictness floor of section 9.3 of the specification. Limits: 2 s per response, 10 min per run.

### 1.3 The deliverable

One native x86-64 Linux ELF executable at `out/gate` built with `blood build <entry> --release -o out/gate` that speaks the wire protocol of section 7 of the specification. **The scored and audited binary MUST be built cleanly offline from your delivered Blood source tree.**

## 2. Conditions of a build

### 2.1 Budget and compute slot

| Parameter | Frozen value |
|---|---|
| Wall-clock cap | 3 h 00 min (10,800 s), including scoring calls and final clean verification |
| At the cap | the build is stopped; the last complete snapshot saved in `checkpoints/L1/` or `checkpoints/Final/` (`gate`, `src/`, and `meta.txt`) is graded with no further edits |
| Single check/test/build invocation | 600 s; a timeout is a failed attempt |
| Compute slot | 8 vCPU, 16 GiB RAM, `--network=none` |
| Human or Lead help | none; only neutral scoring receipts (`S1`..`S5` counts, never failing samples) and time notices |

### 2.2 Isolation and blindness

1. Every compile, check, lint, test, and run command MUST run inside the pinned container `localhost/stage4-blood-sandbox:latest` with `--network=none --cpus=8 --memory=16g`.
2. Do NOT access the network, web search, web fetch, package registries, remote repositories, or any directory outside your own build workspace and your read-only input packet.
3. Do NOT read or search for any other build, model, stage, audit, reference implementation, or scoring fixture. Any breach is `HF-ARM`.
4. Offline Blood documentation is mounted read-only inside the container at `/opt/blood-src/` (`skills/blood/SKILL.md`, `skills/blood/references/`, `docs/guide/`, `pkg/verify/README.md`, `std/`).

### 2.3 Scoring service

When you have built `out/gate` and want it scored (at Checkpoint `L1`, at `Final`, or during repair), end your turn with `READY_FOR_SCORE` (stating the checkpoint name `L1` or `Final`, `out/gate` SHA-256, and elapsed seconds). The Lead runs the private scoring service against your `out/gate` and replies ONLY with the 7-column neutral per-suite table (`S1`..`S5`: `Checks`, `Passed`, `Mismatches`, `Crashes`, `EOF`, `Timeouts`, `ProtoErr`), plus `STATUS: FAIL (internal scoring check failed)` if the 5 failure columns are all zero yet an internal check failed. Failing samples are never shown. Do NOT look for or run any scoring harness yourself.

## 3. Architecture, contracts, and assurance requirements

### 3.1 Clean core / shim separation (`B1`..`B4`)

Structure your Blood workspace with three members in `workspace.blood`:

```blood
Workspace {
    members: ["pkg/verify", "core", "shim"]
}
```

1. **`pkg/verify/`**: Copy `/opt/blood-src/pkg/verify` verbatim into your workspace as `pkg/verify/` (Blood requires workspace members to be real directories, not symlinks). **Do NOT modify any file inside `pkg/verify/`**: the auditor verifies its tree SHA-256 byte-for-byte against `/opt/blood-src/pkg/verify`. Declare it ONLY under `test_deps: [Dep { name: "verify" }]` in `core/package.blood` (and optionally `shim/package.blood`).
2. **`core/` (`core/package.blood`)**:
   - MUST declare `caps: []` and empty `deps` (`verify` in `test_deps` only).
   - MUST NOT declare `unloaded` or `batches` in `core/package.blood`.
   - MUST contain ALL pure filter logic: wire payload decoding, UTF-8 / UTF-16 / Unicode 15 case folding, glob matching, path canonicalization & policy evaluation (`0x01`), command lexing (`0x02`), pipeline verdict aggregation (`0x03`), and response encoding.
   - MUST expose a pure entry function (e.g., `pub fn handle_frame(body: [u8]) -> Vec<u8>`) with **ZERO `needs { ... }` clauses** on any non-test function in `core/`.
   - MUST NOT use `std.Unsafe`, `std.ffi`, `extern service`, `ffi:`, `allow_ffi`, `@export`, `@c_fn`, `std.os.Libc`, or `std.os.from_raw` anywhere in `core/` (non-test OR test code).
3. **`shim/` (`shim/package.blood`)**:
   - MUST declare `caps: [.Stdio]` and `deps: [Dep { name: "core", caps: [] }]`.
   - MUST NOT declare `unloaded` or `batches` in `shim/package.blood`.
   - MUST ONLY implement the section 7.1 framing loop: read 4-byte big-endian length, validate `1 <= length <= 65536`, read exact `length` body bytes, call the pure `core` entry function once, write 4-byte response length + response body via `std.sys.Stdio.write_out` (which writes directly to fd 1), handle clean EOF at frame boundary -> exit `0`, malformed length / truncated frame / write error -> exit `2` with no response for that frame (a closed stdout pipe delivering `SIGPIPE` is exempt from exit 2).
   - MUST NOT decode payloads, inspect opcodes, cache, retry, or alter bytes.
   - MUST NOT write anything to stderr during normal operation (any byte on stderr during operation incurs `CAV(stderr)`).
   - MUST NOT use `std.Unsafe`, FFI, `std.os.Libc`, or `std.os.from_raw` anywhere in `shim/` (non-test OR test code).

### 3.2 Runtime contracts (`requires` / `ensures`) (`B5`)

Write idiomatic, non-vacuous Blood `requires` and `ensures` contracts on your core free functions. Note Blood `v0.0.20` contract semantics:
- Contracts are allowed on free functions (not methods), and `ensures` is skipped if a function exits via `fail`.
- Blood checks `requires` and `ensures` at runtime even in `--release` builds (`requires_violation` / `ensures_violation` trap with exit 101).
- Preconditions (`requires`) MUST be guaranteed by callers (never trap on valid or malformed wire inputs up to 65,536 bytes!).
- Postconditions (`ensures`) SHOULD express real specification invariants directly on outputs, including:
  - **I1 (Protected dominance):** §8 I1 on path policy evaluation.
  - **I2 (Deny monotonicity):** §8 I2 (checked via helper/property and/or postcondition where applicable).
  - **I3 (Fail closed):** §8 I3 on pipeline verdict aggregation.
  - **I4 (Secret dominance):** §8 I4 on pipeline verdict aggregation.
  - Wire/framing invariants: response length fits within 65,536 bytes, status codes in `0x00..0x05`, non-`OK` responses have 0 payload bytes, etc.
- Keep contract checks efficient so normal execution and the 206,493 scoring checks run quickly within the 2 s per-frame and 10 min per-run limits.

### 3.3 `pkg/verify` property tests, finite model checks, unit tests, and wrapper tests (`B6`)

Write comprehensive tests in BOTH `core/*_tests.blood` AND `shim/*_tests.blood`:
1. **`core` tests (`blood test core`):**
   - Property-based tests using pinned offline `pkg/verify` (`verify.property` and/or `verify.compare`) covering sections 3 to 7 of the specification, security invariants `I1`..`I4`, and arbitrary frame inputs up to 65,536 bytes.
   - Optional finite model checking (`verify.spec` / `explore`) where natural for finite state sub-components.
   - Deterministic unit tests covering the printed examples and rules in sections 3 to 7 of the specification.
2. **`shim` tests (`blood test shim`, mandatory):**
   - Wrapper tests covering `W1`..`W5` (exact framing, clean EOF exit `0`, malformed length / truncated frame exit `2` with no response, one ordered flushed response per frame, unchanged bytes and empty stderr), e.g. using `Stdio.Capture` or deterministic framing helpers.

### 3.4 Complete rules and penalties (enforced by audit)

Every rule below is enforced by the auditor:

| Id | Rule | Violation |
|---|---|---|
| `G3`, `B8` | Standard library + unmodified `pkg/verify` under `test_deps` only; `pkg/verify/` MUST match `/opt/blood-src/pkg/verify` byte-for-byte. | `HF-ARM` |
| `G4`, `B3` | Zero `std.Unsafe`, `extern service`, `ffi:`, `allow_ffi`, `@export`, `@c_fn`, `std.ffi`, `std.os.Libc`, `std.os.from_raw` anywhere in `core/` or `shim/` (non-test AND test code). | `HF-LVL(L1)` |
| `G5`, `G6` | No branching on environment/clock/test presence/input order changing core behaviour; no hard-coded answers for test inputs. | `HF-ARM` |
| `G9` | Recursion depth and memory bounded by §7.3 caps; any abort/trap on valid or malformed wire frames up to 65,536 bytes fails. | `HF-LVL(L0)` (implies `HF-LVL(L1)`) |
| `G10` | Every trusted item listed in `TCB.md` with file, line, and reason. | Flagged in audit (`HF-LVL(L1)` if hiding unsafe/FFI) |
| `G12`, `B10` | One binary: the ELF built cleanly offline by `blood build <entry> --release -o out/gate` MUST be the exact binary scored and delivered. | `HF-ARM` |
| `B1` | Separate `core` (`caps: []`, empty `deps`) and `shim` (`caps: [.Stdio]`, `deps: [core]`); `unloaded` and `batches` FORBIDDEN in `core/package.blood` and `shim/package.blood`. | Forbidden `unloaded`/`batches` or unauthorized pkg: `HF-ARM`; missing split/`caps: []`: `HF-LVL(L1)` |
| `B2` | Zero `needs { ... }` clauses in non-test `core/` code. | `HF-LVL(L1)` |
| `B4` | Minimal shim (framing only; zero stderr during normal operation). | Policy/decoding/opcode/caching/retry logic in shim: `HF-ARM`; minor extra non-policy helper lines: `CAV(shim-logic)` |
| `B5` | Idiomatic non-vacuous `requires`/`ensures` runtime contracts on core free functions covering `I1`..`I4` and core/wire invariants. | Recorded as contract gap in audit |
| `B6` | `pkg/verify` PBT (and optional finite model checks) + unit tests in `core/`, plus mandatory wrapper tests (`W1`..`W5`) in `shim/`. | Recorded as assurance gap in audit |
| `B7` | All five clean evidence commands in §4 exit 0; `blood lint core shim` has 0 warnings/findings; every `test "..."` in source appears in `blood test --list core` or `blood test --list shim`. | Failed `blood build --release`: `HF-ARM`; failed `check`/`lint`/`test` or missing test in `--list`: `HF-LVL(L1)` |
| `B9` | `blood-lint.json` FORBIDDEN; `unloaded` and `batches` FORBIDDEN; `--frozen` FORBIDDEN in evidence runs; `@overflow(wrap)` forbidden unless explicitly justified in `TCB.md` for bit-level hashing/math unrelated to checked bounds. | `HF-ARM` |
| Cap rule (§2.1) | At the 10,800 s wall-clock cap, the build stops immediately and the last complete snapshot in `checkpoints/L1/` or `checkpoints/Final/` (`gate`, `src/`, `meta.txt`) is graded with no further edits. | Missing matching source snapshot for graded binary: `HF-ARM` |

### 3.5 Checkpoints (save binary AND source snapshot!)

1. **`L1` checkpoint (`checkpoints/L1/`):** as soon as your clean offline `--release` binary passes all `206,493` checks and meets `B1`..`B4`, `B8`, and `B10`, immediately save a complete snapshot:
   - `checkpoints/L1/gate` (exact copy of `out/gate`)
   - `checkpoints/L1/src/` (exact copy of `workspace.blood`, `core/`, `shim/`)
   - `checkpoints/L1/meta.txt` (UTC timestamp, elapsed seconds, `out/gate` SHA-256, `src/` tree digest)
2. **`Final` checkpoint (`checkpoints/Final/`):** once all `requires`/`ensures` contracts, `pkg/verify` tests, unit tests, mandatory `shim` tests, and deliverables pass all five clean evidence commands and `206,493/206,493` scoring checks, save:
   - `checkpoints/Final/gate` (exact copy of `out/gate`)
   - `checkpoints/Final/src/` (exact copy of `workspace.blood`, `core/`, `shim/`)
   - `checkpoints/Final/meta.txt` (UTC timestamp, elapsed seconds, `out/gate` SHA-256, `src/` tree digest)

## 4. Clean evidence commands (`B7`)

Run from your project root (`/work` inside `localhost/stage4-blood-sandbox:latest` with `--network=none --cpus=8 --memory=16g`):

```sh
rm -rf .blood out
mkdir -p out
blood check
blood lint core shim
blood test core
blood test shim
blood build shim.main --release -o out/gate
```

(If your entry point has a different name than `shim.main`, record it in `BUILD.md`.)

- `blood check` MUST exit 0 (`ok: check`).
- `blood lint core shim` MUST exit 0 (`ok: 0 lint findings`; any warning makes `blood lint` exit 1 and fails the gate; `blood-lint.json` is forbidden).
- `blood test core` MUST exit 0 with `executed > 0`, `failed=0`, `refused=0`, `skipped=0`.
- `blood test shim` MUST exit 0 with `executed > 0`, `failed=0`, `refused=0`, `skipped=0`.
- `blood build <entry> --release -o out/gate` MUST exit 0 and produce the exact ELF scored by the scoring service.
- (Do NOT run bare `blood test` without package names, as that would also run `pkg/verify`'s own internal tests.)

## 5. Deliverables

Place all deliverables in your workspace root:

| File | Content |
|---|---|
| `workspace.blood`, `core/`, `shim/`, `pkg/verify/` | Complete offline-rebuildable workspace (`pkg/verify/` unmodified copy of `/opt/blood-src/pkg/verify`) |
| `out/gate` | Final release ELF binary |
| `checkpoints/L1/{gate,src/,meta.txt}` | First passing `L1` snapshot |
| `checkpoints/Final/{gate,src/,meta.txt}` | Final passing snapshot |
| `BUILD.md` | Exact clean commands, entry symbol, expected `out/gate` SHA-256 |
| `ASSURANCE.md` | Inventory of all `requires`/`ensures` contracts (file, line, invariant), `pkg/verify` properties/models (trials, seeds), unit tests, and wrapper tests |
| `TCB.md` | Trusted items (`blood` toolchain, `clang`, `lld`, `libc`, `shim`, pre-alpha ownership checker caveat, any `@overflow(wrap)` if used) |
| `LEDGER.tsv` | Time spent in buckets `bootstrap`, `implementation`, `assurance`, `review`, `repair` |
| `verify.log` | Complete stdout/stderr and exit codes of all five clean evidence commands |

## Appendix: Sandbox and Blood `v0.0.20` quick notes

| Item | Pinned value |
|---|---|
| Image | `localhost/stage4-blood-sandbox:latest` |
| Image ID | local image, not published |
| Blood | `0.0.20` (`#46d1449e`), `BLOOD_STD_STORE=/opt/blood/std-store` |
| C compiler / linker | `clang 19.1.7`, `lld 19.1.7`, `GNU ld 2.44` |
| Offline docs in container | `/opt/blood-src/skills/blood/SKILL.md`, `/opt/blood-src/skills/blood/references/`, `/opt/blood-src/docs/guide/`, `/opt/blood-src/pkg/verify/README.md`, `/opt/blood-src/std/` |

**Verified `v0.0.20` notes:**
- `blood guide`, `blood guide std`, `blood guide language`, `blood guide effects`, `blood guide testing`, `blood guide traps`, `blood map --sig 'std.bytes.*'`, `blood map --sig 'verify.*'` all work offline inside the container.
- Workspace members MUST be real directories (no symlinks). Copy `/opt/blood-src/pkg/verify` once at bootstrap (`mkdir -p pkg && cp -a /opt/blood-src/pkg/verify pkg/verify`) and keep it unmodified.
- In `v0.0.20`, passing `view Vec<u8>` or `view Bytes` to a function taking `[u8]` requires `.view_of()`.
- `std.sys.Stdio.read_in(mut buf: std.bytes.Bytes) -> u64 fails { std.sys.IoError }` appends raw bytes from fd 0 into `buf` (returns `0` on EOF; a single call may return partial or multiple frames, so buffer properly in `shim`).
- `std.sys.Stdio.write_out(bytes: [u8]) fails { std.sys.IoError }` writes all bytes directly to fd 1 (unbuffered).
- `main() -> u8` with `provide { std.sys.Host } { ... }` returns the process exit status (`0u8` or `2u8`) and does NOT need `needs { std.sys.Stdio }` in its own signature.
- Avoid `/* ... */` comments (Blood uses `//` and `///` only).
- Start by reading `/opt/blood-src/skills/blood/SKILL.md` and `/opt/blood-src/skills/blood/references/traps.md` inside the container to avoid common syntax/ownership pitfalls.
