# Results

| Path | Content |
|---|---|
| `SHA256SUMS` | Checksums of the twelve programs that were scored. The programs are not included |
| `scores/<build>.json` | 562,500 questions and nine checks of the frame loop |
| `scores/<build>-edges.json` | The 12,326 questions at limits, with 11,250 more made questions from another seed (60221407, the main run used 902104217733) and the nine checks again |
| `scores-positions/<build>.json` | The 31,191 questions on positions |
| `position-mutants.txt` | Seven mistakes that show only at certain positions, planted in the reference: wrong answers before and after the questions on positions were added |
| `loc.py` | Counts the lines of the size table in the report, columns "Program" and "Tests" |

`Milliseconds` in the scores was measured on a shared machine under load and doesn't count.
