#!/usr/bin/env python3
"""Stage 1 evolution. Python 3.11+, standard library. No arm code or Go dependency."""
import argparse
import hashlib
import itertools
import os
from pathlib import Path
import random
import select
import struct
import subprocess
import sys

TABLE = Path(__file__).resolve().parents[3] / 'docs/rattle-stage1-unicode15-lower.tsv'
data = TABLE.read_bytes()
if hashlib.sha256(data).hexdigest() != '9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf':
    raise SystemExit('wrong Unicode table')
LOWER = {int(x, 16): int(y, 16) for x, y in map(bytes.split, data.splitlines())}
BLANK = set(range(9, 14)) | set(range(0x2000, 0x200b)) | {
    32, 133, 160, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000}
NONE = 65535
OK, MALFORMED, UNKNOWN, LIMIT, BAD, COUNT = (bytes([i]) for i in range(6))


def key(raw):
    units = raw.decode().encode('utf-16-be')
    return tuple(LOWER.get(u, u) for u, in struct.iter_unpack('>H', units))


def match(glob, target, delta):
    # Bit j means exactly j input units consumed. A wildcard closure
    # doubles its maximum reach each iteration without crossing a barrier.
    slash = lf = 0
    literals = {}
    for j, u in enumerate(target):
        literals[u] = literals.get(u, 0) | (1 << j)
    slash, lf = literals.get(47, 0), literals.get(10, 0)
    positions = (1 << len(target)) - 1
    g = key(glob)
    reach, root, i = 1, 0, 0
    while i < len(g):
        if delta >= 1 and i > 0 and i == len(g)-3 and g[i:] == (47, 42, 42):
            root = reach
        if g[i] == 42:
            double = g[i:i+2] == (42, 42)
            valid = positions ^ (lf if double else slash)
            step = 1
            while valid:
                reach |= (reach & valid) << step
                valid &= valid >> step
                step *= 2
            i += 1 + double
        else:
            mask = positions ^ slash if g[i] == 63 else literals.get(g[i], 0)
            reach = (reach & mask) << 1
            i += 1
    ends = 1 << len(target)
    if target and target[-1] == 10:
        ends |= ends >> 1
    return bool((reach | root) & ends)


def evaluate(p, lists, delta):
    protected, safe, global_deny, override, allow, deny = lists

    def result(code, canonical=b''):
        return OK + bytes([code]) + blob(canonical)

    if not p.startswith(b'/'):
        return result(1)
    try:
        p.decode()
    except UnicodeDecodeError:
        return result(2)
    if any(x in p for x in b'*?[]'):
        return result(3)
    stack = []
    for part in p.split(b'/'):
        if part == b'..':
            if not stack:
                return result(4)
            stack.pop()
        elif part not in (b'', b'.'):
            stack.append(part)
    c = b'/' + b'/'.join(stack)
    kc = key(c)

    def hit(rules, target=kc):
        return any(match(g, target, delta) for g in rules)

    for s in (kc, key(p)):
        if all(s != tuple(entry) for entry in safe) and hit(protected, s):
            return result(5, c)
    if delta >= 5 and hit(deny):
        return result(7 if allow else 8, c)
    if allow:
        if delta >= 2 and hit(global_deny) and not hit(override):
            return result(8, c)
        if not hit(allow):
            return result(6, c)
        if hit(deny):
            return result(7, c)
    elif (hit(global_deny) or hit(deny)) and not hit(override):
        return result(8, c)
    return result(0, c)


def redir(c, start, fd):
    j = start + 1
    if c[j:j+1] == b'&':
        if not fd or not c[j+1:j+2].isdigit():
            return None
        j += 1
        while c[j:j+1].isdigit():
            j += 1
    else:
        j += c[j:j+1] == b'>'
        while j < len(c) and c[j] in b' \t':
            j += 1
        if not c.startswith(b'/dev/null', j):
            return None
        j += 9
    return j if j == len(c) or c[j] in b' \t|' else None


