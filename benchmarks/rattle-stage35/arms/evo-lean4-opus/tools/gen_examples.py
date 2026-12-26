#!/usr/bin/env python3
"""Writes Gate/Spec/Examples.lean: the printed examples of the prose as kernel-checked theorems."""
def q(b):
    if all(32 <= x < 127 for x in b):
        return '(ascii "%s")' % b.decode().replace("\\", "\\\\").replace('"', '\\"')
    out, run = [], b""
    def flush():
        nonlocal run
        if run: out.append('ascii "%s"' % run.decode().replace("\\", "\\\\").replace('"', '\\"')); run = b""
    special = []
    for x in b:
        if 32 <= x < 127:
            if special: out.append("[%s]" % ", ".join(special)); special = []
            run += bytes([x])
        else: flush(); special.append("0x%02X" % x)
    if special: out.append("[%s]" % ", ".join(special))
    flush()
    return "(" + " ++ ".join(out) + ")"
L = ['''import Gate.Spec.Model
/-!
# Validation of the formal specification on the printed examples

Every example of sections 3, 4, 5.3, 6.2 and 6.4 of the prose, evaluated by the kernel on the
specification alone. The executable core is not imported.
-/
namespace Gate.Spec.Examples
open Gate Spec

/-- `LEX(c)` is `LEXED segs`. -/
def lexed (c : Bytes) (segs : List (List Bytes)) : Bool :=
  match lex c with | .ok s => s == segs | .error _ => false
/-- `LEX(c)` is the error `e`. -/
def fails (c : Bytes) (e : LexErr) : Bool :=
  match lex c with | .ok _ => false | .error e' => e' == e
''']
def th(name, st): L.append("theorem %s :\n    %s := by decide +kernel" % (name, st))
L.append("/-! ## Section 3 -/\n")
th("s3_lower_A", "lower 0x41 = 0x61"); th("s3_lower_kelvin", "lower 0x212A = 0x6B"); th("s3_lower_0130", "lower 0x0130 = 0x0130")
th("s3_key_10400", "key [0xF0, 0x90, 0x90, 0x80] = [0xD801, 0xDC00]")
th("s3_blank", "Blank [] ∧ Blank [0x20, 0x09, 0xE2, 0x80, 0x83] ∧ ¬ Blank [0xE1, 0xA0, 0x8E] ∧ ¬ Blank [0xE2, 0x80, 0x8B]")
th("s3_utf8_rejects", "¬ ValidUtf8 [0xC0, 0x80] ∧ ¬ ValidUtf8 [0xED, 0xA0, 0x80] ∧ ¬ ValidUtf8 [0xF4, 0x90, 0x80, 0x80]")
th("s3_table_rows", "lowerTable.length = 1172")
L.append("\n/-! ## Section 4 -/\n")
th("s4_stars3", 'tokenize (key (ascii "***")) = [.dstar, .star]'); th("s4_stars4", 'tokenize (key (ascii "****")) = [.dstar, .dstar]')
th("s4_literals", 'tokenize (key (ascii "[]\\\\")) = [.lit 0x5B, .lit 0x5D, .lit 0x5C]')
for i, (g, s, m) in enumerate([(b"/demo/**",b"/demo/a\nb",0),(b"/demo/*",b"/demo/a\nb",1),(b"/demo/**",b"/demo/a\n",1),(b"/demo/**",b"/demo/a\n\n",0),(b"/demo/*",b"/demo/",1),
 (b"**/x",b"/x",1),(b"/demo/?",b"/demo/\xf0\x9f\x98\x80",0),(b"/demo/??",b"/demo/\xf0\x9f\x98\x80",1),(b"**/*.key",b"/demo/a.\xe2\x84\xaaey",1),(b"/i",b"/\xc4\xb0",0),(b"/DEMO/A",b"/demo/a",1)], 1):
    th("s4_%02d" % i, "glob %s %s = %s" % (q(g), q(s), "true" if m else "false"))
