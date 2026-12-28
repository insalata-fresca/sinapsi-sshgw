"""Tests of out/commands from outside: the examples of section 9, every limit, a comparison with the
second implementation in oracle.py, promise P4, and W1 to W5.
Usage: blackbox.py [cases per process] [first seed]"""
import collections
import copy
import multiprocessing
import os
import random
import struct
import subprocess
import sys

import examples
import generate
import oracle

HERE = os.path.dirname(os.path.abspath(__file__))
PROGRAM = os.path.join(HERE, "..", "out", "commands")
SPEC = os.path.join(HERE, "..", "commands-spec.md")


def frame(body):
    return struct.pack(">I", len(body)) + body


def run(data):
    done = subprocess.run([PROGRAM], input=data, capture_output=True, timeout=300)
    assert done.stderr == b"", done.stderr[:500]
    return done.returncode, done.stdout


def split(out):
    bodies = []
    while out:
        size = struct.unpack(">I", out[:4])[0]
        assert len(out) >= 4 + size, "a torn response"
        bodies.append(out[4:4 + size])
        out = out[4 + size:]
    return bodies


def ask(bodies):
    code, out = run(b"".join(map(frame, bodies)))
    got = split(out)
    assert code == 0 and len(got) == len(bodies), (code, len(got), len(bodies))
    return got


def compare(bodies):
    """The program and the oracle agree on every body. Returns the answers."""
    got = ask(bodies)
    for body, answer in zip(bodies, got):
        assert answer == oracle.answer(body), f"body {body.hex()}\n  got {answer.hex()}\n want {oracle.answer(body).hex()}"
    return got


# ---- section 9 ----

def test_examples():
    base, rows = examples.load(SPEC)
    assert len(rows) == 138, len(rows)
    bodies = [oracle.enc_request(table, [[b"demo"]] * pos + [stage]) for table, pos, stage, _ in rows]
    for (table, pos, stage, entry), answer in zip(rows, compare(bodies)):
        ok = (0, 0, 0, 0xFFFF, []) if any(n["path"] == [b"demo"] for n in table["nodes"]) else None
        assert ok or pos == 0
        assert answer == b"\0" + oracle.enc_list([ok] * pos + [entry], oracle.enc_entry), (pos, stage, entry, answer.hex())


def small():
    node = {"path": [b"demo"], "group": False, "effect": 0, "flags": set(), "min": 0, "max": 0, "slots": [], "options": []}
    return {"dirs": [], "nodes": [node]}


def test_statuses():
    one = bytes.fromhex("".join(examples.block(open(SPEC, encoding="utf-8").read(), "frame")))
    assert oracle.enc_request(small(), [[b"demo"]]) == one
    many = oracle.enc_request(small(), [[b"demo"]] * 17)
    effect4, twice, ab = small(), small(), small()
    effect4["nodes"][0]["effect"] = 4
    twice["nodes"] *= 2
    ab["nodes"][0]["options"] = [{"name": b"-ab", "mode": "NONE", "effect": 0, "flags": set()}]
    want = [(one, "000001000000ffff0000"), (oracle.enc_request(small(), []), "000000"), (b"\x02" + one[1:], "02"), (one + b"\0", "01"),
            (oracle.enc_request(small(), [[]]), "01"), (oracle.enc_request(effect4, [[b"demo"]]), "01"), (many, "03"),
            (oracle.enc_request(twice, [[b"demo"]]), "04"), (oracle.enc_request(ab, [[b"demo"]]), "04"), (many + b"\0", "01"),
            (oracle.enc_request(twice, [[b"demo"]] * 17), "03")]
    for (body, answer), got in zip(want, compare([b for b, _ in want])):
        assert got.hex() == answer, (body.hex(), got.hex(), answer)
    # Every reserved bit and every value out of range, every cut and every extra byte.
    full = oracle.enc_request(examples.load(SPEC)[0], [[b"demo", b"-a"], [b"tool"]])
    compare([full[:n] for n in range(1, len(full))])
    compare([full[:n] + bytes([v]) + full[n + 1:] for n in range(len(full)) for v in (0, 1, 2, 4, 7, 0x40, 0x80, 0xFF)])


