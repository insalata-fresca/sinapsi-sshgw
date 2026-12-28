"""Every example of section 9 of commands-spec.md, against the program and against reference.py.
usage: examples.py PROGRAM SPEC"""

import copy
import re
import subprocess
import sys

import reference as ref

PROGRAM, SPEC = sys.argv[1:3]
SPEC = open(SPEC, encoding="utf-8").read()
failed = 0


def block(name):
    return re.search(r"```" + name + r"\n(.*?)```", SPEC, re.S).group(1).splitlines()


def rows(name):
    return [[c.strip() for c in line.split(" | ")] for line in block(name) if line and not line.startswith("#")]


def run(data):
    done = subprocess.run([PROGRAM], input=data, capture_output=True, timeout=20)
    return done.returncode, done.stdout


def frame(body):
    return len(body).to_bytes(4, "big") + body


def ask(body):
    code, out = run(frame(body))
    assert code == 0 and int.from_bytes(out[:4], "big") == len(out) - 4, (code, out)
    return out[4:]


def check(what, got, want):
    global failed
    if got != want:
        failed += 1
        print("WRONG", what, "\n  got ", got, "\n  want", want)


def parse_arg(text):
    arg = {"kind": 0, "flags": 0, "seps": b"", "words": []}
    for part in re.findall(r"[a-z]+(?:\([^)]*\))?", text):
        if part == "target":
            arg["flags"] = 1
        elif part.startswith("seps"):
            arg["seps"] = part[5:-1].encode()
        elif part.startswith("words"):
            arg["words"] = [w.encode() for w in part[6:-1].split("|")]
        else:
            arg["kind"] = ref.KINDS.index(part.upper())
    return arg


def parse_table():
    table = {"dirs": [], "nodes": []}
    for line in block("table"):
        first, *rest = line.split()
        if first == "verbdirs":
            table["dirs"] = [d.encode() for d in rest]
        elif first == "node":
            node = {"path": [w.encode() for w in rest[0].split("/")], "kind": ["leaf", "group"].index(rest[1]),
                    "effect": 0, "flags": 0, "min": 0, "max": 0, "slots": [], "options": []}
            for part in rest[2:]:
                key, _, value = part.partition("=")
                if key in ("effect", "min", "max"):
                    node[key] = int(value)
                elif key == "slots":
                    node["slots"] = [parse_arg(a) for a in value.split(";")]
                else:
                    node["flags"] |= 1 << ref.NODE.index(key.upper())
            table["nodes"].append(node)
        else:
            option = {"name": first.encode(), "mode": ref.MODES.index(rest[0].upper()), "effect": 0, "flags": 0,
                      "arg": None}
            rest = rest[1:]
            if option["mode"]:
                option["arg"] = parse_arg(rest.pop(0))
            for part in rest:
                if part.startswith("effect="):
                    option["effect"] = int(part[7:])
                else:
                    option["flags"] |= 1 << ref.OPTION.index(part.upper())
            table["nodes"][-1]["options"].append(option)
    return table


def words(text):
    out = []
    for w in text.split(" "):
        w = "" if w == '""' else re.sub(r"(.)\{(\d+)\}", lambda m: m.group(1) * int(m.group(2)), w)
        out.append(w.encode())
    return out


def entry(row):
    kind, code, detail, word, paths = row
    out = []
    if " to " in paths:
        (a, low), (_, high) = [p.split(":") for p in paths.split(" to ")]
        out = [(int(a), k, 0) for k in range(int(low), int(high) + 1)]
    elif paths != "-":
        for p in paths.split():
            a, b = p.rstrip("r").split(":")
            out.append((int(a), int(b), int(p.endswith("r"))))
    detail = ord(detail[1]) if detail.startswith("'") else int(detail)
    data = bytes([int(kind), ref.CODES.index(code), detail])
    data += ref.u16(0xFFFF if word == "-" else int(word)) + ref.u16(len(out))
    return data + b"".join(ref.u16(w) + ref.u16(o) + bytes([f]) for w, o, f in out)


def stage_row(table, what, pos, stage, want):
    stages = [[b"demo"]] * int(pos) + [words(stage)]
    body = ref.enc_request(table, stages)
    first = b"\x00" + ref.u16(len(stages)) + entry(["0", "UNDERSTOOD", "0", "-", "-"]) * int(pos)
    if int(pos) and not any(n["path"] == [b"demo"] for n in table["nodes"]):
        first = None
    check(what, ask(body), first + entry(want))
    check("reference: " + what, ref.respond(body), first + entry(want))


table = parse_table()
count = 0
for pos, stage, *want in rows("examples"):
    stage_row(table, stage, pos, stage, want)
    count += 1

for change, pos, stage, *want in rows("variants"):
    changed = copy.deepcopy(table)
    parts = change.split()
    if parts[0].startswith("verbdirs="):
        changed["dirs"] = [parts[0][9:].encode()]
    elif parts[1] == "verbdirs":
        changed["dirs"].remove(parts[2].encode())
    else:
        path = [w.encode() for w in parts[1].split("/")]
        node = next(n for n in changed["nodes"] if n["path"] == path)
        if len(parts) == 3:
            node["options"] = [o for o in node["options"] if o["name"] != parts[2].encode()]
        else:
            changed["nodes"].remove(node)
    stage_row(changed, change + ": " + stage, pos, stage, want)
    count += 1

plain = {"path": [b"demo"], "kind": 0, "effect": 0, "flags": 0, "min": 0, "max": 0, "slots": [], "options": []}
base = bytes.fromhex("".join(block("frame")))
none = {"dirs": [], "nodes": [plain]}
demo = [[b"demo"]]
check("the frame", ref.enc_request(none, demo), base)
twice = {"dirs": [], "nodes": [plain, plain]}
ab = {"name": b"-ab", "mode": 0, "effect": 0, "flags": 0, "arg": None}
changes = {
    "none": base,
    "no stage": ref.enc_request(none, []),
    "op 02": b"\x02" + base[1:],
    "one more byte at the end": base + b"\x00",
    "a stage without a word": ref.enc_request(none, [[]]),
    "node effect 04": ref.enc_request({"dirs": [], "nodes": [plain | {"effect": 4}]}, demo),
    "17 stages": ref.enc_request(none, demo * 17),
    "the node twice": ref.enc_request(twice, demo),
    "the node gets the option -ab, mode none": ref.enc_request({"dirs": [], "nodes": [plain | {"options": [ab]}]}, demo),
    "17 stages and one more byte at the end": ref.enc_request(none, demo * 17) + b"\x00",
    "17 stages and the node twice": ref.enc_request(twice, demo * 17),
}
for change, want in rows("status"):
    want = bytes.fromhex(want)
    check(change, ask(changes.pop(change)), want)
    count += 1
assert not changes

for length, want, code in rows("lengths"):
    body = b"" if want == "none" else frame(bytes.fromhex(want))
    check("length " + length, run(int(length).to_bytes(4, "big") + bytes(int(length))), (int(code), body))
    count += 1

print(f"examples: {count - failed if failed else count} of {count} right" if not failed else f"examples: {failed} WRONG")
sys.exit(failed > 0)
