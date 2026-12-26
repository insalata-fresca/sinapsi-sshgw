# The complete decision core, protocol version 3

Version: 3.0, third issue.

## 1. Purpose

One program decides for a command, a file or an upload: allowed, needs an approval, or refused. Every rule is in this document or in the data that comes with the question. The core keeps no state and knows no tool. A new tool is a new row in the table, not new code.

The document has six parts. Each part has its own inputs, its own answer and its own promises (section 10), so that each can be built, proved and replaced alone.

| Part | Section | Question |
|---|---|---|
| Words | 3 | Is the text one plain command line, and which parts, stages and words does it have? |
| Paths | 4 | May this path be touched, by the lists in the policy? |
| Net | 5 | Does any word name something protected, whatever the table says? |
| Table | 6, 7 | What does this stage do, and which words are paths? |
| Limits of the server | 8 | Do the paths, the writes and the names fit this server? |
| Verdict | 9 | What is the answer for the whole question, with the approvals that exist? |

Sections 3, 4, 5, 6.1 and 7.4 of the [Stage 1 specification](../docs/rattle-stage1-spec.md) apply where this text names them, and nothing else of it. If this text and Stage 1 differ, this text holds.

Whether a table describes real tools correctly is outside this document. The rules for writing rows are in [the table format](table-format.md).

Conventions: MUST, MUST NOT and MAY follow RFC 2119. Byte values are hexadecimal. Strings are byte strings. `++` joins strings or lists. Indices count from 0. Numbers on the wire are unsigned and big-endian. `length` counts bytes. A string **starts with**, **ends with** or **equals** byte for byte unless `KEY` is named. Every tool, option, path and host in the examples is invented.

`KEY(s)`, `blank` and valid UTF-8 are defined in Stage 1, section 3. `MATCH` and `ANY` are defined in Stage 1, section 4.

## 2. The question `decide`

| Input | What it is |
|---|---|
| `table` | section 6: the rows of at least the tools that the command names |
| `policy` | section 4: lists of patterns for paths and units |
| `server` | section 8.1: what this one server allows and denies |
| `context` | bytes that name the server and the account. The core only compares them |
| `now`, `tickets` | section 9.3: the time and the approvals that exist |
| `directory` | the folder in which the command will run, or empty for the default folder |
| `command` | the text that will be run |

The answer is `(decision, class, code, detail, stage, word, ticket, checks)`.

| `decision` | Name | Meaning |
|---|---|---|
| `0` | `DENY` | refused |
| `1` | `APPROVAL` | understood, writes, and neither a ticket nor an entry of the server covers it |
| `2` | `ALLOW` | may be run |

| `class` | Name | Meaning |
|---|---|---|
| `0` | `READ` | understood, only reads |
| `1` | `REVERSIBLE` | understood, writes something that can be undone |
| `2` | `IRREVERSIBLE` | understood, writes something that can't be undone |
| `3` | `FORBIDDEN` | refused by a rule. The stage may or may not have been read |
| `4` | `UNKNOWN` | the text or the stage can't be read with this table |
| `5` | `SECRET` | names something protected |

`code` says why (section 9.4). `stage` and `word` point at the cause, or are `0xFFFF`. `ticket` is the index of the ticket that was used, or `0xFFFF`. `checks` lists the files that the gateway has to look at on the server before it runs a write (section 8.4). It is empty when `decision` is `DENY`.

`decide` runs the parts in this order. The first refusal of steps 1 to 3 ends it.

1. The server lists and the directory (8.1, 8.2).
2. The text (3.1).
3. The words (3.2, 3.3).
4. For each stage, in order, its class (9.1).
5. The verdict over all classes (9.2).
6. If the verdict is `APPROVAL`: the tickets, then the list of the server (9.3).

## 3. Words

### 3.1 The text

The first that applies ends the question with class `UNKNOWN`:

1. `command` is not valid UTF-8: `INVALID_UTF8`.
2. `command` is blank: `BLANK`.
3. `command` holds a control character, that is one of U+0000 to U+001F and U+007F to U+009F: `CONTROL_CHARACTER`.

### 3.2 Splitting

A command is one or more **parts**, separated by `;` or `&&` outside of quotes. A part is one pipeline: one or more **stages**, separated by `|`. What `&&` skips at run time doesn't matter here: every part is judged as if it runs.

```
CUT(c[0..n)):                                      # bytes
  parts := []; from := 0; q := NONE; i := 0; odd := 0
  while i < n:
    b := c[i]
    if q == '"' and b == '\' and i+1 < n:  i := i+2; continue
    if q != NONE:
      if b == q: q := NONE
    else if b == '\'' or b == '"':         q := b
    else if b == ';':                      parts ++= [c[from..i)]; from := i+1
    else if b == '&' and i+1 < n and c[i+1] == '&':
                                           parts ++= [c[from..i)]; i := i+1; from := i+1
    else if odd == 0 and b == '&' and i+1 < n and c[i+1] == '>':          odd := 0x03
    else if odd == 0 and b == '>' and i >= 2 and c[i-1] and c[i-2] are ASCII digits:  odd := 0x06
    else if odd == 0 and b == '~' and i >= 1 and c[i-1] == ':':           odd := 0x0B
    i := i+1
  return parts ++ [c[from..n)], odd
```

`LEX` is the lexer of Stage 1, section 6.1, unchanged. The first of these that applies ends the question with class `UNKNOWN`:

1. `odd` isn't 0: `SPLIT_ERROR`, `detail` is `odd`. These are three forms that shells read in different ways. A plain POSIX shell reads `a &>/dev/null` as "run `a` in the background", so nobody would wait for it, and its exit code would be lost. `a >/dev/null 2>&1` says the same in every shell. And dash reads `a 12>/dev/null` as `a` with the word `12`, where bash sees a redirection of stream 12: a word that nobody has judged. And in `a=b:~/x` as an ordinary argument, as in `printf %s a=b:~/x`, bash puts the home folder in place of `~`, dash and BusyBox don't. `LEX` itself refuses an unquoted `~` at the start of a word and after `=`.
2. For each part, from the first to the last: `LEX(part)` returns an error: `SPLIT_ERROR`, `detail` is the code of the error in the table of Stage 1, section 6.1. Or it returns no stage: `NO_STAGE`. The first part with either of them decides.

The stages of all parts, in order, are the stages of the command. `stage` in the answer is the index in this list. `pos` is the index of a stage **in its own part**: in `a ; b | c` the stages are 0, 1 and 2, and their `pos` is 0, 0 and 1.

The only redirections are those that `REDIR` accepts and for which `CUT` leaves `odd` at 0: to `/dev/null` or to a stream number, which may have several digits. `CUT` looks only at the bytes, so it also refuses the three forms in a text that `LEX` would refuse for another reason, and an unquoted `~` directly after an unquoted `:` in any word, not only in one that looks like `a=b:~`. A redirection to any other file is `SPLIT_ERROR`. So are `||`, a single `&` that isn't part of an accepted redirection, and an unquoted `( ) { } < $ \` or backtick. With `odd` 0, `detail` is the code of `LEX` in each case. After the first two tests of section 3.1, a line break is a `CONTROL_CHARACTER`.

### 3.3 Size

Both limits hold for the whole command, over all its parts. More than 16 stages, more than 256 words over all stages, or a word of more than 4,096 bytes: `TOO_MANY_WORDS`, class `UNKNOWN`.

