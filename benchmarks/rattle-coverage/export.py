#!/usr/bin/env python3
"""Export the Stage 1.5 mutation results and two replay cases as rattle-coverage v0.4.

  export.py CHECKOUT OUTPUT_DIR                       mutation reports only
  export.py CHECKOUT OUTPUT_DIR D3_BINARY D4_BINARY   also run the two replay cases

CHECKOUT is this repository. The binaries are rattle-neon after rule changes D1 to D3 and D1
to D4. Their SHA-256 must match rattle-stage1-followups/scores/evo-ledger.jsonl.
Python 3.11 or later, standard library only.
"""
import hashlib
import importlib.util
import json
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO = "insalata-fresca/sinapsi-sshgw"
REV = "36a683e70a0a98c19ffe7332f0508057cd8011fa"
RATTLE = "rattle@3237c1496bb7566637d2bacf51c67d8c984d4e56 bazel@9.3.1"
ARMS = {  # arm: (crate of the executable, target)
    "rattle-opus": ("gate_filter", "//stage1_gate/filter:gate_filter"),
    "rattle-astra": ("gate", "//stage1_gate:gate"),
    "rattle-neon": ("gate_filter", "//stage1_gate/gate_filter:gate_filter"),
}
FN = re.compile(r"^(?:pub )?fn ([A-Za-z_]\w*)")
HUNK = re.compile(r"^@@ -(\d+)")


