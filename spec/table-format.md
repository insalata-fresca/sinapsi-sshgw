# The rule file

One text file holds the table, the pattern lists of the policy, and for each row its source and its examples. `cmd/table` reads it, checks it, runs the examples and writes one frame with the operation `table` of [the protocol](core-v3.md). With `-check` it only checks and is silent when all is well. The text may be spread over several files, which are read as one in the order in which they are named.

## 1. Form

- One statement per line. Indentation has no meaning. A line whose first character other than a space is `#` is a comment.
- Tokens are separated by spaces. `(` and `)` are tokens of their own. A token with a space, a parenthesis, a quote or nothing in it is written as a JSON string: `"%H %s"`. All text is printable ASCII, `0x20` to `0x7E`, except in comments, `source` and `trial`.
- **A token in quotes is always itself.** Only without quotes `@name` stands for all words of a named list, `a-z`, `A-Z` and `0-9` stand for a class, and `chars`, `lead` or another keyword has its meaning. So the word `a-z` is written `"a-z"` and a word that begins with `@` is written `"@demo"`. `@` alone without quotes is the word `@`. There are only these three classes: `a-f` or `a-zA-Z` is plain text.
- **Where a class or a named list has no meaning, a token that looks like one is an error:** `@name`, `a-z`, `A-Z` and `0-9` without quotes in `verbdirs`, in a glob of `policy` or as a class outside of a PART. `@name` without a list of that name is always an error. The bounds of a `leaf` that happen to be 0 and 9 are written `"0-9"`.
- Each file is UTF-8, ends with a line feed, also an empty one, and holds none of these signs, in no comment either: control characters except the line feed, U+2028, U+2029, and the marks for writing direction U+200E, U+200F, U+061C, U+202A to U+202E and U+2066 to U+2069. They could show a reader another text than the program reads.
- A glob of `protected` starts with `/` or `*`. Anything else could never match.
- `pass` and `refuse` need a command that can be split into words. A `refuse` that ends in section 3 of the specification is an error, because it says nothing about the row. So a comment behind the command is one too.
- A list that only itself uses counts as unused. A `trial` whose text starts with `none` needs a colon right after `none` and then a reason.
- `#` begins a comment only at the start of a line and after `text`. Anywhere else a token that begins with `#` is an error, unless it is in quotes.
- A list in `word`, `url`, `once`, `maybe`, `any`, `some`, `list` or `plain` isn't empty.
- Exactly one space separates `pass` or `refuse` from the command. Every byte after it, up to the end of the line, belongs to the command as it stands. It isn't cut into tokens, and quotes in it belong to the command.
- Names are defined before they are used. The same name twice, an unknown statement or an unused list or block is an error.

| Statement | Meaning |
|---|---|
| `verbdirs /usr/bin ...` | folders in which a verb may be named |
| `policy protected GLOB ...` | adds entries to a list of the policy. The names are those of the specification, section 4.1 |
| `policy LIST copies GLOB ...` | only for `protected` and `globalDeny`: each glob, and four more with `~*`, `.*`, `-*` and `_*` at its end, because copies of a file are named like that. The glob ends with the end of a name, not with `*` or `/`. The core gets five entries, and all five count for the limits. In quotes, `"copies"` is a glob |
| `words NAME WORD ...` | a named list. The same name again on the next line continues it |
| `block NAME` ... `end` | a named group of `opt` lines |
| `tool VERB` | begins a tool. Every row until the next `tool` belongs to it |
| `source TEXT` | where the rows come from. Stands after `tool`, or in a row that has another source |
| `trial TEXT` | what was run in a container, or `none:` and the reason |
| `row VERB SUB ... : SHAPE` | begins a row |
| `also VERB SUB ...` | the same row under another path |
| `slot ARG` | the next slot of the row |
| `opt NAME ... MODE [ARG] [FLAG ...]` | one option for each name, all alike |
| `use NAME` | the options of a block |
| `pass COMMAND` | an example that is understood by this row |
| `refuse COMMAND` | an example that is refused, and should be |