**Load.** The net (section 5) judges parts of words, so a short command can ask for much work. The load of a candidate `c` is `length(c) + 3`. If `c` doesn't start with `/` and `directory` is not empty, `length(directory) + 1 + length(c)` is added. The load of a command is the sum over the candidates of all words except word 0 of each stage. Of a word with more than 64 candidates only the first 65 count, in the order in which they begin in the word. Above 32,768: `TOO_MUCH_TEXT`, class `UNKNOWN`. `TOO_MANY_WORDS` is checked first.

## 4. Paths

### 4.1 The policy

| List | Holds | Role |
|---|---|---|
| `protected` | globs | never read, never written, whatever a server allows |
| `safe` | exact keys | exceptions from `protected` |
| `globalDeny` | globs | refused by default |
| `globalAllowOverride` | globs | exceptions from `globalDeny` and `deny` |
| `allow` | globs | only these, if the list isn't empty. Set per server |
| `deny` | globs | refused. Set per server |
| `walk` | globs | where a walk may start at a `TARGET` without `WRITE` |
| `writable` | globs | where a write may touch a file |
| `noWrite` | globs | exceptions from `writable` |
| `writeWalk` | globs | where a walk may start at a `TARGET` with `WRITE` |
| `noUpload` | globs | where neither a write nor an upload may put a file |
| `unitDeny` | globs | names of the server list `units` that are refused all the same |

A glob is valid UTF-8 and is matched as in Stage 1, section 4. The rules for `safe` are those of Stage 1, section 5.1.

### 4.2 Functions

`EVAL(p)` is the function of Stage 1, section 5.2, with the first six lists. It returns a verdict and a canonical path. `PROT(p)` is defined there.

`CLEAN(p)`, for a `p` that starts with `/`: split `p` at every `/`, drop empty parts and `.`, let `..` remove the part before it, and drop a `..` that has no part before it. The result is `/` and the parts joined by `/`. Unlike `EVAL` it never refuses.

`HIDDEN(p)`, for a `p` that starts with `/`: with `c = CLEAN(p)`, true when one of these holds:

- `PROT(p)` or `PROT(c)`;
- `ANY(globalDeny, c)` or `ANY(deny, c)`, and not `ANY(globalAllowOverride, c)`.

`JOIN(d, p)` is `d ++ "/" ++ p`.

### 4.3 Files that may be written

`UP(p)` holds when all of these hold:

1. `length(p)` is 2 to 4,096, `p` starts with `/`, and every byte is one of `A-Z a-z 0-9 _ . / -`;
2. `CLEAN(p)` equals `p`;
3. `EVAL(p)` is `ALLOW`;
4. neither `ANY(globalDeny, p)` nor `ANY(deny, p)` nor `ANY(noUpload, p)` nor `ANY(protected, p)`. No exception counts here.

`APP(p)` holds when all of these hold: `UP(p)`; `p` starts with `r ++ "/"` for some `r` in `server.roots`; `ANY(writable, p)`; not `ANY(noWrite, p)`.

## 5. The net

The net judges every word of a stage except word 0. It doesn't use the table. If a row calls a path free text by mistake, the net still stops the path when it is protected. The price is that it sometimes refuses a harmless word that looks like a protected name.

**Candidates.** For a word `w` the candidates are the suffixes of `w` that start at these places:

1. at 0;
2. at `i + 1`, for each `i` where `w[i]` is `=`, `:` or `@`;
3. if `w` starts with `-` but not with `--`: at each `j` from 2 to 7 for which all of `w[1..j)` are ASCII letters;
4. if `w` starts with `-`: at the first `/`.

An empty suffix is no candidate. A suffix that follows a `:` and starts with `//` but not with `///` is no candidate, whichever of the four places it starts at: it is the address in a URL. Places count once. If a word has more than 64 candidates: `NET_LIMIT` at that word.

**Judgement of a candidate `c`:**

- `c` starts with `/`: refused unless the verdict of `EVAL(c)` is `ALLOW`. The next points are for every other `c`.
- `c` holds no `/`: it is a name in a folder that isn't known, or no path at all. Refused if `HIDDEN("/~/" ++ c)`. So a glob counts that fits in every folder, and one that names a place from the root doesn't.
- Otherwise, remove `./` and `../` from the start of `c` as long as one of them is there. Call the rest `r`. Refused if `HIDDEN("/" ++ r)`.
- In both of the last two cases also refused if `directory` is not empty and `HIDDEN(JOIN(directory, c))`.

A refused candidate gives `NET_REFUSED`, class `SECRET`, at the first such word. The words are visited in order. Within one word `NET_LIMIT` comes before `NET_REFUSED`.

## 6. The table

```
Table   := verbDirs: list of strings
           nodes:    list of Node
Node    := path:     list of 1 to 4 words      # [verb] or [verb, sub, ...]
           kind:     LEAF | GROUP
           effect:   0, 1, 2 or 3              # a class of section 2, never UNKNOWN or SECRET
           flags:    set of node flags
           min, max: number of operands
           slots:    list of up to 4 Arg
           options:  list of Option
Option  := name:     string, the full spelling with its dash or dashes
           mode:     NONE | ATTACHED | SEPARATE | EITHER | OPTIONAL
           effect:   0, 1, 2 or 3
           flags:    set of option flags
           needs:    string, the name of another option of this node, or empty
           plain:    list of strings           # values that don't need it
           arg:      Arg                       # present only when mode is not NONE
Arg     := kind:     PATH | NUMBER | WORD | HOST | URL | TEXT | PATTERN | LISTED
           flags:    TARGET, WRITE, FOLDER, DASH
           words:    list of strings           # used by WORD, HOST and URL
           parts:    list of Part              # used by PATTERN
Part    := repeat:   ONCE | MAYBE | ANY | SOME
           lead:     string of 0 or 1 byte
           words:    list of strings
           class:    set of LOWER, UPPER, DIGIT
           bytes:    string of up to 32 bytes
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
| `BARE` | the group is a command of its own when no subcommand follows |
| `LITERAL` | the leaf has no options: every word after the verb and the subcommands is an operand, also `--` and a word that starts with a dash |

| Option flag | Meaning |
|---|---|
| `REPEATABLE` | the option may be used more than once |
| `SENDS` | with this option the command can send data out |
| `RECURSES` | with this option the command walks folders |
| `FOLLOWS` | with this option a walk follows links |
| `SELECTOR` | the option satisfies `NEEDS_SELECTOR` |
| `FILLS_FIRST` | the option gives what the first operand would give |

| Argument flag | Meaning |
|---|---|
| `TARGET` | a walk starts at this path |
| `WRITE` | the command writes at this path, or moves or copies it |
| `FOLDER` | the path of a write may be a folder |
| `DASH` | a separate value may start with a dash |

`DASHDASH`, `INTERLEAVE`, `WORD_STYLE`, `STDIN`, `PIPE_STDIN`, `BARE` and `LITERAL` count only on the node that carries them. `SENDS`, `RECURSES`, `NEEDS_SELECTOR` and the effect count when any node of the chain (section 7) carries them.

Modes: `ATTACHED` means `--x=v` or `-xv`. `SEPARATE` means `--x v` or `-x v`. `EITHER` means both. `OPTIONAL` means an attached value or none. `NONE` means no value.

### 6.1 Kinds of arguments

`IN(v, arg, node)` says whether the string `v` fits `arg`. `node` is the node that lists the option, or the leaf for an operand.

| Kind | `v` fits when |
|---|---|
| `PATH` | `v` is not empty, and if `v` is `-`, `node` has `STDIN` |
| `NUMBER` | an optional `+` or `-`, then 1 to 18 ASCII digits, nothing else |
| `WORD` | `v` equals one of `words` |
| `HOST` | `HOSTNAME(v)`, or `v` is `b ++ h` for some `b` in `words` with `HOSTNAME(h)` |
| `URL` | see below |
| `TEXT` | always, also when `v` is empty |
| `PATTERN` | `v` has at most 1,024 bytes and is in the language of `parts`, section 6.2 |
| `LISTED` | `v` is a unit that the server lists, see below |

**`URL`:** `v` is `s ++ "://" ++ r`, split at the first `://`. `s` with `A-Z` changed to `a-z` equals one of `words`. Every byte of `v` is in `0x21..0x7E` and none of `{ } [ ] \`. The part of `r` before its first `/`, `?` or `#`, or all of `r` if there is none, satisfies `HOSTNAME`. So it holds no `@`.

