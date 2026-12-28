"""Black box wire tests. Run inside the supplied container."""
import re, subprocess, struct, random, select
from pathlib import Path

spec = Path('/spec.md').read_text()
exe = '/out/commands'
def section(name):
    return spec.split(chr(96)*3 + name + '\n')[1].split(chr(96)*3)[0].splitlines()

def u(n): return struct.pack('>H', n)
def v(n): return struct.pack('>I', n)
def raw(x): return x.encode() if isinstance(x, str) else x
def blob(x): return u(len(raw(x))) + raw(x)
def seq(xs): return u(len(xs)) + b''.join(xs)
def strings(xs): return seq(list(map(blob, xs)))
def frame(x): return v(len(x)) + x
def request(nodes=(), stages=(), dirs=()):
    return b'\1' + strings(dirs) + seq(nodes) + seq(list(map(strings, stages)))

def arg(kind=1, flags=0, seps=b'', words=()):
    return bytes([kind, flags]) + blob(seps) + strings(words)
def opt(name, mode=0, effect=0, flags=0, a=b''):
    return blob(name) + bytes([mode,effect,flags]) + a
def node(path='demo', kind=0, effect=0, flags=0, low=0, high=0, slots=(), opts=()):
    return (strings(path.split('/') if isinstance(path,str) else path)
            + bytes([kind,effect,flags]) + u(low) + u(high) + seq(slots) + seq(opts))
def entry(cls=0, code=0, detail=0, word=65535, paths=()):
    return bytes([cls,code,detail]) + u(word) + seq([u(i)+u(j)+bytes([f]) for i,j,f in paths])
def ok(*es): return b'\0'+seq(es)
def flags(parts,names):
    return sum(1<<i for i,k in enumerate(names.split()) if k in parts)
def field(parts,k,default='0'):
    return next((p[len(k)+1:] for p in parts if p.startswith(k+'=')),default)
def slot(s):
    k,*attrs = s.split(',')
    seps,words='',[]
    for a in attrs:
        if a.startswith('seps('): seps=a[5:-1]
        if a.startswith('words('): words=a[6:-1].split('|')
    return arg(1+'path number word host url text'.split().index(k),int('target' in attrs),seps,words)
def table(change=''):
    dirs=[]
    nodes={}
    for line in section('table'):
        parts=line.split()
        if parts[0]=='verbdirs':
            dirs=parts[1:]
        elif parts[0]=='node':
            name=parts[1]
            options={}
            slots=field(parts,'slots','')
            nodes[name]=(dict(kind=int(parts[2]=='group'),effect=int(field(parts,'effect')),
                flags=flags(parts,'dashdash interleave word_style stdin sends recurses needs_selector pipe_stdin'),
                low=int(field(parts,'min')),high=int(field(parts,'max')),
                slots=[slot(s) for s in slots.split(';')] if slots else []),options)
        else:
            mode='none attached separate either optional'.split().index(parts[1])
            options[parts[0]]=opt(parts[0],mode,int(field(parts,'effect')),
                flags(parts,'repeatable sends recurses follows selector fills_first'),
                slot(parts[2]) if mode else b'')
    if change=='verbdirs=/': dirs=['/']
    elif change.startswith('remove verbdirs'): dirs=[]
    elif change:
        _,name,*option=change.split()
        if option: del nodes[name][1][option[0]]
        else: del nodes[name]
    return [node(name,opts=list(opts.values()),**kw) for name,(kw,opts) in nodes.items()],dirs

cases=[]
def add(body,expected):
    assert 1 <= len(body) <= 262144, len(body)
    cases.append((body,expected))

