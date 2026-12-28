"""A second implementation of commands-spec.md, written from the pseudocode, to compare the program with.
Tables are plain dicts, so that a test can build one, change it and encode it."""

import re
import struct

NODE = ["DASHDASH", "INTERLEAVE", "WORD_STYLE", "STDIN", "SENDS", "RECURSES", "NEEDS_SELECTOR", "PIPE_STDIN"]
OPTION = ["REPEATABLE", "SENDS", "RECURSES", "FOLLOWS", "SELECTOR", "FILLS_FIRST"]
MODES = ["NONE", "ATTACHED", "SEPARATE", "EITHER", "OPTIONAL"]
KINDS = [None, "PATH", "NUMBER", "WORD", "HOST", "URL", "TEXT"]
CODES = """UNDERSTOOD UNKNOWN_VERB VERB_DIRECTORY UNKNOWN_SUBCOMMAND MISSING_SUBCOMMAND UNKNOWN_OPTION
UNEXPECTED_VALUE MISSING_VALUE VALUE_FORM OPTION_LIKE_VALUE REPEATED_OPTION DASHDASH_REFUSED
OPTION_AFTER_OPERAND BAD_ARGUMENT TOO_FEW_OPERANDS TOO_MANY_OPERANDS CANDIDATE_LIMIT FORBIDDEN_EFFECT
SELECTOR_MISSING SENDS_AFTER_PIPE FOLLOWS_LINKS NO_TARGET""".split()


class Stop(Exception):
    pass


def stop(code, word=0xFFFF, detail=0):
    number = CODES.index(code)
    raise Stop((3 if number >= 0x11 else 4, number, detail, word, []))


# ---- Encoding

def u16(n):
    return struct.pack(">H", n)


def enc_bytes(s):
    return u16(len(s)) + s


def enc_list(items, one):
    return u16(len(items)) + b"".join(map(one, items))


def enc_arg(a):
    return bytes([a["kind"], a["flags"]]) + enc_bytes(a["seps"]) + enc_list(a["words"], enc_bytes)


def enc_option(o):
    head = enc_bytes(o["name"]) + bytes([o["mode"], o["effect"], o["flags"]])
    return head + (enc_arg(o["arg"]) if o["mode"] else b"")


def enc_node(n):
    return (enc_list(n["path"], enc_bytes) + bytes([n["kind"], n["effect"], n["flags"]])
            + u16(n["min"]) + u16(n["max"]) + enc_list(n["slots"], enc_arg) + enc_list(n["options"], enc_option))


def enc_request(table, stages):
    return (b"\x01" + enc_list(table["dirs"], enc_bytes) + enc_list(table["nodes"], enc_node)
            + enc_list(stages, lambda s: enc_list(s, enc_bytes)))


# ---- Decoding

class Malformed(Exception):
    pass


class Cursor:
    def __init__(self, data):
        self.data, self.at = data, 0

    def take(self, n):
        if self.at + n > len(self.data):
            raise Malformed
        self.at += n
        return self.data[self.at - n:self.at]

    def u8(self, limit=255):
        value = self.take(1)[0]
        if value > limit:
            raise Malformed
        return value

    def u16(self):
        return int.from_bytes(self.take(2), "big")

    def bytes(self):
        return self.take(self.u16())

    def list(self, one):
        return [one() for _ in range(self.u16())]

    def words(self):
        words = self.list(self.bytes)
        if not words:
            raise Malformed
        return words

    def arg(self):
        kind = self.u8(6)
        if kind == 0:
            raise Malformed
        return {"kind": kind, "flags": self.u8(1), "seps": self.bytes(), "words": self.list(self.bytes)}

    def option(self):
        o = {"name": self.bytes(), "mode": self.u8(4), "effect": self.u8(3), "flags": self.u8(63)}
        o["arg"] = self.arg() if o["mode"] else None
        return o

    def node(self):
        return {"path": self.words(), "kind": self.u8(1), "effect": self.u8(3), "flags": self.u8(),
                "min": self.u16(), "max": self.u16(), "slots": self.list(self.arg), "options": self.list(self.option)}


def args_of(node):
    return node["slots"] + [o["arg"] for o in node["options"] if o["arg"]]


def exceeds(table, stages):
    nodes = table["nodes"]
    lists = [a["words"] for n in nodes for a in args_of(n)]
    words = [w for s in stages for w in s]
    return (len(table["dirs"]) > 8 or any(len(d) > 256 for d in table["dirs"]) or len(nodes) > 512
            or any(len(n["path"]) > 4 or len(n["options"]) > 128 or len(n["slots"]) > 4 for n in nodes)
            or sum(len(n["options"]) for n in nodes) > 4096
            or any(len(w) > 64 for n in nodes for w in n["path"] + [o["name"] for o in n["options"]])
            or any(len(w) > 64 for ws in lists for w in ws)
            or any(len(a["seps"]) > 4 for n in nodes for a in args_of(n))
            or any(len(ws) > 64 for ws in lists) or sum(map(len, lists)) > 2048
            or len(stages) > 16 or len(words) > 512 or any(len(w) > 4096 for w in words)
            or sum(map(len, words)) > 24576)


