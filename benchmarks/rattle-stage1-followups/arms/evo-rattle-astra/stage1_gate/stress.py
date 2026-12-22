"""Additional checks derived solely from the frozen specification."""
from smoke import *
import hashlib,itertools,random,time
from pathlib import Path
table=Path('/work/spec/rattle-stage1-unicode15-lower.tsv').read_bytes()
assert hashlib.sha256(table).hexdigest()=='9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf'
mapping={int(a,16):int(b,16) for a,b in (r.split() for r in table.splitlines())}
count=0
def check():
    global count
    run(b''.join(frame(q) for q,r in cases),0,b''.join(frame(r) for q,r in cases))
    count+=len(cases)
    cases.clear()
check()
# Every listed mapping, the dotted I exception and all other BMP scalars.
for u in range(65536):
    if 0xd800<=u<=0xdfff or u in (42,63,91,93): continue
    p=b'/v'+chr(u).encode()
    key=b'/v'+chr(mapping.get(u,u)).encode()
    ev(p,5,p.rstrip(b'/'),([key],[],[],[],[],[]))
    if len(cases)==1000: check()
check()
for n in range(1,6):
    cmd=b'|'.join([b'x']*n)
    for cls in itertools.product(range(6),repeat=n):
        if 5 in cls: d,t,k,i=0,3,1,cls.index(5)
        elif max(cls)>2: d,t,k,i=0,3,2,next(i for i,c in enumerate(cls) if c>=3)
        elif max(cls): d,t,k,i=1,max(cls),0,max(i for i,c in enumerate(cls) if c)
        else: d,t,k,i=2,0,0,65535
        add(agg(cmd,cls),bytes([0,d,t,k,0,0])+be(i))
        first=cls.index(5) if 5 in cls else 65535
        add(agg(cmd,cls,1),bytes([0,0,3,1,0,0])+be(first))
check()
for n in [64,65]:
    c=b'|'.join([b'x']*n)
    add(lex(c),ok(*[[b'x']]*n) if n==64 else b'\3')
    add(agg(c,[0]*n),bytes([0,2,0,0,0,0,255,255]) if n==64 else b'\3')
for n in [512,513]:
    add(lex(b'x '*n),ok([b'x']*n) if n==512 else b'\3')
for n in [24576,24577]:
    add(lex(b'A'*n),ok([b'A'*n]) if n==24576 else b'\3')
for n in [4096,4097]:
    p=b'/'+b'q'*(n-1)
    add(path(p),b'\0\0'+field(p) if n==4096 else b'\3')
for n in [256,257]:
    add(path(b'/',([b'x']*n,[],[],[],[],[])),b'\0\0'+field(b'/') if n==256 else b'\3')
    add(path(b'/',([b'x'*n],[],[],[],[],[])),b'\0\0'+field(b'/') if n==256 else b'\3')
for n in [32,33]:
    add(path(b'/',([],[b'x']*n,[],[],[],[])),b'\0\0'+field(b'/') if n==32 else b'\3')
for b in [b'\xc0\x80',b'\x80',b'\xed\xa0\x80',b'\xf0\x8f\x80\x80',b'\xf4\x90\x80\x80',b'\xf5\x80\x80\x80',b'\xfe',b'\xc2',b'\xe2\x82']:
    ev(b'/*'+b,2)
    add(path(b'/',([b],[],[],[],[],[])),b'\4')
    add(agg(b,[]),bytes([0,0,3,2,1,0,255,255]))
    add(lex(b),ok([b]))
add(path(b'/',([b'\xff']*257,[],[],[],[],[]))+b'!',b'\1')
add(path(b'/',([b'\xff']*257,[],[],[],[],[])),b'\3')
add(path(b'/',([],[b'X'],[],[],[],[])),b'\4')
add(agg(b' '*24577,[6]),b'\1')
add(agg(b' '*24577,[0]),b'\3')
add(agg(b'#',[0],1),bytes([0,0,3,1,3,7,255,255]))
add(agg(b'x',[0],1),bytes([0,0,3,1,0,0,255,255]))
check()
print(count,'deterministic frames OK',flush=True)
rng=random.Random(101)
data=b''.join(frame(bytes([rng.randrange(1,4)])+rng.randbytes(rng.randrange(100))) for _ in range(20000))
p=subprocess.run([exe],input=data,capture_output=True,timeout=60)
assert p.returncode==0 and not p.stderr
i=0
for _ in range(20000):
    n=int.from_bytes(p.stdout[i:i+4],'big')
    assert 1<=n<=65536 and p.stdout[i+4]<=5
    i+=4+n
assert i==len(p.stdout)
print('20000 random bodies, complete response framing OK',flush=True)
