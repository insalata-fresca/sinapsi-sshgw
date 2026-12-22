import struct, subprocess, sys, select
exe=sys.argv[1]
def be(n): return struct.pack('>H',n)
def field(b): return be(len(b))+b
def frame(b): return struct.pack('>I',len(b))+b
def seq(xs): return be(len(xs))+b''.join(field(x) for x in xs)
def path(p,pol=([],)*6): return b'\1'+field(p)+b''.join(map(seq,pol))
def lex(c): return b'\2'+field(c)
def agg(c,k,raw=0): return b'\3'+field(c)+bytes([raw])+field(bytes(k))
def ok(*segments): return bytes(3)+be(len(segments))+b''.join(map(seq,segments))
cases=[]
def add(req,resp): cases.append((req,resp))
def ev(p,code,c=b'',pol=([],)*6): add(path(p,pol),bytes([0,code])+field(c))
pol=([b'/demo/dev/**',b'**/.demo-keys/**'],[b'/demo/dev/null'],[b'**/secrets/**'],[b'**/app/**/*.conf'],[],[b'/demo/private/**'])
for p,k,c in [(b'/demo/dev/null',0,None),(b'/DEMO/DEV/NULL',0,None),(b'/demo/dev/null/',5,b'/demo/dev/null'),(b'/demo/dev/./null',5,b'/demo/dev/null'),(b'/demo/dev/null\n',5,None),(b'/demo/x/../.demo-keys/../ok',5,b'/demo/ok'),(b'/demo/secrets/token.txt',8,None),(b'/demo/secrets/app/a/b.conf',0,None),(b'/a//b/./c/',0,b'/a/b/c'),(b'/a/..',0,b'/'),(b'/..',4,b''),(b'demo',1,b''),(b'\xff',1,b''),(b'/x\xff',2,b''),(b'/a]',3,b'')]:
    ev(p,k,p if c is None else c,pol)
for p,k in [(b'/demo/secrets/token.txt',8),(b'/demo/private/x',7),(b'/other',6),(b'/demo/dev/tty',5)]: ev(p,k,p,pol[:4]+([b'/demo/**'],pol[5]))
for g,p,m in [('/demo/**','/demo/a\nb',0),('/demo/*','/demo/a\nb',1),('/demo/**','/demo/a\n',1),('/demo/**','/demo/a\n\n',0),('**/x','/x',1),('/demo/?','/demo/😀',0),('/demo/??','/demo/😀',1),('**/*.key','/demo/a.Key',1),('/i','/İ',0),('/DEMO/A','/demo/a',1)]:
    ev(p.encode(),5*m,p.encode(),([g.encode()],[],[],[],[],[]))
# D1. Both acceptance rows, independent spellings and every glob list.
tree = [b'/demo/**']
for g,p,k,c in [
    (b'/demo/**', b'/demo', 5, b'/demo'),
    (b'/demo/**', b'/demo/', 5, b'/demo'),
    (b'/D?mo/**', b'/demo\n', 5, b'/demo\n'),
    (b'/demo/**', b'/demo\n\n', 0, b'/demo\n\n'),
    (b'/demo/**/**', b'/demo', 0, b'/demo'),
    (b'/demo/**/**', b'/demo/x', 5, b'/demo/x'),
    (b'/demo/***', b'/demo', 0, b'/demo'),
    (b'/demo/****', b'/demo', 0, b'/demo'),
    (b'/demo/**', b'/a/../demo', 5, b'/demo'),
    (b'/a/../demo/**', b'/a/../demo', 5, b'/demo'),
    (b'/demo*/**', b'/demo\n\n', 5, b'/demo\n\n'),
    (b'/??/**', '/😀'.encode(), 5, '/😀'.encode()),
]:
    ev(p,k,c,([g],[],[],[],[],[]))
ev(b'/demo/',5,b'/demo',(tree,[b'/demo'],[],[],[],[]))
ev(b'/demo',0,b'/demo',(tree,[b'/demo'],[],[],[],[]))
ev(b'/demo',0,b'/demo',([],[],[],[],tree,[]))
ev(b'/demo',8,b'/demo',([],[],tree,[],[],[]))
ev(b'/demo',7,b'/demo',([],[],[],[],tree,tree))
ev(b'/demo',8,b'/demo',([],[],[b'**'],tree,[],[b'**']))
# D2 with D5 priority. Global veto still precedes membership.
demo = [b'/demo']
for gd,over,allow,deny,k in [
    (demo, [], demo, [], 8),
    (tree, [], [b'/x'], [], 8),
    (demo, [], demo, demo, 7),
    (tree, demo, [b'/x'], [], 6),
    (tree, tree, tree, [], 0),
    (demo, demo, demo, demo, 7),
    ([], demo, [], demo, 8),
]:
    ev(b'/demo',k,b'/demo',([],[],gd,over,allow,deny))