**`LISTED`:** `v` equals one of `server.units`. Let `u` be `v` without one `.service` at its end. `u` has 1 to 128 bytes of `A-Z a-z 0-9 _ -`, the first one isn't `-`, and not `ANY(unitDeny, u)`.

**`HOSTNAME(h)`:** `h` has 1 to 253 bytes of `A-Z a-z 0-9 . _ : -`, the first one is a letter, a digit or `:`, and the spelling is normal:

- **Two or more `:`** (an IPv6 address): `h` holds no `.`. What is left after removing every `0` and `:` from its start doesn't start with `ffff:`, in any case of the letters.
- **Otherwise** let `e` be the part before the `:`, or all of `h` if there is no `:`. In both cases, if `e` ends with `.`, remove that one `.`. Split `e` at every `.`. No part may be empty. A part is **numeric** when it consists of 1 or more digits, or of `0x` or `0X` and 0 or more hexadecimal digits. If every part is numeric, `e` MUST have exactly 4 parts, each with 1 to 3 digits, none with a `0` in front of another digit, none above 255.

### 6.2 Patterns

An **item** of a part is `lead ++ x`, where `x` is one of the part's `words`, or one byte that is in its `class` (`LOWER` is `a-z`, `UPPER` is `A-Z`, `DIGIT` is `0-9`) or in its `bytes`.

| `repeat` | A part stands for |
|---|---|
| `ONCE` | exactly one item |
| `MAYBE` | no item or one |
| `ANY` | any number of items, also none |
| `SOME` | one or more items |

`v` is in the language of `parts` when it can be cut into one piece per part, in order, so that each piece is what its part stands for. If there are several ways to cut, one is enough. So a larger set of words never makes a value invalid.

One way to compute it: `R` is a set of positions in `v`, at first `{0}`. For each part, let `STEP(R)` be all positions `q` for which an item leads from some `p` in `R` to `q`. `ONCE` replaces `R` by `STEP(R)`, `MAYBE` by `R` and `STEP(R)`, `SOME` by the closure of `STEP(R)`, `ANY` by the closure of `R`. The closure adds `STEP` until nothing new comes. Every item has at least one byte, so one pass from left to right is enough. `v` fits when `length(v)` is in `R` at the end.

Examples: a list of columns is `ONCE {name, size}` and then `ANY`, lead `,`, `{name, size}`. A name with one `@` is `SOME [letters digits]`, `ONCE {@}`, `SOME [letters digits]`. An output template is `SOME` with the allowed fields as words and harmless bytes as `bytes`.

### 6.3 Bad tables

A table is bad when any of these holds. The rules hold for every node, also for one that can't be reached.

1. A `verbDirs` entry is neither `/` nor `/` followed by nonempty parts joined by single `/`, or one of its parts is `.` or `..`, or it holds a byte outside `0x21..0x7E`.
2. A word of a node path is empty, holds a byte outside `0x21..0x7E`, holds `/` or `=`, or starts with `-`.
3. Two nodes have the same path, or two options of one node have the same name.
4. An option name has a wrong spelling. A long name is `--` and then 1 to 62 bytes of `A-Z a-z 0-9 . _ -`, the first of them not `-`. A short name is `-` and one ASCII letter or digit. On a `WORD_STYLE` node, `-` and then 1 to 62 bytes of `A-Z a-z 0-9 . _ -`, starting with a letter or digit, is a valid name too.
5. A `LEAF` has `BARE`; or `min > max`; or `max > 512`; or no slots and `max` not 0; or slots and `max` 0; or an option with `FILLS_FIRST` and fewer than 2 slots.
6. A `GROUP` has `min` or `max` not 0, or slots, or an option with `FILLS_FIRST`.
7. A node with `STDIN` has a slot or an option with `WRITE`. Or an `Arg` has `TARGET`, `WRITE` or `FOLDER` on a kind other than `PATH`; or `FOLDER` without `WRITE`; or `words` on a kind other than `WORD`, `HOST` and `URL`; or an empty string in `words`; or `parts` on a kind other than `PATTERN`; or the kind `PATTERN` without parts.
8. A `Part` has no words, no class and no bytes; or an empty string in `words`; or `bytes` or `lead` holds a byte outside `0x20..0x7E`.
9. An option has a nonempty `needs` that isn't the name of another option of the same node; or `plain` with `needs` empty or with mode `NONE`.
10. An `Arg` with `WRITE` belongs to an option with effect 0, or is a slot of a node with effect 0.
11. A `GROUP` has `LITERAL`; or a node with `LITERAL` has an option, or a slot of a kind other than `TEXT`.
12. The first word of a node path is one of these, which belong to the shell itself:
    * its grammar: `!` `{` `}` `[[` `]]` `case` `coproc` `do` `done` `elif` `else` `esac` `fi` `for` `function` `if` `in` `select` `then` `time` `until` `while`
    * commands that change the shell for what comes later, or run words as a command: `.` `alias` `bg` `bind` `break` `builtin` `cd` `chdir` `compgen` `complete` `compopt` `continue` `declare` `dirs` `disown` `enable` `eval` `exec` `exit` `export` `fc` `fg` `getopts` `hash` `history` `let` `local` `logout` `mapfile` `popd` `pushd` `read` `readarray` `readonly` `return` `set` `shift` `shopt` `source` `suspend` `trap` `typeset` `ulimit` `umask` `unalias` `unset`

The core judges each part against the same inputs. Rule 12 excludes the listed first words, with which one part could change the shell for the next one. Above all `cd` can have no row, because paths are judged against `directory`. The words come from the lists of dash, bash and BusyBox. For rows of other commands that a shell has built in see rule 8 in the table format. What happens at run time is outside of this test: whether a part runs after `&&`, and what a read finds after a write in the same command.

Allowed, not bad: a node without its parent, an empty `words` list of the kinds `WORD` and `URL`, repeated `words`, repeated `verbDirs` entries, a `GROUP` with the flags of a leaf except `LITERAL`, `DASH` on a slot (it has no effect there), bytes outside `0x20..0x7E` in `words` and `plain` of an option or argument.

## 7. Reading a stage

`t[0..n)` are the words of the stage, `n >= 1`. `pos` is its index in its part (section 3.2). Reading ends with one code, or with a **reading**: the chain of nodes, the options used, and the arguments. Reading goes from left to right, never goes back and never tries a second way. The first problem ends it. A stop in sections 7.1 to 7.5 has the class `UNKNOWN`. A stage is **understood** when it has a reading and passes the checks of section 7.6.

Verbs, subcommands, option names and `words` match byte for byte. There is no abbreviation, no prefix, no change of case and no other node to fall back to.

### 7.1 The verb

Let `w = t[0]`. If `w` holds no `/`, the verb name is `w`. Otherwise the verb name is what follows the last `/`, possibly nothing, and `w` MUST equal `d ++ "/" ++ name` for some `d` in `verbDirs` other than `/`, or `"/" ++ name` if `/` is in `verbDirs`. Else `VERB_DIRECTORY` at word 0.

