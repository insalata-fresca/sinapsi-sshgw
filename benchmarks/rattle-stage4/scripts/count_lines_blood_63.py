#!/usr/bin/env python3
"""Deterministic §6.3 reading-burden line counter for Stage 4 Blood arms.

Mirrors the rules of ../../rattle-stage3/scripts/count_lines_63.py:
- raw: physical lines
- net: lines that are neither blank nor only // comment
- wrapped: sum of ceil(len(line) / 100) over net lines (excluding trailing newline)
- Buckets:
    * Executable: non-test core/ .blood lines (excluding Contracts and Generated)
    * Contracts: requires / ensures clauses on non-test core/ functions (including
      single-line, inline-on-fn-line, and multi-line forms; stops at body `{`)
    * TCB shim: non-test shim/ .blood lines
    * Tests: *_tests.blood, *_spec.blood, tests.blood, and inline `test "..." { ... }`
      blocks (string/comment-aware brace matching)
    * Generated: embedded Unicode 15 lowercase table (top-level generated table/match
      rows only, never local `let` inside helper functions)
- Must-read (§6.3 headline, symmetric to Plain Rust for L1):
    Executable + Contracts + TCB shim
- Root-only SKIP_DIRS: skips .blood/, out/, checkpoints/, pkg/, .git/, __pycache__/
  ONLY at the arm root, never inside core/ or shim/.
"""
import argparse
import hashlib
import json
import math
import os
import re
import sys

ROOT_SKIP_DIRS = {".blood", "out", "checkpoints", "pkg", ".git", "__pycache__"}
TEST_FILE_RE = re.compile(r"(?:_tests|_spec)\.blood$|^tests\.blood$")
INLINE_TEST_RE = re.compile(r'^\s*test\s+"')
HEX_ROW_RE = re.compile(r'0x[0-9a-fA-F]{1,6}(?:u(?:8|16|32|64))?\b')
CONTRACT_KW_RE = re.compile(r'\b(?:requires|ensures)\b')


def mask_blood_text(text: str) -> str:
    """Replace // comments with spaces and string/char literals with quote marks.
    Preserves exact character indices and newlines. Blood has no /* */ block comments.
    """
    buf = list(text)
    n = len(text)
    i = 0
    while i < n:
        ch = text[i]
        if ch == "/" and i + 1 < n and text[i + 1] == "/":
            j = text.find("\n", i)
            j = n if j < 0 else j
            for k in range(i, j):
                buf[k] = " "
            i = j
        elif ch == '"':
            j = i + 1
            while j < n and text[j] != '"':
                if text[j] == "\\" and j + 1 < n:
                    j += 2
                else:
                    j += 1
            end = min(j + 1, n)
            for k in range(i, end):
                if buf[k] != "\n":
                    buf[k] = '"'
            i = end
        elif ch == "'" and i + 2 < n:
            m = re.match(r"'(?:\\(?:x[0-9a-fA-F]{2}|u\{?[0-9a-fA-F]+\}?|.)|[^\\'\n])'", text[i:])
            if m:
                for k in range(i, i + m.end()):
                    buf[k] = "'"
                i += m.end()
            else:
                i += 1
        else:
            i += 1
    return "".join(buf)


def is_net(line: str) -> bool:
    s = line.strip()
    return bool(s) and not s.startswith("//")


def wrap_count(line: str) -> int:
    n = len(line.rstrip("\r\n"))
    return max(1, math.ceil(n / 100)) if is_net(line) else 0


def find_matching_brace(masked: str, open_pos: int) -> int:
    """Return index just past matching `}` for `{` at open_pos (masked text)."""
    depth = 0
    n = len(masked)
    for j in range(open_pos, n):
        if masked[j] == "{":
            depth += 1
        elif masked[j] == "}":
            depth -= 1
            if depth == 0:
                return j + 1
    return n


def line_index_of(line_starts: list[int], pos: int) -> int:
    lo, hi = 0, len(line_starts) - 1
    while lo < hi:
        mid = (lo + hi + 1) // 2
        if line_starts[mid] <= pos:
            lo = mid
        else:
            hi = mid - 1
    return lo


