from smoke import *
import time, random, functools

def test(req,expected):
    run(frame(req),0,frame(expected))

# A legal full body with a command preceding it, then a fragmented request.
# Wait for partial delivery without prematurely closing stdin.
p=subprocess.Popen([exe],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
req=frame(lex(b'a'*24576))
for j,k in zip([0,1,2,3,4,6,4095,4096,8189],[1,2,3,4,6,4095,4096,8189,len(req)]):
    p.stdin.write(req[j:k]);p.stdin.flush()
    if k<len(req):
        assert not select.select([p.stdout],[],[],0.02)[0]
assert select.select([p.stdout],[],[],5)[0]
expected=frame(ok([b'a'*24576]))
assert p.stdout.read(len(expected))==expected
p.stdin.close()
assert p.wait()==0 and not p.stdout.read() and not p.stderr.read()
for n in range(1,len(frame(lex(b'cmd')))):
    run(frame(lex(b'a'))+frame(lex(b'cmd'))[:n],2,frame(ok([b'a'])))
# Boundaries for legal path, policy and malformed full-size requests.
full=path(b'/',([b'z'*256]*253+[b'q'*244],[],[],[],[],[]))
assert len(full)==65536
test(full,b'\0\0'+field(b'/'))
test(full[:6]+b'\xff'*65530,b'\1')
test(path(b'/'+b'a/'*2047),b'\0\0'+field(b'/a'*2047))
test(path(b'/'+b'a/../'*819),b'\0\0'+field(b'/'))
cmd=b'|'.join([b'x '*7+b"''"]*64)
test(lex(cmd),ok(*([[b'x']*7+[b'']]*64)))
# Independent concatenation matcher for small patterns. No reference fixtures.
def ordinary(g,s):
    @functools.lru_cache(None)
    def m(i,j):
        if i==len(g): return j==len(s) or s[j:]==b'\n'
        if g[i]==42:
            double=g[i:i+2]==b'**'
            stop=10 if double else 47
            for k in range(j,len(s)+1):
                if m(i+1+double,k): return True
                if k<len(s) and s[k]==stop: break
            return False
        return j<len(s) and (s[j]!=47 if g[i]==63 else s[j]==g[i]) and m(i+1,j+1)
    return m(0,0)
def match(g,s):
    return ordinary(g,s) or (len(g)>3 and g.endswith(b'/**') and ordinary(g[:-3],s))
rng=random.Random(123)
batch=[]
for i in range(10000):
    g=bytes(rng.choices(b'**?/a\nb',k=rng.randrange(14)))
    if i%2: g+=b'/**'
    s=b'/'+bytes(rng.choices(b'ab\n/',k=rng.randrange(13)))
    c=b'/'+b'/'.join(filter(None,s.split(b'/')))
    denied=match(g,s) or match(g,c)
    batch.append((path(s,([g],[],[],[],[],[])),bytes([0,5*denied])+field(c)))
run(b''.join(frame(q) for q,r in batch),0,b''.join(frame(r) for q,r in batch))
print('fragmentation, truncation, caps and 10000 concatenation checks passed',flush=True)
p=b'/'+b'a'*4095
start=time.monotonic()
test(path(p,([b'?'*255+b'b']*238,[],[],[],[],[])),b'\0\0'+field(p))
print('large DP case seconds',round(time.monotonic()-start,3))
