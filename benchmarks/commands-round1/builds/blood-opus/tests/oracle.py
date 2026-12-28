"""A second, independent implementation of commands-spec.md, written from its text and pseudocode.

Slow and literal on purpose. It shares nothing with the program in core/. The tests compare the two.
"""
import re
import struct

READ_OK, MALFORMED, OPCODE, LIMIT, BAD_TABLE = range(5)
CODES = """UNDERSTOOD UNKNOWN_VERB VERB_DIRECTORY UNKNOWN_SUBCOMMAND MISSING_SUBCOMMAND UNKNOWN_OPTION
UNEXPECTED_VALUE MISSING_VALUE VALUE_FORM OPTION_LIKE_VALUE REPEATED_OPTION DASHDASH_REFUSED
OPTION_AFTER_OPERAND BAD_ARGUMENT TOO_FEW_OPERANDS TOO_MANY_OPERANDS CANDIDATE_LIMIT FORBIDDEN_EFFECT
SELECTOR_MISSING SENDS_AFTER_PIPE FOLLOWS_LINKS NO_TARGET""".split()
NODE_FLAGS = "DASHDASH INTERLEAVE WORD_STYLE STDIN SENDS RECURSES NEEDS_SELECTOR PIPE_STDIN".split()
OPTION_FLAGS = "REPEATABLE SENDS RECURSES FOLLOWS SELECTOR FILLS_FIRST".split()
MODES = "NONE ATTACHED SEPARATE EITHER OPTIONAL".split()
KINDS = "? PATH NUMBER WORD HOST URL TEXT".split()


# ---- encoding: tables are plain dicts, flags are sets of names ----

def enc_bytes(b):
    return struct.pack(">H", len(b)) + b


def enc_list(items, enc):
    return struct.pack(">H", len(items)) + b"".join(map(enc, items))


def bits(names, order):
    return sum(1 << order.index(n) for n in names)


def enc_arg(a):
    return (bytes([KINDS.index(a["kind"]), 1 if a["target"] else 0]) + enc_bytes(a["seps"])
            + enc_list(a["words"], enc_bytes))


def enc_option(o):
    head = enc_bytes(o["name"]) + bytes([MODES.index(o["mode"]), o["effect"], bits(o["flags"], OPTION_FLAGS)])
    return head + (enc_arg(o["arg"]) if o["mode"] != "NONE" else b"")


def enc_node(n):
    return (enc_list(n["path"], enc_bytes) + bytes([n["group"], n["effect"], bits(n["flags"], NODE_FLAGS)])
            + struct.pack(">HH", n["min"], n["max"]) + enc_list(n["slots"], enc_arg)
            + enc_list(n["options"], enc_option))


def enc_request(table, stages):
    return (b"\x01" + enc_list(table["dirs"], enc_bytes) + enc_list(table["nodes"], enc_node)
            + enc_list(stages, lambda s: enc_list(s, enc_bytes)))


# ---- decoding ----

class Malformed(Exception):
    pass


class Cursor:
    def __init__(self, data):
        self.data = data

    def take(self, n):
        if len(self.data) < n:
            raise Malformed
        head, self.data = self.data[:n], self.data[n:]
        return head

    def u8(self, limit=255):
        v = self.take(1)[0]
        if v > limit:
            raise Malformed
        return v

    def u16(self):
        return struct.unpack(">H", self.take(2))[0]

    def bytes(self):
        return bytes(self.take(self.u16()))

    def list(self, item):
        return [item() for _ in range(self.u16())]

    def flags(self, order):
        v = self.u8((1 << len(order)) - 1)
        return {name for i, name in enumerate(order) if v >> i & 1}

    def arg(self):
        kind = KINDS[self.u8(6)]
        if kind == "?":
            raise Malformed
        return {"kind": kind, "target": self.u8(1) == 1, "seps": self.bytes(), "words": self.list(self.bytes)}

    def option(self):
        o = {"name": self.bytes(), "mode": MODES[self.u8(4)], "effect": self.u8(3), "flags": self.flags(OPTION_FLAGS)}
        if o["mode"] != "NONE":
            o["arg"] = self.arg()
        return o

    def some(self):
        words = self.list(self.bytes)
        if not words:
            raise Malformed
        return words

    def node(self):
        return {"path": self.some(), "group": self.u8(1) == 1, "effect": self.u8(3), "flags": self.flags(NODE_FLAGS),
                "min": self.u16(), "max": self.u16(), "slots": self.list(self.arg), "options": self.list(self.option)}


def all_args(table):
    for n in table["nodes"]:
        yield from n["slots"]
        yield from (o["arg"] for o in n["options"] if "arg" in o)


