# Build and verify

Image `localhost/stage3-lean4-sandbox:latest` (Lean 4.37.1, Lake 5.0.0). Everything runs with `--network=none`. No dependency beyond `Init` and `Std`.

**Verify and build, from a clean cache** (the evidence run of section 5 of the brief, from the workspace directory):

```sh
stage35-run -- bash -ec '
rm -rf .lake
find . -name "*.lean" -not -path "./.lake/*" -not -name CheckAxioms.lean -not -name lakefile.lean \
  | sed -e "s|^\./||" -e "s|\.lean$||" -e "s|/|.|g" | sort >MODULES.txt
lake build Gate gate >verify.log 2>&1
(cd .lake/build/lib/lean && find . -name "*.olean") \
  | sed -e "s|^\./||" -e "s|\.olean$||" -e "s|/|.|g" | sort | diff MODULES.txt -
lake env leanchecker $(cat MODULES.txt) >>verify.log 2>&1
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
'
```

**Build only:** `lake build Gate gate` in the container.

| Executable | `.lake/build/bin/gate` (step D5) |
|---|---|
| SHA-256 | `07c1c7a622d10d93c14ed007adfce6d002f6de2fe5122a248df158a382278f5c` |
| Size | 7199432 bytes |

## Other commands (run in the container, from the project root)

| Command | Purpose |
|---|---|
| `python3 tests/test_gate.py .lake/build/bin/gate 20000 1` | printed examples, differential tests against a Python transcription of the prose, caps, latency, framing |
| `python3 tests/stack_test.py .lake/build/bin/gate 256` | deep shapes under a small stack, long session |
| `python3 tests/mutants.py /tmp/m` | seeded defects are rejected by the proofs; independence test for `L4` |
| `python3 tools/gen_table.py` | `Gate/Table.lean` from the frozen TSV |
| `python3 tools/gen_examples.py` | `Gate/Spec/Examples.lean` |
| `python3 tools/gen_check.py` | `CheckAxioms.lean` |
| `python3 tools/gen_docs.py` | `CLAIMS.md`, `SPECMAP.md`, `INVENTORY.tsv` (needs `scratch/`) |

## Readings recorded

* D1: no clause was found open. "At least one token in `U`" is read on tokens; since every token has at least one unit, the core may test it on units (`Gate.Proof.subtree_eq`).
* D2: no clause was found open. The section 5.3 example that D2 changes is updated in place (`s5_allow_01`).
* D3: no clause was found open. The section 6.2 example with `0x00` is updated in place (`s6_ok_13`).
* D4: no clause was found open.
* D5: no clause was found open. Rows 3 and 7 of the D2 table are updated in place (`d2_03`, `d2_07`).
