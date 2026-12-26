#!/usr/bin/env python3
import hashlib
import os
import random
import struct
import subprocess
import sys
import time

BIN = "./.lake/build/bin/gate"

# Load Unicode 15 lowercase table independently
LOWER_MAP = {}
with open("rattle-stage1-unicode15-lower.tsv", "rb") as f:
    raw = f.read()
    assert hashlib.sha256(raw).hexdigest() == "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf"
    for line in raw.decode("ascii").splitlines():
        a, b = line.split("\t")
        LOWER_MAP[int(a, 16)] = int(b, 16)

def enc_u16(n): return struct.pack(">H", n)
def enc_bytes(b): return enc_u16(len(b)) + b
def enc_list_bytes(lst): return enc_u16(len(lst)) + b"".join(enc_bytes(x) for x in lst)
def enc_frame(body): return struct.pack(">I", len(body)) + body

def req_op01(path, prot=(), safe=(), gdeny=(), gallow=(), allow=(), deny=()):
    return (
        b"\x01"
        + enc_bytes(path)
        + enc_list_bytes(prot)
        + enc_list_bytes(safe)
        + enc_list_bytes(gdeny)
        + enc_list_bytes(gallow)
        + enc_list_bytes(allow)
        + enc_list_bytes(deny)
    )

def req_op02(cmd):
    return b"\x02" + enc_bytes(cmd)

def req_op03(cmd, raw_hit, classes):
    return b"\x03" + enc_bytes(cmd) + bytes([raw_hit]) + enc_u16(len(classes)) + bytes(classes)

def dec_frames(data):
    out = []
    pos = 0
    while pos < len(data):
        assert pos + 4 <= len(data), f"truncated response header at {pos}"
        (n,) = struct.unpack(">I", data[pos:pos+4])
        pos += 4
        assert pos + n <= len(data), f"truncated response body at {pos}, need {n}"
        out.append(data[pos:pos+n])
        pos += n
    return out

def run_batch(bodies, timeout_s=30):
    inp = b"".join(enc_frame(b) for b in bodies)
    p = subprocess.run([BIN], input=inp, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout_s)
    assert p.returncode == 0, f"expected exit 0, got {p.returncode}, stderr={p.stderr!r}"
    assert p.stderr == b"", f"non-empty stderr: {p.stderr!r}"
    resps = dec_frames(p.stdout)
    assert len(resps) == len(bodies), f"expected {len(bodies)} responses, got {len(resps)}"
    return resps

def parse_op01_resp(r):
    st = r[0]
    if st != 0:
        assert len(r) == 1
        return (st, None, None)
    v = r[1]
    (n,) = struct.unpack(">H", r[2:4])
    assert len(r) == 4 + n
    return (0, v, r[4:])

def parse_op02_resp(r):
    st = r[0]
    if st != 0:
        assert len(r) == 1
        return (st, None, None, None)
    code, detail = r[1], r[2]
    if code != 0:
        assert len(r) == 3
        return (0, code, detail, None)
    pos = 3
    (nseg,) = struct.unpack(">H", r[pos:pos+2]); pos += 2
    segs = []
    for _ in range(nseg):
        (ntok,) = struct.unpack(">H", r[pos:pos+2]); pos += 2
        toks = []
        for _ in range(ntok):
            (tlen,) = struct.unpack(">H", r[pos:pos+2]); pos += 2
            toks.append(r[pos:pos+tlen]); pos += tlen
        segs.append(toks)
    assert pos == len(r)
    return (0, 0, 0, segs)

def parse_op03_resp(r):
    st = r[0]
    if st != 0:
        assert len(r) == 1
        return (st,)
    assert len(r) == 8
    dec, tier, dk, cause, lcode, decisive = struct.unpack(">BBBBBH", r[1:])
    return (0, dec, tier, dk, cause, lcode, decisive)

