"""Random tables, stages and broken bodies for the differential test. Everything follows from the seed."""
import copy

import oracle

VERBS = [b"v", b"vv", b"V", b"tool"]
SUBS = [b"s", b"ss", b"v", b"set"]
SHORT = [b"-a", b"-b", b"-c", b"-1"]
LONG = [b"--a", b"--ab", b"--a-b", b"--b.c", b"--abc", b"--_"]
STYLE = [b"-ab", b"-abc", b"-a-b", b"-1x", b"-b"]
WORDS = [b"fast", b"slow", b"on", b"https", b"HTTP", b"h", b"-", b"--", b"-x", b"a=b", b"x"]
DIRS = [b"/", b"/bin", b"/bin/x", b"/...", b"/b/v"]
POOL = [b"", b"-", b"--", b"---", b"-5", b"--=x", b"-=", b"=", b"a@b", b"@", b"@@", b"a=", b"\x00", b"\xff/", b"x:y,z",
        b"+", b"-a=b", b"--a=", b"--a=b", b"--ab=x", b"/bin/v", b"v/", b"https://h", b"://", b"a" * 70] + WORDS + SHORT + LONG + STYLE
SEPS = [b"", b"", b"@", b"=@", b":,", b"/", b"-", b"a@=,"]
FIT = {
    "PATH": [b"/a/b", b"p", b"-", b"a@b=c", b"@x", b"a:b,c", b"@" * 30, b"\xff", b"a/b@"],
    "NUMBER": [b"5", b"+5", b"-5", b"1" * 18, b"-" + b"9" * 18, b"0"],
    "HOST": [b"h.invalid", b"::1", b"a:80", b"0", b"h" * 253, b"a-_.:b"],
    "TEXT": [b"", b"-", b"t", b"a@b@c", b"x=y", b":", b"=" * 40, b"@/p", b"\x00\n"],
}
ODD = [b"1" * 19, b"+", b"+-1", b"1a", b"h" * 254, b".h", b"-h", b"_h", b"h/1", b"h\x7f", b"s", b"5 ", b"",
       b"https:/h", b"https://", b"ttps://h", b"https://h{", b"https://h[", b"https://h]", b"https://h}",
       b"https://h\\", b"https://h x", b"https://h\x7f", b"https://h\x80", b"://h", b"xhttps://h"]


def chance(r, p):
    return r.random() < p


def flags(r, order, p):
    return {f for f in order if chance(r, p)}


def make_arg(r):
    kind = r.choice(["PATH", "PATH", "PATH"] + oracle.KINDS[2:])
    words = r.sample(WORDS, r.randint(0, 4)) if kind in ("WORD", "URL") else []
    if kind == "URL" and chance(r, 0.8):
        words.append(b"https")
    return {"kind": kind, "target": kind == "PATH" and chance(r, 0.5), "seps": r.choice(SEPS), "words": words}


def make_node(r, path, group):
    node = {"path": path, "group": group, "effect": r.choice([0, 0, 0, 0, 0, 1, 2, 3 if chance(r, 0.3) else 0]),
            "flags": flags(r, oracle.NODE_FLAGS, 0.3), "min": 0, "max": 0, "slots": [], "options": []}
    if chance(r, 0.7):
        node["flags"] -= {"NEEDS_SELECTOR"}
    if not group and chance(r, 0.85):
        node["slots"] = [make_arg(r) for _ in range(r.randint(1, 4))]
        node["max"] = r.randint(1, 5)
        node["min"] = r.choice([0, 0, r.randint(0, node["max"])])
    names = SHORT + LONG + (STYLE if "WORD_STYLE" in node["flags"] else [])
    for name in dict.fromkeys(r.sample(names, r.randint(0, 7))):
        option = {"name": name, "mode": r.choice(oracle.MODES), "effect": r.choice([0] * 12 + [1, 1, 2, 2, 3]),
                  "flags": flags(r, oracle.OPTION_FLAGS, 0.2)}
        if len(node["slots"]) < 2:
            option["flags"] -= {"FILLS_FIRST"}
        if option["mode"] != "NONE":
            option["arg"] = make_arg(r)
        node["options"].append(option)
    return node