The chain starts with the node whose path is `[name]`. Else `UNKNOWN_VERB` at word 0.

### 7.2 The walk through the words

```
node := first node; ended := false; ops := []; i := 1
while i < n:
  w := t[i]
  if node has LITERAL:
      append (i, w) to ops; i := i+1
  else if not ended and w == "--":
      if ops is not empty and node lacks INTERLEAVE:  stop OPTION_AFTER_OPERAND at i
      if node is GROUP or node lacks DASHDASH:        stop DASHDASH_REFUSED at i
      ended := true; i := i+1
  else if not ended and length(w) >= 2 and w[0] == '-':
      if ops is not empty and node lacks INTERLEAVE:  stop OPTION_AFTER_OPERAND at i
      i := the next index given by section 7.3
  else if node is GROUP:
      node := the node with path (node.path ++ [w]), else stop UNKNOWN_SUBCOMMAND at i
      append node to the chain; i := i+1
  else:
      append (i, w) to ops; i := i+1
if node is GROUP and node lacks BARE:                 stop MISSING_SUBCOMMAND
```

A single `-` is never an option. Options of a `GROUP` stand before its subcommand word. After that word only the options of the new node exist. After `--` every word is an operand, also a second `--`.

### 7.3 Options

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

**Separate value.** If `i+1 == n`: `MISSING_VALUE`. Let `v = t[i+1]`. If `length(v) >= 2`, `v` starts with `-` and `o.arg` lacks `DASH`: `OPTION_LIKE_VALUE` at `i+1`. Otherwise `v` is the value.

**Check of the value.** A value that is taken MUST satisfy `IN(v, o.arg, node)`, else `BAD_ARGUMENT` at the word that holds the value.

### 7.4 Operands

Let `leaf` be the last node of the chain and `k` the number of operands. For a `GROUP` with `BARE`, `k` is 0 and nothing in this section stops. Let `s = 1` if any used option has `FILLS_FIRST`, else `0`.

1. `k + s < leaf.min`: `TOO_FEW_OPERANDS`.
2. `k + s > leaf.max`: `TOO_MANY_OPERANDS` at the word of operand number `leaf.max - s`, counted from 0.
3. Operand number `x`, counted from 0, belongs to slot `min(x + s, number of slots - 1)`: the last slot repeats. In order, each operand MUST satisfy `IN(v, slot, leaf)`, else `BAD_ARGUMENT` at its word.

The **arguments** of the reading are all option values and all operands, in word order. Each has the `Arg` that it was checked against. No word holds two arguments. An argument is the end of its word, from byte `b` on: `b` is 0 for an operand and for a separate value, and the first byte after the `=` or after the option letter for an attached value.

### 7.5 Options that need another one

This runs after section 7.4. Take each use of an option with `needs`. If the use has a value and the value equals one of `plain`, it needs nothing. Otherwise the option named by `needs` MUST be used on the same node, before or after. If one use lacks it: `NEEDS_OPTION`, without a word.

### 7.6 Checks on a reading

The checks run in this order. The first one that fails ends the stage with class `FORBIDDEN`.

1. **Effect.** If a node of the chain or a used option has effect 3: `FORBIDDEN_EFFECT` at the first such word, in word order. The word of a node is its verb or subcommand word. The word of an option is the word that spells it.
2. **Selector.** If a node of the chain has `NEEDS_SELECTOR` and no used option has `SELECTOR`: `SELECTOR_MISSING`.
3. **Sending.** If `pos > 0` and a node of the chain or a used option has `SENDS`: `SENDS_AFTER_PIPE`.
4. **Walks.** The reading recurses if a node of the chain or a used option has `RECURSES`. Its **targets** are the arguments whose `Arg` has `TARGET` and whose value is not `-`. If it recurses:
   * without a target, with `leaf` having `PIPE_STDIN` and `pos > 0`: the check passes, whatever options are used;
   * else, if a used option has `FOLLOWS`: `FOLLOWS_LINKS`;
   * else, without a target: `NO_TARGET`.

If all checks pass, the stage is understood. Its effect is the highest effect among the nodes of the chain and the used options.

## 8. The limits of the server

### 8.1 The server lists

```
Server := words:  list of strings              # names and numbers that no command may hold
          units:  list of strings              # services that may be restarted
          roots:  list of strings              # folders below which files may be written
          only:   flag                         # true: only the writes in the next list
          writes: list of lists of 1 to 4 words
          runs:    list of Run                 # writes that run without asking
          uploads: list of globs               # files that may be put without asking

Run    := words:   1 to 4 words                # the full path of a node
          effect:  1 or 2                      # the highest effect that may run
          options: list of option names        # exactly the options that are used
          args:    list of globs               # one for each value, in word order, the last one repeats
```

`writes` says which writes are possible at all. `runs` and `uploads` only say which of the possible ones need no approval (section 9.3). Both are empty until the owner of the server fills them. An entry describes one form of a command: this set of options, and values that fit these globs in this order. What it doesn't cover, another entry or a ticket still can. How to write an entry is in [the table format](table-format.md), section 5.

The status is `BAD_SERVER` when one of these holds:

- an entry of `words` or `units` is empty or isn't valid UTF-8;
- an entry of `roots` doesn't start with `/`, is `/` or differs from its `CLEAN`;
- an entry of `writes` or one of its words is empty, or `only` is false and `writes` isn't empty;
- an entry of `runs` has no words or an empty one, an `effect` other than 1 or 2, an empty option name or an empty glob; `uploads` holds an empty glob; or a string in one of these two lists isn't valid UTF-8.

`EXACT(g, v)` is rule 1 of the glob matching in Stage 1, section 4, with `UNITS` in place of `KEY` on both sides: the case counts, and there is no free line feed at the end.

An entry `r` of `runs` **covers** an understood stage when all of these hold:

1. `r.words` equals the path of the last node of the chain, word for word.
2. The effect of the stage is at most `r.effect`.
3. No option is used on an earlier node of the chain. The set of names used on the last node equals the set of names in `r.options`. Order and repeats of names don't count, on neither side.
4. Let `v[0]`, `v[1]`, ... be the values of the arguments of the reading (section 7.4) in word order, whatever each of them belongs to, and `g[0]` to `g[m-1]` the globs in `r.args`. There are at least `m` values, and with `m` 0 there is none. For each `k`, `EXACT(g[min(k, m-1)], v[k])` holds: the last glob repeats. Each use of an option with a value counts with its value, also an empty one, and so does an operand `-`. An option without a value adds nothing, `FILLS_FIRST` neither.

`DENIED(v)` holds for a string `v` when one of these holds for some `d` in `server.words`:

- `d` consists of ASCII digits only, and `v` holds a byte above `0x7F`;
- `d` consists of ASCII digits only, and some run of ASCII digits in `v` equals `d`, when both are compared without the zeros at their start. A run has at least one digit, and what stands before and after it is no ASCII digit or the end of `v`. All runs count;
- `d` holds anything else than ASCII digits, and `KEY(d)` is a contiguous part of `KEY(v)`.

### 8.2 The directory

If `directory` is not empty, the first that applies ends the question:

1. It doesn't start with `/`, isn't valid UTF-8, differs from `CLEAN(directory)`, or holds a control character of section 3.1 or one of the bytes `` space ; & | $ ` " ' < > ( ) { } [ ] * ? ~ \ ! # ``: `BAD_DIRECTORY`, class `UNKNOWN`.
2. `DENIED(directory)`: `SERVER_WORD`, class `FORBIDDEN`.
3. `HIDDEN(directory)`: `DIRECTORY_REFUSED`, class `SECRET`.

### 8.3 Path arguments

For an understood stage, take each argument of the kind `PATH` whose value `v` is not `-`, in word order. The first problem ends the stage at the word of the argument. The class is `SECRET`, for `WRITE_REFUSED` it is `FORBIDDEN`.

1. If `v` starts with `/`, let `p = v`. Otherwise, if `directory` is not empty, let `p = JOIN(directory, v)`. Otherwise there is no `p`: if `policy.allow` is not empty, `PATH_RELATIVE`. If it is empty, step 2 is left out, because the net has judged the name. Steps 3 and 4 hold in every case, so a relative path never passes them.
2. If there is a `p`: let `(verdict, c) = EVAL(p)`. If `verdict` is not `ALLOW`: `PATH_REFUSED`, `detail` is the verdict's number in Stage 1, section 7.4.
3. If the reading recurses and the argument has `TARGET`: `v` MUST start with `/`, no part of `v` between two `/` or at its end may be `..`, and `ANY(L, c)` MUST hold, where `L` is `writeWalk` if the argument has `WRITE`, and `walk` if it hasn't. Only that one list counts. Else `WALK_REFUSED`.
4. If the argument has `WRITE`: `APP(v)` MUST hold, else `WRITE_REFUSED`.

### 8.4 Stages that write

For an understood stage with an effect above 0, after section 8.3:

1. If `server.only` is true: some entry of `server.writes` MUST equal the path of the last node of the chain or be the beginning of it, word by word. Else `WRITE_NOT_LISTED`.
2. If `directory` is not empty, the command MUST have one stage, over all its parts. Else `WRITE_IN_DIRECTORY`.

Both have the class `FORBIDDEN`.

**Checks.** When `decision` is `APPROVAL` or `ALLOW`, `checks` holds one entry for each argument with `WRITE`, in word order, repeats included. By section 9.2 they all belong to one stage. An entry is the value, and whether its `Arg` has `FOLDER`. The gateway resolves each of them on the server before it runs the command, also a command that needs no approval. The folder above the target has to exist then. The gateway resolves it as an existing folder and asks `parent` (section 9.5) with the result. It refuses when an entry without `FOLDER` is a folder.

## 9. The verdict

### 9.1 The class of a stage

The first that applies gives the class, the code and the word:

1. A word of the stage, word 0 included, with `DENIED`: `SERVER_WORD`, `FORBIDDEN`, at the first such word.
2. The net (section 5) refuses: `NET_LIMIT` or `NET_REFUSED`, at the first such word.
3. Reading the stage (section 7) stops, or a check of 7.6 fails: that code.
4. Section 8.3, then section 8.4.
5. Otherwise the class is the effect, and the code is `UNDERSTOOD`.

### 9.2 All stages together

```
v := ALLOW with class READ; d := none
for k in 0 .. number of stages - 1:
  SECRET:               v := DENY with class SECRET; d := k; stop
  FORBIDDEN or UNKNOWN: if v is not DENY: v := DENY with the class of k; d := k
  REVERSIBLE or IRREVERSIBLE:
      if v is not DENY:
          v := APPROVAL; d := k
          its class is IRREVERSIBLE if any stage up to k has that class, else REVERSIBLE
  READ:                 no change
if v is APPROVAL and more than one stage has the class REVERSIBLE or IRREVERSIBLE:
  v := DENY with class FORBIDDEN and the code SEVERAL_WRITES; d := the second such stage
if v is APPROVAL and some stage j < d sends:
  v := DENY with class FORBIDDEN and the code SENDS_BEFORE_WRITE; d := the smallest such j
return v, stage d
```

A stage **sends** when some node of its chain has `SENDS`, or some option that it uses has `SENDS`. `j < d` counts over all parts.

So a `SECRET` stage decides, wherever it stands. Otherwise the first refused stage decides, otherwise the second one that writes, otherwise the first one that sends before a write, otherwise the one that writes. The answer takes `code`, `detail` and `word` from stage `d`, for `SEVERAL_WRITES` and `SENDS_BEFORE_WRITE` they are that code, `0` and `0xFFFF`. Without a `d` they are `UNDERSTOOD`, `0` and `0xFFFF`, and `stage` is `0xFFFF`.

**One write, no more,** because the gateway looks at the target of a write before the command runs. A first write could change what was looked at for the second. What stands before the one write only reads.

**Nothing from the network before a write.** What a stage with `SENDS` brings, nobody sees in the text of the command. It could end up in the file, or decide after `&&` whether the write runs. Such a stage may stand after the write.

### 9.3 Approvals

```
Ticket := kind: COMMAND | UPLOAD
          context, directory, text: strings
          expires: number
          used: flag
