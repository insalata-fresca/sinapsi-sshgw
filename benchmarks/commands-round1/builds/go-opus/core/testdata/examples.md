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