th("s4_12", "glob [] [] = true ∧ glob [] [0x0A] = true")
L.append('''
/-! ## Section 5.3 -/

def pol : Policy where
  prot := [ascii "/demo/dev/**", ascii "**/.demo-keys/**"]
  safe := [ascii "/demo/dev/null"]
  globalDeny := [ascii "**/secrets/**"]
  globalAllowOverride := [ascii "**/app/**/*.conf"]
  allow := []
  deny := [ascii "/demo/private/**"]
def polAllow : Policy := { pol with allow := [ascii "/demo/**"] }

theorem s5_admissible : PathLimits [] pol ∧ PolicyValid pol ∧ PolicyValid polAllow := by decide +kernel''')
V = ["ALLOW","REFUSED_RELATIVE","REFUSED_INVALID_UTF8","REFUSED_WILDCARD","REFUSED_ESCAPES_ROOT","DENY_PROTECTED","DENY_NOT_ALLOWLISTED","DENY_RULE","DENY_DENYLIST"]
for i, (p, v, c) in enumerate([
 (b"/demo/dev/null",0,b"/demo/dev/null"),(b"/DEMO/DEV/NULL",0,b"/DEMO/DEV/NULL"),(b"/demo/dev/null/",5,b"/demo/dev/null"),
 (b"/demo/dev/./null",5,b"/demo/dev/null"),(b"/demo/dev/null\n",5,b"/demo/dev/null\n"),(b"/demo/x/../.demo-keys/../ok",5,b"/demo/ok"),
 (b"/demo/secrets/token.txt",8,b"/demo/secrets/token.txt"),(b"/demo/secrets/app/a/b.conf",0,b"/demo/secrets/app/a/b.conf"),
 (b"/a//b/./c/",0,b"/a/b/c"),(b"/a/..",0,b"/"),(b"/..",4,b""),(b"demo",1,b""),(b"\xff",1,b""),(b"/x\xff",2,b""),(b"/a]",3,b"")], 1):
    th("s5_%02d" % i, "eval %s pol = (%s, %s)" % (q(p), V[v], q(c) if c else "[]"))
for i, (p, v) in enumerate([(b"/demo/secrets/token.txt",8),   # changed by step D2, ALLOW before
 (b"/demo/private/x",7),(b"/other",6),(b"/demo/dev/tty",5)], 1):
    th("s5_allow_%02d" % i, "eval %s polAllow = (%s, %s)" % (q(p), V[v], q(p)))
L.append("\n/-! ## Section 6.2 -/\n")
for i, (c, s) in enumerate([(b'a "\\\\" b',[[b"a",b"\\",b"b"]]),(b'a"\\q"',[[b"a\\q"]]),(b"a\"b\"c '' d",[[b"abc",b"",b"d"]]),(b'""#',[[b"#"]]),(b"a#b",[[b"a#b"]]),
 (b"cat f 2>/dev/null | wc",[[b"cat",b"f"],[b"wc"]]),(b"a >\t/dev/null",[[b"a"]]),(b"a >>/dev/null|b",[[b"a"],[b"b"]]),(b"a >&2",[[b"a"]]),(b"a &>/dev/null",[[b"a"]]),
 (b"'x'~",[[b"x~"]]),(b"ls \xff\xfe",[[b"ls",b"\xff\xfe"]]),(b"a\0b",[[b"a\0b"]]),(b"",[]),(b"2>/dev/null",[])], 1):
    if c == b"a\0b":
        L.append("/-- Superseded by step D3: this input was `LEXED [[a\\x00b]]`. -/")
        th("s6_ok_%02d" % i, "fails %s (.lexControlChar 0x00) = true" % q(c)); continue
    th("s6_ok_%02d" % i, "lexed %s [%s] = true" % (q(c) if c else "[]", ", ".join("[" + ", ".join(q(t).strip("()") if t.isascii() and 0 not in t and t else (q(t) if t else "[]") for t in x) + "]" for x in s)))
for i, (c, e) in enumerate([(b'a"\\$"',"(.dquoteExpansion 0x24)"),(b"#a",".comment"),(b"a &>&1",".ampersand"),(b"a x>/dev/null",".redirect"),(b'"a">/dev/null',".redirect"),(b"a 1>2",".redirect"),(b"a >/dev/null;",".redirect"),
 (b"a||b",".emptyStage"),(b"| a",".emptyStage"),(b"a |",".emptyFinalStage"),(b"ls * ;",".semicolon"),(b"ls *|",".emptyFinalStage"),(b"ls ~",".pathExpansion"),(b"a=~",".pathExpansion")], 1):
    th("s6_err_%02d" % i, "fails %s %s = true" % (q(c), e))
