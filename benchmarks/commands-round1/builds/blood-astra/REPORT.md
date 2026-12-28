# Commands v1.0 in Blood v0.0.20

The frozen specification matched the required SHA-256 before implementation and after testing.
L0 passed a clean release build and protocol tests. No known failing cases remain.
L1 through L4 are tested. No function or promise is proved for all inputs.
The code trusts Blood's type and ownership checks, compiler, runtime, standard library
and working standard streams. There is no unsafe code or foreign application code.

Run `./run './build.sh'` to build or `./run './check.sh'` to rebuild and test.
The compiler driver adds clang's -static flag. The final x86-64 Linux ELF is 823528 bytes.
readelf showed no interpreter or dynamic section. The first checkpoint predates static linking.
Use the unchanged pkg/verify dependency with either source tree. It is test-only.

## Design and checks

core.answer has no capabilities. The decoder borrows byte spans, grows lists only for
decoded items, and records excess counts while still checking for malformed input.
Only fully decoded requests within limits reach table validation and the stage walk.
Duplicate checks are pairwise within the bounded table. There is no recursive traversal.
Option values are checked immediately. Bindings retain word order until FILLS_FIRST
is known. Path collection saturates at 65 while later operands still get validated.
The group and leaf flags are combined only for inherited checks. No spec conflict found.
shim.serve retains read-ahead, writes a complete reply directly, then advances.

Runtime contracts check the response length in answer, header width in shim.length,
and class/code consistency, diagnostics, path count, strict ordering and nonempty
in-word suffixes in walk. A contract violation would terminate the process.
A clean ./check.sh run passed with zero lint findings and five Blood tests, including
two verify properties with 1024 and 2048 trials. Python tests exercised the release ELF.

- 149 section 9 examples, variants and status cases, 764 structure and limit cases,
  73 additional semantic cases, 720 option forms and 2005 generated or maximum cases.
- 16384 policy combinations check effects, priority, selectors, sends, targets and
  pipe exceptions. 256 reduction cases vary nodes, options, words and directories.
- In total 20351 exact responses cover P1 through P6 and stage independence.
- P7 also has 12006 mutated or arbitrary requests run twice, with structural checks.
- W1 through W5 have stream cuts, empty input, bad and boundary lengths, mixed
  frames, read-ahead and replies checked before stdin closes.

## Time

UTC intervals are in LEDGER.tsv. Wall minutes include overlapping sandbox waits.
Reading 2.43, code 5.15, tests 12.83, repair 1.78, proof 0, report 1.43.
The runner logged 19.70 minutes of queue time. Some coding and test writing occurred
while queued, so wall time is more representative of effort than subtracting all waits.
