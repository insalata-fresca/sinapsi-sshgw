# What does this command do? Specification of the commands module

Version: 1.0. Frozen by checksum.

## 1. Purpose

This module says what each stage of a shell pipeline does, according to a table: read, a write that can be undone, a write that can't, something forbidden, or something unknown. It also says which parts of the words are paths, so that another module can judge them.

The table comes with each question. No tool, option or path rule is built in. Whether a table describes real tools correctly is outside this specification. The splitting of a command into words is done before and is an input here.

You implement this document alone. Nothing else is needed: no other source, fixture or test. Some rules are strict on purpose. Implement them as written. If two sentences seem to disagree, say so in your report and follow the pseudocode.

Conventions: MUST, MUST NOT and MAY follow RFC 2119. Byte values are hexadecimal. Strings are byte strings and need not be valid UTF-8. `++` joins strings or lists. Indices count from 0. Numbers on the wire are unsigned and big-endian. Every tool, option, path and host in the examples is invented.

## 2. Question and answer

A question holds a `table` (section 3) and `stages`: a list of stages, each a nonempty list of words. Words may be empty. The stage with index `pos` is stage number `pos` of the pipeline.

The answer holds one entry per stage, in order: `(class, code, detail, word, paths)`.

| Class | Name | Meaning |
|---|---|---|
| `0` | `READ` | understood, only reads |
| `1` | `REVERSIBLE` | understood, writes something that can be undone |
| `2` | `IRREVERSIBLE` | understood, writes something that can't be undone |
| `3` | `FORBIDDEN` | understood, never allowed |
| `4` | `UNKNOWN` | not understood |

`code` is `0x00` for the classes 0, 1 and 2, and names the reason for the classes 3 and 4 (section 6). `word` is the index of the word that caused it, or `0xFFFF` for none. **Unless a rule says otherwise, `detail` is `0x00` and `word` is `0xFFFF`.** `paths` is empty for the classes 3 and 4.

An entry of `paths` is `(word, offset, flags)`. It names the bytes of that word from `offset` to its end. The caller must have each of them judged before it acts on the class. Flag bit 0 is `RECURSIVE`: the command walks everything below that path.

The entry of a stage depends only on the table, the words of that stage and `pos`.

## 3. The table

```
Table   := verbDirs: list of strings
           nodes:    list of Node
Node    := path:     list of 1 to 4 words      # [verb] or [verb, sub, ...]
           kind:     LEAF | GROUP
           effect:   0, 1, 2 or 3              # a class of section 2, never UNKNOWN
           flags:    set of node flags
           min, max: number of operands
           slots:    list of up to 4 Arg
           options:  list of Option
Option  := name:     string, the full spelling with its dash or dashes
           mode:     NONE | ATTACHED | SEPARATE | EITHER | OPTIONAL
           effect:   0, 1, 2 or 3
           flags:    set of option flags
           arg:      Arg                       # present only when mode is not NONE
Arg     := kind:     PATH | NUMBER | WORD | HOST | URL | TEXT
           flags:    may hold TARGET
           seps:     up to 4 bytes
           words:    list of strings           # used by WORD and URL
```

A `LEAF` takes operands. A `GROUP` takes a subcommand word and no operands: the verb `tool` is the node `[tool]`, its subcommand `show` is the node `[tool, show]`.

| Node flag | Meaning |
|---|---|
| `DASHDASH` | the leaf accepts `--` |
| `INTERLEAVE` | options may follow operands |
| `WORD_STYLE` | a word with one dash is one option name, letters are never grouped |
| `STDIN` | `-` is allowed where a path is expected, and means standard input |
| `SENDS` | the command can send data out |
| `RECURSES` | the command always walks folders |
| `NEEDS_SELECTOR` | at least one option with `SELECTOR` must be used |
| `PIPE_STDIN` | after a pipe and without a target, the command reads the pipe and walks nothing |

| Option flag | Meaning |
|---|---|
| `REPEATABLE` | the option may be used more than once |
| `SENDS` | with this option the command can send data out |
| `RECURSES` | with this option the command walks folders |
| `FOLLOWS` | with this option a walk follows links |
| `SELECTOR` | the option satisfies `NEEDS_SELECTOR` |
| `FILLS_FIRST` | the option gives what the first operand would give |

`DASHDASH`, `INTERLEAVE`, `WORD_STYLE`, `STDIN` and `PIPE_STDIN` count only on the node that carries them. `SENDS`, `RECURSES`, `NEEDS_SELECTOR` and the effect count when any node of the chain (section 4) carries them.

Modes: `ATTACHED` means `--x=v` or `-xv`. `SEPARATE` means `--x v` or `-x v`. `EITHER` means both. `OPTIONAL` means an attached value or none. `NONE` means no value.

### 3.1 Kinds of arguments

`IN(v, arg, node)` says whether the string `v` fits `arg`. `node` is the node that lists the option, or the leaf for an operand.

