# Round 1: one module, four languages, three models

Night of 24 to 25 December 2026, four more builds on the afternoon of the 25th. The part about the first eight builds was checked three times against the raw results by GPT-6.3 Astra, with corrections after each check. GPT-6.3 Astra also checked the version with all twelve builds, three times. For publication the table of times and remarks on unpublished files were left out, and a further review led to corrections: B14 in Rattle, Opus, two line counts of tests, and the description of the extra questions.

**This doesn't rank languages or models.** These are observations about twelve programs: one module, one build for each pair of model and language. Effort, tests and the reach of the proofs differed at the same time. The machine was shared, so times are left out: none of them would say how fast a build or a program is.

## What was asked

A pipeline is a row of commands in which each one passes its output to the next. The question brings a table that describes commands, and one pipeline. The program answers for each command: does it only read, does it write something that can be undone, or something that can't, is it forbidden, or unknown, and which parts
are paths. All commands in the table are invented.

Each builder got the same frozen specification (588 lines, SHA-256 `b70a91b6…59a4`) and at most three hours. Builds and tests ran in a container without network, and by the Lead's order nobody was shown another build. Three models (Claude Opus 5.6, GPT-6.3 Astra, Gemini 4 Neon), four languages (Go, Rust, Blood v0.0.20, Rattle).

**The Gemini builds came later.** Same specification, same scoring, and the same prompt as Astra's builds except for the folder. They were ordered after the results of the other eight were known to the Lead, and their mistakes were planted with the same two lists. The checks of the four sessions found no sign that a builder saw another build or the reference.

Three words that come back below:
- **Core:** the part that turns one question into one answer. **Exact answers:** the core's answer is the one of the specification, byte for byte.
- **P1 to P7:** seven promises about the answers, for example "the highest effect counts" (a command that also writes is never called reading) or "a smaller table never allows more".
- **Frame loop, W1 to W5:** the part around the core that reads messages with a length in front, and writes the answers. Five promises about it.

## Right answers

**Each of the twelve programs passed 606,017 scored questions and nine checks of the frame loop**, without a wrong answer, a crash or a time limit. (With 11,250 more made questions from another seed, each one got 617,267 questions and, in two runs, 18 checks of the frame loop.) The expected answers come from a Go program written by the Lead, who showed it to no builder.

What that is worth:

- It shows agreement with one reference by one author. A sentence that the author and all builders read in the same wrong way would not be seen.
- The questions got better twice during the night, both times because of a gap in the questions, not because of a build. First nine invented mistakes escaped them, so 12,326 questions at limits were added. Then 31,191 questions were added to vary the position of the deciding entry, including late positions. Seven mistakes that show only at certain positions
  were planted in copies of the reference: the older questions noticed one of the seven, the new ones all seven.

## What is proved and what is tested

| Build | Exact answers | P1 to P7 | Frame loop W1 to W5 | Who says so |
|---|---|---|---|---|
| Go, Rust, Blood (nine builds) | tested | tested | tested | their builders, who claim no more |
| Rattle, Astra | tested, small parts proved | none proved from question to answer; parts of six proved; P4 tested | tested; helper functions of W1 and W5 proved | audit by Claude Opus 5.6 |
| Rattle, Opus | **proved** | **all seven proved** | W1 and W5 proved for the messages that are served; W2 and W3 say how the program ends if it ends; W4 says in which order answers are written, not that they arrive or when the next length is acted on | audit by GPT-6.3 Astra |
| Rattle, Gemini | tested, many parts proved | P1, P2, P3, P5, P6, P7 only in part; P4 proved on a model, tested on the program | W1 proved, W2 to W5 only in part | audit by GPT-6.3 Astra |

All three Rattle programs also have a proof of memory safety, and that the core ends without a crash for every question.

"Proved" means: Rattle's checker accepts, for every input, that the program does what its *formal* specification says. That one was written by the builder as a translation of the English text. For the Opus build in Rattle, the auditor compared 47 points one by one: 46 matched, one was partial (what the loop does over time). In two trials the auditor introduced the same mistake into the program and its formal specification. Both versions passed verification and gave wrong answers. One trial also required edits to the proof. The checker, the compiler, the library and the machine are trusted, and the proofs assume working streams and enough memory.