# ---- section 7.4: each limit exactly reached, and passed by one ----

def arg(kind="WORD", words=(), seps=b""):
    return {"kind": kind, "target": False, "seps": seps, "words": list(words)}


def option(name, a=None):
    o = {"name": name, "mode": "EITHER" if a else "NONE", "effect": 0, "flags": set()}
    return dict(o, arg=a) if a else o


def names(n):
    return [b"--x%d" % i for i in range(n)]


def limit_cases(over):
    """One request per limit: at the limit, or one above it with `over` = 1."""
    demo = [[b"demo"]]

    def table(**changes):
        t = small()
        t["nodes"][0].update(changes)
        return t

    def with_nodes(nodes):
        t = small()
        t["nodes"] += [dict(copy.deepcopy(t["nodes"][0]), **n) for n in nodes]
        return t

    yield "dirs", dict(small(), dirs=[b"/"] * (8 + over)), demo
    yield "dir length", dict(small(), dirs=[b"/" + b"d" * (255 + over)]), demo
    yield "nodes", with_nodes([{"path": [b"n%d" % i]} for i in range(511 + over)]), demo
    yield "path words", with_nodes([{"path": [b"p"] * (4 + over)}]), demo
    yield "path word length", with_nodes([{"path": [b"p" * (64 + over)]}]), demo
    yield "options of a node", table(options=[option(n) for n in names(128 + over)]), demo
    yield "options", with_nodes([{"path": [b"n%d" % i], "options": [option(n) for n in names(128)]} for i in range(32)]
                                + [{"path": [b"last"], "options": [option(n) for n in names(over)]}]), demo
    yield "option name length", table(options=[option(b"--" + b"o" * (62 + over))]), demo
    yield "string in words", table(options=[option(b"-o", arg(words=[b"w" * (64 + over)]))]), demo
    yield "string in slot words", table(max=1, slots=[arg(words=[b"w" * (64 + over)])]), demo
    yield "slots", table(max=1, slots=[arg()] * (4 + over)), demo
    yield "seps", table(options=[option(b"-o", arg("TEXT", seps=b"@" * (4 + over)))]), demo
    yield "slot seps", table(max=1, slots=[arg("TEXT", seps=b"@" * (4 + over))]), demo
    yield "strings of one list", table(options=[option(b"-o", arg(words=[b"w"] * (64 + over)))]), demo
    yield "strings of one slot list", table(max=1, slots=[arg(words=[b"w"] * (64 + over))]), demo
    yield "strings of all lists", table(max=1, slots=[arg(words=[b"w"] * 64)] * 4, options=[option(n, arg(words=[b"w"] * 64)) for n in names(28)]
                                        + [option(b"-o", arg(words=[b"w"] * over))]), demo
    yield "stages", small(), demo * (16 + over)
    yield "stage words", small(), [[b"demo"] * 256, [b"demo"] * (256 + over)]
    yield "stage word length", small(), [[b"demo", b"w" * (4096 + over)]]
    yield "stage bytes", small(), [[b"w" * 4096] * 3, [b"w" * 4096] * 3 + [b"w" * over]]


def test_limits():
    for over in (0, 1):
        cases = list(limit_cases(over))
        for (name, _, _), got in zip(cases, compare([oracle.enc_request(t, s) for _, t, s in cases])):
            assert (got[0] == oracle.LIMIT) == (over == 1), name
    # Bad tables and malformed bytes that also pass a limit.
    t = dict(small(), dirs=[b"bad"] * 9)
    assert [a.hex() for a in compare([oracle.enc_request(t, []), oracle.enc_request(t, [[]]), oracle.enc_request(t, []) + b"\0"])] == ["03", "01", "01"]