def over_limits(t, stages):
    args = list(all_args(t))
    words = [w for s in stages for w in s]
    return any([
        len(t["dirs"]) > 8, any(len(d) > 256 for d in t["dirs"]), len(t["nodes"]) > 512,
        any(len(n["path"]) > 4 for n in t["nodes"]), any(len(w) > 64 for n in t["nodes"] for w in n["path"]),
        any(len(n["options"]) > 128 for n in t["nodes"]), sum(len(n["options"]) for n in t["nodes"]) > 4096,
        any(len(o["name"]) > 64 for n in t["nodes"] for o in n["options"]),
        any(len(w) > 64 for a in args for w in a["words"]), any(len(n["slots"]) > 4 for n in t["nodes"]),
        any(len(a["seps"]) > 4 for a in args), any(len(a["words"]) > 64 for a in args),
        sum(len(a["words"]) for a in args) > 2048, len(stages) > 16, len(words) > 512,
        any(len(w) > 4096 for w in words), sum(map(len, words)) > 24576])


VISIBLE = rb"[\x21-\x7e]"


def bad_table(t):
    for d in t["dirs"]:
        if d != b"/" and not (re.fullmatch(rb"(/[\x21-\x2e\x30-\x7e]+)+", d)
                              and not {b".", b".."} & set(d[1:].split(b"/"))):
            return True
    paths = [tuple(n["path"]) for n in t["nodes"]]
    if len(set(paths)) < len(paths):
        return True
    for w in (w for p in paths for w in p):
        if not re.fullmatch(VISIBLE + b"+", w) or b"/" in w or b"=" in w or w[:1] == b"-":
            return True
    for n in t["nodes"]:
        names = [o["name"] for o in n["options"]]
        if len(set(names)) < len(names):
            return True
        for name in names:
            good = re.fullmatch(rb"--[A-Za-z0-9._][A-Za-z0-9._-]{0,61}", name) or re.fullmatch(rb"-[A-Za-z0-9]", name)
            if "WORD_STYLE" in n["flags"]:
                good = good or re.fullmatch(rb"-[A-Za-z0-9][A-Za-z0-9._-]{0,61}", name)
            if not good:
                return True
        fills = any("FILLS_FIRST" in o["flags"] for o in n["options"])
        if n["group"]:
            if n["min"] or n["max"] or n["slots"] or fills:
                return True
        elif (n["min"] > n["max"] or n["max"] > 512 or (not n["slots"] and n["max"])
              or (n["slots"] and not n["max"]) or (fills and len(n["slots"]) < 2)):
            return True
    for a in all_args(t):
        if (a["target"] and a["kind"] != "PATH") or (a["words"] and a["kind"] not in ("WORD", "URL")) or b"" in a["words"]:
            return True
    return False


# ---- reading a stage ----

class Stop(Exception):
    def __init__(self, code, word=0xFFFF, detail=0):
        self.entry = (3 if CODES.index(code) >= 0x11 else 4, CODES.index(code), detail, word, [])


def fits(v, a, node):
    kind = a["kind"]
    if kind == "PATH":
        return v != b"" and (v != b"-" or "STDIN" in node["flags"])
    if kind == "NUMBER":
        return re.fullmatch(rb"[+-]?[0-9]{1,18}", v) is not None
    if kind == "WORD":
        return v in a["words"]
    if kind == "HOST":
        return re.fullmatch(rb"[A-Za-z0-9:][A-Za-z0-9._:-]{0,252}", v) is not None
    if kind == "URL":
        s, sep, r = v.partition(b"://")
        return sep != b"" and s.lower() in a["words"] and r != b"" and re.fullmatch(rb"[^\x00-\x20\x7f-\xff{}\[\]\\]+", v) is not None
    return True


def verb(t, w):
    if b"/" not in w:
        return w
    name = w[w.rindex(b"/") + 1:]
    if any(w == (b"/" if d == b"/" else d + b"/") + name for d in t["dirs"]):
        return name
    raise Stop("VERB_DIRECTORY", 0)


def judge(table, t, pos):
    try:
        return judge_or_stop(table, t, pos)
    except Stop as stop:
        return stop.entry