def make_table(r):
    nodes = {}
    for _ in range(r.randint(1, 6)):
        path = [r.choice(VERBS)]
        while len(path) < 4 and chance(r, 0.4):
            nodes.setdefault(tuple(path), True)
            path.append(r.choice(SUBS))
        nodes.setdefault(tuple(path), chance(r, 0.15))
    made = [make_node(r, list(p), g) for p, g in nodes.items() if chance(r, 0.98)]
    r.shuffle(made)
    return {"dirs": [r.choice(DIRS) for _ in range(r.randint(0, 3))], "nodes": made}


def value_for(r, arg):
    if chance(r, 0.07):
        return r.choice(POOL + ODD)
    kind = arg["kind"]
    if kind == "WORD":
        return r.choice(arg["words"] or [b"x"])
    if kind == "URL":
        return r.choice(arg["words"] or [b"x"]).swapcase() + b"://" + r.choice([b"h", b"h/a", b"://", b"a@b=c"])
    return r.choice(FIT[kind])


def make_stage(r, table):
    if not table["nodes"] or chance(r, 0.03):
        return [r.choice(POOL + VERBS) for _ in range(r.randint(1, 5))]
    byte_path = {tuple(n["path"]): n for n in table["nodes"]}
    node = r.choice([n for n in table["nodes"] if len(n["path"]) == 1] or table["nodes"])
    stage = [node["path"][0]]
    if chance(r, 0.15):
        d = r.choice(table["dirs"] or DIRS) if chance(r, 0.8) else r.choice(DIRS + [b"", b".", b"//"])
        stage[0] = (b"" if d == b"/" else d) + b"/" + stage[0]
    while True:
        plain, used = 0, set()
        budget = r.randint(node["min"], node["max"]) + (chance(r, 0.05)) if not node["group"] else 0
        rounds = r.randint(0, 3) + budget
        for _ in range(rounds):
            free = [o for o in node["options"] if o["name"] not in used or "REPEATABLE" in o["flags"] or chance(r, 0.03)]
            if plain and "INTERLEAVE" not in node["flags"] and not chance(r, 0.03):
                free = []
            if free and (plain >= budget or chance(r, 0.5)):
                add_option(r, stage, node, r.choice(free), used)
            elif plain < budget:
                slot = node["slots"][min(plain, len(node["slots"]) - 1)] if node["slots"] else {"kind": "TEXT"}
                stage.append(value_for(r, slot))
                plain += 1
            if chance(r, 0.01):
                stage.append(r.choice(POOL))
            if chance(r, 0.1 if "DASHDASH" in node["flags"] and not node["group"] else 0.01):
                stage.append(b"--")
        if not node["group"]:
            return stage
        below = [n for p, n in byte_path.items() if p[:-1] == tuple(node["path"])]
        if not below or chance(r, 0.04):
            return stage + ([r.choice(SUBS)] if chance(r, 0.5) else [])
        node = r.choice(below)
        stage.append(node["path"][-1])


def add_option(r, stage, node, option, used):
    name, mode = option["name"], option["mode"]
    clustered = len(name) == 2 and "WORD_STYLE" not in node["flags"]
    if clustered:
        letters = [o["name"][1:] for o in node["options"] if len(o["name"]) == 2 and o["mode"] == "NONE"
                   and (o["name"] not in used or "REPEATABLE" in o["flags"] or chance(r, 0.03))]
        r.shuffle(letters)
        if letters and chance(r, 0.4):
            name = b"-" + b"".join(l for l in letters[:2] if l != name[1:]) + name[1:]
        used.update(b"-" + name[at:at + 1] for at in range(1, len(name)))
    used.add(option["name"])
    if mode == "NONE":
        stage.append(name + (b"=1" if chance(r, 0.03) else b""))
        return
    value = value_for(r, option["arg"])
    attached = {"ATTACHED": 0.95, "SEPARATE": 0.05}.get(mode, 0.5)
    if chance(r, attached):
        stage.append(name + (b"=" if clustered == chance(r, 0.03) else b"") + value)
    else:
        stage.append(name)
        if chance(r, 0.95):
            stage.append(value)


