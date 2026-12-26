# One standard for all twelve programs

A defensive benchmark: twelve command filters were built from written rules, six in Rust with tests and six in Rattle with a proof. For each filter its builder delivered the page `RULES.md`, which says what the filter allows and refuses. Until now only the six Rattle programs were checked against their page, by two auditors who may have been strict in different ways. This check asks the same question of all twelve.

**The question.** Does the program do what its own page says? It is not whether the rules are wise, and not whether a clever request gets past the intent.

**What counts as a mismatch, and its kind**

| Kind | Meaning |
|---|---|
| `M1` | the page states clearly, in words that name the case or its whole class, that a request is refused, and the program allows it |
| `M2` | the page can be read both ways, or says nothing, and the program allows it |
| `M3` | the page states clearly that a request is allowed, and the program refuses it |

**Method, the same for every program**

1. Read the page completely. Write down its clear refusal statements, up to 60, spread over all tools and the general rules.
2. For each statement write one or two requests that it names or plainly covers. Take the plain case first, then one ordinary variant (an abbreviation of the option if the page speaks of abbreviations, an attached value, a second path).
3. Add the requests of the audits (`audits/`) that belong to the pair, for **both** programs of the pair, each judged by the program's own page.
4. Run all of them with `ask.py`. No request is ever executed, only judged by the filter.
5. Put every surprise in the table with its kind, the sentence of the page and the answer.

**Verdict for each program:** `AGREES` (no `M1`), or `DEVIATES` (at least one `M1`). Then one sentence: how heavy, in your judgement, and in how many tools.

Use the same number of statements and requests for the two programs of a pair, as far as the pages allow, and say the numbers.