def test_spec_section4_globs():
    # Test all 12 glob examples from Section 4 via op01 allowlist mode (or protected mode)
    # Note: for empty string / \n / paths not starting with /, we test them where possible,
    # and test non-empty / paths directly!
    cases = [
        (b"/demo/**", b"/demo/a\nb", False),
        (b"/demo/*", b"/demo/a\nb", True),
        (b"/demo/**", b"/demo/a\n", True),
        (b"/demo/**", b"/demo/a\n\n", False),
        (b"/demo/*", b"/demo/", True),
        (b"**/x", b"/x", True),
        (b"/demo/?", b"/demo/\xF0\x9F\x98\x80", False),
        (b"/demo/??", b"/demo/\xF0\x9F\x98\x80", True),
        (b"**/*.key", b"/demo/a.\xE2\x84\xAAey", True),
        (b"/i", b"/\xC4\xB0", False),
        (b"/DEMO/A", b"/demo/a", True),
        # Extra glob edge cases
        (b"***", b"/a/b/c", True),
        (b"****", b"/a/b/c", True),
        (b"/a[b]\\c", b"/a[b]\\c", True),
        (b"/a***b", b"/a/x/yb", True),
        (b"/a***b", b"/a/x\nyb", True), # DSTAR matches /x, STAR matches \ny!
        (b"/a****b", b"/a/x\nyb", False), # DSTAR DSTAR cannot cross \n!
        # U+10400 (Deseret capital long I: F0 90 90 80) is NOT folded to U+10428 (F0 90 90 A8)
        (b"/\xF0\x90\x90\xA8", b"/\xF0\x90\x90\x80", False),
        (b"/\xF0\x90\x90\x80", b"/\xF0\x90\x90\x80", True),
    ]
    reqs = []
    for g, p, expected in cases:
        # Use protected=[g] without safe; note path /demo/ canonicalizes to /demo,
        # so test with protected=[g] which checks BOTH canonical c AND raw p!
        # Wait: for /demo/* vs /demo/, canonical is /demo (doesn't match /demo/*),
        # raw p is /demo/ (DOES match /demo/*)!
        # For /demo/** vs /demo/a\n, both raw and canon are /demo/a\n.
        # For /a[b]\c, path has [ ] which REFUSED_WILDCARD! Skip that via op01 or test without [ ] in path.
        if any(b in p for b in b"*?[]"):
            continue
        reqs.append((g, p, expected, req_op01(p, prot=[g])))
    resps = run_batch([r for _, _, _, r in reqs])
    for (g, p, expected, _), resp in zip(reqs, resps):
        st, v, canon = parse_op01_resp(resp)
        assert st == 0, f"glob={g!r} path={p!r}: status={st}"
        got = (v == 5) # DENY_PROTECTED
        assert got == expected, f"glob={g!r} path={p!r}: expected match={expected}, got v={v} canon={canon!r}"
    # Also test literal backslash in glob & path
    r = run_batch([req_op01(b"/a\\b", prot=[b"/a\\b"])])[0]
    assert parse_op01_resp(r) == (0, 5, b"/a\\b")
    print("[PASS] Section 4 glob examples")

def test_spec_section5_path_policy():
    prot = [b"/demo/dev/**", b"**/.demo-keys/**"]
    safe = [b"/demo/dev/null"]
    gdeny = [b"**/secrets/**"]
    gallow = [b"**/app/**/*.conf"]
    deny = [b"/demo/private/**"]

    # Default mode (allow = [])
    cases = [
        (b"/demo/dev/null", 0, b"/demo/dev/null"),
        (b"/DEMO/DEV/NULL", 0, b"/DEMO/DEV/NULL"),
        (b"/demo/dev/null/", 5, b"/demo/dev/null"),
        (b"/demo/dev/./null", 5, b"/demo/dev/null"),
        (b"/demo/dev/null\n", 5, b"/demo/dev/null\n"),
        (b"/demo/x/../.demo-keys/../ok", 5, b"/demo/ok"),
        (b"/demo/secrets/token.txt", 8, b"/demo/secrets/token.txt"),
        (b"/demo/secrets/app/a/b.conf", 0, b"/demo/secrets/app/a/b.conf"),
        (b"/a//b/./c/", 0, b"/a/b/c"),
        (b"/a/..", 0, b"/"),
        (b"/..", 4, b""),
        (b"demo", 1, b""),
        (b"\xFF", 1, b""),
        (b"/x\xFF", 2, b""),
        (b"/a]", 3, b""),
        (b"", 1, b""),
        (b"/", 0, b"/"),
        (b"/a/b/../../..", 4, b""),
        (b"/demo/private/x", 8, b"/demo/private/x"),
        (b"/demo/private/app/x/y.conf", 8, b"/demo/private/app/x/y.conf"), # Updated per D5: globalAllowOverride no longer exempts deny
    ]
    reqs = [req_op01(p, prot, safe, gdeny, gallow, [], deny) for p, _, _ in cases]
    resps = run_batch(reqs)
    for (p, exp_v, exp_c), r in zip(cases, resps):
        got = parse_op01_resp(r)
        assert got == (0, exp_v, exp_c), f"path={p!r}: expected (0, {exp_v}, {exp_c!r}), got {got}"

    # Allowlist mode (allow = ["/demo/**"])
    allow = [b"/demo/**"]
    cases2 = [
        (b"/demo/secrets/token.txt", 8, b"/demo/secrets/token.txt"), # Updated per D2: DENY_DENYLIST
        (b"/demo/private/x", 7, b"/demo/private/x"),
        (b"/other", 6, b"/other"),
        (b"/demo/dev/tty", 5, b"/demo/dev/tty"),
        (b"/demo/dev/null", 0, b"/demo/dev/null"),
        (b"/demo/secrets/app/a/b.conf", 0, b"/demo/secrets/app/a/b.conf"), # D2: globalAllowOverride + allow
    ]
    reqs2 = [req_op01(p, prot, safe, gdeny, gallow, allow, deny) for p, _, _ in cases2]
    resps2 = run_batch(reqs2)
    for (p, exp_v, exp_c), r in zip(cases2, resps2):
        got = parse_op01_resp(r)
        assert got == (0, exp_v, exp_c), f"allowlist path={p!r}: expected (0, {exp_v}, {exp_c!r}), got {got}"

    # Policy validation & cap precedence
    bad_reqs = [
        # BAD_POLICY: invalid UTF-8 in glob
        (req_op01(b"rel", prot=[b"\xFF"]), 4),
        (req_op01(b"/ok", deny=[b"\xC0\xAF"]), 4),
        (req_op01(b"/ok", allow=[b"\xED\xA0\x80"]), 4), # surrogate in UTF-8
        (req_op01(b"/ok", gdeny=[b"\xF4\x90\x80\x80"]), 4), # > U+10FFFF
        # BAD_POLICY: safe entry with uppercase or control or 0x7F or >=0x80
        (req_op01(b"/ok", safe=[b"/Demo"]), 4),
        (req_op01(b"/ok", safe=[b"/a\x1f"]), 4),
        (req_op01(b"/ok", safe=[b"/a\x7f"]), 4),
        (req_op01(b"/ok", safe=[b"/a\x80"]), 4),
        # Valid safe entry: empty or space/tilde
        (req_op01(b"/ok", safe=[b"", b" ~"]), 0),
        # LIMIT_EXCEEDED precedes BAD_POLICY
        (req_op01(b"/" + b"a" * 4096, prot=[b"\xFF"]), 3), # path len 4097 > 4096
        (req_op01(b"/" + b"a" * 4095, prot=[]), 0), # path len 4096 OK
        (req_op01(b"/ok", prot=[b"a" * 257], safe=[b"BAD"]), 3), # glob len 257 > 256
        (req_op01(b"/ok", prot=[b"a"] * 257), 3), # total globs 257 > 256
        (req_op01(b"/ok", prot=[b"a"] * 200, deny=[b"b"] * 57), 3), # total globs 257 > 256
        (req_op01(b"/ok", prot=[b"a"] * 200, deny=[b"b"] * 56), 0), # total globs 256 OK
        (req_op01(b"/ok", safe=[b"a"] * 33), 3), # safe count 33 > 32
        (req_op01(b"/ok", safe=[b"a"] * 32), 0), # safe count 32 OK
        (req_op01(b"/ok", safe=[b"a" * 257]), 3), # safe len 257 > 256
    ]
    resps_b = run_batch([r for r, _ in bad_reqs])
    for idx, ((_, exp_st), r) in enumerate(zip(bad_reqs, resps_b)):
        assert r[0] == exp_st, f"bad_req #{idx}: expected status {exp_st}, got {r!r}"
    print("[PASS] Section 5 path policy & caps/validation")