def parse_contract_spans(masked: str) -> list[tuple[int, int]]:
    """Return character spans (start, end) of `requires ...` and `ensures { ... }`
    clauses attached to `fn` headers, stopping strictly BEFORE the function body `{`.
    """
    spans = []
    n = len(masked)
    fn_re = re.compile(r'\bfn\b')
    pos = 0
    while True:
        m = fn_re.search(masked, pos)
        if not m:
            break
        # Find the parameter list `(...)` of this fn
        i = m.end()
        while i < n and masked[i] not in "({;":
            i += 1
        if i >= n or masked[i] != "(":
            pos = m.end()
            continue
        # Skip balanced parens
        depth = 0
        while i < n:
            if masked[i] == "(":
                depth += 1
            elif masked[i] == ")":
                depth -= 1
                if depth == 0:
                    i += 1
                    break
            i += 1
        # Now scan signature tail until function body `{` or `;`
        # Note: `needs { ... }`, `fails { ... }`, `ensures { ... }` have their own `{ ... }`!
        while i < n:
            # Skip whitespace
            while i < n and masked[i].isspace():
                i += 1
            if i >= n or masked[i] == ";":
                break
            if masked[i] == "{":
                # Function body starts here; done with this fn header
                break
            # Check keywords that take a brace group or contract clause
            kw = re.match(r'[A-Za-z_][A-Za-z0-9_]*', masked[i:])
            if kw:
                word = kw.group()
                if word in ("needs", "fails"):
                    j = i + len(word)
                    while j < n and masked[j].isspace():
                        j += 1
                    if j < n and masked[j] == "{":
                        i = find_matching_brace(masked, j)
                        continue
                elif word == "ensures":
                    c_start = i
                    j = i + len(word)
                    while j < n and masked[j].isspace():
                        j += 1
                    if j < n and masked[j] == "{":
                        c_end = find_matching_brace(masked, j)
                        spans.append((c_start, c_end))
                        i = c_end
                        continue
                    elif j < n and masked[j] == "|":
                        # Older form: `ensures |r| cond` ending before `{`, `;`, or next contract
                        pdepth = 0
                        while j < n:
                            ch = masked[j]
                            if ch in "([":
                                pdepth += 1
                                j += 1
                            elif ch in ")]":
                                pdepth = max(0, pdepth - 1)
                                j += 1
                            elif pdepth == 0 and ch in "{;":
                                break
                            elif pdepth == 0 and masked[j:j+8] == "requires" and (j == 0 or not (masked[j-1].isalnum() or masked[j-1] == "_")) and (j + 8 >= n or not (masked[j+8].isalnum() or masked[j+8] == "_")):
                                break
                            elif pdepth == 0 and masked[j:j+7] == "ensures" and (j == 0 or not (masked[j-1].isalnum() or masked[j-1] == "_")) and (j + 7 >= n or not (masked[j+7].isalnum() or masked[j+7] == "_")):
                                break
                            else:
                                j += 1
                        c_end = j
                        while c_end > c_start and masked[c_end - 1].isspace():
                            c_end -= 1
                        spans.append((c_start, c_end))
                        i = j
                        continue
                elif word == "requires":
                    c_start = i
                    j = i + len(word)
                    # Scan expression until top-level `{` (fn body), `;`, or next `requires`/`ensures`
                    pdepth = 0
                    while j < n:
                        ch = masked[j]
                        if ch in "([":
                            pdepth += 1
                            j += 1
                        elif ch in ")]":
                            pdepth = max(0, pdepth - 1)
                            j += 1
                        elif pdepth == 0 and ch in "{;":
                            break
                        elif pdepth == 0 and masked[j:j+8] == "requires" and (j == 0 or not (masked[j-1].isalnum() or masked[j-1] == "_")) and (j + 8 >= n or not (masked[j+8].isalnum() or masked[j+8] == "_")):
                            break
                        elif pdepth == 0 and masked[j:j+7] == "ensures" and (j == 0 or not (masked[j-1].isalnum() or masked[j-1] == "_")) and (j + 7 >= n or not (masked[j+7].isalnum() or masked[j+7] == "_")):
                            break
                        else:
                            j += 1
                    c_end = j
                    while c_end > c_start and masked[c_end - 1].isspace():
                        c_end -= 1
                    spans.append((c_start, c_end))
                    i = j
                    continue
                i += len(word)
                continue
            elif masked[i] in "([<":
                # Skip balanced generic/tuple/slice delimiters in return type
                open_c = masked[i]
                close_c = {"(": ")", "[": "]", "<": ">"}[open_c]
                d = 1
                i += 1
                while i < n and d > 0:
                    if masked[i] == open_c:
                        d += 1
                    elif masked[i] == close_c:
                        d -= 1
                    i += 1
                continue
            else:
                i += 1
        pos = i + 1
    return spans