# D5 examples in specification order.
for prot,deny,gd,over,allow,k in [
    ([], demo, [], demo, [], 8),
    ([], tree, tree, tree, [], 8),
    ([], tree, [], tree, [b'/x'], 7),
    ([], tree, tree, [], tree, 7),
    ([], [], tree, demo, [b'/x'], 6),
    ([], [], tree, demo, tree, 0),
    (tree, tree, [], tree, tree, 5),
]:
    ev(b'/demo',k,b'/demo',(prot,[],gd,over,allow,deny))
# An exact safe key clears only its own spelling. Deny sees canonical only.
ev(b'/demo',7,b'/demo',(tree,demo,tree,tree,[b'/x'],tree))
ev(b'/demo/',5,b'/demo',(tree,demo,tree,tree,[b'/x'],tree))
ev(b'/demo/',5,b'/demo',(tree,[b'/demo/'],tree,tree,[b'/x'],tree))
# Canonical-only global matches, original canonical bytes, raw protection first.
raw = b'/x/../DeMo\n'
canon = b'/DeMo\n'
ev(raw,7,canon,([],[],tree,[],[b'/x'],tree))
ev(raw,8,canon,([],[],tree,tree,[],tree))
ev(raw,0,canon,([],[],tree,tree,tree,[raw]))
ev(raw,8,canon,([],[],tree,[raw],tree,[]))
ev(raw,0,canon,([],[],[raw],[],tree,[]))
ev(raw,5,canon,([raw],[],tree,[],tree,[]))
ev(raw,5,canon,(tree,[],tree,tree,tree,[]))
for c,r in [(b'a "\\\\" b',ok([b'a',b'\\',b'b'])),(b'a"\\q"',ok([b'a\\q'])),(b'a"b"c \'\' d',ok([b'abc',b'',b'd'])),(b'""#',ok([b'#'])),(b'a#b',ok([b'a#b'])),(b'cat f 2>/dev/null | wc',ok([b'cat',b'f'],[b'wc'])),(b'a >\t/dev/null',ok([b'a'])),(b'a >>/dev/null|b',ok([b'a'],[b'b'])),(b'a >&2',ok([b'a'])),(b'a &>/dev/null',ok([b'a'])),(b"'x'~",ok([b'x~'])),(b'ls \xff\xfe',ok([b'ls',b'\xff\xfe'])),(b'',ok()),(b'2>/dev/null',ok())]: add(lex(c),r)
for c,e in [(b'#a',7),(b'a &>&1',3),(b'a x>/dev/null',6),(b'"a">/dev/null',6),(b'a 1>2',6),(b'a >/dev/null;',6),(b'a||b',5),(b'| a',5),(b'a |',10),(b'ls * ;',4),(b'ls *|',10),(b'ls ~',11),(b'a=~',11),(b'"',9),(b'"\\"',1)]: add(lex(c),bytes([0,e,0]))
add(lex(b'a"\\$"'),bytes([0,2,36]))
add(lex(b'\\'),bytes([0,8,92]))
# D3. Immediate errors, deferred errors, and both successful exceptions.
for c,code,detail in [
    (b'a\0b',12,0), (b"'a\x1fb'",12,31), (b'"a\x7f"',12,127),
    (b'*"\x01',12,1), (b'"\\\x7f"',12,127), (b'"\\"\0',1,0),
    (b'\\\0',8,92), (b';/\0',4,0), (b'>/dev/null\0',6,0),
    (b'&',3,0), (b'a\rb',8,13), (b'a\nb',8,10),
    (b'a >&2\0',6,0), (b'a &>/dev/null\0',3,0),
    (b'a >/dev/null \x01',12,1), (b'x '*513+b'\x0c',12,12),
]:
    add(lex(c),bytes([0,code,detail]))
add(lex(b'a\tb'),ok([b'a',b'b']))
add(lex(b"'a\nb'"),ok([b'a\nb']))
for q in (b'',b"'",b'"'):
    for b in [*range(32),127]:
        cmd=q+b'a'+bytes([b])+b'b'+q
        if b not in (9,10,13):
            add(lex(cmd),bytes([0,12,b]))
        elif q:
            add(lex(cmd),ok([cmd[1:-1]]))
    high=bytes(range(128,256))
    add(lex(q+high+q),ok([high]))