```

A ticket **covers** a question when `kind` fits, `context`, `directory` and `text` equal those of the question byte for byte, `now < expires`, and `used` is false. For `decide` the text is `command`.

If the verdict is `APPROVAL`, the first of these that applies counts:

1. A ticket covers the question: `decision` becomes `ALLOW`, and `ticket` is the index of the first one that covers it.
2. An entry of `server.runs` covers stage `d`, the one that writes: `decision` becomes `ALLOW`, `code` is `RUNS_UNASKED`, `detail` is the index of the first such entry. The class stays that of the write, `word` and `ticket` stay `0xFFFF`.
3. Otherwise it stays `APPROVAL`.

Neither changes a `DENY`. The ticket comes first, so that an approval that somebody gave is used up. An answer that is `ALLOW` without a ticket names none.

The core doesn't know which tickets were used: the gateway keeps that, marks the ticket as used before it runs the command, and never sends it again as unused.

### 9.4 Codes

| Code | Name | Class | Code | Name | Class |
|---|---|---|---|---|---|
| `0x00` | `UNDERSTOOD` | 0, 1, 2 | `0x21` | `BLANK` | 4 |
| `0x01` | `UNKNOWN_VERB` | 4 | `0x22` | `CONTROL_CHARACTER` | 4 |
| `0x02` | `VERB_DIRECTORY` | 4 | `0x23` | `SPLIT_ERROR` | 4 |
| `0x03` | `UNKNOWN_SUBCOMMAND` | 4 | `0x24` | `NO_STAGE` | 4 |
| `0x04` | `MISSING_SUBCOMMAND` | 4 | `0x25` | `TOO_MANY_WORDS` | 4 |
| `0x05` | `UNKNOWN_OPTION` | 4 | `0x26` | `TOO_MUCH_TEXT` | 4 |
| `0x06` | `UNEXPECTED_VALUE` | 4 | `0x30` | `NET_LIMIT` | 5 |
| `0x07` | `MISSING_VALUE` | 4 | `0x31` | `NET_REFUSED` | 5 |
| `0x08` | `VALUE_FORM` | 4 | `0x40` | `BAD_DIRECTORY` | 4 |
| `0x09` | `OPTION_LIKE_VALUE` | 4 | `0x41` | `DIRECTORY_REFUSED` | 5 |
| `0x0A` | `REPEATED_OPTION` | 4 | `0x42` | `SERVER_WORD` | 3 |
| `0x0B` | `DASHDASH_REFUSED` | 4 | `0x43` | `PATH_RELATIVE` | 5 |
| `0x0C` | `OPTION_AFTER_OPERAND` | 4 | `0x44` | `PATH_REFUSED` | 5 |
| `0x0D` | `BAD_ARGUMENT` | 4 | `0x45` | `WALK_REFUSED` | 5 |
| `0x0E` | `TOO_FEW_OPERANDS` | 4 | `0x46` | `WRITE_REFUSED` | 3 |
| `0x0F` | `TOO_MANY_OPERANDS` | 4 | `0x47` | `WRITE_NOT_LISTED` | 3 |
| `0x11` | `FORBIDDEN_EFFECT` | 3 | `0x48` | `WRITE_IN_DIRECTORY` | 3 |
| `0x12` | `SELECTOR_MISSING` | 3 | `0x49` | `UPLOAD_REFUSED` | 3 |
| `0x13` | `SENDS_AFTER_PIPE` | 3 | `0x4A` | `PARENT_REFUSED` | 3 |
| `0x14` | `FOLLOWS_LINKS` | 3 | `0x4B` | `SEVERAL_WRITES` | 3 |
| `0x15` | `NO_TARGET` | 3 | `0x4C` | `RUNS_UNASKED` | 1, 2 |
| `0x16` | `NEEDS_OPTION` | 4 | `0x4D` | `SENDS_BEFORE_WRITE` | 3 |
| `0x20` | `INVALID_UTF8` | 4 |  |  |  |

`detail` is `0x00` unless a rule names it. `word` is `0xFFFF` unless a rule names a word, and `stage` is `0xFFFF` when no single stage decides.

### 9.5 The other questions

They use the same policy and server lists and have no table. `stage` and `word` are `0xFFFF`. In each list below the first that applies counts.

**`file`**: may this file be read? Input: policy, server, `path`. The answer also holds a canonical path, which is empty unless the decision is `ALLOW`.

1. `path` isn't valid UTF-8: `DENY`, `SECRET`, `PATH_REFUSED`, with the verdict of `EVAL(path)` as `detail`.
2. `path` holds a control character of section 3.1: `DENY`, `UNKNOWN`, `CONTROL_CHARACTER`. A `**` doesn't match a line break, so without this step a protected folder would be open for a file with one in its name.
3. `DENIED(path)`: `DENY`, `FORBIDDEN`, `SERVER_WORD`.
4. The verdict of `EVAL(path)` isn't `ALLOW`: `DENY`, `SECRET`, `PATH_REFUSED`, with the verdict as `detail`.
5. Otherwise `ALLOW`, `READ`, `UNDERSTOOD`, and the canonical path of `EVAL(path)`.

The gateway asks this for the path in the request, and again for the path that the server resolves.

**`upload`**: may a file be put here? Input: policy, server, `context`, `now`, `tickets`, `path`, `content`. `content` is what the approval was given for, for example a size and a checksum. The core only compares it.

1. Not `UP(path)`: `DENY`, `FORBIDDEN`, `UPLOAD_REFUSED`.
2. `DENIED(path)`: `DENY`, `FORBIDDEN`, `SERVER_WORD`.
3. A ticket of the kind `UPLOAD` covers the question, with `content` as `directory` and `path` as `text`: `ALLOW`, `IRREVERSIBLE`, `UNDERSTOOD`, and the index of the first such ticket.
4. `APP(path)`, and `EXACT(g, path)` for some `g` in `server.uploads`: `ALLOW`, `IRREVERSIBLE`, `RUNS_UNASKED`, `detail` is the index of the first such `g`.
5. Otherwise `APPROVAL`, `IRREVERSIBLE`, `UNDERSTOOD`.

**`parent`**: is this the folder that the write named? Input: policy, server, `file`, `parent`.

1. Not `APP(file)`: `DENY`, `FORBIDDEN`, `PARENT_REFUSED`.
2. `DENIED(file)`: `DENY`, `FORBIDDEN`, `SERVER_WORD`.
3. `parent` isn't `file` without its last `/` and what follows it: `DENY`, `FORBIDDEN`, `PARENT_REFUSED`.
4. Otherwise `ALLOW`, `READ`, `UNDERSTOOD`.

For uploads the gateway compares the folder itself, because an upload may go outside `roots`.

## 10. Promises

* **E1 The answer is this text.** For every body of 1 to 262,144 bytes, the response is exactly the one of sections 2 to 9 and 11. Only the `name` and the `version` in `hello` are the program's own: two constants.

E1 is the promise that counts. P and Q follow from the text: they are written down for the reader, and because each can be proved and checked alone. A program without E1 is not finished, however many of the others it has: a program that refuses everything satisfies all the others except Q7.

P and Q hold for every request with the status `OK`. "Possible" means: `decision` is `APPROVAL` or `ALLOW`.

**The table (sections 6 and 7).** An understood stage has a reading.

* **P1 Nothing unknown passes.** The verb, every subcommand and every used option of an understood stage are in the table with their exact names. Every other word is a value of a used option, an operand that fits its slot, or the one `--`.
* **P2 The highest effect counts.** The effect of an understood stage is the highest one among the nodes of the chain and the used options.
* **P3 Every path argument is judged.** If a command is possible, each argument of the kind `PATH` in it, other than `-`, has passed section 8.3.
* **P4 A bigger table never changes an answer.** `CUT`, `LEX` and the net don't use the table. Let `T'` be `T` after removing any nodes, options, `verbDirs` entries, or strings in `words` of an `Arg` or a `Part`, and let neither be bad. If a stage read with `T'` is not `UNKNOWN`, it gives the same with `T`. So if a command is possible with `T'`, the whole answer is the same with `T`. `plain`, flags, counts, slots, parts, classes and `bytes` can't be removed: changing them is changing a row.
* **P4a Rows can be left out.** Let `T'` hold the same `verbDirs` as `T` and only the nodes whose verb is in some set. If `T` isn't bad, `T'` isn't bad. A stage whose verb name (section 7.1) is in the set gives the same with both. Any other stage is refused with `T'`: its class is never 0, 1 or 2.
* **P5 No sending after a pipe.** An understood stage with `pos > 0` uses nothing with `SENDS`. It speaks about the pipe only: whether a part runs after `&&` can still depend on a read before it.
* **P6 Walks are bounded.** If a command is possible and a stage recurses, either nothing is walked (`PIPE_STDIN`, `pos > 0`, no target), or no used option has `FOLLOWS`, there is a target, and for each target the canonical path `c` of section 8.3 matches `writeWalk` if it has `WRITE`, and `walk` if it hasn't. An effect above 0 alone doesn't change the list.

**The whole answer.**

* **Q1 Protected stays protected.** If a command is possible, no candidate of section 5 in any word but the verbs is refused by the judgement of section 5. This doesn't depend on the table.
* **Q2 No write without a yes.** If `decision` is `ALLOW` and `class` is 1 or 2, exactly one of these holds:
  * `ticket` names a ticket that covers the question, and `code` is `UNDERSTOOD`;
  * `ticket` is `0xFFFF`, `code` is `RUNS_UNASKED`, and `detail` names the entry of the server: for `decide` the first one of `runs` that covers the only stage that writes, for `upload` the first one of `uploads` that fits the path, and `APP(path)` holds.

  If `decision` is `ALLOW` and `class` is 0, every stage has the class `READ`. With empty `runs` and `uploads` a write is only allowed with a ticket.
