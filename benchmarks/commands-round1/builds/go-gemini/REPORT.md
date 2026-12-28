# Commands Module Report (Go)

## Summary and Level Reached

- **Language / toolchain:** Go 1.25.14 (`CGO_ENABLED=0`, standard library only, no `unsafe`, no `reflect` in production code).
- **Spec checksum verified:** `b70a91b60704e18c077020696f7c3c552011d05f8159c24ba7c66e89b55159a4`.
- **Reached (tested):** L0, L1, L2, L3, and L4 (P1-P7 and W1-W5), all verified by unit tests, property tests, end-to-end binary tests, and fuzzing.
- **Not reached:** Formal machine-checked proofs (Go is a tested-only toolchain per section 10). No promise is formally proved for every input; every promise below is **tested**.

## Architecture and Artifacts

- **Core (`Process(body []byte) []byte`):** Pure function in `wire.go` (704 lines) and `eval.go` (532 lines). Decodes the entire payload before reporting `LIMIT_EXCEEDED` so `MALFORMED` always takes precedence, without over-allocating once a limit is exceeded. Uses a fixed-size struct key (`nodeKey`) for node path lookups so NUL or arbitrary bytes in stage words cannot spoof multi-word paths.
- **Wrapper (`Run(r io.Reader, w io.Writer) int`):** Frame loop in `wrapper.go` (56 lines) and `cmd/commands/main.go` (11 lines). Uses stdin/stdout only, flushes after every frame, exits 0 on clean EOF between frames and 2 on invalid length or truncated frame.
- **Build & binary:** `build.sh` builds `out/commands` (1,339,576 bytes, static x86-64 Linux ELF) cleanly without network. `checkpoints/first/` holds the first working build.

## Promises Status (Tested, Not Proved)

| Promise | Functions | Status | Verification |
|---|---|---|---|
| L0, L1, L2 | `Process`, `Run` | tested | `TestSpecSection9_4`, `TestSpecSection9_5`, `FuzzProcess` (999k execs), `FuzzRun` (1.08M execs), `TestP7RandomRawBodiesNoPanic` |
| L3 (sections 2-7) | `Process`, `evalStage`, `validateTable`, `decodeRequest` | tested | All section 9.2/9.3/9.4/9.5 examples, all 17 limits at exact boundary, all `BAD_TABLE` rules 1-7, byte-by-byte truncation, `TestArgKindsExhaustive`, `TestSubtleEdgeCases`, `TestMutationKillers` |
| P1-P6 | `Process`, `evalStage` | tested | `TestPromisesP1ToP7` (400 random valid tables + shrinking), `FuzzStructuredPromises` (467k execs) |
| P7 | `Process` | tested | Determinism, no-panic, entry count, and stage independence across `TestPromisesP1ToP7`, `TestP7RandomRawBodiesNoPanic`, `FuzzProcess` |
| W1-W5 | `Run`, `out/commands` | tested | `TestWrapperW1ToW5` (1-byte reader, interactive `io.Pipe` flush test, bad/truncated frames), `TestBinaryEndToEnd`, `FuzzRun` |

## Evidence and Metrics

- **Test suite (`check.sh`):** 2,447 lines across 6 test files; `go vet ./...`, unit/property/binary tests, and 3 fuzz targets all pass.
- **Statement coverage:** 99.5% of package `commands`.
- **Performance:** `BenchmarkProcessSpecTable` ~32.1 us/op (23.5 MB/s) for the full 9-node section 9.1 table with 3 stages.
- **Total production lines:** 1,303 (`wire.go`, `eval.go`, `wrapper.go`, `cmd/commands/main.go`).

## Specification Notes

- No contradictions found in `commands-spec.md`.
- Followed the exact precedence (`UNKNOWN_OPCODE` > `MALFORMED` > `LIMIT_EXCEEDED` > `BAD_TABLE` > stage evaluation) and exact option/argument rules (including 63-byte max for single-dash `WORD_STYLE` names vs 64-byte max for `--` long names, and `URL` scheme ASCII-lowercasing matched byte-for-byte against `words`).
- `Process` treats an empty 0-byte slice as `MALFORMED` (defensive; wrapper rejects length 0 with exit code 2).

## Time Breakdown (`LEDGER.tsv`, UTC)

- `reading`: 2.5 min (15:37:16Z - 15:39:44Z)
- `code`: 2.5 min (15:39:44Z - 15:42:13Z)
- `tests`: 7.2 min (15:42:13Z - 15:49:24Z)
- `report`: 0.6 min (15:49:24Z - 15:50:00Z)
- **Total:** ~12.8 min (excluding container wait time in `wait.log`).
