#!/usr/bin/env python3
"""Five synthetic reproducers for the Stage 2 shadow replay.

  synthetic-reproducers.py BINARY                 expect the frozen Stage 1 rules (D0)
  synthetic-reproducers.py BINARY --rules D5      expect the rules after D1 to D5
  synthetic-reproducers.py --write-frames FILE    write the requests as frames for replay-run

Every command is invented. Each one is sent as an aggregation request (opcode 0x03) in the
section 7 framing of the Stage 1 specification. The raw hit flag and the segment classes are
those that the gate's Go classifier gives for the command. Reproducers 4 and 5 are harmless
reads: the raw hit comes from `?` in a URL query and `[` in a search pattern, which D4 turns
into a refusal.

Exit code 0: every expectation held. 1: some did not. Python 3.11 or later, standard library
only. Nothing is written to disk without --write-frames.
"""
import argparse
import struct
import subprocess
import sys
from typing import NamedTuple

DENY, ALLOW = 0, 2
TIER_READ, TIER_UNKNOWN = 0, 3
NO_DENY, SECRET_PATH, CLASSIFICATION = 0, 1, 2
AGGREGATED, LEX_ERROR = 0, 3
AMPERSAND, SEMICOLON, UNTERMINATED_QUOTE = 3, 4, 9
READ = 0
NONE = 0xFFFF

DECISIONS = {0: "DENY", 1: "REQUIRES_APPROVAL", 2: "ALLOW"}
KINDS = {0: "NONE", 1: "SECRET_PATH", 2: "CLASSIFICATION"}
LEX_CODES = {0: "NONE", 3: "AMPERSAND", 4: "SEMICOLON", 9: "UNTERMINATED_QUOTE"}


def blob(b):
    return struct.pack(">H", len(b)) + b


def frame(body):
    return struct.pack(">I", len(body)) + body


def verdict(decision, tier, kind, cause=AGGREGATED, lex_code=0):
    """An OK response body without a decisive segment."""
    return struct.pack(">6BH", 0, decision, tier, kind, cause, lex_code, NONE)


def lex_refusal(code):
    return verdict(DENY, TIER_UNKNOWN, CLASSIFICATION, LEX_ERROR, code)


ALLOWED = verdict(ALLOW, TIER_READ, NO_DENY)
SECRET = verdict(DENY, TIER_UNKNOWN, SECRET_PATH)


class Reproducer(NamedTuple):
    title: str
    command: str
    raw_hit: int
    classes: tuple
    d0: bytes
    d5: bytes

    def body(self):
        return b"\x03" + blob(self.command.encode()) + bytes([self.raw_hit]) + blob(bytes(self.classes))


REPRODUCERS = [
    Reproducer("two commands joined by a semicolon",
               "cat /demo/a; cat /demo/b",
               0, (), lex_refusal(SEMICOLON), lex_refusal(SEMICOLON)),
    Reproducer("two commands joined by `&&`",
               "systemctl status demo && systemctl status demo2",
               0, (), lex_refusal(AMPERSAND), lex_refusal(AMPERSAND)),
    Reproducer("command cut inside a quoted argument, as in a truncated audit string",
               "grep 'pattern one' /demo/log | grep 'patt…",
               0, (), lex_refusal(UNTERMINATED_QUOTE), lex_refusal(UNTERMINATED_QUOTE)),
    Reproducer("D4 false positive: `?` in a URL query",
               "curl -fsS 'http://demo.invalid/items?page=1'",
               1, (READ,), ALLOWED, SECRET),
    Reproducer("D4 false positive: `[` in a search pattern",
               "cat /demo/log | grep -E '^/demo/[a-z]+' | head -5",
               1, (READ, READ, READ), ALLOWED, SECRET),
]


def show(response):
    if len(response) != 8 or response[0] != 0:
        return f"unexpected response {response.hex() or '(empty)'}"
    _, decision, _tier, kind, _cause, code, _ = struct.unpack(">6BH", response)
    text = DECISIONS.get(decision, str(decision))
    if kind:
        text += " / " + KINDS.get(kind, str(kind))
    if code:
        text += " / " + LEX_CODES.get(code, str(code))
    return text


def ask(binary, body):
    """Send one frame, then end of input. Returns the response body, or None if anything is off."""
    done = subprocess.run([binary], input=frame(body), capture_output=True, timeout=20, env={})
    out = done.stdout
    framed = len(out) >= 4 and struct.unpack(">I", out[:4])[0] == len(out) - 4
    if not framed or done.returncode != 0 or done.stderr:
        print(f"     exit {done.returncode}, {len(out)} stdout bytes, {len(done.stderr)} stderr bytes")
        return None
    return out[4:]


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("binary", nargs="?", help="path to a compiled gate-filter")
    parser.add_argument("--rules", choices=("D0", "D5"), default="D0")
    parser.add_argument("--write-frames", metavar="FILE")
    args = parser.parse_args()
    if not args.binary and not args.write_frames:
        parser.error("give a BINARY, --write-frames FILE, or both")

    if args.write_frames:
        with open(args.write_frames, "wb") as f:
            f.writelines(frame(r.body()) for r in REPRODUCERS)
        print(f"wrote {len(REPRODUCERS)} frames to {args.write_frames}")
    if not args.binary:
        return 0

    held = 0
    for number, r in enumerate(REPRODUCERS, 1):
        want = r.d5 if args.rules == "D5" else r.d0
        got = ask(args.binary, r.body())
        ok = got == want
        held += ok
        print(f"{'ok  ' if ok else 'FAIL'} {number} {r.title}\n     {r.command}")
        print(f"     got  {'no valid response' if got is None else show(got)}")
        if not ok:
            print(f"     want {show(want)}")
    print(f"{held}/{len(REPRODUCERS)} {args.rules} {args.binary}")
    return 0 if held == len(REPRODUCERS) else 1


if __name__ == "__main__":
    sys.exit(main())
