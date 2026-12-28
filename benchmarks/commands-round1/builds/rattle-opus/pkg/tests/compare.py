"""Random requests, against reference.py.
usage: compare.py PROGRAM [ROUNDS] [SEED]"""

import collections
import copy
import random
import subprocess
import sys

import reference as ref

PROGRAM = sys.argv[1]
ROUNDS = int(sys.argv[2]) if len(sys.argv) > 2 else 20000
rng = random.Random(int(sys.argv[3]) if len(sys.argv) > 3 else 1)

LETTERS = [b"a", b"b", b"c", b"n", b"x", b"1"]
LONG = [b"--alpha", b"--alpha-two", b"--al", b"--m.o_de", b"--x", b"--a-"]
STYLED = [b"-name", b"-nam", b"-ab", b"-a.b"]
VERBS = [b"demo", b"tool", b"get", b"d", b"show"]
SUBS = [b"show", b"set", b"a", b"demo", b"-"[:0] + b"s+"]
DIRS = [b"/", b"/bin", b"/demo/bin", b"/demo", b"/a/..b"]
VALUES = [b"", b"-", b"--", b"---", b"-1", b"+1", b"1", b"5" * 18, b"5" * 19, b"-" + b"5" * 18, b"+", b"on", b"off", b"On",
          b"/demo/a", b"a", b"a@b", b"@", b"a=@b", b"k=v", b"=", b"a,b:c", b"@@@@", b"h.invalid", b".h", b":h", b"h/1",
          b"a" * 253, b"a" * 254, b"https://h/a", b"HTTPS://h", b"https://", b"http://h", b"://h", b"https:/h", b"https:///",
          b"https://h/{a}", b"https://h\x7f", b"https://h/ ", b"a://b://c", b"\xff\x00", b"@" * 64 + b"x", b"@" * 63 + b"x",
          b"@" * 65 + b"x", b"/\xc3\xa9"]
WORDS = [b"on", b"off", b"https", b"http", b"a", b"", b"HTTPS", b"\xff"]


def some(items, most):
    return [rng.choice(items) for _ in range(rng.randint(0, most))]


def mostly(value, other, chance=0.03):
    return other() if rng.random() < chance else value


def flags(count, chance):
    return sum(1 << i for i in range(count) if rng.random() < chance)


def arg():
    kind = rng.choice([1, 1, 1, 2, 3, 4, 5, 6, 6])
    words = [w for w in some(WORDS, 4) if w or rng.random() < 0.02] if kind in (3, 5) or rng.random() < 0.01 else []
    return {"kind": kind, "flags": int((kind == 1 or rng.random() < 0.005) and rng.random() < 0.6),
            "seps": bytes(some(b"@=:,", 3)) if rng.random() < 0.4 else b"", "words": words}


def option(name, group):
    mode = rng.choice([0, 0, 0, 1, 2, 3, 4])
    bits = flags(6, 0.15)
    return {"name": name, "mode": mode, "effect": rng.choice([0, 0, 0, 0, 1, 2, 3]),
            "flags": bits & 31 if group and rng.random() < 0.98 else bits, "arg": arg() if mode else None}


def node(path):
    group = rng.random() < 0.3
    bits = flags(8, 0.3)
    names = LETTERS + LONG
    names = [b"-" + n if len(n) == 1 else n for n in names] + (STYLED if bits & 4 or rng.random() < 0.01 else [])
    names = rng.sample(names, rng.randint(0, len(names)))
    options = [option(n, group) for n in names]
    if options and rng.random() < 0.01:
        options.append(copy.deepcopy(options[0]))
    n = {"path": path, "kind": int(group), "effect": rng.choice([0, 0, 0, 1, 2, 3]), "flags": bits, "min": 0, "max": 0,
         "slots": [], "options": options}
    if not group:
        fills = any(o["flags"] & 32 for o in options)
        n["slots"] = [arg() for _ in range(rng.randint(2 if fills and rng.random() < 0.97 else 0, 4))]
        if n["slots"]:
            n["max"] = rng.choice([1, 2, 3, 4, 512])
            n["min"] = rng.randint(0, min(n["max"], 2))
        if rng.random() < 0.01:
            n["min"], n["max"] = rng.choice([(2, 1), (0, 513), (0, 0), (0, 1)])
    elif rng.random() < 0.01:
        n["max"] = 1
    return n


