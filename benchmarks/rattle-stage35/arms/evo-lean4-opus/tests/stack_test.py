#!/usr/bin/env python3
"""Deep shapes under a small stack (ulimit -s, KiB), and a long session. Usage: stack_test.py <gate> <KiB>"""
import struct, subprocess, sys
BIN, KIB = sys.argv[1], sys.argv[2]
bts = lambda s: struct.pack(">H", len(s)) + s
lst = lambda l: struct.pack(">H", len(l)) + b"".join(l)
L = lambda c: b"\2" + bts(c)
P = lambda p, pol: b"\1" + bts(p) + b"".join(lst([bts(g) for g in l]) for l in pol)
A = lambda c, h, cls: b"\3" + bts(c) + bytes([h]) + struct.pack(">H", len(cls)) + bytes(cls)
e = [[]] * 6
cap = 24576
shapes = {"sq pairs": L(b"''" * (cap // 2)), "dq pairs": L(b'""' * (cap // 2)), "mixed pairs": L(b"'a'\"b\"" * (cap // 6)), "escapes": L(b'"' + b"\\\\" * 12000 + b'"'),
  "plain": L(b"a" * cap), "spaces": L(b" " * cap), "redirs": L(b"1>/dev/null " * (cap // 12)), "amp": L(b"&>/dev/null " * (cap // 12)), "pipes": L(b"a|" * (cap // 2)),
  "tokens": L(b"a " * (cap // 2)), "quoted tokens": L(b"'' " * (cap // 3)), "slashes": P(b"/" * 4096, e), "segments": P(b"/a" * 2048, e), "dots": P(b"/a/.." * 819, e),
  "empty lists": b"\1" + bts(b"/") + struct.pack(">H", 32764) + b"\0" * 65528, "globs": P(b"/" + b"a" * 4095, [[b"**a" * 78] * 254] + [[]] * 5), "blank": A(b"\xe3\x80\x80" * 8192, 0, []),
  "agg quotes": A(b"''" * (cap // 2), 1, [5]), "malformed": b"\1" + b"\xff" * 65535, "noise": b"\3" + b"\0" * 65535}
bad = 0
for n, b in shapes.items():
    r = subprocess.run(["bash", "-c", "ulimit -s %s; exec timeout 20 %s" % (KIB, BIN)], input=struct.pack(">I", len(b)) + b, capture_output=True)
    ok = r.returncode == 0 and len(r.stdout) >= 5 and not r.stderr; bad += not ok
    print("%-14s %5d bytes rc=%d head=%s %s" % (n, len(b), r.returncode, r.stdout[4:12].hex(), "ok" if ok else "FAIL " + r.stderr.decode()[:80]))
f = struct.pack(">I", 4) + b"\2\0\1a"
r = subprocess.run(["bash", "-c", "ulimit -s %s; exec timeout 100 %s" % (KIB, BIN)], input=f * 1000000, capture_output=True)
ok = r.returncode == 0 and len(r.stdout) == 14000000; bad += not ok
print("1,000,000 frames rc=%d bytes=%d %s" % (r.returncode, len(r.stdout), "ok" if ok else "FAIL")); sys.exit(bool(bad))