| Kind | `v` fits when |
|---|---|
| `PATH` | `v` is not empty, and if `v` is `-`, `node` has `STDIN` |
| `NUMBER` | an optional `+` or `-`, then 1 to 18 ASCII digits, nothing else |
| `WORD` | `v` equals one of `words` |
| `HOST` | 1 to 253 bytes of `A-Z a-z 0-9 . _ : -`, the first one a letter, a digit or `:` |
| `URL` | `v` is `s ++ "://" ++ r`, split at the first `://`; `s` with `A-Z` changed to `a-z` equals one of `words`; `r` is not empty; every byte of `v` is in `0x21..0x7E` and none of `{ } [ ] \` |
| `TEXT` | always, also when `v` is empty |

### 3.2 Bad tables

A table is bad when any of these holds. The status is then `BAD_TABLE`. The whole payload is decoded and checked by section 7.3 before that, and no stage is read after it. The rules hold for every node, also for one that can't be reached.

1. A `verbDirs` entry is neither `/` nor `/` followed by nonempty parts joined by single `/`, or one of its parts is `.` or `..`, or it holds a byte outside `0x21..0x7E`.
2. A word of a node path is empty, holds a byte outside `0x21..0x7E`, holds `/` or `=`, or starts with `-`.
3. Two nodes have the same path, or two options of one node have the same name.
4. An option name has a wrong spelling. A long name is `--` and then 1 to 62 bytes of `A-Z a-z 0-9 . _ -`, the first of them not `-`. A short name is `-` and one ASCII letter or digit. On a `WORD_STYLE` node, `-` and then 1 to 62 bytes of `A-Z a-z 0-9 . _ -`, starting with a letter or digit, is a valid name too.
5. A `LEAF` has `min > max`; or `max > 512`; or no slots and `max` not 0; or slots and `max` 0; or an option with `FILLS_FIRST` and fewer than 2 slots.
6. A `GROUP` has `min` or `max` not 0, or slots, or an option with `FILLS_FIRST`.
7. An `Arg` has `TARGET` on a kind other than `PATH`; or `words` on a kind other than `WORD` and `URL`; or an empty string in `words`.

Allowed, not bad: a node without its parent, an empty `words` list, repeated `words`, repeated `verbDirs` entries, a `GROUP` with the flags of a leaf.

## 4. Reading a stage

`t[0..n)` are the words of the stage, `n >= 1`. Reading ends with one code, or with a **reading**: the chain of nodes, the options used, and the arguments. Reading goes from left to right, never goes back and never tries a second way. The first problem ends it. Its class is `UNKNOWN`.

Verbs, subcommands, option names and `words` match byte for byte. There is no abbreviation, no prefix, no change of case and no other node to fall back to.

### 4.1 The verb

Let `w = t[0]`. If `w` holds no `/`, the verb name is `w`. Otherwise the verb name is what follows the last `/`, possibly nothing, and `w` MUST equal `d ++ "/" ++ name` for some `d` in `verbDirs` other than `/`, or `"/" ++ name` if `/` is in `verbDirs`. Else `VERB_DIRECTORY` at word 0.

The chain starts with the node whose path is `[name]`. Else `UNKNOWN_VERB` at word 0.

### 4.2 The walk

```
node := first node; ended := false; ops := []; i := 1
while i < n:
  w := t[i]
  if not ended and w == "--":
      if ops is not empty and node lacks INTERLEAVE:  stop OPTION_AFTER_OPERAND at i
      if node is GROUP or node lacks DASHDASH:        stop DASHDASH_REFUSED at i
      ended := true; i := i+1
  else if not ended and length(w) >= 2 and w[0] == '-':
      if ops is not empty and node lacks INTERLEAVE:  stop OPTION_AFTER_OPERAND at i
      i := the next index given by section 4.3
  else if node is GROUP:
      node := the node with path (node.path ++ [w]), else stop UNKNOWN_SUBCOMMAND at i
      append node to the chain; i := i+1
  else:
      append (i, w) to ops; i := i+1
