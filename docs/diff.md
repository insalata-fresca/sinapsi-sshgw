# Offline policy diff

`sinapsi-sshgw diff` compares decisions from the built-in Go core using two rule, server, and site snapshots. It reads local files and makes no network connections. The report covers the core's answer before any approval, upload admission, or remote file checks. It covers only the corpus.

Run the invented demo from the repository root.

```sh
cd testdata/diff-demo
sinapsi-sshgw diff \
  --old-rules old-rules --new-rules new-rules \
  --old-servers old-servers.json --new-servers new-servers.json \
  --old-site old-site.json --new-site new-site.json \
  --corpus questions.jsonl
```

The rule directories contain regular `.txt` files read in filename order. Each corpus line is a JSON object with a `host`, an `op`, a `command` for `decide` or a `path` for `file` or `upload`, and a `directory` that defaults to the empty string. Only `decide` supports a working directory. A host matches a registry name first, then a unique literal registry hostname or address. An ambiguous hostname requires the registry name. A positive integer `count` defaults to 1. Identical question forms add their counts. Unknown or duplicate fields stop the run.

The matrix counts comparable questions. The report lists missing hosts and questions without a unique recorded decision outside the matrix. Decision changes are ordered from wider to narrower. Code or class changes that keep the same decision have their own counts. Added, removed, or changed rule rows that no question reached appear as “changed, not exercised.” `--format json` provides weighted and distinct counts for every matrix cell and change group.

Use `--old-decisions FILE` in place of `--old-rules` to compare a recorded baseline against the new Go result. Keep supplying the old server and site files. Each baseline JSONL line contains the question fields, a `decision` of `refuse`, `approval`, or `allow`, an uppercase `code` identifier, and an `engine` object with the 40-digit hex `commit` and 64-digit hex `config_sha256`. A baseline may also include the effect `class` (`read`, `write-reversible`, `write-irreversible`, `forbidden`, `unknown`, or `secret`). The join uses SHA-256 of the normalized question JSON, with keys in the order `host`, `op`, `command` or `path` when nonempty, and `directory`, using Go's compact JSON encoding. It excludes the weight. Zero or multiple recorded answers for that hash make the question irreproducible. This mode includes engine differences and has no old table for row comparison.

Use `--details FILE` to write each distinct question, hash, weight, and available outcomes to a new JSONL file with mode `0600`. Raw commands and paths go in that file. Keep it private.

Exit status 1 indicates invalid inputs or an internal error. Exit status 3 indicates an observed widening under `--fail-on widening`, or a decision, code, or class change under `--fail-on any`. Exit status 0 is the default for a successful report. Check the coverage gaps separately when gating a deployment.
