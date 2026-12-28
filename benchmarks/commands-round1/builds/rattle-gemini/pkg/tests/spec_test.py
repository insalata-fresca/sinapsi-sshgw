#!/usr/bin/env python3
"""Comprehensive specification test suite for commands."""

import copy
import os
import random
import struct
import subprocess
import sys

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

CODES = {
    "UNDERSTOOD": 0x00,
    "UNKNOWN_VERB": 0x01,
    "VERB_DIRECTORY": 0x02,
    "UNKNOWN_SUBCOMMAND": 0x03,
    "MISSING_SUBCOMMAND": 0x04,
    "UNKNOWN_OPTION": 0x05,
    "UNEXPECTED_VALUE": 0x06,
    "MISSING_VALUE": 0x07,
    "VALUE_FORM": 0x08,
    "OPTION_LIKE_VALUE": 0x09,
    "REPEATED_OPTION": 0x0A,
    "DASHDASH_REFUSED": 0x0B,
    "OPTION_AFTER_OPERAND": 0x0C,
    "BAD_ARGUMENT": 0x0D,
    "TOO_FEW_OPERANDS": 0x0E,
    "TOO_MANY_OPERANDS": 0x0F,
    "CANDIDATE_LIMIT": 0x10,
    "FORBIDDEN_EFFECT": 0x11,
    "SELECTOR_MISSING": 0x12,
    "SENDS_AFTER_PIPE": 0x13,
    "FOLLOWS_LINKS": 0x14,
    "NO_TARGET": 0x15,
}
CODE_NAMES = {v: k for k, v in CODES.items()}


def enc_bytes(b: bytes) -> bytes:
    if isinstance(b, str):
        b = b.encode("latin1")
    return struct.pack(">H", len(b)) + b


def enc_list(items) -> bytes:
    return struct.pack(">H", len(items)) + b"".join(items)


def enc_arg(arg: dict) -> bytes:
    return (
        struct.pack(">BB", arg["kind"], arg.get("flags", 0))
        + enc_bytes(arg.get("seps", b""))
        + enc_list([enc_bytes(w) for w in arg.get("words", [])])
    )


def enc_opt(opt: dict) -> bytes:
    out = enc_bytes(opt["name"]) + struct.pack(
        ">BBB", opt["mode"], opt.get("effect", 0), opt.get("flags", 0)
    )
    if opt["mode"] != MODE_NONE:
        out += enc_arg(opt["arg"])
    return out


def enc_node(node: dict) -> bytes:
    return (
        enc_list([enc_bytes(w) for w in node["path"]])
        + struct.pack(
            ">BBBHH",
            node["kind"],
            node.get("effect", 0),
            node.get("flags", 0),
            node.get("min", 0),
            node.get("max", 0),
        )
        + enc_list([enc_arg(a) for a in node.get("slots", [])])
        + enc_list([enc_opt(o) for o in node.get("options", [])])
    )


def enc_request(table: dict, stages: list, op: int = OP_ANALYZE) -> bytes:
    return (
        struct.pack(">B", op)
        + enc_list([enc_bytes(d) for d in table["verbDirs"]])
        + enc_list([enc_node(n) for n in table["nodes"]])
        + enc_list([enc_list([enc_bytes(w) for w in st]) for st in stages])
    )


def frame(body: bytes) -> bytes:
    return struct.pack(">I", len(body)) + body


def dec_response(body: bytes):
    assert len(body) >= 1
    status = body[0]
    if status != STATUS_OK:
        assert len(body) == 1, f"error response should be 1 byte, got {body.hex()}"
        return (status, None)
    pos = 1
    (count,) = struct.unpack(">H", body[pos : pos + 2])
    pos += 2
    entries = []
    for _ in range(count):
        cls, code, detail, word, pcount = struct.unpack(">BBBHH", body[pos : pos + 7])
        pos += 7
        paths = []
        for _ in range(pcount):
            pw, po, pf = struct.unpack(">HHB", body[pos : pos + 5])
            pos += 5
            paths.append((pw, po, pf))
        entries.append((cls, code, detail, word, paths))
    assert pos == len(body), f"trailing bytes in response: {pos} != {len(body)}"
    return (status, entries)


def run_frames(binary: str, raw_input: bytes, expected_exit: int = 0):
    p = subprocess.run([binary], input=raw_input, capture_output=True, timeout=30)
    assert p.returncode == expected_exit, (
        f"exit code {p.returncode} != {expected_exit}, stderr={p.stderr!r}"
    )
    out = p.stdout
    pos = 0
    responses = []
    while pos < len(out):
        assert pos + 4 <= len(out), f"truncated response header at {pos}"
        (length,) = struct.unpack(">I", out[pos : pos + 4])
        pos += 4
        assert pos + length <= len(out), f"truncated response body at {pos}"
        responses.append(out[pos : pos + length])
        pos += length
    return responses