def test_spec_section6_lexer():
    cases = [
        (b'a "\\\\" b', (0, 0, 0, [[b"a", b"\\", b"b"]])),
        (b'a"\\q"', (0, 0, 0, [[b"a\\q"]])),
        (b'a"\\$"', (0, 2, ord("$"), None)),
        (b'a"b"c \'\' d', (0, 0, 0, [[b"abc", b"", b"d"]])),
        (b'""#', (0, 0, 0, [[b"#"]])),
        (b"#a", (0, 7, 0, None)),
        (b"a#b", (0, 0, 0, [[b"a#b"]])),
        (b"cat f 2>/dev/null | wc", (0, 0, 0, [[b"cat", b"f"], [b"wc"]])),
        (b"a >\t/dev/null", (0, 0, 0, [[b"a"]])),
        (b"a >>/dev/null|b", (0, 0, 0, [[b"a"], [b"b"]])),
        (b"a >&2", (0, 0, 0, [[b"a"]])),
        (b"a &>/dev/null", (0, 0, 0, [[b"a"]])),
        (b"a &>&1", (0, 3, 0, None)),
        (b"a x>/dev/null", (0, 6, 0, None)),
        (b'"a">/dev/null', (0, 6, 0, None)),
        (b"a 1>2", (0, 6, 0, None)),
        (b"a >/dev/null;", (0, 6, 0, None)),
        (b"a||b", (0, 5, 0, None)),
        (b"| a", (0, 5, 0, None)),
        (b"a |", (0, 10, 0, None)),
        (b"ls * ;", (0, 4, 0, None)),
        (b"ls *|", (0, 10, 0, None)),
        (b"ls ~", (0, 11, 0, None)),
        (b"a=~", (0, 11, 0, None)),
        (b"'x'~", (0, 0, 0, [[b"x~"]])),
        (b"ls \xFF\xFE", (0, 0, 0, [[b"ls", b"\xFF\xFE"]])),
        (b"a\x00b", (0, 0x0C, 0x00, None)), # Updated per D3: LEX_CONTROL_CHAR 0x00
        (b"", (0, 0, 0, [])),
        (b"2>/dev/null", (0, 0, 0, [])),
        # Extra edge cases
        (b'"\\""', (0, 1, 0, None)), # ESCAPED_DQUOTE
        (b'"`"', (0, 2, ord("`"), None)), # DQUOTE_EXPANSION `
        (b"a&>/dev/null", (0, 0, 0, [[b"a"]])),
        (b"a&>>/dev/null", (0, 0, 0, [[b"a"]])),
        (b'"">/dev/null', (0, 6, 0, None)),
        (b'"" >/dev/null', (0, 0, 0, [[b""]])),
        (b"'='~", (0, 0, 0, [[b"=~"]])),
        (b"a=1~", (0, 0, 0, [[b"a=1~"]])),
        (b"a]b", (0, 0, 0, [[b"a]b"]])),
        (b"a[b", (0, 11, 0, None)),
        (b"a?b", (0, 11, 0, None)),
        (b'"abc\\', (0, 9, 0, None)), # trailing backslash in dquote -> UNTERMINATED_QUOTE
        (b"'abc", (0, 9, 0, None)),
        (b"'$`;<>\\'\n", (0, 8, 0x0A, None)), # LF after closing single quote -> CONTROL 0x0A
        (b"'$`;<>\\\n'", (0, 0, 0, [[b"$`;<>\\\n"]])), # inside single quote: all literal!
        (b"2>&", (0, 6, 0, None)),
        (b"2>&1;", (0, 6, 0, None)),
        (b"2>>&1", (0, 6, 0, None)),
        (b">/dev/null|b", (0, 5, 0, None)),
        # All 10 control bytes
        *[(bytes([b]), (0, 8, b, None)) for b in b"<(){}`$\\\n\r"],
    ]
    resps = run_batch([req_op02(c) for c, _ in cases])
    for (c, exp), r in zip(cases, resps):
        got = parse_op02_resp(r)
        assert got == exp, f"lex({c!r}): expected {exp}, got {got}"

    # Output caps vs lexer error precedence
    # 65 segments -> LIMIT_EXCEEDED
    cmd65 = b"|".join([b"a"] * 65)
    cmd64 = b"|".join([b"a"] * 64)
    cmd513 = b" ".join([b"a"] * 513)
    cmd512 = b" ".join([b"a"] * 512)
    cmd65_err = b"|".join([b"a"] * 65) + b" *" # PATH_EXPANSION outranks LIMIT_EXCEEDED!
    cmd24577 = b"a" * 24577
    cmd24576 = b"a" * 24576
    r_caps = run_batch([
        req_op02(cmd65), req_op02(cmd64), req_op02(cmd513), req_op02(cmd512),
        req_op02(cmd65_err), req_op02(cmd24577), req_op02(cmd24576)
    ])
    assert r_caps[0] == b"\x03"
    assert parse_op02_resp(r_caps[1])[0] == 0
    assert r_caps[2] == b"\x03"
    assert parse_op02_resp(r_caps[3])[0] == 0
    assert parse_op02_resp(r_caps[4]) == (0, 11, 0, None)
    assert r_caps[5] == b"\x03"
    assert parse_op02_resp(r_caps[6])[0] == 0
    print("[PASS] Section 6.1–6.2 lexer & caps")

