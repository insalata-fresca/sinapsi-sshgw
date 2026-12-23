from test import *
from pathlib import Path
from random import Random
from hashlib import sha256
import math
def integration():
    # Exercise W4 with only part of a stream available. The process must
    # flush before receiving any part of the following request.
    with sp.Popen(gate,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.PIPE) as child:
        try:
            for req,ans in pairs:
                buf=frame(req)
                for cut in (buf[:1],buf[1:4],buf[4:]):
                    child.stdin.write(cut)
                    child.stdin.flush()
                assert child.stdout.read(len(frame(ans)))==frame(ans)
        finally:
            child.stdin.close()
        assert child.stdout.read()==child.stderr.read()==b''
        assert child.wait(timeout=5)==0
    print('interactive responses',len(pairs))
def unicode():
    data=Path('rattle-stage1-unicode15-lower.tsv').read_bytes()
    assert sha256(data).hexdigest()=='9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf'
    ps=[]
    for row in data.splitlines():
        a,b=(b'/'+chr(int(n,16)).encode() for n in row.split())
        ps.append((path(a,[[b]]+[[]]*5),out(5,a)))
    for n in [9,10,11,12,13,32,0x85,0xa0,0x1680,*range(8192,8203),8232,8233,8239,8287,12288]:
        ps.append((agg(chr(n).encode()),bytes([0,0,3,2,2,0,255,255])))
    for n in [0x180e,0x200b,0,0x10ffff]:
        ps.append((agg(chr(n).encode(),b'\0'),bytes([0,2,0,0,0,0,255,255])))
    for x in [b'\x80',b'\xc0\x80',b'\xc1\xbf',b'\xe0\x9f\xbf',b'\xed\xa0\x80',b'\xed\xbf\xbf',b'\xf0\x8f\xbf\xbf',b'\xf4\x90\x80\x80',b'\xf5\x80\x80\x80',b'\xe1\x80',b'\xf0',b'\xff']:
        ps.extend([(path(b'/'+x),out(2)),(path(b'/',[[x]]+[[]]*5),b'\4'),(cmd(x),line([[x]]))])
    check(ps)
    print('Unicode checks',len(ps))
def classes():
    ps=[]
    for n in range(1,6):
        for seq in product(range(6),repeat=n):
            if 5 in seq:
                d,t,k,i=0,3,1,seq.index(5)
            elif max(seq)>=3:
                d,t,k,i=0,3,2,next(i for i,x in enumerate(seq) if x>=3)
            elif max(seq):
                d,t,k,i=1,max(seq),0,max(i for i,x in enumerate(seq) if x)
            else:
                d,t,k,i=2,0,0,65535
            ps.append((agg(b'|'.join([b'x']*n),bytes(seq)),bytes([0,d,t,k,0,0])+u(i)))
    check(ps)
    print('class products',len(ps))
def limits():
    s=b'a'*24576
    z=b'/' + b'a'*4095
    p=[[b'x'*256]*255+ [b'**']]+[[]]*5
    ps=[
      (cmd(b'a '*12288),b'\3'),(cmd(b'a|'*12288),b'\0\12\0'),
      (cmd(b'a|'*12287+b'a'),b'\3'),(cmd(b'a '*12287+b'"'),b'\0\11\0'),
      (cmd(b'a '*512),line([[b'a']*512])),(cmd(b'a|'*63+b'a'),line([[b'a']]*64)),
      (agg(s,b'\0'),bytes([0,2,0,0,0,0,255,255])),
      (cmd(b'a'*65533),b'\3'),(agg(b'a',bytes(65529)),b'\3'),
      (agg(b'a',bytes(65528)+b'\6'),b'\1'),
      (path(z),out(0,z)),(path(z+b'a'),b'\3'),(path(b'/',[[],[b'z'*256]*32]+[[]]*4),out(0,b'/')),
      (path(b'/',[[],[b'z']*33]+[[]]*4),b'\3'),(path(b'/',[[b'\xff'*257]]+[[]]*5),b'\3'),
      (path(b'/',[[b'a']*256]+[[]]*4+[[b'\xff']]),b'\3'),(path(b'/',[[b'\xff']]+[[]]*5)+b'!',b'\1'),
      (path(b'/',[[b'']*32760]+[[]]*5),b'\3'),
      (path(b'/',[[],[],[],[b'**'],[],[b'**']]),out(0,b'/')),
      (path(b'/a',[[],[],[],[b'**'],[b'**'],[b'**']]),out(7,b'/a'))]
    assert all(len(x)<=65536 for x,y in ps)
    check(ps)
    print('boundary and priority checks',len(ps))
    gs=[b'**'+b'*?'*123+str(i).encode() for i in range(255)]
    req=path(z,[gs]+[[]]*5)
    assert len(req)>65536
    while len(req)>65536:
        gs.pop()
        req=path(z,[gs]+[[]]*5)
    t=time.monotonic()
    check([(req,out(0,z))])
    print('stress frame',len(req),len(gs),'globs, subprocess seconds',round(time.monotonic()-t,3))
def malformed():
    rng=Random(206)
    reqs=[bytes([rng.randrange(1,4)])+rng.randbytes(rng.randrange(2,180)) for _ in range(10000)]
    # Guaranteed trailing data after otherwise complete known payloads.
    check([(pairs[i%len(pairs)][0]+q,b'\1') for i,q in enumerate(reqs)])
    check([(bytes([x])+b'\1\2\3',b'\2') for x in range(256) if x not in (1,2,3)])
    print('trailing data and unknown opcodes',len(reqs)+253)
integration()
unicode()
classes()
limits()
malformed()