def spec_table():
    return {
        "verbDirs": [b"/demo/bin"],
        "nodes": [
            {
                "path": [b"demo"],
                "kind": KIND_LEAF,
                "flags": NF_DASHDASH | NF_INTERLEAVE | NF_STDIN,
                "min": 0,
                "max": 3,
                "slots": [{"kind": ARG_PATH}],
                "options": [
                    {"name": b"-a", "mode": MODE_NONE},
                    {"name": b"-b", "mode": MODE_NONE, "flags": OF_REPEATABLE},
                    {"name": b"-n", "mode": MODE_EITHER, "arg": {"kind": ARG_NUMBER}},
                    {"name": b"-x", "mode": MODE_SEPARATE, "arg": {"kind": ARG_TEXT}},
                    {"name": b"--alpha", "mode": MODE_NONE},
                    {"name": b"--alpha-two", "mode": MODE_NONE},
                    {
                        "name": b"--mode",
                        "mode": MODE_EITHER,
                        "arg": {"kind": ARG_WORD, "words": [b"fast", b"slow"]},
                    },
                    {
                        "name": b"--color",
                        "mode": MODE_OPTIONAL,
                        "arg": {"kind": ARG_WORD, "words": [b"never", b"auto"]},
                    },
                    {"name": b"--from", "mode": MODE_ATTACHED, "arg": {"kind": ARG_PATH}},
                    {
                        "name": b"--head",
                        "mode": MODE_EITHER,
                        "arg": {"kind": ARG_TEXT, "seps": b"@="},
                    },
                    {"name": b"--push", "mode": MODE_NONE, "flags": OF_SENDS},
                    {
                        "name": b"--save",
                        "mode": MODE_SEPARATE,
                        "effect": 1,
                        "arg": {"kind": ARG_PATH},
                    },
                    {"name": b"--wipe", "mode": MODE_NONE, "effect": 2},
                    {"name": b"--unsafe", "mode": MODE_NONE, "effect": 3},
                ],
            },
            {
                "path": [b"scan"],
                "kind": KIND_LEAF,
                "flags": NF_INTERLEAVE | NF_STDIN | NF_PIPE_STDIN,
                "min": 1,
                "max": 512,
                "slots": [
                    {"kind": ARG_TEXT},
                    {"kind": ARG_PATH, "flags": AF_TARGET},
                ],
                "options": [
                    {"name": b"-r", "mode": MODE_NONE, "flags": OF_RECURSES},
                    {"name": b"-R", "mode": MODE_NONE, "flags": OF_RECURSES | OF_FOLLOWS},
                    {
                        "name": b"-e",
                        "mode": MODE_EITHER,
                        "flags": OF_REPEATABLE | OF_FILLS_FIRST,
                        "arg": {"kind": ARG_TEXT},
                    },
                ],
            },
            {
                "path": [b"walk"],
                "kind": KIND_LEAF,
                "flags": NF_INTERLEAVE | NF_WORD_STYLE | NF_RECURSES,
                "min": 0,
                "max": 16,
                "slots": [{"kind": ARG_PATH, "flags": AF_TARGET}],
                "options": [
                    {"name": b"-a", "mode": MODE_NONE},
                    {"name": b"-b", "mode": MODE_NONE},
                    {
                        "name": b"-name",
                        "mode": MODE_SEPARATE,
                        "flags": OF_REPEATABLE,
                        "arg": {"kind": ARG_TEXT},
                    },
                    {"name": b"-follow", "mode": MODE_NONE, "flags": OF_FOLLOWS},
                    {"name": b"-purge", "mode": MODE_NONE, "effect": 2},
                ],
            },
            {
                "path": [b"tool"],
                "kind": KIND_GROUP,
                "options": [
                    {"name": b"-C", "mode": MODE_SEPARATE, "arg": {"kind": ARG_PATH}},
                    {"name": b"--quiet", "mode": MODE_NONE},
                ],
            },
            {
                "path": [b"tool", b"show"],
                "kind": KIND_LEAF,
                "flags": NF_NEEDS_SELECTOR,
                "min": 0,
                "max": 1,
                "slots": [{"kind": ARG_TEXT}],
                "options": [
                    {"name": b"--brief", "mode": MODE_NONE, "flags": OF_SELECTOR},
                    {"name": b"--long", "mode": MODE_NONE},
                ],
            },
            {
                "path": [b"tool", b"send"],
                "kind": KIND_LEAF,
                "flags": NF_SENDS,
                "min": 1,
                "max": 1,
                "slots": [{"kind": ARG_HOST}],
                "options": [],
            },
            {
                "path": [b"tool", b"set"],
                "kind": KIND_LEAF,
                "effect": 1,
                "min": 1,
                "max": 2,
                "slots": [
                    {"kind": ARG_WORD, "words": [b"on", b"off"]},
                    {"kind": ARG_PATH},
                ],
                "options": [],
            },
            {
                "path": [b"tool", b"drop"],
                "kind": KIND_LEAF,
                "effect": 3,
                "min": 0,
                "max": 0,
                "slots": [],
                "options": [],
            },
            {
                "path": [b"get"],
                "kind": KIND_LEAF,
                "min": 1,
                "max": 1,
                "slots": [{"kind": ARG_URL, "words": [b"https"]}],
                "options": [],
            },
        ],
    }