def judge_or_stop(table, t, pos):
    nodes = {tuple(n["path"]): n for n in table["nodes"]}
    n = len(t)
    path = (verb(table, t[0]),)
    if path not in nodes:
        raise Stop("UNKNOWN_VERB", 0)
    node = nodes[path]
    chain, options, args, ops = [(0, node)], [], [], []   # options: (word, node path, option)
    ended, i = False, 1

    def use(name, detail=0):
        for o in node["options"]:
            if o["name"] == name:
                if "REPEATABLE" not in o["flags"] and any(p == path and u is o for _, p, u in options):
                    raise Stop("REPEATED_OPTION", i)
                options.append((i, path, o))
                return o
        raise Stop("UNKNOWN_OPTION", i, detail)

    def value(word, start, o):
        if not fits(t[word][start:], o["arg"], node):
            raise Stop("BAD_ARGUMENT", word)
        args.append((word, start, o["arg"]))

    def separate(o):
        if i + 1 == n:
            raise Stop("MISSING_VALUE", i)
        if len(t[i + 1]) >= 2 and t[i + 1][:1] == b"-":
            raise Stop("OPTION_LIKE_VALUE", i + 1)
        value(i + 1, 0, o)
        return i + 2

    def option_word(w):
        if w[:2] == b"--" or "WORD_STYLE" in node["flags"]:
            name, eq, _ = w.partition(b"=")
            o = use(name)
            if eq:
                if o["mode"] == "NONE":
                    raise Stop("UNEXPECTED_VALUE", i)
                if o["mode"] == "SEPARATE":
                    raise Stop("VALUE_FORM", i)
                value(i, len(name) + 1, o)
                return i + 1
            if o["mode"] in ("NONE", "OPTIONAL"):
                return i + 1
            if o["mode"] == "ATTACHED":
                raise Stop("MISSING_VALUE", i)
            return separate(o)
        for j in range(1, len(w)):
            o = use(b"-" + w[j:j + 1], w[j])
            if o["mode"] == "NONE":
                continue
            rest = w[j + 1:]
            if rest:
                if o["mode"] == "SEPARATE" or rest[:1] == b"=":
                    raise Stop("VALUE_FORM", i)
                value(i, j + 1, o)
                return i + 1
            if o["mode"] == "OPTIONAL":
                return i + 1
            if o["mode"] == "ATTACHED":
                raise Stop("MISSING_VALUE", i)
            return separate(o)
        return i + 1

    while i < n:
        w = t[i]
        if not ended and w == b"--":
            if ops and "INTERLEAVE" not in node["flags"]:
                raise Stop("OPTION_AFTER_OPERAND", i)
            if node["group"] or "DASHDASH" not in node["flags"]:
                raise Stop("DASHDASH_REFUSED", i)
            ended = True
            i += 1
        elif not ended and len(w) >= 2 and w[:1] == b"-":
            if ops and "INTERLEAVE" not in node["flags"]:
                raise Stop("OPTION_AFTER_OPERAND", i)
            i = option_word(w)
        elif node["group"]:
            path = path + (w,)
            if path not in nodes:
                raise Stop("UNKNOWN_SUBCOMMAND", i)
            node = nodes[path]
            chain.append((i, node))
            i += 1
        else:
            ops.append((i, w))
            i += 1
    if node["group"]:
        raise Stop("MISSING_SUBCOMMAND")

    leaf, k = node, len(ops)
    s = 1 if any("FILLS_FIRST" in o["flags"] for _, _, o in options) else 0
    if k + s < leaf["min"]:
        raise Stop("TOO_FEW_OPERANDS")
    if k + s > leaf["max"]:
        raise Stop("TOO_MANY_OPERANDS", ops[leaf["max"] - s][0])
    for x, (word, v) in enumerate(ops):
        slot = leaf["slots"][min(x + s, len(leaf["slots"]) - 1)]
        if not fits(v, slot, leaf):
            raise Stop("BAD_ARGUMENT", word)
        args.append((word, 0, slot))
    args.sort(key=lambda a: a[0])

    used = [(w, o["effect"], o["flags"]) for w, _, o in options]
    parts = sorted([(w, m["effect"]) for w, m in chain] + [(w, e) for w, e, _ in used])
    chain_flags = set().union(*(m["flags"] for _, m in chain))
    option_flags = set().union(*(f for _, _, f in used))
    recurses = "RECURSES" in chain_flags | option_flags
    paths, targets = [], 0
    for word, b, a in args:
        v = t[word][b:]
        is_target = a["target"] and v != b"-"
        targets += is_target
        if a["kind"] == "PATH" and v != b"-":
            paths.append((word, b, 1 if recurses and is_target else 0))
        paths += [(word, b + i + 1, 0) for i in range(len(v)) if v[i] in a["seps"] and i + 1 < len(v)]
    if len(paths) > 64:
        raise Stop("CANDIDATE_LIMIT")

    for word, effect in parts:
        if effect == 3:
            raise Stop("FORBIDDEN_EFFECT", word)
    if "NEEDS_SELECTOR" in chain_flags and "SELECTOR" not in option_flags:
        raise Stop("SELECTOR_MISSING")
    if pos > 0 and "SENDS" in chain_flags | option_flags:
        raise Stop("SENDS_AFTER_PIPE")
    if recurses and not (targets == 0 and "PIPE_STDIN" in leaf["flags"] and pos > 0):
        if "FOLLOWS" in option_flags:
            raise Stop("FOLLOWS_LINKS")
        if targets == 0:
            raise Stop("NO_TARGET")
    return (max(e for _, e in parts), 0, 0, 0xFFFF, paths)


def enc_entry(e):
    return struct.pack(">BBBH", *e[:4]) + enc_list(e[4], lambda p: struct.pack(">HHB", *p))


def answer(body):
    """The response body for a request body."""
    if body[0] != 1:
        return bytes([OPCODE])
    c = Cursor(memoryview(body)[1:])
    try:
        table = {"dirs": c.list(c.bytes), "nodes": c.list(c.node)}
        stages = c.list(c.some)
        if len(c.data):
            raise Malformed
    except Malformed:
        return bytes([MALFORMED])
    if over_limits(table, stages):
        return bytes([LIMIT])
    if bad_table(table):
        return bytes([BAD_TABLE])
    return b"\0" + enc_list([judge(table, s, pos) for pos, s in enumerate(stages)], enc_entry)
