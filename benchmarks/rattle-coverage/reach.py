#!/usr/bin/env python3
"""Count how often replayed frames reach rule changes D3, D4 and D5, and how often each changes the answer.

  reach.py CHECKOUT FRAMES

A request reaches a rule change when it passes validation and meets the condition of that rule,
whether or not the answer changes. Cases are the requests that the reference answers with status
OK: opcode 0x03 for D3 and D4, opcode 0x01 for D5. Lexer requests (0x02) are left out.

FRAMES holds requests in the framing of section 7 of the Stage 1 specification, for example from
`rattle-stage2/track-a/synthetic-reproducers.py --write-frames FILE`. Prints totals only, never a
command or a path. Python 3.11 or later, standard library only.
"""
import importlib.util
import json
import sys
from pathlib import Path

OK = 0
LEX_CONTROL_CHAR = 0x0C  # the lexer error that D3 adds
DENY_DENYLIST = 8


def load(path):
    spec = importlib.util.spec_from_file_location("oracle", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def frames(data):
    at = 0
    while at < len(data):
        size = int.from_bytes(data[at:at + 4], "big")
        body = data[at + 4:at + 4 + size]
        if not size or len(body) != size:
            sys.exit(f"incomplete or empty frame at byte {at}")
        yield body
        at += 4 + size


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    oracle = load(Path(sys.argv[1]) / "benchmarks/rattle-stage1-followups/evolution/oracle.py")
    rows = {k: {"cases": 0, "reached": 0, "changed": 0} for k in ("D3", "D4", "D5")}

    def count(rule, reached, changed):
        row = rows[rule]
        row["cases"] += 1
        row["reached"] += bool(reached)
        row["changed"] += bool(changed)

    for body in frames(Path(sys.argv[2]).read_bytes()):
        if body[0] not in (1, 3) or oracle.core(body, 5)[0] != OK:
            continue
        reader = oracle.Reader(body)
        if body[0] == 3:
            reader.string()
            raw = reader.take(1)[0]
            d2, d3, d4 = (oracle.core(body, step) for step in (2, 3, 4))
            count("D3", d3[5] == LEX_CONTROL_CHAR, d2 != d3)
            count("D4", raw, d3 != d4)
        elif body[0] == 1:
            path = reader.string()
            lists = [[reader.string() for _ in range(reader.count())] for _ in range(6)]
            protected, safe, *_, deny = lists
            # With the other lists empty, only a server deny match can answer DENY_DENYLIST.
            alone = oracle.evaluate(path, [protected, safe, [], [], [], deny], 5)
            count("D5", alone[1] == DENY_DENYLIST, oracle.core(body, 4) != oracle.core(body, 5))
    print(json.dumps(rows, indent=1))


if __name__ == "__main__":
    main()
