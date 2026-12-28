# Commands in Rust

The specification SHA-256 matched START.md. The build uses Rust 1.100.1 and std only.
Run `./run './build.sh'` to build or `./run './check.sh'` to rebuild and test.
The early checkpoint includes the original working source, script and binary.

## Evidence and scope

L0: built and exercised the protocol on the x86-64 Linux executable.
L1: safe Rust throughout, with unsafe code forbidden at the crate root.
L2: tested termination and panic freedom with overflow checks enabled.
L3: tested exact response bytes, including all 138 stage and variant rows,
status precedence, limit boundaries, binary strings and competing errors.
L4: tested P1 through P7 and W1 through W5. No function or promise has a
machine-checked proof for every input. No known missing behavior.
These results rely on the Rust compiler, standard library, allocator and working streams.

## Why the bounds hold, by inspection

Decoder reads use checked splits. Each list iteration consumes bytes or fails.
Nesting depth is fixed. Allocation follows decoded elements, never a bare count.
Malformed input wins even after a limit was crossed. Only validated tables reach evaluate.
Each stage has a verb. The walk advances one or two words and clusters advance one byte.
The 128-option cap bounds the seen-bit shift. A separate value is checked before indexing.
FILLS_FIRST implies slots and positive max, so max minus shift cannot underflow.
Excess count puts that index inside the operand list. Accepted operands imply slots.
Candidate offsets refer to nonempty path values or nonempty suffixes of words.
The response body is bounded by 3 + 16 * (7 + 64 * 5) bytes.

## Tests

Constructed readings vary effects and flags over 30,000 pipelines (P1-P3, P5-P7).
All 256 subsets of a small table were tested against 24 stages (P1, P4).
Seeded fuzzing checks deterministic output and response structure on bit flips,
20,000 mutated messages, 20,000 arbitrary payloads and maximum bodies (P7).
Stream tests drive the binary through EOF, truncations, invalid sizes and mixed frames.
A one-byte reader and writer also enforce flush order directly in frames (W1-W5).
The first expanded test build needed explicit byte-slice conversions in its fixtures.
Final check passed all 15 tests. The static PIE is 1,217,504 bytes.

## Minutes

Gross ledger minutes including queues: reading 0.67, code 2.70, tests 5.65,
proof (manual review) 0.65, repair 0 (fixture edits included in tests), report 0.33.
From first run: 9.67 elapsed, 3.70 queued, 5.97 charged per the wait rule.