def classify_file(rel: str, text: str, pkg_kind: str) -> list[str]:
    """Return bucket label per physical line for one .blood file."""
    lines = text.splitlines(keepends=True)
    n_lines = len(lines)
    if n_lines == 0:
        return []

    fname = os.path.basename(rel)
    if TEST_FILE_RE.search(fname):
        return ["Tests"] * n_lines

    masked = mask_blood_text(text)
    masked_lines = masked.splitlines(keepends=True)
    line_starts = []
    off = 0
    for l in lines:
        line_starts.append(off)
        off += len(l)

    default_bucket = "TCB shim" if pkg_kind == "shim" else "Executable"
    buckets = [default_bucket] * n_lines

    # 1. Mark inline `test "..." { ... }` blocks using comment/string-masked braces
    for tm in re.finditer(r'^[ \t]*test[ \t]+"', masked, re.M):
        brace_pos = masked.find("{", tm.end())
        if brace_pos < 0:
            continue
        end_pos = find_matching_brace(masked, brace_pos)
        l_start = line_index_of(line_starts, tm.start())
        l_end = line_index_of(line_starts, max(tm.start(), end_pos - 1))
        for li in range(l_start, l_end + 1):
            buckets[li] = "Tests"

    # 2. Mark `requires` / `ensures` contract clauses on non-test core functions
    # Priority rule (Stage 3 §6.1): if a line holds BOTH `fn` signature/body AND a contract
    # clause, check whether the line is contract-only or mixed:
    # - A line whose non-whitespace content is solely contract clause(s) -> Contracts.
    # - A line containing `fn ... requires ...` (inline contract on fn header) -> Contracts
    #   (higher spec priority than Executable, consistent with R1).
    # - A line where contract ends and body `{` opens on the same line (e.g. `requires x > 0 {`):
    #   ONLY that contract line is Contracts; body lines strictly after `{` stay Executable!
    if pkg_kind == "core":
        for c_start, c_end in parse_contract_spans(masked):
            l_start = line_index_of(line_starts, c_start)
            l_end = line_index_of(line_starts, max(c_start, c_end - 1))
            for li in range(l_start, l_end + 1):
                if buckets[li] == "Executable":
                    buckets[li] = "Contracts"

    # 3. Detect Generated Unicode 15 lowercase table rows (core only)
    # Any top-level `const` / `pub const` / `priv const` (including dotted names)
    # holding >= 300 hex literals, OR contiguous runs of >= 150 lines with >= 2 hex literals each.
    if pkg_kind == "core":
        for cm in re.finditer(r'^(?:(?:pub|priv)[ \t]+)?const[ \t]+[A-Za-z_][A-Za-z0-9_.]*[^=\n]*=[ \t]*[\[\{]', masked, re.M):
            open_pos = cm.end() - 1
            open_ch = masked[open_pos]
            close_ch = "]" if open_ch == "[" else "}"
            depth = 0
            end_pos = len(masked)
            for j in range(open_pos, len(masked)):
                if masked[j] == open_ch:
                    depth += 1
                elif masked[j] == close_ch:
                    depth -= 1
                    if depth == 0:
                        end_pos = j + 1
                        break
            block_text = masked[open_pos:end_pos]
            if len(HEX_ROW_RE.findall(block_text)) >= 300:
                l_start = line_index_of(line_starts, cm.start())
                l_end = line_index_of(line_starts, max(cm.start(), end_pos - 1))
                for li in range(l_start, l_end + 1):
                    if buckets[li] == "Executable":
                        buckets[li] = "Generated"

        # Contiguous match-arm / data-row runs (>= 150 lines with >= 2 hex literals each)
        run = []
        for idx, ml in enumerate(masked_lines):
            if buckets[idx] == "Executable" and len(HEX_ROW_RE.findall(ml)) >= 2:
                run.append(idx)
            else:
                if len(run) >= 150:
                    for r in run:
                        buckets[r] = "Generated"
                run = []
        if len(run) >= 150:
            for r in run:
                buckets[r] = "Generated"

    return buckets


