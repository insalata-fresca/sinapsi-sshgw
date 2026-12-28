#!/usr/bin/env python3
"""Independent reference oracle, differential fuzzer, P4 property tester, W1-W5 streaming tests, and benchmark."""

import copy
import os
import random
import select
import struct
import subprocess
import sys
import time

# Constants from commands-spec.md
OP_ANALYZE = 0x01
STATUS_OK = 0x00
STATUS_MALFORMED = 0x01
STATUS_UNKNOWN_OPCODE = 0x02
STATUS_LIMIT_EXCEEDED = 0x03
STATUS_BAD_TABLE = 0x04

KIND_LEAF = 0
KIND_GROUP = 1

NF_DASHDASH = 1 << 0
NF_INTERLEAVE = 1 << 1
NF_WORD_STYLE = 1 << 2
NF_STDIN = 1 << 3
NF_SENDS = 1 << 4
NF_RECURSES = 1 << 5
NF_NEEDS_SELECTOR = 1 << 6
NF_PIPE_STDIN = 1 << 7

MODE_NONE = 0
MODE_ATTACHED = 1
MODE_SEPARATE = 2
MODE_EITHER = 3
MODE_OPTIONAL = 4

OF_REPEATABLE = 1 << 0
OF_SENDS = 1 << 1
OF_RECURSES = 1 << 2
OF_FOLLOWS = 1 << 3
OF_SELECTOR = 1 << 4
OF_FILLS_FIRST = 1 << 5

ARG_PATH = 1
ARG_NUMBER = 2
ARG_WORD = 3
ARG_HOST = 4
ARG_URL = 5
ARG_TEXT = 6

AF_TARGET = 1 << 0
PF_RECURSIVE = 1 << 0
WORD_NONE = 0xFFFF

CODE_UNDERSTOOD = 0x00
CODE_UNKNOWN_VERB = 0x01
CODE_VERB_DIRECTORY = 0x02
CODE_UNKNOWN_SUBCOMMAND = 0x03
CODE_MISSING_SUBCOMMAND = 0x04
CODE_UNKNOWN_OPTION = 0x05
CODE_UNEXPECTED_VALUE = 0x06
CODE_MISSING_VALUE = 0x07
CODE_VALUE_FORM = 0x08
CODE_OPTION_LIKE_VALUE = 0x09
CODE_REPEATED_OPTION = 0x0A
CODE_DASHDASH_REFUSED = 0x0B
CODE_OPTION_AFTER_OPERAND = 0x0C
CODE_BAD_ARGUMENT = 0x0D
CODE_TOO_FEW_OPERANDS = 0x0E
CODE_TOO_MANY_OPERANDS = 0x0F
CODE_CANDIDATE_LIMIT = 0x10
CODE_FORBIDDEN_EFFECT = 0x11
CODE_SELECTOR_MISSING = 0x12
CODE_SENDS_AFTER_PIPE = 0x13
CODE_FOLLOWS_LINKS = 0x14
CODE_NO_TARGET = 0x15


# ---------------------------------------------------------------------------
# Independent Reference Oracle (written directly from Sections 2-7)
# ---------------------------------------------------------------------------

def is_vis(b: int) -> bool:
    return 0x21 <= b <= 0x7E


def is_alnum(b: int) -> bool:
    return (0x41 <= b <= 0x5A) or (0x61 <= b <= 0x7A) or (0x30 <= b <= 0x39)


def is_opt_ch(b: int) -> bool:
    return is_alnum(b) or b in (ord("."), ord("_"), ord("-"))


def ref_valid_verb_dir(d: bytes) -> bool:
    if not d or d[0] != ord("/"):
        return False
    if any(not is_vis(b) for b in d):
        return False
    if d == b"/":
        return True
    parts = d[1:].split(b"/")
    for p in parts:
        if not p or p in (b".", b".."):
            return False
    return True


def ref_valid_path_word(w: bytes) -> bool:
    if not w or w[0] == ord("-"):
        return False
    return all(is_vis(b) and b not in (ord("/"), ord("=")) for b in w)


def ref_valid_opt_name(name: bytes, word_style: bool) -> bool:
    n = len(name)
    if n < 2 or name[0] != ord("-"):
        return False
    if n == 2:
        return is_alnum(name[1])
    if name[1] == ord("-"):
        # long name: "--" + 1..62 of opt_ch, first not '-'
        if n > 64 or name[2] == ord("-"):
            return False
        return all(is_opt_ch(b) for b in name[2:])
    if not word_style:
        return False
    # word_style: "-" + 1..62 of opt_ch, first alnum
    if n > 63 or not is_alnum(name[1]):
        return False
    return all(is_opt_ch(b) for b in name[2:])


def ref_valid_arg(arg: dict) -> bool:
    k = arg["kind"]
    if (arg["flags"] & AF_TARGET) and k != ARG_PATH:
        return False
    if arg["words"] and k not in (ARG_WORD, ARG_URL):
        return False
    if any(len(w) == 0 for w in arg["words"]):
        return False
    return True


def ref_valid_table(table: dict) -> bool:
    for d in table["verb_dirs"]:
        if not ref_valid_verb_dir(d):
            return False
    seen_paths = set()
    for nd in table["nodes"]:
        p = tuple(nd["path"])
        if p in seen_paths:
            return False
        seen_paths.add(p)
        for pw in nd["path"]:
            if not ref_valid_path_word(pw):
                return False
        seen_opts = set()
        ws = bool(nd["flags"] & NF_WORD_STYLE)
        has_ff = False
        for o in nd["options"]:
            if o["name"] in seen_opts:
                return False
            seen_opts.add(o["name"])
            if not ref_valid_opt_name(o["name"], ws):
                return False
            if o["mode"] != MODE_NONE and not ref_valid_arg(o["arg"]):
                return False
            if o["flags"] & OF_FILLS_FIRST:
                has_ff = True
        for s in nd["slots"]:
            if not ref_valid_arg(s):
                return False
        if nd["kind"] == KIND_LEAF:
            if nd["min"] > nd["max"] or nd["max"] > 512:
                return False
            if (len(nd["slots"]) == 0) != (nd["max"] == 0):
                return False
            if has_ff and len(nd["slots"]) < 2:
                return False
        else:
            if nd["min"] != 0 or nd["max"] != 0 or len(nd["slots"]) != 0 or has_ff:
                return False
    return True


