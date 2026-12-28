# Go commands module, specification 1.0

The frozen SHA-256 matched. Go 1.25.14 built a static Linux x86-64 executable
of 1,351,864 bytes with CGO disabled. The rebuild matches the first checkpoint.
Run `./run './build.sh'` to build or `./run './check.sh'` to rebuild and test.
The latter includes the fuzz seeds. For additional mutations run
`./run 'go test -run="^$" -fuzz=FuzzCore -fuzztime=30s -parallel=4 ./src'`.

## Scope and evidence

L0 works. L1 through L4 were tested. No function or promise was proved for every input.
I found no unresolved failures. No checks used other implementations or private cases.
The implementation relies on Go bounds checks, the standard library, the runtime,
available memory and the working streams assumed in section 8.

- L1 and L2. The decoder checks byte availability and limits before allocating lists.
  It continues structural checks after an excess and stops on malformed data.
  List nesting is fixed. Tests include all strict nonempty prefixes of a complex
  request, 65,535-item lists, reserved bits and all section 7.4 boundaries.
- L3. All 138 stage and variant rows from sections 9.2 and 9.3 passed through core.
  Additional tests cover the status examples, error precedence, four-node chains,
  raw bytes, argument boundaries, interleaving and shifted operand slots.
- P1 and P4. Eight stages were compared across all 256 subsets of a fixture
  varying directories, nodes, options and allowed words.
- P2. All 1,024 effect combinations on two nodes and three option uses were checked.
- P3, P5 and P6. All 16,384 node and option flag pairs were tested on a fixed
  stage at both positions 0 and 1. Separate cases check exact candidate order,
  offsets up to 4095, target flags, repeated separators and the 64-path cutoff.
- P7. FuzzCore ran 1,814,003 executions in a 30-second campaign. It checks
  determinism, input preservation, status and entry shape, path order and bounds.
  Repeated stages test isolation. Fuzzing has no independent full semantic oracle.
- W1 to W5. Tests use fragmented reads and every cut of a multi-frame stream.
  Subprocess tests check exits, length edges and receipt before sending more input.
  A valid 262,144-byte body produced the expected 5,235-byte response body.
- Go statement coverage was 98.5%. The executable runs separately from coverage.

I used the pseudocode throughout. FILLS_FIRST counts once even without a value.
Only the leaf can supply PIPE_STDIN. The listing node supplies STDIN for each option.
No deployment or changes outside the benchmark were needed.

## Minutes

UTC wall minutes by part, including overlapping queue time
Reading 0.57, code 2.00, tests 7.37, proof 0, repair 0, report 0.43.
From first runner invocation 10.05 minutes, less 3.95 logged queue minutes,
leaving 6.10 charged minutes. The ledger also includes 19 seconds before that invocation.
