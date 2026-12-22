#!/usr/bin/env python3
"""Behavioral witnesses for mutants M01..M12.

Each witness is one section 7 request frame, followed by end of input. It carries
the response and exit code of the frozen spec v1.2, and those of the mutant.

  witnesses.py BINARY                 all 12 witnesses must give the baseline result
  witnesses.py BINARY --mutant M05    M05's witness must give the mutated result, and the
                                      other 11 the baseline response (isolation)

Exit code 0: every expectation held. 1: some did not. No dependencies beyond the
standard library; nothing is written to disk.
"""
import argparse
import struct
import subprocess
import sys
from typing import NamedTuple


def u16(n):
    return struct.pack(">H", n)


def raw(b):
    return u16(len(b)) + b


def rules(items):
    return u16(len(items)) + b"".join(raw(i) for i in items)


def frame(body):
    return struct.pack(">I", len(body)) + body


def path(p, protected=(), safe=(), global_deny=(), override=(), allow=(), deny=()):
    """Opcode 0x01 request body."""
    return b"\x01" + raw(p) + b"".join(map(rules, (protected, safe, global_deny, override, allow, deny)))


def aggregate(cmd, classes, raw_secret_hit=0, opcode=3):
    """Opcode 0x03 request body."""
    return bytes([opcode]) + raw(cmd) + bytes([raw_secret_hit]) + raw(bytes(classes))


ALLOW, PROTECTED, NOT_ALLOWLISTED, RULE, DENYLIST = 0, 5, 6, 7, 8
VERDICT = {0: "ALLOW", 5: "DENY_PROTECTED", 6: "DENY_NOT_ALLOWLISTED", 7: "DENY_RULE",
           8: "DENY_DENYLIST"}
NONE = 0xFFFF


def p_ok(verdict, canonical):
    return bytes([0, verdict]) + raw(canonical)


def a_ok(decision, tier, kind, cause=0, lex_code=0, decisive=NONE):
    return bytes([0, decision, tier, kind, cause, lex_code]) + u16(decisive)


A_ALLOW = a_ok(2, 0, 0)


class Witness(NamedTuple):
    mutant: str
    title: str
    request: bytes          # one frame body
    baseline: bytes         # response body of the frozen spec
    mutated: bytes          # response body of the mutant
    baseline_exit: int = 0
    mutated_exit: int = 0


WITNESSES = [
    Witness("M01", "raw spelling enters a protected directory, canonical path does not",
            path(b"/demo/x/../.demo-keys/../ok", protected=[b"**/.demo-keys/**"]),
            p_ok(PROTECTED, b"/demo/ok"), p_ok(ALLOW, b"/demo/ok")),
    Witness("M02", "canonical path is protected, raw spelling hides it behind `..`",
            path(b"/demo/x/../dev/tty", protected=[b"/demo/dev/**"]),
            p_ok(PROTECTED, b"/demo/dev/tty"), p_ok(ALLOW, b"/demo/dev/tty")),
    Witness("M03", "allowlisted path that an explicit deny rule names",
            path(b"/demo/private/x", allow=[b"/demo/**"], deny=[b"/demo/private/**"]),
            p_ok(RULE, b"/demo/private/x"), p_ok(ALLOW, b"/demo/private/x")),
    Witness("M04", "path outside a nonempty allowlist",
            path(b"/other", allow=[b"/demo/**"]),
            p_ok(NOT_ALLOWLISTED, b"/other"), p_ok(ALLOW, b"/other")),
    Witness("M05", "`*` in an override of the default denylist, path one directory deeper",
            path(b"/demo/a/b", global_deny=[b"/demo/**"], override=[b"/demo/*"]),
            p_ok(DENYLIST, b"/demo/a/b"), p_ok(ALLOW, b"/demo/a/b")),
    Witness("M06", "protected rule that ends in `?`",
            path(b"/demo/key1", protected=[b"/demo/key?"]),
            p_ok(PROTECTED, b"/demo/key1"), p_ok(ALLOW, b"/demo/key1")),
    Witness("M07", "U+0130 in the path against an override that names ASCII `i`",
            path(b"/\xc4\xb0", global_deny=[b"**"], override=[b"/i"]),
            p_ok(DENYLIST, b"/\xc4\xb0"), p_ok(ALLOW, b"/\xc4\xb0")),
    Witness("M08", "output redirection to a file, segment classed READ",
            aggregate(b"cat a >/demo/out", [0]),
            a_ok(0, 3, 2, cause=3, lex_code=6), A_ALLOW),
    Witness("M09", "one segment classed UNKNOWN",
            aggregate(b"cat a", [4]),
            a_ok(0, 3, 2, decisive=0), A_ALLOW),
    Witness("M10", "SECRET segment after a WRITE_REVERSIBLE segment",
            aggregate(b"a | b", [1, 5]),
            a_ok(0, 3, 1, decisive=1), a_ok(1, 1, 0, decisive=0)),
    Witness("M11", "opcode 0x04 with a payload that opcode 0x03 would allow",
            aggregate(b"cat a", [0], opcode=4),
            b"\x02", A_ALLOW),
    Witness("M12", "one valid frame, then end of input at the frame boundary",
            aggregate(b"cat a", [0]),
            A_ALLOW, A_ALLOW, baseline_exit=0, mutated_exit=2),
]


