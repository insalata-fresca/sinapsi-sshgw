# Blood

The container has Blood `v0.0.20` without network. Offline help: start with `/opt/blood-src/skills/blood/SKILL.md` and `/opt/blood-src/skills/blood/references/traps.md`, then `/opt/blood-src/docs/guide/`, `/opt/blood-src/pkg/verify/README.md`, `/opt/blood-src/std/`. `blood guide` and `blood map --sig '...'` work offline.

Once at the start: `mkdir -p pkg && cp -a /opt/blood-src/pkg/verify pkg/`. `workspace.blood` needs `members: ["pkg/verify", "core", "shim"]`, as real folders, no symlinks. `pkg/verify` stays unchanged and is only a test dependency.

```sh
rm -rf .blood out && mkdir -p out
blood check
blood lint core shim
blood test core
blood test shim
blood build shim.main --release -o out/commands
```

Don't run `blood test` without a name: it would also run the tests of `pkg/verify`. Keep the pure part in `core` with `caps: []`, and only the frame loop in `shim` with `caps: [.Stdio]`. No `std.Unsafe`, no foreign code, no `std.os.Libc`, no `std.os.from_raw`.

Known traps of this version: passing `view Vec<u8>` or `view Bytes` to a function that takes `[u8]` needs `.view_of()`. `std.sys.Stdio.read_in` adds raw bytes to a buffer, returns 0 at the end of input, and one call may bring a part of a frame or several frames. `write_out` writes all bytes directly. `main() -> u8` with `provide { std.sys.Host } { ... }` returns the exit code. Comments are only `//` and `///`. Trial `k` of a property with seed `s` uses `s + k`: take seeds that are far apart. `requires` and `ensures` are checked while the program runs, and a violation ends it with exit code 101: they are not proofs, and a wrong one is a crash.
