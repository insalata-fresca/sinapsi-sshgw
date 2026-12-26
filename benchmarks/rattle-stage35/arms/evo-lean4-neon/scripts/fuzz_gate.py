#!/usr/bin/env python3
"""Independent Python reference oracle + differential fuzzer against ./.lake/build/bin/gate."""
import functools
import hashlib
import random
import struct
import subprocess

BIN = "./.lake/build/bin/gate"

LOWER_MAP = {}
with open("rattle-stage1-unicode15-lower.tsv", "rb") as f:
    raw = f.read()
    assert hashlib.sha256(raw).hexdigest() == "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf"
    for line in raw.decode("ascii").splitlines():
        a, b = line.split("\t")
        LOWER_MAP[int(a, 16)] = int(b, 16)

BLANK_SCALARS = set(range(0x0009, 0x000E)) | {
    0x0020, 0x0085, 0x00A0, 0x1680,
    *range(0x2000, 0x200B),
    0x2028, 0x2029, 0x202F, 0x205F, 0x3000,
}

def ref_valid_utf8(b: bytes):
    try:
        return b.decode("utf-8", errors="strict")
    except UnicodeDecodeError:
        return None

def ref_units(s: str):
    raw = s.encode("utf-16-be")
    return [struct.unpack(">H", raw[i:i+2])[0] for i in range(0, len(raw), 2)]

def ref_lower(u: int) -> int:
    if u == 0x0130 or (0xD800 <= u <= 0xDFFF):
        return u
    return LOWER_MAP.get(u, u)

def ref_key(s: str):
    return tuple(ref_lower(u) for u in ref_units(s))

def ref_blank(s: str) -> bool:
    return all(ord(c) in BLANK_SCALARS for c in s)

def ref_tokenize_glob(ku):
    toks = []
    i = 0
    n = len(ku)
    while i < n:
        if ku[i] == 0x2A:
            if i + 1 < n and ku[i+1] == 0x2A:
                toks.append(("DSTAR", 0))
                i += 2
            else:
                toks.append(("STAR", 0))
                i += 1
        elif ku[i] == 0x3F:
            toks.append(("QMARK", 0))
            i += 1
        else:
            toks.append(("LIT", ku[i]))
            i += 1
    return tuple(toks)

def ref_match_tokens(toks, k):
    @functools.lru_cache(maxsize=None)
    def dp(ti, ki):
        if ti == len(toks):
            return ki == len(k)
        kind, val = toks[ti]
        if kind == "LIT":
            return ki < len(k) and k[ki] == val and dp(ti + 1, ki + 1)
        elif kind == "QMARK":
            return ki < len(k) and k[ki] != 0x2F and dp(ti + 1, ki + 1)
        elif kind == "STAR":
            if dp(ti + 1, ki):
                return True
            return ki < len(k) and k[ki] != 0x2F and dp(ti, ki + 1)
        else: # DSTAR
            if dp(ti + 1, ki):
                return True
            return ki < len(k) and k[ki] != 0x0A and dp(ti, ki + 1)
    return dp(0, 0)

def ref_match_a(toks, k):
    if ref_match_tokens(toks, k):
        return True
    if len(toks) >= 3 and toks[-2] == ("LIT", 0x2F) and toks[-1] == ("DSTAR", 0):
        return ref_match_tokens(toks[:-2], k)
    return False

def ref_match(glob_b: bytes, s_b: bytes) -> bool:
    gs = ref_valid_utf8(glob_b)
    ss = ref_valid_utf8(s_b)
    if gs is None or ss is None:
        return False
    toks = ref_tokenize_glob(ref_key(gs))
    k = ref_key(ss)
    if ref_match_a(toks, k):
        return True
    if k and k[-1] == 0x0A and ref_match_a(toks, k[:-1]):
        return True
    return False

