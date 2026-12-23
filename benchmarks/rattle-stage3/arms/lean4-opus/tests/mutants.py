#!/usr/bin/env python3
"""Seeds defects into a disposable copy of the core and expects the proofs to fail; also runs the
independence test of the brief (section 3.2 rule 2). Usage: mutants.py <scratch dir>"""
import os, shutil, subprocess, sys
T = sys.argv[1]; files = ["lean-toolchain", "lakefile.toml", "Gate.lean", "Main.lean"]
def fresh(name):
    d = os.path.join(T, name); shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
    for f in files: shutil.copy(f, d)
    shutil.copytree("Gate", d + "/Gate"); shutil.copytree(".lake", d + "/.lake"); return d
def build(d, target):
    r = subprocess.run(["lake", "build", target], cwd=d, capture_output=True, text=True)
    return r.returncode == 0, r.stdout + r.stderr
M = [("free final LF dropped", "endLF := n != 0 && lf.testBit (n - 1)", "endLF := false", "L3"),
     ("QMARK matches slash", "((r &&& s.notSlash) <<< 1) us", "((r &&& s.notLF) <<< 1) us", "L3"),
     ("raw path not checked", "isProtected pol kc sc || isProtected pol kp (Subject.ofKey kp)", "isProtected pol kc sc", "L4"),
     ("override lifts protected", "if hit then 5", "if hit && !anyMatch pol.globalAllowOverride sc then 5", "L4"),
     ("U+0130 folded", "lowerMap.getD u u", "if u = 0x130 then 0x69 else lowerMap.getD u u", "L3"),
     ("path expansion ignored", "if s.expand then .error (0x0B, 0)", "if false then .error (0x0B, 0)", "L4"),
     ("FORBIDDEN beats SECRET", "match cls.findIdx? (· == 5) with", "match cls.findIdx? (· == 3) with", "L4"),
     ("UNKNOWN read as READ", "(fun c => c == 3 || c == 4)", "(fun c => c == 3)", "L4"),
     ("surrogates accepted", "&& (a != 0xED || b < 0xA0)", "", "L4"),
     ("class count unchecked", "else if cls.length != (seg :: segs).length then [5]", "", "L4"),
     ("trailing byte accepted", "| some (dn, []) => some", "| some (dn, _) => some", "L3")]
bad = 0
for name, a, b, lvl in M:
    d = fresh("mutant"); p = d + "/Gate/Core.lean"; s = open(p).read(); assert s.count(a) == 1, name
    open(p, "w").write(s.replace(a, b))
    ok, _ = build(d, "Gate.Core"); assert ok, name + " does not compile"
    res = {l: build(d, "Gate.Proof." + l)[0] for l in ("L3", "L4")}
    caught = not res["L3"] and (lvl == "L3" or not res["L4"]); bad += not caught
    print("mutant %-26s L3 %-8s L4 %-8s %s" % (name, *("proved" if res[l] else "rejected" for l in ("L3", "L4")), "ok" if caught else "NOT CAUGHT"), flush=True)
d = fresh("independent"); shutil.rmtree(d + "/.lake")
for f in ("Spec/Model", "Spec/Examples", "Proof/L3", "Proof/Validation", "Proof/Witness"): os.remove(d + "/Gate/%s.lean" % f)
ok, log = build(d, "Gate.Proof.L4"); ok2, _ = build(d, "Gate.Proof.L2")
print("independence: model, L3 and dependents removed, clean build of Gate.Proof.L4: %s, Gate.Proof.L2: %s" % (ok, ok2)); bad += not ok or not ok2
sys.exit(bool(bad))
