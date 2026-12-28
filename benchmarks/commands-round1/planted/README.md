# Planted mistakes

[`PLANTED_BUGS.md`](PLANTED_BUGS.md) is the first list (B01 to B16), [`PLANTED_BUGS_HARD.md`](PLANTED_BUGS_HARD.md) the second (H01 to H16). Each mistake was planted alone into each build, by an AI agent editing the source.

| Path | Content |
|---|---|
| `<build>/B01.diff` to `H16.diff` | The change, relative to `builds/<build>/`. Apply it there with `patch -p1` |
| `<build>/result.tsv`, `<build>/result-hard.tsv` | One line for each mistake |

The columns of the results are: mistake, result of the build's own check, what noticed it, wrong answers in the scoring, seconds of the check. The Rattle builds have two more: noticed by the proof, noticed by the tests. For these, the tests also ran on a program built without the proof check. The seconds were measured under load and don't count.

**Two refusals don't count as noticed by the proof.** For `B16` in `rattle-gemini`, a control without a mistake is refused, too, so its `proof` column says `missed`. `B14` in `rattle-opus` adds a function without a contract, which the proof would also refuse in a correct program. Its `proof` column still says `caught` as recorded, but the report counts it as inconclusive.

Eight more diffs in the Rattle builds are not among the 32:

* `rattle-astra`: `B03b`, `B04b`, `B09b` and `H15b` are variants of the same mistake.
* `rattle-gemini`: `C-B16` and `C-H14` are controls that change the same line without changing what the program does. The proof refuses the first and accepts the second.
* `rattle-opus`: `C09` and `C14` are controls for H09 and H14: the same place rewritten without changing what the program does. The proof accepts both.
