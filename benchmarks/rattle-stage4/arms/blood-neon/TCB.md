# Trusted Computing Base (`TCB.md`)

Every trusted component required to build, verify, and execute `out/gate` is listed below.

## 1. Zero Unsafe, Zero FFI, Zero Wrapping Overflow in Workspace Source

Audited across all non-test and test files in `core/` and `shim/`:

- `std.Unsafe`: **0 occurrences**
- `extern service` / `ffi:` / `allow_ffi` / `std.ffi` / `@export` / `@c_fn`: **0 occurrences**
- `std.os.Libc` / `std.os.from_raw`: **0 occurrences**
- `@overflow(wrap)`: **0 occurrences**
- `needs { ... }` in non-test `core/`: **0 occurrences** (`core/package.blood` declares `caps: []` and `deps: []`)

## 2. Trusted Source Code in This Workspace

| Item | Location | Lines | Reason Trusted |
|---|---|---:|---|
| Framing I/O shim | `shim/main.blood` | 1–88 | Holds `caps: [.Stdio]` and bridges OS stdin/stdout (`std.sys.Host` -> `std.sys.Stdio.read_in` / `write_out`) to the pure `core.handle_frame` entry point. Performs only 4-byte big-endian length framing (`1 <= len <= 65536`), buffering, exact byte forwarding, EOF exit `0`, and malformed/I/O-error exit `2`; zero payload decoding, policy logic, caching, retries, or stderr output. Tested via deterministic `MockStdio` layer in `shim/shim_tests.blood` (`W1`..`W5`). |
| Static Unicode 15 lowercase table | `core/unicode_table.blood` | 7–306 | Static `[u16; 1172]` arrays generated offline from pinned `rattle-stage1-unicode15-lower.tsv` (SHA-256 `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`). Pure constant data; no I/O or unsafe code. |
| Verification test harness (test-only) | `pkg/verify/` | entire directory | Byte-for-byte unmodified copy of `/opt/blood-src/pkg/verify`, declared exclusively in `test_deps` of `core/package.blood` and `shim/package.blood`. Not linked into `out/gate`. |

## 3. External Toolchain & Runtime TCB

| Item | Version / Identity | Reason Trusted |
|---|---|---|
| Blood compiler & runtime | `blood 0.0.20 (#46d1449e, store vintage #c0ae8ad1)` | Parses, typechecks, capability-checks (`caps: []` / `caps: [.Stdio]`), totality-checks contract predicates, inserts runtime contract and checked-arithmetic checks, and lowers Blood IR to LLVM IR. |
| Pre-alpha ownership checker caveat | Blood `0.0.20` (pre-1.0) | Blood `v0.0.20` is pre-alpha; soundness of ownership, borrow/view lifetime, linear resource, and runtime bounds/contract enforcement depends on the pre-alpha compiler and runtime (`std.rt`). |
| Blood standard library (`std`) | `BLOOD_STD_STORE=/opt/blood/std-store` | Provides `Vec`, `Option`, `std.bytes.Bytes`, `std.mem.take`, `std.sys.Host`, and `std.sys.SystemStdio` (which internally uses `std.os.Libc` / `std.os.from_raw` inside `std/sys/host.blood` to invoke POSIX `read(0)` / `write(1)`). |
| C compiler & linkers | `clang 19.1.7`, `lld 19.1.7`, `GNU ld 2.44` | Compiles LLVM IR / runtime glue and links the native x86-64 Linux ELF binary `out/gate`. |
| System C library & OS kernel | Container `libc` and host Linux kernel | Provides dynamic/static C runtime, heap allocation (`malloc`/`free`), process startup/exit, and pipe/fd syscalls (`read`, `write`, `SIGPIPE` delivery). |
| Sandbox container image | `localhost/stage4-blood-sandbox:latest` (local image, not published) | Provides the pinned offline build and test environment (`--network=none`). |