def lex(c, delta):
    segs, seg, tok = [], [], bytearray()
    quote = i = 0
    quoted = expand = False

    def end():
        nonlocal quoted
        if tok or quoted:
            seg.append(bytes(tok))
            tok.clear()
            quoted = False

    def err(code, detail=0):
        return code, detail, []

    while i < len(c):
        b = c[i]
        i += 1
        if delta >= 3 and ((b < 32 and b not in (9, 10, 13)) or b == 127):
            return err(12, b)
        if quote:
            if quote == 34:
                if b == 92 and c[i:i+1] == b'"':
                    return err(1)
                if b == 92 and c[i:i+1] == b'\\':
                    i += 1
                if b in b'$' + bytes([96]):
                    return err(2, b)
            if b == quote:
                quote = 0
            else:
                tok.append(b)
        elif b in (34, 39):
            quoted, quote = True, b
        elif b in b' \t':
            end()
        elif b == 38:
            j = redir(c, i, False) if c[i:i+1] == b'>' else None
            if j is None:
                return err(3)
            end()
            i = j
        elif b == 59:
            return err(4)
        elif b == 124:
            end()
            if not seg:
                return err(5)
            segs.append(seg)
            seg = []
        elif b == 62:
            if quoted or (tok and not tok.isdigit()):
                return err(6)
            j = redir(c, i-1, True)
            if j is None:
                return err(6)
            tok.clear()
            i = j
        elif b == 35 and not (tok or quoted):
            return err(7)
        elif b in b'<(){}$\\\n\r' or b == 96:
            return err(8, b)
        else:
            if b in b'*?[' or (b == 126 and (not (tok or quoted) or c[i-2] == 61)):
                expand = True
            tok.append(b)
    if quote:
        return err(9)
    end()
    if seg:
        segs.append(seg)
    elif segs:
        return err(10)
    if expand:
        return err(11)
    return 0, 0, segs


def verdict(decision, tier, kind, cause=0, code=0, index=NONE):
    return OK + struct.pack('>5BH', decision, tier, kind, cause, code, index)


def over(segs):
    return len(segs) > 64 or sum(map(len, segs)) > 512


def aggregate(cmd, raw, classes, delta):
    force = delta >= 4 and raw

    def stop(cause, code=0):
        secret = force or (cause == 3 and (raw or code == 11))
        return verdict(0, 3, 1 if secret else 2, cause, code)

    try:
        s = cmd.decode()
    except UnicodeDecodeError:
        return stop(1)
    if all(ord(x) in BLANK for x in s):
        return stop(2)
    code, _, segs = lex(cmd, delta)
    if code:
        return stop(3, code)
    if not segs:
        return stop(4)
    if over(segs):
        return LIMIT
    if len(classes) != len(segs):
        return COUNT
    if 5 in classes:
        return verdict(0, 3, 1, index=classes.index(5))
    if force:
        return verdict(0, 3, 1)
    for i, cls in enumerate(classes):
        if cls in (3, 4):
            return verdict(0, 3, 2, index=i)
    if any(classes):
        return verdict(1, max(classes), 0, index=len(classes.rstrip(b'\0'))-1)
    return verdict(2, 0, 0)


def u16(n):
    return struct.pack('>H', n)


def blob(s):
    return u16(len(s)) + s


def sequence(items, encode=blob):
    return u16(len(items)) + b''.join(map(encode, items))


class Reader:
    def __init__(self, body):
        self.body, self.i = body, 1

    def take(self, n):
        self.i += n
        if self.i > len(self.body):
            raise ValueError
        return self.body[self.i-n:self.i]

    def count(self):
        return int.from_bytes(self.take(2), 'big')

    def string(self):
        return self.take(self.count())


def core(body, delta):
    op = body[0]
    if op not in (1, 2, 3):
        return UNKNOWN
    r = Reader(body)
    try:
        s = r.string()
        if op == 1:
            lists = [[r.string() for _ in range(r.count())] for _ in range(6)]
        elif op == 3:
            raw = r.take(1)[0]
            classes = r.string()
            if raw > 1 or any(x > 5 for x in classes):
                return MALFORMED
        if r.i != len(body):
            return MALFORMED
    except ValueError:
        return MALFORMED
    if op == 1:
        safe = lists[1]
        globs = list(itertools.chain(*lists[:1], *lists[2:]))
        if (len(s) > 4096 or len(safe) > 32 or len(globs) > 256
                or any(len(g) > 256 for g in globs + safe)):
            return LIMIT
        try:
            for g in globs:
                g.decode()
        except UnicodeDecodeError:
            return BAD
        if any(b < 32 or b > 126 or 65 <= b <= 90 for entry in safe for b in entry):
            return BAD
        return evaluate(s, lists, delta)
    if len(s) > 24576 or (op == 3 and len(classes) > 64):
        return LIMIT
    if op == 3:
        return aggregate(s, raw, classes, delta)
    code, detail, segs = lex(s, delta)
    if over(segs):
        return LIMIT
    return OK + bytes([code, detail]) + (b'' if code else sequence(segs, sequence))


