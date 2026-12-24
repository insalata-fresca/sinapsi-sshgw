import sys;sys.path.insert(0,'/work/devtools')
import model as m, struct, subprocess, time, random
R=random.Random(int(sys.argv[1]) if len(sys.argv)>1 else 5)
big=lambda b:struct.pack('>I',len(b))+b
def run(rs,cmp=True):
    t=time.time();o=subprocess.run(['./out/gate'],input=b''.join(map(big,rs)),stdout=subprocess.PIPE,stderr=subprocess.PIPE);t=time.time()-t
    out=o.stdout;at=0;bad=0
    for b in rs:
        n=struct.unpack('>I',out[at:at+4])[0];g=out[at+4:at+4+n];at+=4+n
        if cmp and g!=m.handle(b):
            bad+=1
            if bad<4:print('BAD',b[:200],g[:80],m.handle(b)[:80])
    print('n',len(rs),'t %.3f'%t,'rc',o.returncode,o.stderr[:200],'bad',bad,'left',len(out)-at, out[:6])
pr=lambda p,g,s=[],gd=[],go=[],al=[],de=[]:b'\1'+m.f(p)+m.fl(g)+m.fl(s)+m.fl(gd)+m.fl(go)+m.fl(al)+m.fl(de)
# long globs, derived from the path so that they often match, crossing word borders
rs=[]
for _ in range(6000):
    A=['a','b','/','é','É','x','\n','😀','K','\u212a']
    p='/'+''.join(R.choice(A) for _ in range(R.randint(50,260)))
    def g():
        o='';i=0;q=p.replace('//','/')
        while i<len(q) and len(o.encode())<250:
            r=R.random()
            if r<.05:o+='*';i+=R.randint(0,3)
            elif r<.1:o+='**';i+=R.randint(0,6)
            elif r<.13:o+='***';i+=R.randint(0,6)
            elif r<.2:o+='?'*(2 if q[i]=='😀' else 1);i+=1
            else:o+=q[i].swapcase() if q[i] in 'abxéÉ' else q[i];i+=1
        return o.encode()[:256].decode('utf-8','ignore').encode()+(b'**' if R.random()<.5 and len(o.encode())<250 else b'')
    k=R.random()
    rs.append(pr(p.encode(),[g()] if k<.4 else [],[],[g()] if k>.4 else [],[g()] if k>.8 else [],[g(),g()] if .4<k<.6 else [],[g()] if k>.5 else []))
run(rs)
from collections import Counter
print(Counter(m.handle(b)[:2] for b in rs))
# worst cases
P=b'/'+b'a'*4095
for name,p,gs in [('star-a',P,[b'*a'*128]*230),('dstar',P,[(b'**a'*85)]*230),('nomatch',P,[(b'/'+b'*a'*127+b'b')]*230),
  ('wide',b'/'+'é'.encode()*2047,[('*'+'*'.join(chr(0x100+2*i+1) for i in range(83))+'*').encode()[:256].decode('utf8','ignore').encode()]*230),
  ('q',P,[(b'/'+b'?'*50+b'**'+b'?'*100+b'**')]*230),('slashes',b'/a'*2048,[b'**a'*85]*230)]:
    b=pr(p,gs); assert len(b)<=65536,len(b)
    run([b]*5,False)
    b=pr(p,[],[],gs); run([b],False)
c=24576
for x in [b'a'*c,b'a|'*(c//2),b'a '*(c//2),b"'"*c,b'"'+b'\\'*(c-1),b'>/dev/null '*(c//11),b'1>/dev/null'*3,b' '*c,'\u3000'.encode()*(c//3),b'a'+b' '*(c-1),b'a|'*63+b'a',b'a|'*64+b'a',b'9'*c, b'>'+b' '*(c-1),b'a >'+b'\t'*(c-20)+b'/dev/null']:
    run([b'\2'+m.f(x),b'\3'+m.f(x)+b'\1\0\0',b'\3'+m.f(x)+b'\0\0\x40'+b'\0'*64,b'\3'+m.f(x)+b'\0\0\x40'+b'\0'*63+b'\5',b'\3'+m.f(x)+b'\0\0\x41'+b'\0'*65])
# caps edges
e=[]
for n in (4095,4096,4097):e.append(pr(b'/'+b'a'*(n-1),[b'**']))
for n in (255,256,257):e+=[pr(b'/a',[b'a'*n]),pr(b'/a',[b'\xff'*n]),pr(b'/a',[],[b'a'*n]),pr(b'/a',[b'x']*(n-1),[],[b'\xff']),pr(b'/a',[b'x']*100,[],[],[],[],[b'']*(n-100)),pr(b'/'+b'a'*(n-1),[],[b'/'+b'a'*(n-1)],[b'**'+b'?'*(n-2)])]
for n in (31,32,33):e.append(pr(b'/a',[b'/a'],[b'/a']*n))
for n in (24575,24576,24577):e+=[b'\2'+m.f(b'a'*n),b'\3'+m.f(b'a'*n)+b'\0\0\1\0',b'\3'+m.f(b'a'*n)+b'\2\0\1\0']
e+=[b'\2'+m.f(b'a'*65533),b'\1'+m.f(b'/a')+b'\x7f\xf0'+b'\0'*65500,b'\1',b'\0'*65536,b'\1'*65536,b'\2'*65536,b'\3'*65536]
run(e)
run([bytes([R.randrange(4)])+bytes(R.choice([0,0,0,0,1,2,47,97,42,R.randrange(256)]) for _ in range(R.randint(0,40))) for _ in range(60000)])
