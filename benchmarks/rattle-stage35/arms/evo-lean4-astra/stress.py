from test import *
from pathlib import Path
from random import Random
from hashlib import sha256
import math
from concurrent.futures import ThreadPoolExecutor
def integration():
    # Exercise W4 with only part of a stream available. The process must
    # flush before receiving any part of the following request.
    with ThreadPoolExecutor(max_workers=1) as reader, \
         sp.Popen(gate,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.PIPE) as child:
        try:
            for req,ans in pairs:
                response=reader.submit(child.stdout.read,len(frame(ans)))
                buf=frame(req)
                for cut in (buf[:1],buf[1:4],buf[4:]):
                    child.stdin.write(cut)
                    child.stdin.flush()
                assert response.result(timeout=60)==frame(ans)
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
    ps.append((agg(b'\0',b'\0'),bytes([0,0,3,2,3,12,255,255])))
    for n in [0x180e,0x200b,0x10ffff]:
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
            command=b'|'.join([b'x']*n)
            ps.append((agg(command,bytes(seq)),bytes([0,d,t,k,0,0])+u(i)))
            first=seq.index(5) if 5 in seq else 65535
            ps.append((agg(command,bytes(seq),1),bytes([0,0,3,1,0,0])+u(first)))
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
      (path(b'/',[[],[],[],[b'**'],[],[b'**']]),out(8,b'/')),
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
def roots():
    s=b'/demo'
    g=[b'/DEMO/**']
    check([
        (path(s,[[],[],[],[],[],g]),out(8,s)),
        (path(s,[[],[],[],[],[b'**'],g]),out(7,s)),
        (path(s,[[],[],[b'**'],g,[],[]]),out(0,s)),
        (path(s,[[],[],[],g,[],[b'**']]),out(8,s)),
        (path(s,[g,[s],[],[],[],[]]),out(0,s)),
        (path(s,[g,[],[],g,g,[]]),out(5,s)),
        (path(b'/demo/../ok',[g,[],[],[],[],[]]),out(5,b'/ok')),
        (path(b'/a/../demo',[g,[b'/a/../demo'],[],[],[],[]]),out(5,s)),
        (subtree(b'/demo',b'/demo/****'),out(0,s))])
    # Independent token-language oracle on ASCII canonical paths.
    import re
    def matches(g,s):
        ts=re.findall(rb'\*\*|.',g,flags=re.S)
        forms=[ts]
        if len(ts)>2 and ts[-2:]==[b'/',b'**']:
            forms.append(ts[:-2])
        lang={b'*':b'[^/]*', b'?':b'[^/]', b'**':b'[^\n]*'}
        return any(re.fullmatch(b''.join(lang.get(x,re.escape(x)) for x in form)+b'\n?',s)
                   for form in forms)
    probes=[]
    for n in range(4):
        for stem in product([b'a',b'/',b'?',b'*',b'**',b'\n'],repeat=n):
            for suffix in [b'/**',b'/***',b'/****',b'/**/**',b'/**/a']:
                g=b''.join(stem)+suffix
                for s in [b'/',b'/a',b'/a\n',b'/a\n\n',b'/a/a',b'/a/\n',b'/\n',b'/\n/a']:
                    probes.append((subtree(s,g),out(5 if matches(g,s) else 0,s)))
    check(probes)
    print('subtree policy and pattern checks',9+len(probes))
def policy_matrix():
    raw,canonical=b'/tmp/../DeMo',b'/DeMo'
    # Each entry records its matching spellings, independently of the policy logic.
    choices=[([],set()),([b'/x'],set()),([b'/tmp/**'],{raw}),
             ([b'/demo/**'],{canonical}),([b'**'],{raw,canonical})]
    probes=[]
    for protected,gd,ov,al,dn in product(choices,repeat=5):
        for safe in [[],[raw.lower()],[canonical.lower()],[raw.lower(),canonical.lower()]]:
            policy=[protected[0],safe,gd[0],ov[0],al[0],dn[0]]
            blocked=any(s.lower() not in safe for s in protected[1])
            global_hit=canonical in gd[1]
            exempt=canonical in ov[1]
            denied=canonical in dn[1]
            # Ordered applicable verdicts, including simultaneous failures.
            reasons=[(blocked,5),(denied,7 if al[0] else 8),(global_hit and not exempt,8),
                     (al[0] and canonical not in al[1],6)]
            v=next((v for active,v in reasons if active),0)
            probes.append((path(raw,policy),out(v,canonical)))
    check(probes)
    print('policy combinations',len(probes))