def parse_stage_words(s: str):
    parts = s.split(" ")
    out = []
    for p in parts:
        if p == '""':
            out.append(b"")
        elif "@{64}x" in p:
            out.append(p.replace("@{64}x", "@" * 64 + "x").encode("latin1"))
        elif "@{65}x" in p:
            out.append(p.replace("@{65}x", "@" * 65 + "x").encode("latin1"))
        else:
            out.append(p.encode("latin1"))
    return out


def parse_paths(s: str):
    if s == "-":
        return []
    if s == "1:8 to 1:71":
        return [(1, o, 0) for o in range(8, 72)]
    out = []
    for tok in s.split(" "):
        rec = tok.endswith("r")
        if rec:
            tok = tok[:-1]
        w, o = tok.split(":")
        out.append((int(w), int(o), PF_RECURSIVE if rec else 0))
    return out


def test_section_9_2(binary: str):
    tbl = spec_table()
    cases = [
        # the verb
        (0, "demo", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "/demo/bin/demo", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "/demo/bin//demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        (0, "/demo/other/demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        (0, "./demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        (0, "/demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        (0, "/demo/bin/", 4, "UNKNOWN_VERB", 0, 0, "-"),
        (0, "Demo", 4, "UNKNOWN_VERB", 0, 0, "-"),
        (0, "dem", 4, "UNKNOWN_VERB", 0, 0, "-"),
        (0, '""', 4, "UNKNOWN_VERB", 0, 0, "-"),
        (0, "tool/show", 4, "VERB_DIRECTORY", 0, 0, "-"),
        # clusters
        (0, "demo -ab", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -bb -b", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -abq", 4, "UNKNOWN_OPTION", ord("q"), 1, "-"),
        (0, "demo -aa", 4, "REPEATED_OPTION", 0, 1, "-"),
        (0, "demo -a -a", 4, "REPEATED_OPTION", 0, 2, "-"),
        (0, "demo -n5", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -an5", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -an 5", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -n=5", 4, "VALUE_FORM", 0, 1, "-"),
        (0, "demo -na", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "demo -n x", 4, "BAD_ARGUMENT", 0, 2, "-"),
        (0, "demo -n", 4, "MISSING_VALUE", 0, 1, "-"),
        (0, "demo -n -a", 4, "OPTION_LIKE_VALUE", 0, 2, "-"),
        (0, "demo -n -5", 4, "OPTION_LIKE_VALUE", 0, 2, "-"),
        (0, "demo -n-5", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -n -", 4, "BAD_ARGUMENT", 0, 2, "-"),
        (0, "demo -a=1", 4, "UNKNOWN_OPTION", ord("="), 1, "-"),
        (0, "demo -x v", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, 'demo -x ""', 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo -xv", 4, "VALUE_FORM", 0, 1, "-"),
        # long options
        (0, "demo --alpha", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --alph", 4, "UNKNOWN_OPTION", 0, 1, "-"),
        (0, "demo --alpha-t", 4, "UNKNOWN_OPTION", 0, 1, "-"),
        (0, "demo --ALPHA", 4, "UNKNOWN_OPTION", 0, 1, "-"),
        (0, "demo --alpha=1", 4, "UNEXPECTED_VALUE", 0, 1, "-"),
        (0, "demo --mode=fast", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --mode fast", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --mode=Fast", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "demo --mode=", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "demo --mode", 4, "MISSING_VALUE", 0, 1, "-"),
        (0, "demo --color", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --color=never", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --color never", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "demo --from /demo/a", 4, "MISSING_VALUE", 0, 1, "-"),
        (0, "demo --save=/demo/a", 4, "VALUE_FORM", 0, 1, "-"),
        # operands, two dashes, stdin
        (0, "demo /demo/a", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0"),
        (0, "demo a b c", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0 2:0 3:0"),
        (0, "demo a b c d", 4, "TOO_MANY_OPERANDS", 0, 4, "-"),
        (0, "demo a -b c", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0 3:0"),
        (0, "demo -- -a", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "demo -- --", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "demo a -- b", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0 3:0"),
        (0, "demo -", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo - a", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, 'demo ""', 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "get -- https://h.invalid/a", 4, "DASHDASH_REFUSED", 0, 1, "-"),
        # paths inside words
        (0, "demo --from=/demo/a", 0, "UNDERSTOOD", 0, 0xFFFF, "1:7"),
        (0, "demo --from=-", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --head=/demo/a", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --head=@/demo/a", 0, "UNDERSTOOD", 0, 0xFFFF, "1:8"),
        (0, "demo --head k=@/demo/a", 0, "UNDERSTOOD", 0, 0xFFFF, "2:2 2:3"),
        (0, "demo --head=a@", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --head=@{64}x", 0, "UNDERSTOOD", 0, 0xFFFF, "1:8 to 1:71"),
        (0, "demo --head=@{65}x", 4, "CANDIDATE_LIMIT", 0, 0xFFFF, "-"),
        (0, "demo b --head @a c", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0 3:1 4:0"),
        # effects
        (0, "demo --save /demo/a", 1, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "demo --wipe", 2, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "demo --wipe --save x -a", 2, "UNDERSTOOD", 0, 0xFFFF, "3:0"),
        (0, "demo --unsafe", 3, "FORBIDDEN_EFFECT", 0, 1, "-"),
        (0, "demo --wipe --unsafe", 3, "FORBIDDEN_EFFECT", 0, 2, "-"),
        (0, "demo --unsafe --nope", 4, "UNKNOWN_OPTION", 0, 2, "-"),
        (0, "demo -- --wipe", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "tool set on", 1, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "tool set off /demo/a", 1, "UNDERSTOOD", 0, 0xFFFF, "3:0"),
        (0, "tool set up", 4, "BAD_ARGUMENT", 0, 2, "-"),
        (0, "tool drop", 3, "FORBIDDEN_EFFECT", 0, 1, "-"),
        (0, "tool drop x", 4, "TOO_MANY_OPERANDS", 0, 2, "-"),
        (0, "walk /demo/log -purge", 2, "UNDERSTOOD", 0, 0xFFFF, "1:0r"),
        # groups and selectors
        (0, "tool", 4, "MISSING_SUBCOMMAND", 0, 0xFFFF, "-"),
        (0, "tool --quiet", 4, "MISSING_SUBCOMMAND", 0, 0xFFFF, "-"),
        (0, "tool nope", 4, "UNKNOWN_SUBCOMMAND", 0, 1, "-"),
        (0, "tool - show", 4, "UNKNOWN_SUBCOMMAND", 0, 1, "-"),
        (0, "tool -- show", 4, "DASHDASH_REFUSED", 0, 1, "-"),
        (0, "tool -C /demo/a show --brief", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "tool -C - show --brief", 4, "BAD_ARGUMENT", 0, 2, "-"),
        (0, "tool show --brief -C /demo/a", 4, "UNKNOWN_OPTION", ord("C"), 3, "-"),
        (0, "tool show", 3, "SELECTOR_MISSING", 0, 0xFFFF, "-"),
        (0, "tool show --long", 3, "SELECTOR_MISSING", 0, 0xFFFF, "-"),
        (0, "tool show x --brief", 4, "OPTION_AFTER_OPERAND", 0, 3, "-"),
        (0, "tool show x --", 4, "OPTION_AFTER_OPERAND", 0, 3, "-"),
        # sending
        (0, "tool send h.invalid", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (1, "tool send h.invalid", 3, "SENDS_AFTER_PIPE", 0, 0xFFFF, "-"),
        (0, "demo --push", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (1, "demo --push", 3, "SENDS_AFTER_PIPE", 0, 0xFFFF, "-"),
        (1, "demo --push --unsafe", 3, "FORBIDDEN_EFFECT", 0, 2, "-"),
        (1, "demo", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "tool send h/1", 4, "BAD_ARGUMENT", 0, 2, "-"),
        (0, "tool send -h", 4, "UNKNOWN_OPTION", ord("h"), 2, "-"),
        (0, "tool send .h", 4, "BAD_ARGUMENT", 0, 2, "-"),
        # walks and fills_first
        (0, "scan pat /demo/a", 0, "UNDERSTOOD", 0, 0xFFFF, "2:0"),
        (0, "scan -r pat /demo/log", 0, "UNDERSTOOD", 0, 0xFFFF, "3:0r"),
        (0, "scan -r pat a b", 0, "UNDERSTOOD", 0, 0xFFFF, "3:0r 4:0r"),
        (0, "scan -r pat", 3, "NO_TARGET", 0, 0xFFFF, "-"),
        (1, "scan -r pat", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (1, "scan -R pat", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "scan -R pat", 3, "FOLLOWS_LINKS", 0, 0xFFFF, "-"),
        (1, "scan -R pat a", 3, "FOLLOWS_LINKS", 0, 0xFFFF, "-"),
        (0, "scan -r pat -", 3, "NO_TARGET", 0, 0xFFFF, "-"),
        (0, "scan -e pat a", 0, "UNDERSTOOD", 0, 0xFFFF, "3:0"),
        (0, "scan -epat -e q a -r", 0, "UNDERSTOOD", 0, 0xFFFF, "4:0r"),
        (0, "scan a -e pat", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0"),
        (0, "scan -e pat", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "scan", 4, "TOO_FEW_OPERANDS", 0, 0xFFFF, "-"),
        # word_style
        (0, "walk a -name x", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0r"),
        (0, "walk a -name x -name y -a -b", 0, "UNDERSTOOD", 0, 0xFFFF, "1:0r"),
        (0, "walk a -nam x", 4, "UNKNOWN_OPTION", 0, 2, "-"),
        (0, "walk a -ab", 4, "UNKNOWN_OPTION", 0, 2, "-"),
        (0, "walk a -name=x", 4, "VALUE_FORM", 0, 2, "-"),
        (0, "walk a -follow", 3, "FOLLOWS_LINKS", 0, 0xFFFF, "-"),
        (0, "walk", 3, "NO_TARGET", 0, 0xFFFF, "-"),
        # hosts and urls
        (0, "get https://h.invalid/a", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "get HTTPS://h.invalid/a", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        (0, "get https://", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "get h.invalid", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "get other://h.invalid/", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "get https://h.invalid/{a}", 4, "BAD_ARGUMENT", 0, 1, "-"),
        (0, "get https://a.invalid https://b.invalid", 4, "TOO_MANY_OPERANDS", 0, 2, "-"),
    ]

    # Batch all frames into a single process invocation (also tests multi-frame!)
    raw = b""
    for pos, stage_str, *_ in cases:
        words = parse_stage_words(stage_str)
        stages = [[b"demo"], words] if pos == 1 else [words]
        raw += frame(enc_request(tbl, stages))

    resps = run_frames(binary, raw, expected_exit=0)
    assert len(resps) == len(cases)
    for idx, (resp, case) in enumerate(zip(resps, cases)):
        pos, stage_str, exp_cls, exp_code_name, exp_det, exp_word, exp_paths_str = case
        status, entries = dec_response(resp)
        assert status == STATUS_OK, f"case {idx} ({stage_str}): status={status}"
        entry = entries[pos]
        exp = (exp_cls, CODES[exp_code_name], exp_det, exp_word, parse_paths(exp_paths_str))
        assert entry == exp, (
            f"case {idx} (pos={pos}, {stage_str!r}):\n"
            f"  got: {entry}\n"
            f"  exp: {exp}"
        )
    print(f"PASS section 9.2: {len(cases)} cases")


def test_section_9_3(binary: str):
    def mod_table(change):
        t = copy.deepcopy(spec_table())
        if change == "verbdirs=/":
            t["verbDirs"] = [b"/"]
        elif change == "remove verbdirs /demo/bin":
            t["verbDirs"] = []
        elif change == "remove demo --alpha-two":
            for n in t["nodes"]:
                if n["path"] == [b"demo"]:
                    n["options"] = [o for o in n["options"] if o["name"] != b"--alpha-two"]
        elif change == "remove demo -n":
            for n in t["nodes"]:
                if n["path"] == [b"demo"]:
                    n["options"] = [o for o in n["options"] if o["name"] != b"-n"]
        elif change == "remove tool/show":
            t["nodes"] = [n for n in t["nodes"] if n["path"] != [b"tool", b"show"]]
        elif change == "remove tool":
            t["nodes"] = [n for n in t["nodes"] if n["path"] != [b"tool"]]
        else:
            raise ValueError(change)
        return t

    variants = [
        ("verbdirs=/", 0, "/demo", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        ("verbdirs=/", 0, "//demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        ("verbdirs=/", 0, "demo", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        ("verbdirs=/", 0, "/demo/bin/demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        ("remove verbdirs /demo/bin", 0, "/demo/bin/demo", 4, "VERB_DIRECTORY", 0, 0, "-"),
        ("remove demo --alpha-two", 0, "demo --alpha-t", 4, "UNKNOWN_OPTION", 0, 1, "-"),
        ("remove demo --alpha-two", 0, "demo --alpha", 0, "UNDERSTOOD", 0, 0xFFFF, "-"),
        ("remove demo -n", 0, "demo -an5", 4, "UNKNOWN_OPTION", ord("n"), 1, "-"),
        ("remove tool/show", 0, "tool show --brief", 4, "UNKNOWN_SUBCOMMAND", 0, 1, "-"),
        ("remove tool", 0, "tool show --brief", 4, "UNKNOWN_VERB", 0, 0, "-"),
    ]
    raw = b""
    for chg, pos, st, *_ in variants:
        raw += frame(enc_request(mod_table(chg), [parse_stage_words(st)]))
    resps = run_frames(binary, raw, expected_exit=0)
    assert len(resps) == len(variants)
    for idx, (resp, case) in enumerate(zip(resps, variants)):
        chg, pos, st, exp_cls, exp_code, exp_det, exp_word, exp_paths = case
        status, entries = dec_response(resp)
        assert status == STATUS_OK
        exp = (exp_cls, CODES[exp_code], exp_det, exp_word, parse_paths(exp_paths))
        assert entries[0] == exp, f"variant {idx} ({chg}, {st}): got {entries[0]} != {exp}"
    print(f"PASS section 9.3: {len(variants)} variants")


def test_section_9_4_and_9_5(binary: str):
    base_hex = (
        "01 0000 0001 "
        "0001 0004 64656d6f 00 00 00 0000 0000 0000 0000 "
        "0001 0001 0004 64656d6f"
    )
    base = bytes.fromhex(base_hex)
    base_tbl = {
        "verbDirs": [],
        "nodes": [{"path": [b"demo"], "kind": KIND_LEAF, "min": 0, "max": 0}],
    }
    assert enc_request(base_tbl, [[b"demo"]]) == base

    # 9.4 status tests
    status_cases = [
        ("none", base, bytes.fromhex("00 0001 00 00 00 FFFF 0000")),
        ("no stage", enc_request(base_tbl, []), bytes.fromhex("00 0000")),
        ("op 02", bytes([0x02]) + base[1:], bytes.fromhex("02")),
        ("extra byte", base + b"\x00", bytes.fromhex("01")),
        ("empty stage", enc_request(base_tbl, [[]]), bytes.fromhex("01")),
        (
            "node effect 04",
            enc_request(
                {
                    "verbDirs": [],
                    "nodes": [{"path": [b"demo"], "kind": KIND_LEAF, "effect": 4}],
                },
                [[b"demo"]],
            ),
            bytes.fromhex("01"),
        ),
        ("17 stages", enc_request(base_tbl, [[b"demo"]] * 17), bytes.fromhex("03")),
        (
            "node twice",
            enc_request(
                {
                    "verbDirs": [],
                    "nodes": [
                        {"path": [b"demo"], "kind": KIND_LEAF},
                        {"path": [b"demo"], "kind": KIND_LEAF},
                    ],
                },
                [[b"demo"]],
            ),
            bytes.fromhex("04"),
        ),
        (
            "bad option -ab",
            enc_request(
                {
                    "verbDirs": [],
                    "nodes": [
                        {
                            "path": [b"demo"],
                            "kind": KIND_LEAF,
                            "options": [{"name": b"-ab", "mode": MODE_NONE}],
                        }
                    ],
                },
                [[b"demo"]],
            ),
            bytes.fromhex("04"),
        ),
        (
            "17 stages + extra byte",
            enc_request(base_tbl, [[b"demo"]] * 17) + b"\x00",
            bytes.fromhex("01"),
        ),
        (
            "17 stages + node twice",
            enc_request(
                {
                    "verbDirs": [],
                    "nodes": [
                        {"path": [b"demo"], "kind": KIND_LEAF},
                        {"path": [b"demo"], "kind": KIND_LEAF},
                    ],
                },
                [[b"demo"]] * 17,
            ),
            bytes.fromhex("03"),
        ),
    ]
    raw = b"".join(frame(b) for _, b, _ in status_cases)
    resps = run_frames(binary, raw, expected_exit=0)
    assert len(resps) == len(status_cases)
    for (name, _, exp), got in zip(status_cases, resps):
        assert got == exp, f"9.4 {name}: got {got.hex()} != {exp.hex()}"
    print(f"PASS section 9.4: {len(status_cases)} cases")

    # 9.5 length tests
    assert run_frames(binary, b"", expected_exit=0) == []
    assert run_frames(binary, struct.pack(">I", 0), expected_exit=2) == []
    assert run_frames(binary, struct.pack(">I", 65537) + b"\x00" * 65537, expected_exit=0) == [b"\x02"]
    assert run_frames(binary, struct.pack(">I", 262144) + b"\x00" * 262144, expected_exit=0) == [b"\x02"]
    assert run_frames(binary, struct.pack(">I", 262145) + b"\x00" * 262145, expected_exit=2) == []
    # Truncated header / body
    assert run_frames(binary, b"\x00\x00", expected_exit=2) == []
    assert run_frames(binary, struct.pack(">I", 5) + b"\x02\x00", expected_exit=2) == []
    # Valid frame followed by truncated frame: first response emitted, exit 2
    assert run_frames(binary, frame(base) + b"\x00\x00\x00", expected_exit=2) == [
        bytes.fromhex("00 0001 00 00 00 FFFF 0000")
    ]
    print("PASS section 9.5 + framing edge cases")


def test_extra_edge_cases(binary: str):
    # Bad table rules 1..7, limit boundaries, number/host/url boundaries, etc.
    def req_status(tbl, stages=None):
        if stages is None:
            stages = [[b"demo"]]
        resps = run_frames(binary, frame(enc_request(tbl, stages)), expected_exit=0)
        return resps[0][0]

    # Rule 1: verbDirs
    good_dirs = [b"/", b"/a", b"/a/b", b"/a/.hidden", b"/a/..x", b"/a/..."]
    bad_dirs = [b"", b"a", b"//", b"/a/", b"/a//b", b"/.", b"/..", b"/a/./b", b"/a/../b", b"/a/.", b"/a/..", b"/a b", b"/a\x7f"]
    for d in good_dirs:
        assert req_status({"verbDirs": [d], "nodes": []}, []) == STATUS_OK, f"good verbDir rejected: {d!r}"
    for d in bad_dirs:
        assert req_status({"verbDirs": [d], "nodes": []}, []) == STATUS_BAD_TABLE, f"bad verbDir accepted: {d!r}"

    # Rule 2: node path words
    for bad_w in [b"", b"-a", b"a/b", b"a=b", b"a b", b"a\x7f"]:
        assert req_status({"verbDirs": [], "nodes": [{"path": [bad_w], "kind": KIND_LEAF}]}, []) == STATUS_BAD_TABLE
    for good_w in [b".", b"..", b"a-b", b"a:b"]:
        assert req_status({"verbDirs": [], "nodes": [{"path": [good_w], "kind": KIND_LEAF}]}, []) == STATUS_OK

    # Rule 4: option names
    good_long = [b"--a", b"--.a", b"--_a", b"--" + b"a" * 62]
    bad_long = [b"--", b"---a", b"--a=b", b"--a/b", b"-ab", b"-.", b"-_"]
    for nm in good_long:
        assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "options": [{"name": nm, "mode": MODE_NONE}]}]}, []) == STATUS_OK, f"good opt rejected: {nm!r}"
    for nm in bad_long:
        assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "options": [{"name": nm, "mode": MODE_NONE}]}]}, []) == STATUS_BAD_TABLE, f"bad opt accepted: {nm!r}"
    # WORD_STYLE: - + 1..62 bytes (max len 63!), len 64 with single dash is BAD_TABLE!
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "flags": NF_WORD_STYLE, "options": [{"name": b"-" + b"a" * 62, "mode": MODE_NONE}]}]}, []) == STATUS_OK
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "flags": NF_WORD_STYLE, "options": [{"name": b"-" + b"a" * 63, "mode": MODE_NONE}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "flags": NF_WORD_STYLE, "options": [{"name": b"--" + b"a" * 62, "mode": MODE_NONE}]}]}, []) == STATUS_OK
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "flags": NF_WORD_STYLE, "options": [{"name": b"-.foo", "mode": MODE_NONE}]}]}, []) == STATUS_BAD_TABLE

    # Rule 5 & 6: LEAF and GROUP
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 2, "max": 1, "slots": [{"kind": ARG_TEXT}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 513, "slots": [{"kind": ARG_TEXT}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": []}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 0, "slots": [{"kind": ARG_TEXT}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 2, "slots": [{"kind": ARG_TEXT}], "options": [{"name": b"-e", "mode": MODE_NONE, "flags": OF_FILLS_FIRST}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"g"], "kind": KIND_GROUP, "min": 0, "max": 1}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"g"], "kind": KIND_GROUP, "slots": [{"kind": ARG_TEXT}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"g"], "kind": KIND_GROUP, "options": [{"name": b"-e", "mode": MODE_NONE, "flags": OF_FILLS_FIRST}]}]}, []) == STATUS_BAD_TABLE
    # Allowed: group with leaf flags, orphan child node, empty words list, duplicate words, duplicate verbDirs
    assert req_status({"verbDirs": [b"/", b"/"], "nodes": [{"path": [b"g", b"sub"], "kind": KIND_GROUP, "flags": 0xFF}]}, []) == STATUS_OK

    # Rule 7: Arg
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": ARG_TEXT, "flags": AF_TARGET}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": ARG_TEXT, "words": [b"a"]}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": ARG_WORD, "words": [b""]}]}]}, []) == STATUS_BAD_TABLE
    assert req_status({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": ARG_WORD, "words": []}]}]}, []) == STATUS_OK

    # NUMBER & HOST & URL boundaries
    num_tbl = {
        "verbDirs": [],
        "nodes": [
            {"path": [b"n"], "kind": KIND_LEAF, "min": 1, "max": 1, "slots": [{"kind": ARG_NUMBER}]},
            {"path": [b"h"], "kind": KIND_LEAF, "min": 1, "max": 1, "slots": [{"kind": ARG_HOST}]},
            {"path": [b"u"], "kind": KIND_LEAF, "min": 1, "max": 1, "slots": [{"kind": ARG_URL, "words": [b"http", b"https"]}]},
        ],
    }
    num_stages = [
        [b"n", b"0"],
        [b"n", b"+123456789012345678"],
        [b"n", b"1234567890123456789"],  # 19 digits -> BAD
        [b"n", b"+"],  # BAD
        [b"h", b"::1"],
        [b"h", b"a" * 253],
        [b"h", b"a" * 254],  # BAD
        [b"u", b"HTTP://x"],
        [b"u", b"http://a\\b"],  # BAD
        [b"u", b"http://a[0]"],  # BAD
    ]
    status, entries = dec_response(run_frames(binary, frame(enc_request(num_tbl, num_stages)))[0])
    assert status == STATUS_OK
    exp_codes = [0, 0, CODES["BAD_ARGUMENT"], CODES["BAD_ARGUMENT"], 0, 0, CODES["BAD_ARGUMENT"], 0, CODES["BAD_ARGUMENT"], CODES["BAD_ARGUMENT"]]
    assert [e[1] for e in entries] == exp_codes, f"got {[e[1] for e in entries]} != {exp_codes}"

    # Malformed reserved bits / bad enums / 0-word path
    bad_raw = [
        enc_request({"verbDirs": [], "nodes": [{"path": [], "kind": KIND_LEAF}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": 2}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "options": [{"name": b"-a", "mode": 5, "arg": {"kind": ARG_TEXT}}]}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "options": [{"name": b"-a", "mode": 0, "effect": 4}]}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "options": [{"name": b"-a", "mode": 0, "flags": 0x40}]}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": 0}]}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": 7}]}]}, []),
        enc_request({"verbDirs": [], "nodes": [{"path": [b"d"], "kind": KIND_LEAF, "min": 0, "max": 1, "slots": [{"kind": ARG_PATH, "flags": 2}]}]}, []),
    ]
    resps = run_frames(binary, b"".join(frame(r) for r in bad_raw), expected_exit=0)
    assert all(r == bytes([STATUS_MALFORMED]) for r in resps), [r.hex() for r in resps]

    # Fuzz random raw frames: must never crash, always return 1 valid response
    rng = random.Random(42)
    fuzz_raw = b""
    for _ in range(200):
        sz = rng.randint(1, 300)
        body = bytes(rng.getrandbits(8) for _ in range(sz))
        if rng.random() < 0.7:
            body = bytes([OP_ANALYZE]) + body[1:]
        fuzz_raw += frame(body)
    fuzz_resps = run_frames(binary, fuzz_raw, expected_exit=0)
    assert len(fuzz_resps) == 200
    for r in fuzz_resps:
        st, _ = dec_response(r)
        assert st in (STATUS_OK, STATUS_MALFORMED, STATUS_UNKNOWN_OPCODE, STATUS_LIMIT_EXCEEDED, STATUS_BAD_TABLE)
    print("PASS extra edge cases + 200 random fuzz frames")


def main():
    binary = sys.argv[1]
    test_section_9_2(binary)
    test_section_9_3(binary)
    test_section_9_4_and_9_5(binary)
    test_extra_edge_cases(binary)
    print("ALL TESTS PASSED!")


if __name__ == "__main__":
    main()