if node is GROUP:                                     stop MISSING_SUBCOMMAND
```

A single `-` is never an option. Options of a `GROUP` stand before its subcommand word. After that word only the options of the new node exist. After `--` every word is an operand, also a second `--`.

### 4.3 Options

`w = t[i]`, `node` is the current node. The next index is `i+1`, or `i+2` when a separate value is taken. A stop is at word `i` unless said otherwise.

**Long form,** when `w` starts with `--` or `node` has `WORD_STYLE`:

1. Split `w` at its first `=` into `name` and, if there is an `=`, the attached value `v`.
2. `name` MUST equal the name of an option `o` of `node`, else `UNKNOWN_OPTION`.
3. If `o` was already used on this node and lacks `REPEATABLE`: `REPEATED_OPTION`.
4. With `=`: mode `NONE` stops with `UNEXPECTED_VALUE`, mode `SEPARATE` with `VALUE_FORM`, every other mode takes `v`, also when it is empty.
5. Without `=`: modes `NONE` and `OPTIONAL` take no value, mode `ATTACHED` stops with `MISSING_VALUE`, modes `SEPARATE` and `EITHER` take a separate value.

**Cluster form,** for every other `w`. For `j` from 1 to the last byte of `w`:

1. `"-" ++ w[j]` MUST equal the name of an option `o` of `node`, else `UNKNOWN_OPTION` with detail `w[j]`.
2. If `o` was already used on this node, also earlier in this word, and lacks `REPEATABLE`: `REPEATED_OPTION`.
3. Mode `NONE`: go on with the next byte.
4. Every other mode ends the cluster. Let `rest = w[j+1..]`.
   * `rest` is not empty: `VALUE_FORM` if the mode is `SEPARATE` or `rest` starts with `=`. Otherwise `rest` is the attached value.
   * `rest` is empty: mode `OPTIONAL` takes no value, mode `ATTACHED` stops with `MISSING_VALUE`, modes `SEPARATE` and `EITHER` take a separate value.

**Separate value.** If `i+1 == n`: `MISSING_VALUE`. Let `v = t[i+1]`. If `length(v) >= 2` and `v` starts with `-`: `OPTION_LIKE_VALUE` at `i+1`. Otherwise `v` is the value.

**Check of the value.** A value that is taken MUST satisfy `IN(v, o.arg, node)`, else `BAD_ARGUMENT` at the word that holds the value.

### 4.4 Operands

Let `leaf` be the last node of the chain and `k` the number of operands. Let `s = 1` if any used option has `FILLS_FIRST`, else `0`.

1. `k + s < leaf.min`: `TOO_FEW_OPERANDS`.
2. `k + s > leaf.max`: `TOO_MANY_OPERANDS` at the word of operand number `leaf.max - s`, counted from 0.
3. Operand number `x`, counted from 0, belongs to slot `min(x + s, number of slots - 1)`: the last slot repeats. In order, each operand MUST satisfy `IN(v, slot, leaf)`, else `BAD_ARGUMENT` at its word.

The **arguments** of the reading are all option values and all operands, in word order. Each has the `Arg` that it was checked against. No word holds two arguments.

### 4.5 Path candidates

An argument is the end of its word, from byte `b` on: `b` is 0 for an operand and for a separate value, and the first byte after the `=` or after the option letter for an attached value. The candidates of an argument `v` with `arg` are, in this order:

* `b`, if `arg.kind` is `PATH` and `v` is not `-`;
* `b + i + 1` for each `i`, ascending, where `v[i]` is one of `arg.seps` and `i + 1 < length(v)`.

The candidates of the reading are those of its arguments, in word order. If there are more than 64: `CANDIDATE_LIMIT`.

Only the table decides where paths are looked for. A `TEXT` argument without `seps` has no candidate.

## 5. Checks on a reading

The checks run in this order. The first one that fails ends the stage with class `FORBIDDEN`.

1. **Effect.** If a node of the chain or a used option has effect 3: `FORBIDDEN_EFFECT` at the first such word, in word order. The word of a node is its verb or subcommand word. The word of an option is the word that spells it.
2. **Selector.** If a node of the chain has `NEEDS_SELECTOR` and no used option has `SELECTOR`: `SELECTOR_MISSING`.
3. **Sending.** If `pos > 0` and a node of the chain or a used option has `SENDS`: `SENDS_AFTER_PIPE`.
4. **Walks.** The reading recurses if a node of the chain or a used option has `RECURSES`. Its **targets** are the arguments whose `Arg` has `TARGET` and whose value is not `-`. If it recurses:
   * without a target, with `leaf` having `PIPE_STDIN` and `pos > 0`: the check passes, whatever options are used;
   * else, if a used option has `FOLLOWS`: `FOLLOWS_LINKS`;
   * else, without a target: `NO_TARGET`.

If all checks pass, the class is the highest effect among the nodes of the chain and the used options. The `paths` are the candidates of section 4.5. `RECURSIVE` is set for the first candidate of each target when the reading recurses, and for nothing else.

## 6. Codes

| Code | Name | Class |
|---|---|---|
| `0x00` | `UNDERSTOOD` | 0, 1 or 2 |
| `0x01` | `UNKNOWN_VERB` | 4 |
| `0x02` | `VERB_DIRECTORY` | 4 |
| `0x03` | `UNKNOWN_SUBCOMMAND` | 4 |
| `0x04` | `MISSING_SUBCOMMAND` | 4 |
| `0x05` | `UNKNOWN_OPTION` | 4 |
| `0x06` | `UNEXPECTED_VALUE` | 4 |
| `0x07` | `MISSING_VALUE` | 4 |
| `0x08` | `VALUE_FORM` | 4 |
| `0x09` | `OPTION_LIKE_VALUE` | 4 |
| `0x0A` | `REPEATED_OPTION` | 4 |
| `0x0B` | `DASHDASH_REFUSED` | 4 |
| `0x0C` | `OPTION_AFTER_OPERAND` | 4 |
| `0x0D` | `BAD_ARGUMENT` | 4 |
| `0x0E` | `TOO_FEW_OPERANDS` | 4 |
| `0x0F` | `TOO_MANY_OPERANDS` | 4 |
| `0x10` | `CANDIDATE_LIMIT` | 4 |
| `0x11` | `FORBIDDEN_EFFECT` | 3 |
| `0x12` | `SELECTOR_MISSING` | 3 |
| `0x13` | `SENDS_AFTER_PIPE` | 3 |
| `0x14` | `FOLLOWS_LINKS` | 3 |
| `0x15` | `NO_TARGET` | 3 |

## 7. The program

### 7.1 Frames and process

The program reads request frames from standard input and writes exactly one response frame per request to standard output, in order, and flushes after each. It writes nothing else to standard output. The program itself uses standard input and standard output only, and no clock, random number, environment, file or network. What the runtime of the language does inside is free, as long as it can't change an answer.

```
frame    := length:u32 body[length]        # 1 <= length <= 262144
request  := op:u8 payload
response := status:u8 payload
bytes    := len:u16 raw[len]
list(T)  := count:u16 T[count]
```

End of input between two frames: exit code 0. A length of 0 or above 262,144, or end of input inside a frame: exit code 2 and no response for that frame.

There are two parts. The **core** is a pure function from one request body to one response body. The **wrapper** is the loop around it.

### 7.2 Messages

```
request  := 0x01 verbDirs:list(bytes) nodes:list(node) stages:list(list(bytes))
node     := path:list(bytes) kind:u8 effect:u8 flags:u8 min:u16 max:u16 slots:list(arg) options:list(option)
option   := name:bytes mode:u8 effect:u8 flags:u8 [ arg ]      # arg only when mode is not 0
arg      := kind:u8 flags:u8 seps:bytes words:list(bytes)
response := status:u8 [ entries:list(entry) ]                  # entries only when status is OK
entry    := class:u8 code:u8 detail:u8 word:u16 paths:list(path)
path     := word:u16 offset:u16 flags:u8
```

| Field | Values, flags from bit 0 upwards |
|---|---|
| node `kind` | `0` LEAF, `1` GROUP |
| node `flags` | `DASHDASH`, `INTERLEAVE`, `WORD_STYLE`, `STDIN`, `SENDS`, `RECURSES`, `NEEDS_SELECTOR`, `PIPE_STDIN` |
| `mode` | `0` NONE, `1` ATTACHED, `2` SEPARATE, `3` EITHER, `4` OPTIONAL |
| option `flags` | `REPEATABLE`, `SENDS`, `RECURSES`, `FOLLOWS`, `SELECTOR`, `FILLS_FIRST`; bits 6 and 7 are zero |
| arg `kind` | `1` PATH, `2` NUMBER, `3` WORD, `4` HOST, `5` URL, `6` TEXT |
| arg `flags` | bit 0 `TARGET`, the others are zero |

### 7.3 Status

| Status | Name | Meaning |
|---|---|---|
| `0x00` | `OK` | the entries follow |
| `0x01` | `MALFORMED` | short payload, extra bytes, a node `kind`, `effect`, `mode` or arg `kind` out of range, a reserved bit that is set, a node path with 0 words, or a stage without a word |
| `0x02` | `UNKNOWN_OPCODE` | `op` is not `0x01`, the rest of the body is ignored |
| `0x03` | `LIMIT_EXCEEDED` | a limit of section 7.4 is exceeded |
| `0x04` | `BAD_TABLE` | section 3.2 |

The first that applies counts, in this order: `UNKNOWN_OPCODE`; `MALFORMED`, checked over the whole payload; `LIMIT_EXCEEDED`; `BAD_TABLE`; then the stages are read. Every status except `OK` is a body of one byte. After any status the program goes on with the next frame. A count or a size above section 7.4 is `LIMIT_EXCEEDED`, `min` and `max` are checked only by section 3.2. Zero stages give `OK` and an empty list if all earlier checks passed.

### 7.4 Limits

| Item | Limit |
|---|---|
| `verbDirs` entries | 8, each at most 256 bytes |
| Nodes, words in one node path | 512, 4 |
| Options of one node, options in the table | 128, 4,096 |
| One word of a node path, one option name, one string in `words` | 64 bytes |
| Slots of a node, `seps` bytes | 4, 4 |
| Strings in one `words` list, strings in all `words` lists | 64, 2,048 |
| Stages | 16 |
| Words over all stages | 512 |
| One word of a stage | 4,096 bytes |
| Bytes of all words of all stages | 24,576 |

## 8. Promises

P1 to P6 apply to each stage of a request whose status by section 7.3 is `OK`. For P4 both requests have the status `OK` and the same stages. P7 applies to every body of 1 to 262,144 bytes.

An entry with class 0, 1 or 2 is called **possible**. A possible entry needs a reading by section 4. Its verb is the name from section 4.1. Its nodes and its used options are exactly those that sections 4.1 to 4.3 select, each option in a cluster included. Operands and values never count as options.

* **P1 Nothing unknown passes.** If the entry is possible, the verb, every subcommand and every used option is in the table with its exact name, and every other word is a value of a used option, an operand that fits its slot, or the one `--`.
* **P2 The highest effect counts.** If the entry is possible, its class is the highest effect among the nodes of the chain and the used options.
* **P3 Every declared path is reported.** If the entry is possible, `paths` holds exactly the candidates of section 4.5, in ascending order of `(word, offset)`, each one inside its word and not empty.
* **P4 A smaller table never allows more.** Let `T'` be `T` after removing any nodes, options, strings in `words` or `verbDirs` entries, and let neither be bad. If the entry with `T'` is not `UNKNOWN`, the entry with `T` is the same.
* **P5 No sending after a pipe.** If the entry is possible and `pos > 0`, no node of the chain and no used option has `SENDS`.
* **P6 Walks are bounded.** If the entry is possible and the reading recurses, either nothing is walked (`PIPE_STDIN`, `pos > 0`, no target), or no used option has `FOLLOWS`, there is a target, and every target is reported with `RECURSIVE`.
* **P7 One answer, always the same.** The core ends for every body of 1 to 262,144 bytes, without a panic. The same body gives the same response. An `OK` response has one entry per stage. An entry depends only on the table, its own words and `pos`.

A program that answers `UNKNOWN` to everything satisfies P1 to P6 and is wrong: sections 2 to 7 say what the answer is.

The wrapper has its own promises. They assume that reading and writing the streams works, apart from the end of input. A complete frame has a valid length and all the bytes of its body.

* **W1** A complete frame uses exactly four bytes of length and `length` bytes of body.
* **W2** End of input between frames, also without any frame: exit code 0.
* **W3** A wrong length, or end of input inside a length or a body: exit code 2 and no response for that frame.
* **W4** One full response per complete frame, written and flushed in order, before the length of the next frame is acted on. Reading ahead into a buffer is allowed.
* **W5** The core gets the body unchanged, and its response is framed unchanged.

## 9. Examples

### 9.1 The table

This notation is only for this document. In a `node` line `/` joins the words of the path. `effect=` is 0 if it is missing. `slots=` lists the slots, separated by `;`, and the parts of one `Arg` are separated by `,`. An option line has the name, the mode, then, unless the mode is `none`, the `Arg`, then the flags and the effect.

```table
verbdirs /demo/bin
node demo leaf dashdash interleave stdin min=0 max=3 slots=path
  -a none
  -b none repeatable
  -n either number
  -x separate text
  --alpha none
  --alpha-two none
  --mode either word,words(fast|slow)
  --color optional word,words(never|auto)
  --from attached path
  --head either text,seps(@=)
  --push none sends
  --save separate path effect=1
  --wipe none effect=2
  --unsafe none effect=3