codes={k:int(n,16) for n,k in re.findall(r'\| .0x([0-9A-F]{2}). \| .([A-Z_]+). \|',spec)}
for block in ['examples','variants']:
    for line in section(block):
        if line.startswith('#'): continue
        *change,pos,cmd,cls,code,detail,word,paths=map(str.strip,line.split('|'))
        nodes,dirs=table(*change)
        cmd=re.sub(r'(.)\{(\d+)\}',lambda m:m[1]*int(m[2]),cmd)
        stage=['' if w=='""' else w for w in cmd.split()]
        if ' to ' in paths: paths=' '.join('1:'+str(i) for i in range(8,72))
        ps=[(int(i),int(j),int(bool(r))) for i,j,r in re.findall(r'(\d+):(\d+)(r?)',paths)]
        e=entry(int(cls),codes[code],ord(detail[1]) if detail.startswith("'") else int(detail),
                65535 if word=='-' else int(word),ps)
        add(request(nodes,[['demo']]*int(pos)+[stage],dirs), ok(*([entry()]*int(pos)+[e])))

demo=node()
base=request([demo],[['demo']])
assert base==bytes.fromhex(''.join(section('frame')))
for i in range(1,len(base)): add(base[:i],b'\1')
for b in range(256):
    if b!=1: add(bytes([b])+base,b'\2')
add(base,ok(entry()))
add(request([demo]),ok())
add(base+b'!',b'\1')
add(request([demo],[[]]),b'\1')
add(request([node(effect=4)]),b'\1')
add(request([demo,demo]),b'\4')
add(request([node(opts=[opt('-ab')])]),b'\4')
many=[['demo']]*17
add(request([demo],many),b'\3')
add(request([demo],many)+b'!',b'\1')
add(request([demo,demo],many),b'\3')
for n in (65537,262144): add(bytes(n),b'\2')
for nd in [node([]),node(kind=2),node(opts=[opt('-x',5,a=arg())]),
           node(opts=[opt('-a',flags=64)]),node(opts=[opt('-a',effect=4)]),
           node(slots=[arg(0)]),node(slots=[arg(7)]),node(slots=[arg(flags=2)])]:
    add(request([nd],many),b'\1')
for path in ['','-x','a b','a=','\x7f',b'\xff',b'a/b']:
    add(request([node([path])]),b'\4')
for d in ['','//','/x/','/.','/..','/x/../a','/a//b','abc',b'/\x80']:
    add(request(dirs=[d]),b'\4')
for nd in [node(kind=1,low=1),node(kind=1,high=1),node(kind=1,slots=[arg()]),
           node(kind=1,opts=[opt('-a',flags=32)]),node(high=1),
           node(high=1,low=2,slots=[arg()]),node(high=513,slots=[arg()]),node(slots=[arg()]),
           node(high=1,slots=[arg()],opts=[opt('-a',flags=32)]),
           node(opts=[opt('-a'),opt('-a')]),
           *[node(opts=[opt(x)]) for x in ('','-','--','---a','-!','-a-',b'--\0','--a=')],
           *[node(high=1,slots=[a]) for a in (arg(6,1),arg(words=['a']),arg(3,words=['']))]]:
    add(request([nd]),b'\4')
for body in [request(dirs=['/']*9), request(dirs=['/'+'a'*256]),
             request([demo]*513),request([node(['a']*5)]),request([node('a'*65)]),
             request([node(opts=[opt('--'+'a'*63)])]),request([node(opts=[opt('-a')]*129)]),
             request([node(opts=[opt('-a')]*128)]*33),request([node(slots=[arg()]*5)]),
             request([node(slots=[arg(seps='abcde')])]),
             request([node(slots=[arg(3,words=['a']*65)])]),
             request([node(slots=[arg(3,words=['a'*65])])]),
             request([node(slots=[arg(3,words=['a']*64)])]*33),
             request(stages=[['']*513]),request(stages=[['a'*4097]]),
             request(stages=[['a'*4096]*6+['b']])]:
    add(body,b'\3')
    add(body+b'\0',b'\1')
add(request(stages=[['a'*4096]*6]),ok(entry(4,1,word=0)))
add(request(stages=[['']*512]),ok(entry(4,1,word=0)))
add(request([node('n'+str(i)) for i in range(512)],[['n511']]*16),ok(*[entry()]*16))

def run(data,rc=0):
    p=subprocess.run([exe],input=data,stdout=subprocess.PIPE,timeout=60)
    assert p.returncode==rc,(len(data),p.returncode,rc)
    return p.stdout