def ref_eval_path(p: bytes, pol):
    prot, safe, gdeny, gallow, allow, deny = pol
    if not p or p[0] != 0x2F:
        return (1, b"")
    ps = ref_valid_utf8(p)
    if ps is None:
        return (2, b"")
    if any(b in (0x2A, 0x3F, 0x5B, 0x5D) for b in p):
        return (3, b"")
    stack = []
    for seg in p.split(b"/"):
        if seg == b"" or seg == b".":
            continue
        elif seg == b"..":
            if not stack:
                return (4, b"")
            stack.pop()
        else:
            stack.append(seg)
    c = b"/" + b"/".join(stack)
    def is_prot(s_b):
        ks = ref_key(ref_valid_utf8(s_b))
        for se in safe:
            if ks == tuple(se):
                return False
        return any(ref_match(g, s_b) for g in prot)
    if is_prot(c) or is_prot(p):
        return (5, c)
    if any(ref_match(g, c) for g in deny):
        return (7, c) if allow else (8, c)
    if any(ref_match(g, c) for g in gdeny) and not any(ref_match(g, c) for g in gallow):
        return (8, c)
    if allow and not any(ref_match(g, c) for g in allow):
        return (6, c)
    return (0, c)

def ref_lex(c: bytes):
    n = len(c)
    def bound(j):
        return j == n or c[j] in (0x20, 0x09, 0x7C)
    def redir(s, allow_fd):
        i = s + 1
        if i < n and c[i] == 0x26:
            if not allow_fd:
                return None
            j = i + 1
            while j < n and 0x30 <= c[j] <= 0x39:
                j += 1
            return j if (j > i + 1 and bound(j)) else None
        if i < n and c[i] == 0x3E:
            i += 1
        while i < n and c[i] in (0x20, 0x09):
            i += 1
        if n - i < 9 or c[i:i+9] != b"/dev/null":
            return None
        return i + 9 if bound(i + 9) else None

    segs = []
    seg = []
    tok = bytearray()
    in_tok = False
    quoted = False
    q = 0
    expand = False
    i = 0

    def end_tok():
        nonlocal tok, in_tok, quoted
        if in_tok:
            seg.append(bytes(tok))
            tok = bytearray()
            in_tok = False
            quoted = False

    while i < n:
        b = c[i]
        if b <= 0x08 or b in (0x0B, 0x0C) or (0x0E <= b <= 0x1F) or b == 0x7F:
            return (12, b, None)
        if q != 0:
            if q == 0x22 and b == 0x5C and i + 1 < n:
                if c[i+1] == 0x22:
                    return (1, 0, None)
                if c[i+1] == 0x5C:
                    i += 1
            if b == q:
                q = 0
                i += 1
                continue
            if q == 0x22 and b in (0x24, 0x60):
                return (2, b, None)
            tok.append(b)
            in_tok = True
            i += 1
            continue
        if b in (0x27, 0x22):
            q = b; in_tok = True; quoted = True
        elif b in (0x20, 0x09):
            end_tok()
        elif b == 0x26:
            if i + 1 < n and c[i+1] == 0x3E:
                j = redir(i + 1, False)
                if j is not None:
                    end_tok(); i = j; continue
            return (3, 0, None)
        elif b == 0x3B:
            return (4, 0, None)
        elif b == 0x7C:
            end_tok()
            if not seg:
                return (5, 0, None)
            segs.append(seg); seg = []
        elif b == 0x3E:
            if quoted or any(not (0x30 <= x <= 0x39) for x in tok):
                return (6, 0, None)
            j = redir(i, True)
            if j is None:
                return (6, 0, None)
            tok = bytearray(); in_tok = False; i = j; continue
        elif b == 0x23:
            if not in_tok:
                return (7, 0, None)
            tok.append(b)
        elif b in (0x3C, 0x28, 0x29, 0x7B, 0x7D, 0x60, 0x24, 0x5C, 0x0A, 0x0D):
            return (8, b, None)
        else:
            if b in (0x2A, 0x3F, 0x5B) or (b == 0x7E and (not in_tok or c[i-1] == 0x3D)):
                expand = True
            tok.append(b); in_tok = True
        i += 1

    if q != 0:
        return (9, 0, None)
    end_tok()
    if seg:
        segs.append(seg)
    elif segs:
        return (10, 0, None)
    if expand:
        return (11, 0, None)
    return (0, 0, segs)

def enc_u16(n): return struct.pack(">H", n)
def enc_bytes(b): return enc_u16(len(b)) + b
def enc_list_bytes(lst): return enc_u16(len(lst)) + b"".join(enc_bytes(x) for x in lst)
def enc_frame(body): return struct.pack(">I", len(body)) + body

