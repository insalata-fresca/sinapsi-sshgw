#!/usr/bin/env python3
"""Repeat the Stage 4 mutation cells from this package and compare them with the recorded matrix.

Run it inside the sandbox of ../Containerfile, from an empty work directory:

  python3 /repo/benchmarks/rattle-stage4/mutations/run_matrix.py --arms blood-neon --cells BASE M02
  python3 /repo/benchmarks/rattle-stage4/mutations/run_matrix.py            # 3 builds, 13 cells each

Each cell is built and tested twice: A as patched, B with every requires and ensures clause
stripped. For both, the 12 witnesses confirm that the planted bug, and only that bug, is in the
binary. When a runtime contract stops A on its own witness, B is the one that must pass them.
The private scoring of the original run is not repeated: see "Score a build" in ../README.md.

Exit code 0: every cell equals mutation-matrix.json in outcome, attribution, failing tests and
binary hash. Standard library only.
"""
import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
STAGE = os.path.dirname(HERE)
sys.dont_write_bytecode = True
sys.path.insert(0, HERE)
from strip_contracts import counter, strip_tree  # noqa: E402

ARMS = ["blood-opus", "blood-astra", "blood-neon"]
CELLS = ["BASE"] + [f"M{i:02d}" for i in range(1, 13)]
VERIFY_TREE = "e3b07fcd39ba59cb76ddf5fabb213089619f561ba7fa7e6b6dea29388b7b5adb"
BINARIES = {"blood-opus": "a5a48f84", "blood-astra": "297ad18e", "blood-neon": "1e3a04e6"}
HEAD = re.compile(r"^(\S.*?) \(depth \d+, [^)]*\) (\w+)$")
TRAP = re.compile(r"blood trap: (requires|ensures)_violation in (\S+) at (\S+)")
SUMMARY = re.compile(r"picked=(\d+) executed=(\d+) passed=(\d+) failed=(\d+) skipped=(\d+) refused=(\d+)")


def sha(path):
    with open(path, "rb") as f:
        return hashlib.sha256(f.read()).hexdigest()


def tree_sha(root):
    """cd root && LC_ALL=C find . -type f | sort | xargs sha256sum | sha256sum"""
    names = sorted("./" + os.path.relpath(os.path.join(d, n), root) for d, _, files in os.walk(root) for n in files)
    return hashlib.sha256("".join(f"{sha(os.path.join(root, n))}  {n}\n" for n in names).encode()).hexdigest()


def run(cmd, cwd=None, limit=600):
    r = subprocess.run(cmd, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, errors="replace", timeout=limit)
    return r.returncode, r.stdout


def test_kinds(arm):
    """(package, test) -> 'pkg_verify' when its body, or a helper it reaches, calls `verify.`; else 'unit'."""
    kinds = {}
    for pkg in ("core", "shim"):
        folder, helpers, tests = os.path.join(STAGE, "arms", arm, pkg), {}, {}
        for name in sorted(os.listdir(folder)):
            if not counter.TEST_FILE_RE.search(name):
                continue
            with open(os.path.join(folder, name), encoding="utf-8") as f:
                text = f.read()
            masked = counter.mask_blood_text(text)
            clauses = counter.parse_contract_spans(masked)
            for m in re.finditer(r'^[ \t]*(?:test[ \t]+"|(?:pub |priv )?fn[ \t]+([\w.]+))', masked, re.M):
                at = m.end()
                while True:
                    at = masked.find("{", at)
                    inside = next((e for s, e in clauses if s <= at < e), None)
                    if inside:
                        at = inside
                    elif m.group(1) and re.search(r"\b(needs|fails)\s*$", masked[m.start():at]):
                        at = counter.find_matching_brace(masked, at)
                    else:
                        break
                body = masked[at:counter.find_matching_brace(masked, at)]
                if m.group(1):
                    helpers[m.group(1).split(".")[-1]] = body
                else:
                    tests[re.match(r'\s*test\s+"((?:[^"\\]|\\.)*)"', text[m.start():]).group(1)] = body

        def reaches(body, seen):
            if re.search(r"\bverify\.", body):
                return True
            for h in set(re.findall(r"\b\w+\b", body)) & set(helpers) - seen:
                seen.add(h)
                if reaches(helpers[h], seen):
                    return True
            return False
        for title, body in tests.items():
            kinds[(pkg, title)] = "pkg_verify" if reaches(body, set()) else "unit"
    return kinds


def failing_tests(pkg, code, text, kinds):
    """The failures in one `blood test` log. A log that contradicts its own exit code is an error."""
    lines, found = text.splitlines(), []
    for i, line in enumerate(lines):
        m = HEAD.match(line)
        if m and i + 1 < len(lines) and re.match(r"^  \w+ cases=", lines[i + 1]):
            title = next(t for p, t in kinds if p == pkg and m.group(1).endswith("." + t))
            found.append([title, []])
        elif found and not SUMMARY.search(line):
            found[-1][1].append(line)
    s = SUMMARY.findall(text)
    declared = sum(p == pkg for p, _ in kinds)
    if len(s) != 1:
        raise SystemExit(f"blood test {pkg}: exit {code} without a summary\n{text[-600:]}")
    picked, executed, passed, failed, skipped, refused = map(int, s[0])
    if not (picked == executed == declared == passed + failed and not skipped and not refused and failed == len(found) and code == bool(failed)):
        raise SystemExit(f"blood test {pkg}: exit {code}, {s[0]}, {len(found)} failures read, {declared} tests declared")
    return {(pkg, t): bool(TRAP.search("\n".join(body))) for t, body in found}


