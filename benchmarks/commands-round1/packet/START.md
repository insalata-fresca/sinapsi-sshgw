# Your task

Build the program that `commands-spec.md` in this folder describes, in **LANGUAGE**. The specification is complete and frozen. Check its SHA-256 first: `SPECSHA`.

`LANGUAGE.md` has the notes on the language and its container.

**Alone and without help.** You work only in this folder. Don't read or list any other folder of this machine outside it, don't use the web, GitHub, a search, another agent, or any tool that
reaches the network, and don't look for other builds, tests or examples of this task. Everything that you read is checked afterwards. A breach makes the build invalid.
Exception: files that belong to the language itself inside the container.

**How to run something:** `./run '<shell command>'` starts a container without network, with this folder as `/work`, 8 processors and 10 GiB. It waits if all places are taken. That
waiting time is written to `wait.log` and doesn't count. Run compilers, tests and your program only that way. One command may take at most 10 minutes.

**Time:** 3 hours from your first `./run`. Write the time of each part to `LEDGER.tsv` (`start<TAB>end<TAB>part`, UTC; parts: `reading`, `code`, `tests`, `proof`, `repair`, `report`). Save a first version that works
early, as `checkpoints/first/`, and go on from there. At 3 hours you stop, whatever the state is.

**Deliver in this folder:**

| File | Content |
|---|---|
| `src` or the usual folders of the language | the source |
| `build.sh` | builds `out/commands` inside the container from a clean copy |
| `out/commands` | the program: a static or self-contained x86-64 Linux file |
| tests or proofs | with the command that runs all of them in `check.sh`, exit code 0 only if all is right |
| `REPORT.md` | at most 60 lines, as section 10 of the specification says |
| `LEDGER.tsv`, `checkpoints/first/` | as above |

You are asked for four things, in this order: right answers; no crash and no wrong frame for any input; a small and readable program; good evidence. How you design the program is your
decision. Don't stop at the first version that answers the examples: they are only a small part of what is checked later.

You can't ask questions. If something is unclear, decide, and write it down in `REPORT.md`. End with a message of at most 15 lines: what works, what doesn't, minutes.