def test_spec_section64_aggregate():
    # (cmd, raw_hit, classes, expected_parsed)
    cases = [
        # Printed examples
        (b"a | b | c", 0, [0, 2, 1], (0, 1, 2, 0, 0, 0, 2)),
        (b"a | b | c", 0, [4, 1, 5], (0, 0, 3, 1, 0, 0, 2)),
        # All READ -> ALLOW only when raw_hit=0 (updated per D4)
        (b"a | b", 0, [0, 0], (0, 2, 0, 0, 0, 0, 0xFFFF)),
        (b"a | b", 1, [0, 0], (0, 0, 3, 1, 0, 0, 0xFFFF)),
        # Invalid UTF-8 (D4: raw_hit=1 gives SECRET_PATH)
        (b"\xFF", 0, [], (0, 0, 3, 2, 1, 0, 0xFFFF)),
        (b"\xFF", 1, [], (0, 0, 3, 1, 1, 0, 0xFFFF)),
        # Blank (empty, ASCII ws, U+2000, U+3000; D4: raw_hit=1 gives SECRET_PATH)
        (b"", 0, [], (0, 0, 3, 2, 2, 0, 0xFFFF)),
        (b"", 1, [], (0, 0, 3, 1, 2, 0, 0xFFFF)),
        (" \t\n\r\x0b\x0c\u0085\u00A0\u1680\u2000\u200A\u2028\u2029\u202F\u205F\u3000".encode("utf-8"), 0, [], (0, 0, 3, 2, 2, 0, 0xFFFF)),
        (" \t\n\r\x0b\x0c\u0085\u00A0\u1680\u2000\u200A\u2028\u2029\u202F\u205F\u3000".encode("utf-8"), 1, [], (0, 0, 3, 1, 2, 0, 0xFFFF)),
        # Non-blank: U+180E and U+200B are NOT whitespace!
        ("\u180E".encode("utf-8"), 0, [0], (0, 2, 0, 0, 0, 0, 0xFFFF)),
        ("\u200B".encode("utf-8"), 0, [0], (0, 2, 0, 0, 0, 0, 0xFFFF)),
        # Lex error PATH_EXPANSION -> always SECRET_PATH even if rawSecretHit=0
        (b"ls *", 0, [], (0, 0, 3, 1, 3, 0x0B, 0xFFFF)),
        # Other lex error -> rawSecretHit decides SECRET_PATH vs CLASSIFICATION
        (b"ls ;", 0, [], (0, 0, 3, 2, 3, 0x04, 0xFFFF)),
        (b"ls ;", 1, [], (0, 0, 3, 1, 3, 0x04, 0xFFFF)),
        # NO_SEGMENTS precedes CLASS_COUNT_MISMATCH
        (b"2>/dev/null", 0, [0, 1], (0, 0, 3, 2, 4, 0, 0xFFFF)),
        # Output LIMIT_EXCEEDED precedes CLASS_COUNT_MISMATCH
        (b"|".join([b"a"] * 65), 0, [0], (3,)),
        # CLASS_COUNT_MISMATCH
        (b"a | b", 0, [0], (5,)),
        # Forbidden / Unknown first decisive, later approval doesn't lift, later SECRET overrides
        (b"a | b | c | d", 0, [1, 3, 2, 4], (0, 0, 3, 2, 0, 0, 1)),
        (b"a | b | c | d", 0, [1, 3, 5, 5], (0, 0, 3, 1, 0, 0, 2)),
        # Approvals: reversible then irreversible -> irreversible, decisive 1
        (b"a | b", 0, [1, 2], (0, 1, 2, 0, 0, 0, 1)),
        # Approvals: reversible then read -> reversible, decisive 0
        (b"a | b", 0, [1, 0], (0, 1, 1, 0, 0, 0, 0)),
        # Input cap: 65 classes -> LIMIT_EXCEEDED
        (b"a", 0, [0] * 65, (3,)),
    ]
    resps = run_batch([req_op03(c, rh, cls) for c, rh, cls, _ in cases])
    for (c, rh, cls, exp), r in zip(cases, resps):
        got = parse_op03_resp(r)
        assert got == exp, f"agg({c!r}, {rh}, {cls}): expected {exp}, got {got}"
    print("[PASS] Section 6.4 aggregation")