def decode(data,n):
    at=0
    for i in range(n):
        size=int.from_bytes(data[at:at+4],'big')
        assert 1<=size<=262144 and at+4+size<=len(data),(i,size,at,len(data))
        yield data[at+4:at+4+size]
        at+=4+size
    assert at==len(data)
def verify():
    data=b''.join(frame(x) for x,y in cases)
    out=run(data)
    for i,res in enumerate(decode(out,len(cases))):
        x,y=cases[i]
        assert res==y,(i,x[-70:],res,y)
    assert run(b'')==b''
    assert run(frame(base)+v(262144)+bytes(262143),2)==frame(ok(entry()))
    for tail in [v(0),v(262145),v(2**32-1)]+[frame(base)[:i] for i in range(1,len(frame(base)))]:
        assert run(frame(base)+tail,2)==frame(ok(entry()))
    with subprocess.Popen([exe],stdin=subprocess.PIPE,stdout=subprocess.PIPE) as p:
        for byte in frame(base):
            p.stdin.write(bytes([byte]))
            p.stdin.flush()
        assert select.select([p.stdout],[],[],5)[0]
        assert p.stdout.read(len(frame(ok(entry()))))==frame(ok(entry()))
        p.stdin.close()
        assert p.wait(timeout=5)==0
    print(len(cases),'expected responses, truncation and flush checks passed')


# Group-local options, accumulated policy, and order across argument types.
for node_effect in range(4):
    for opt_effect in range(4):
        for leaf_effect in range(4):
            for last_effect in range(4):
                ns=[node('x',1,node_effect,64,opts=[opt('-a',3,opt_effect,16,arg(1,1,'@'))]),
                    node('x/y',0,leaf_effect,34,1,1,[arg(1,1,'@')],[opt('-a',1,last_effect,0,arg(6,0,'='))])]
                stage=['x','-aA@B','y','C@D','-av=w']
                effects=[node_effect,opt_effect,leaf_effect,0,last_effect]
                e=(entry(3,17,word=effects.index(3)) if 3 in effects else
                   entry(max(effects),paths=[(1,2,1),(1,4,0),(3,0,1),(3,2,0),(4,4,0)]))
                add(request(ns,[stage]),ok(e))

for sends in (0,1):
    for follow in (0,1):
        for target in (0,1):
            for pipe in (0,1):
                for rec in (0,1):
                    for select_flag in (0,1):
                        nd=node('x',flags=64+128*pipe,high=1,slots=[arg(1,target,'@')],
                            opts=[opt('-f',flags=2*sends+4*rec+8*follow+16*select_flag)])
                        ans=[]
                        for pos in (0,1):
                            code=(18 if not select_flag else 19 if pos and sends else
                                  0 if not rec or (pipe and pos and not target) else
                                  20 if follow else 21 if not target else 0)
                            ans.append(entry(3,code) if code else entry(paths=[(2,0,target*rec),(2,2,0)]))
                        add(request([nd],[['x','-f','d@d']]*2),ok(*ans))

def single(nd,words,answer):
    add(request([nd],[['x']+words]),ok(answer))

for mode in range(5):
    nd=node('x',opts=[opt('-a',mode,a=arg(6) if mode else b''),
                      opt('--alpha',mode,a=arg(6) if mode else b'')])
    for option in ('-a','--alpha'):
        for form in ('bare','separate','attached','equal'):
            w=[option]
            if form=='separate': w.append('v')
            if form=='attached': w[0]+='v'
            if form=='equal': w[0]+='='
            detail=0
            word=1
            if form=='bare': code=7 if mode in (1,2,3) else 0
            elif form=='separate':
                code=[15,7,0,0,15][mode]
                if code==15: word=2
            elif option=='-a':
                if not mode: code,detail=5,ord(w[0][-1])
                else: code=8 if mode==2 or form=='equal' else 0
            elif form=='attached': code=5
            else: code=[6,0,8,0,0][mode]
            single(nd,w,entry(4,code,detail,word) if code else entry())