def ref_in_arg(v: bytes, arg: dict, node_flags: int) -> bool:
    k = arg["kind"]
    if k == ARG_PATH:
        if len(v) == 0:
            return False
        if v == b"-":
            return bool(node_flags & NF_STDIN)
        return True
    if k == ARG_NUMBER:
        if not v:
            return False
        ds = v[1:] if v[0] in (ord("+"), ord("-")) else v
        return 1 <= len(ds) <= 18 and all(0x30 <= b <= 0x39 for b in ds)
    if k == ARG_WORD:
        return v in arg["words"]
    if k == ARG_HOST:
        if not (1 <= len(v) <= 253):
            return False
        if not (is_alnum(v[0]) or v[0] == ord(":")):
            return False
        return all(is_alnum(b) or b in (ord("."), ord("_"), ord(":"), ord("-")) for b in v)
    if k == ARG_URL:
        if any(not is_vis(b) or b in b"{}[]\\" for b in v):
            return False
        idx = v.find(b"://")
        if idx < 0 or idx + 3 >= len(v):
            return False
        scheme = bytes(b + 32 if 0x41 <= b <= 0x5A else b for b in v[:idx])
        return scheme in arg["words"]
    if k == ARG_TEXT:
        return True
    return False


def ref_eval_stage(table: dict, words: list, pos: int):
    def unk(code, detail=0, word=WORD_NONE):
        return (4, code, detail, word, [])

    def forb(code, word=WORD_NONE):
        return (3, code, 0, word, [])

    by_path = {tuple(nd["path"]): nd for nd in table["nodes"]}
    w0 = words[0]
    if b"/" in w0:
        slash = w0.rfind(b"/")
        ok_dir = False
        for d in table["verb_dirs"]:
            if d == b"/":
                if slash == 0:
                    ok_dir = True
                    break
            elif w0[:slash] == d:
                ok_dir = True
                break
        if not ok_dir:
            return unk(CODE_VERB_DIRECTORY, 0, 0)
        vname = w0[slash + 1:]
    else:
        vname = w0

    if (vname,) not in by_path:
        return unk(CODE_UNKNOWN_VERB, 0, 0)

    node = by_path[(vname,)]
    chain = [(0, node)]
    used_opts = []  # (word_idx, opt)
    opt_args = []   # (word_idx, offset, v, arg)
    used_names = set()
    ended = False
    ops = []  # (word_idx, w)

    i = 1
    n = len(words)
    while i < n:
        w = words[i]
        if not ended and w == b"--":
            if ops and not (node["flags"] & NF_INTERLEAVE):
                return unk(CODE_OPTION_AFTER_OPERAND, 0, i)
            if node["kind"] == KIND_GROUP or not (node["flags"] & NF_DASHDASH):
                return unk(CODE_DASHDASH_REFUSED, 0, i)
            ended = True
            i += 1
        elif not ended and len(w) >= 2 and w[0] == ord("-"):
            if ops and not (node["flags"] & NF_INTERLEAVE):
                return unk(CODE_OPTION_AFTER_OPERAND, 0, i)
            opts_by_name = {o["name"]: o for o in node["options"]}
            if w[1] == ord("-") or (node["flags"] & NF_WORD_STYLE):
                eq = w.find(b"=")
                name = w[:eq] if eq >= 0 else w
                if name not in opts_by_name:
                    return unk(CODE_UNKNOWN_OPTION, 0, i)
                o = opts_by_name[name]
                if o["name"] in used_names and not (o["flags"] & OF_REPEATABLE):
                    return unk(CODE_REPEATED_OPTION, 0, i)
                used_names.add(o["name"])
                used_opts.append((i, o))
                if eq >= 0:
                    if o["mode"] == MODE_NONE:
                        return unk(CODE_UNEXPECTED_VALUE, 0, i)
                    if o["mode"] == MODE_SEPARATE:
                        return unk(CODE_VALUE_FORM, 0, i)
                    v = w[eq + 1:]
                    if not ref_in_arg(v, o["arg"], node["flags"]):
                        return unk(CODE_BAD_ARGUMENT, 0, i)
                    opt_args.append((i, eq + 1, v, o["arg"]))
                    i += 1
                else:
                    if o["mode"] in (MODE_NONE, MODE_OPTIONAL):
                        i += 1
                    elif o["mode"] == MODE_ATTACHED:
                        return unk(CODE_MISSING_VALUE, 0, i)
                    else:
                        if i + 1 >= n:
                            return unk(CODE_MISSING_VALUE, 0, i)
                        v = words[i + 1]
                        if len(v) >= 2 and v[0] == ord("-"):
                            return unk(CODE_OPTION_LIKE_VALUE, 0, i + 1)
                        if not ref_in_arg(v, o["arg"], node["flags"]):
                            return unk(CODE_BAD_ARGUMENT, 0, i + 1)
                        opt_args.append((i + 1, 0, v, o["arg"]))
                        i += 2
            else:
                j = 1
                adv = 1
                while j < len(w):
                    ch = w[j]
                    sname = bytes([ord("-"), ch])
                    if sname not in opts_by_name:
                        return unk(CODE_UNKNOWN_OPTION, ch, i)
                    o = opts_by_name[sname]
                    if o["name"] in used_names and not (o["flags"] & OF_REPEATABLE):
                        return unk(CODE_REPEATED_OPTION, 0, i)
                    used_names.add(o["name"])
                    used_opts.append((i, o))
                    if o["mode"] == MODE_NONE:
                        j += 1
                    else:
                        rest = w[j + 1:]
                        if rest:
                            if o["mode"] == MODE_SEPARATE or rest[0] == ord("="):
                                return unk(CODE_VALUE_FORM, 0, i)
                            if not ref_in_arg(rest, o["arg"], node["flags"]):
                                return unk(CODE_BAD_ARGUMENT, 0, i)
                            opt_args.append((i, j + 1, rest, o["arg"]))
                            adv = 1
                        else:
                            if o["mode"] == MODE_OPTIONAL:
                                adv = 1
                            elif o["mode"] == MODE_ATTACHED:
                                return unk(CODE_MISSING_VALUE, 0, i)
                            else:
                                if i + 1 >= n:
                                    return unk(CODE_MISSING_VALUE, 0, i)
                                v = words[i + 1]
                                if len(v) >= 2 and v[0] == ord("-"):
                                    return unk(CODE_OPTION_LIKE_VALUE, 0, i + 1)
                                if not ref_in_arg(v, o["arg"], node["flags"]):
                                    return unk(CODE_BAD_ARGUMENT, 0, i + 1)
                                opt_args.append((i + 1, 0, v, o["arg"]))
                                adv = 2
                        break
                i += adv
        elif node["kind"] == KIND_GROUP:
            np = tuple(node["path"]) + (w,)
            if np not in by_path:
                return unk(CODE_UNKNOWN_SUBCOMMAND, 0, i)
            node = by_path[np]
            chain.append((i, node))
            used_names = set()
            i += 1
        else:
            ops.append((i, w))
            i += 1

    if node["kind"] == KIND_GROUP:
        return unk(CODE_MISSING_SUBCOMMAND)

    leaf = node
    k = len(ops)
    s = 1 if any(o["flags"] & OF_FILLS_FIRST for _, o in used_opts) else 0
    if k + s < leaf["min"]:
        return unk(CODE_TOO_FEW_OPERANDS)
    if k + s > leaf["max"]:
        return unk(CODE_TOO_MANY_OPERANDS, 0, ops[leaf["max"] - s][0])

    op_args = []
    for x, (wi, w) in enumerate(ops):
        slot = leaf["slots"][min(x + s, len(leaf["slots"]) - 1)]
        if not ref_in_arg(w, slot, leaf["flags"]):
            return unk(CODE_BAD_ARGUMENT, 0, wi)
        op_args.append((wi, 0, w, slot))

    all_args = sorted(opt_args + op_args, key=lambda t: t[0])
    cands = []
    has_target = False
    for wi, off, v, arg in all_args:
        is_t = bool(arg["flags"] & AF_TARGET) and v != b"-"
        if is_t:
            has_target = True
        if arg["kind"] == ARG_PATH and v != b"-":
            cands.append((wi, off, is_t))
        seps = set(arg["seps"])
        for idx in range(len(v) - 1):
            if v[idx] in seps:
                cands.append((wi, off + idx + 1, False))
        if len(cands) > 64:
            return unk(CODE_CANDIDATE_LIMIT)

    # Section 5 checks
    forb_words = [wi for wi, nd in chain if nd["effect"] == 3] + [wi for wi, o in used_opts if o["effect"] == 3]
    if forb_words:
        return forb(CODE_FORBIDDEN_EFFECT, min(forb_words))

    any_needs_sel = any(nd["flags"] & NF_NEEDS_SELECTOR for _, nd in chain)
    any_sel = any(o["flags"] & OF_SELECTOR for _, o in used_opts)
    if any_needs_sel and not any_sel:
        return forb(CODE_SELECTOR_MISSING)

    any_sends = any(nd["flags"] & NF_SENDS for _, nd in chain) or any(o["flags"] & OF_SENDS for _, o in used_opts)
    if pos > 0 and any_sends:
        return forb(CODE_SENDS_AFTER_PIPE)

    any_rec = any(nd["flags"] & NF_RECURSES for _, nd in chain) or any(o["flags"] & OF_RECURSES for _, o in used_opts)
    any_fol = any(o["flags"] & OF_FOLLOWS for _, o in used_opts)
    if any_rec:
        pipe_ok = (not has_target) and bool(leaf["flags"] & NF_PIPE_STDIN) and pos > 0
        if not pipe_ok:
            if any_fol:
                return forb(CODE_FOLLOWS_LINKS)
            if not has_target:
                return forb(CODE_NO_TARGET)

    max_eff = max([nd["effect"] for _, nd in chain] + [o["effect"] for _, o in used_opts])
    paths = [(wi, off, PF_RECURSIVE if (any_rec and is_t) else 0) for wi, off, is_t in cands]
    return (max_eff, CODE_UNDERSTOOD, 0, WORD_NONE, paths)


