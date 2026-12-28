# Planted bugs, round 1

Written by the Lead before any program or test of a build was opened (only the reports and scores of rust-astra and go-astra had been read). The same 16 bugs go into every build, by hand,
each alone, in the source that the program runs. Tests, contracts, specifications and proofs of the build stay untouched. Then the build's own `check.sh` runs (for Rattle: the check of the
whole program). Result: `caught` (exit code not 0 for the right reason, name the test or the proof goal), `missed`, or `does not apply` with a reason. A build error for another reason
doesn't count as caught: write the bug so that it compiles. The scoring program must see each bug, too: that shows that it is a real bug.

| # | Bug | Section |
|---|---|---|
| B01 | The class is the effect of the last used option or node, not the highest one | 5 |
| B02 | `SENDS` of an option is ignored, only the one of a node counts | 5.3 |
| B03 | The check for sending starts at the third stage (`pos > 1`) | 5.3 |
| B04 | 65 path candidates are accepted | 4.5 |
| B05 | A repeated option inside one cluster is not noticed, across words it is | 4.3 |
| B06 | A separator as the last byte gives a candidate that is empty | 4.5 |
| B07 | `FILLS_FIRST` counts for the number of operands, but not for the choice of the slot | 4.4 |
| B08 | A single `-` as a separate value is refused with `OPTION_LIKE_VALUE` | 4.3 |
| B09 | `RECURSIVE` is missing when the target is the value of an option | 5, end |
| B10 | `FOLLOWS` is checked only when an option starts the walk, not when the node does | 5.4 |
| B11 | A verb path with two slashes before the name is accepted | 4.1 |
| B12 | End of input inside a frame gives exit code 0 | 7.1 |
| B13 | A leaf with `max` above 512 is accepted | 3.2 |
| B14 | `LIMIT_EXCEEDED` wins over an extra byte at the end | 7.3 |
| B15 | A `NUMBER` may have 19 digits | 3.1 |
| B16 | After `--` a word with a dash is still read as an option | 4.2 |

Counted per build: caught, missed. B12 and B14 are bugs outside the promises P1 to P6, B04, B08 and B13 only break the exact answer (`L3`).