L.append("\n/-! ## Section 6.4: `(REQUIRES_APPROVAL, WRITE_IRREVERSIBLE, NONE, AGGREGATED, 0, 2)` and\n`(DENY, UNKNOWN, SECRET_PATH, AGGREGATED, 0, 2)` -/\n")
th("s64_approval", 'aggregate (ascii "a|b|c") 0 [0, 2, 1] = [OK, 1, 2, 0, 0, 0, 0, 2]'); th("s64_secret", 'aggregate (ascii "a|b|c") 0 [4, 1, 5] = [OK, 0, 3, 1, 0, 0, 0, 2]')
L.append("/-- The raw flag is clear since step D4; with the flag set the same request was `ALLOW` before. -/")
th("s64_allow", 'aggregate (ascii "a|b|c") 0 [0, 0, 0] = [OK, 2, 0, 0, 0, 0, 0xFF, 0xFF]')
L.append("""
/-! ## Step D1: the subtree root. The policy holds only the list named in the row. -/

def pol0 : Policy := ⟨[], [], [], [], [], []⟩
""")
for i, (l, g, p, v, c) in enumerate([
 ("prot",b"/demo/**",b"/demo",5,b"/demo"),("prot",b"/demo/**",b"/demo/",5,b"/demo"),("prot",b"/D?mo/**",b"/demo\n",5,b"/demo\n"),
 ("prot",b"/demo/**",b"/demo\n\n",0,b"/demo\n\n"),("prot",b"/demo/**",b"/demo/a\nb",0,b"/demo/a\nb"),("prot",b"/demo/**/**",b"/demo",0,b"/demo"),
 ("prot",b"/demo/***",b"/demo",0,b"/demo"),("prot",b"/demo/**",b"/a/../demo",5,b"/demo"),('safe := [ascii "/demo"], prot',b"/demo/**",b"/demo/",5,b"/demo"),
 ("allow",b"/demo/**",b"/demo",0,b"/demo"),("globalDeny",b"/demo/**",b"/demo",8,b"/demo")], 1):
    th("d1_%02d" % i, "eval %s { pol0 with %s := [%s] } = (%s, %s)" % (q(p), l, q(g), V[v], q(c)))
th("d1_no_prefix", 'subtreePrefix (tokenize (key (ascii "/**"))) = none ∧ glob (ascii "/**") [] = false')
th("d1_stars4", 'subtreePrefix (tokenize (key (ascii "/demo/****"))) = none ∧ glob (ascii "/demo/****") (ascii "/demo") = false')
th("d1_empty_prefix_match", 'glob (ascii "**/**") [] = true ∧ glob (ascii "*/**") [0x0A] = true')
L.append("""
/-! ## Step D2: global exclusions in allowlist mode. Path and canonical are `/demo`. -/
""")
for i, (gd, go, al, dn, v) in enumerate([("/demo","","/demo","",8),("/demo/**","","/x","",8),("/demo","","/demo","/demo",7),("/demo/**","/demo","/x","",6),
 ("/demo/**","/demo/**","/demo/**","",0),("/demo","/demo","/demo","/demo",7),("","/demo","","/demo",8)], 1):
    if i in (3, 7): L.append("/-- Superseded by step D5: the verdict was `%s`. -/" % ("DENY_DENYLIST" if i == 3 else "ALLOW"))
    th("d2_%02d" % i, 'eval (ascii "/demo") ⟨[], [], %s⟩ = (%s, ascii "/demo")' % (", ".join('[ascii "%s"]' % g if g else "[]" for g in (gd, go, al, dn)), V[v]))