def test_edges():
    """Sizes of section 3 and 4 that random tables reach too seldom."""
    text = dict(small()["nodes"][0], path=[b"t"], max=512, slots=[arg("TEXT", seps=b"@")], flags={"INTERLEAVE", "DASHDASH"},
                options=[dict(option(b"-r", arg("PATH", seps=b"@")), flags={"REPEATABLE"}), option(b"-h", arg("HOST")), option(b"-n", arg("NUMBER"))])
    many = dict(small()["nodes"][0], path=[b"m"], options=[dict(option(b"-" + bytes([c])), flags={"REPEATABLE"}) for c in b"ab"])
    t = {"dirs": [b"/", b"/x"], "nodes": [text, many]}
    stages = [[b"t"] + [b"@x"] * n for n in (63, 64, 65, 511)]
    stages += [[b"t", b"@" * n] for n in (64, 65, 66)] + [[b"t", b"-r", b"@" * n] for n in (63, 64, 65)] + [[b"t", b"-r" + b"@" * 64]]
    stages += [[b"t", b"-h", b"h" * n] for n in (253, 254)] + [[b"t", b"-n", s + b"1" * n] for n in (0, 1, 18, 19) for s in (b"", b"+", b"-", b"+-")]
    stages += [[b"m", b"-" + b"ab" * 2047 + b"a"], [b"m", b"-" + b"ab" * 2047 + b"="], [b"t", b"@" + b"x" * 4094 + b"@"], [b"t", b"x" * 4094 + b"@x"]]
    stages += [[b"/x/t"], [b"/t"], [b"//t"], [b"/x//t"], [b"x/t"], [b"/"], [b"/x"], [b"/x/"], [b"t/"], [b"/x/t/"]]
    # Every byte as a letter, in a name, a number, a host, an address and a path word.
    url = dict(small()["nodes"][0], path=[b"u"], max=1, slots=[arg("URL", words=[b"ab", b"Q", bytes(range(97, 123))])])
    t["nodes"].append(url)
    stages += [[b"u", bytes(range(65, 91)) + b"://x"], [b"u", b"q://x"], [b"u", b"Q://x"]]
    for c in range(256):
        b = bytes([c])
        stages += [[b"t", b"-" + b], [b"t", b"-n", b], [b"t", b"-h", b], [b"t", b"-h", b"a" + b], [b"u", b"ab://" + b], [b"u", b"a" + b + b"://x"]]
    compare([oracle.enc_request(t, [s]) for s in stages])
    tables = []
    for c in range(256):
        b = bytes([c])
        for style in (set(), {"WORD_STYLE"}):
            for name in (b"-" + b, b"--" + b, b"--a" + b, b"-a" + b, b"-" + b + b"a"):
                tables.append({"dirs": [], "nodes": [dict(small()["nodes"][0], flags=style, options=[option(name)])]})
        tables += [{"dirs": [], "nodes": [dict(small()["nodes"][0], path=p)]} for p in ([b], [b"a" + b], [b"a", b])]
        tables += [{"dirs": [d], "nodes": []} for d in (b, b"/" + b, b"/a" + b, b"/a" + b + b"b")]
    compare([oracle.enc_request(x, []) for x in tables])


# ---- the comparison ----

