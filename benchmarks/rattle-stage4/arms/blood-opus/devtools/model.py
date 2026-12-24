"""Naive model written straight from the specification text; development aid only."""
import random, struct, subprocess, sys, time
LOW={}
for l in open('/packet/rattle-stage1-unicode15-lower.tsv'):
    a,b=l.split('\t'); LOW[int(a,16)]=int(b,16)
def u8(s):
    try: return s.decode('utf-8')
    except UnicodeDecodeError: return None
def key(s):
    t=u8(s).encode('utf-16-be'); 
    return [LOW.get(u,u) if u!=0x130 else u for u in struct.unpack('>%dH'%(len(t)//2),t)]
def toks(k):
    o=[];i=0
    while i<len(k):
        if k[i]==42 and i+1<len(k) and k[i+1]==42: o.append('D');i+=2
        elif k[i]==42:o.append('S');i+=1
        elif k[i]==63:o.append('Q');i+=1
        else:o.append(k[i]);i+=1
    return o
def full(t,k):
    R={0}
    for x in t:
        N=set()
        for p in R:
            if x=='D':
                N.add(p)
                while p<len(k) and k[p]!=10: p+=1;N.add(p)
            elif x=='S':
                N.add(p)
                while p<len(k) and k[p]!=47: p+=1;N.add(p)
            elif x=='Q':
                if p<len(k) and k[p]!=47:N.add(p+1)
            elif p<len(k) and k[p]==x:N.add(p+1)
        R=N
    return len(k) in R
def match(g,s):
    t=toks(key(g));k=key(s)
    return full(t,k) or (len(k)>0 and k[-1]==10 and full(t,k[:-1]))
def ANY(l,s): return any(match(g,s) for g in l)
def ev(p,P):
    prot,safe,gd,go,al,de=P
    if p[:1]!=b'/':return 1,b''
    if u8(p) is None:return 2,b''
    if any(c in b'*?[]' for c in p):return 3,b''
    st=[]
    for s in p.split(b'/'):
        if s in(b'',b'.'):continue
        if s==b'..':
            if not st:return 4,b''
            st.pop()
        else:st.append(s)
    c=b'/'+b'/'.join(st)
    def PROT(s): return key(s) not in [list(e) for e in safe] and ANY(prot,s)
    if PROT(c) or PROT(p):return 5,c
    if al:
        if not ANY(al,c):return 6,c
        if ANY(de,c):return 7,c
        return 0,c
    if (ANY(gd,c) or ANY(de,c)) and not ANY(go,c):return 8,c
    return 0,c
class E(Exception):pass
def lex(c):
    n=len(c);segs=[];seg=[];tok=b'';inT=False;quoted=False;q=None;ex=False;i=0
    bound=lambda j:j==n or c[j:j+1] in(b' ',b'\t',b'|')
    def redir(s,fd):
        i=s+1
        if i<n and c[i:i+1]==b'&':
            if not fd:return None
            j=i+1
            while j<n and c[j:j+1].isdigit():j+=1
            return j if j>i+1 and bound(j) else None
        if i<n and c[i:i+1]==b'>':i+=1
        while i<n and c[i:i+1] in(b' ',b'\t'):i+=1
        if c[i:i+9]!=b'/dev/null':return None
        return i+9 if bound(i+9) else None
    while i<n:
        b=c[i:i+1]
        if q:
            if q==b'"' and b==b'\\' and i+1<n:
                if c[i+1:i+2]==b'"':raise E(1,0)
                if c[i+1:i+2]==b'\\':i+=1
            if b==q:q=None;i+=1;continue
            if q==b'"' and b in b'$`':raise E(2,b[0])
            tok+=b;inT=True;i+=1;continue
        if b in b'\'"':q=b;inT=True;quoted=True
        elif b in b' \t' or b==b'&' or b==b'|' :
            j=None
            if b==b'&':
                if i+1<n and c[i+1:i+2]==b'>':j=redir(i+1,False)
                if j is None:raise E(3,0)
            if inT:seg.append(tok);tok=b'';inT=False;quoted=False
            if b==b'&':i=j;continue
            if b==b'|':
                if not seg:raise E(5,0)
                segs.append(seg);seg=[]
        elif b==b';':raise E(4,0)
        elif b==b'>':
            if quoted or any(x not in b'0123456789' for x in tok):raise E(6,0)
            j=redir(i,True)
            if j is None:raise E(6,0)
            tok=b'';inT=False;i=j;continue
        elif b==b'#':
            if not inT:raise E(7,0)
            tok+=b
        elif b in b'<(){}`$\\\n\r':raise E(8,b[0])
        else:
            if b in b'*?[' or (b==b'~' and (not inT or c[i-1:i]==b'=')):ex=True
            tok+=b;inT=True
        i+=1
    if q:raise E(9,0)
    if inT:seg.append(tok)
    if seg:segs.append(seg)
    elif segs:raise E(10,0)
    if ex:raise E(11,0)
    return segs
WS=set([0x20,0x85,0xa0,0x1680,0x2028,0x2029,0x202f,0x205f,0x3000])|set(range(9,14))|set(range(0x2000,0x200b))
def lim(s):return len(s)>64 or sum(map(len,s))>512
def agg(cmd,hit,cls):
    r=lambda d,t,k,c,l=0,x=0xffff:struct.pack('>BBBBBBH',0,d,t,k,c,l,x)
    if u8(cmd) is None:return r(0,3,2,1)
    if all(ord(x) in WS for x in u8(cmd)):return r(0,3,2,2)
    try:s=lex(cmd)
    except E as e:return r(0,3,1 if hit or e.args[0]==11 else 2,3,e.args[0])
    if not s:return r(0,3,2,4)
    if lim(s):return b'\3'
    if len(cls)!=len(s):return b'\5'
    v=(2,0,0);d=0xffff
    for k,x in enumerate(cls):
        if x==5:return r(0,3,1,0,0,k)
        if x in(3,4):
            if v[0]!=0:v=(0,3,2);d=k
        elif x in(1,2) and v[0]!=0:
            v=(1,2 if x==2 or v[1]==2 else 1,0);d=k
    return r(*v,0,0,d)
class Bad(Exception):pass
def handle(b):
    if b[0] not in(1,2,3):return b'\2'
    at=1
    def take(n):
        nonlocal at
        if at+n>len(b):raise Bad
        at+=n;return b[at-n:at]
    u16=lambda:struct.unpack('>H',take(2))[0]
    by=lambda:take(u16())
    try:
        if b[0]==1:
            p=by();L=[]
            for _ in range(6):L.append([by() for _ in range(u16())])
        elif b[0]==2:c=by()
        else:
            c=by();h=take(1)[0];cl=take(u16())
            if h>1 or any(x>5 for x in cl):raise Bad
        if at!=len(b):raise Bad
    except Bad:return b'\1'
    if b[0]==1:
        gl=[L[i] for i in(0,2,3,4,5)]
        if len(p)>4096 or sum(map(len,gl))>256 or len(L[1])>32 or any(len(g)>256 for l in L for g in l):return b'\3'
        if any(u8(g) is None for l in gl for g in l) or any(x<0x20 or x>0x7e or 65<=x<=90 for e in L[1] for x in e):return b'\4'
        v,c=ev(p,L);return struct.pack('>BBH',0,v,len(c))+c
    if len(c)>24576:return b'\3'
    if b[0]==2:
        try:s=lex(c)
        except E as e:return bytes([0,*e.args])
        if lim(s):return b'\3'
        return b'\0\0\0'+struct.pack('>H',len(s))+b''.join(struct.pack('>H',len(x))+b''.join(struct.pack('>H',len(t))+t for t in x) for x in s)
    if len(cl)>64:return b'\3'
    return agg(c,h,cl)
f=lambda x:struct.pack('>H',len(x))+x
fl=lambda l:struct.pack('>H',len(l))+b''.join(map(f,l))
R=random.Random(int(sys.argv[1]) if len(sys.argv)>1 else 1)
SEG=[b'a',b'b',b'demo',b'DEMO',b'.',b'..',b'',b'a.key',b'x\n',b'\n','é'.encode(),'É'.encode(),'Key'.encode(),'😀'.encode(),'İ'.encode(),b'dev',b'null',b'aa',b'aab']
GP=[b'*',b'**',b'***',b'?',b'/',b'/',b'a',b'b',b'demo',b'.key',b'\n','É'.encode(),b'dev',b'null',b'x',b'[',b'A','😀'.encode(),b'k','ß'.encode(),'Ⅷ'.encode()]
def path():
    s=b'/'.join([b'']*(R.random()<.97)+[R.choice(SEG) for _ in range(R.randint(0,7))])
    if R.random()<.05:s+=R.choice([b'\xff',b'*',b']',b'?',b'\xed\xa0\x80',b'\xc0\xaf',b'\xf4\x90\x80\x80'])
    return s
def glob():
    g=b''.join(R.choice(GP) for _ in range(R.randint(0,R.choice([3,8,8,40]))))
    return (g+(b'\xff' if R.random()<.004 else b''))
def low(p):return bytes(x+32 if 65<=x<=90 else x for x in p if 32<=x<127)
def genl(n):return [glob() for _ in range(R.randint(0,n))]
FR=[b'a',b'cat',b' ',b' ',b'\t',b'|',b'"',b"'",b'\\',b'\\\\',b'$',b'`',b'&',b'>',b'>>',b'>/dev/null',b'2>/dev/null',b'&>/dev/null',b'>&2',b'>& ',b'/dev/null',b'~',b'=~',b'=',b'#',b'*',b';',b'<',b'\n',b'\r',b'\xff',b'\0','é'.encode(),b'\xc2\xa0','​'.encode(),b'7',b']',b'[',b'}',b'()',b'?']
W=[1]*len(FR)
def cmd():
    r=R.random()
    if r<.3: return b'|'.join(b' '.join(R.choice([b'cat',b'f',b"'x y'",b'"q\\\\"',b'2>/dev/null',b'>>  /dev/null',b"''",b'x~',b'']) for _ in range(R.randint(1,4))) for _ in range(R.randint(1,5)))
    if r<.33: return b'|'.join([b'a']*R.randint(60,68))
    if r<.35: return b' '.join([b'a']*R.randint(508,516))
    if r<.4: return b''.join(R.choice([b' ',b'\t',b'\n',b'\r',' '.encode(),'　'.encode(),'\u0085'.encode(),'᠎'.encode(),' '.encode()]) for _ in range(R.randint(0,5)))
    return b''.join(R.choice(FR) for _ in range(R.randint(0,R.choice([3,6,12]))))
def nst(c):
    try:return len(lex(c))
    except E:return R.randint(0,3)
def req():
    r=R.random()
    if r<.5:
        p=path();safe=[low(path()) for _ in range(R.randint(0,2))]
        if R.random()<.3:safe.append(low(p))
        if R.random()<.01:safe.append(b'A')
        b=b'\1'+f(p)+fl(genl(3))+fl(safe)+fl(genl(3))+fl(genl(2))+fl(genl(R.choice([0,0,4])))+fl(genl(2))
    elif r<.75:b=b'\2'+f(cmd())
    else:
        c=cmd();n=nst(c)+(R.random()<.05)
        b=b'\3'+f(c)+bytes([R.choice([0,1])])+struct.pack('>H',n)+bytes(R.choice([0,0,0,1,2,3,4,5]) for _ in range(n))
    if R.random()<.03:
        b=bytearray(b);k=R.randrange(len(b));b[k]=R.randrange(256);b=bytes(b)
    if R.random()<.02:b=b[:R.randint(1,len(b))]
    if R.random()<.01:b+=b'\0'
    return b
if __name__=='__main__':
    N=int(sys.argv[2]) if len(sys.argv)>2 else 60000
    rs=[req() for _ in range(N)]
    big=lambda b:struct.pack('>I',len(b))+b
    t=time.time();o=subprocess.run(['./out/gate'],input=b''.join(map(big,rs)),stdout=subprocess.PIPE,stderr=subprocess.PIPE)
    print('time',time.time()-t,'rc',o.returncode,'stderr',o.stderr[:300]);out=o.stdout;at=0;bad=0;hist={}
    for b in rs:
        if at+4>len(out):print('EOF');break
        n=struct.unpack('>I',out[at:at+4])[0];g=out[at+4:at+4+n];at+=4+n
        w=handle(b);hist[(b[0] if b[0]<4 else 9,w[:2])]=hist.get((b[0] if b[0]<4 else 9,w[:2]),0)+1
        if g!=w:
            bad+=1
            if bad<6:print('BAD',b,'got',g,'want',w)
    print('bad',bad,'leftover',len(out)-at);print(sorted(hist.items()))
