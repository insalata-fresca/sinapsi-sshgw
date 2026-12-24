#!/usr/bin/env python3
"""Remove every requires and ensures clause from the non-test .blood files of a workspace.

Clause characters become spaces and newlines stay, so line numbers and function bodies are
unchanged. The clause parser is the one of the line counter, ../scripts/count_lines_blood_63.py.

  strip_contracts.py WORKSPACE            strip in place, print one JSON line
"""
import importlib.util
import json
import os
import re
import sys

COUNTER = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "scripts", "count_lines_blood_63.py")
spec = importlib.util.spec_from_file_location("counter", COUNTER)
counter = importlib.util.module_from_spec(spec)
sys.dont_write_bytecode = True
spec.loader.exec_module(counter)


def strip_text(text: str) -> tuple[str, int]:
    masked = counter.mask_blood_text(text)
    spans = counter.parse_contract_spans(masked)
    buf = list(text)
    for start, end in spans:
        for k in range(start, end):
            if buf[k] != "\n":
                buf[k] = " "
    out = "\n".join(line.rstrip() if not line.strip() else line for line in "".join(buf).split("\n"))
    return out, len(spans)


def strip_tree(root: str) -> dict:
    report = {}
    for pkg in ("core", "shim"):
        for dirpath, _dirs, files in os.walk(os.path.join(root, pkg)):
            for name in sorted(files):
                if not name.endswith(".blood") or name == "package.blood" or counter.TEST_FILE_RE.search(name):
                    continue
                path = os.path.join(dirpath, name)
                with open(path, encoding="utf-8", newline="") as f:
                    text = f.read()
                out, n = strip_text(text)
                left = re.findall(r"\b(?:requires|ensures)\b", counter.mask_blood_text(out))
                if left:
                    raise SystemExit(f"clause left behind in {path}: {left}")
                if n:
                    with open(path, "w", encoding="utf-8", newline="") as f:
                        f.write(out)
                    report[os.path.relpath(path, root)] = n
    return report


def main() -> int:
    report = strip_tree(sys.argv[1])
    print(json.dumps({"stripped_clauses": report, "total": sum(report.values())}, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
