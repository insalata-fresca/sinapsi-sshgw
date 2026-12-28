"""The tables and examples of section 9, read from commands-spec.md itself."""
import copy
import re

import oracle


def block(text, name):
    return [l for l in re.search(r"```" + name + r"\n(.*?)```", text, re.S).group(1).splitlines() if l and l[0] != "#"]


def parse_arg(text):
    parts = text.split(",")
    listed = dict(re.fullmatch(r"(words|seps)\((.*)\)", p).groups() for p in parts[1:] if "(" in p)
    return {"kind": parts[0].upper(), "target": "target" in parts, "seps": listed.get("seps", "").encode(),
            "words": [w.encode() for w in listed["words"].split("|")] if "words" in listed else []}


def parse_table(lines):
    table = {"dirs": [d.encode() for d in lines[0].split()[1:]], "nodes": []}
    for line in lines[1:]:
        words = line.split()
        values = dict(w.split("=", 1) for w in words if re.match("(min|max|effect|slots)=", w))
        flags = {w.upper() for w in words[2:] if "=" not in w}
        if words[0] == "node":
            table["nodes"].append({
                "path": [p.encode() for p in words[1].split("/")], "group": words[2] == "group",
                "effect": int(values.get("effect", 0)), "flags": flags - {"LEAF", "GROUP"},
                "min": int(values.get("min", 0)), "max": int(values.get("max", 0)),
                "slots": [parse_arg(a) for a in values["slots"].split(";")] if "slots" in values else []})
            table["nodes"][-1]["options"] = []
        else:
            option = {"name": words[0].encode(), "mode": words[1].upper(), "effect": int(values.get("effect", 0))}
            if option["mode"] != "NONE":
                option["arg"] = parse_arg(words[2])
            option["flags"] = {w.upper() for w in words[2 if option["mode"] == "NONE" else 3:] if "=" not in w}
            table["nodes"][-1]["options"].append(option)
    return table


def parse_stage(text):
    text = re.sub(r"(.)\{(\d+)\}", lambda m: m[1] * int(m[2]), text)
    return [b"" if w == '""' else w.encode() for w in text.split(" ")]


def parse_paths(text):
    if text == "-":
        return []
    m = re.fullmatch(r"(\d+):(\d+) to \1:(\d+)", text)
    if m:
        return [(int(m[1]), o, 0) for o in range(int(m[2]), int(m[3]) + 1)]
    return [(int(w), int(o.rstrip("r")), int(o[-1] == "r")) for w, o in (p.split(":") for p in text.split())]


def parse_entry(cells):
    kind, code, detail, word, paths = cells
    detail = ord(detail[1]) if detail[0] == "'" else int(detail)
    return int(kind), oracle.CODES.index(code), detail, 0xFFFF if word == "-" else int(word), parse_paths(paths)


def change(table, text):
    table = copy.deepcopy(table)
    if text == "verbdirs=/":
        table["dirs"] = [b"/"]
        return table
    _, where, *what = text.split()
    if where == "verbdirs":
        table["dirs"].remove(what[0].encode())
        return table
    [node] = [n for n in table["nodes"] if b"/".join(n["path"]) == where.encode()]
    if what:
        node["options"] = [o for o in node["options"] if o["name"] != what[0].encode()]
    else:
        table["nodes"].remove(node)
    return table


def load(path):
    """The table of 9.1 and the rows of 9.2 and 9.3 as (table, pos, stage, entry)."""
    text = open(path, encoding="utf-8").read()
    table = parse_table(block(text, "table"))
    rows = []
    for line in block(text, "examples"):
        pos, stage, *entry = [c.strip() for c in line.split(" | ")]
        rows.append((table, int(pos), parse_stage(stage), parse_entry(entry)))
    for line in block(text, "variants"):
        how, pos, stage, *entry = [c.strip() for c in line.split(" | ")]
        rows.append((change(table, how), int(pos), parse_stage(stage), parse_entry(entry)))
    return table, rows