NAME = rb"[A-Za-z0-9._-]"


def is_bad(table):
    for d in table["dirs"]:
        if not re.fullmatch(rb"/|(/[\x21-\x2e\x30-\x7e]+)+", d) or any(p in (b".", b"..") for p in d.split(b"/")):
            return True
    paths = [tuple(n["path"]) for n in table["nodes"]]
    if len(set(paths)) < len(paths):
        return True
    for n in table["nodes"]:
        for w in n["path"]:
            if not re.fullmatch(rb"[\x21-\x7e]+", w) or b"/" in w or b"=" in w or w.startswith(b"-"):
                return True
        names = [o["name"] for o in n["options"]]
        if len(set(names)) < len(names):
            return True
        for name in names:
            good = re.fullmatch(rb"--(?!-)" + NAME + rb"{1,62}|-[A-Za-z0-9]", name)
            if n["flags"] & 4:
                good = good or re.fullmatch(rb"-(?=[A-Za-z0-9])" + NAME + rb"{1,62}", name)
            if not good:
                return True
        fills = any(o["flags"] & 32 for o in n["options"])
        if n["kind"] == 0:
            if (n["min"] > n["max"] or n["max"] > 512 or bool(n["slots"]) != (n["max"] != 0)
                    or fills and len(n["slots"]) < 2):
                return True
        elif n["min"] or n["max"] or n["slots"] or fills:
            return True
        for a in args_of(n):
            if a["flags"] & 1 and a["kind"] != 1 or a["words"] and a["kind"] not in (3, 5) or b"" in a["words"]:
                return True
    return False


# ---- One stage

def fits(v, arg, node):
    kind = KINDS[arg["kind"]]
    if kind == "PATH":
        return v != b"" and (v != b"-" or bool(node["flags"] & 8))
    if kind == "NUMBER":
        return bool(re.fullmatch(rb"[+-]?[0-9]{1,18}", v))
    if kind == "WORD":
        return v in arg["words"]
    if kind == "HOST":
        return bool(re.fullmatch(rb"[A-Za-z0-9:][A-Za-z0-9._:-]{0,252}", v))
    if kind == "URL":
        s, colon, r = v.partition(b"://")
        return (colon != b"" and s.lower() in arg["words"] and r != b""
                and bool(re.fullmatch(rb"[\x21-\x7e]*", v)) and not any(c in b"{}[]\\" for c in v))
    return True