**SHAPE** is `leaf MIN-MAX`, `group` or `bare`, then any of `dashdash interleave wordstyle stdin sends recurses needs-selector pipe-stdin literal effect=1 effect=2 effect=3`. `bare` is a group with the flag `BARE`. `literal` stands only with `leaf`. Such a row has no `opt` and no `use`, and all its slots are `text`: every word after its path is an operand, also one with a dash in front.

**MODE** is `none`, `attached`, `separate`, `either` or `optional`.

**FLAG** is one of `repeat sends recurses follows selector fills-first effect=1 effect=2 effect=3 needs(NAME) plain(WORD ...)`.

**ARG:**

| Written | Kind |
|---|---|
| `path`, `path(target)`, `path(write folder target)` | PATH with its flags |
| `number` | NUMBER |
| `word(WORD ...)` | WORD |
| `host`, `host(@ +)` | HOST, with the allowed beginnings |
| `url(http https)` | URL |
| `text` | TEXT |
| `pattern(PART ...)` | PATTERN |
| `list(SEP ITEM ...)` | short for `pattern(once(ITEM ...) any(lead(SEP) ITEM ...))` |
| `listed(units)` | LISTED |

`dash` after the ARG, as in `number dash`, sets the flag `DASH`. After an ARG with `text`, the rest of the line from `#` on is a comment that says what the tool does with the value. It is required (section 3, rule 5).

**PART** is `once(...)`, `maybe(...)`, `any(...)` or `some(...)`. Inside stand words, the classes `a-z`, `A-Z` and `0-9`, `chars(STRING)` for single bytes, and `lead(STRING)` for the byte before each item.

```
words demo-fields NAME SIZE STATE

block common
  opt -q --quiet none
  opt --limit either number
end

tool demo
  source demo(1), version 2.4, debian 13
  trial 2.4 in a container: wrote nothing, opened only the named file
  row demo : group
    pass demo list
    refuse demo
  row demo list : leaf 0-1 interleave
    also demo ls
    # also names only this path. Its options and examples are those of the row
    slot pattern(some(a-z A-Z 0-9 chars("._-")))
    use common
    opt -o --output either list("," @demo-fields)
    opt -t --type either word(json plain) needs(--output) plain(plain)
    pass demo list --quiet -o NAME,SIZE
    refuse demo list --output NAME,OTHER
```

## 2. What the checker refuses

- A table that is bad by section 6.3 of the specification, a policy that is bad by its section 4.1, or anything above a limit of its section 11.4. The whole table has to fit into one frame.
- A tool without a `source`, a tool without a `trial` line, a row without a `pass` and a `refuse`.
- A `pass` that `decide` doesn't answer with `ALLOW` or `APPROVAL`, or in which this row, under one of its paths, isn't a node of a chain.
- A `refuse` that `decide` answers with `ALLOW` or `APPROVAL`, or with the code `UNKNOWN_VERB`. The whole table counts, so another row that accepts the command is an error too. The checker prints the code and the word that decided.
- A row with `effect=3` needs no `pass`. It needs a `refuse` that `decide` answers with `FORBIDDEN_EFFECT` in a stage whose chain has this row, under one of its paths.
- `text` without a comment.
- An option or slot with `host` or `url` where no node of the chain has `sends`.
- A row that is never reached, for example a subcommand of a node that isn't a group.

Examples use invented names, addresses from the ranges for documentation, and hosts below `.invalid`. They run with an empty folder and without a server list. For a row that writes the checker uses the folder `/srv/demo` as `roots` and `demo.service` as `units`.

## 3. Rules for writing a row