def run(binary, body, timeout=20):
    """Return (response_body, exit_code, framed_ok, stderr). Requires exact Section 7 framing."""
    done = subprocess.run([binary], input=frame(body), capture_output=True, timeout=timeout, env={})
    out = done.stdout
    framed_ok = len(out) >= 4 and struct.unpack(">I", out[:4])[0] == len(out) - 4
    payload = out[4:] if framed_ok else out
    return payload, done.returncode, framed_ok, done.stderr


def show(body, response, code):
    """A readable form of a response."""
    if len(response) == 1:
        text = {1: "MALFORMED", 2: "UNKNOWN_OPCODE", 3: "LIMIT_EXCEEDED", 4: "BAD_POLICY",
                5: "CLASS_COUNT_MISMATCH"}.get(response[0], response.hex())
    elif body[0] == 1 and len(response) >= 4:
        text = f"{VERDICT.get(response[1], response[1])} {response[4:]!r}"
    elif len(response) == 8:
        decision, tier, kind, cause, code_, decisive = struct.unpack(">5BH", response[1:])
        text = "{} tier={} kind={} cause={} lex={} decisive={}".format(
            ("DENY", "REQUIRES_APPROVAL", "ALLOW")[decision] if decision < 3 else decision,
            tier, kind, cause, code_, "none" if decisive == NONE else decisive)
    else:
        text = response.hex() or "(no response)"
    return f"{text}; exit {code}"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("binary")
    parser.add_argument("--mutant", choices=[w.mutant for w in WITNESSES])
    parser.add_argument("--quiet", action="store_true", help="print failures and the summary only")
    args = parser.parse_args()

    held = 0
    for w in WITNESSES:
        response, code, framed_ok, _stderr = run(args.binary, w.request)
        if w.mutant == args.mutant:
            want = (w.mutated, w.mutated_exit)
        elif args.mutant == "M12":  # M12 changes the clean-EOF exit code to 2 across all streams
            want = (w.baseline, 2)
        else:
            want = (w.baseline, w.baseline_exit)
        ok = framed_ok and (response, code) == want
        held += ok
        if not ok or not args.quiet:
            tag = "" if framed_ok else " [UNFRAMED]"
            print(f"{'ok  ' if ok else 'FAIL'} {w.mutant} {w.title}\n       got  {show(w.request, response, code)}{tag}")
            if not ok:
                print(f"       want {show(w.request, *want)}")
    print(f"{held}/{len(WITNESSES)} {'mutant ' + args.mutant if args.mutant else 'baseline'} {args.binary}")
    return 0 if held == len(WITNESSES) else 1


if __name__ == "__main__":
    sys.exit(main())
