"""Plants bugs in the source, one at a time, and asks the proof checker of each. Every one has to be refused.
Runs inside the container, from the folder rattle/: python3 commands/tests/planted_bugs.py"""

import pathlib
import shutil
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

BUGS = [  # file, old text, new text
    ("bytes.rt", "flags & bit != 0", "flags & bit == bit"),
    ("bytes.rt", "between(0x21, c, 0x7E)", "between(0x20, c, 0x7E)"),
    ("table.rt", "budget - count", "budget"),
    ("table.rt", "table.nodes.len() <= 512", "table.nodes.len() <= 513"),
    ("table.rt", "2 <= slots ||", "1 <= slots ||"),
    ("table.rt", "&& distinct_names(&node.options)", ""),
    ("table.rt", "if !good_part(&part) {", "if part.len() == 0 {"),
    ("reading.rt", "listed(v, &arg.words)", "listed(v, &arg.words) || v.len() == 0"),
    ("reading.rt", "at + 3 < v.len()", "at + 3 <= v.len()"),
    ("reading.rt", "!same(dir, &[b'/']) && listed(dir, dirs)", "listed(dir, dirs)"),
    ("reading.rt", "return Err(unknown(OPTION_LIKE_VALUE, 0, i));", "return Err(unknown(OPTION_LIKE_VALUE, 0, i - i));"),
    ("reading.rt", "return Err(unknown(UNKNOWN_OPTION, c, i));", "return Err(unknown(UNKNOWN_OPTION, 0, i));"),
    ("reading.rt", "    walk.seen = Vec::new();\n", ""),
    ("reading.rt", "at + 1, &w[at + 1..]", "at, &w[at + 1..]"),
    ("reading.rt", "if walk.operand_seen && !has(flags, INTERLEAVE)", "if walk.operand_seen && has(flags, INTERLEAVE)"),
    ("reading.rt", "walk.ended = true;\n        return", "return"),
    ("checks.rt", "more.len() > 0", "true"),
    ("checks.rt", "{ RECURSIVE } else { 0 }", "{ 0 } else { 0 }"),
    ("checks.rt", "found.paths.len() > MOST_CANDIDATES", "found.paths.len() >= MOST_CANDIDATES"),
    ("checks.rt", "any_part(NODE_SENDS, SENDS, parts)", "any_part(NODE_SENDS, 0, parts)"),
    ("checks.rt", "!has_target && has(walk.node.flags, PIPE_STDIN)", "has(walk.node.flags, PIPE_STDIN)"),
    ("checks.rt", "if part.effect > most {", "if part.effect > most && part.option == 0 {"),
    ("wire.rt", "if kind == 0 { None }", "if kind == 6 { None }"),
    ("wire.rt", "if rest.len() == 0 {\n        Some(Question", "if rest.len() <= 1 {\n        Some(Question"),
    ("wire.rt", "        pos += 1;\n", "        pos += 2;\n"),
    ("main.rt", "if got < 4 {", "if got < 3 {"),
    ("main.rt", "length > LONGEST", "length > LONGEST + 1"),
    ("main.rt", "            return Ok(DONE);", "            return Ok(BROKEN);"),
    ("main.rt", "bytes = &bytes[written..];", "bytes = &bytes[bytes.len()..];"),
    ("main.rt", "write_all(&frame(&respond(&body)))?;", "write_all(&respond(&body))?;"),
    ("main.rt", "write_all(&frame(&respond(&body)))?;", "respond(&body);"),
]

BAZEL = ["bazel", "--output_user_root=/work/.cache/bazel"]
HERE = pathlib.Path("commands")
PLANTED = pathlib.Path("planted")

for number, (file, old, new) in enumerate([("main.rt", "", ""), *BUGS]):
    crate = PLANTED / str(number)
    for part in ("src", "specs", "proofs"):
        shutil.copytree(HERE / part, crate / part)
    shutil.copy(HERE / "BUILD.bazel", crate)
    source = crate / "src" / file
    text = source.read_text()
    if old not in text:
        sys.exit(f"bug {number}: {old!r} is not in {file}")
    source.write_text(text.replace(old, new, 1))

labels = [f"//planted/{number}:commands.dev" for number in range(len(BUGS) + 1)]
subprocess.run([*BAZEL, "build", *labels], check=True, capture_output=True)


def is_accepted(number):
    script = pathlib.Path(f"bazel-bin/planted/{number}/commands.dev").absolute()
    done = subprocess.run([script], cwd=f"{script}.runfiles/_main", capture_output=True, text=True)
    if done.returncode and "error:" not in done.stdout + done.stderr:
        sys.exit(f"bug {number}: the checker didn't run: {done.stderr[-500:]}")
    return done.returncode == 0


if not is_accepted(0):
    sys.exit("the source without a bug is refused")
with ThreadPoolExecutor(4) as pool:
    accepted = [n for n, yes in enumerate(pool.map(is_accepted, range(1, len(BUGS) + 1)), 1) if yes]
for number in accepted:
    print("ACCEPTED", *BUGS[number - 1])
print(f"planted bugs: {len(BUGS) - len(accepted)} of {len(BUGS)} refused")
sys.exit(bool(accepted))
