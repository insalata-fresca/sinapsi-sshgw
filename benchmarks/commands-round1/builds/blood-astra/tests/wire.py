"""Independent wire constructors and full response checks."""
import subprocess
from struct import pack

def raw(s):
    return s.encode('ascii') if isinstance(s, str) else s

def u16(n):
    return pack('>H', n)

def blob(s):
    return u16(len(s)) + raw(s)

def seq(items):
    return u16(len(items)) + b''.join(items)

def words(items):
    return seq(list(map(blob, items)))

def arg(kind=1, flags=0, seps='', choices=()):
    return bytes([kind, flags]) + blob(seps) + words(choices)

def opt(name, mode=0, a=b'', flags=0, effect=0):
    return blob(name) + bytes([mode, effect, flags]) + a

def node(path='x', flags=0, low=0, high=0, slots=(), opts=(), effect=0, group=0):
    if isinstance(path, str):
        path = path.split('/')
    return words(path) + bytes([group, effect, flags]) + u16(low) + u16(high) + seq(slots) + seq(opts)

def request(nodes=(), stages=(), dirs=()):
    return b'\1' + words(dirs) + seq(nodes) + seq(list(map(words, stages)))

def entry(level=0, code=0, word=65535, detail=0, paths=()):
    return bytes([level, code, detail]) + u16(word) + seq([pack('>HHB', *p) for p in paths])

def ok(*entries):
    return b'\0' + seq(entries)

def frame(body):
    return pack('>I', len(body)) + body

def run(data, exit_code=0):
    p = subprocess.run(['out/commands'], input=data, capture_output=True, timeout=40)
    assert p.returncode == exit_code, (p.returncode, exit_code, p.stderr[:400])
    return p.stdout

def batch(cases):
    data = b''.join(frame(q) for q, expected in cases)
    actual = run(data)
    at = 0
    for i, (q, expected) in enumerate(cases):
        want = frame(expected)
        seen = actual[at:at + len(want)]
        assert seen == want, (i, q[:150].hex(), want[:150].hex(), seen[:150].hex())
        at += len(want)
    assert at == len(actual)
    return len(cases)
