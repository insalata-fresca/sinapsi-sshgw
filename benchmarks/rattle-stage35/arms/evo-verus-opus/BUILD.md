# Build `verus-opus`, step D5

| Item | Value |
|---|---|
| Image | ID `local image, not published`, started by `stage35-run` |
| Expected `out/gate` SHA-256 | `547655937ae205b0a80abf31a77100d3ff387cbfb4fbb7d1616387371ec6bb01` |
| Size | 4539584 bytes |
| Verification | 358 verified, 0 errors, `is-verifying-entire-crate: true` |
| Optional arguments | none: default `--rlimit` and `--num-threads` |

## Verify and build (one command)

From this directory:

```sh
stage35-run -- bash -ec '
rm -rf out
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core \
  --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib \
  >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs \
  --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
'
```

`tools/evidence.sh` runs exactly this, then writes `verify.log`, `verify.json` and `INVENTORY.tsv` and updates the line numbers in `CLAIMS.md` and `SPECMAP.md`.

## Other scripts

| Script | Purpose | Last result |
|---|---|---|
| `tools/test.sh` | compiles and runs `tests/spec_tests.rs` on `out/gate` | 593,247 checks, 0 failed: 1,636 examples, caps and framing; 191,611 LOWER; 400,000 random against a naive oracle |
| `tools/independence.sh` | independence test of L4 in a disposable copy | 172 verified, 0 errors |

`core/lower_table.rs` and `core/examples.rs` are generated (`perl tools/gen_lower.pl < rattle-stage1-unicode15-lower.tsv`, `perl tools/gen_examples.pl`) and are part of the source tree.
Slowest frame found in the tests: about 0.6 s (238 globs of 256 bytes against a 4,096-byte path).

## Readings taken where a rule was open

1. The frame body cannot be empty (section 7.1). The core answers MALFORMED if it is; the shim never passes one.
2. I/O errors in the shim (unreadable stdin, unwritable stdout) end with exit code 2 and no message.
3. The three modelling conventions listed at the end of SPECMAP.md.
4. Section 5.2 step 3 writes "a byte in { * ? [ ] }": the outer braces are set notation, as in section 6.1. `{` and `}` are not wildcards (`example_70` to `example_73`).

## Steps

| Step | Change |
|---|---|
| D1 | MATCH accepts `A(T)`: `U/**` with a nonempty `U` also matches what `U` matches. Definitions `has_subtree_root`, `subtree_root`, `accepts`, `match_key` (core/defs.rs); the matcher also accepts on the row two tokens before the end (`match_keys`, core/glob.rs). No example of an earlier table changed |
| D2 | Allowlist mode refuses a globalDeny match that globalAllowOverride does not exempt, before the allow and deny checks: `eval` (core/model.rs), `eval_x` (core/path.rs), `lists_pass` (core/invariants.rs). `example_35` (section 5.3, `/demo/secrets/token.txt` with allow) is updated from ALLOW to DENY_DENYLIST |
| D3 | The lexer returns `0x0C` LEX_CONTROL_CHAR with the byte as detail, checked first in every iteration: `forbidden`, `lex_step` (core/defs.rs), `is_forbidden`, `lex_x` (core/lexer.rs). `example_51` (section 6.2, `a\x00b`) is updated from LEXED to LEX_CONTROL_CHAR |
| D4 | A raw secret hit turns every OK aggregation into (DENY, UNKNOWN, SECRET_PATH) with the original cause and lexCode and the least SECRET index: `aggregate`, `first_secret` (core/model.rs; the former `aggregate` is now `aggregate_steps`), `aggregate_x`, `first_secret_x` (core/aggregate.rs), I3 and I4 (core/invariants.rs). No example of an earlier table changed |
| D5 | A server deny decides first in both modes, then globalDeny less its override, then allow membership: `eval` (core/model.rs), `eval_x` (core/path.rs), `lists_pass`, `server_denies` and `theorem_i2_server_deny` (core/invariants.rs). Two rows of the D2 table are updated: `example_92` from DENY_DENYLIST to DENY_RULE, `example_96` from ALLOW to DENY_DENYLIST |