def table():
    nodes, paths = [], []
    for verb in rng.sample(VERBS, rng.randint(1, 3)):
        paths.append([verb])
        nodes.append(node([verb]))
        if nodes[-1]["kind"] == 1 or rng.random() < 0.05:
            for sub in rng.sample(SUBS, rng.randint(1, 3)):
                nodes.append(node([verb, sub]))
                if nodes[-1]["kind"] == 1:
                    nodes += [node([verb, sub, s]) for s in rng.sample(SUBS, 2)]
    if rng.random() < 0.02:
        nodes.append(copy.deepcopy(rng.choice(nodes)))
    if rng.random() < 0.02:
        nodes[0]["path"] = [rng.choice([b"", b"-a", b"a/b", b"a=b", b"a b", b"\x7f"])]
    dirs = rng.sample(DIRS, rng.randint(0, 3))
    if rng.random() < 0.02:
        dirs.append(rng.choice([b"", b"a", b"/a/", b"//", b"/a//b", b"/.", b"/a/..", b"/a/./b", b"/a b", b"/\x80"]))
    rng.shuffle(nodes)
    return {"dirs": dirs, "nodes": nodes}


def value(a):
    if a and rng.random() < 0.7:
        kind = a["kind"]
        if kind in (3,) and a["words"]:
            return rng.choice(a["words"])
        if kind == 5 and a["words"]:
            return rng.choice(a["words"]) + b"://h/a"
        return rng.choice({1: [b"/demo/a", b"a@b", b"-", b"x=y"], 2: [b"7", b"+12"], 4: [b"h.invalid", b"1:2"]}
                          .get(kind, VALUES))
    return rng.choice(VALUES)


def stage(t):
    """Walks the table and mostly writes what it allows."""
    by_path = {tuple(n["path"]): n for n in t["nodes"]}
    verbs = [n for n in t["nodes"] if len(n["path"]) == 1] or [None]
    n = rng.choice(verbs)
    name = n["path"][0] if n else b"demo"
    if rng.random() < 0.15:
        name = rng.choice(DIRS + t["dirs"] + [b".", b""]) + rng.choice([b"/", b"/", b"//", b""]) + name
    words = [mostly(name, lambda: rng.choice(VERBS + VALUES))]
    for _ in range(rng.choice([0, 1, 2, 2, 3, 4, 6, 9])):
        options = n["options"] if n else []
        roll = rng.random()
        if options and roll < 0.5:
            o = rng.choice(options)
            w, v = o["name"], value(o["arg"])
            if len(w) == 2 and not n["flags"] & 4:
                others = [p["name"][1:] for p in options if len(p["name"]) == 2 and p["mode"] == 0]
                w = b"-" + b"".join(some(others, 2) if others else []) + w[1:]
                form = [w, w + v, [w, v]]
            else:
                form = [w, w + b"=" + v, [w, v]]
            right = {0: [0], 1: [1], 2: [2], 3: [1, 2], 4: [0, 1]}[o["mode"]]
            pick = form[rng.choice(right) if rng.random() < 0.93 else rng.randrange(3)]
            words += pick if isinstance(pick, list) else [pick]
        elif n and n["kind"] == 1:
            subs = [m for p, m in by_path.items() if p[:-1] == tuple(n["path"])]
            if subs and rng.random() < 0.95:
                n = rng.choice(subs)
                words.append(n["path"][-1])
            else:
                words.append(rng.choice(VALUES + SUBS))
        elif roll < 0.95:
            slots = n["slots"] if n else []
            words.append(value(rng.choice(slots) if slots else None))
        else:
            words.append(rng.choice([b"--", b"-", b"-z", b"--zz", b"--alpha=1", b"-a=1", b"-aa"]))
    return words


def request():
    t = table()
    body = ref.enc_request(t, [stage(t) for _ in range(rng.choice([1, 2, 4, 16]))])
    roll = rng.random()
    if roll < 0.04:
        at = rng.randrange(len(body))
        body = body[:at] + bytes([rng.choice([0, 1, 2, 4, 7, 64, 128, 255])]) + body[at + 1:]
    elif roll < 0.06:
        body = body[:rng.randrange(1, len(body))]
    elif roll < 0.07:
        body += b"\x00"
    return body