single(node('x'),[b'-\xff'],entry(4,5,255,1))
single(node('x'),[b'-\x00'],entry(4,5,0,1))
single(node('x',opts=[opt('-a',flags=1)]),['-'+'a'*4095],entry())
for kind,valids,invalids in [
    (2,['+'+'1'*18,'-0','0'],['1'*19,'','+','-','1.0','1\x00']),
    (3,[b'\xff'],['A','',b'\xff\0']),
    (4,[':',':_-','x'*253],['_','-','x'*254,'',b'x\xff']),
    (5,['X://a','x://://'],['x://','x:/x','x://a b','x://[','x://]', 'x://\\','x://}',b'x://\x7f'])]:
    nd=node('x',flags=1,high=1,slots=[arg(kind,words={3:[b'\xff'],5:['x']}.get(kind,[]))])
    for value in valids+invalids:
        single(nd,['--',value],entry() if value in valids else entry(4,13,word=2))
single(node('x',flags=2,high=1,slots=[arg(1),arg(2)],opts=[opt('-f',flags=32)]),
       ['p','-f'],entry(4,15,word=1))
single(node('x',flags=2,high=2,slots=[arg(1,0,'@'),arg(2)]),
       ['@'*65+'a','x'],entry(4,13,word=2))
single(node('x',flags=2,high=2,slots=[arg(1),arg(2)],opts=[opt('-f',flags=32)]),
       ['a','-f'],entry(4,13,word=1))
single(node('x',high=1,slots=[arg(1,0,b'\0\0')]),[b'\0\0a\0'],entry(paths=[(1,0,0),(1,1,0),(1,2,0)]))
# Hit the largest legal request with 4096 distinct (node, option) pairs.
def packed(extra):
    ns=[]
    for i in range(32):
        opts=[opt('--'+str(j).zfill(56+int(i*128+j<extra))) for j in range(128)]
        ns.append(node('n'+str(i),opts=opts))
    return request(ns,[['n31','--'+str(127).zfill(56)]])
large=packed(262144-len(packed(0)))
assert len(large)==262144
add(large,ok(entry()))
add(request([node('x',flags=32,high=1,slots=[arg(1,1,'@')])],[['x','@'*63+'a']]*16),
    ok(*[entry(paths=[(1,i,int(i==0)) for i in range(64)])]*16))
add(request([node('x',high=512,slots=[arg(6)])],[['x']+['']*511]),ok(entry()))
add(request([node('x',flags=2,high=512,slots=[arg(6),arg(6)],opts=[opt('-f',flags=32)])],
            [['x']+['']*510+['-f']]),ok(entry()))
add(request([node('n'+str(j),high=1,slots=[arg(3,words=['w']*64)]) for j in range(32)],
            [['n31','w']]),ok(entry()))
add(request([node('x',flags=4,opts=[opt('-'+'a'*62),opt('--'+'b'*62)])],
            [['x','-'+'a'*62,'--'+'b'*62]],['/'+'a'*255]*8),ok(entry()))
add(request([node('x',high=1,slots=[arg(6,0,'@')])],[['x','a'*4094+'@x']]),
    ok(entry(paths=[(1,4095,0)])))
add(request([node('x',opts=[opt('-a',flags=1)])],[['x']+['-'+'a'*4095]*5+['-'+'a'*4094]]),ok(entry()))
add(request([node('a',1),node('a/b',1),node('a/b/c',1),node('a/b/c/d',1)],
            [['a','b','c','d'],['a','b','c','d','e']]),ok(entry(4,4),entry(4,3,word=4)))
for i in range(64,67):
    single(node('x',effect=3,high=1,slots=[arg(6,0,'@')]),['@'*i+'a'],
           entry(3,17,word=0) if i==64 else entry(4,16))