def ref_handle(body: bytes) -> bytes:
    op = body[0]
    if op == 1:
        pos = 1
        def rb():
            nonlocal pos
            if pos + 2 > len(body): return None
            (ln,) = struct.unpack(">H", body[pos:pos+2]); pos += 2
            if pos + ln > len(body): return None
            out = body[pos:pos+ln]; pos += ln
            return out
        def rbl():
            nonlocal pos
            if pos + 2 > len(body): return None
            (cnt,) = struct.unpack(">H", body[pos:pos+2]); pos += 2
            out = []
            for _ in range(cnt):
                x = rb()
                if x is None: return None
                out.append(x)
            return out
        path = rb()
        if path is None: return b"\x01"
        lists = []
        for _ in range(6):
            lst = rbl()
            if lst is None: return b"\x01"
            lists.append(lst)
        if pos != len(body): return b"\x01"
        prot, safe, gdeny, gallow, allow, deny = lists
        if len(path) > 4096 or len(safe) > 32 or sum(len(x) for x in (prot, gdeny, gallow, allow, deny)) > 256:
            return b"\x03"
        if any(len(g) > 256 for lst in (prot, gdeny, gallow, allow, deny) for g in lst):
            return b"\x03"
        if any(len(s) > 256 for s in safe):
            return b"\x03"
        if any(ref_valid_utf8(g) is None for lst in (prot, gdeny, gallow, allow, deny) for g in lst):
            return b"\x04"
        if any(any(b < 0x20 or b > 0x7E or (0x41 <= b <= 0x5A) for b in s) for s in safe):
            return b"\x04"
        v, canon = ref_eval_path(path, lists)
        return bytes([0, v]) + enc_bytes(canon)
    elif op == 2:
        if len(body) < 3: return b"\x01"
        (ln,) = struct.unpack(">H", body[1:3])
        if 3 + ln != len(body): return b"\x01"
        cmd = body[3:]
        if len(cmd) > 24576: return b"\x03"
        code, detail, segs = ref_lex(cmd)
        if code != 0:
            return bytes([0, code, detail])
        if len(segs) > 64 or sum(len(s) for s in segs) > 512:
            return b"\x03"
        out = bytearray([0, 0, 0]) + enc_u16(len(segs))
        for s in segs:
            out += enc_u16(len(s))
            for t in s:
                out += enc_bytes(t)
        return bytes(out)
    elif op == 3:
        if len(body) < 3: return b"\x01"
        (ln,) = struct.unpack(">H", body[1:3])
        pos = 3 + ln
        if pos + 3 > len(body): return b"\x01"
        cmd = body[3:pos]
        raw_hit = body[pos]; pos += 1
        if raw_hit > 1: return b"\x01"
        (cnt,) = struct.unpack(">H", body[pos:pos+2]); pos += 2
        if pos + cnt != len(body): return b"\x01"
        cls = list(body[pos:pos+cnt])
        if any(c > 5 for c in cls): return b"\x01"
        if len(cmd) > 24576 or len(cls) > 64: return b"\x03"
        def finish_ok(dec, tier, dk, cause, lex_code, decisive):
            if raw_hit == 1:
                d = next((k for k, cl in enumerate(cls) if cl == 5), 0xFFFF) if cause == 0 else 0xFFFF
                return struct.pack(">BBBBBBH", 0, 0, 3, 1, cause, lex_code, d)
            return struct.pack(">BBBBBBH", 0, dec, tier, dk, cause, lex_code, decisive)
        cs = ref_valid_utf8(cmd)
        if cs is None:
            return finish_ok(0, 3, 2, 1, 0, 0xFFFF)
        if ref_blank(cs):
            return finish_ok(0, 3, 2, 2, 0, 0xFFFF)
        code, detail, segs = ref_lex(cmd)
        if code == 11:
            return finish_ok(0, 3, 1, 3, 11, 0xFFFF)
        if code != 0:
            dk = 1 if raw_hit == 1 else 2
            return finish_ok(0, 3, dk, 3, code, 0xFFFF)
        if not segs:
            return finish_ok(0, 3, 2, 4, 0, 0xFFFF)
        if len(segs) > 64 or sum(len(s) for s in segs) > 512:
            return b"\x03"
        if len(cls) != len(segs):
            return b"\x05"
        dec, tier, dk, decisive = 2, 0, 0, 0xFFFF
        for k, cl in enumerate(cls):
            if cl == 5:
                return finish_ok(0, 3, 1, 0, 0, k)
            elif cl in (3, 4):
                if dec != 0:
                    dec, tier, dk, decisive = 0, 3, 2, k
            elif cl in (1, 2):
                if dec != 0:
                    t = 2 if tier == 2 else cl
                    dec, tier, dk, decisive = 1, t, 0, k
        return finish_ok(dec, tier, dk, 0, 0, decisive)
    else:
        return b"\x02"