def split_test_lines(text: str, buckets: list[str]) -> tuple[int, int]:
    """Return (pkg_verify_net, unit_net) across lines marked Tests."""
    lines = text.splitlines(keepends=True)
    masked = mask_blood_text(text)
    line_starts = []
    off = 0
    for l in lines:
        line_starts.append(off)
        off += len(l)

    verify_lines = set()
    for tm in re.finditer(r'^[ \t]*test[ \t]+"', masked, re.M):
        brace_pos = masked.find("{", tm.end())
        if brace_pos < 0:
            continue
        end_pos = find_matching_brace(masked, brace_pos)
        block = masked[tm.start():end_pos]
        if "verify." in block:
            l_start = line_index_of(line_starts, tm.start())
            l_end = line_index_of(line_starts, max(tm.start(), end_pos - 1))
            for li in range(l_start, l_end + 1):
                verify_lines.add(li)

    verify_net = 0
    unit_net = 0
    for idx, (l, b) in enumerate(zip(lines, buckets)):
        if b != "Tests" or not is_net(l):
            continue
        if idx in verify_lines:
            verify_net += 1
        else:
            unit_net += 1
    return verify_net, unit_net


def count_arm(arm_dir: str) -> dict:
    arm_dir = os.path.abspath(arm_dir)
    buckets_agg = {
        b: {"raw": 0, "net": 0, "wrapped": 0}
        for b in ["Executable", "Contracts", "TCB shim", "Tests", "Generated"]
    }
    manifests = {}
    files_detail = []
    tests_pkg_verify_net = 0
    tests_unit_net = 0

    for root, dirs, files in os.walk(arm_dir):
        if root == arm_dir:
            dirs[:] = sorted(d for d in dirs if d not in ROOT_SKIP_DIRS)
        else:
            dirs[:] = sorted(d for d in dirs if d not in {".git", "__pycache__"})
        for fn in sorted(files):
            if not fn.endswith(".blood"):
                continue
            full = os.path.join(root, fn)
            rel = os.path.relpath(full, arm_dir).replace(os.sep, "/")
            with open(full, "rb") as f:
                raw_bytes = f.read()
            sha = hashlib.sha256(raw_bytes).hexdigest()
            text = raw_bytes.decode("utf-8")
            lines = text.splitlines(keepends=True)
            if fn in ("package.blood", "workspace.blood"):
                manifests[rel] = {
                    "raw": len(lines),
                    "net": sum(1 for l in lines if is_net(l)),
                    "sha256": sha,
                }
                continue
            top = rel.split("/")[0]
            if top not in ("core", "shim"):
                continue
            b_per_line = classify_file(rel, text, top)
            f_counts = {}
            for l, b in zip(lines, b_per_line):
                d = buckets_agg[b]
                d["raw"] += 1
                if is_net(l):
                    d["net"] += 1
                    d["wrapped"] += wrap_count(l)
                f_counts.setdefault(b, {"raw": 0, "net": 0, "wrapped": 0})
                f_counts[b]["raw"] += 1
                if is_net(l):
                    f_counts[b]["net"] += 1
                    f_counts[b]["wrapped"] += wrap_count(l)
            v_net, u_net = split_test_lines(text, b_per_line)
            tests_pkg_verify_net += v_net
            tests_unit_net += u_net
            files_detail.append({"file": rel, "sha256": sha, "counts": f_counts})

    must_read = {
        k: buckets_agg["Executable"][k] + buckets_agg["Contracts"][k] + buckets_agg["TCB shim"][k]
        for k in ("raw", "net", "wrapped")
    }
    return {
        "arm_dir": arm_dir,
        "buckets": buckets_agg,
        "must_read": must_read,
        "tests_breakdown_net": {
            "pkg_verify_net": tests_pkg_verify_net,
            "unit_and_wrapper_net": tests_unit_net,
        },
        "manifests": manifests,
        "files": files_detail,
    }


