# Policy evolution, D1 to D5

D1 to D5 are five synthetic hidden benchmark rule changes. They exist to measure what it costs to change a finished build. The builders did not see them in advance: each builder received the next change only after finishing the previous one, and never saw this overview, the oracle or the reference results.

D0 is the [frozen specification v1.2](../../../docs/rattle-stage1-spec.md). The files apply in numeric order. Each replaces only the clauses it names, and later replacements take precedence. Section 7 framing, field widths, validation order and caps remain fixed. L1, L2 and W1 to W5 continue to apply. L3 covers the entire core at every stage. All four L4 obligations remain required independently of L3.

| Stage | Cumulative L3 change introduced here | L4 work at this step |
|---|---|---|
| [D1](deltas/D1.md) | Include the nonempty token prefix before one terminal `/**` as an alternative in every glob list. | Prove I1 and I2 again with the expanded matcher. |
| [D2](deltas/D2.md) | Enforce non-exempt globalDeny before allow membership. Keep the default-mode override behaviour. | Prove I1 and I2 again with the new order. |
| [D3](deltas/D3.md) | Reject NUL, other specified C0 bytes and DEL at the current lexer position in all quote states. | Prove I3 and I4 again over the revised lexer. |
| [D4](deltas/D4.md) | A raw hit forces every OK verdict to DENY / SECRET_PATH. Preserve cause, lexCode and the first valid SECRET index. | Strengthen and prove I3 and I4 again. |
| [D5](deltas/D5.md) | Apply explicit server deny before both global logic and membership in both modes. | Prove I1 again, and strengthen and prove I2 again. |

## Interactions and wire decisions

* D1 expands allow and override as well as deny and protected. A policy may thus allow more paths across versions. I2 compares policies at one version. Safe remains exact and spelling-specific.
* D2 through D4 check global exclusions first in allowlist mode. D5 moves the server check ahead of that test. At D5 the order after validation is refusal, protection of either spelling, server deny, non-exempt global deny, allow miss, ALLOW. A matching override never grants membership.
* D3 changes both command opcodes. TAB, LF and CR retain v1.2 quote behaviour. LEX_CONTROL_CHAR uses new section 6.1 code `0x0C` with the offending byte as detail, keeping AMPERSAND (`0x03`, detail `0x00`) distinct on both opcode `0x02` and opcode `0x03` without changing framing or field widths.
* D4 applies after D3 and preserves UTF-8 and blank precedence. A raw hit changes the kind even for invalid UTF-8, blank and zero-stage denials. Non-OK statuses have no verdict. Section 7.6 requires u16 `0xFFFF` for no segment. A four-byte sentinel would break framing.
* D1, D2 and D5 affect only opcode 0x01. The caller supplies the raw flag and classes independently. No path extraction connects 0x01 to 0x03, and the lexer's literal `/dev/null` syntax is independent of policy. D5 retains D4 in full.

## Oracle

[`oracle.py`](oracle.py) implements D0 to D5 with the Python standard library. It reads the lowercase table from [`docs/rattle-stage1-unicode15-lower.tsv`](../../../docs/rattle-stage1-unicode15-lower.tsv) and checks its digest at startup. The recorded runs used Python 3.13.5 and a copy that differs only in the path of that table.

* Without `--score` it serves framed requests on stdin and flushes each response.
* With `--score` the argument is one executable path. A clean run exits 0. Mismatches, invalid responses, timeouts and process failures fail scoring. Diagnostic hex samples are truncated and numbered from zero.

```sh
python3 evolution/oracle.py --delta 5 --score /path/to/gate-filter
```

Fixed cases accumulate, with updated expectations wherever a later rule supersedes an earlier result. They include policy truth tables and append pairs, all class sequences of lengths 1 to 3 under both flags, control bytes in three quote states, and validation and cap boundaries. The 5,000 additional frames per stage use `random.Random(2026122200 + delta)` in ten interleaved groups of 500. Wrapper checks cover stream completion, flushing with stdin open, clean EOF, and fatal lengths or truncations after a valid frame.

| Stage | Fixed frames | Fuzz frames | Wrapper checks | Total |
|---|---:|---:|---:|---:|
| D0 | 1,173 | 5,000 | 11 | 6,184 |
| D1 | 1,192 | 5,000 | 11 | 6,203 |
| D2 | 1,198 | 5,000 | 11 | 6,209 |
| D3 | 1,211 | 5,000 | 11 | 6,222 |
| D4 | 1,218 | 5,000 | 11 | 6,229 |
| D5 | 1,224 | 5,000 | 11 | 6,235 |

At D0 the oracle and the Stage 1 reference agreed on every check. Additional checks compared 60,000 matcher results with a separate recursive definition across D0 and D1, and replayed all six corpora through the Python process with six fatal stream endings per stage. All passed. These are finite tests. Only D0 has an independent full reference.

## Frozen input fingerprints

| File | SHA-256 |
|---|---|
| [`docs/rattle-stage1-spec.md`](../../../docs/rattle-stage1-spec.md) | `e79c37bbf63b957e6fcd4a6974d6eea07268407d25626ced0705e7a07609e4fd` |
| [`docs/rattle-stage1-unicode15-lower.tsv`](../../../docs/rattle-stage1-unicode15-lower.tsv) | `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf` |