def spoil(r, table):
    """One change that often makes the table bad."""
    table = copy.deepcopy(table)
    if not table["nodes"] or chance(r, 0.2):
        table["dirs"].append(r.choice([b"", b"/a/", b"//", b"/a//b", b"/.", b"/a/..", b"/a b", b"a", b"/a/./b", b"/\x7f",
                                       b"/..a", b"/a/b.", b"/~", b"/!", b"/\x20", b"/\x80", b"/..."]))
        return table
    node = r.choice(table["nodes"])
    how = r.randrange(8)
    if how == 0:
        node["path"][-1] = r.choice([b"", b"-v", b"a/b", b"a=b", b"a b", b"\x7f", b"~", b"!", b"v-", b"-", b"\x80"])
    elif how == 1:
        table["nodes"].append(copy.deepcopy(node))
    elif how == 2:
        node["options"].append({"name": r.choice([b"", b"-", b"--", b"---", b"--a=", b"-ab", b"-=", b"a", b"--" + b"a" * 62, b"-_", b"--.",
                                                  b"-" + b"a" * 62, b"-" + b"a" * 63, b"-a.", b"-a=", b"-.a", b"--a/b", b"-Z", b"-9", b"--\xe9"]),
                                "mode": "NONE", "effect": 0, "flags": set()})
    elif how == 3 and node["options"]:
        node["options"].append(copy.deepcopy(r.choice(node["options"])))
    elif how == 4:
        node["min"], node["max"] = r.choice([(1, 0), (2, 1), (0, 0), (0, 1), (512, 512), (0, 513), (513, 513)])
    elif how == 5:
        node["slots"] = [make_arg(r) for _ in range(r.randint(0, 2))]
        node["group"] = chance(r, 0.5)
    elif how == 6 and node["options"]:
        r.choice(node["options"])["flags"].add("FILLS_FIRST")
    else:
        args = [a for a in oracle.all_args(table)]
        if args:
            arg = r.choice(args)
            arg["target"] = chance(r, 0.6)
            arg["words"] = arg["words"] + r.choice([[], [b""], [b"w"]])
    return table


def exceed(r, table, stages):
    """Passes one limit of section 7.4 that needs few bytes."""
    table, stages = copy.deepcopy(table), list(stages)
    how = r.randrange(6)
    node = r.choice(table["nodes"] or [make_node(r, [b"v"], False)])
    if how == 0:
        stages += [[b"v"]] * 17
    elif how == 1:
        table["dirs"] += [b"/"] * 9
    elif how == 2:
        node["path"] += [b"s"] * 4
    elif how == 3:
        node["slots"] += [make_arg(r) for _ in range(5)]
    elif how == 4:
        node["slots"].append(dict(make_arg(r), seps=b"@=:,/"))
    else:
        node["path"][-1] = b"p" * 65
    return table, stages


def spoil_bytes(r, body):
    body = bytearray(body)
    if chance(r, 0.1):
        body[0] = r.randrange(256)
    for _ in range(r.randint(1, 3)):
        at = r.randrange(len(body)) if body else 0
        how = r.randrange(4)
        if how == 0:
            del body[at:]
        elif how == 1:
            body.insert(at, r.randrange(256))
        elif how == 2 and body:
            del body[at]
        elif body:
            body[at] = r.choice([0, 1, 2, 3, 4, 5, 6, 7, 8, 0x40, 0x80, 255, r.randrange(256)])
    return bytes(body) or b"\x01"


def make_body(r):
    table = make_table(r)
    stages = [make_stage(r, table) for _ in range(r.randint(1, 6))]
    if chance(r, 0.08):
        table = spoil(r, table)
    if chance(r, 0.02):
        table, stages = exceed(r, table, stages)
    body = oracle.enc_request(table, stages)
    return spoil_bytes(r, body) if chance(r, 0.05) else body


def shrink_table(r, table):
    """Section 8, P4: the table without some nodes, options, `words` or `verbDirs` entries."""
    small = copy.deepcopy(table)
    p = r.choice([0.05, 0.2, 0.5])
    small["dirs"] = [d for d in small["dirs"] if not chance(r, p)]
    small["nodes"] = [n for n in small["nodes"] if not chance(r, p)]
    for node in small["nodes"]:
        node["options"] = [o for o in node["options"] if not chance(r, p)]
    for arg in oracle.all_args(small):
        arg["words"] = [w for w in arg["words"] if not chance(r, p)]
    return small
