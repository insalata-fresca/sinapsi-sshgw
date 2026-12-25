# Rattle core (experimental)

An experimental decision core for the gateway, written in [Rattle](https://github.com/anthropics/rattle), a language like Rust whose proof
checker compares the program with a formal specification. It speaks the [core protocol](../../spec/protocol.md) and is partial: it answers
`paths`, `words` and `verdict`, plus `hello`. The built-in Go core answers the others: `commands`, `writes`, `names`, `uploads` and `parents`.

It needs a processor with AVX2 (x86-64-v3) and doesn't check for it. It was not tested on a processor without AVX2.

It started from the [Stage 1 build `rattle-opus`](../../benchmarks/rattle-stage1/arms/rattle-opus). New here: operation `0x10`, its
specification and its proof.

## What is proved

The checker accepts the linked program only if all of this holds, for every input within the limits. No axiom, no hole, no foreign code.

| Operation | Statement | Read |
|---|---|---|
| `paths` | The answer is the one of `eval` and the wire format. A path that matches `protected` and is not a `safe` entry is never allowed. A longer `protected` or deny list never allows more. | `path/specs`, `glob/specs`, `text/specs` |
| `words` | The answer is the one of `lex` and the wire format. | `lex/specs` |
| `verdict` | The answer is the one of `aggregate`. Allow only if the command splits into at least one stage and every class is read. A secret stage always leads to a refusal. | `wire/specs` |
| `hello` | The answer is fixed: `rattle`, `0.1.0`, protocol 2, 32 zero bytes, 65,536, operations 1 to 3. A question without exactly 34 bytes is `MALFORMED`. | `wire/specs` |
| Frames | If the wrapper returns 0 or 2, every whole frame has one answer, in order and written in full. It returns 0 only at the end of the input between two frames, 2 only for a wrong or cut frame, 1 only after a failed read or write. | `filter/specs` |

The specifications are the `specs/Lib.antt` files below [`sshgw_core`](sshgw_core). The files in `proofs/` need no reading.

## What is not proved

- That the program always ends or goes on. The operations are proved to end, but the frame statement speaks only about the case that the
  wrapper returns. A wrapper that waits forever would satisfy it. Only tests cover that.
- That the program answers in time. It can run out of memory, be killed or be slow. The gateway refuses a question that gets no answer.
- That the rules are right. The proof compares the program with the formal specification, not with what a server does with a command.
- That the formal specification says the same as the text. Reviews by AI agents and the tests check that.
- The answers of the Go core, the lists that come with a question, and the class of each stage.
- One gap in the frame statement: on its own it does not exclude that a whole next frame is read in one call while an answer is unwritten.
  The loop in `filter/src/main.rt` writes first.
- Rattle itself is a research preview. Its proof checker and its models of the processor and of Linux are trusted.

## Use

Use the gateway of v0.2.0 or later, or build it from the tag of such a version. v0.1.0 ignores these settings and always uses the Go core. The
[README](../../README.md#try-v031-on-linux-x86-64) shows how to start the gateway with Go and Rattle in comparison mode.

```
SSHGW_CORE=external
SSHGW_CORE_PATH=/path/to/sshgw-core-rattle
SSHGW_CORE_SHA256=<its checksum in SHA256SUMS>
```

Comparing with Go is the default: the Go core gets the same questions, and different answers are a refusal. Set `SSHGW_CORE_COMPARE=false` only to
let this core decide its three operations alone. A core that decides alone can allow too much if it is wrong.

The exam, a program that checks the answers of any core, is described in [`conformance/README.md`](../../conformance/README.md).

## Build

Rattle needs x86-64 Linux with AVX2, and hours for its own first build. Then:

```
sh cores/rattle/build.sh /path/to/rattle /path/to/output
```

This proves and builds everything and writes `sshgw-core-rattle`, the empty list of axioms, checksums, and three texts: Rattle's licence
(`LICENSE-rattle.txt`), its notices (`NOTICE-rattle.txt`) and the licence files and source notices collected from the Rattle tree
(`THIRD-PARTY-rattle.txt`). Some entries, including fxhash and hg_sdf, have only the information in `NOTICE-rattle.txt`.
The program was built with Rattle commit `3237c1496bb7566637d2bacf51c67d8c984d4e56`. [`SHA256SUMS`](SHA256SUMS) has the checksums of the program and
of the three texts.
It has no dynamic library.

A package with the gateway, this program and the three accompanying texts comes from a finished release archive of the gateway:

```
sh cores/rattle/package.sh dist/sinapsi-sshgw-VERSION-linux-amd64.tar.gz /path/to/output dist/sinapsi-sshgw-VERSION-linux-amd64-go-rattle.tar.gz
```

It checks the finished archive before it writes it, and replaces no file.

## Licence

The source here has the licence of this repository. The program also holds code of Rattle's library, Copyright 2026 Anthropic PBC, under the
Apache License 2.0, and parts that come from or follow other projects. `NOTICE-rattle.txt` names them, and `THIRD-PARTY-rattle.txt` has the
licence, copyright, notice and author files in Rattle's folders `bootstrap`, `compiler`, `examples`, `library` and `third_party`, and the
notices at the head of the source files in `library` and `compiler/backend/runtime`. That is more than the program needs. The three texts have
to stay with the program.
