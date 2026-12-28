"""The wrapper (sections 7.1 and 8, W1 to W5), against reference.py. usage: frames.py PROGRAM [ROUNDS]"""

import os
import random
import subprocess
import sys

import reference as ref

PROGRAM = sys.argv[1]
ROUNDS = int(sys.argv[2]) if len(sys.argv) > 2 else 400
rng = random.Random(7)
plain = {"path": [b"demo"], "kind": 0, "effect": 0, "flags": 0, "min": 0, "max": 0, "slots": [], "options": []}
DEMO = ref.enc_request({"dirs": [], "nodes": [plain]}, [[b"demo"]])


def frame(body):
    return len(body).to_bytes(4, "big") + body


def expected(data):
    """The output and the exit code, by section 7.1."""
    out = b""
    while data:
        size = int.from_bytes(data[:4], "big")
        if len(data) < 4 or not 1 <= size <= 262144 or len(data) < 4 + size:
            return out, 2
        out += frame(ref.respond(data[4:4 + size]))
        data = data[4 + size:]
    return out, 0


def check(what, got, want):
    if got != want:
        sys.exit(f"WRONG {what}\n  got  {got!r:.400}\n  want {want!r:.400}")


def whole(data):
    done = subprocess.run([PROGRAM], input=data, capture_output=True, timeout=20)
    check(data[:60], (done.stdout, done.returncode, done.stderr), (*expected(data), b""))


# The end of the input at every byte of two frames.
two = frame(DEMO) + frame(b"\x02ignored")
for end in range(len(two) + 1):
    whole(two[:end])

# Wrong and extreme lengths, alone and after a frame.
for size in (0, 1, 262143, 262144, 262145, 2**24, 2**31, 2**32 - 1):
    head = size.to_bytes(4, "big")
    for before in (b"", frame(DEMO)):
        whole(before + head)
        whole(before + head + bytes(min(size, 262145)))
        whole(before + head + bytes(min(size, 262145)) + frame(DEMO))

# Random frames, some with a wrong length or cut off.
for _ in range(ROUNDS):
    data = b""
    for _ in range(rng.randrange(6)):
        body = rng.choice([DEMO, DEMO[:-1], b"\x01", bytes(rng.randrange(1, 3000)), rng.randbytes(rng.randrange(1, 40)),
                           b"\x01" + rng.randbytes(rng.randrange(1, 40))])
        data += frame(body)
    if rng.random() < 0.3:
        data += rng.randbytes(rng.randrange(8))
    whole(data)

# One response before the next frame is sent, with the input in small pieces.
process = subprocess.Popen([PROGRAM], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
for body in [DEMO, b"\x02", b"\x01", bytes(200000), DEMO]:
    data = frame(body)
    while data:
        size = rng.choice([1, 2, 3, 5, 70000])
        os.write(process.stdin.fileno(), data[:size])
        data = data[size:]
    want = frame(ref.respond(body))
    got = b""
    while len(got) < len(want):
        got += os.read(process.stdout.fileno(), len(want) - len(got))
    check("a response at once", got, want)
process.stdin.close()
check("the end", (process.stdout.read(), process.wait()), (b"", 0))
print("frames: right")
