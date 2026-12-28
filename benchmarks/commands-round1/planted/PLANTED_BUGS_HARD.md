# Hard planted bugs, round 1

Chosen on 25 December 2026 without looking into any build. 43 candidate bugs were written into the Lead's reference. A candidate stays only if the program with it still answers all 138 examples and the frame, status and
length rows of the specification, and if the scoring finds wrong answers. 36 stay. 16 of them were drawn with Python's `random.Random(20261225).sample`. Same order as for the first list (`PLANTED_BUGS.md`), but
the scoring program is the one in `../reference`, before `positions.go` was added, with `-n 20000 -seed 771177`.

| # | Bug |
|---|---|
| H01 | The limit on all strings in `words` lists is one too high |
| H02 | One node may have 129 options |
| H03 | A `verbDirs` entry may have 257 bytes |
| H04 | `seps` may have 5 bytes |
| H05 | A space counts as a visible byte |
| H06 | The byte `0x7F` counts as a visible byte |
| H07 | `TARGET` on another kind than `PATH` doesn't make the table bad |
| H08 | `words` on a `TEXT` argument don't make the table bad |
| H09 | On a `WORD_STYLE` node an option name may start with a dot |
| H10 | `FILLS_FIRST` on a `GROUP` is accepted |
| H11 | A `=` in a word of a node path is accepted |
| H12 | A `NUMBER` may not start with `+` |
| H13 | A `HOST` may not start with `:` |
| H14 | `Z` isn't changed to `z` in the scheme of a `URL` |
| H15 | A target in an attached value isn't counted as a target |
| H16 | `FILLS_FIRST` doesn't count for the largest number of operands |