def main():
    rng = random.Random(20261223)
    bodies = []

    # 3000 random op01 cases
    path_atoms = [b"/", b"a", b"A", b"b", b".", b"..", b"\n", b"\xC4\xB0", b"\xE2\x84\xAA", b"\xF0\x9F\x98\x80", b"\xFF", b"*", b"?", b"[", b"]", b"\\"]
    glob_atoms = [b"/", b"a", b"A", b"*", b"**", b"/**", b"***", b"****", b"?", b"\n", b"\xC4\xB0", b"\xE2\x84\xAA", b"[", b"]", b"\\"]
    for _ in range(3000):
        p = (b"/" if rng.random() < 0.85 else b"") + b"".join(rng.choices(path_atoms, k=rng.randint(0, 12)))
        def mk_globs():
            return [b"".join(rng.choices(glob_atoms, k=rng.randint(0, 8))) for _ in range(rng.randint(0, 3))]
        safe = [b"/" + b"".join(rng.choices([b"a", b"b", b"/", b"c"], k=rng.randint(0, 5))) for _ in range(rng.randint(0, 2))]
        if rng.random() < 0.05:
            safe.append(b"/Bad")
        prot, gdeny, gallow, allow, deny = [mk_globs() for _ in range(5)]
        if rng.random() < 0.5:
            allow = []
        body = (
            b"\x01" + enc_bytes(p)
            + enc_list_bytes(prot) + enc_list_bytes(safe)
            + enc_list_bytes(gdeny) + enc_list_bytes(gallow)
            + enc_list_bytes(allow) + enc_list_bytes(deny)
        )
        bodies.append(body)

    # 4000 random op02 cases
    lex_atoms = [b"a", b"1", b"2", b" ", b"\t", b"|", b"&", b">", b">>", b">&2", b"&>/dev/null", b">/dev/null", b"/dev/null", b";", b"#", b"'", b'"', b"\\", b"$", b"`", b"~", b"=", b"*", b"?", b"[", b"]", b"\n", b"\r", b"\x00", b"\x01", b"\x0B", b"\x1F", b"\x7F", b"\xFF"]
    for _ in range(4000):
        cmd = b"".join(rng.choices(lex_atoms, k=rng.randint(0, 16)))
        bodies.append(b"\x02" + enc_bytes(cmd))

    # 3000 random op03 cases
    ws_atoms = [b" ", b"\t", "\u2000".encode(), "\u3000".encode(), "\u180E".encode(), "\u200B".encode()]
    for _ in range(3000):
        if rng.random() < 0.15:
            cmd = b"".join(rng.choices(ws_atoms, k=rng.randint(0, 6)))
        else:
            nsegs = rng.randint(1, 5)
            cmd = b" | ".join(b"".join(rng.choices(lex_atoms[:14], k=rng.randint(1, 4))) for _ in range(nsegs))
        rh = rng.choice([0, 1, 0, 1, 2]) if rng.random() < 0.05 else rng.choice([0, 1])
        cls = [rng.randint(0, 5) for _ in range(rng.randint(0, 6))]
        if rng.random() < 0.05 and cls:
            cls[-1] = 6
        bodies.append(b"\x03" + enc_bytes(cmd) + bytes([rh]) + enc_u16(len(cls)) + bytes(cls))

    inp = b"".join(enc_frame(b) for b in bodies)
    p = subprocess.run([BIN], input=inp, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=60)
    assert p.returncode == 0 and p.stderr == b""
    pos = 0
    for idx, body in enumerate(bodies):
        (rlen,) = struct.unpack(">I", p.stdout[pos:pos+4]); pos += 4
        got = p.stdout[pos:pos+rlen]; pos += rlen
        exp = ref_handle(body)
        if got != exp:
            raise AssertionError(f"MISMATCH at case {idx}: body={body!r}\n  got={got!r}\n  exp={exp!r}")
    assert pos == len(p.stdout)
    print(f"[PASS] Differential fuzzer: {len(bodies)}/10000 exact byte-for-byte matches, 0 mismatches!")

if __name__ == "__main__":
    main()