1. **A row allows. Everything else is refused.** Leave out what nobody asked for. An option whose effect isn't clear from the source is left out.
2. **The row must cut the words like the tool does.** This is the most important rule. For each option the source says whether it takes a value, and whether the value may stand in the same word, in the next one, or both. A wrong mode shifts every word after it. If versions differ, the option is left out.
3. **`interleave` only if the tool reads options after operands. `dashdash` only if the tool knows `--`.**
4. **A path is always `path`,** also when the tool only looks at its name, size or time. A folder in which the tool walks is `path(target)`, and the option or row that makes it walk has `recurses`.
5. **`text` and `literal` only for data.** Never for a path, a program, an address, a query language that can write or call something, or a template that can print other fields. Those get a `pattern`, a `word` list or are left out. Each `text` has a comment that says what the tool does with it.
6. **A template or a list of columns names each allowed field.** Never take the whole object. A field that can show a password, an environment or a command line is left out.
7. **Pieces side by side.** The tool may read two allowed pieces as one longer one. Check that for each template.
8. **A tool that starts other programs, reads a script, or can write its output to a file** only gets the options that do none of that. A command that the shell has built in must not change the shell for the next command in the line: no `printf -v`, and `command` only with `-v` and names.
9. **Network tools:** the address is `host` or `url`. The row has `sends`. So has a row that reaches a server which isn't named in the command, or that mounts one.
10. **A write** has an effect of 1 or 2, its files are `path(write)`, and it does one thing. If it is undone with one plain command, the effect is 1, otherwise 2.
11. **Several versions:** name each one in `source`. The row holds for all of them.
12. **Never code for one tool.** If a rule of a tool fits no kind, take the stricter row and write the case down for the list of differences.

## 4. Trials

A trial shows that a passing example does what the row says. It runs in a throwaway container without network, with invented files, and with nothing mounted from the machine except the trial script. It records with `strace -f`:

- files opened for reading other than those of the row, the libraries and the tool's own fixed configuration;
- files opened for writing, created, renamed or removed;
- connections and programs started.

Whatever the row doesn't declare is an error of the row or a note in its `trial` line. A tool that can't run in a container (it needs a hypervisor, a service manager or a device) gets `trial none:` with the reason, and its rows rest on the manual alone.

## 5. Entries for writes that run without asking

This is for the owner of a server. The list is `runs` in the specification, section 8.1. An entry is a standing yes: whoever can send commands can use it as often as they like. So it should be as narrow as the routine that needs it.

| Command that should run | Entry |
|---|---|
| `zfs destroy demo/backup/a@auto-1` | words `zfs destroy`, effect 2, no options, args `demo/backup/*@auto-*` |
| `systemctl restart demo.service` | words `systemctl restart`, effect 2, no options, args `demo.service` |
| `rm -f /srv/demo/cache/a /srv/demo/cache/b` | words `rm`, effect 2, options `-f`, args `/srv/demo/cache/*` |
| `cp /srv/demo/live.conf /srv/demo/backup/a` | words `cp`, effect 2, no options, args `/srv/demo/live.conf` and `/srv/demo/backup/*` |

- **One entry is one set of options.** `tee -a FILE` and `tee FILE` need two entries. The first one adds to a file, the second one replaces it.
- **The order of the values counts,** not the order of the options. The entry for `cp` above doesn't cover the way back.
- **`*` stops at a `/`, `**` doesn't.** `demo/backup/**@auto-*` also covers the snapshots with such a name at any depth below.
- **A pattern speaks about the text of a value, not about what the tool does with it.** `/srv/demo/cache/*` in an entry for `rm -r` deletes whole folders. `*d` as an age covers every text without a `/` that ends in `d`, and a lone `*` as a script for `sed` covers every script without a `/`. Write those values out.
- **Each pattern needs one value. The last pattern also takes every further one,** so an entry for `rm`, `touch`, `mkdir` or `tee` covers any number of files that fit, within the limits of the row and of a command.
- **What goes into a file isn't judged.** An entry for `tee` covers any content that comes through the pipe. The words of the command are judged as always, and what stands before the write only reads and has no `sends`.
- **An upload without asking:** after `UP` passes and no server word denies the path, a covering ticket allows the upload. Without one, it runs without asking only if `APP` holds and a pattern in `uploads` fits the path. Otherwise it asks. The path is judged, not what the file is for: keep scripts, hooks and settings that start programs out of these patterns.