def ref_process_body(body: bytes) -> bytes:
    if not body:
        return bytes([STATUS_MALFORMED])
    if body[0] != OP_ANALYZE:
        return bytes([STATUS_UNKNOWN_OPCODE])

    pos = 1
    limit = False

    def ru8():
        nonlocal pos
        if pos >= len(body):
            return None
        b = body[pos]
        pos += 1
        return b

    def ru16():
        nonlocal pos
        if pos + 2 > len(body):
            return None
        v = struct.unpack(">H", body[pos:pos + 2])[0]
        pos += 2
        return v

    def rbytes():
        nonlocal pos
        n = ru16()
        if n is None or pos + n > len(body):
            return None
        b = body[pos:pos + n]
        pos += n
        return b

    total_words = 0

    def rarg():
        nonlocal limit, total_words
        k = ru8()
        f = ru8()
        if k is None or f is None:
            return None
        if not (1 <= k <= 6) or (f & 0xFE):
            return None
        seps = rbytes()
        if seps is None:
            return None
        if len(seps) > 4:
            limit = True
        wc = ru16()
        if wc is None:
            return None
        if wc > 64:
            limit = True
        total_words += wc
        if total_words > 2048:
            limit = True
        ws = []
        for _ in range(wc):
            w = rbytes()
            if w is None:
                return None
            if len(w) > 64:
                limit = True
            ws.append(w)
        return {"kind": k, "flags": f, "seps": seps, "words": ws}

    vdc = ru16()
    if vdc is None:
        return bytes([STATUS_MALFORMED])
    if vdc > 8:
        limit = True
    verb_dirs = []
    for _ in range(vdc):
        vd = rbytes()
        if vd is None:
            return bytes([STATUS_MALFORMED])
        if len(vd) > 256:
            limit = True
        verb_dirs.append(vd)

    nc = ru16()
    if nc is None:
        return bytes([STATUS_MALFORMED])
    if nc > 512:
        limit = True
    nodes = []
    total_opts = 0
    for _ in range(nc):
        pc = ru16()
        if pc is None or pc == 0:
            return bytes([STATUS_MALFORMED])
        if pc > 4:
            limit = True
        path = []
        for _ in range(pc):
            pw = rbytes()
            if pw is None:
                return bytes([STATUS_MALFORMED])
            if len(pw) > 64:
                limit = True
            path.append(pw)
        kind = ru8()
        eff = ru8()
        flags = ru8()
        mn = ru16()
        mx = ru16()
        if kind is None or eff is None or flags is None or mn is None or mx is None:
            return bytes([STATUS_MALFORMED])
        if kind > 1 or eff > 3:
            return bytes([STATUS_MALFORMED])
        sc = ru16()
        if sc is None:
            return bytes([STATUS_MALFORMED])
        if sc > 4:
            limit = True
        slots = []
        for _ in range(sc):
            a = rarg()
            if a is None:
                return bytes([STATUS_MALFORMED])
            slots.append(a)
        oc = ru16()
        if oc is None:
            return bytes([STATUS_MALFORMED])
        if oc > 128:
            limit = True
        total_opts += oc
        if total_opts > 4096:
            limit = True
        opts = []
        for _ in range(oc):
            nm = rbytes()
            if nm is None:
                return bytes([STATUS_MALFORMED])
            if len(nm) > 64:
                limit = True
            mode = ru8()
            oeff = ru8()
            oflags = ru8()
            if mode is None or oeff is None or oflags is None:
                return bytes([STATUS_MALFORMED])
            if mode > 4 or oeff > 3 or (oflags & 0xC0):
                return bytes([STATUS_MALFORMED])
            arg = None
            if mode != 0:
                arg = rarg()
                if arg is None:
                    return bytes([STATUS_MALFORMED])
            opts.append({"name": nm, "mode": mode, "effect": oeff, "flags": oflags, "arg": arg})
        nodes.append({"path": path, "kind": kind, "effect": eff, "flags": flags, "min": mn, "max": mx, "slots": slots, "options": opts})

    stc = ru16()
    if stc is None:
        return bytes([STATUS_MALFORMED])
    if stc > 16:
        limit = True
    stages = []
    total_sw = 0
    total_sb = 0
    for _ in range(stc):
        wc = ru16()
        if wc is None or wc == 0:
            return bytes([STATUS_MALFORMED])
        total_sw += wc
        if total_sw > 512:
            limit = True
        st = []
        for _ in range(wc):
            w = rbytes()
            if w is None:
                return bytes([STATUS_MALFORMED])
            if len(w) > 4096:
                limit = True
            total_sb += len(w)
            if total_sb > 24576:
                limit = True
            st.append(w)
        stages.append(st)

    if pos != len(body):
        return bytes([STATUS_MALFORMED])
    if limit:
        return bytes([STATUS_LIMIT_EXCEEDED])
    table = {"verb_dirs": verb_dirs, "nodes": nodes}
    if not ref_valid_table(table):
        return bytes([STATUS_BAD_TABLE])

    out = bytearray([STATUS_OK])
    out += struct.pack(">H", len(stages))
    for i, st in enumerate(stages):
        cls, code, det, word, paths = ref_eval_stage(table, st, i)
        out += struct.pack(">BBBHH", cls, code, det, word, len(paths))
        for pw, poff, pf in paths:
            out += struct.pack(">HHB", pw, poff, pf)
    return bytes(out)


