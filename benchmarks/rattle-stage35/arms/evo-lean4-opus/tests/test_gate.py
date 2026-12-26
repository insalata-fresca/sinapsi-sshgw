#!/usr/bin/env python3
"""Local tests: printed examples, differential test against a Python transcription of the prose,
framing (W1 to W5) and latency. Usage: test_gate.py <gate binary> [cases] [seed]"""
import random, struct, subprocess, sys, time
BIN = sys.argv[1]; N = int(sys.argv[2]) if len(sys.argv) > 2 else 20000
rnd = random.Random(int(sys.argv[3]) if len(sys.argv) > 3 else 1)
LOW = {int(a, 16): int(b, 16) for a, b in (l.split() for l in open("rattle-stage1-unicode15-lower.tsv"))}

# ---------- transcription of the prose ----------
def dec(s):
    try: return s.decode("utf-8")
    except UnicodeDecodeError: return None
def key(s):
    u = s.decode("utf-8").encode("utf-16-be")
    return [LOW.get(x, x) for x in struct.unpack(">%dH" % (len(u) // 2), u)]
def toks(k):
    out, i = [], 0
    while i < len(k):
        if k[i] == 42:
            if i + 1 < len(k) and k[i+1] == 42: out.append("DS"); i += 2
            else: out.append("S"); i += 1
        elif k[i] == 63: out.append("Q"); i += 1
        else: out.append(k[i]); i += 1
    return out
def m1(ts, k):
    cur = {0}
    for t in ts:
        nxt = set()
        for i in cur:
            if t in ("DS", "S"):
                bad = 10 if t == "DS" else 47
                j = i
                while j not in nxt:
                    nxt.add(j)
                    if j < len(k) and k[j] != bad: j += 1
                    else: break
            elif i < len(k) and ((t == "Q" and k[i] != 47) or t == k[i]): nxt.add(i + 1)
        cur = nxt
    return len(k) in cur
def match(g, s):
    ts, k = toks(key(g)), key(s)
    alts = [ts, ts[:-2]] if len(ts) > 2 and ts[-2:] == [47, "DS"] else [ts]   # step D1: the subtree root
    return any(m1(t, k) or (bool(k) and k[-1] == 10 and m1(t, k[:-1])) for t in alts)
def anym(l, s): return any(match(g, s) for g in l)
def ev(p, pol):
    prot, safe, gd, go, al, dn = pol
    if not p or p[0] != 47: return 1, b""
    if dec(p) is None: return 2, b""
    if any(b in b"*?[]" for b in p): return 3, b""
    st = []
    for seg in p.split(b"/"):
        if seg in (b"", b"."): continue
        if seg == b"..":
            if not st: return 4, b""
            st.pop()
        else: st.append(seg)
    c = b"/" + b"/".join(st)
    P = lambda s: not any(key(s) == list(e) for e in safe) and anym(prot, s)
    if P(c) or P(p): return 5, c
    if anym(dn, c): return 7 if al else 8, c   # step D5
    if anym(gd, c) and not anym(go, c): return 8, c
    if al and not anym(al, c): return 6, c
    return 0, c
class E(Exception): pass
def redir(c, s, fd):
    n = len(c); i = s + 1
    B = lambda j: j == n or c[j] in b" \t|"
    if i < n and c[i] == 38:
        if not fd: return None
        j = i + 1
        while j < n and 48 <= c[j] <= 57: j += 1
        return j if j > i + 1 and B(j) else None
    if i < n and c[i] == 62: i += 1
    while i < n and c[i] in b" \t": i += 1
    if n - i < 9 or c[i:i+9] != b"/dev/null": return None
    return i + 9 if B(i + 9) else None
def lex(c):
    n = len(c); segs = []; seg = []; tok = b""; inTok = quoted = expand = False; q = None; i = 0
    def end():
        nonlocal seg, tok, inTok, quoted
        if inTok: seg = seg + [tok]; tok = b""; inTok = False; quoted = False
    while i < n:
        b = c[i]; ch = bytes([b])
        if b <= 8 or 11 <= b <= 12 or 14 <= b <= 31 or b == 127: raise E(12, b)   # step D3
        if q is not None:
            if q == 34 and b == 92 and i + 1 < n:
                if c[i+1] == 34: raise E(1, 0)
                if c[i+1] == 92: i += 1
            if b == q: q = None; i += 1; continue
            if q == 34 and b in b"$`": raise E(2, b)
            tok += ch; inTok = True; i += 1; continue
        if b in b"'\"": q = b; inTok = True; quoted = True
        elif b in b" \t": end()
        elif b == 38:
            if i + 1 < n and c[i+1] == 62:
                j = redir(c, i + 1, False)
                if j is not None: end(); i = j; continue
            raise E(3, 0)
        elif b == 59: raise E(4, 0)
        elif b == 124:
            end()
            if not seg: raise E(5, 0)
            segs.append(seg); seg = []
        elif b == 62:
            if quoted or any(not 48 <= x <= 57 for x in tok): raise E(6, 0)
            j = redir(c, i, True)
            if j is None: raise E(6, 0)
            tok = b""; inTok = False; i = j; continue
        elif b == 35:
            if not inTok: raise E(7, 0)
            tok += ch
        elif b in b"<(){}`$\\\n\r": raise E(8, b)
        else:
            if b in b"*?[" or (b == 126 and (not inTok or c[i-1] == 61)): expand = True
            tok += ch; inTok = True
        i += 1
    if q is not None: raise E(9, 0)
    end()
    if seg: segs.append(seg)
    elif segs: raise E(10, 0)
    if expand: raise E(11, 0)
    return segs
WS = set([*range(9, 14), 32, 0x85, 0xA0, 0x1680, *range(0x2000, 0x200B), 0x2028, 0x2029, 0x202F, 0x205F, 0x3000])
def lim(segs): return len(segs) <= 64 and sum(map(len, segs)) <= 512
def agg(cmd, hit, cls):   # step D4: the final rule on every return
    r = agg0(cmd, hit, cls)
    if not hit or r[0] != 0: return r
    d = cls.index(5) if r[4] == 0 and 5 in cls else 0xFFFF
    return bytes([0, 0, 3, 1, r[4], r[5]]) + struct.pack(">H", d)
def agg0(cmd, hit, cls):
    f = lambda *a, d=0xFFFF: b"\0" + bytes(a) + struct.pack(">H", d)
    s = dec(cmd)
    if s is None: return f(0, 3, 2, 1, 0)
    if all(ord(ch) in WS for ch in s): return f(0, 3, 2, 2, 0)
    try: segs = lex(cmd)
    except E as e:
        return f(0, 3, 1 if e.args[0] == 11 or hit else 2, 3, e.args[0])
    if not segs: return f(0, 3, 2, 4, 0)
    if not lim(segs): return b"\3"
    if len(cls) != len(segs): return b"\5"
    v = (2, 0, 0); d = 0xFFFF
    for k, x in enumerate(cls):
        if x == 5: return f(0, 3, 1, 0, 0, d=k)
        if x in (3, 4):
            if v[0] != 0: v = (0, 3, 2); d = k
        elif x in (1, 2) and v[0] != 0:
            v = (1, 2 if v[1] == 2 else x, 0); d = k
    return f(*v, 0, 0, d=d)
class Bad(Exception): pass
def ref(body):
    pos = 1
    def take(n):
        nonlocal pos
        if pos + n > len(body): raise Bad
        pos += n; return body[pos-n:pos]
    u16 = lambda: struct.unpack(">H", take(2))[0]
    by = lambda: take(u16())
    li = lambda: [by() for _ in range(u16())]
    op = body[0]
    try:
        if op == 1:
            p = by(); pol = [li() for _ in range(6)]
            if pos != len(body): raise Bad
            gl = pol[0] + pol[2] + pol[3] + pol[4] + pol[5]
            if len(p) > 4096 or len(gl) > 256 or any(len(g) > 256 for g in gl + pol[1]) or len(pol[1]) > 32: return b"\3"
            if any(dec(g) is None for g in gl) or any(not 32 <= b <= 126 or 65 <= b <= 90 for e in pol[1] for b in e): return b"\4"
            v, c = ev(p, pol); return bytes([0, v]) + struct.pack(">H", len(c)) + c
        if op == 2:
            c = by()
            if pos != len(body): raise Bad
            if len(c) > 24576: return b"\3"
            try: segs = lex(c)
            except E as e: return bytes([0, *e.args])
            if not lim(segs): return b"\3"
            return b"\0\0\0" + lst([lst([bts(t) for t in s]) for s in segs])
        if op == 3:
            c = by(); hit = take(1)[0]; cls = take(u16())
            if pos != len(body) or hit > 1 or any(x > 5 for x in cls): raise Bad
            if len(c) > 24576 or len(cls) > 64: return b"\3"
            return agg(c, hit, cls)
        return b"\2"
    except Bad: return b"\1"
bts = lambda s: struct.pack(">H", len(s)) + s
lst = lambda l: struct.pack(">H", len(l)) + b"".join(l)
P = lambda p, pol: b"\1" + bts(p) + b"".join(lst([bts(g) for g in l]) for l in pol)
L = lambda c: b"\2" + bts(c)
A = lambda c, h, cls: b"\3" + bts(c) + bytes([h]) + struct.pack(">H", len(cls)) + bytes(cls)

# ---------- driver ----------
def run(bodies, raw=None):
    data = raw if raw is not None else b"".join(struct.pack(">I", len(b)) + b for b in bodies)
    r = subprocess.run(["timeout", "120", BIN], input=data, capture_output=True)
    out, res, i = r.stdout, [], 0
    while i < len(out):
        n = struct.unpack(">I", out[i:i+4])[0]; assert 1 <= n <= 65536 and i + 4 + n <= len(out)
        res.append(out[i+4:i+4+n]); i += 4 + n
    return res, r.returncode, r.stderr
def check(name, bodies):
    t = time.time(); res, rc, err = run(bodies); t = time.time() - t
    exp = [ref(b) for b in bodies]
    bad = [(b, e, r) for b, e, r in zip(bodies, exp, res) if e != r]
    ok = not bad and len(res) == len(bodies) and rc == 0 and not err
    print("%-10s %6d cases %6d mismatches rc=%d stderr=%d %.2fs %s" % (name, len(bodies), len(bad), rc, len(err), t, "PASS" if ok else "FAIL"))
    for x in bad[:3]: print("   ", x)
    return ok
# ---------- printed examples ----------
pol0 = [[b"/demo/dev/**", b"**/.demo-keys/**"], [b"/demo/dev/null"], [b"**/secrets/**"], [b"**/app/**/*.conf"], [], [b"/demo/private/**"]]
pol1 = pol0[:4] + [[b"/demo/**"]] + pol0[5:]
EX = [(P(p, pol0), bytes([0, v]) + bts(c)) for p, v, c in [
 (b"/demo/dev/null",0,b"/demo/dev/null"),(b"/DEMO/DEV/NULL",0,b"/DEMO/DEV/NULL"),(b"/demo/dev/null/",5,b"/demo/dev/null"),
 (b"/demo/dev/./null",5,b"/demo/dev/null"),(b"/demo/dev/null\n",5,b"/demo/dev/null\n"),(b"/demo/x/../.demo-keys/../ok",5,b"/demo/ok"),
 (b"/demo/secrets/token.txt",8,b"/demo/secrets/token.txt"),(b"/demo/secrets/app/a/b.conf",0,b"/demo/secrets/app/a/b.conf"),
 (b"/a//b/./c/",0,b"/a/b/c"),(b"/a/..",0,b"/"),(b"/..",4,b""),(b"demo",1,b""),(b"\xff",1,b""),(b"/x\xff",2,b""),(b"/a]",3,b"")]]
EX += [(P(p, pol1), bytes([0, v]) + bts(p)) for p, v in [(b"/demo/secrets/token.txt",8),(b"/demo/private/x",7),(b"/other",6),(b"/demo/dev/tty",5)]]
def G(g, s, m): return (P(b"/", [[], [], [], [], [], []]), b"\0\0\0\1/") if False else (P(s, [[], [], [], [], [g], []]), bytes([0, 0 if m else 6]) + bts(s))
EX += [G(g, s, m) for g, s, m in [(b"/demo/**",b"/demo/a\nb",0),(b"/demo/*",b"/demo/a\nb",1),(b"/demo/**",b"/demo/a\n",1),(b"/demo/**",b"/demo/a\n\n",0),
 (b"**/x",b"/x",1),(b"/demo/?",b"/demo/\xf0\x9f\x98\x80",0),(b"/demo/??",b"/demo/\xf0\x9f\x98\x80",1),(b"**/*.key",b"/demo/a.\xe2\x84\xaaey",1),(b"/i",b"/\xc4\xb0",0),(b"/DEMO/A",b"/demo/a",1)]]
O = lambda **k: [k.get(n, []) for n in ("prot", "safe", "gd", "go", "al", "dn")]
EX += [(P(p, pol), bytes([0, v]) + bts(c)) for pol, p, v, c in [   # step D1
 (O(prot=[b"/demo/**"]),b"/demo",5,b"/demo"),(O(prot=[b"/demo/**"]),b"/demo/",5,b"/demo"),(O(prot=[b"/D?mo/**"]),b"/demo\n",5,b"/demo\n"),(O(prot=[b"/demo/**"]),b"/demo\n\n",0,b"/demo\n\n"),
 (O(prot=[b"/demo/**"]),b"/demo/a\nb",0,b"/demo/a\nb"),(O(prot=[b"/demo/**/**"]),b"/demo",0,b"/demo"),(O(prot=[b"/demo/***"]),b"/demo",0,b"/demo"),(O(prot=[b"/demo/**"]),b"/a/../demo",5,b"/demo"),
 (O(prot=[b"/demo/**"],safe=[b"/demo"]),b"/demo/",5,b"/demo"),(O(al=[b"/demo/**"]),b"/demo",0,b"/demo"),(O(gd=[b"/demo/**"]),b"/demo",8,b"/demo")]]
EX += [(P(b"/demo", O(gd=a, go=b, al=c, dn=d)), bytes([0, v]) + bts(b"/demo")) for a, b, c, d, v in [   # step D2
 ([b"/demo"],[],[b"/demo"],[],8),([b"/demo/**"],[],[b"/x"],[],8),([b"/demo"],[],[b"/demo"],[b"/demo"],7),([b"/demo/**"],[b"/demo"],[b"/x"],[],6),
 ([b"/demo/**"],[b"/demo/**"],[b"/demo/**"],[],0),([b"/demo"],[b"/demo"],[b"/demo"],[b"/demo"],7),([],[b"/demo"],[],[b"/demo"],8)]]   # rows 3 and 7 as changed by step D5
D, DS = [b"/demo"], [b"/demo/**"]
EX += [(P(b"/demo", O(prot=a, dn=b, gd=c, go=d, al=e)), bytes([0, v]) + bts(b"/demo")) for a, b, c, d, e, v in [   # step D5
 ([],D,[],D,[],8),([],DS,DS,DS,[],8),([],DS,[],DS,[b"/x"],7),([],DS,DS,[],DS,7),([],[],DS,D,[b"/x"],6),([],[],DS,D,DS,0),(DS,DS,[],DS,DS,5)]]
ok2 = lambda segs: b"\0\0\0" + lst([lst([bts(t) for t in s]) for s in segs])
EX += [(L(c), ok2(s)) for c, s in [(b'a "\\\\" b',[[b"a",b"\\",b"b"]]),(b'a"\\q"',[[b"a\\q"]]),(b"a\"b\"c '' d",[[b"abc",b"",b"d"]]),(b'""#',[[b"#"]]),(b"a#b",[[b"a#b"]]),
 (b"cat f 2>/dev/null | wc",[[b"cat",b"f"],[b"wc"]]),(b"a >\t/dev/null",[[b"a"]]),(b"a >>/dev/null|b",[[b"a"],[b"b"]]),(b"a >&2",[[b"a"]]),(b"a &>/dev/null",[[b"a"]]),
 (b"'x'~",[[b"x~"]]),(b"ls \xff\xfe",[[b"ls",b"\xff\xfe"]]),(b"",[]),(b"2>/dev/null",[])]]
EX += [(L(c), bytes([0, e, d])) for c, e, d in [(b'a"\\$"',2,36),(b"#a",7,0),(b"a &>&1",3,0),(b"a x>/dev/null",6,0),(b'"a">/dev/null',6,0),(b"a 1>2",6,0),(b"a >/dev/null;",6,0),
 (b"a||b",5,0),(b"| a",5,0),(b"a |",10,0),(b"ls * ;",4,0),(b"ls *|",10,0),(b"ls ~",11,0),(b"a=~",11,0),
 (b"a\0b",12,0),(b"'a\x1fb'",12,31),(b'"a\x7f"',12,127),(b'*"\x01',12,1),(b'"\\\x7f"',12,127),(b'"\\"\0',1,0),(b"\\\0",8,92),(b";/\0",4,0),(b">/dev/null\0",6,0),(b"&",3,0),(b"a\rb",8,13)]]   # step D3
EX += [(L(b"a\tb"), ok2([[b"a",b"b"]])), (L(b"'a\nb'"), ok2([[b"a\nb"]]))]
EX += [(A(c, h, []), bytes([0,0,3,k,ca,lc,255,255])) for c, h, k, ca, lc in [(b"'\0'",0,2,3,12),(b"'\0'",1,1,3,12),(b"\x0b",0,2,2,0),(b"\xff\x01",0,2,1,0)]]
EX += [(A(b"a|b|c",0,[0,2,1]), bytes([0,1,2,0,0,0,0,2])),(A(b"a|b|c",0,[4,1,5]), bytes([0,0,3,1,0,0,0,2]))]
EX += [(A(c, h, cls), bytes(r)) for c, h, cls, r in [   # step D4
 (b"a",0,[0],[0,2,0,0,0,0,255,255]),(b"a",1,[0],[0,0,3,1,0,0,255,255]),(b"a|b",1,[3,1],[0,0,3,1,0,0,255,255]),(b"a|b|c",1,[3,5,5],[0,0,3,1,0,0,0,1]),
 (b"a\0",1,[5],[0,0,3,1,3,12,255,255]),(b"\xff",1,[],[0,0,3,1,1,0,255,255]),(b"\x0b",1,[5],[0,0,3,1,2,0,255,255]),(b"2>/dev/null",1,[],[0,0,3,1,4,0,255,255]),(b"a",1,[],[5])]]
allok = True
res, rc, err = run([b for b, _ in EX])
bad = [(b, e, r) for (b, e), r in zip(EX, res) if e != r]
print("examples   %6d cases %6d mismatches" % (len(EX), len(bad)), "PASS" if not bad and len(res) == len(EX) else "FAIL"); allok &= not bad and len(res) == len(EX)
allok &= check("examples2", [b for b, _ in EX])
# ---------- random generators ----------
R = rnd.choice
UT = ["/", "/", "a", "b", "A", ".", "..", "x", "\n", "*", "é", "É", "K", "k", "İ", "i", "\U0001f600", "\U00010400", "Σ", "?", "~", "dev", "null"]
def path():
    s = "/" + "".join(R(UT) if rnd.random() < .9 else R(["/../", "/./", "//"]) for _ in range(rnd.randrange(0, 14)))
    if rnd.random() < .8: s = s.replace("*", "").replace("?", "")
    b = s.encode()
    if rnd.random() < .04: b = b[1:]
    if rnd.random() < .06: k = rnd.randrange(len(b) + 1); b = b[:k] + bytes([rnd.randrange(256)]) + b[k:]
    return b
def gl():
    s = "".join(R(["*", "**", "**", "?", "/", "/"] + UT) for _ in range(rnd.randrange(0, 9)))
    if rnd.random() < .5: s = "/" + s
    b = s.encode()
    return b + b"\xff" if rnd.random() < .002 else b
def around(p):
    """a glob derived from the path so that matches are frequent"""
    s = dec(p)
    if s is None: return gl()
    out = ""
    for ch in s:
        r = rnd.random()
        out += R(["?", "*", "**"]) if r < .15 else ch.swapcase() if r < .3 and len(ch.swapcase()) == 1 else ch
    if rnd.random() < .5: out = out.rstrip("/\n") + R(["/**", "/**", "/**", "/***", "/****", "/**/**", "/*", "/**\n"])
    return out.encode()
def pathcase():
    p = path(); g = lambda: around(p) if rnd.random() < .4 else gl()
    ls = [[g() for _ in range(rnd.choice([0, 0, 1, 1, 2, 3]))] for _ in range(6)]
    ls[1] = [bytes(x for x in R([p.lower(), gl(), b"/a/b"]) if 32 <= x < 127 and not 65 <= x <= 90) for _ in range(rnd.choice([0, 1, 2]))]
    if rnd.random() < .01: ls[1].append(R([b"A", b"\x1f", b"\x7f", b"~ @[`"]))
    return P(p, ls)
CT = [b" ", b" ", b"\t", b"a", b"b", b"1", b"2", b"'", b'"', b'"', b"\\", b"|", b"|", b">", b">/dev/null", b"2>/dev/null", b">>/dev/null ", b"&>/dev/null", b"&>> /dev/null", b">&1", b">&", b"&", b"=", b"~", b"#", b"*", b";", b"$", b"`", b"\n", b"\xff", b"\0", b"\xc2\x85", b"(", b"{", b"[", b"]", b"?", b"!", b"/dev/null", b"\r", b"\x01", b"\x08", b"\x0b", b"\x0c", b"\x0e", b"\x1f", b"\x7f", b"\x80"]
W = [34, 30, 6, 40, 30, 10, 10, 6, 6, 6, 4, 14, 14, 3, 4, 8, 5, 5, 3, 5, 1, 2, 4, 2, 5, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1, 1, 2, 1, 2, 1] + [.3] * 9
def cmd(): return b"".join(rnd.choices(CT, W, k=rnd.randrange(0, 16)))
def aggcase():
    c = cmd() if rnd.random() < .5 else R([b"", b" ", b"\xe2\x80\x83 ", b"\xe2\x80\x8b", b"\xc2\xa0", b"x", b"a|b", b"a|b|c", b"a | b 2>/dev/null| c|d", b"a|b|c|d|e|f"])
    try: n = len(lex(c))
    except E: n = 2
    if rnd.random() < .05: n += 1
    return A(c, R([0, 1]), rnd.choices([0, 1, 2, 3, 4, 5], [12, 4, 4, 1, 1, 1], k=n))
def mut(b):
    b = bytearray(b)
    for _ in range(rnd.randrange(1, 4)):
        r = rnd.random(); i = rnd.randrange(len(b)) if b else 0
        if r < .4 and b: b[i] = rnd.randrange(256)
        elif r < .7: b.insert(i, R([0, 0, 1, 255, 5, 6]))
        elif len(b) > 1: del b[i]
    return bytes(b)
allok &= check("path", [pathcase() for _ in range(N)])
allok &= check("lex", [L(cmd()) for _ in range(N)])
allok &= check("ctrl", [L(a + bytes([b]) + z) for b in range(256) for a in (b"", b"a", b"'", b'"', b'"\\', b"'a'", b"* ", b"a|", b">", b"a >/dev/null", b">&1", b"&>") for z in (b"", b"b", b"'", b'"', b"|b")])
allok &= check("agg", [aggcase() for _ in range(N)])
allok &= check("mutated", [mut(R([pathcase, lambda: L(cmd()), aggcase])()) for _ in range(N)])
allok &= check("rawbytes", [bytes([R([1, 2, 3, 3, 0, 4, 255])]) + rnd.randbytes(rnd.randrange(0, 12)) for _ in range(N)])
def utf(): 
    t = R([b"\xc0\x80", b"\xc1\xbf", b"\xc2\x80", b"\xdf\xbf", b"\xe0\x9f\xbf", b"\xe0\xa0\x80", b"\xed\x9f\xbf", b"\xed\xa0\x80", b"\xee\x80\x80", b"\xef\xbf\xbf", b"\xf0\x8f\xbf\xbf", b"\xf0\x90\x80\x80", b"\xf4\x8f\xbf\xbf", b"\xf4\x90\x80\x80", b"\xf5\x80\x80\x80", b"\x80", b"\xc2", b"\xe1\x80", b"\xf1\x80\x80"])
    t = bytearray(t)
    if rnd.random() < .5: t[rnd.randrange(len(t))] = rnd.randrange(256)
    return bytes(t)
allok &= check("utf8", [P(b"/" + utf() + R([b"", b"z"]), [[], [], [], [], [b"/?"], []]) for _ in range(N)] + [A(b"x" + utf(), 0, [0]) for _ in range(N)])
allok &= check("fold", [P(b"/" + chr(u).encode(), [[], [], [], [], [b"/" + chr(R([LOW.get(u, u), u, u ^ 1, u + 1]) if not 0xD7FF <= u <= 0xDFFF else u).encode("utf-8", "replace")], []]) for u in range(1, 0xFFFF) if not 0xD800 <= u <= 0xDFFF and not 0xD800 <= u + 1 <= 0xDFFF and u not in (0x2A, 0x2F, 0x3F, 0x5B, 0x5D, 0x2E)])
# ---------- caps ----------
e6 = [[]] * 6
def G2(n, l=1): return [[b"g" * l] * n] + [[]] * 5
caps = [P(b"/" + b"a" * n, e6) for n in (4095, 4096)] + [P(b"/", G2(n)) for n in (256, 257)] + [P(b"/", G2(1, n)) for n in (256, 257)]
caps += [P(b"/", [[], [b"s"] * n, [], [], [], []]) for n in (32, 33)] + [P(b"/", [[], [b"s" * n], [], [], [], []]) for n in (256, 257)]
caps += [P(b"/", [[b"g"] * 52] * 1 + [[]] + [[b"g"] * 51] * k + [[b"h"] * 51] * (4 - k)) for k in range(5)] + [P(b"/", [[b"g"] * 53] + [[]] + [[b"g"] * 51] * 4)]
caps += [L(b"a" * n) for n in (24576, 24577)] + [L(b"|".join([b"a"] * n)) for n in (64, 65)] + [L(b" ".join([b"a"] * n)) for n in (512, 513)]
caps += [A(b"|".join([b"a"] * n), 0, [0] * m) for n in (63, 64, 65) for m in (63, 64, 65)] + [A(b"a" * n, 0, [0]) for n in (24576, 24577)]
caps += [L(b"a" * 60000), P(b"/" * 60000, e6), b"\1" * 65536, b"\1" + bts(b"/") + struct.pack(">H", 32764) + b"\0" * (65536 - 6), b"\4" * 65536]
allok &= check("caps", caps)
# ---------- latency: worst shapes ----------
big = [("stars", P(b"/" + b"a" * 4095, [[b"**a" * 78 + b"b"] * 254, [], [], [], [], []])),
       ("star1", P(b"/" + b"a" * 4095, [[b"/" + b"*a" * 117 + b"b"] * 254, [], [], [], [], []])),
       ("literal", P(b"/" + b"a" * 4095, [[b"/" + b"a" * 200] * 254, [], [], [], [], []])),
       ("allow", P(b"/a/../" * 682, [[], [b"x"] * 32, [], [], [b"**?" * 77] * 254, []])),
       ("cjk", P(("/" + "".join(chr(0x4E00 + i) for i in range(1365))).encode(), [[("**" + "".join(chr(0x4E00 + (7 * i + j) % 1300) for i in range(75))).encode() for j in range(250)], [], [], [], [], []])),
       ("quoted", L(b"'" + b"a" * 24574 + b"'")), ("spaces", L(b"a" + b" " * 24575)), ("redirs", L(b"1>/dev/null " * 2048)), ("digits", L(b"1" * 24000)),
       ("aggr", A(b"\xe3\x80\x80" * 8192, 0, []))]
for name, b in big:
    t = time.time(); r, rc, err = run([b] * 5); dt = (time.time() - t) / 5
    good = rc == 0 and dt < 1 and all(x == r[0] for x in r) and len(r) == 5 and (name in ("stars", "star1", "allow", "cjk") or r[0] == ref(b))
    allok &= good; print("latency %-8s body=%5d %.1f ms/response %s" % (name, len(b), dt * 1000, "PASS" if good else "FAIL"))
# ---------- framing ----------
f = lambda b: struct.pack(">I", len(b)) + b
for name, raw, n, rc in [("empty", b"", 0, 0), ("header1", b"\0", 0, 2), ("header3", f(L(b"a")) + b"\0\0\0", 1, 2), ("zero", f(L(b"a")) + b"\0\0\0\0" + f(L(b"a")), 1, 2),
                         ("65537", b"\0\1\0\1" + b"\1" * 65537, 0, 2), ("huge", b"\xff\xff\xff\xff", 0, 2), ("short", f(L(b"a")) + b"\0\0\0\5\1\1", 1, 2), ("nobody", b"\0\0\0\5", 0, 2), ("two", f(L(b"a")) * 2, 2, 0)]:
    r, c, err = run(None, raw); good = len(r) == n and c == rc and not err; allok &= good
    print("framing %-8s responses=%d rc=%d %s" % (name, len(r), c, "PASS" if good else "FAIL"))
p = subprocess.Popen(["timeout", "20", BIN], stdin=subprocess.PIPE, stdout=subprocess.PIPE)   # W4: answered before the next read
for part in (f(L(b"a")), f(A(b"a|b", 0, [0, 0]))):
    for x in part: p.stdin.write(bytes([x])); p.stdin.flush()
    n = struct.unpack(">I", p.stdout.read(4))[0]; allok &= p.stdout.read(n) == ref(part[4:])
p.stdin.close(); allok &= p.wait() == 0
print("interactive byte-by-byte done")
print("ALL PASS" if allok else "SOME FAILED"); sys.exit(0 if allok else 1)
