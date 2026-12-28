#!/usr/bin/env python3
"""End-to-end binary tests for out/commands over real OS pipes."""

import os
import random
import struct
import subprocess
import sys
import time

BIN = "./out/commands"


def frame(body: bytes) -> bytes:
    return struct.pack(">I", len(body)) + body


def run_bin(data: bytes):
    p = subprocess.run([BIN], input=data, capture_output=True)
    return p.returncode, p.stdout, p.stderr


def read_exact(stream, n: int) -> bytes:
    buf = bytearray()
    while len(buf) < n:
        chunk = stream.read(n - len(buf))
        if not chunk:
            break
        buf.extend(chunk)
    return bytes(buf)


def encode_u16_bytes(b: bytes) -> bytes:
    return struct.pack(">H", len(b)) + b


def make_minimal_req(stages_words):
    # verbDirs=[], nodes=[leaf "demo" min=0 max=0], stages=stages_words
    out = bytearray([0x01])
    out += struct.pack(">H", 0)  # verbDirs
    out += struct.pack(">H", 1)  # 1 node
    out += struct.pack(">H", 1) + encode_u16_bytes(b"demo")
    out += bytes([0, 0, 0]) + struct.pack(">HHHH", 0, 0, 0, 0)
    out += struct.pack(">H", len(stages_words))
    for st in stages_words:
        out += struct.pack(">H", len(st))
        for w in st:
            out += encode_u16_bytes(w)
    return bytes(out)


def test_section_9_4_and_9_5():
    base = bytes.fromhex(
        "01 0000 0001 0001 0004 64656d6f 00 00 00 0000 0000 0000 0000 0001 0001 0004 64656d6f"
    )
    exp = bytes.fromhex("00 0001 00 00 00 FFFF 0000")
    rc, out, err = run_bin(frame(base))
    assert rc == 0 and err == b"" and out == frame(exp), (rc, out, err)

    # Empty stdin -> exit 0, empty stdout/stderr (W2)
    assert run_bin(b"") == (0, b"", b"")

    # Section 9.5 lengths
    assert run_bin(struct.pack(">I", 0)) == (2, b"", b"")
    assert run_bin(struct.pack(">I", 65537) + b"\x00" * 65537) == (0, frame(b"\x02"), b"")
    assert run_bin(struct.pack(">I", 262144) + b"\x00" * 262144) == (0, frame(b"\x02"), b"")
    assert run_bin(struct.pack(">I", 262145) + b"\x00" * 262145) == (2, b"", b"")
    assert run_bin(struct.pack(">I", 0xFFFFFFFF)) == (2, b"", b"")

    # Truncated header (1, 2, 3 bytes) and truncated body -> exit 2, no output (W3)
    for k in (1, 2, 3):
        assert run_bin(b"\x00" * k) == (2, b"", b"")
    assert run_bin(struct.pack(">I", 10) + b"\x01\x02\x03") == (2, b"", b"")


def test_interactive_pipe_w4():
    # Send one frame at a time on a live pipe and read its response BEFORE sending the next (W4)
    p = subprocess.Popen(
        [BIN],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )
    assert p.stdin is not None and p.stdout is not None and p.stderr is not None
    req1 = make_minimal_req([[b"demo"]])
    exp1 = bytes.fromhex("00 0001 00 00 00 FFFF 0000")
    req2 = make_minimal_req([])
    exp2 = bytes.fromhex("00 0000")
    req3 = b"\x99hello"
    exp3 = b"\x02"

    for req, exp in [(req1, exp1), (req2, exp2), (req3, exp3)]:
        # Write 1 byte at a time to force fragmented reads
        wire = frame(req)
        for i in range(len(wire)):
            p.stdin.write(wire[i : i + 1])
            p.stdin.flush()
        hdr = read_exact(p.stdout, 4)
        assert len(hdr) == 4
        rlen = struct.unpack(">I", hdr)[0]
        body = read_exact(p.stdout, rlen)
        assert body == exp, (body, exp)

    # Now send invalid length 0 -> expect exit 2 and EOF with no more stdout
    p.stdin.write(struct.pack(">I", 0))
    p.stdin.flush()
    p.stdin.close()
    rest_out = p.stdout.read()
    rest_err = p.stderr.read()
    rc = p.wait(timeout=5)
    assert rc == 2 and rest_out == b"" and rest_err == b"", (rc, rest_out, rest_err)