* **Q3 A yes is for one text.** Two questions that differ in `context`, `directory` or `command` are never covered by the same ticket. A used or expired ticket covers nothing.
* **Q4 Every written file is reported.** If a command is possible, `checks` holds exactly the arguments with `WRITE`, each satisfies `APP`, and all belong to one stage.
* **Q5 The server can only narrow.** Adding entries to `server.words`, `policy.deny`, `protected`, `globalDeny`, `noWrite`, `noUpload` or `unitDeny`, or removing entries from `units`, `roots`, `writes` while `only` is true, `writable`, `walk`, `writeWalk`, `safe` or `globalAllowOverride`, never turns a `DENY` into something else. Setting `only` doesn't either. For `allow` this holds for removing an entry as long as another one is left. The step between an empty list and the first entry is a change of rule, not of size: with entries, only what is on the list may be touched and `EVAL` doesn't look at `globalDeny` for it, without entries everything may be touched that isn't denied. `UP` and `HIDDEN` look at `globalDeny` in both cases. It can widen and narrow at the same time, in both directions.

  **`runs` and `uploads`,** about `decision` alone, for two requests with the status `OK` that are the same in everything else: whatever is in these lists, a `DENY` stays a `DENY`. Removing an entry, or lowering `effect` from 2 to 1, never turns an `APPROVAL` into an `ALLOW`. Changing `options` or `args` makes another entry. Adding can only turn an `APPROVAL` into an `ALLOW`. `detail` can change with each of these, because another entry can become the first.
* **Q6 One refusal is enough.** If any stage is `FORBIDDEN`, `UNKNOWN` or `SECRET`, `decision` is `DENY`.
* **Q7 One answer, always the same.** The core ends for every body, without a panic, and the same body gives the same response.
* **Q8 A command is what its parts are.** Everything but `command` stays the same. A command is possible only if each of its parts alone is possible, and at most one of its stages has an effect above 0.
* **Q9 An old entry lets nothing new run.** Let `T` be a table that has the node with the path `r.words`, every node whose path is a beginning of it, and on that node every option in `r.options`, and `T'` the same nodes and `verbDirs` with more nodes and more options. Policy, server, the words of the stage and `pos` are the same for both. A stage that isn't understood with `T` and is understood with `T'` isn't covered by `r`. It doesn't speak of a row that is changed, nor of new strings in `words`.
* **Q10 Nothing from the network before a write.** If a command is possible and one of its stages has an effect above 0, no stage before it uses anything with `SENDS`.

### 10.1 P4 for each new kind

| Kind | Does P4 hold? | Why |
|---|---|---|
| Pattern (list, template, name) | yes | The language only grows with `words`. The choice of a cut has no effect on the answer. |
| Group without subcommand | yes | The bare form has no operands, so no word can turn into a subcommand. |
| Options handed down to subcommands | not in the engine | The table file repeats them in each row. Nothing to prove. |
| Leaf without options (`LITERAL`) | yes | Every word is an operand, whatever the table holds. A table that gives such a leaf an option is bad. |
| Value with a dash | yes | It is a flag of the row. The word after the option is its value or an error, before and after. |
| One option needs another | yes | A missing partner gives `UNKNOWN`. If the partner isn't in the smaller table, that table is bad. |
| Host in normal spelling | yes | The spelling doesn't depend on the table. More allowed beginnings only add values that fit. |
| From a server list | yes for the table | The server lists have their own promise, Q5. |

## 11. Protocol

### 11.1 Frames

```
frame    := length:u32 body[length]        # 1 <= length <= 262144
request  := op:u8 payload
response := status:u8 payload              # payload only with status OK
bytes    := len:u16 raw[len]
list(T)  := count:u16 T[count]
flag     := u8, 0 or 1
```

End of input between two frames: exit code 0. A length of 0 or above 262,144, or end of input inside a frame: exit code 2 and no answer for that frame. The program reads frames from standard input, writes exactly one response frame per request to standard output, in order, and flushes after each. It uses no clock, random number, environment, file or network while it answers. The time comes with the question.

### 11.2 Operations

| Op | Name | Request after the op | Response after the status `OK` |
|---|---|---|---|
| `0x10` | `hello` | protocol:u16 zero:raw[32] | protocol:u16 name:bytes version:bytes zero:raw[32] maxFrame:u32 ops:list(u8) |
| `0x20` | `table` | tableId:raw[32] table | tableId:raw[32] nodes:u16 |
| `0x21` | `decide` | tableId:raw[32] table policy server context:bytes now:u64 tickets:list(ticket) directory:bytes command:bytes | tableId:raw[32] answer checks:list(check) |
| `0x22` | `file` | tableId:raw[32] policy server path:bytes | tableId:raw[32] answer canonical:bytes |
| `0x23` | `upload` | tableId:raw[32] policy server context:bytes now:u64 tickets:list(ticket) path:bytes content:bytes | tableId:raw[32] answer |
| `0x24` | `parent` | tableId:raw[32] policy server file:bytes parent:bytes | tableId:raw[32] answer |

```
table  := verbDirs:list(bytes) nodes:list(node)
node   := path:list(bytes) kind:u8 effect:u8 flags:u16 min:u16 max:u16 slots:list(arg) options:list(option)
option := name:bytes mode:u8 effect:u8 flags:u8 needs:bytes plain:list(bytes) [ arg ]   # arg only when mode is not 0
arg    := kind:u8 flags:u8 words:list(bytes) parts:list(part)
part   := repeat:u8 lead:bytes words:list(bytes) class:u8 chars:bytes
policy := protected safe globalDeny globalAllowOverride allow deny walk writable noWrite writeWalk noUpload unitDeny   # each list(bytes)
server := words:list(bytes) units:list(bytes) roots:list(bytes) only:flag writes:list(list(bytes)) runs:list(run) uploads:list(bytes)
run    := words:list(bytes) effect:u8 options:list(bytes) args:list(bytes)
ticket := kind:u8 context:bytes directory:bytes text:bytes expires:u64 used:flag
answer := decision:u8 class:u8 code:u8 detail:u8 stage:u16 word:u16 ticket:u16
check  := path:bytes folder:flag
```

| Field | Values, flags from bit 0 upwards |
|---|---|
| node `kind` | `0` LEAF, `1` GROUP |
| node `flags` | `DASHDASH`, `INTERLEAVE`, `WORD_STYLE`, `STDIN`, `SENDS`, `RECURSES`, `NEEDS_SELECTOR`, `PIPE_STDIN`, `BARE`, `LITERAL` |
| `mode` | `0` NONE, `1` ATTACHED, `2` SEPARATE, `3` EITHER, `4` OPTIONAL |
| option `flags` | `REPEATABLE`, `SENDS`, `RECURSES`, `FOLLOWS`, `SELECTOR`, `FILLS_FIRST` |
| arg `kind` | `1` PATH, `2` NUMBER, `3` WORD, `4` HOST, `5` URL, `6` TEXT, `7` PATTERN, `8` LISTED |
| arg `flags` | `TARGET`, `WRITE`, `FOLDER`, `DASH` |
| `repeat` | `0` ONCE, `1` MAYBE, `2` ANY, `3` SOME |
| part `class` | `LOWER`, `UPPER`, `DIGIT` |
| ticket `kind` | `1` COMMAND, `2` UPLOAD |
| `effect` of a `run` | every value is well formed, one other than 1 or 2 is `BAD_SERVER` |

`chars` holds the `bytes` of a part. Bits without a name are zero. In the answer to `hello`, `name` and `version` have 1 to 64 bytes of `A-Z a-z 0-9 . _ + -`, `zero` is 32 zero bytes, `maxFrame` is 262,144, and `ops` is `20 21 22 23 24` in this order.

### 11.3 Status

| Status | Name | Meaning |
|---|---|---|
| `0x00` | `OK` | the payload follows |
| `0x01` | `MALFORMED` | short payload, extra bytes, a value or flag out of range, a reserved bit that is set, a node path with 0 words, a `lead` of more than one byte |
| `0x02` | `UNKNOWN_OPCODE` | the rest of the body is ignored |
| `0x03` | `LIMIT_EXCEEDED` | a limit of section 11.4 is exceeded |
| `0x04` | `BAD_TABLE` | section 6.3 |
| `0x05` | `BAD_POLICY` | a glob of the policy isn't valid UTF-8, or an entry of `safe` isn't valid |
| `0x06` | `BAD_SERVER` | section 8.1 |

The first that applies counts, in the order `0x02`, `0x01`, `0x03`, `0x04`, `0x05`, `0x06`. Each is checked over the whole payload before the next one. Every status except `OK` is a body of one byte and is a refusal. The program goes on with the next frame.

### 11.4 Limits

| Item | Limit |
|---|---|
| Table: `verbDirs` entries | 8, each at most 256 bytes |
| Table: nodes, words in one node path | 1,024, 4 |
| Table: options of one node, options in all | 256, 8,192 |
| Table: one word of a node path, an option name, `needs`, a string in `words`, `plain` or a part | 64 bytes |
| Table: slots of a node, parts of a pattern | 4, 8 |
| Table: strings in one list `words` or `plain` of an option, argument or part, strings in all of them | 128, 16,384 |
| Table: `bytes` of a part | 32 |
| Policy: globs in one list, in all lists | 1,024, 2,048, each at most 256 bytes |
| Policy: `safe` entries | 32, each at most 256 bytes |
| Server: entries in each of `words`, `units`, `roots`, `writes` | 256 |
| Server: one entry of `words`, `units`, `roots`, one word in an entry of `writes` | 256 bytes |
| Server: words in one entry of `writes` | 4 |
| Server: entries in `runs`, in `uploads` | 64, 256 |
| Server: one entry of `runs`: words, options, globs | 4, 32, 32 |
| Server: one word, one option name, one glob in `runs` or `uploads` | 256, 64, 256 bytes |
| Tickets | 64 |
| `context` and `content`, also inside a ticket | 1,024 bytes |
| `directory` of a question or a ticket | 1,024 bytes |
| `path`, `file`, `parent` | 4,096 bytes |
| `command`, `text` of a ticket | 8,192 bytes |

**Cost.** The table and the policy come from the operator, the command from an agent. So with the real rules the time of a question must have an upper bound that no command exceeds. Section 3.3 limits what the net has to judge, the rest is limited by the 8,192 bytes of a command. A program SHOULD fold each word and the folder once. It may skip a glob only if a fixed text that the glob requires is absent from the complete string given to the matcher, folded in the same way. A fixed text can span the place where the folder and the word are joined.

**The worst question** is part of the tests of a core. The test takes the real rule file, builds the commands that reach the limits (load just below 32,768 with one long word, with many short words and a long folder, with the fixed texts of as many globs as possible, the same with one `//` in the word, so that each part of the word is judged a second time in its `CLEAN` form, with a full `runs` list for the row that writes, and the longest value for each pattern of the table) and measures the longest answer. The time limit of the gateway has to be at least ten times that. When it passes, the gateway refuses the command, ends the program and starts it again, because a core answers one question after the other.

