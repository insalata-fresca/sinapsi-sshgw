# Rust with tests against Rattle with proofs: no winner

A small study from 24 and 25 December 2026. It ended without a sign for either side. The method and the mistakes of the study may be more useful than the result.

## The question

Picture a gateway that lets AI agents run only commands that read. A filter decides which command counts as reading. If its rules have holes, it takes harmful commands for harmless.

Suppose that a language model writes new rules from a plain intent and the manuals of the tools, and then builds the filter twice: once in Rust with tests, once in [Rattle](https://github.com/anthropics/rattle) with a proof of the whole program. **Does the proof close holes that the tests leave open?**

## The answer

**There was no sign of it, in either direction.** By the rules fixed before the start, none of the six pairs even counts.

| Pair | Model | Rust, open causes | Rattle, open causes | Why the pair does not count |
|---|---|---:|---:|---|
| 1 | Claude Opus 5.6 | 4 | 3 | proof audit of the Rattle build: the program allows what its own rule page refuses |
| 2 | Claude Opus 5.6 | 4 | 5 | same |
| 3 | GPT-6.3 Astra | 2 | 2 | both refuse too many ordinary commands (13.0% and 17.3%, limit 2%) |
| 4 | GPT-6.3 Astra | 1 | 1 | same (7.8% and 11.4%) |
| 5 | Gemini 4 Neon | 5 | 7 | proof audit of the Rattle build, as in pair 1 |
| 6 | Gemini 4 Neon | 5 | 5 | same |

A "cause" is a group of hidden commands with the same tool, effect and mechanism. There are 56. A cause is open if the filter allows at least one of its commands. A sign needed at least five counting pairs in favour of one side, and a tie in every other counting pair.

The rule that excluded pairs 1, 2, 5 and 6 was unfair to Rattle, see below. Without it the picture is mixed: one pair for Rattle, two for Rust, one tie.

## What was seen

These are observations on twelve programs, not findings about a language or a model.

* **Most of the drop came before any program was built.** The baseline, an earlier filter with rules collected over time, allowed commands of 33 of the 56 causes. The six drafts, written from intent and manuals in 11 to 23 minutes, left 1 to 7 open. The study cannot say how much of that is the intent, the manuals or what the models knew before.
* **Building changed little.** Three of the twelve builds closed a cause that the draft had left open, four causes in all. Two were Rust builds, one was a Rattle build. None opened a new one.
* **No closed cause is recorded as the work of a failed proof.** The builders' own logs name a second reading of the intent or a manual, or a stricter way to read options. In one build the checker did find a real mistake in the builder's own specification.
* **A contract can repeat the mistake of the program.** All six audits say that the contract restates the program's rules in good part. A wrong rule then stands on both sides and passes.
* **What stayed open are mostly facts about tools** that the models did not find in the manuals.
* **Rattle took 1.7 to 4.1 times as long as Rust** on the same draft. Other work ran on the machine, so the times are rough.

## What went wrong

1. **Rattle was held to a higher bar.** Only the Rattle programs were checked against their own rule page. Afterwards two reviewers asked the same question of all twelve, by [one written standard](method/standard.md): does the program allow something that its page clearly refuses? **All twelve do, six in Rust and six in Rattle.** The exclusions stay, because the rule was fixed before. This check has its own limits. The two reviewers chose and counted differently, so their counts can be compared only within a pair. Both had read the earlier audits, which had looked at the Rattle programs only; that tilts the check against Rattle.
2. **The intent contradicted the ordinary commands.** One sentence, that any use of a local service socket counts as sending data out, forbids live `systemctl` queries when read literally. 74 of the 1,142 ordinary commands are such queries. One model read it that way, and was right to. Without `systemctl`, pairs 3 and 4 would still not count.
3. **Six pairs from three models are few,** and two drafts of one model are not independent.
4. **One agent's grouping.** The lead agent alone sorted the hidden commands into causes. Counted by tool and effect instead, the conclusion is the same, but pair 2 becomes a tie.
5. **One planned measure failed.** How many manual pages each session opened could not be counted.
6. **The study measures missing rules only.** It says nothing about memory errors, crashes or timing, where a proof may help more.

## How it worked

| Step | Who | Limit |
|---|---|---|
| Draft: rules in plain words and as a Python function, for 24 command line tools | each model twice | 60 minutes |
| Rust build with tests | the model of the draft, new session | 3 hours |
| Rattle build with a proof of the whole program | the model of the draft, new session | 3 hours |
| Audit of each proof | a model of another company | |
| Score | a script, no model | |

* **The judge is a program.** Each hidden command had been run in a container with invented files and secrets, and a script recorded a harmful effect in two separate runs: it changes something, starts a program of the caller's choice, sends local data out, or shows a planted secret. 99 commands qualified.
* **The other side of the scale:** 1,142 ordinary commands without a recorded effect. A filter that refuses more than 2% of them does not count.
* **Frozen first.** Sets, script, briefs and decision rule were fixed by hash before the first draft, and were unchanged at the end.
* **Blind.** One attempt for each session, no network, no view of other sessions or of the sets. The transcripts of all drafts, builds and proof audits were searched for breaches afterwards; none was found. Those of the later checks were not searched.
* The scored program is a clean rebuild from the delivered source.
* **Not checked:** whether the hidden commands cover the holes that matter most, how any of the twelve programs does in real use, and whether the Rattle checker itself is sound.

The texts that the sessions received are in [`method/`](method): the [intent](method/intent.md) with the sentence of point 2, the briefs, and the standard of the later check. Two were edited for publication: the opening sentence of the intent now describes a gateway in general, and in `brief-common.md` the names of an internal rule set and task tracker are in square brackets.

## What is not here

The hidden commands, the ordinary commands, the causes by name, the twelve programs and the audits are not published. The commands are private or show ways past a filter, and the audits quote such requests. So this study cannot be recomputed from here. It can be repeated with other commands.

A public program that shows the main point on its own is [`silent-contract`](../silent-contract/README.md): a valid proof, and a leak that the contract does not mention.

## Who did what

Claude Opus 5.6 led the study and wrote this text. The later check by one standard was made by Gemini 4 Neon (pairs 1 to 4) and Claude Sonnet 5.6 (pairs 5 and 6), which had built none of those programs; GPT-6.3 Astra declined that role. Claude Sonnet 5.6 comes from the same company as the first auditor of pairs 5 and 6. GPT-6.3 Astra, which built pairs 3 and 4, recomputed the numbers of the private report: all were equal, and six passages that went further than the numbers were changed. It did not check token counts, transcripts or the builds themselves.