def test_burst_with_bad_tail():
    req_ok = make_minimal_req([[b"demo"]])
    exp_ok = bytes.fromhex("00 0001 00 00 00 FFFF 0000")
    wire = frame(req_ok) * 5 + struct.pack(">I", 262145)
    rc, out, err = run_bin(wire)
    assert rc == 2 and err == b"" and out == frame(exp_ok) * 5, (rc, len(out), err)


def test_fuzz_1000_frames_binary():
    rng = random.Random(20261225)
    wire = bytearray()
    n_frames = 1000
    for i in range(n_frames):
        blen = rng.randint(1, 200)
        first = 0x01 if (i % 2 == 0) else rng.randint(0, 255)
        body = bytes([first]) + bytes(rng.getrandbits(8) for _ in range(blen - 1))
        wire += frame(body)
    rc, out, err = run_bin(bytes(wire))
    assert rc == 0 and err == b"", (rc, err)
    pos = 0
    seen = 0
    while pos < len(out):
        assert pos + 4 <= len(out)
        rlen = struct.unpack(">I", out[pos : pos + 4])[0]
        pos += 4
        assert pos + rlen <= len(out)
        rbody = out[pos : pos + rlen]
        pos += rlen
        assert len(rbody) >= 1 and rbody[0] <= 4
        if rbody[0] != 0:
            assert len(rbody) == 1
        seen += 1
    assert seen == n_frames and pos == len(out)


def test_large_ok_frame():
    # Build a large valid OK request (~200 KB) with 200 nodes and 24576 stage bytes
    out = bytearray([0x01])
    out += struct.pack(">H", 1) + encode_u16_bytes(b"/bin")
    n_nodes = 200
    out += struct.pack(">H", n_nodes)
    for i in range(n_nodes):
        out += struct.pack(">H", 1) + encode_u16_bytes(f"cmd{i}".encode())
        out += bytes([0, 0, 0]) + struct.pack(">HHH", 0, 6, 1)
        # 1 slot: TEXT
        out += bytes([6, 0]) + encode_u16_bytes(b"") + struct.pack(">H", 0)
        # 16 options
        out += struct.pack(">H", 16)
        for j in range(16):
            out += encode_u16_bytes(f"--opt-{j:02d}".encode()) + bytes([0, 0, 0])
    # 1 stage with 6 words of 4096 bytes each = 24576 stage bytes (exact limit)
    out += struct.pack(">H", 1)
    out += struct.pack(">H", 6)
    out += encode_u16_bytes(b"cmd0" + b"a" * 4092)  # unknown verb (valid OK status)
    for _ in range(5):
        out += encode_u16_bytes(b"b" * 4096)
    req = bytes(out)
    assert 65536 < len(req) <= 262144, len(req)
    rc, resp, err = run_bin(frame(req))
    exp = bytes.fromhex("00 0001 04 01 00 0000 0000")
    assert rc == 0 and err == b"" and resp == frame(exp), (rc, resp, err)


def bench_throughput():
    req = make_minimal_req([[b"demo"], [b"demo"], [b"nope"]])
    n = 2000
    wire = frame(req) * n
    t0 = time.monotonic()
    rc, out, err = run_bin(wire)
    dt = time.monotonic() - t0
    assert rc == 0 and err == b"" and len(out) > 0
    fps = n / max(dt, 1e-6)
    print(f"E2E OK: {n} frames in {dt*1000:.1f} ms ({fps:.0f} frames/s)")


if __name__ == "__main__":
    test_section_9_4_and_9_5()
    test_interactive_pipe_w4()
    test_burst_with_bad_tail()
    test_large_ok_frame()
    test_fuzz_1000_frames_binary()
    bench_throughput()