def dump(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def first_edit(patch):
    """Source path and first removed or added line of a patch, in old line numbers."""
    path = line = None
    for text in patch.splitlines():
        if text.startswith("--- a/"):
            path = text[6:]
        elif m := HUNK.match(text):
            line = int(m[1])
        elif path and line and text[:1] in "-+" and not text.startswith("+++"):
            return path, line
        elif line and text[:1] == " ":
            line += 1
    raise ValueError("no edit in patch")


def enclosing(source, line):
    """Name and line of the top-level function that contains a line."""
    lines = source.read_text(encoding="utf-8").splitlines()
    for number in range(min(line, len(lines)), 0, -1):
        if m := FN.match(lines[number - 1]):
            return m[1], number
    raise ValueError(f"no function above {source}:{line}")


def crate_of(source, path):
    """Name of the crate that holds a source file, from its BUILD.bazel."""
    build = (source.parents[1] / "BUILD.bazel").read_text(encoding="utf-8")
    name = re.search(r'rattle_(?:binary|library)\(\s*name = "(\w+)"', build)
    if not name:
        raise ValueError(f"no crate for {path}")
    return name[1]


def mutation_report(base, arm, results):
    crate, target = ARMS[arm]
    gate = base / "rattle-stage1/arms" / arm / "stage1_gate"
    prefix = f"benchmarks/rattle-stage1/arms/{arm}/stage1_gate/"
    functions, mutants = {}, {}
    for name, cell in results["rattle"][arm]["mutants"].items():
        patch = f"mutations/patches/{arm}/{name}.patch"
        path, line = first_edit((base / "rattle-stage1-followups" / patch).read_text(encoding="utf-8"))
        fn, at = enclosing(gate / path, line)
        fid = f"{crate_of(gate / path, path)}::{fn}"
        functions[fid] = {"path": prefix + path, "line": at}
        mutant = {"function": fid, "operator": name,
                  "change": f"benchmarks/rattle-stage1-followups/{patch}",
                  "outcome": {"refused": "rejected"}[cell["archived_proof_outcome"]]}
        level = cell["evidence"]["level"]
        if level == "kernel_checked_spec_evaluation":
            mutant["proof_followup"] = {"result": "contract_violation", "checker": RATTLE,
                                        "artifact": f"evidence/kernel-check.{arm}.antt"}
        elif level == "empirical_proof_repair":
            mutant["proof_followup"] = {"result": "verified_after_repair", "checker": RATTLE,
                                        "artifact": "evidence/m12-repair.json"}
            mutant["triage"] = {"classification": "specification_gap", "reason": "missing_postcondition",
                                "comment": "The contract of main also allows status 2 at a clean end of input."}
        elif level != "spec_reading":
            raise ValueError(level)
        mutants[f"{fid}/{name}"] = mutant
    passed = all(results["rattle"][arm][k]["pass"] for k in ("baseline", "post_baseline"))
    return {
        "version": "0.4",
        "build": {"repository": REPO, "revision": REV, "crate": crate, "target": target, "features": [],
                  "scope": "reachable", "tests": False, "toolchain": RATTLE},
        "functions": dict(sorted(functions.items())),
        "implementation": {
            "producer": "sinapsi-sshgw/rattle-stage1-followups@" + results["date"],
            "profile": "12 hand-written bugs M01 to M12, archived proofs unchanged, whole program rebuilt",
            "mode": "checked", "control": "passed" if passed else "failed", "extent": "full",
            "mutants": mutants},
    }


CASES = {"url-query": 3, "search-pattern": 4}  # index in synthetic-reproducers.py


def observe(base, step, binary):
    """Check the binary against the published ledger, then run both cases."""
    ledger = (base / "rattle-stage1-followups/scores/evo-ledger.jsonl").read_text(encoding="utf-8")
    want = next(r["sha256"] for r in map(json.loads, ledger.splitlines())
                if (r["arm"], r["delta"]) == ("rattle-neon", step))
    if hashlib.sha256(Path(binary).read_bytes()).hexdigest() != want:
        sys.exit(f"{binary} is not the published {step} build")
    file = base / "rattle-stage2/track-a/synthetic-reproducers.py"
    spec = importlib.util.spec_from_file_location("reproducers", file)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    seen = {}
    for case, index in CASES.items():
        item = module.REPRODUCERS[index]
        seen[case] = (item.command, module.show(module.ask(str(Path(binary).resolve()), item.body())))
    return seen


def replay_pair(base, out, binaries):
    """Two harmless commands before and after rule change D4 of rattle-neon."""
    arm, prefix = "rattle-neon", "benchmarks/rattle-stage1/arms/rattle-neon/stage1_gate/"
    path, fn = "aggregate/src/lib.rt", "aggregate_pipeline_verdict"
    before, after = f"{REV}+D1-D3", f"{REV}+D1-D4"
    reports = {}
    with tempfile.TemporaryDirectory() as tmp:
        tree = Path(tmp) / "gate"
        shutil.copytree(base / "rattle-stage1/arms" / arm / "stage1_gate", tree)
        for step in range(1, 5):
            patch = base / f"rattle-stage1-followups/arms/evo-{arm}/deltas/D{step}.patch"
            subprocess.run(["patch", "-s", "-p1", "-d", tree, "-i", patch.resolve()], check=True)
            if step >= 3:
                text = (tree / path).read_text(encoding="utf-8").splitlines()
                reports[before if step == 3 else after] = next(
                    n for n, t in enumerate(text, 1) if FN.match(t) and FN.match(t)[1] == fn)
    observed = {before: observe(base, "D3", binaries[0]), after: observe(base, "D4", binaries[1])}
    for revision, stem in ((before, "before"), (after, "after")):
        findings = []
        for case, (command, result) in observed[revision].items():
            name = f"{stem}-{case}.json"
            dump(out / name, {
                "version": "0.4",
                "subject": {"repository": REPO, "revision": revision, "path": prefix + path,
                            "function": f"aggregate::{fn}"},
                "intent": "ordinary read-only diagnostics stay allowed, rules D0",
                "scope": "one command, raw hit flag and segment classes from the Go classifier",
                "method": "runtime-test", "input": command, "observed": result, "expected": "ALLOW"})
            if result != "ALLOW":
                findings.append({
                    "rule": "intended-behavior", "side": "head", "path": prefix + path,
                    "line": reports[revision], "function": f"aggregate::{fn}", "clause": case,
                    "message": "A harmless read is refused. Every proof of this build passes.",
                    "witness_artifact": name})
        dump(out / f"{stem}.json", {
            "version": "0.4",
            "build": {"repository": REPO, "revision": revision, "crate": "gate_filter",
                      "target": "//stage1_gate/gate_filter:gate_filter", "features": [],
                      "scope": "reachable", "tests": False, "toolchain": RATTLE},
            "functions": {f"aggregate::{fn}": {"path": prefix + path, "line": reports[revision]}},
            "review": {"producer": "sinapsi-sshgw/rattle-stage2@2026-12-22", "base": before,
                       "repository": REPO, "head": revision, "findings": findings}})


def main():
    if len(sys.argv) not in (3, 5):
        sys.exit(__doc__)
    base, out = Path(sys.argv[1]) / "benchmarks", Path(sys.argv[2])
    results = json.loads((base / "rattle-stage1-followups/scores/mutation-results.json").read_text(encoding="utf-8"))
    for arm in ARMS:
        dump(out / "mutations" / f"{arm}.json", mutation_report(base, arm, results))
    if len(sys.argv) == 5:
        replay_pair(base, out / "replay", sys.argv[3:])


if __name__ == "__main__":
    main()
