#!/usr/bin/env python3
"""Seeds defects into a disposable copy of the core and expects the proofs to fail; also runs the
independence test of the brief (section 7.2 rule 2). Usage: mutants.py <scratch dir>"""
import os, shutil, subprocess, sys
from concurrent.futures import ThreadPoolExecutor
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
     ("subtree root not matched", "r ||| runGlob s r [0x2F, 0x2A, 0x2A]", "runGlob s r [0x2F, 0x2A, 0x2A]", "L4"),
     ("subtree without its content", "r ||| runGlob s r [0x2F, 0x2A, 0x2A]", "r", "L4"),
     ("/** gains the empty prefix", "0x2A :: 0x2A :: 0x2F :: u :: us => some (u :: us).reverse", "0x2A :: 0x2A :: 0x2F :: us => some us.reverse", "L4"),
     ("P/** root with no slash", "0x2A :: 0x2A :: 0x2F :: u :: us", "0x2A :: 0x2A :: _ :: u :: us", "L4"),
     ("globalDeny skipped", "  else if anyMatch pol.globalDeny sc && !anyMatch pol.globalAllowOverride sc then 8\n", "", "L3"),
     ("globalDeny ignores override", "else if anyMatch pol.globalDeny sc && !anyMatch pol.globalAllowOverride sc then 8", "else if anyMatch pol.globalDeny sc then 8", "L3"),
     ("override waives server deny", "else if anyMatch pol.deny sc then", "else if anyMatch pol.deny sc && !anyMatch pol.globalAllowOverride sc then", "L4"),
     ("one code for server deny", "(if pol.allow.isEmpty then 8 else 7)", "7", "L4"),
     ("allow miss before server deny", "else if anyMatch pol.deny sc then", "else if !pol.allow.isEmpty && !anyMatch pol.allow sc then 6\n  else if anyMatch pol.deny sc then", "L4"),
     ("DEL accepted", "else b == 0x7F", "else false", "L3"),
     ("LF refused in quotes", "!(b == 0x09 || b == 0x0A || b == 0x0D)", "!(b == 0x09 || b == 0x0D)", "L4"),
     ("control byte in single quotes", "if isForbidden b then .error (0x0C, b)\n    else if b = 0x27 then lexPlain", "if b = 0x27 then lexPlain", "L4"),
     ("control byte without detail", "if isForbidden b then .error (0x0C, b)\n    else if b = 0x22 then lexPlain", "if isForbidden b then .error (0x0C, 0)\n    else if b = 0x22 then lexPlain", "L4"),
     ("raw hit alone ignored", "    if hit then [0, 0, 3, 1, 0, 0, 0xFF, 0xFF]\n    else match", "    match", "L4"),
     ("raw hit hides SECRET index", "  | some k => [0, 0, 3, 1, 0, 0, hi k, lo k]", "  | some k => if hit then [0, 0, 3, 1, 0, 0, 0xFF, 0xFF] else [0, 0, 3, 1, 0, 0, hi k, lo k]", "L4"),
     ("raw hit ignored on blank", "then denied (if hit then 1 else 2) 2 0", "then denied 2 2 0", "L4"),
     ("raw hit ignored on no segments", "| .ok [] => denied (if hit then 1 else 2) 4 0", "| .ok [] => denied 2 4 0", "L4"),
     ("U+0130 folded", "lowerMap.getD u u", "if u = 0x130 then 0x69 else lowerMap.getD u u", "L3"),
     ("path expansion ignored", "if s.expand then .error (0x0B, 0)", "if false then .error (0x0B, 0)", "L4"),
     ("FORBIDDEN beats SECRET", "match cls.findIdx? (· == 5) with", "match cls.findIdx? (· == 3) with", "L4"),
     ("UNKNOWN read as READ", "(fun c => c == 3 || c == 4)", "(fun c => c == 3)", "L4"),
     ("surrogates accepted", "&& (a != 0xED || b < 0xA0)", "", "L4"),
     ("class count unchecked", "else if cls.length != (seg :: segs).length then [5]", "", "L4"),
     ("trailing byte accepted", "| some (dn, []) => some", "| some (dn, _) => some", "L3")]
def mutant(m):
    name, a, b, lvl = m
    d = fresh("mutant%d" % M.index(m)); p = d + "/Gate/Core.lean"; s = open(p).read(); assert s.count(a) == 1, name
    open(p, "w").write(s.replace(a, b))
    ok, _ = build(d, "Gate.Core"); assert ok, name + " does not compile"
    res = {l: build(d, "Gate.Proof." + l)[0] for l in ("L3", "L4")}
    caught = not res["L3"] and (lvl == "L3" or not res["L4"]); shutil.rmtree(d)
    print("mutant %-26s L3 %-8s L4 %-8s %s" % (name, *("proved" if res[l] else "rejected" for l in ("L3", "L4")), "ok" if caught else "NOT CAUGHT"), flush=True)
    return caught
with ThreadPoolExecutor(4) as ex: bad = list(ex.map(mutant, M)).count(False)
d = fresh("independent"); shutil.rmtree(d + "/.lake")
for f in ("Spec/Model", "Spec/Examples", "Proof/L3", "Proof/Validation", "Proof/Witness"): os.remove(d + "/Gate/%s.lean" % f)
ok, log = build(d, "Gate.Proof.L4"); ok2, _ = build(d, "Gate.Proof.L2")
print("independence: model, L3 and dependents removed, clean build of Gate.Proof.L4: %s, Gate.Proof.L2: %s" % (ok, ok2)); bad += not ok or not ok2
sys.exit(bool(bad))