def read(table, t):
    """The chain as (word, node), the used options as (word, option), and the arguments as (word, b, v, arg)."""
    nodes = {tuple(n["path"]): n for n in table["nodes"]}
    w = t[0]
    name = w
    if b"/" in w:
        name = w[w.rindex(b"/") + 1:]
        if not any(w == (b"/" if d == b"/" else d + b"/") + name for d in table["dirs"]):
            stop("VERB_DIRECTORY", 0)
    if (name,) not in nodes:
        stop("UNKNOWN_VERB", 0)
    node = nodes[(name,)]
    chain, used, values, ops, here = [(0, node)], [], [], [], []
    ended, i, n = False, 1, len(t)

    def use(o, i):
        if o["name"] in here and not o["flags"] & 1:
            stop("REPEATED_OPTION", i)
        here.append(o["name"])
        used.append((i, o))

    def value(o, i, b):
        v = t[i][b:]
        if not fits(v, o["arg"], node):
            stop("BAD_ARGUMENT", i)
        values.append((i, b, v, o["arg"]))

    def separate(o, i):
        if i + 1 == n:
            stop("MISSING_VALUE", i)
        if len(t[i + 1]) >= 2 and t[i + 1][:1] == b"-":
            stop("OPTION_LIKE_VALUE", i + 1)
        value(o, i + 1, 0)
        return i + 2

    def option(i):
        w = t[i]
        options = {o["name"]: o for o in node["options"]}
        if w.startswith(b"--") or node["flags"] & 4:
            name, equals, _ = w.partition(b"=")
            if name not in options:
                stop("UNKNOWN_OPTION", i)
            o = options[name]
            use(o, i)
            mode = MODES[o["mode"]]
            if equals:
                if mode == "NONE":
                    stop("UNEXPECTED_VALUE", i)
                if mode == "SEPARATE":
                    stop("VALUE_FORM", i)
                value(o, i, len(name) + 1)
                return i + 1
            if mode in ("NONE", "OPTIONAL"):
                return i + 1
            if mode == "ATTACHED":
                stop("MISSING_VALUE", i)
            return separate(o, i)
        for j in range(1, len(w)):
            if b"-" + w[j:j + 1] not in options:
                stop("UNKNOWN_OPTION", i, w[j])
            o = options[b"-" + w[j:j + 1]]
            use(o, i)
            mode = MODES[o["mode"]]
            if mode == "NONE":
                continue
            if w[j + 1:]:
                if mode == "SEPARATE" or w[j + 1:j + 2] == b"=":
                    stop("VALUE_FORM", i)
                value(o, i, j + 1)
                return i + 1
            if mode == "OPTIONAL":
                return i + 1
            if mode == "ATTACHED":
                stop("MISSING_VALUE", i)
            return separate(o, i)
        return i + 1

    while i < n:
        w = t[i]
        late = ops and not node["flags"] & 2
        if not ended and w == b"--":
            if late:
                stop("OPTION_AFTER_OPERAND", i)
            if node["kind"] == 1 or not node["flags"] & 1:
                stop("DASHDASH_REFUSED", i)
            ended = True
            i += 1
        elif not ended and len(w) >= 2 and w[:1] == b"-":
            if late:
                stop("OPTION_AFTER_OPERAND", i)
            i = option(i)
        elif node["kind"] == 1:
            path = tuple(node["path"]) + (w,)
            if path not in nodes:
                stop("UNKNOWN_SUBCOMMAND", i)
            node = nodes[path]
            chain.append((i, node))
            here = []
            i += 1
        else:
            ops.append((i, w))
            i += 1
    if node["kind"] == 1:
        stop("MISSING_SUBCOMMAND")

    s = 1 if any(o["flags"] & 32 for _, o in used) else 0
    if len(ops) + s < node["min"]:
        stop("TOO_FEW_OPERANDS")
    if len(ops) + s > node["max"]:
        stop("TOO_MANY_OPERANDS", ops[node["max"] - s][0])
    for x, (i, v) in enumerate(ops):
        slot = node["slots"][min(x + s, len(node["slots"]) - 1)]
        if not fits(v, slot, node):
            stop("BAD_ARGUMENT", i)
        values.append((i, 0, v, slot))
    return chain, used, sorted(values, key=lambda a: a[0])


def answer(table, t, pos):
    try:
        chain, used, arguments = read(table, t)
        leaf = chain[-1][1]

        def has(node_flag, option_flag):
            return (any(n["flags"] >> NODE.index(node_flag) & 1 for _, n in chain) if node_flag else False) or (
                any(o["flags"] >> OPTION.index(option_flag) & 1 for _, o in used) if option_flag else False)

        recurses = has("RECURSES", "RECURSES")
        paths, targets = [], 0
        for i, b, v, arg in arguments:
            mine = []
            if arg["kind"] == 1 and v != b"-":
                mine.append([i, b, 0])
            mine += [[i, b + k + 1, 0] for k in range(len(v) - 1) if v[k] in arg["seps"]]
            if arg["flags"] & 1 and v != b"-":
                targets += 1
                if recurses:
                    mine[0][2] = 1
            paths += mine
        if len(paths) > 64:
            stop("CANDIDATE_LIMIT")

        never = [i for i, x in chain + used if x["effect"] == 3]
        if never:
            stop("FORBIDDEN_EFFECT", min(never))
        if has("NEEDS_SELECTOR", None) and not has(None, "SELECTOR"):
            stop("SELECTOR_MISSING")
        if pos > 0 and has("SENDS", "SENDS"):
            stop("SENDS_AFTER_PIPE")
        if recurses and not (targets == 0 and leaf["flags"] & 128 and pos > 0):
            if has(None, "FOLLOWS"):
                stop("FOLLOWS_LINKS")
            if targets == 0:
                stop("NO_TARGET")
        return (max(x["effect"] for _, x in chain + used), 0, 0, 0xFFFF, [tuple(p) for p in paths])
    except Stop as stopped:
        return stopped.args[0]


def respond(body):
    if body[0] != 1:
        return b"\x02"
    cursor = Cursor(body)
    try:
        cursor.take(1)
        table = {"dirs": cursor.list(cursor.bytes), "nodes": cursor.list(cursor.node)}
        stages = cursor.list(cursor.words)
        if cursor.at != len(body):
            raise Malformed
    except Malformed:
        return b"\x01"
    if exceeds(table, stages):
        return b"\x03"
    if is_bad(table):
        return b"\x04"
    out = b"\x00" + u16(len(stages))
    for pos, stage in enumerate(stages):
        kind, code, detail, word, paths = answer(table, stage, pos)
        out += bytes([kind, code, detail]) + u16(word) + u16(len(paths))
        out += b"".join(u16(w) + u16(o) + bytes([f]) for w, o, f in paths)
    return out
