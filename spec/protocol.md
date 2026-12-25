# Core protocol, version 2

A decision core is a program that answers questions about a command or a path. It reads request frames from standard input and writes
one response frame per request to standard output, in order, and nothing else. It uses no clock, random number, environment, file or
network while it answers. Same rules and same question give the same answer.

Version 2 extends the [Stage 1 protocol](../docs/rattle-stage1-spec.md). Operations `0x01` to `0x03` keep the messages, limits and
status codes of Stage 1.

**State.** The built-in Go core answers all operations by default. On Linux a separate program can answer the operations it advertises,
either alone or in comparison with Go. Go answers the remaining operations.

**What this document is enough for.** Together with sections 3 to 7 of the Stage 1 specification it defines `0x01`, `0x02`, `0x03` and
`hello` completely: a core for these can be written in any language. For `0x04` to `0x08` it defines the messages, not yet every rule
behind the answers. There the Go core in `internal/gate` is the reference, and the texts of the reasons are its own.

## Frames

```
frame    := length:u32 body[length]
request  := op:u8 payload
response := status:u8 payload          # payload only with status OK
bytes    := len:u16 raw[len]
list(T)  := count:u16 T[count]
flag     := u8, 0 or 1
```

Numbers are unsigned and big-endian. `length` counts the body with its first byte, not the four bytes of the length. A request and its
response have at most 65,536 bytes for `0x01` to `0x03`, and at most 262,144 for the others.

End of input between two frames: exit code 0. A length of 0 or above the `maxFrame` of the core, or end of input inside a frame: exit
code 2 and no answer for that frame. A complete request within `maxFrame` but above the limit of its operation: `LIMIT_EXCEEDED`. Each
response is flushed before the length of the next request is acted on.

## Operations

| Op | Name | Question |
|---|---|---|
| `0x01` | `paths` | May this path be read, by the lists that come with the question? |
| `0x02` | `words` | Which words and pipeline stages does this command have? |
| `0x03` | `verdict` | What is the answer for the whole command, given the class of each stage? |
| `0x04` | `commands` | What does each stage do? |
| `0x05` | `writes` | Is this command a write, and may it happen? |
| `0x06` | `names` | Does this path hold a name that is always protected or a denied word? |
| `0x07` | `uploads` | May a file be uploaded to this path? |
| `0x08` | `parents` | Is this resolved folder the one that the write named? |
| `0x10` | `hello` | Who are you, and which operations do you answer? |

### `0x01` to `0x03`

Stage 1 specification, sections 4 to 6 for the answers and 7.4 to 7.6 for the messages.

### `0x04` commands

```
request  := command:bytes directory:bytes allow:list(bytes) deny:list(bytes) stages:list(list(bytes))
response := rawSecret:flag rawPath:bytes directorySecret:flag directoryReason:bytes answers:list(answer)
answer   := class:u8 reason:bytes
```

`stages` is the answer of `words`. It is empty if the command could not be split or has no stage. There is one answer per stage, in
order. `class` is the class byte of Stage 1, section 6.3: `0` read, `1` reversible write, `2` irreversible write, `3` forbidden, `4`
unknown, `5` secret. `reason` is empty for class `0` and not empty for the others.

The question carries no lexer code. When `stages` is empty and a directory is given, the core must split the command again
to determine which refusal takes precedence in the directory check.

`rawSecret` says that the unsplit command names a protected path. That path is in `rawPath`, which is empty otherwise.
`directorySecret` says that the directory, alone or joined with an operand, is protected. `directoryReason` says why and is empty
otherwise. An empty directory is never secret. `allow` and `deny` are the lists of the server.

### `0x05` writes

```
request  := command:bytes directory:bytes read:u8 allow:list(bytes) deny:list(bytes) policy
policy   := prefixesSet:flag prefixes:list(bytes) tokensSet:flag tokens:list(bytes)
            units:list(bytes) roots:list(bytes) siteWords:list(bytes)
response := isWrite:flag refusal:bytes pathsKnown:flag paths:list(operand)
operand  := path:bytes allowDirectory:flag
```

`read` is the decision for the command after the directory check: `0` deny, `1` needs approval, `2` allow.

A list always follows its flag, and with flag `0` it has no entries. Without prefixes every write that the core knows is possible. With
prefixes that are set but empty none is. Tokens that are set, even if empty, also switch on the check for digits outside ASCII.
`siteWords` count in every case.

- A refusal means `isWrite` `1`, `pathsKnown` `0` and no paths.
- Without a refusal `isWrite` is `0` exactly when `read` is allow. A command that isn't a write has `pathsKnown` `0` and no paths.
- A write without a refusal has `pathsKnown` `1`, also when no path needs a check.