`min` and `max` are checked only by section 6.3. An entry of `writes` or `runs` without a word, or with an empty word, is `BAD_SERVER`. The globs of `runs` and `uploads` don't count for the sum over the lists of the policy. The size of the command is checked here, the number of its words in section 3.3.

### 11.5 Who vouches for what

- **The whole table is checked once.** At the start the gateway reads the rule file, computes `tableId`, the SHA-256 of its exact bytes (of several files: one after the other in the order in which they are named, with nothing between them), and sends every row with `table`. If the answer isn't `OK`, or if the whole table doesn't fit into one frame, the gateway doesn't start.
- **Each question holds only some rows.** The gateway splits the command with its own `CUT` and `LEX` and sends every row whose verb is the verb name of a stage, of all parts: the first word, or what follows its last `/`. If the text can't be split, it sends no row. By P4a the answer is the one that the whole table gives, or a refusal. So a mistake in this step can refuse, and can't allow.
- **A question that doesn't fit is refused before it is sent.** If the body would have more than 262,144 bytes, the gateway refuses the command itself and says so. It never sends a part.
- **`tableId` in an answer is a label.** The core copies it. It proves which file the question named, not that the rows come from that file. The gateway vouches for that. It is the only part that sees the file, and this one step isn't proved. A test compares the answers for each example of the table with the whole table and with the chosen rows. Where the whole table doesn't fit into the frame, it calls the core without the frame.
- **What the core can't know,** the gateway answers for: what the server resolves a path to, whether a ticket was used, the time, and that the command that runs is the text that was judged.

### 11.6 What the gateway does with an answer

**The text that runs.** After an `ALLOW`, and after its own checks on the server, the gateway sends exactly `RUN(directory, command)`:

```
RUN(directory, command) := command                                                       if directory is empty
                           "cd -- " ++ QUOTE(directory) ++ " && { " ++ command ++ " ; }"    otherwise
```

`QUOTE` puts single quotes around the text and writes a single quote inside as `'\''`. If `cd` fails, nothing of the command runs. Nothing in a possible command can leave the group: `LEX` accepted each part, so quotes are closed, there is no unquoted `{ } ( ) <`, no line break, no comment that would hide the closing `}`, and the last part isn't empty. This needs an account with a POSIX shell. The core doesn't see the text that is sent. The gateway vouches for it, with a test that reads what it sends, and a run in dash, bash and BusyBox: with `a ; b` and a missing folder neither part leaves a trace, with an existing folder both run in it.

**`APPROVAL` without a way to approve.** A gateway that has no form for approvals refuses, with the reason that the write needs an approval and that it has no way to give one. The answer to the caller doesn't name the list `runs`. The log keeps the answer of the core beside the refusal, so that it can be told apart from a `DENY`. Nothing was written then, so it is no record of a write.

**The record of a write that ran** says which of the two it was: a ticket, or `RUNS_UNASKED` with the text of the entry, not only its index, because the list can change.

**At the start** the gateway checks each entry of `runs` against the whole table and doesn't start when one of these fails:

1. Every beginning of `words` is a node, each of them except the whole path is a `GROUP`, and the last node is a `LEAF` or has `BARE`.
2. Every name in `options` is an option of the last node.
3. The highest effect among the chain and the named options is at least 1 and at most `effect`.
4. If `args` is empty, both of these hold: every named option has the mode `NONE` or `OPTIONAL`; and the last node has `min` 0, or `min` 1 and some named option has `FILLS_FIRST`.

These are necessary for an entry to let a write run without asking, not sufficient: an entry can pass them and never do it. For a server that may write and has no `runs`, a gateway without a form for approvals logs that no command can write without a ticket.

**When a write asks,** the log for the owner names the server, the revision of its settings, the row and the effect. For each entry with these words it names the index and the first of the four conditions in section 8.1 that failed, without a value of the command. "No such entry", "an entry that doesn't fit", a refusal by the core and a refusal by the gateway are four different messages.

### 11.7 Version 2

`hello` has the layout of version 2 with 32 zero bytes in the place of the checksum, so that both sides understand each other's first answer. A version 3 core ignores the protocol number and the 32 bytes of the request and always answers protocol 3. A version 2 core answers 2.

- A gateway of version 3 refuses to start with a core that answers 2, and says which version it needs. A gateway of version 2 refuses a core that answers 3. No gateway falls back to another core.
- The operations of version 2, `0x01` to `0x08`, don't exist in version 3: `UNKNOWN_OPCODE`. The new ones have other numbers, so that no question can be taken for one of the other version.
- A core that doesn't name all of `0x20` to `0x24` isn't complete and is refused.