def frame(body):
    return struct.pack('>I', len(body)) + body


def serve(delta):
    src, dst = sys.stdin.buffer, sys.stdout.buffer
    while header := src.read(4):
        size = int.from_bytes(header, 'big')
        if len(header) != 4 or not 1 <= size <= 65536:
            return 2
        body = src.read(size)
        if len(body) != size:
            return 2
        dst.write(frame(core(body, delta)))
        dst.flush()
    return 0


def path(p, protected=(), safe=(), gd=(), override=(), allow=(), deny=()):
    return b'\1' + blob(p) + b''.join(map(sequence, (protected, safe, gd, override, allow, deny)))


def command(c):
    return b'\2' + blob(c)


def pipeline(c, raw=0, classes=()):
    return b'\3' + blob(c) + bytes([raw]) + blob(bytes(classes))


def units(k):
    """Fixed expectations are checked independently of the implementation under test."""
    cases = []

    def check(name, body, expected):
        got = core(body, k)
        if got != expected:
            raise AssertionError((name, body[:80], got[:80], expected[:80]))
        cases.append((name, body, expected))

    def policy(name, p, v, canonical=None, **rules):
        if canonical is None:
            canonical = b'' if 1 <= v <= 4 else p
        check(name, path(p, **rules), OK + bytes([v]) + blob(canonical))

    def lexer(name, c, value, detail=0):
        out = (b'\0\0' + sequence(value, sequence) if isinstance(value, list)
               else bytes([value, detail]))
        check(name, command(c), OK + out)

    def agg(name, c, raw, classes, *fields):
        check(name, pipeline(c, raw, classes), verdict(*fields))

    for op in (0, 4, 255):
        check('unknown', bytes([op]) + b'\xff', UNKNOWN)
    check('max-frame', b'\xff'*65536, UNKNOWN)
    for body in (path(b'/a', [b'a'], [b'b']), command(b'abc'), pipeline(b'a', 1, [5])):
        for cut in range(1, len(body)):
            check('short', body[:cut], MALFORMED)
        check('trailing', body + b'x', MALFORMED)
    for body in (pipeline(b'', 2), pipeline(b'\xff', 1, [5, 6]),
                 pipeline(b'x'*24577, 0, [255]), path(b'/'*4097, [b'\xff']) + b'x'):
        check('structure-first', body, MALFORMED)
    for body in (path(b'', deny=[b'\xff']), path(b'/', safe=[b'A']),
                 path(b'/', safe=[b'\x1f']), path(b'/', safe=[b'\x7f']),
                 path(b'/', safe=[b'\xc3\xa9'])):
        check('invalid-policy', body, BAD)
    stages = b'|'.join([b'a']*64)
    tokens = b'a '*512
    for body in (path(b'/'*4097, [b'\xff']), path(b'/', [b'x'*257]),
                 path(b'/', safe=[b'A'*257]), path(b'/', safe=[b'']*33),
                 path(b'/', [b'']*256, deny=[b'']), command(b'a'*24577),
                 pipeline(b'a'*24577, 1), pipeline(b'', 1, [0]*65),
                 command(stages+b'|b'), command(tokens+b'b'),
                 pipeline(stages+b'|b', 1), pipeline(tokens+b'b', 1)):
        check('limit', body, LIMIT)
    policy('at-limits', b'/'*4096, 0, b'/', protected=[b'']*255+[b'x'*256],
           safe=[b' ~']*31+[b'z'*256])
    lexer('cmd-cap', b'a'*24576, [[b'a'*24576]])
    lexer('segments-cap', stages, [[b'a']]*64)
    lexer('tokens-cap', tokens, [[b'a']*512])
    lexer('error-before-limit', tokens+b'b;', 4)
    agg('class-cap', stages, 0, [0]*64, 2, 0, 0)
    check('count', pipeline(b'a', 1), COUNT)
    for p, v in [(b'', 1), (b'\xff', 1), (b'/\xff*', 2), (b'/\xed\xa0\x80', 2),
                 (b'/\xc0\x80', 2), (b'/../]', 3), (b'/a/../..', 4)]:
        policy('refusal', p, v, protected=[b'**'])
    policy('canonical', b'//a/.././B//', 0, b'/B')
    policy('I1.raw', b'/a/../b', 5, b'/b', protected=[b'/a/**'], safe=[b'/b'])
    policy('I1.canonical', b'/x/../a', 5, b'/a', protected=[b'/a'], safe=[b'/x/../a'])
    policy('safe-fold', b'/K', 0, protected=[b'**'], safe=[b'/k'])
    policy('safe-raw', b'/K/', 5, b'/K', protected=[b'**'], safe=[b'/k'])
    for g, s, yes in [
        ('**/*.key', '/a/x.Key', True), ('/i', '/İ', False), ('/𐐀', '/𐐨', False),
        ('/?', '/😀', False), ('/??', '/😀', True), ('/?', '/\n', True),
        ('/*', '/a\nb', True), ('/**', '/a\nb', False), ('/**', '/a\n', True),
        ('/**', '/a\n\n', False), ('/a***', '/a/b\nc', True),
        ('/a****', '/a/b\nc', False), ('/a\\', '/a\\', True)]:
        policy('glob', s.encode(), 5 if yes else 0, protected=[g.encode()])
    d = b'/demo'
    root, exact, all_ = [b'/demo/**'], [d], [b'**']
    policy('allow-miss', d, 6, allow=[b'/x'])
    policy('deny-default', d, 8, deny=exact)
    policy('deny-allow', d, 7, allow=exact, deny=exact)
    policy('override-global', d, 0, gd=exact, override=exact)
    # Exhaust all six membership bits plus allowlist presence. I1 and I2
    # use fixed policies at the selected stage, including nonmatching lists.
    for mode, bits in itertools.product(range(3), itertools.product(range(2), repeat=5)):
        prot, safe, gd, ov, deny = bits
        allow = ([], [b'/x'], exact)[mode]
        rules = [exact if x else [] for x in bits]
        body = path(d, *rules[:4], allow, rules[4])
        if prot and not safe:
            v = 5
        elif k >= 5 and deny:
            v = 7 if mode else 8
        elif gd and not ov and (not mode or k >= 2):
            v = 8
        elif mode == 1:
            v = 6
        elif deny and (mode or not ov):
            v = 7 if mode else 8
        else:
            v = 0
        check('I1.I2', body, OK + bytes([v]) + blob(d))
        for idx in (0, 2, 4):
            more = rules.copy()
            more[idx] = more[idx] + exact
            extra = path(d, *more[:4], allow, more[4])
            response = core(extra, k)
            if response[1] == 0 and v:
                raise AssertionError('I2')
            check('I2.append', extra, response)

    for c, result in [
        (b'', []), (b'2>/dev/null', []), (b'a"b"c \'\' d', [[b'abc', b'', b'd']]),
        (b'""#', [[b'#']]), (b'a#b', [[b'a#b']]), (b'a "\\\\"', [[b'a', b'\\']]),
        (b'a"\\q"', [[b'a\\q']]), (b"'x'~", [[b'x~']]), (b'\xff\xfe', [[b'\xff\xfe']]),
        (b'a 2>/dev/null | wc', [[b'a'], [b'wc']]), (b'a >>/dev/null|b', [[b'a'], [b'b']]),
        (b'a >&2 &>/dev/null >\t/dev/null', [[b'a']]), (b'a &>&1', 3),
        (b'a 1>2', 6), (b'a >/dev/null;', 6), (b'"a">/dev/null', 6),
        (b'a x>/dev/null', 6), (b'a||b', 5), (b'|', 5), (b'ls * ;', 4),
        (b'ls *|', 10), (b'a=~', 11), (b'ls ~', 11), (b'*|"', 9), (b'#a', 7),
        (b'"\\"', 1), (b'a ]', [[b'a', b']']])]:
        lexer('syntax', c, result)
    for b in b'<(){}$\\\n\r\x60':
        lexer('control', bytes([b]), 8, b)
    for b in (36, 96):
        lexer('quoted-expansion', b'"\\'+bytes([b])+b'"', 2, b)
    for b in range(128):
        if b > 31 and b != 127:
            continue
        x = bytes([b])
        for q in (b'', b"'", b'"'):
            c = b'a'+q+x+q+b'b'
            if b not in (9, 10, 13) and k >= 3:
                lexer('D3.control', c, 12, b)
            elif not q and b in (10, 13):
                lexer('newline', c, 8, b)
            else:
                lexer('literal', c, [[b'a', b'b']] if not q and b == 9 else [[b'a'+x+b'b']])
    for x in sorted(BLANK | {0x180e, 0x200b}):
        cmd = chr(x).encode()
        if x in BLANK:
            agg('I3.blank', cmd, 0, [], 0, 3, 2, 2)
        else:
            agg('I3.nonblank', cmd, 0, [0], 2, 0, 0)
    for raw in (0, 1):
        for c, cause, code in [(b'\xff', 1, 0), (b' ', 2, 0), (b'#', 3, 7),
                               (b'*', 3, 11), (b'2>/dev/null', 4, 0)]:
            kind = 1 if code == 11 or raw and (k >= 4 or cause == 3) else 2
            agg('I3.precheck', c, raw, [5], 0, 3, kind, cause, code)
        for n in range(1, 4):
            for cls in itertools.product(range(6), repeat=n):
                cmd = b'|'.join([b'x']*n)
                # Independent left fold for I3/I4 and index/tier regression.
                decision, tier, kind, idx = 2, 0, 0, NONE
                for j, x in enumerate(cls):
                    if x == 5:
                        decision, tier, kind, idx = 0, 3, 1, j
                        break
                    if decision and x >= 3:
                        decision, tier, kind, idx = 0, 3, 2, j
                    if decision and x in (1, 2):
                        decision, tier, idx = 1, max(tier, x), j
                if raw and k >= 4 and kind != 1:
                    decision, tier, kind, idx = 0, 3, 1, NONE
                agg('I3.I4', cmd, raw, cls, decision, tier, kind, 0, 0, idx)

    if k >= 1:
        for g, s, v in [(b'/demo/**', d, 5), (b'/D?mo/**', d+b'\n', 5),
                        (b'/demo/**', d+b'\n\n', 0), (b'/demo/**', d+b'x', 0),
                        (b'/demo/***', d, 0), (b'/demo/****', d, 0),
                        (b'/demo/**/**', d, 0), (b'/demo/**/x', d, 0),
                        (b'/demo//**', d, 0), (b'/demo/**', d+b'/a\nb', 0),
                        (b'/**', b'/', 5), (b'/demo/**', d+b'/x', 5)]:
            policy('D1.glob', s, v, protected=[g])
        policy('D1.safe', d, 0, protected=root, safe=exact)
        policy('D1.slash', d+b'/', 5, d, protected=root, safe=exact)
        policy('D1.allow', d, 0, allow=root)
        policy('D1.gd', d, 8, gd=root)
        policy('D1.override', d, 0, gd=exact, override=root)
        policy('D1.deny', d, 8, deny=root)
        policy('D1.canonical', b'/a/../demo', 5, d, protected=root)
    if k >= 2:
        policy('D2.before-allow', d, 8, gd=exact, allow=[b'/x'])
        policy('D2.override-miss', d, 6, gd=root, override=exact, allow=[b'/x'])
        policy('D2.root', d, 8, gd=root, allow=root)
        policy('D2.override', d, 0, gd=root, override=root, allow=root)
        policy('D2.server', d, 7, gd=exact, override=exact, allow=exact, deny=exact)
        policy('D2.collision', d, 7 if k >= 5 else 8, gd=exact, allow=exact, deny=exact)
    if k >= 3:
        for c, err, detail in [(b"'\0", 12, 0), (b'*"\x01', 12, 1), (b'"\\\x7f"', 12, 127),
                               (b'"\\"\0', 1, 0), (b'\\\0', 8, 92), (b';\0', 4, 0),
                               (b'>/dev/null\0', 6, 0), (b'&>\0', 3, 0),
                               (tokens+b'b\x1f', 12, 31), (b'\x01\x02', 12, 1)]:
            lexer('D3.order', c, err, detail)
        for raw in (0, 1):
            agg('D3.aggregate', b"'\0'", raw, [], 0, 3, 1 if raw else 2, 3, 12)
        policy('D3.path', b'/\0', 0)
    if k >= 4:
        agg('D4.read', b'a', 1, [0], 0, 3, 1)
        agg('D4.index', b'a|b|c|d', 1, [3, 5, 5, 0], 0, 3, 1, 0, 0, 1)
        agg('D4.no-index', b'a|b', 1, [3, 2], 0, 3, 1)
        agg('D4.control', b'a\0', 1, [5], 0, 3, 1, 3, 12)
        agg('D4.blank', b'\x0b', 1, [5], 0, 3, 1, 2)
        agg('D4.invalid', b'\xff', 1, [], 0, 3, 1, 1)
        agg('D4.empty', b'2>/dev/null', 1, [], 0, 3, 1, 4)
    if k >= 5:
        policy('D5.override', d, 8, deny=exact, override=exact)
        policy('D5.root', d, 8, deny=root, override=root, gd=root)
        policy('D5.allow-miss', d, 7, deny=root, override=root, allow=[b'/x'])
        policy('D5.global', d, 7, deny=root, gd=root, allow=root)
        policy('D5.safe', d, 7, protected=root, safe=exact, deny=root, allow=root)
        policy('D5.protected', d, 5, protected=root, deny=root, allow=root, override=root)
    return cases