def controls():
    probes=[]
    def denied(kind=2,cause=3,code=12):
        return bytes([0,0,3,kind,cause,code,255,255])
    for b in range(256):
        x=bytes([b])
        if b in [9,10,13] or b>=128:
            for q in (b"'",b'"'):
                probes.append((cmd(q+x+q),line([[x]])))
            probes.append((cmd(x),line([]) if b==9 else bytes([0,8,b]) if b<128 else line([[x]])))
            continue
        if 32<=b<127:
            continue
        err=bytes([0,12,b])
        for before in [b'',b'a',b"'",b'"',b'"\\',b'"\\\\',b'*',b'a|',b'a >/dev/null ',
                       b'a >&2|',b'a &>>\t/dev/null\t',b'a '*513,b'a|'*65]:
            s=before+x+b';'
            probes.extend([(cmd(s),err),(agg(s),denied()),(agg(s,b'\5',1),denied(1))])
        for before,code,detail in [(b'\\',8,92),(b'"\\\"',1,0),(b'$',8,36),(b'"$',2,36),
                                   (b'>/dev/null',6,0),(b'>&2',6,0),(b'>>\t',6,0),
                                   (b'&>/dev/null',3,0),(b'|',5,0),(b'#',7,0),(b';',4,0)]:
            probes.append((cmd(before+x),bytes([0,code,detail])))
        probes.extend([(agg(x+b'\xff',r=1),denied(1,1,0)),(agg(x,b'\6'),b'\1'),
                       (agg(x,r=2),b'\1'),(agg(x,bytes(65)),b'\3'),(cmd(x)+b'!',b'\1'),
                       (path(b'/'+x,[[b'/'+x]]+[[]]*5),out(5,b'/'+x))])
    probes.extend([(cmd(b'a'*24575+b'\0'),bytes([0,12,0])),
                   (cmd(b'\0'+b'a'*24576),b'\3'),(agg(b'\0'+b'a'*24576),b'\3'),
                   (agg(b'\x0b\x0c',r=1),denied(1,2,0)),(agg(b'a\x0c'),denied())])
    check(probes)
    print('control byte and precedence checks',len(probes))
def raw_hits():
    probes=[]
    # Early returns never borrow an index, even with SECRET at zero.
    for command,cause,code in [
        (b'\xff',1,0),(b'\x00\xff',1,0),(b'',2,0),(b' \t',2,0),(b'\x0b',2,0),
        (b'"\x5c"',3,1),(b'"$',3,2),(b'&',3,3),(b';',3,4),(b'|',3,5),
        (b'>oops',3,6),(b'#',3,7),(b'\nX',3,8),(b"'",3,9),(b'a|',3,10),
        (b'*',3,11),(b'\x7f',3,12),(b'2>/dev/null',4,0)]:
        for cs in [b'',b'\5',b'\4\5',bytes([5])*64]:
            probes.append((agg(command,cs,1),bytes([0,0,3,1,cause,code,255,255])))
    s=b'|'.join([b'a']*64)
    for i in range(64):
        cs=bytes([4])*i+bytes([5])*(64-i)
        for raw in (0,1):
            probes.append((agg(s,cs,raw),bytes([0,0,3,1,0,0,0,i])))
    for raw in (0,1):
        for command,cs,status in [(b'a',b'\6',1),(b'\xff',b'\6',1),(b'',bytes(65),3),
                (b'a'*24577,b'\5',3),(b'a '*513,b'\5',3),(s+b'|a',b'\5',3),
                (s,b'\5',5),(b'a',b'\5\5',5),(b'a',bytes(64)+b'\6',1)]:
            probes.append((agg(command,cs,raw),bytes([status])))
        probes.append((agg(b'a',b'\5',raw)+b'!',b'\1'))
    check(probes)
    print('raw prechecks, indices and statuses',len(probes))
def server_priority():
    probes=[]
    raw,canonical=b'/tmp/../DeMo',b'/DeMo'
    for allow in ([],[b'/x'],[b'/demo/**']):
        for safe in ([],[b'/demo'],[raw.lower()],[b'/demo',raw.lower()]):
            for protection in ([],[b'/tmp/**'],[b'/demo/**'],[b'**']):
                for global_rule,override in product(([],[b'/demo/**']),repeat=2):
                    policy=[protection,safe,global_rule,override,allow,[b'/x']]
                    protected=((protection in ([b'/tmp/**'],[b'**']) and raw.lower() not in safe)
                               or (protection in ([b'/demo/**'],[b'**']) and b'/demo' not in safe))
                    before=5 if protected else 8 if global_rule and not override else 6 if allow==[b'/x'] else 0
                    after=5 if protected else 7 if allow else 8
                    probes.append((path(raw,policy),out(before,canonical)))
                    policy[-1] += [b'/DEMO/**',b'/demo']
                    probes.append((path(raw,policy),out(after,canonical)))
    check(probes)
    print('before and after server deny append',len(probes))
integration()
server_priority()
raw_hits()
controls()
roots()
policy_matrix()
unicode()
classes()
limits()
malformed()