L.append("""
/-! ## Step D3: control bytes. Complete responses of opcodes 0x02 and 0x03. -/
""")
for i, (c, e, w) in enumerate([(b"a\0b","(.lexControlChar 0x00)","0x0C, 0x00"),(b"'a\x1fb'","(.lexControlChar 0x1F)","0x0C, 0x1F"),(b'"a\x7f"',"(.lexControlChar 0x7F)","0x0C, 0x7F"),
 (b'*"\x01',"(.lexControlChar 0x01)","0x0C, 0x01"),(b'"\\\x7f"',"(.lexControlChar 0x7F)","0x0C, 0x7F"),(b'"\\"\0',".escapedDquote","0x01, 0x00"),(b"\\\0","(.control 0x5C)","0x08, 0x5C"),
 (b";/\0",".semicolon","0x04, 0x00"),(b">/dev/null\0",".redirect","0x06, 0x00"),(b"&",".ampersand","0x03, 0x00"),(b"a\tb",None,'[[ascii "a", ascii "b"]]'),
 (b"'a\nb'",None,'[[ascii "a" ++ [0x0A] ++ ascii "b"]]'),(b"a\rb","(.control 0x0D)","0x08, 0x0D")], 1):
    if e: th("d3_%02d" % i, "fails %s %s = true ∧\n    respondLex (encBytes %s) = [OK, %s]" % (q(c), e, q(c), w))
    else: th("d3_%02d" % i, "lexed %s %s = true ∧\n    respondLex (encBytes %s) = [OK, 0x00, 0x00] ++ encList (encList encBytes) %s" % (q(c), w, q(c), w))
for i, (c, h, k, ca, lc) in enumerate([(b"'\0'",0,2,3,"0x0C"),(b"'\0'",1,1,3,"0x0C"),(b"\x0b",0,2,2,"0x00"),(b"\xff\x01",0,2,1,"0x00")], 1):
    th("d3_agg_%02d" % i, "respondAgg (encBytes %s ++ [%d] ++ u16 0) = [OK, 0, 3, %d, %d, %s, 0xFF, 0xFF]" % (q(c), h, k, ca, lc))
L.append("""
/-! ## Step D4: raw secret hits. Complete responses of opcode 0x03. -/
""")
for i, (c, h, cls, r) in enumerate([(b"a",0,[0],"0x02, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF"),(b"a",1,[0],"0x00, 0x03, 0x01, 0x00, 0x00, 0xFF, 0xFF"),(b"a|b",1,[3,1],"0x00, 0x03, 0x01, 0x00, 0x00, 0xFF, 0xFF"),
 (b"a|b|c",1,[3,5,5],"0x00, 0x03, 0x01, 0x00, 0x00, 0x00, 0x01"),(b"a\0",1,[5],"0x00, 0x03, 0x01, 0x03, 0x0C, 0xFF, 0xFF"),(b"\xff",1,[],"0x00, 0x03, 0x01, 0x01, 0x00, 0xFF, 0xFF"),
 (b"\x0b",1,[5],"0x00, 0x03, 0x01, 0x02, 0x00, 0xFF, 0xFF"),(b"2>/dev/null",1,[],"0x00, 0x03, 0x01, 0x04, 0x00, 0xFF, 0xFF"),(b"a",1,[],None)], 1):
    th("d4_%02d" % i, "respondAgg (encBytes %s ++ [%d] ++ u16 %d ++ %s) =\n      %s" % (q(c), h, len(cls), cls, "[OK, %s]" % r if r else "[CLASS_COUNT_MISMATCH]"))
L.append("""
/-! ## Step D5: explicit server denials first. Path and canonical are `/demo`. -/
""")
for i, (pr, dn, gd, go, al, v) in enumerate([("","/demo","","/demo","",8),("","/demo/**","/demo/**","/demo/**","",8),("","/demo/**","","/demo/**","/x",7),("","/demo/**","/demo/**","","/demo/**",7),
 ("","","/demo/**","/demo","/x",6),("","","/demo/**","/demo","/demo/**",0),("/demo/**","/demo/**","","/demo/**","/demo/**",5)], 1):
    f = lambda g: '[ascii "%s"]' % g if g else "[]"
    th("d5_%02d" % i, 'eval (ascii "/demo")\n      { prot := %s, safe := [], deny := %s, globalDeny := %s, globalAllowOverride := %s,\n        allow := %s } = (%s, ascii "/demo")' % (*map(f, (pr, dn, gd, go, al)), V[v]))
L.append("\nend Gate.Spec.Examples\n")
open("Gate/Spec/Examples.lean", "w").write("\n".join(L))