def fuzz(k):
    rng = random.Random(2026122200 + k)
    pick = rng.choice
    bad = [b'\xff', b'\xc0\x80', b'\xed\xa0\x80', b'\xf4\x90\x80\x80', b'\xe2']
    components = [b'demo', b'k', b'a', b'b', b'.', b'..', b'', b'\n', b'\x00',
                  '😀'.encode(), 'K'.encode(), 'İ'.encode(), b'\n\n', b'a\nb']
    syntax = [b'a', b'  ', b"'", b'"', b'"$"', b'\\', b'|', b'#', b'&', b';',
              b'~/x', b'x=~', b'?', b'*', b'2>/dev/null', b' &>>/dev/null',
              b' >&12', b' >', b'\t', b'"\\"', b'\r', b'\n', b'\x60', b'[]']
    for i in range(5000):
        lane = i % 10
        p = b'/' + b'/'.join(pick(components) for _ in range(rng.randint(1, 5)))
        if lane == 0:
            body = bytes([pick([0, rng.randrange(4, 256)])]) + rng.randbytes(rng.randrange(40))
        elif lane == 1:
            g = pick([b'/demo/**', b'/d?mo/**', b'/**/demo/**', b'/demo/**/**',
                      b'/de*/**', b'/demo/***', b'/demo/****', b'/**', b'**/**'])
            s = pick([b'/demo', b'/DEMO', b'/a/demo', b'/x/../demo', b'/demo\n',
                      b'/demo/', b'/demo/a\nb', b'/demo\n\n', b'/demo/child', p])
            body = path(s, [g], pick([[], [b'/demo']]), allow=[b'**'])
        elif lane in (2, 3):
            d = b'/' + rng.randbytes(5).hex().encode()
            rule = pick([[d], [d+b'/**'], [b'**']])
            s = pick([d, d.upper(), d+b'/', d+b'/x', b'/a/..'+d])
            body = path(s, gd=rule if lane == 2 else pick([[], rule]),
                        override=rule if lane == 3 else pick([[], [], rule]),
                        allow=pick([[d], [b'**'], [b'/other']]) if lane == 2 else pick([[], [], rule]),
                        deny=rule if lane == 3 else pick([[], [], [] ,rule]))
        elif lane == 4:
            pool = components + [b'**', b'*', b'?', b'***', b'****', b'**/*', b'\\']
            def rules():
                return [b'/' + b'/'.join(pick(pool) for _ in range(rng.randint(1, 5)))
                        for _ in range(rng.randint(0, 3))]
            body = path(p + pick([b'']*7 + bad + [b']']), rules(), pick([[], [p]]),
                        rules(), rules(), rules(), rules() + pick([[], [], [pick(bad)]]))
        elif lane == 5:
            q = pick([b'', b'"', b"'"])
            control = bytes([pick([*range(32), 127])])
            c = pick([b'', b'*', b'a', b'|', b'\\']) + q + control + pick([q, b'']) + rng.randbytes(4)
            body = pick([command(c), pipeline(c, rng.randrange(2), [0])])
        elif lane == 6:
            c = b''.join(pick(syntax + bad + [rng.randbytes(3)]) for _ in range(rng.randrange(16)))
            body = command(c)
        elif lane == 7:
            n = rng.randint(1, 10)
            c = b'|'.join(rng.randbytes(3).hex().encode() for _ in range(n))
            cls = [rng.randrange(6) for _ in range(n)] if rng.randrange(3) else [0]*n
            body = pipeline(c, rng.randrange(2), cls)
        elif lane == 8:
            c = pick(syntax + bad + [b'', b'\x00', b'2>/dev/null', b'a|b', b'a', p])
            body = pipeline(c, rng.randrange(2), [rng.randrange(6) for _ in range(rng.randrange(5))])
        else:
            body = pick([path(p, [pick(bad)]), command(rng.randbytes(20)),
                         pipeline(p, rng.randrange(3), [rng.randrange(8)])])
            body = pick([body, body[:rng.randrange(1, len(body))], body + rng.randbytes(2)])
        yield f'fuzz.{i}', body, core(body, k)