# ---------------------------------------------------------------------------
# Wire encoder & runner helpers
# ---------------------------------------------------------------------------

def enc_bytes(b: bytes) -> bytes:
    return struct.pack(">H", len(b)) + b


def enc_list(items) -> bytes:
    return struct.pack(">H", len(items)) + b"".join(items)


def enc_arg(a: dict) -> bytes:
    return struct.pack(">BB", a["kind"], a["flags"]) + enc_bytes(a["seps"]) + enc_list([enc_bytes(w) for w in a["words"]])


def enc_opt(o: dict) -> bytes:
    b = enc_bytes(o["name"]) + struct.pack(">BBB", o["mode"], o["effect"], o["flags"])
    if o["mode"] != 0:
        b += enc_arg(o["arg"])
    return b


def enc_node(nd: dict) -> bytes:
    return (
        enc_list([enc_bytes(p) for p in nd["path"]])
        + struct.pack(">BBBHH", nd["kind"], nd["effect"], nd["flags"], nd["min"], nd["max"])
        + enc_list([enc_arg(s) for s in nd["slots"]])
        + enc_list([enc_opt(o) for o in nd["options"]])
    )


def enc_req(table: dict, stages: list) -> bytes:
    return (
        bytes([OP_ANALYZE])
        + enc_list([enc_bytes(d) for d in table["verb_dirs"]])
        + enc_list([enc_node(nd) for nd in table["nodes"]])
        + enc_list([enc_list([enc_bytes(w) for w in st]) for st in stages])
    )


def run_batch(bin_path: str, bodies: list):
    inp = b"".join(struct.pack(">I", len(b)) + b for b in bodies)
    p = subprocess.run([bin_path], input=inp, capture_output=True)
    assert p.returncode == 0, f"expected exit 0, got {p.returncode}, stderr={p.stderr!r}"
    out = p.stdout
    res = []
    pos = 0
    while pos < len(out):
        assert pos + 4 <= len(out)
        n = struct.unpack(">I", out[pos:pos + 4])[0]
        pos += 4
        assert pos + n <= len(out)
        res.append(out[pos:pos + n])
        pos += n
    assert len(res) == len(bodies), f"expected {len(bodies)} responses, got {len(res)}"
    return res


# ---------------------------------------------------------------------------
# 1. Exact Section 7.4 limit boundary tests & Section 3.2 edge cases
# ---------------------------------------------------------------------------

def mk_min_node(name=b"v", **kw):
    d = {
        "path": [name],
        "kind": KIND_LEAF,
        "effect": 0,
        "flags": 0,
        "min": 0,
        "max": 0,
        "slots": [],
        "options": [],
    }
    d.update(kw)
    return d