def build(arm, cell, variant, work, verify):
    for name in os.listdir(work):
        path = os.path.join(work, name)
        shutil.rmtree(path) if os.path.isdir(path) else os.remove(path)
    src = os.path.join(STAGE, "arms", arm)
    for part in ("core", "shim"):
        shutil.copytree(os.path.join(src, part), os.path.join(work, part))
    shutil.copy(os.path.join(src, "workspace.blood"), work)
    shutil.copytree(verify, os.path.join(work, "pkg", "verify"))
    os.mkdir(os.path.join(work, "out"))
    if cell != "BASE":
        code, out = run(["patch", "-p1", "--fuzz=0", "-i", os.path.join(HERE, "patches", arm, cell + ".patch")], work)
        if code or "offset" in out:
            raise SystemExit(out)
    if variant == "B":
        strip_tree(work)
    for cmd in (["blood", "check"], ["blood", "build", "shim.main", "--release", "-o", "out/gate"]):
        code, out = run(cmd, work)
        if code:
            raise SystemExit(f"{arm} {cell} {variant}: {' '.join(cmd)} exit {code}\n{out[-1500:]}")


def one_cell(arm, cell, args, kinds):
    got = {}
    for variant in "AB":
        build(arm, cell, variant, args.work, args.verify)
        gate = os.path.join(args.work, "out", "gate")
        code, out = run([sys.executable, args.witnesses, gate] + ([] if cell == "BASE" else ["--mutant", cell]))
        fails = {}
        for pkg in ("core", "shim"):
            fails.update(failing_tests(pkg, *run(["blood", "test", pkg], args.work), kinds))
        got[variant] = {"sha": sha(gate), "witnesses": code == 0, "summary": out.strip().splitlines()[-1].split(" /")[0], "fails": fails}
    a, b = got["A"], got["B"]
    contract = any(a["fails"].values())
    return {"outcome": "CAUGHT" if a["fails"] or b["fails"] else "ESCAPE", "contract": contract,
            "pkg_verify": any(kinds[t] == "pkg_verify" for t in b["fails"]), "unit": any(kinds[t] == "unit" for t in b["fails"]),
            "a": sorted(a["fails"]), "b": sorted(b["fails"]), "sha": [a["sha"], b["sha"]],
            "witnesses": a["witnesses"] or (contract and b["witnesses"]), "summary": (a if a["witnesses"] else b)["summary"]}


def recorded(matrix, arm, cell):
    if cell == "BASE":
        base = matrix["baselines"][arm]
        return {"outcome": "ESCAPE", "contract": False, "pkg_verify": False, "unit": False, "a": [], "b": [], "sha": [base[v]["elf_sha256"] for v in "AB"]}
    m = next(c for c in matrix["cells"] if c["arm"] == arm and c["mutant"] == cell)
    names = [sorted((t["pkg"], t["test"]) for t in m[k]) for k in ("pass_a_failing", "pass_b_failing")]
    return {"outcome": m["outcome"], "contract": m["caught_by_contract"], "pkg_verify": m["caught_by_pkg_verify"], "unit": m["caught_by_unit_test"],
            "a": names[0], "b": names[1], "sha": [m["elf_sha256"][v] for v in "AB"]}


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--arms", nargs="+", choices=ARMS, default=ARMS)
    ap.add_argument("--cells", nargs="+", choices=CELLS, default=CELLS)
    ap.add_argument("--work", default="/work", help="empty directory for the builds (default /work, as in the recorded run)")
    ap.add_argument("--verify", default="/opt/blood-src/pkg/verify", help="pkg/verify of Blood v0.0.20")
    ap.add_argument("--witnesses", default=os.path.join(STAGE, "..", "rattle-stage1-followups", "mutations", "witnesses.py"))
    args = ap.parse_args()
    if os.listdir(args.work):
        raise SystemExit(f"{args.work} is not empty")
    if tree_sha(args.verify) != VERIFY_TREE:
        raise SystemExit("pkg/verify is not the one of Blood v0.0.20")
    with open(os.path.join(HERE, "mutation-matrix.json"), encoding="utf-8") as f:
        matrix = json.load(f)
    different = 0
    for arm in args.arms:
        kinds = test_kinds(arm)
        for cell in args.cells:
            got, want = one_cell(arm, cell, args, kinds), recorded(matrix, arm, cell)
            diff = [k for k in want if got[k] != want[k]]
            ok = not diff and got["witnesses"]
            different += not ok
            by = "+".join(n for n, k in (("contract", "contract"), ("pkg/verify", "pkg_verify"), ("unit", "unit")) if got[k])
            result = ("all tests pass" if got["outcome"] == "ESCAPE" else "FAILS") if cell == "BASE" else f"{got['outcome']} {by}".strip()
            print(f"{arm:12} {cell:5} {result:32} {got['summary']:18} {got['sha'][0][:8]} {got['sha'][1][:8]}  "
                  + ("same" if ok else f"DIFFERENT {diff or 'witnesses'}"), flush=True)
    total = len(args.arms) * len(args.cells)
    print(f"{total - different} of {total} cells equal the recorded matrix")
    return 1 if different else 0


if __name__ == "__main__":
    sys.exit(main())