def score(binary, k):
    fixed = units(k)
    cases = fixed + list(fuzz(k))
    failures = [0, 0]
    examples = set()
    wire = b''.join(frame(body) for _, body, _ in cases)
    result = subprocess.run([binary], input=wire, stdout=subprocess.PIPE, timeout=90)
    stream, pos = result.stdout, 0
    for i, (name, body, expected) in enumerate(cases):
        if pos + 4 > len(stream):
            raise ValueError(f'missing response header at {i} {name}, exit={result.returncode}')
        size = struct.unpack_from('>I', stream, pos)[0]
        pos += 4
        if not 1 <= size <= 65536 or pos + size > len(stream):
            raise ValueError(f'invalid or incomplete response at {i} {name}')
        actual = stream[pos:pos+size]
        pos += size
        if actual != expected:
            failures[int(i >= len(fixed))] += 1
            prefix = name.split('.')[0]
            if prefix not in examples and len(examples) < 12:
                print(f'#{i} {name} input={body[:100].hex()} expected={expected[:80].hex()} got={actual[:80].hex()}')
                examples.add(prefix)
    framing = int(result.returncode != 0 or pos != len(stream))
    # Test flush with stdin still open. Each fatal input gets a new process
    # and must preserve the response to the preceding valid frame.
    probe = frame(command(b'x'))
    reply = frame(core(command(b'x'), k))
    with subprocess.Popen([binary], stdin=subprocess.PIPE, stdout=subprocess.PIPE, bufsize=0) as proc:
        try:
            proc.stdin.write(probe)
            got = bytearray()
            while len(got) < len(reply) and select.select([proc.stdout], [], [], 5)[0]:
                part = os.read(proc.stdout.fileno(), len(reply)-len(got))
                if not part:
                    break
                got.extend(part)
            tail, _ = proc.communicate(timeout=5)
            framing += int(got != reply or bool(tail) or proc.returncode != 0)
        finally:
            if proc.poll() is None:
                proc.kill()
    endings = [b'', bytes(4), struct.pack('>I', 65537), b'\xff'*4,
               b'\0', b'\0\0', b'\0\0\0', probe[:4], probe[:-1]]
    for suffix in endings:
        r = subprocess.run([binary], input=probe+suffix, stdout=subprocess.PIPE, timeout=5)
        if r.stdout != reply or r.returncode != (2 if suffix else 0):
            framing += 1
            print(f'framing suffix={suffix.hex()} exit={r.returncode} bytes={len(r.stdout)}')
    print(f'D{k} units={len(fixed)} unit_mismatches={failures[0]} fuzz=5000 seed={2026122200+k} '
          f'fuzz_mismatches={failures[1]} wrapper_checks={2+len(endings)} wrapper_failures={framing} '
          f'mismatches={sum(failures)+framing}')
    return int(any(failures) or framing != 0)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--delta', type=int, required=True, choices=range(6))
    parser.add_argument('--score', metavar='BINARY')
    args = parser.parse_args()
    if args.score is None:
        return serve(args.delta)
    try:
        return score(str(Path(args.score).absolute()), args.delta)
    except (OSError, ValueError, subprocess.TimeoutExpired) as e:
        print(f'Scoring failed: {e}', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
