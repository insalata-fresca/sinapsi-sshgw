# Trusted computing base

| Item | Where | Why it is trusted |
|---|---|---|
| Blood compiler, checker and runtime `0.0.20 (#46d1449e)` | `/opt/blood` | Produces the binary and enforces ownership, capabilities, bounds, overflow and contracts. It is pre-alpha; its ownership checker is not verified, so memory safety rests on it being right |
| Blood standard library and its precompiled store | `/opt/blood/std-store` | `Vec`, `Bytes`, `Reader`, slices and `Stdio` use unsafe code and foreign calls internally |
| `clang` 19.1.7, `lld` 19.1.7 | container | Code generation and linking |
| glibc (`libc.so.6`), the dynamic loader, the Linux kernel | runtime | The binary is dynamically linked and reads and writes through them |
| x86-64-v3 CPU | runtime | Blood's documented Linux x86-64 target; an older CPU may fault |
| `std.sys.Host` | `shim/main.blood:50` | The only place host services are wired; the manifest limits it to `.Stdio` |
| `std.sys.Stdio.read_in` | `shim/main.blood:39` | Trusted to append exactly the bytes read and to return 0 only at end of input |
| `std.sys.Stdio.write_out` | `shim/main.blood:29` | Trusted to write every byte, unbuffered, or fail |
| Framing loop | `shim/main.blood:18`, `:36` | Tested by W1 to W5, not proved |
| Fold table | `core/fold_table.blood` | Generated data; a test pins it to the frozen SHA-256 |
| `pkg/verify`, `std.crypto.sha256` | tests only | Trusted for test verdicts; not linked into the binary |

Not used anywhere in `core/` or `shim/`, tests included: `std.Unsafe`, `extern service`, `ffi:`,
`allow_ffi`, `@export`, `@c_fn`, `std.ffi`, `std.os.Libc`, `std.os.from_raw`, `@overflow(wrap)`.
`core` declares `caps: []` and has no `needs` clause.