def fuzz(job):
    seed, count = job
    r = random.Random(seed)
    seen = collections.Counter()
    for _ in range(count // 500):
        bodies = [generate.make_body(r) for _ in range(500)]
        for answer in compare(bodies):
            seen[("status", answer[0])] += 1
            at = 3
            while at < len(answer):
                paths = struct.unpack(">H", answer[at + 5:at + 7])[0]
                seen[("code", answer[at + 1])] += 1
                seen[("class", answer[at])] += 1
                at += 7 + 5 * paths
        # P4 and P7, on the program alone: a smaller table, and each stage alone.
        cases = []
        while len(cases) < 100:
            t = generate.make_table(r)
            stage = generate.make_stage(r, t)
            small_t = generate.shrink_table(r, t)
            if not oracle.bad_table(t) and not oracle.bad_table(small_t):
                cases.append((t, small_t, [stage, stage]))
        big = ask([oracle.enc_request(t, s) for t, _, s in cases])
        less = ask([oracle.enc_request(s, x) for _, s, x in cases])
        for (t, small_t, s), a, b in zip(cases, big, less):
            assert a[0] == b[0] == 0
            if b[3] != 4:
                assert b == a, ("P4", oracle.enc_request(t, s).hex(), oracle.enc_request(small_t, s).hex())
                seen["P4"] += 1
    return seen


def test_compare(count, seed):
    jobs = [(1000003 * n + seed, count) for n in range(os.cpu_count() or 1)][:8]
    with multiprocessing.Pool(len(jobs)) as pool:
        seen = sum(pool.map(fuzz, jobs), collections.Counter())
    if count < 10000:
        return seen
    # The comparison means something only if every answer comes up.
    for key in [("status", s) for s in range(5)] + [("code", c) for c in range(22)] + [("class", c) for c in range(5)] + ["P4"]:
        assert seen[key] >= 20, (key, seen[key])
    return seen


# ---- the wrapper ----

def test_wrapper():
    good = oracle.enc_request(small(), [[b"demo"]])
    answer = frame(oracle.answer(good))
    assert run(b"") == (0, b"")
    two = frame(good) * 2
    for cut in range(len(two) + 1):   # end of input at every place
        whole, rest = divmod(cut, len(frame(good)))
        assert run(two[:cut]) == (2 if rest else 0, answer * whole), cut
    for length, code, out in [(0, 2, b""), (65537, 0, frame(b"\2")), (262144, 0, frame(b"\2")), (262145, 2, b"")]:
        assert run(struct.pack(">I", length) + bytes(length)) == (code, out), length
    for length in (0, 262145, 0x01000000, 0x80000001, 0xFFFFFFFF):
        assert run(frame(good) + struct.pack(">I", length) + frame(good)) == (2, answer), length
    huge = b"\1" + bytes(262143)
    assert run((frame(huge) + frame(good)) * 3) == (0, (frame(oracle.answer(huge)) + answer) * 3)
    # One frame per answer, also when the next length has begun, and in pieces of one byte.
    p = subprocess.Popen([PROGRAM], stdin=subprocess.PIPE, stdout=subprocess.PIPE, bufsize=0)
    stream = frame(good) * 21
    for i in range(20):
        size = len(frame(good))
        part = stream[i * size + (3 if i else 0):(i + 1) * size + 3]
        for at in range(0, len(part), 1 if i % 2 else 7):
            p.stdin.write(part[at:at + (1 if i % 2 else 7)])
        got = b""
        while len(got) < len(answer):
            more = p.stdout.read(len(answer) - len(got))
            assert more, "no answer before the next frame"
            got += more
        assert got == answer
    p.stdin.close()
    assert p.stdout.read() == b"" and p.wait() == 2   # three bytes of a length were left


def test_heavy():
    """The largest requests end soon."""
    options = [dict(option(b"--" + b"o" * 40 + b"%03d" % i, arg("TEXT", seps=b"abcd")), flags={"REPEATABLE"}) for i in range(128)]
    nodes = [dict(small()["nodes"][0], path=[b"n" * 60 + b"%03d" % i], max=512, slots=[arg("TEXT", seps=b"abcd")] * 4, flags={"INTERLEAVE"},
                  options=options if i >= 496 else []) for i in range(512)]
    deep = [nodes[-1]["path"][0]] + [options[-1]["name"] + b"=x"] * 511
    bodies = [oracle.enc_request({"dirs": [], "nodes": nodes}, [deep]),
              oracle.enc_request({"dirs": [], "nodes": nodes[-1:]}, [[nodes[-1]["path"][0]] + [b"e" * 4096] * 5]),
              b"\1" + struct.pack(">H", 65535) + bytes(262141), b"\1\0\0\0\0\xff\xff" + b"\0\1\0\0" * 65534]
    assert all(len(b) <= 262144 for b in bodies), [len(b) for b in bodies]
    compare(bodies * 5)


if __name__ == "__main__":
    count = int(sys.argv[1]) if len(sys.argv) > 1 else 15000
    for test in (test_examples, test_statuses, test_limits, test_edges, test_wrapper, test_heavy):
        test()
        print("ok", test.__name__, flush=True)
    print("ok test_compare", sorted(test_compare(count, int(sys.argv[2]) if len(sys.argv) > 2 else 17).items(), key=str))