def self_test() -> None:
    import tempfile
    # 1. `let table_len = ...` inside helper in unicode_table.blood stays Executable
    table_rows = "\n".join(f"    (0x{0x0041 + i:04X}u16, 0x{0x0061 + i:04X}u16)," for i in range(450))
    src_table = (
        "namespace core\n"
        "pub const LOWER_TABLE: [(u16, u16)] = [\n"
        + table_rows + "\n"
        "]\n"
        "pub fn lookup(u: u16) -> u16 {\n"
        "    let table_len = LOWER_TABLE.len()\n"
        "    if table_len > 0u64 { u } else { 0u16 }\n"
        "}\n"
    )
    b1 = classify_file("core/unicode_table.blood", src_table, "core")
    assert b1[-4:] == ["Executable", "Executable", "Executable", "Executable"], f"helper misclassified: {b1[-4:]}"
    assert b1.count("Generated") == 452, f"expected 452 Generated lines, got {b1.count('Generated')}"

    # 2. Inline test containing "}" string literal stays Tests
    src_test = (
        "namespace core\n"
        "pub fn f() -> u64 { 1u64 }\n"
        'test "brace in string" {\n'
        '    let s = "}"\n'
        "    assert s.len() == 1u64\n"
        "}\n"
        "pub fn g() -> u64 { 2u64 }\n"
    )
    b2 = classify_file("core/mod.blood", src_test, "core")
    assert b2 == ["Executable", "Executable", "Tests", "Tests", "Tests", "Tests", "Executable"], f"inline test brace bug: {b2}"

    # 3. `requires x > 0 {` on one line: only contract line is Contracts, body is Executable
    src_req = (
        "namespace core\n"
        "pub fn f(x: u64) -> u64\n"
        "    requires x > 0u64 {\n"
        "    let y = x + 1u64\n"
        "    y\n"
        "}\n"
    )
    b3 = classify_file("core/req.blood", src_req, "core")
    assert b3 == ["Executable", "Executable", "Contracts", "Executable", "Executable", "Executable"], f"single-line requires bug: {b3}"

    # 4. Contract inline on `fn` line
    src_inline = (
        "namespace core\n"
        "pub fn f(x: u64) -> u64 requires x > 0u64 ensures { r => r >= x } {\n"
        "    x\n"
        "}\n"
    )
    b4 = classify_file("core/inline.blood", src_inline, "core")
    assert b4 == ["Executable", "Contracts", "Executable", "Executable"], f"inline fn contract bug: {b4}"

    # 5. Subdirectory named `core/out/` or `core/pkg/` is NOT skipped
    with tempfile.TemporaryDirectory() as td:
        os.makedirs(os.path.join(td, "core", "out"))
        os.makedirs(os.path.join(td, "core", "pkg"))
        os.makedirs(os.path.join(td, "out"))
        with open(os.path.join(td, "core", "out", "a.blood"), "w") as f:
            f.write("namespace core\npub fn a() -> u64 { 1u64 }\n")
        with open(os.path.join(td, "core", "pkg", "b.blood"), "w") as f:
            f.write("namespace core\npub fn b() -> u64 { 2u64 }\n")
        with open(os.path.join(td, "out", "ignored.blood"), "w") as f:
            f.write("ignored\n")
        res = count_arm(td)
        rels = sorted(x["file"] for x in res["files"])
        assert rels == ["core/out/a.blood", "core/pkg/b.blood"], f"SKIP_DIRS bug: {rels}"
        assert res["buckets"]["Executable"]["net"] == 4

    # 6. `priv const` and dotted `priv const core.CASE_KEYS` at 8 values/line (147 rows, 1,172 entries)
    rows8 = []
    for base in range(0, 1172, 8):
        chunk = [f"0x{0x0041 + base + k:04X}u16" for k in range(min(8, 1172 - base))]
        rows8.append("    " + ", ".join(chunk) + ",")
    src_priv = (
        "namespace core\n"
        "priv const core.CASE_KEYS: [u16; 1172] = [\n"
        + "\n".join(rows8) + "\n"
        "]\n"
        "pub fn get_key(i: u64) -> u16 ensures |r| r >= 0u16 {\n"
        "    core.CASE_KEYS[i]\n"
        "}\n"
    )
    b6 = classify_file("core/case_keys.blood", src_priv, "core")
    assert b6.count("Generated") == len(rows8) + 2, f"priv const 8/line bug: {b6.count('Generated')}"
    assert b6[-3:] == ["Contracts", "Executable", "Executable"], f"ensures |r| bug: {b6[-3:]}"
    print("SELF_TEST: PASS (6/6 fixture cases verified)")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("arm_dirs", nargs="*")
    ap.add_argument("--out", default="-")
    args = ap.parse_args()
    if args.self_test:
        self_test()
        return 0
    if not args.arm_dirs:
        ap.error("provide arm_dirs or --self-test")
    result = {os.path.basename(os.path.normpath(d)): count_arm(d) for d in args.arm_dirs}
    out_str = json.dumps(result, indent=2) + "\n"
    if args.out == "-":
        sys.stdout.write(out_str)
    else:
        with open(args.out, "w") as f:
            f.write(out_str)
    return 0


if __name__ == "__main__":
    sys.exit(main())