# Wire counts are u16 even when they greatly exceed semantic limits.
for huge in (request(dirs=['']*65535), request(stages=[['']*65535]),
             request(stages=[['']]*65534), request([node(high=1,slots=[arg(3,words=['']*65535)])]),
             request([node('x',opts=[opt('-a')]*32000)])):
    assert len(huge)<=262144
    add(huge,b'\3')
    add(huge[:-1],b'\1')
add(request(stages=[['']]*65533+[[]]),b'\1')
for flags in [0,1,2,4,8,16,32,63]:
    for mode in [0,1,2,3,4]:
        a=arg(1,1,b'@') if mode else b''
        nd=node('x',flags=2,high=2,slots=[arg(6),arg(6)],opts=[opt('-t',mode,0,flags,a)])
        w=['-t','a@b'] if mode==2 else ['-ta@b'] if mode else ['-t']
        ps=[] if mode==0 else [(2,0,int(bool(flags&4))),(2,2,0)] if mode==2 else [
            (1,2,int(bool(flags&4))),(1,4,0)]
        single(nd,w,entry(3,20) if flags&4 and flags&8 else entry(3,21) if flags&4 and not mode else entry(paths=ps))
verify()


# Stable, generative checks. Validate full entry boundaries even on mutations
# for which this harness deliberately doesn't try to predict the answer.
def entries(body):
    if body[0]:
        assert len(body)==1 and body[0]<=4
        return None
    def num(i):
        assert i+2<=len(body)
        return int.from_bytes(body[i:i+2],'big')
    pos=3
    es=[]
    for _ in range(num(1)):
        start=pos
        cls,code,detail=body[pos:pos+3]
        n=num(pos+5)
        assert n<=64 and (not n or cls<=2)
        assert (cls<=2 and code==0) or (cls==3 and 17<=code<=21) or (cls==4 and 1<=code<=16)
        assert detail==0 or code==5
        pos+=7
        last=(-1,-1)
        for _ in range(n):
            here=(num(pos),num(pos+2))
            assert here>last and body[pos+4]<=1
            last=here
            pos+=5
        es.append(body[start:pos])
    assert pos==len(body)
    return es

rng=random.Random(79849)
def batch(xs):
    return list(decode(run(b''.join(map(frame,xs))),len(xs)))

mutations=[]
for _ in range(1500):
    x=bytearray(rng.choice(cases)[0][:4000])
    for _ in range(rng.randint(1,5)):
        x[rng.randrange(len(x))]=rng.randrange(256)
    mutations.append(bytes(x))
for _ in range(500):
    mutations.append(b'\1'+rng.randbytes(rng.randrange(500)))
responses=batch(mutations)
assert responses==batch(mutations[::-1])[::-1]
for r in responses: entries(r)
print(len(responses),'mutations and independent replay passed')

variants=[]
for _ in range(400):
    args=['x','-a','-b','-ab','--','-n2','-n','1','-f','--x=A','--x=B','--x','p','q','-','a=b']
    stages=[[rng.choice(['x','/x','/bin/x'])]+rng.choices(args,k=rng.randrange(7)) for _ in range(4)]
    for small in (False,True):
        choices=['A'] if small else ['A','B']
        opts=[opt('-a',flags=4),opt('-n',3,1,1,arg(2)),opt('--x',3,0,1,arg(3,words=choices))]
        if not small: opts.extend([opt('-b',effect=2),opt('-f',flags=8)])
        nodes=[node('x',flags=139,high=8,slots=[arg(1,1,'=')],opts=opts)]
        if not small: nodes.append(node('y'))
        dirs=['/'] if small else ['/','/bin']
        variants.append(request(nodes,stages,dirs))
        variants.append(request(nodes,[stages[0],[''],stages[3],stages[2]],dirs))
answers=list(map(entries,batch(variants)))
for i in range(0,len(answers),4):
    full,changed,small,small_changed=answers[i:i+4]
    for source,other in [(full,changed),(small,small_changed)]:
        assert len(source)==len(other)==4
        assert source[0]==other[0] and source[2:]==other[2:][::-1]
    for x,y in zip(full,small):
        assert y[0]==4 or x==y
print(len(variants),'table restriction and stage independence frames passed')