def test_limits_and_bad_table_edges(bin_path: str):
    bodies = []

    def add(table, stages=None):
        if stages is None:
            stages = [[b"v"]]
        bodies.append(enc_req(table, stages))

    # verbDirs count 8 (OK) vs 9 (LIMIT)
    add({"verb_dirs": [f"/d{i}".encode() for i in range(8)], "nodes": [mk_min_node()]})
    add({"verb_dirs": [f"/d{i}".encode() for i in range(9)], "nodes": [mk_min_node()]})
    # verbDir len 256 (OK) vs 257 (LIMIT)
    add({"verb_dirs": [b"/" + b"a" * 255], "nodes": [mk_min_node()]})
    add({"verb_dirs": [b"/" + b"a" * 256], "nodes": [mk_min_node()]})
    # nodes 512 (OK) vs 513 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(f"v{i}".encode()) for i in range(512)]}, [[b"v0"]])
    add({"verb_dirs": [], "nodes": [mk_min_node(f"v{i}".encode()) for i in range(513)]}, [[b"v0"]])
    # path words 4 (OK) vs 5 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(path=[b"a", b"b", b"c", b"d"])]}, [[b"a"]])
    add({"verb_dirs": [], "nodes": [mk_min_node(path=[b"a", b"b", b"c", b"d", b"e"])]}, [[b"a"]])
    # path word bytes 64 (OK) vs 65 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(b"a" * 64)]}, [[b"a" * 64]])
    add({"verb_dirs": [], "nodes": [mk_min_node(b"a" * 65)]}, [[b"a" * 65]])
    # node options 128 (OK) vs 129 (LIMIT)
    opts128 = [{"name": f"--o{i}".encode(), "mode": 0, "effect": 0, "flags": 0, "arg": None} for i in range(128)]
    opts129 = opts128 + [{"name": b"--o128", "mode": 0, "effect": 0, "flags": 0, "arg": None}]
    add({"verb_dirs": [], "nodes": [mk_min_node(options=opts128)]})
    add({"verb_dirs": [], "nodes": [mk_min_node(options=opts129)]})
    # total options 4096 (OK) vs 4097 (LIMIT)
    nodes32 = [mk_min_node(f"v{k}".encode(), options=opts128) for k in range(32)]
    add({"verb_dirs": [], "nodes": nodes32}, [[b"v0"]])
    nodes33 = nodes32 + [mk_min_node(b"extra", options=[{"name": b"--z", "mode": 0, "effect": 0, "flags": 0, "arg": None}])]
    add({"verb_dirs": [], "nodes": nodes33}, [[b"v0"]])
    # option name len 64 (-- + 62 OK) vs 65 (LIMIT), word_style 63 (- + 62 OK) vs 64 (BAD_TABLE)
    add({"verb_dirs": [], "nodes": [mk_min_node(options=[{"name": b"--" + b"a" * 62, "mode": 0, "effect": 0, "flags": 0, "arg": None}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(options=[{"name": b"--" + b"a" * 63, "mode": 0, "effect": 0, "flags": 0, "arg": None}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(flags=NF_WORD_STYLE, options=[{"name": b"-" + b"a" * 62, "mode": 0, "effect": 0, "flags": 0, "arg": None}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(flags=NF_WORD_STYLE, options=[{"name": b"-" + b"a" * 63, "mode": 0, "effect": 0, "flags": 0, "arg": None}])]})
    # long name starting with '.' or '_' (valid!) vs '-' (invalid!)
    add({"verb_dirs": [], "nodes": [mk_min_node(options=[{"name": b"--.", "mode": 0, "effect": 0, "flags": 0, "arg": None}, {"name": b"--_", "mode": 0, "effect": 0, "flags": 0, "arg": None}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(options=[{"name": b"---", "mode": 0, "effect": 0, "flags": 0, "arg": None}])]})
    # slots 4 (OK) vs 5 (LIMIT)
    a_text = {"kind": ARG_TEXT, "flags": 0, "seps": b"", "words": []}
    add({"verb_dirs": [], "nodes": [mk_min_node(max=4, slots=[a_text] * 4)]})
    add({"verb_dirs": [], "nodes": [mk_min_node(max=5, slots=[a_text] * 5)]})
    # seps 4 (OK) vs 5 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[{"kind": ARG_TEXT, "flags": 0, "seps": b":,/@", "words": []}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[{"kind": ARG_TEXT, "flags": 0, "seps": b":,/@=", "words": []}])]})
    # words list 64 (OK) vs 65 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[{"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [f"w{i}".encode() for i in range(64)]}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[{"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [f"w{i}".encode() for i in range(65)]}])]})
    # word string bytes 64 (OK) vs 65 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[{"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [b"x" * 64]}])]})
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[{"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [b"x" * 65]}])]})
    # total words 2048 (OK) vs 2049 (LIMIT): 32 options * 64 words = 2048
    w64 = {"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [b"x"] * 64}
    opts32w = [{"name": f"--w{i}".encode(), "mode": MODE_SEPARATE, "effect": 0, "flags": 0, "arg": w64} for i in range(32)]
    add({"verb_dirs": [], "nodes": [mk_min_node(options=opts32w)]})
    opts33w = opts32w + [{"name": b"--wextra", "mode": MODE_SEPARATE, "effect": 0, "flags": 0, "arg": {"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [b"x"]}}]
    add({"verb_dirs": [], "nodes": [mk_min_node(options=opts33w)]})
    # stages 16 (OK) vs 17 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node()]}, [[b"v"]] * 16)
    add({"verb_dirs": [], "nodes": [mk_min_node()]}, [[b"v"]] * 17)
    # total stage words 512 (OK) vs 513 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node()]}, [[b"v"] + [b"a"] * 511])
    add({"verb_dirs": [], "nodes": [mk_min_node()]}, [[b"v"] + [b"a"] * 512])
    # stage word bytes 4096 (OK) vs 4097 (LIMIT)
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[a_text])]}, [[b"v", b"a" * 4096]])
    add({"verb_dirs": [], "nodes": [mk_min_node(max=1, slots=[a_text])]}, [[b"v", b"a" * 4097]])
    # total stage bytes 24576 (OK) vs 24577 (LIMIT): 6 words of 4096 = 24576
    add({"verb_dirs": [], "nodes": [mk_min_node(max=10, slots=[a_text])]}, [[b"v", b"a" * 4095, b"b" * 4096, b"c" * 4096, b"d" * 4096, b"e" * 4096, b"f" * 4096]])
    add({"verb_dirs": [], "nodes": [mk_min_node(max=10, slots=[a_text])]}, [[b"v", b"a" * 4096, b"b" * 4096, b"c" * 4096, b"d" * 4096, b"e" * 4096, b"f" * 4096]])
    # Allowed-not-bad edge cases (Section 3.2):
    # orphan node, empty words list, repeated words, repeated verbDirs, GROUP with leaf flags, 0 nodes & 0 stages
    add({"verb_dirs": [b"/a/.b", b"/a/..b", b"/a/.b"], "nodes": [
        mk_min_node(path=[b"orphan", b"sub"]),
        mk_min_node(path=[b"grp"], kind=KIND_GROUP, flags=NF_DASHDASH | NF_STDIN | NF_PIPE_STDIN),
        mk_min_node(path=[b"dup"], max=1, slots=[{"kind": ARG_WORD, "flags": 0, "seps": b"", "words": []}, {"kind": ARG_WORD, "flags": 0, "seps": b"", "words": [b"x", b"x"]}]),
    ]}, [[b"dup", b"x"]])
    add({"verb_dirs": [], "nodes": []}, [])

    got = run_batch(bin_path, bodies)
    for idx, (b, g) in enumerate(zip(bodies, got)):
        exp = ref_process_body(b)
        assert g == exp, f"limit/edge test #{idx} mismatch:\n  got={g.hex()}\n  exp={exp.hex()}"
    print(f"PASS limits & bad-table edges: {len(bodies)} cases")


# ---------------------------------------------------------------------------
# 2. Random table & stage generator for differential testing + P4
# ---------------------------------------------------------------------------

def gen_arg(rng: random.Random, allow_target=True) -> dict:
    k = rng.choice([ARG_PATH, ARG_NUMBER, ARG_WORD, ARG_HOST, ARG_URL, ARG_TEXT])
    flags = AF_TARGET if (allow_target and k == ARG_PATH and rng.random() < 0.4) else 0
    seps = bytes(rng.sample([ord(":"), ord("="), ord("@"), ord(",")], rng.randint(0, 3))) if rng.random() < 0.35 else b""
    words = []
    if k == ARG_WORD:
        words = rng.sample([b"fast", b"slow", b"on", b"off", b"auto", b"never", b"123"], rng.randint(0, 4))
    elif k == ARG_URL:
        words = rng.sample([b"http", b"https", b"ftp", b"ssh"], rng.randint(0, 3))
    return {"kind": k, "flags": flags, "seps": seps, "words": words}


def gen_valid_table(rng: random.Random) -> dict:
    vdirs = rng.sample([b"/", b"/bin", b"/usr/bin", b"/demo/bin", b"/opt/a/b"], rng.randint(0, 3))
    nodes = []
    used_paths = set()

    def make_opts(is_group: bool, ws: bool, num_slots: int):
        opts = []
        used_n = set()
        for _ in range(rng.randint(0, 6)):
            if rng.random() < 0.45:
                nm = bytes([ord("-"), ord(rng.choice("abcefghnrxR01"))])
            elif ws and rng.random() < 0.5:
                nm = b"-" + rng.choice([b"name", b"follow", b"max", b"type", b"x1"])
            else:
                nm = b"--" + rng.choice([b"alpha", b"beta", b"mode", b"from", b"out", b"push", b"sel", b"rec", b"dir", b".dot"])
            if nm in used_n:
                continue
            used_n.add(nm)
            mode = rng.choice([MODE_NONE, MODE_ATTACHED, MODE_SEPARATE, MODE_EITHER, MODE_OPTIONAL])
            eff = rng.choice([0, 0, 1, 2, 3])
            fl = 0
            for bit in (OF_REPEATABLE, OF_SENDS, OF_RECURSES, OF_FOLLOWS, OF_SELECTOR):
                if rng.random() < 0.2:
                    fl |= bit
            if not is_group and num_slots >= 2 and rng.random() < 0.25:
                fl |= OF_FILLS_FIRST
            arg = gen_arg(rng) if mode != MODE_NONE else None
            opts.append({"name": nm, "mode": mode, "effect": eff, "flags": fl, "arg": arg})
        return opts

    verbs = rng.sample([b"v0", b"v1", b"tool", b"scan", b"walk", b"get"], rng.randint(1, 4))
    for v in verbs:
        is_grp = rng.random() < 0.4
        fl = 0
        for bit in (NF_DASHDASH, NF_INTERLEAVE, NF_WORD_STYLE, NF_STDIN, NF_SENDS, NF_RECURSES, NF_NEEDS_SELECTOR, NF_PIPE_STDIN):
            if rng.random() < 0.3:
                fl |= bit
        if is_grp:
            nd = {
                "path": [v], "kind": KIND_GROUP, "effect": rng.choice([0, 0, 1, 2, 3]),
                "flags": fl, "min": 0, "max": 0, "slots": [], "options": make_opts(True, bool(fl & NF_WORD_STYLE), 0),
            }
            nodes.append(nd)
            used_paths.add((v,))
            # Add depth 2..4 subcommands
            for sub in rng.sample([b"show", b"set", b"send", b"sub"], rng.randint(1, 3)):
                sub_grp = rng.random() < 0.25
                sfl = rng.randint(0, 255)
                if sub_grp:
                    snd = {
                        "path": [v, sub], "kind": KIND_GROUP, "effect": rng.choice([0, 1, 2, 3]),
                        "flags": sfl, "min": 0, "max": 0, "slots": [], "options": make_opts(True, bool(sfl & NF_WORD_STYLE), 0),
                    }
                    nodes.append(snd)
                    used_paths.add((v, sub))
                    for sub2 in rng.sample([b"run", b"drop"], rng.randint(1, 2)):
                        s2fl = rng.randint(0, 255)
                        ns = rng.randint(0, 3)
                        slots = [gen_arg(rng) for _ in range(ns)]
                        mx = 0 if ns == 0 else rng.randint(1, 6)
                        mn = 0 if ns == 0 else rng.randint(0, mx)
                        nodes.append({
                            "path": [v, sub, sub2], "kind": KIND_LEAF, "effect": rng.choice([0, 1, 2, 3]),
                            "flags": s2fl, "min": mn, "max": mx, "slots": slots,
                            "options": make_opts(False, bool(s2fl & NF_WORD_STYLE), ns),
                        })
                        used_paths.add((v, sub, sub2))
                else:
                    ns = rng.randint(0, 4)
                    slots = [gen_arg(rng) for _ in range(ns)]
                    mx = 0 if ns == 0 else rng.randint(1, 6)
                    mn = 0 if ns == 0 else rng.randint(0, mx)
                    nodes.append({
                        "path": [v, sub], "kind": KIND_LEAF, "effect": rng.choice([0, 0, 1, 2, 3]),
                        "flags": sfl, "min": mn, "max": mx, "slots": slots,
                        "options": make_opts(False, bool(sfl & NF_WORD_STYLE), ns),
                    })
                    used_paths.add((v, sub))
        else:
            ns = rng.randint(0, 4)
            slots = [gen_arg(rng) for _ in range(ns)]
            mx = 0 if ns == 0 else rng.randint(1, 8)
            mn = 0 if ns == 0 else rng.randint(0, mx)
            nodes.append({
                "path": [v], "kind": KIND_LEAF, "effect": rng.choice([0, 0, 1, 2, 3]),
                "flags": fl, "min": mn, "max": mx, "slots": slots,
                "options": make_opts(False, bool(fl & NF_WORD_STYLE), ns),
            })
            used_paths.add((v,))
    t = {"verb_dirs": vdirs, "nodes": nodes}
    assert ref_valid_table(t)
    return t


def gen_stage_for_table(rng: random.Random, table: dict) -> list:
    nd = rng.choice(table["nodes"])
    # Verb word (maybe prefixed with verb_dir or bad dir)
    v = nd["path"][0]
    r = rng.random()
    if r < 0.25 and table["verb_dirs"]:
        d = rng.choice(table["verb_dirs"])
        w0 = (b"/" + v) if d == b"/" else (d + b"/" + v)
    elif r < 0.35:
        w0 = b"/bad/" + v
    else:
        w0 = v
    words = [w0]

    # Collect chain nodes from root to nd
    by_path = {tuple(n["path"]): n for n in table["nodes"]}
    prefixes = [tuple(nd["path"][:k]) for k in range(1, len(nd["path"]) + 1)]

    sample_vals = [
        b"", b"-", b"--", b"a", b"/tmp/x", b"a:b=c@d", b"42", b"-99", b"+0",
        b"1" * 19, b"fast", b"slow", b"on", b"off", b"h.invalid", b"::1",
        b"https://h.invalid/x", b"HTTP://h.invalid/y", b"https://", b"bad{url}",
        b"\x00\x80\xff", b"-a", b"foo=bar:baz", b"x" * 10,
    ]

    for idx, pfx in enumerate(prefixes):
        cur = by_path.get(pfx)
        if idx > 0:
            words.append(pfx[-1])
        if cur is None:
            continue
        # Add 0..4 options for cur
        for _ in range(rng.randint(0, 4)):
            if cur["options"] and rng.random() < 0.85:
                o = rng.choice(cur["options"])
                nm = o["name"]
                if len(nm) == 2 and not (cur["flags"] & NF_WORD_STYLE) and rng.random() < 0.35:
                    # Cluster two short opts or attach value
                    shorts = [x for x in cur["options"] if len(x["name"]) == 2]
                    o2 = rng.choice(shorts)
                    if o["mode"] == MODE_NONE and rng.random() < 0.6:
                        words.append(nm + o2["name"][1:])
                    elif o["mode"] != MODE_NONE and rng.random() < 0.5:
                        words.append(nm + rng.choice([b"5", b"a:b", b"=5", b"fast"]))
                    else:
                        words.append(nm)
                        if o["mode"] in (MODE_SEPARATE, MODE_EITHER) and rng.random() < 0.7:
                            words.append(rng.choice(sample_vals))
                else:
                    if rng.random() < 0.4:
                        words.append(nm + b"=" + rng.choice(sample_vals))
                    else:
                        words.append(nm)
                        if o["mode"] in (MODE_SEPARATE, MODE_EITHER) and rng.random() < 0.7:
                            words.append(rng.choice(sample_vals))
            else:
                words.append(rng.choice([b"--nope", b"-Z", b"---", b"--=x"]))

    if rng.random() < 0.25:
        words.append(b"--")
    for _ in range(rng.randint(0, 5)):
        words.append(rng.choice(sample_vals))
    if rng.random() < 0.15 and nd["options"]:
        # Option after operand!
        words.append(rng.choice(nd["options"])["name"])
    return words


def gen_fitting_val(rng: random.Random, arg: dict, node_flags: int) -> bytes:
    k = arg["kind"]
    if k == ARG_PATH:
        if (node_flags & NF_STDIN) and rng.random() < 0.15:
            return b"-"
        base = rng.choice([b"/a/b", b"file.txt", b"x:y=z", b"dir/sub"])
        if arg["seps"] and rng.random() < 0.5:
            sep = bytes([rng.choice(list(arg["seps"]))])
            base = b"p" + sep + b"q" + sep + b"r"
        return base
    if k == ARG_NUMBER:
        return rng.choice([b"0", b"42", b"+7", b"-123456789012345678"])
    if k == ARG_WORD:
        return rng.choice(arg["words"]) if arg["words"] else b"nope"
    if k == ARG_HOST:
        return rng.choice([b"h.invalid", b"::1", b"a-b_c.0:9"])
    if k == ARG_URL:
        sc = rng.choice(arg["words"]) if arg["words"] else b"http"
        if rng.random() < 0.5:
            sc = sc.upper()
        return sc + b"://h.invalid/x"
    return rng.choice([b"", b"hello", b"a:b=c@d", b"\x00\x80\xff"])


def gen_matching_stage(rng: random.Random, table: dict) -> list:
    leaves = [nd for nd in table["nodes"] if nd["kind"] == KIND_LEAF]
    by_path = {tuple(n["path"]): n for n in table["nodes"]}
    # Only pick leaves whose entire ancestor chain exists in table
    reachable = []
    for nd in leaves:
        ok = True
        for k in range(1, len(nd["path"])):
            if tuple(nd["path"][:k]) not in by_path:
                ok = False
                break
        if ok:
            reachable.append(nd)
    if not reachable:
        return [b"unknown"]
    leaf = rng.choice(reachable)
    v = leaf["path"][0]
    if table["verb_dirs"] and rng.random() < 0.35:
        d = rng.choice(table["verb_dirs"])
        w0 = (b"/" + v) if d == b"/" else (d + b"/" + v)
    else:
        w0 = v
    words = [w0]
    has_ff = False
    for k in range(1, len(leaf["path"]) + 1):
        cur = by_path[tuple(leaf["path"][:k])]
        if k > 1:
            words.append(leaf["path"][k - 1])
        used_on_node = set()
        for _ in range(rng.randint(0, 3)):
            if not cur["options"]:
                break
            o = rng.choice(cur["options"])
            if o["name"] in used_on_node and not (o["flags"] & OF_REPEATABLE):
                continue
            used_on_node.add(o["name"])
            if o["flags"] & OF_FILLS_FIRST:
                has_ff = True
            nm = o["name"]
            m = o["mode"]
            if m == MODE_NONE:
                words.append(nm)
            elif m == MODE_OPTIONAL and rng.random() < 0.5:
                words.append(nm)
            else:
                val = gen_fitting_val(rng, o["arg"], cur["flags"])
                is_short = len(nm) == 2 and not (cur["flags"] & NF_WORD_STYLE)
                if m in (MODE_ATTACHED, MODE_OPTIONAL) or (m == MODE_EITHER and rng.random() < 0.5):
                    if is_short:
                        if val and val[0] != ord("="):
                            words.append(nm + val)
                        elif m == MODE_OPTIONAL:
                            words.append(nm)
                        elif m == MODE_EITHER and not (len(val) >= 2 and val[0] == ord("-")):
                            words.extend([nm, val])
                        else:
                            used_on_node.discard(nm)
                            continue
                    else:
                        words.append(nm + b"=" + val)
                else:
                    if len(val) >= 2 and val[0] == ord("-"):
                        val = b"safeval" if o["arg"]["kind"] in (ARG_PATH, ARG_TEXT) else val
                    if not (len(val) >= 2 and val[0] == ord("-")):
                        words.extend([nm, val])
                    else:
                        used_on_node.discard(nm)
    if (leaf["flags"] & NF_DASHDASH) and rng.random() < 0.25:
        words.append(b"--")
    s = 1 if has_ff else 0
    lo = max(0, leaf["min"] - s)
    hi = max(lo, leaf["max"] - s)
    nops = rng.randint(lo, min(hi, lo + 3))
    for x in range(nops):
        if leaf["slots"]:
            slot = leaf["slots"][min(x + s, len(leaf["slots"]) - 1)]
            words.append(gen_fitting_val(rng, slot, leaf["flags"]))
    return words


def test_differential(bin_path: str, count: int = 1500):
    rng = random.Random(20261225)
    bodies = []
    codes_seen = set()
    # Explicitly add a CANDIDATE_LIMIT (>64) test case and a 4-level group test case
    t_lim = {"verb_dirs": [], "nodes": [mk_min_node(b"c", max=1, slots=[{"kind": ARG_TEXT, "flags": 0, "seps": b":", "words": []}])]}
    bodies.append(enc_req(t_lim, [[b"c", b"a:" * 65 + b"z"]]))
    for i in range(count):
        t = gen_valid_table(rng)
        nstages = rng.randint(0, 4)
        stages = [
            gen_matching_stage(rng, t) if (i % 2 == 0) else gen_stage_for_table(rng, t)
            for _ in range(nstages)
        ]
        bodies.append(enc_req(t, stages))

    got = run_batch(bin_path, bodies)
    for idx, (b, g) in enumerate(zip(bodies, got)):
        exp = ref_process_body(b)
        assert g == exp, f"differential test #{idx} mismatch!\n  got={g.hex()}\n  exp={exp.hex()}"
        if g[0] == STATUS_OK:
            ec = struct.unpack(">H", g[1:3])[0]
            p = 3
            for _ in range(ec):
                codes_seen.add(g[p + 1])
                pc = struct.unpack(">H", g[p + 5:p + 7])[0]
                p += 7 + 5 * pc
    print(f"PASS differential oracle: {count} multi-stage requests ({len(codes_seen)}/22 distinct codes hit)")


# ---------------------------------------------------------------------------
# 3. P4 Shrinking Property Tests
# ---------------------------------------------------------------------------

def shrink_table(rng: random.Random, t: dict) -> dict:
    t2 = copy.deepcopy(t)
    # Remove random verb_dirs
    t2["verb_dirs"] = [d for d in t2["verb_dirs"] if rng.random() < 0.65]
    # Remove random nodes
    t2["nodes"] = [nd for nd in t2["nodes"] if rng.random() < 0.75]
    for nd in t2["nodes"]:
        # Remove random options
        nd["options"] = [o for o in nd["options"] if rng.random() < 0.75]
        # Remove random words from slots and option args
        for s in nd["slots"]:
            if s["words"]:
                s["words"] = [w for w in s["words"] if rng.random() < 0.7]
        for o in nd["options"]:
            if o["arg"] and o["arg"]["words"]:
                o["arg"]["words"] = [w for w in o["arg"]["words"] if rng.random() < 0.7]
    return t2


def parse_ok_entries(resp: bytes):
    assert resp[0] == STATUS_OK
    n = struct.unpack(">H", resp[1:3])[0]
    p = 3
    entries = []
    for _ in range(n):
        cls, code, det, word, pc = struct.unpack(">BBBHH", resp[p:p + 7])
        p += 7
        paths = []
        for _ in range(pc):
            pw, poff, pf = struct.unpack(">HHB", resp[p:p + 5])
            p += 5
            paths.append((pw, poff, pf))
        entries.append((cls, code, det, word, paths))
    assert p == len(resp)
    return entries


def test_p4_property(bin_path: str, count: int = 500):
    rng = random.Random(424242)
    bodies_big = []
    bodies_small = []
    for _ in range(count):
        t = gen_valid_table(rng)
        t_small = shrink_table(rng, t)
        assert ref_valid_table(t_small)
        stages = [
            gen_matching_stage(rng, t_small) if (rng.random() < 0.75 and t_small["nodes"]) else gen_stage_for_table(rng, t)
            for _ in range(rng.randint(1, 3))
        ]
        bodies_big.append(enc_req(t, stages))
        bodies_small.append(enc_req(t_small, stages))

    res_big = run_batch(bin_path, bodies_big)
    res_small = run_batch(bin_path, bodies_small)
    non_unk_checked = 0
    for idx, (rb, rs) in enumerate(zip(res_big, res_small)):
        eb = parse_ok_entries(rb)
        es = parse_ok_entries(rs)
        assert len(eb) == len(es)
        for j, (b_ent, s_ent) in enumerate(zip(eb, es)):
            if s_ent[0] != 4:
                non_unk_checked += 1
                assert b_ent == s_ent, f"P4 VIOLATION at case {idx} stage {j}: small={s_ent}, big={b_ent}"
    print(f"PASS P4 shrinking property: {count} pairs ({non_unk_checked} non-UNKNOWN stage entries verified identical)")


# ---------------------------------------------------------------------------
# 4. Wrapper W1-W5 Streaming / Partial-Read / Flush Tests
# ---------------------------------------------------------------------------

def test_wrapper_streaming(bin_path: str):
    req1 = enc_req({"verb_dirs": [], "nodes": [mk_min_node(b"demo")]}, [[b"demo"]])
    req2 = bytes([0x02, 0xFF, 0x00])
    exp1 = ref_process_body(req1)
    exp2 = ref_process_body(req2)

    # (a) Interactive per-frame flush (W4): send frame 1, wait for full response 1 BEFORE sending frame 2!
    proc = subprocess.Popen([bin_path], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    f1 = struct.pack(">I", len(req1)) + req1
    # Feed frame 1 in tiny 1-byte chunks!
    for i in range(len(f1)):
        proc.stdin.write(f1[i:i + 1])
        proc.stdin.flush()
    rready, _, _ = select.select([proc.stdout], [], [], 5.0)
    assert rready, "W4 failure: response 1 not flushed before frame 2!"
    hdr1 = proc.stdout.read(4)
    l1 = struct.unpack(">I", hdr1)[0]
    got1 = proc.stdout.read(l1)
    assert got1 == exp1, f"W4/W5 mismatch on frame 1: {got1.hex()} != {exp1.hex()}"

    # Now send frame 2 and close stdin -> clean exit 0 (W2)
    f2 = struct.pack(">I", len(req2)) + req2
    proc.stdin.write(f2)
    proc.stdin.flush()
    proc.stdin.close()
    hdr2 = proc.stdout.read(4)
    l2 = struct.unpack(">I", hdr2)[0]
    got2 = proc.stdout.read(l2)
    assert got2 == exp2
    assert proc.stdout.read() == b""
    assert proc.wait(timeout=5) == 0

    # (b) Valid frame followed by bad frame tail -> response 1 written, NO response 2, exit 2 (W3)
    bad_tails = [
        b"\x00",                          # 1-byte truncated header
        b"\x00\x00",                      # 2-byte truncated header
        b"\x00\x00\x00",                  # 3-byte truncated header
        struct.pack(">I", 0),             # length == 0
        struct.pack(">I", 262145),        # length == 262145
        struct.pack(">I", 10) + b"\x01" * 9,  # truncated body
        struct.pack(">I", 10),            # 0-byte body
    ]
    for tidx, tail in enumerate(bad_tails):
        p = subprocess.run([bin_path], input=f1 + tail, capture_output=True)
        assert p.returncode == 2, f"W3 tail #{tidx}: expected exit 2, got {p.returncode}"
        assert p.stdout == struct.pack(">I", len(exp1)) + exp1, f"W3 tail #{tidx}: unexpected stdout {p.stdout.hex()}"

    # (c) Empty stdin -> exit 0, empty stdout (W2)
    p = subprocess.run([bin_path], input=b"", capture_output=True)
    assert p.returncode == 0 and p.stdout == b""
    print("PASS wrapper W1-W5 streaming, 1-byte reads, per-frame flush, and bad-tail exits")


# ---------------------------------------------------------------------------
# 5. Throughput Benchmark
# ---------------------------------------------------------------------------

def run_benchmark(bin_path: str, n_frames: int = 2000):
    rng = random.Random(999)
    t = gen_valid_table(rng)
    bodies = [enc_req(t, [gen_stage_for_table(rng, t), gen_stage_for_table(rng, t)]) for _ in range(n_frames)]
    inp = b"".join(struct.pack(">I", len(b)) + b for b in bodies)
    t0 = time.perf_counter()
    p = subprocess.run([bin_path], input=inp, capture_output=True)
    dt = time.perf_counter() - t0
    assert p.returncode == 0
    fps = n_frames / dt if dt > 0 else 0
    mb_s = (len(inp) / (1024 * 1024)) / dt if dt > 0 else 0
    print(f"BENCHMARK: {n_frames} multi-stage frames ({len(inp)/1024:.1f} KiB) in {dt:.3f}s = {fps:.0f} frames/s ({mb_s:.1f} MiB/s)")


def main():
    bin_path = sys.argv[1]
    test_limits_and_bad_table_edges(bin_path)
    test_differential(bin_path, 1500)
    test_p4_property(bin_path, 500)
    test_wrapper_streaming(bin_path)
    run_benchmark(bin_path, 2000)
    print("ALL DIFFERENTIAL, P4, STREAMING, AND BENCHMARK TESTS PASSED!")


if __name__ == "__main__":
    main()
