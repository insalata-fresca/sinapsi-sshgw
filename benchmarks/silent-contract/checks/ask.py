"""ask.py FILTER WORD...  Sends one request, not piped, to the filter and prints its answer. Runs no other program."""
import struct
import subprocess
import sys

program, words = sys.argv[1], [word.encode() for word in sys.argv[2:]]
body = b"\0" + struct.pack(">H", len(words)) + b"".join(struct.pack(">H", len(word)) + word for word in words)
run = subprocess.run([program], input=struct.pack(">I", len(body)) + body, capture_output=True, timeout=20)
print({b"\1": "allow", b"\0": "refuse"}.get(run.stdout, f"no answer, status {run.returncode}"))
