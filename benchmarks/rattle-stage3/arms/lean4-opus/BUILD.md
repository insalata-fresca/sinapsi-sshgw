# Build and verify

Image `localhost/stage3-lean4-sandbox:latest` (Lean 4.37.1, Lake 5.0.0). Everything runs with `--network=none`. No dependency beyond `Init` and `Std`.

**Verify and build, from a clean cache** (the evidence run of the brief with the pinned CPU and memory limits, stopped after 600 s):

```sh
./verify.sh
```

It deletes `.lake`, writes `MODULES.txt` from the source tree, then runs in the container, mounted at `/workspace`:

```sh
lake build Gate gate
lake env leanchecker $(cat MODULES.txt)
lake env lean CheckAxioms.lean >AXIOMS.txt 2>&1
```

**Build only:** `lake build Gate gate` in the container.

| Executable | `.lake/build/bin/gate`, copy in `checkpoints/final/gate` |
|---|---|
| SHA-256 | `df871608caea56adcfd0d8284304f569d7a229e8c7ea64ae1764be5336f0b9b1` |
| Size | 7196880 bytes |

`L1` checkpoint: `checkpoints/l1/` (binary, source archive, time). Final checkpoint: `checkpoints/final/`.

## Other commands (run in the container, from the project root)

| Command | Purpose |
|---|---|
| `python3 tests/test_gate.py .lake/build/bin/gate 20000 1` | printed examples, differential tests against a Python transcription of the prose, caps, latency, framing |
| `python3 tests/stack_test.py .lake/build/bin/gate 256` | deep shapes under a small stack, long session |
| `python3 tests/mutants.py /tmp/m` | seeded defects are rejected by the proofs; independence test for `L4` |
| `python3 tools/gen_table.py` | `Gate/Table.lean` from the frozen TSV |
| `python3 tools/gen_examples.py` | `Gate/Spec/Examples.lean` |
| `python3 tools/gen_check.py` | `CheckAxioms.lean` |
| `python3 tools/gen_docs.py` | `CLAIMS.md`, `SPECMAP.md`, `INVENTORY.tsv`, `LINES.tsv` |

## Readings recorded

* The brief gives the evidence run with the mount point `/workspace`; the task packet uses `/work` for development. The evidence run uses `/workspace`.
* Token counts are not visible to the builder and are marked so in `LEDGER.tsv`.