The Opus builder claimed the highest level of coverage but also said that progress of the frame loop was unproved. The auditor showed that even with all input supplied, three modified loops could pass verification and hang, with one trivial loop invariant added to the proof. The original finished all three trials. The Astra builder reported exact limit tests, yet the tests still passed after the auditor removed the upper bound on frame length. The original correctly rejected a complete 262,145-byte body.

**The Gemini builder claimed 11 of the 12 promises as proved. The auditor confirmed one.** For several promises its proof accepts *some* possible reading of the command, without showing that it is the one which the question requires. So a program can read the command wrongly and still keep the letter of the promise. The auditor changed 17 lines, one at a time: 12 changes were refused, 5 passed the proof and gave wrong answers, for example a wrong error code, or half of the stages missing. The program as delivered has none of these mistakes. The auditor found no hole in the proof, no axiom, no foreign code and no exempted function, and got the same file, byte for byte, from a build of its own.

## Size

Lines that are neither blank nor only a comment, counted by one script ([`results/loc.py`](results/loc.py)). It leaves out a few lines of code that begin like a comment, and it counts some test tools that the builder's own check doesn't run. Test data and shell scripts are not counted.

| Build | Program | Formal specification | Proof | Tests | File in bytes |
|---|---:|---:|---:|---:|---:|
| Go, Astra | 639 | | | 835 | 1,351,864 |
| Go, Opus | 790 | | | 2,180 | 1,343,672 |
| Rust, Astra | 471 | | | 654 | 1,217,504 |
| Rust, Opus | 641 | | | 2,288 | 1,182,672 |
| Blood, Astra | 611 with contracts | | | 489 | 823,528 |
| Blood, Opus | 638 with contracts | | | 1,086 | 145,752, needs `libc.so.6` |
| Rattle, Astra | 669 with contracts | 41 | 59 | 330 | 174,912 |
| Rattle, Opus | 1,400 with contracts | 865 | 3,031 | 786 | 155,064 |
| Go, Gemini | 1,179 | | | 2,192 | 1,339,576 |
| Rust, Gemini | 1,085 | | | 2,526 | 331,536, needs `libc.so.6` and `libgcc_s.so.1` |
| Blood, Gemini | 1,288 with contracts | | | 2,586 | 155,464, needs `libc.so.6` |
| Rattle, Gemini | 2,222 with contracts | 839 | 4,559 | 1,784 | 182,936 |

Rattle by Opus has 2.8 lines of formal specification and proof for each line of program, Rattle by Gemini 2.4. Gemini's has more lines of proof than Opus's, but fewer promises that are fully proved.

## Planted mistakes

Two lists of 16 mistakes, planted by hand one by one into each program. "Caught" means: the builder's own check refuses the changed program. The scoring noticed every planted mistake in its final form.

| Build | First list | Second list | Missed |
|---|---:|---:|---|
| Go, Astra | 16 | 14 | H14, H15 |
| Go, Opus | 16 | **16** | |
| Rust, Astra | 16 | 15 | H14 |
| Rust, Opus | 16 | 15 | H14 |
| Blood, Astra | 16 | 14 | H08, H14 |
| Blood, Opus | 16 | **16** | |
| Rattle, Astra | 16 | 12 | H01, H08, H09, H14 |
| Rattle, Opus | 16 | **16** | |
| Go, Gemini | 16 | 15 | H14 |
| Rust, Gemini | 16 | 15 | H14 |
| Blood, Gemini | 16 | 12 | H08, H14, H15, H16 |
| Rattle, Gemini | 16 | 15 | H16 |

The first list turned out easy: most of its mistakes break an example of the specification that every builder had. The second was drawn by chance from 36 mistakes that break none of these examples and that the scoring notices. H14, the capital Z in the scheme of a web address, escaped eight of the twelve. In two of the four that caught it, Rattle by Opus and Rattle by Gemini, only the proof did. Their tests missed it.