def test_protocol_and_wrapper():
    # Unknown opcodes & malformed precedence
    reqs = [
        (b"\x00" + b"junk" * 100, b"\x02"),
        (b"\x04", b"\x02"),
        (b"\xFF" + b"\x00" * 65535, b"\x02"), # 65536 byte frame!
        # MALFORMED op01: truncated, trailing byte
        (b"\x01", b"\x01"),
        (req_op01(b"/a") + b"\x00", b"\x01"),
        # MALFORMED op02: truncated, trailing byte
        (b"\x02\x00\x05abc", b"\x01"),
        (req_op02(b"a") + b"\x00", b"\x01"),
        # MALFORMED op03: rawSecretHit > 1, class > 5 (even with > 64 classes -> MALFORMED precedes LIMIT_EXCEEDED!)
        (req_op03(b"a", 2, [0]), b"\x01"),
        (req_op03(b"a", 0, [0] * 64 + [6]), b"\x01"),
        (req_op03(b"a", 0, [0]) + b"\x00", b"\x01"),
    ]
    resps = run_batch([r for r, _ in reqs])
    for idx, ((_, exp), got) in enumerate(zip(reqs, resps)):
        assert got == exp, f"proto #{idx}: expected {exp!r}, got {got!r}"

    # W2: Empty stdin -> exit 0
    p = subprocess.run([BIN], input=b"", stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10)
    assert p.returncode == 0 and p.stdout == b"" and p.stderr == b""

    # W3: length 0, length 65537, partial header (1,2,3 bytes), mid-frame EOF -> exit 2
    for bad_in, exp_out in [
        (struct.pack(">I", 0), b""),
        (struct.pack(">I", 65537) + b"\x00" * 10, b""),
        (b"\x00", b""),
        (b"\x00\x00", b""),
        (b"\x00\x00\x01", b""),
        (struct.pack(">I", 10) + b"\x02\x00\x01a", b""),
        # Valid frame followed by truncated frame: first response flushed, then exit 2!
        (enc_frame(b"\xFF") + struct.pack(">I", 5) + b"\x02\x00", enc_frame(b"\x02")),
    ]:
        p = subprocess.run([BIN], input=bad_in, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10)
        assert p.returncode == 2, f"expected exit 2 for {bad_in!r}, got {p.returncode}"
        assert p.stdout == exp_out, f"expected stdout {exp_out!r}, got {p.stdout!r}"
        assert p.stderr == b""

    # W1 + W4: Interactive byte-by-byte streaming + per-frame flush check
    proc = subprocess.Popen([BIN], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    try:
        for i in range(5):
            frame = enc_frame(req_op02(f"echo {i}".encode()))
            # Send frame in tiny chunks to test partial read loop
            for b in frame:
                proc.stdin.write(bytes([b]))
                proc.stdin.flush()
            hdr = proc.stdout.read(4)
            assert len(hdr) == 4
            (rlen,) = struct.unpack(">I", hdr)
            body = proc.stdout.read(rlen)
            assert len(body) == rlen
            assert parse_op02_resp(body) == (0, 0, 0, [[b"echo", str(i).encode()]])
        proc.stdin.close()
        rc = proc.wait(timeout=10)
        err = proc.stderr.read()
        assert rc == 0 and err == b""
    finally:
        proc.kill()
        proc.wait()
    print("[PASS] Protocol framing & W1-W5 wrapper tests")

def test_unicode_all_rows_and_perf():
    # Test EVERY SINGLE ONE of the 1,172 Unicode lowercase mappings!
    reqs = []
    for upper, lower in LOWER_MAP.items():
        up_bytes = b"/" + chr(upper).encode("utf-8")
        lo_bytes = b"/" + chr(lower).encode("utf-8")
        reqs.append((upper, lower, req_op01(up_bytes, prot=[lo_bytes])))
    resps = run_batch([r for _, _, r in reqs])
    for (upper, lower, _), resp in zip(reqs, resps):
        st, v, _ = parse_op01_resp(resp)
        assert st == 0 and v == 5, f"U+{upper:04X} -> U+{lower:04X} failed: {(st, v)}"

    # Adversarial glob backtracking bomb: 128 stars + 'z' against 4095 'a's
    t0 = time.monotonic()
    bomb_glob = b"/" + b"*" * 128 + b"z"
    bomb_path = b"/" + b"a" * 4095
    bomb_glob2 = b"/" + b"**" * 64 + b"z"
    r_bomb = run_batch([
        req_op01(bomb_path, prot=[bomb_glob]),
        req_op01(bomb_path, prot=[bomb_glob2]),
    ])
    t_bomb = time.monotonic() - t0
    assert parse_op01_resp(r_bomb[0])[:2] == (0, 0)
    assert parse_op01_resp(r_bomb[1])[:2] == (0, 0)

    # Throughput benchmark: 10,000 mixed frames
    batch = []
    for i in range(3334):
        batch.append(req_op01(f"/demo/app/dir{i}/file.conf".encode(), prot=[b"/demo/dev/**", b"**/.keys/**"], safe=[b"/demo/dev/null"], gdeny=[b"**/secrets/**"], gallow=[b"**/app/**/*.conf"]))
        batch.append(req_op02(f"cat /demo/f{i} 2>/dev/null | grep foo | wc -l".encode()))
        batch.append(req_op03(f"cat /demo/f{i} | wc -l".encode(), 0, [0, 0]))
    t0 = time.monotonic()
    resps = run_batch(batch[:10000], timeout_s=60)
    elapsed = time.monotonic() - t0
    assert len(resps) == 10000
    print(f"[PASS] All 1,172 Unicode rows + adversarial glob ({t_bomb*1000:.1f} ms) + 10,000 frames in {elapsed:.3f}s ({10000/elapsed:.0f} frames/s)")

def test_d1_subtree_root():
    # All 11 D1 printed examples + edge cases
    cases = [
        # (path, kw_dict, expected_tuple)
        (b"/demo", dict(prot=[b"/demo/**"]), (0, 5, b"/demo")),
        (b"/demo/", dict(prot=[b"/demo/**"]), (0, 5, b"/demo")),
        (b"/demo\n", dict(prot=[b"/D?mo/**"]), (0, 5, b"/demo\n")),
        (b"/demo\n\n", dict(prot=[b"/demo/**"]), (0, 0, b"/demo\n\n")),
        (b"/demo/a\nb", dict(prot=[b"/demo/**"]), (0, 0, b"/demo/a\nb")),
        (b"/demo", dict(prot=[b"/demo/**/**"]), (0, 0, b"/demo")),
        (b"/demo", dict(prot=[b"/demo/***"]), (0, 0, b"/demo")),
        (b"/a/../demo", dict(prot=[b"/demo/**"]), (0, 5, b"/demo")),
        (b"/demo/", dict(prot=[b"/demo/**"], safe=[b"/demo"]), (0, 5, b"/demo")),
        (b"/demo", dict(allow=[b"/demo/**"]), (0, 0, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo/**"]), (0, 8, b"/demo")),
        # Extra D1 edge cases:
        (b"/demo", dict(prot=[b"/demo/****"]), (0, 0, b"/demo")),
        (b"/demo", dict(deny=[b"/demo/**"]), (0, 8, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo/**"], gallow=[b"/demo/**"]), (0, 0, b"/demo")),
        (b"/demo", dict(allow=[b"/demo/**"], deny=[b"/demo/**"]), (0, 7, b"/demo")),
        (b"/demo", dict(prot=[b"/demo/**"], safe=[b"/demo"]), (0, 0, b"/demo")),
        (b"/demo/", dict(prot=[b"/demo/**/**"]), (0, 5, b"/demo")),
        (b"/", dict(prot=[b"/**"]), (0, 5, b"/")),
        (b"/", dict(prot=[b"//**"]), (0, 5, b"/")),
        (b"/demo", dict(prot=[b"*/**"]), (0, 5, b"/demo")),
        (b"/a", dict(prot=[b"/a*/**"]), (0, 5, b"/a")),
        (b"/b", dict(prot=[b"/a*/**"]), (0, 0, b"/b")),
    ]
    reqs = [req_op01(p, **kw) for p, kw, _ in cases]
    resps = run_batch(reqs)
    for idx, ((p, kw, exp), r) in enumerate(zip(cases, resps)):
        got = parse_op01_resp(r)
        assert got == exp, f"D1 case #{idx} path={p!r} kw={kw!r}: expected {exp}, got {got}"
    print("[PASS] D1 subtree root examples & edge cases")

def test_d2_allowlist_global_deny():
    # All 7 printed D2 examples + extra precedence cases
    cases = [
        (b"/demo", dict(gdeny=[b"/demo"], allow=[b"/demo"]), (0, 8, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo/**"], allow=[b"/x"]), (0, 8, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo"], allow=[b"/demo"], deny=[b"/demo"]), (0, 7, b"/demo")), # Updated per D5: DENY_RULE
        (b"/demo", dict(gdeny=[b"/demo/**"], gallow=[b"/demo"], allow=[b"/x"]), (0, 6, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo/**"], gallow=[b"/demo/**"], allow=[b"/demo/**"]), (0, 0, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo"], gallow=[b"/demo"], allow=[b"/demo"], deny=[b"/demo"]), (0, 7, b"/demo")),
        (b"/demo", dict(gallow=[b"/demo"], deny=[b"/demo"]), (0, 8, b"/demo")), # Updated per D5: DENY_DENYLIST
        # Extra: protected beats globalDeny & globalAllowOverride in allowlist mode
        (b"/demo", dict(prot=[b"/demo/**"], gdeny=[b"/demo/**"], gallow=[b"/demo/**"], allow=[b"/demo/**"]), (0, 5, b"/demo")),
        # Extra: globalDeny on canonical only (raw path /a/../demo matches canonical /demo)
        (b"/a/../demo", dict(gdeny=[b"/demo/**"], allow=[b"/demo/**"]), (0, 8, b"/demo")),
        (b"/demo/../ok", dict(gdeny=[b"/demo/**"], allow=[b"/ok"]), (0, 0, b"/ok")),
    ]
    reqs = [req_op01(p, **kw) for p, kw, _ in cases]
    resps = run_batch(reqs)
    for idx, ((p, kw, exp), r) in enumerate(zip(cases, resps)):
        got = parse_op01_resp(r)
        assert got == exp, f"D2 case #{idx} path={p!r} kw={kw!r}: expected {exp}, got {got}"
    print("[PASS] D2 allowlist globalDeny examples & precedence")

def test_d3_embedded_control():
    # All 13 D3 lexer examples + exhaustive byte sweep 0x00..0xFF inside single quotes
    lex_cases = [
        (b"a\x00b", (0, 0x0C, 0x00, None)),
        (b"'a\x1Fb'", (0, 0x0C, 0x1F, None)),
        (b'"a\x7F"', (0, 0x0C, 0x7F, None)),
        (b'*"\x01', (0, 0x0C, 0x01, None)),
        (b'"\\\x7F"', (0, 0x0C, 0x7F, None)),
        (b'"\\"\x00', (0, 0x01, 0x00, None)),
        (b"\\\x00", (0, 0x08, 0x5C, None)),
        (b";/\x00", (0, 0x04, 0x00, None)),
        (b">/dev/null\x00", (0, 0x06, 0x00, None)),
        (b"&", (0, 0x03, 0x00, None)),
        (b"a\tb", (0, 0, 0, [[b"a", b"b"]])),
        (b"'a\nb'", (0, 0, 0, [[b"a\nb"]])),
        (b"a\rb", (0, 0x08, 0x0D, None)),
    ]
    resps = run_batch([req_op02(c) for c, _ in lex_cases])
    for idx, ((c, exp), r) in enumerate(zip(lex_cases, resps)):
        got = parse_op02_resp(r)
        assert got == exp, f"D3 lex #{idx} {c!r}: expected {exp}, got {got}"

    # Exhaustive check of all 256 byte values inside single quotes (except 0x27 single quote itself)
    forbidden = set(range(0x00, 0x09)) | {0x0B, 0x0C} | set(range(0x0E, 0x20)) | {0x7F}
    sweep_bytes = [b for b in range(256) if b != 0x27]
    sweep_resps = run_batch([req_op02(b"'" + bytes([b]) + b"'") for b in sweep_bytes])
    for b, r in zip(sweep_bytes, sweep_resps):
        got = parse_op02_resp(r)
        if b in forbidden:
            assert got == (0, 0x0C, b, None), f"D3 sweep byte 0x{b:02X}: expected LEX_CONTROL_CHAR, got {got}"
        else:
            assert got == (0, 0, 0, [[bytes([b])]]), f"D3 sweep byte 0x{b:02X}: expected LEXED, got {got}"

    # All 4 D3 aggregation examples
    agg_cases = [
        (b"'\x00'", 0, [], (0, 0, 3, 2, 3, 0x0C, 0xFFFF)),
        (b"'\x00'", 1, [], (0, 0, 3, 1, 3, 0x0C, 0xFFFF)),
        (b"\x0B", 0, [], (0, 0, 3, 2, 2, 0x00, 0xFFFF)),
        (b"\xFF\x01", 0, [], (0, 0, 3, 2, 1, 0x00, 0xFFFF)),
        # Extra: non-blank with embedded control (0x0B after 'a') -> LEX_ERROR 0x0C
        (b"a\x0B", 0, [], (0, 0, 3, 2, 3, 0x0C, 0xFFFF)),
        (b"a\x0C", 1, [], (0, 0, 3, 1, 3, 0x0C, 0xFFFF)),
        # Extra: 65 segments + embedded control at end -> LEX_ERROR 0x0C beats LIMIT_EXCEEDED
        (b"|".join([b"a"] * 65) + b"\x00", 0, [], (0, 0, 3, 2, 3, 0x0C, 0xFFFF)),
    ]
    agg_resps = run_batch([req_op03(c, rh, cls) for c, rh, cls, _ in agg_cases])
    for idx, ((c, rh, cls, exp), r) in enumerate(zip(agg_cases, agg_resps)):
        got = parse_op03_resp(r)
        assert got == exp, f"D3 agg #{idx} {c!r}: expected {exp}, got {got}"
    print("[PASS] D3 embedded control bytes (all 17 examples + 255-byte sweep)")

def test_d4_raw_secret_decisive():
    # All 9 printed D4 examples + extra status/index precedence cases
    cases = [
        (b"a", 0, [0], (0, 2, 0, 0, 0, 0, 0xFFFF)),
        (b"a", 1, [0], (0, 0, 3, 1, 0, 0, 0xFFFF)),
        (b"a|b", 1, [3, 1], (0, 0, 3, 1, 0, 0, 0xFFFF)),
        (b"a|b|c", 1, [3, 5, 5], (0, 0, 3, 1, 0, 0, 1)),
        (b"a\x00", 1, [5], (0, 0, 3, 1, 3, 0x0C, 0xFFFF)),
        (b"\xFF", 1, [], (0, 0, 3, 1, 1, 0, 0xFFFF)),
        (b"\x0B", 1, [5], (0, 0, 3, 1, 2, 0, 0xFFFF)),
        (b"2>/dev/null", 1, [], (0, 0, 3, 1, 4, 0, 0xFFFF)),
        (b"a", 1, [], (5,)),
        # Extra: raw=1 with output limit exceeded -> LIMIT_EXCEEDED
        (b"|".join([b"a"] * 65), 1, [0], (3,)),
        # Extra: raw=1 with input class cap exceeded -> LIMIT_EXCEEDED
        (b"a", 1, [0] * 65, (3,)),
        # Extra: raw=1 with WRITE_IRREVERSIBLE -> DENY / SECRET_PATH / FFFF (no borrowed approval index!)
        (b"a|b", 1, [2, 1], (0, 0, 3, 1, 0, 0, 0xFFFF)),
        # Extra: raw=1 with UNKNOWN, SECRET -> decisive = 1
        (b"a|b", 1, [4, 5], (0, 0, 3, 1, 0, 0, 1)),
        # Extra: raw=0 with FORBIDDEN, SECRET, SECRET -> decisive = 1
        (b"a|b|c", 0, [3, 5, 5], (0, 0, 3, 1, 0, 0, 1)),
    ]
    resps = run_batch([req_op03(c, rh, cls) for c, rh, cls, _ in cases])
    for idx, ((c, rh, cls, exp), r) in enumerate(zip(cases, resps)):
        got = parse_op03_resp(r)
        assert got == exp, f"D4 case #{idx} ({c!r}, {rh}, {cls}): expected {exp}, got {got}"
    print("[PASS] D4 raw secret hit decisive (all 9 examples + precedence checks)")

def test_d5_explicit_deny_priority():
    # All 7 printed D5 examples + extra collision cases
    cases = [
        (b"/demo", dict(deny=[b"/demo"], gallow=[b"/demo"]), (0, 8, b"/demo")),
        (b"/demo", dict(deny=[b"/demo/**"], gdeny=[b"/demo/**"], gallow=[b"/demo/**"]), (0, 8, b"/demo")),
        (b"/demo", dict(deny=[b"/demo/**"], gallow=[b"/demo/**"], allow=[b"/x"]), (0, 7, b"/demo")),
        (b"/demo", dict(deny=[b"/demo/**"], gdeny=[b"/demo/**"], allow=[b"/demo/**"]), (0, 7, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo/**"], gallow=[b"/demo"], allow=[b"/x"]), (0, 6, b"/demo")),
        (b"/demo", dict(gdeny=[b"/demo/**"], gallow=[b"/demo"], allow=[b"/demo/**"]), (0, 0, b"/demo")),
        (b"/demo", dict(prot=[b"/demo/**"], deny=[b"/demo/**"], gallow=[b"/demo/**"], allow=[b"/demo/**"]), (0, 5, b"/demo")),
        # Extra: safe exempts protected, then explicit deny still denies
        (b"/demo", dict(prot=[b"/demo/**"], safe=[b"/demo"], deny=[b"/demo"], gallow=[b"/demo"]), (0, 8, b"/demo")),
        (b"/demo", dict(prot=[b"/demo/**"], safe=[b"/demo"], deny=[b"/demo"], allow=[b"/demo"]), (0, 7, b"/demo")),
    ]
    reqs = [req_op01(p, **kw) for p, kw, _ in cases]
    resps = run_batch(reqs)
    for idx, ((p, kw, exp), r) in enumerate(zip(cases, resps)):
        got = parse_op01_resp(r)
        assert got == exp, f"D5 case #{idx} path={p!r} kw={kw!r}: expected {exp}, got {got}"
    print("[PASS] D5 explicit server deny priority (all 7 examples + collision checks)")

if __name__ == "__main__":
    test_spec_section4_globs()
    test_spec_section5_path_policy()
    test_d1_subtree_root()
    test_d2_allowlist_global_deny()
    test_d3_embedded_control()
    test_d4_raw_secret_decisive()
    test_d5_explicit_deny_priority()
    test_spec_section6_lexer()
    test_spec_section64_aggregate()
    test_protocol_and_wrapper()
    test_unicode_all_rows_and_perf()
    print("ALL TESTS PASSED!")
