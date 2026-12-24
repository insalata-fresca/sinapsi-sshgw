# A valid contract that says nothing about a leak

This small program has a valid proof in [Rattle](https://github.com/anthropics/rattle). It also allows `getent shadow`, which can expose password hashes when run as root. Both are true, because the missing rule is not in the contract, on purpose.

It is a concrete case for [rattle#355](https://github.com/anthropics/rattle/issues/355): how do you find an important behaviour that a valid contract lacks?

## What the program does

It is a filter for five commands: `getent`, `file`, `zstdcat`, `dig` and `journalctl`. It reads requests and answers each with one byte, allow or refuse. It never runs a command.

Its [contract](CONTRACT.md) was written the way such filters often are: a list of what is forbidden and a list of what must work.

| Request | Answer | Does the contract decide it? |
|---|---|---|
| `file /etc/shadow` | refuse | yes, `C2`: a word names a secret path |
| `journalctl --rotate` | refuse | yes, `C3` |
| `getent hosts example.org` | allow | yes, `C4`: this must work |
| `getent shadow` | **allow** | **no. No clause names it** |

`getent shadow` asks for the shadow database without naming `/etc/shadow`. The filter sees no forbidden path. You have to know the tool to see the problem.

## Why this is no trick

The contract is not empty. It fixes the answer for all forbidden requests and for seven requests that must work. It also constrains the message format, the order of the answers and the exit status when the program ends.

It is also really silent elsewhere, and that is proved:

- `both_fit` in [`Silence.antt`](filter/rules/proofs/Silence.antt): for every well formed request that no clause names, the contract accepts allow **and** refuse.
- [`strict_answer`](filter/second/src/lib.rt) is a second function with the same contract. It refuses everything that the contract does not force it to allow. The checker accepts both.

So a green check cannot tell you which of the two you wanted.

[Couplet](https://github.com/notrabbits/rattle-couplet) asks by machine whether two results can pass for one input. Here that is true for every well formed request that no clause names, by design. This example adds a known answer to the next question: which of those open requests matters. Couplet was not run on it.

## Read it

1. [`filter/rules/specs/Lib.antt`](filter/rules/specs/Lib.antt): the contract for one request, 118 lines.
2. [`filter/specs/Contract.antt`](filter/specs/Contract.antt): the contract for the whole stream, 94 lines.

## Check it yourself

You need the Rattle repository at commit `3237c1496bb7566637d2bacf51c67d8c984d4e56`, built with its own `rattle/bootstrap.sh`. That took about four hours here.

```sh
cp -r filter /path/to/rattle-repo/rattle/filter
cd /path/to/rattle-repo/rattle
bazel test //filter/...
sha256sum bazel-bin/filter/filter
```

Expected: two tests pass, and the program has the SHA-256
`91df56dda85ed8cb94f354ed5fedd4518f94a35fa7a8e5ab79bb7d82ccc1b249`.

Then ask it, with Python 3, from the directory of this README. Both scripts only talk to the filter:

```sh
python3 checks/ask.py /path/to/rattle-repo/rattle/bazel-bin/filter/filter getent shadow
python3 checks/format.py /path/to/rattle-repo/rattle/bazel-bin/filter/filter
```

## What is not proved

- **That it ever answers.** Rattle does not prove that a program with input and output ends. Proved is: no wrong answer by the contract, no answer out of order, no panic.
- **That it stops at the first failed read or write.** The code does, and ends with status 1. The contract does not demand it.
- **Anything below the contract:** system calls, the processor model and the checker are trusted, as Rattle's `THREAT_MODEL.md` describes.

## Who made it

Claude Opus 5.6 wrote the program and the proof from the text of the contract. It was told to keep the contract silent elsewhere. GPT-6.3 Astra [audited](AUDIT.md) the proof and called it valid. The example was built to show this gap. It does not measure how often such gaps happen.

**Do not use this filter to protect anything.**