def limits():
    """Requests at and above each limit of section 7.4, as pairs of what and body."""
    def leaf(path, **more):
        return {"path": path, "kind": 0, "effect": 0, "flags": 0, "min": 0, "max": 0, "slots": [], "options": []} | more

    def text(**more):
        return {"kind": 6, "flags": 0, "seps": b"", "words": []} | more

    def opt(k, mode=0, words=()):
        a = text(kind=3, words=list(words)) if mode else None
        return {"name": b"--o%d" % k, "mode": mode, "effect": 0, "flags": 0, "arg": a}

    def ask(nodes, stages=(), dirs=()):
        return ref.enc_request({"dirs": list(dirs), "nodes": nodes}, list(stages))

    d = leaf([b"demo"], min=0, max=512, slots=[text()])
    names = [b"w%d" % k for k in range(70)]
    for more in (0, 1):
        yield "dirs", ask([d], dirs=[b"/a"] * (8 + more))
        yield "dir size", ask([d], dirs=[b"/" + b"a" * (255 + more)])
        yield "nodes", ask([leaf([b"n%d" % k]) for k in range(512 + more)])
        yield "path", ask([leaf([b"a"] * (4 + more))])
        yield "path word", ask([leaf([b"a" * (64 + more)])])
        yield "options", ask([leaf([b"a"], options=[opt(k) for k in range(128 + more)])])
        yield "all options", ask([leaf([b"n%d" % k], options=[opt(j) for j in range(128)]) for k in range(32)]
                                 + [leaf([b"z"], options=[opt(0)] * more)])
        yield "name", ask([leaf([b"a"], options=[opt(0) | {"name": b"--" + b"a" * (62 + more)}])])
        yield "word", ask([leaf([b"a"], options=[opt(0, 1, [b"a" * (64 + more)])])])
        yield "slots", ask([leaf([b"a"], max=9, slots=[text()] * (4 + more))])
        yield "seps", ask([leaf([b"a"], max=9, slots=[text(seps=b"@" * (4 + more))])])
        yield "words", ask([leaf([b"a"], options=[opt(0, 1, names[:64 + more])])])
        yield "all words", ask([leaf([b"a"], max=1, slots=[text(kind=3, words=names[:64])], options=[opt(k, 1, names[:64]) for k in range(31)] + [opt(99, 1, names[:more])])])
        yield "stages", ask([d], [[b"demo"]] * (16 + more))
        yield "stage words", ask([d], [[b"demo"] + [b"x"] * (255 + more), [b"demo"] + [b"x"] * 255])
        yield "word size", ask([d], [[b"demo", b"x" * (4096 + more)]])
        yield "word bytes", ask([d], [[b"demo"] + [b"x" * 4096] * 5 + [b"x" * (4096 - 4 + more)]])
    yield "most operands", ask([d], [[b"demo"] + [b"x"] * 511])
    yield "empty stages", b"\x01" + bytes(4) + b"\xff\xff" + bytes(262000)
    yield "empty nodes", b"\x01" + bytes(2) + b"\xff\xff" + bytes(262000)
    yield "empty dirs", b"\x01" + b"\xff\xff" + bytes(131070) + bytes(4)


def main():
    asked = [("random", request()) for _ in range(ROUNDS)] + list(limits())
    data = b"".join(len(body).to_bytes(4, "big") + body for _, body in asked)
    done = subprocess.run([PROGRAM], input=data, capture_output=True, timeout=500)
    out, at, seen = done.stdout, 0, collections.Counter()
    if done.returncode != 0:
        print("exit code", done.returncode)
    for number, (what, body) in enumerate(asked):
        size = int.from_bytes(out[at:at + 4], "big")
        got = out[at + 4:at + 4 + size]
        at += 4 + size
        want = ref.respond(body)
        if got != want:
            print("WRONG", number, what, body[:3000].hex(), "\n  got ", got.hex()[:400], "\n  want", want.hex()[:400])
            return 1
        seen[f"status {want[0]}"] += 1
        k = 3
        while k < len(want):
            seen[ref.CODES[want[k + 1]]] += 1
            seen[f"class {want[k]}"] += 1
            k += 7 + 5 * int.from_bytes(want[k + 5:k + 7], "big")
    if at != len(out) or done.returncode != 0:
        print("WRONG: extra output or exit code")
        return 1
    print(f"compare: {len(asked)} requests right;", ", ".join(f"{k} {v}" for k, v in sorted(seen.items())))
    return 0


sys.exit(main())