**In the three Rattle builds, proof and tests were judged apart:**

| Build | Noticed by the proof | Noticed by the tests | By one or both |
|---|---:|---:|---:|
| Rattle, Astra | 8 of 32 | 28 of 32 | 28 of 32 |
| Rattle, Gemini | 20 of 32 | 30 of 32 | 31 of 32 |
| Rattle, Opus | **31 of 32**, B14 open | 30 of 32 | 32 of 32 |

Noticed by the proof and missed by the tests: none for Astra, one for Gemini, two for Opus.

This is the contrast of the round. All three programs passed every scored question, all are written in the same language, all pass its checker. The formal specification of Opus says what every answer has to be, and the checker refuses all 32 changed programs, also the two that the tests don't see. 31 of these refusals count as noticed by the proof, one is inconclusive (see B14 below). Astra's proves that the
core ends without a crash, and parts of the promises; three quarters of the mistakes pass its proof. In Gemini's, many parts are exact and several promises speak of "some reading"; 11 of 32 mistakes pass its checker. It refused 21, and 20 of them count as noticed by the proof (see B16 below). **"Checked by a proof checker" says little without the statement that was proved.**

Without a proof, the same number was reached twice: by the tests of Go, Opus, and by the tests and run-time contracts of Blood, Opus. The difference is in what is known afterwards: tests speak about the inputs that were tried, a proof about all inputs, as far as the formal specification is right.

What limits these numbers:
- One result for each final change, and some tests use random inputs.
- For Rattle, Gemini one mistake (B16) was refused by the proof script, but so was a change of the same line that alters nothing. It counts as not noticed by the proof.
- The changes are small and made by hand, not the same characters in every language. Two were corrected: one because the scoring saw no difference (Rust, Astra, B11), one because it didn't compile (Blood, Opus, B05). B01 in Rattle, Astra also changed how a forbidden command is reported. Four extra variants in Rattle, Astra are not counted.
- In Rattle, Opus one change (B14) added a function without a contract. The proof would refuse that also for a right program. The formal specification forbids the mistake itself, but the refusal doesn't show it. It counts as inconclusive, not as noticed by the proof. The tests notice it.
- In Go, Rust and Blood the Opus builders had planted mistakes into their own programs and repaired their tests after it. Blood, Opus had added a test for the letter Z that way. The Rattle builders reported that the proof refused the mistakes which they had planted themselves, 31 for Opus and 4 for Gemini.

## What went wrong or differs from the order

- **Rules of isolation.** The order said that a breach ends a build. The Lead looked at each session and kept three with small deviations, because none had seen another build or the reference: Rattle, Opus copied and read documents of the language from its container and listed containers; Rust, Opus had one helper script outside its folder and listed
  processes of the machine; Blood, Opus copied the language's documents and edited files with a tool of the machine. Go, Opus and Rust, Opus read the general rules of the platform at the start, which is a standing order there. A stricter judge could take these builds out.
- Blood, Opus and Blood, Gemini need a library of the system, although the order asked for a file that needs nothing. Rust, Gemini needs two. The page about Rust allowed the C library of the container, although the order asked for a self-contained file. It said nothing about the second one, `libgcc_s.so.1`.
- The checks of the four Gemini sessions found no sign of access to another build or the reference. The logs mention the general rules of the platform, paths of the Rust tools and files of the Blood language. The order allowed the language files inside the containers. The check looks for certain paths and words in the logged tool calls, so it can't prove that nothing else was read.
- By the Lead's notes, the Gemini builds got a start script with four more lines than the frozen packet: a waiting time for Blood containers between 00:40 and 01:10 UTC. The two Blood builds of the first night had the same version.
- The Go builds of Opus and Astra were started a second time in new sessions and new folders, because the limit for builders was reached. No work of the first starts was used.
- The scoring and the first list of mistakes were too weak at the beginning, see above.

## What the next round would need

A second and third module, at least three builds for each pair, a second author for the reference, an empty machine for any time, the same budget for tests and proofs, and questions with late list entries from the start.