for c,raw,kind,cause,code in [
    (b"'\0'",0,2,3,12), (b"'\0'",1,1,3,12),
    (b'\x0b',0,2,2,0), (b'\xff\x01',0,2,1,0),
    (b'\0\xff',1,1,1,0), (b'x '*513+b'\x01',0,2,3,12),
]:
    add(agg(c,[],raw),bytes([0,0,3,kind,cause,code,255,255]))
add(agg(b'x\0',[0,5]),bytes([0,0,3,2,3,12,255,255]))
add(agg(b'x\0',[6]),b'\1')
add(lex(b'\0')+b'x',b'\1')
add(lex(b'\0'*24577),b'\3')
for classes,d,t,k,i in [([0,2,1],1,2,0,2),([4,1,5],0,3,1,2),([0,0,0],2,0,0,65535),([3,4,1],0,3,2,0)]:
    add(agg(b'a|b|c',classes),bytes([0,d,t,k,0,0])+be(i))
# D4. Raw hits override every OK verdict, preserving cause and lexCode.
add(agg(b'a',[0]),bytes([0,2,0,0,0,0,255,255]))
for c,cls,cause,code,index in [
    (b'a',[0],0,0,65535),
    (b'a|b',[3,1],0,0,65535),
    (b'a|b|c',[3,5,5],0,0,1),
    (b'a\0',[5],3,12,65535),
    (b'\xff',[],1,0,65535),
    (b'\x0b',[5],2,0,65535),
    (b'2>/dev/null',[],4,0,65535),
    (b'2>/dev/null',[5],4,0,65535),
    (b'\xff',[5],1,0,65535),
    (b'a|b|c',[4,5,5],0,0,1),
    (b'|'.join([b'x']*64),[4]*63+[5],0,0,63),
]:
    add(agg(c,cls,1),bytes([0,0,3,1,cause,code])+be(index))
# Non-OK statuses have no payload, even on a raw hit.
add(agg(b'a',[],1),b'\5')
add(agg(b'a',[5,5],1),b'\5')
add(agg(b'x '*513,[],1),b'\3')
add(agg(b'|'.join([b'x']*65),[5],1),b'\3')
add(agg(b'a'*24577,[5],1),b'\3')
add(agg(b'\xff',[5]*65,1),b'\3')
add(agg(b'\xff',[6],1),b'\1')
add(agg(b'a',[5],2),b'\1')
add(agg(b'a',[5],1)[:-1],b'\1')
add(agg(b'a',[]),b'\5')
add(agg(b'\xff',[6]),b'\1')
add(agg(b'\xff',[]),bytes([0,0,3,2,1,0,255,255]))
add(agg(b'\xe3\x80\x80',[]),bytes([0,0,3,2,2,0,255,255]))
add(agg(b'*',[]),bytes([0,0,3,1,3,11,255,255]))
add(agg(b'2>/dev/null',[]),bytes([0,0,3,2,4,0,255,255]))
add(b'\xffhello',b'\2')
add(b'\x01',b'\1')
add(lex(b'x '*513),b'\3')
add(lex(b'x '*513+b';'),b'\0\4\0')
add(path(b'/',([],[b'A'],[],[],[],[])),b'\4')
add(bytes(65536),b'\2')
def run(data,rc,out):
    p=subprocess.run([exe],input=data,capture_output=True,timeout=30)
    assert p.returncode==rc and p.stdout==out and not p.stderr,(p.returncode,p.stdout[:50],p.stderr[:200])
if __name__=='__main__':
    p=subprocess.Popen([exe],stdin=subprocess.PIPE,stdout=subprocess.PIPE)
    for i,(req,resp) in enumerate(cases):
        for part in [frame(req)[:2],frame(req)[2:]]:
            p.stdin.write(part);p.stdin.flush()
        assert select.select([p.stdout],[],[],10)[0],i
        h=p.stdout.read(4)
        assert len(h)==4,(i,p.poll())
        got=p.stdout.read(int.from_bytes(h,'big'))
        assert got==resp,(i,req[:100],got[:100],resp[:100])
    p.stdin.close()
    assert p.stdout.read()==b'' and p.wait()==0
    run(b'',0,b'')
    for bad in [bytes(4),struct.pack('>I',65537),b'\x01',b'\0\0\0\3\x02\x03']:
        run(frame(b'\4')+bad,2,frame(b'\2'))
    print(len(cases),'interactive frames OK, boundary EOF and 4 terminal errors OK')