Each operand path must be nonempty and absolute. `paths` lists the operands that the gateway checks on the server before the write: the sources of a copy or a move as well as the
destinations, stage by stage in the order of the operands, a redirection target first, repeats included. `allowDirectory` is set where
the operand may be a folder. The gateway compares this list with its own, because a missing entry would skip a check.

### `0x06` names

```
request  := path:bytes words:list(bytes)
response := found:u8
```

Bits of `found`: `1` a name that looks like a credential, `2` a generated file of a package that holds credentials, `4` a store of
records or memory dumps, `8` one of `words`. Other bits are zero.

### `0x07` uploads and `0x08` parents

```
0x07 request := path:bytes allow:list(bytes) deny:list(bytes) words:list(bytes)
0x08 request := file:bytes parent:bytes roots:list(bytes) words:list(bytes)
response     := allowed:flag
```

`words` holds the denied words of the site, then the denied tokens of the server. `parents` allows a file when `parent` is not empty
and equals the folder that the text of `file` names, and when the file passes the roots and the words.

### `0x10` hello

```
request  := protocol:u16 rules:raw[32]
response := protocol:u16 name:bytes version:bytes rules:raw[32] maxFrame:u32 ops:list(u8)
```

The gateway sends protocol 2 and the SHA-256 of its rule file, over the exact bytes of `rules/rules.json`. The core answers with its own
protocol, name, version, checksum, largest request body and operations, independently of the values in the question.
The gateway may send `hello` immediately after any question. In that case it accepts the preceding answer only if the expected
`hello` answer follows it exactly.

- `name` and `version` have 1 to 64 bytes of `A-Z a-z 0-9 . _ + -`.
- `ops` is ascending, without repeats, not empty, and holds only `0x01` to `0x08`.
- 32 zero bytes mean that the core has no rules of its own, because they come with each question. That is allowed only if all its
  operations are in `0x01` to `0x03`.
- `maxFrame` is between 65,536 and 262,144. A core with an operation above `0x03` has 262,144.

## Status

| Status | Name | Meaning |
|---|---|---|
| `0x00` | `OK` | The payload follows |
| `0x01` | `MALFORMED` | Short payload, extra bytes, a flag, class or decision out of range, a stage without a word, or a list with entries that isn't set |
| `0x02` | `UNKNOWN_OPCODE` | The core does not answer this operation |
| `0x03` | `LIMIT_EXCEEDED` | Too large |
| `0x04` | `BAD_POLICY` | A glob is not valid UTF-8 or a `safe` entry is not valid |
| `0x05` | `CLASS_COUNT_MISMATCH` | `verdict`: the number of classes is not the number of stages |

Every status except `OK` has an empty payload and is a refusal. The core goes on with the next frame.

The first that applies counts, in this order: the size of the frame and of the body; `UNKNOWN_OPCODE`; `MALFORMED`, checked over the whole
payload; `LIMIT_EXCEEDED`; `BAD_POLICY`; then the answer. For `0x01` to `0x03` the order of Stage 1, section 7.2, holds.

## Limits

`0x01` to `0x03`: Stage 1, section 7.3. For the others:

| Item | Limit |
|---|---|
| Command, one word of a stage, one path in the answer of `writes` | 24,576 bytes |
| Directory, `path`, `file`, `parent` in a request | 12,288 bytes |
| One entry of `allow`, `deny`, `prefixes`, `tokens`, `units`, `roots`, `siteWords`, `words` | 4,096 bytes |
| Entries in one of these lists | 1,024 |
| Stages, words over all stages | 64, 512 |
| Paths in the answer of `writes` | 512 |
| `rawPath`, `directoryReason`, `reason`, `refusal` | 65,535 bytes |

The limit for the whole body holds as well. A command with more than 64 stages or 512 words is refused, whichever core is used.

## What the gateway does

For a command it asks `words`, then `commands`, then `verdict`. The reason of the answer belongs to the deciding stage. `directorySecret` can
only turn an answer into a refusal. For `read_file` it checks `names` first, then `paths`. A different canonical spelling also gets a package name check.

- **The core decides, the gateway checks that its answers fit together.** The words must come from the command in their order, a verdict must
  fit the classes, a canonical path must be the one that was asked about. These checks only refuse. They don't show that an answer is right: a
  core that is wrong but consistent is found only by tests or by comparing two cores.
- **A core that does not answer is a refusal.** Late, closed, too short, too long, extra bytes, unknown status, a contradiction: the
  question is refused, the program is stopped, and nothing more is read from it. A valid status other than `OK` refuses only its question.
- The gateway never changes silently to another core.
- An operation that the chosen core does not name in `hello` stays with the built-in Go core. The gateway shows that.
- In compare mode two cores get the same bytes. Different answers are a refusal, and the difference is logged without the command.
