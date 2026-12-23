#!/usr/bin/env python3
"""Generates CLAIMS.md, SPECMAP.md (locations), INVENTORY.tsv and LINES.tsv from the source tree,
verify.log and AXIOMS.txt. Fails when an expected item is missing from the logs."""
import glob, math, re, sys
sys.path.insert(0, "tools")
from gen_check import EXPORTED, theorems
LEAN = sorted(glob.glob("Gate/**/*.lean", recursive=True)) + ["Gate.lean", "Main.lean"]

# ---------- locations of definitions and theorems ----------
LOC = {}
for f in LEAN:
    ns = ""
    for n, l in enumerate(open(f), 1):
        if m := re.match(r"namespace (\S+)", l): ns = m[1]
        if re.match(r"end \S+", l): ns = ""
        if m := re.match(r"(?:@\[[^\]]*\] )?(?:partial )?(?:theorem|def|abbrev|structure|inductive) ([\w.']+)", l):
            LOC[(ns + "." if ns else "") + m[1]] = (f, n)
def at(name): f, n = LOC[name]; return "%s:%d" % (f, n)

# ---------- INVENTORY ----------
vlog = open("verify.log").read().splitlines(); alog = open("AXIOMS.txt").read().splitlines()
mods = open("MODULES.txt").read().split()
OKAX = {"propext", "Classical.choice", "Quot.sound"}
assert "Build completed successfully" in "\n".join(vlog) and not any(w in "\n".join(vlog + alog).lower() for w in ("error", "warning", "sorry", "native"))
vline = {}
for i, l in enumerate(vlog, 1):
    if m := re.match(r"✔ \[\d+/\d+\] Built (\S+) \(", l): vline.setdefault(m[1], i)
aline = {}
for i, l in enumerate(alog, 1):
    m = re.match(r"'([^']+(?:'[^' ]*)?)' (?:depends on axioms: \[(.*)\]|does not depend on any axioms)$", l); assert m, l
    assert set((m[2] or "").replace(" ", "").split(",")) - {""} <= OKAX, l
    aline[m[1]] = (i, m[2] or "none")
rows = ["kind\titem\tfile\tline\tverify.log line\tAXIOMS.txt line\taxioms"]
for m in mods: rows.append("module\t%s\t%s.lean\t1\t%d\t-\t-" % (m, m.replace(".", "/"), vline[m]))
rows.append("definition\tGate.gate\t%s\t%d\t%d\t%d\t%s" % (*LOC["Gate.gate"], vline["Gate.Core"], *aline["Gate.gate"]))
ths = theorems()
for n, f, l in ths: rows.append("%s\t%s\t%s\t%d\t%d\t%d\t%s" % ("claim theorem" if n in EXPORTED else "theorem", n, f, l, vline[f[:-5].replace("/", ".")], *aline[n]))
assert len(aline) == len(ths) + 1
open("INVENTORY.tsv", "w").write("\n".join(rows) + "\n")

# ---------- LINES ----------
B = ["Executable", "Specification", "Proof or harness", "TCB shim", "Tests", "Generated"]
def classify(f, ls):
    if f == "Gate/Table.lean": return ["Generated"] * len(ls)
    if f in ("Gate/Types.lean", "Gate/Spec/Base.lean", "Gate/Spec/Model.lean", "Gate/Spec/Invariants.lean"): return ["Specification"] * len(ls)
    if f in ("Main.lean", "lakefile.toml", "lean-toolchain"): return ["TCB shim"] * len(ls)
    if f.startswith(("tests/", "tools/")) or f.endswith(".sh"): return ["Tests"] * len(ls)
    if f == "Gate/Core.lean":
        out, mode = [], "Executable"
        for l in ls:
            if re.match(r"theorem |termination_by|decreasing_by", l): mode = "Proof or harness"
            elif not l.strip() or l.startswith(("/--", "end")): mode = "Executable"
            out.append(mode)
        return out
    out = ["Proof or harness"] * len(ls)
    ex = {LOC[e][1] for e in EXPORTED if LOC[e][0] == f} | {n for (g, n) in [LOC["Gate.Validation.Concat"]] if g == f}
    for n in ex:
        i = n - 1
        while i > 0 and ls[i - 1].strip() and not re.match(r"theorem |def ", ls[i - 1]): i -= 1
        j = n - 1
        while ls[j].strip() and not re.search(r":=( by)?$", ls[j]) and not re.search(r":= by ", ls[j]): j += 1
        for k in range(i, min(j + 1, len(ls))):
            if ls[k].strip(): out[k] = "Specification"
    return out
def netmask(f, ls):
    out, depth = [], 0
    for l in ls:
        s = l.strip(); lean = f.endswith(".lean")
        if lean:
            if depth or s.startswith("/-"):
                out.append(False); depth = 0 if "-/" in s else 1; continue
            out.append(bool(s) and not s.startswith("--"))
        else: out.append(bool(s) and not s.startswith("#"))
    return out
files = LEAN + ["CheckAxioms.lean", "lakefile.toml", "lean-toolchain", "verify.sh", "dev.sh"] + sorted(glob.glob("tests/*.py")) + sorted(glob.glob("tools/*.py"))
tab, tot = [], {b: [0, 0, 0] for b in B}
for f in files:
    ls = open(f).read().splitlines(); per = {}
    for l, b, k in zip(ls, classify(f, ls), netmask(f, ls)):
        w = math.ceil(len(l) / 100) if len(l) > 100 else 1
        for t in (per.setdefault(b, [0, 0, 0]), tot[b]): t[0] += 1; t[1] += k; t[2] += w * k
    for b in B:
        if b in per: tab.append("%s\t%s\t%d\t%d\t%d" % (f, b, *per[b]))
for b in B: tab.append("ALL\t%s\t%d\t%d\t%d" % (b, *tot[b]))
T = [sum(tot[b][i] for b in B[:4]) for i in range(3)]; R = [tot["Specification"][i] + tot["TCB shim"][i] for i in range(3)]
tab += ["ALL\tTotal\t%d\t%d\t%d" % tuple(T), "ALL\tmust-read (L3 unbounded)\t%d\t%d\t%d" % tuple(R)]
open("LINES.tsv", "w").write("file\tbucket\traw\tnet\tnet wrapped\n" + "\n".join(tab) + "\n")

# ---------- templates ----------
for name in ("CLAIMS", "SPECMAP"):
    s = open("tools/%s.template.md" % name).read()
    s = re.sub(r"@\{([^}]+)\}", lambda m: "[`%s`, %s](%s#L%d)" % (re.sub(r"^Gate\.(Spec\.|Proof\.|Validation\.|Witness\.|Invariants\.)?", "", m[1]), at(m[1]).split("/")[-1], *LOC[m[1]]), s)
    open(name + ".md", "w").write(s)
print("inventory %d items; %s" % (len(rows) - 1, "; ".join("%s net %d" % (b, tot[b][1]) for b in B)), "; must-read net", R[1])