node scan leaf interleave stdin pipe_stdin min=1 max=512 slots=text;path,target
  -r none recurses
  -R none recurses follows
  -e either text repeatable fills_first
node walk leaf interleave word_style recurses min=0 max=16 slots=path,target
  -a none
  -b none
  -name separate text repeatable
  -follow none follows
  -purge none effect=2
node tool group
  -C separate path
  --quiet none
node tool/show leaf needs_selector min=0 max=1 slots=text
  --brief none selector
  --long none
node tool/send leaf sends min=1 max=1 slots=host
node tool/set leaf effect=1 min=1 max=2 slots=word,words(on|off);path
node tool/drop leaf effect=3 min=0 max=0
node get leaf min=1 max=1 slots=url,words(https)
```

### 9.2 Stages

Words are separated by one space. `""` is an empty word. `c{N}` is the byte `c` repeated `N` times. A number in `detail` is the byte value, `'q'` is the byte of the character `q`. `-` in `word` means `0xFFFF`. In `paths` an entry is `word:offset`, with `r` at the end for `RECURSIVE`, and `-` means none. `1:8 to 1:71` stands for every offset from 8 to 71. A row with `pos` 1 is the second stage after the stage `demo`.

```examples
# pos | stage | class | code | detail | word | paths
# the verb
0 | demo                                    | 0 | UNDERSTOOD           | 0   | - | -
0 | /demo/bin/demo                          | 0 | UNDERSTOOD           | 0   | - | -
0 | /demo/bin//demo                         | 4 | VERB_DIRECTORY       | 0   | 0 | -
0 | /demo/other/demo                        | 4 | VERB_DIRECTORY       | 0   | 0 | -
0 | ./demo                                  | 4 | VERB_DIRECTORY       | 0   | 0 | -
0 | /demo                                   | 4 | VERB_DIRECTORY       | 0   | 0 | -
0 | /demo/bin/                              | 4 | UNKNOWN_VERB         | 0   | 0 | -
0 | Demo                                    | 4 | UNKNOWN_VERB         | 0   | 0 | -
0 | dem                                     | 4 | UNKNOWN_VERB         | 0   | 0 | -
0 | ""                                      | 4 | UNKNOWN_VERB         | 0   | 0 | -
0 | tool/show                               | 4 | VERB_DIRECTORY       | 0   | 0 | -
# clusters
0 | demo -ab                                | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -bb -b                             | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -abq                               | 4 | UNKNOWN_OPTION       | 'q' | 1 | -
0 | demo -aa                                | 4 | REPEATED_OPTION      | 0   | 1 | -
0 | demo -a -a                              | 4 | REPEATED_OPTION      | 0   | 2 | -
0 | demo -n5                                | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -an5                               | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -an 5                              | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -n=5                               | 4 | VALUE_FORM           | 0   | 1 | -
0 | demo -na                                | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | demo -n x                               | 4 | BAD_ARGUMENT         | 0   | 2 | -
0 | demo -n                                 | 4 | MISSING_VALUE        | 0   | 1 | -
0 | demo -n -a                              | 4 | OPTION_LIKE_VALUE    | 0   | 2 | -
0 | demo -n -5                              | 4 | OPTION_LIKE_VALUE    | 0   | 2 | -
0 | demo -n-5                               | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -n -                               | 4 | BAD_ARGUMENT         | 0   | 2 | -
0 | demo -a=1                               | 4 | UNKNOWN_OPTION       | '=' | 1 | -
0 | demo -x v                               | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -x ""                              | 0 | UNDERSTOOD           | 0   | - | -
0 | demo -xv                                | 4 | VALUE_FORM           | 0   | 1 | -
# long options
0 | demo --alpha                            | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --alph                             | 4 | UNKNOWN_OPTION       | 0   | 1 | -
0 | demo --alpha-t                          | 4 | UNKNOWN_OPTION       | 0   | 1 | -
0 | demo --ALPHA                            | 4 | UNKNOWN_OPTION       | 0   | 1 | -
0 | demo --alpha=1                          | 4 | UNEXPECTED_VALUE     | 0   | 1 | -
0 | demo --mode=fast                        | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --mode fast                        | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --mode=Fast                        | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | demo --mode=                            | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | demo --mode                             | 4 | MISSING_VALUE        | 0   | 1 | -
0 | demo --color                            | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --color=never                      | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --color never                      | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | demo --from /demo/a                     | 4 | MISSING_VALUE        | 0   | 1 | -
0 | demo --save=/demo/a                     | 4 | VALUE_FORM           | 0   | 1 | -
# operands, two dashes and standard input
0 | demo /demo/a                            | 0 | UNDERSTOOD           | 0   | - | 1:0
0 | demo a b c                              | 0 | UNDERSTOOD           | 0   | - | 1:0 2:0 3:0
0 | demo a b c d                            | 4 | TOO_MANY_OPERANDS    | 0   | 4 | -
0 | demo a -b c                             | 0 | UNDERSTOOD           | 0   | - | 1:0 3:0
0 | demo -- -a                              | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | demo -- --                              | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | demo a -- b                             | 0 | UNDERSTOOD           | 0   | - | 1:0 3:0
0 | demo -                                  | 0 | UNDERSTOOD           | 0   | - | -
0 | demo - a                                | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | demo ""                                 | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | get -- https://h.invalid/a              | 4 | DASHDASH_REFUSED     | 0   | 1 | -
# paths inside words
0 | demo --from=/demo/a                     | 0 | UNDERSTOOD           | 0   | - | 1:7
0 | demo --from=-                           | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --head=/demo/a                     | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --head=@/demo/a                    | 0 | UNDERSTOOD           | 0   | - | 1:8
0 | demo --head k=@/demo/a                  | 0 | UNDERSTOOD           | 0   | - | 2:2 2:3
0 | demo --head=a@                          | 0 | UNDERSTOOD           | 0   | - | -
0 | demo --head=@{64}x                      | 0 | UNDERSTOOD           | 0   | - | 1:8 to 1:71
0 | demo --head=@{65}x                      | 4 | CANDIDATE_LIMIT      | 0   | - | -
0 | demo b --head @a c                      | 0 | UNDERSTOOD           | 0   | - | 1:0 3:1 4:0
# effects
0 | demo --save /demo/a                     | 1 | UNDERSTOOD           | 0   | - | 2:0
0 | demo --wipe                             | 2 | UNDERSTOOD           | 0   | - | -
0 | demo --wipe --save x -a                 | 2 | UNDERSTOOD           | 0   | - | 3:0
0 | demo --unsafe                           | 3 | FORBIDDEN_EFFECT     | 0   | 1 | -
0 | demo --wipe --unsafe                    | 3 | FORBIDDEN_EFFECT     | 0   | 2 | -
0 | demo --unsafe --nope                    | 4 | UNKNOWN_OPTION       | 0   | 2 | -
0 | demo -- --wipe                          | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | tool set on                             | 1 | UNDERSTOOD           | 0   | - | -
0 | tool set off /demo/a                    | 1 | UNDERSTOOD           | 0   | - | 3:0
0 | tool set up                             | 4 | BAD_ARGUMENT         | 0   | 2 | -
0 | tool drop                               | 3 | FORBIDDEN_EFFECT     | 0   | 1 | -
0 | tool drop x                             | 4 | TOO_MANY_OPERANDS    | 0   | 2 | -
0 | walk /demo/log -purge                   | 2 | UNDERSTOOD           | 0   | - | 1:0r
# groups and selectors
0 | tool                                    | 4 | MISSING_SUBCOMMAND   | 0   | - | -
0 | tool --quiet                            | 4 | MISSING_SUBCOMMAND   | 0   | - | -
0 | tool nope                               | 4 | UNKNOWN_SUBCOMMAND   | 0   | 1 | -
0 | tool - show                             | 4 | UNKNOWN_SUBCOMMAND   | 0   | 1 | -
0 | tool -- show                            | 4 | DASHDASH_REFUSED     | 0   | 1 | -
0 | tool -C /demo/a show --brief            | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | tool -C - show --brief                  | 4 | BAD_ARGUMENT         | 0   | 2 | -
0 | tool show --brief -C /demo/a            | 4 | UNKNOWN_OPTION       | 'C' | 3 | -
0 | tool show                               | 3 | SELECTOR_MISSING     | 0   | - | -
0 | tool show --long                        | 3 | SELECTOR_MISSING     | 0   | - | -
0 | tool show x --brief                     | 4 | OPTION_AFTER_OPERAND | 0   | 3 | -
0 | tool show x --                          | 4 | OPTION_AFTER_OPERAND | 0   | 3 | -
# sending
0 | tool send h.invalid                     | 0 | UNDERSTOOD           | 0   | - | -
1 | tool send h.invalid                     | 3 | SENDS_AFTER_PIPE     | 0   | - | -
0 | demo --push                             | 0 | UNDERSTOOD           | 0   | - | -
1 | demo --push                             | 3 | SENDS_AFTER_PIPE     | 0   | - | -
1 | demo --push --unsafe                    | 3 | FORBIDDEN_EFFECT     | 0   | 2 | -
1 | demo                                    | 0 | UNDERSTOOD           | 0   | - | -
0 | tool send h/1                           | 4 | BAD_ARGUMENT         | 0   | 2 | -
0 | tool send -h                            | 4 | UNKNOWN_OPTION       | 'h' | 2 | -
0 | tool send .h                            | 4 | BAD_ARGUMENT         | 0   | 2 | -
# walks and options that fill the first slot
0 | scan pat /demo/a                        | 0 | UNDERSTOOD           | 0   | - | 2:0
0 | scan -r pat /demo/log                   | 0 | UNDERSTOOD           | 0   | - | 3:0r
0 | scan -r pat a b                         | 0 | UNDERSTOOD           | 0   | - | 3:0r 4:0r
0 | scan -r pat                             | 3 | NO_TARGET            | 0   | - | -
1 | scan -r pat                             | 0 | UNDERSTOOD           | 0   | - | -
1 | scan -R pat                             | 0 | UNDERSTOOD           | 0   | - | -
0 | scan -R pat                             | 3 | FOLLOWS_LINKS        | 0   | - | -
1 | scan -R pat a                           | 3 | FOLLOWS_LINKS        | 0   | - | -
0 | scan -r pat -                           | 3 | NO_TARGET            | 0   | - | -
0 | scan -e pat a                           | 0 | UNDERSTOOD           | 0   | - | 3:0
0 | scan -epat -e q a -r                    | 0 | UNDERSTOOD           | 0   | - | 4:0r
0 | scan a -e pat                           | 0 | UNDERSTOOD           | 0   | - | 1:0
0 | scan -e pat                             | 0 | UNDERSTOOD           | 0   | - | -
0 | scan                                    | 4 | TOO_FEW_OPERANDS     | 0   | - | -
# options of whole words
0 | walk a -name x                          | 0 | UNDERSTOOD           | 0   | - | 1:0r
0 | walk a -name x -name y -a -b            | 0 | UNDERSTOOD           | 0   | - | 1:0r
0 | walk a -nam x                           | 4 | UNKNOWN_OPTION       | 0   | 2 | -
0 | walk a -ab                              | 4 | UNKNOWN_OPTION       | 0   | 2 | -
0 | walk a -name=x                          | 4 | VALUE_FORM           | 0   | 2 | -
0 | walk a -follow                          | 3 | FOLLOWS_LINKS        | 0   | - | -
0 | walk                                    | 3 | NO_TARGET            | 0   | - | -
# hosts and addresses
0 | get https://h.invalid/a                 | 0 | UNDERSTOOD           | 0   | - | -
0 | get HTTPS://h.invalid/a                 | 0 | UNDERSTOOD           | 0   | - | -
0 | get https://                            | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | get h.invalid                           | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | get other://h.invalid/                  | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | get https://h.invalid/{a}               | 4 | BAD_ARGUMENT         | 0   | 1 | -
0 | get https://a.invalid https://b.invalid | 4 | TOO_MANY_OPERANDS    | 0   | 2 | -
```

### 9.3 Changed tables

The first column changes the table of 9.1. `remove demo -n` removes an option, `remove tool/show` a node, `remove verbdirs /demo/bin` that entry.

```variants
# change | pos | stage | class | code | detail | word | paths
verbdirs=/                | 0 | /demo             | 0 | UNDERSTOOD         | 0   | - | -
verbdirs=/                | 0 | //demo            | 4 | VERB_DIRECTORY     | 0   | 0 | -
verbdirs=/                | 0 | demo              | 0 | UNDERSTOOD         | 0   | - | -
verbdirs=/                | 0 | /demo/bin/demo    | 4 | VERB_DIRECTORY     | 0   | 0 | -
remove verbdirs /demo/bin | 0 | /demo/bin/demo    | 4 | VERB_DIRECTORY     | 0   | 0 | -
remove demo --alpha-two   | 0 | demo --alpha-t    | 4 | UNKNOWN_OPTION     | 0   | 1 | -
remove demo --alpha-two   | 0 | demo --alpha      | 0 | UNDERSTOOD         | 0   | - | -
remove demo -n            | 0 | demo -an5         | 4 | UNKNOWN_OPTION     | 'n' | 1 | -
remove tool/show          | 0 | tool show --brief | 4 | UNKNOWN_SUBCOMMAND | 0   | 1 | -
remove tool               | 0 | tool show --brief | 4 | UNKNOWN_VERB       | 0   | 0 | -
```

### 9.4 One frame and the statuses

A request with no `verbDirs`, one node `[demo]` (a leaf, effect 0, no flags, `min` and `max` 0, no slots, no options) and the one stage `[demo]`. The body, hexadecimal:

```frame
01 0000 0001
0001 0004 64656d6f 00 00 00 0000 0000 0000 0000
0001 0001 0004 64656d6f
```

Each row changes that request. The response is the whole body.

```status
# change | response
none                                         | 00 0001 00 00 00 FFFF 0000
no stage                                     | 00 0000
op 02                                        | 02
one more byte at the end                     | 01
a stage without a word                       | 01
node effect 04                               | 01
17 stages                                    | 03
the node twice                               | 04
the node gets the option -ab, mode none      | 04
17 stages and one more byte at the end       | 01
17 stages and the node twice                 | 03
```

### 9.5 Lengths

`length` is the value of the length field. The body is that many bytes `0x00`. After the frame the input ends.

```lengths
# length | response | exit code
0      | none | 2
65537  | 02   | 0
262144 | 02   | 0
262145 | none | 2
```

## 10. For the builders

**Deliver:** the source, a build script that works without network, the program, tests or proofs, and a report of at most 60 lines: what was reached, what wasn't, which promises are proved for every input and for which functions, minutes per part.

**Levels.** `L0` builds and answers the protocol. `L1` memory safety of the whole program. `L2` the core ends and never panics, for every body. `L3` the core gives exactly the answers of sections 2 to 7. `L4` P1 to P7 and W1 to W5. What a language can show differs:

* **Go, Rust:** unit tests, property tests, fuzzing. The report says "tested".
* **Blood:** the same, plus contracts that are checked while the program runs and finite models. They stop a wrong answer or find it in a test. The report says "tested" or "checked at run time", not "proved".
* **Rattle:** statements proved for every input, as far as possible. A claim counts as proved only for the functions that the program runs, in a check of the whole program with nothing skipped, assumed or timed out. Everything else is "tested, not proved". The report names what is trusted (compiler, runtime, model of the streams), says for each function whether it was checked, and says whether the check of the whole program passed.

**Suggested order for proofs:** `L0`, `L1`, `L2`, then P2, P5, P6, P1, P3, P4, then `L3` and the wrapper.

**Measured:** wrong answers against cases that the builder has not seen, planted bugs that the tests or proofs find, minutes, lines of code, specification and proof, speed, size of the program, and which promises are proved for every input.

**Not allowed:** foreign code, own axioms, network, other folders, help from another agent. The program uses the standard library of its language only. Tests may use what the sandbox has.

**Time:** 3 hours. A single proof is given up after 10 attempts or 45 minutes. Then the report says which level was reached, and the work goes on with the next part. What isn't finished after 3 hours is reported as unfinished. That is a result too.
