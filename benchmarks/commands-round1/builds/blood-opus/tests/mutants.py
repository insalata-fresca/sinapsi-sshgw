"""Plants one bug at a time into the source and asks whether check.sh's tests find it.

Usage: mutants.py SHARD SHARDS. Prints the mutants that survive and those that don't build. Only for judging the tests; check.sh doesn't run it."""
import concurrent.futures
import os
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FILES = ["core/table.blood", "core/wire.blood", "core/read.blood", "core/answer.blood", "shim/main.blood"]
SWAPS = [(r"==", "!="), (r"!=", "=="), (r" < ", " <= "), (r" > ", " >= "), (r" <= ", " < "), (r" >= ", " > "), (r"&&", "||"),
         (r"\|\|", "&&"), (r" \+ 1\b", ""), (r" - 1\b", ""), (r"\+= 1$", "+= 2"), (r"\btrue\b", "false"), (r"\bfalse\b", "true"),
         (r"!has\(", "has("), (r"(?<!!)\bhas\((?!flags: u8)", "!has("), (r"word: i \}", "word: i + 1 }"), (r"word: i \+ 1 \}", "word: i }"),
         (r"\|= .*$", "|= 0"), (r"used\.clear\(\)", ""), (r"\.\.=", ".."), (r"\? 1 \}|\{ 1 \} else \{ 0 \}", "{ 0 } else { 1 }"),
         (r"(?<==)( \d{2,})\b", None), (r"(> )(\d+)\b", None), (r"fail Stop \{ code: \w+, word: \w+ \}$", "let _ = 0u8")]


def mutants():
    for name in FILES:
        lines = open(os.path.join(ROOT, name)).read().split("\n")
        for at, line in enumerate(lines):
            if line.strip().startswith("//") or re.match(r"\s*(pub )?(fn|const [A-Z_]+: u8)", line) and "{ " not in line:
                continue
            for pattern, new in SWAPS:
                for m in re.finditer(pattern, line):
                    if new is None:
                        number = re.sub(r"\d+", lambda d: str(int(d[0]) + 1), m[0])
                        changed = line[:m.start()] + number + line[m.end():]
                    else:
                        changed = line[:m.start()] + new + line[m.end():]
                    yield name, at, line.strip(), "\n".join(lines[:at] + [changed] + lines[at + 1:]), changed.strip()


def judge(mutant):
    name, at, _, text, changed = mutant
    with tempfile.TemporaryDirectory(dir="/tmp") as work:
        for part in ("core", "shim", "pkg", "tests", "workspace.blood", "commands-spec.md"):
            source = os.path.join(ROOT, part)
            (shutil.copytree if os.path.isdir(source) else shutil.copy)(source, os.path.join(work, part))
        with open(os.path.join(work, name), "w") as f:
            f.write(text)
        os.mkdir(os.path.join(work, "out"))
        env = dict(os.environ, BLOOD_JOBS="2")
        built = subprocess.run(["blood", "build", "shim.main", "--release", "-o", "out/commands"], cwd=work, env=env, capture_output=True)
        if built.returncode:
            return "NOT BUILT", mutant
        try:
            tested = subprocess.run([sys.executable, "tests/blackbox.py", "1000"], cwd=work, capture_output=True, timeout=120)
            if tested.returncode:
                return "found", mutant
            tested = subprocess.run(["blood", "test", "core"], cwd=work, env=env, capture_output=True, timeout=120)
        except subprocess.TimeoutExpired:
            return "found", mutant
        return "found by blood test" if tested.returncode else "SURVIVED", mutant


if __name__ == "__main__":
    shard, shards = int(sys.argv[1]), int(sys.argv[2])
    todo = list(mutants())[shard::shards]
    counts = {}
    same = open(os.path.join(ROOT, FILES[0])).read()
    assert judge((FILES[0], 0, "", same, ""))[0] == "SURVIVED", "the tests fail without a planted bug"
    with concurrent.futures.ThreadPoolExecutor(5) as pool:
        for verdict, (name, at, old, _, new) in pool.map(judge, todo):
            counts[verdict] = counts.get(verdict, 0) + 1
            if verdict != "found":
                print(f"{verdict}: {name}:{at + 1}\n    {old}\n    {new}", flush=True)
    print(counts)
