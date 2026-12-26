import subprocess as sp, struct, time, sys
from itertools import product
from pathlib import Path
from tempfile import TemporaryFile
gate = ['timeout','60',sys.argv[1] if len(sys.argv)>1 else '.lake/build/bin/gate']
def u(n): return struct.pack('>H',n)
def length(n): return struct.pack('>I',n)
def blob(b): return u(len(b))+b
def group(l): return u(len(l))+b''.join(map(blob,l))
def frame(b): return length(len(b))+b
def path(s,p=([ ],)*6): return b'\1'+blob(s)+b''.join(map(group,p))
def cmd(s): return b'\2'+blob(s)
def agg(s,c=b'',r=0): return b'\3'+blob(s)+bytes([r])+blob(c)
def line(ss): return bytes(3)+u(len(ss))+b''.join(map(group,ss))
def out(v,c=b''): return bytes([0,v])+blob(c)
def run(data,expected,rc=0):
    Path('scratch').mkdir(exist_ok=True)
    with TemporaryFile(dir='scratch') as src, TemporaryFile(dir='scratch') as dst:
        src.write(data)
        src.seek(0)
        p=sp.run(gate,stdin=src,stdout=dst,stderr=sp.PIPE,timeout=65)
        assert p.returncode==rc and not p.stderr,(p.returncode,p.stderr[:100])
        dst.seek(0)
        actual=dst.read()
        assert actual==expected,(len(actual),len(expected),actual[:80],expected[:80])
def check(pairs):
    run(b''.join(frame(k) for k,v in pairs),b''.join(frame(v) for k,v in pairs))
p=[[b'/demo/dev/**',b'**/.demo-keys/**'],[b'/demo/dev/null'],[b'**/secrets/**'],[b'**/app/**/*.conf'],[],[b'/demo/private/**']]
paths=[
(b'/demo/dev/null',0,None),(b'/DEMO/DEV/NULL',0,None),
(b'/demo/dev/null/',5,b'/demo/dev/null'),(b'/demo/dev/./null',5,b'/demo/dev/null'),
(b'/demo/dev/null\n',5,None),(b'/demo/x/../.demo-keys/../ok',5,b'/demo/ok'),
(b'/demo/secrets/token.txt',8,None),(b'/demo/secrets/app/a/b.conf',0,None),
(b'/a//b/./c/',0,b'/a/b/c'),(b'/a/..',0,b'/'),(b'/..',4,b''),(b'demo',1,b''),
(b'\xff',1,b''),(b'/x\xff',2,b''),(b'/a]',3,b''),
# D2 supersedes the allowlisted secrets verdict in section 5.3.
(b'/demo/secrets/token.txt',8,None),(b'/demo/private/x',7,None),(b'/other',6,None),(b'/demo/dev/tty',5,None)]
lexes=[
(b'a "\\\\" b',[[b'a',b'\\',b'b']]),(b'a"\\q"',[[b'a\\q']]),(b'a"\\$"',(2,36)),
(b'''a"b"c '' d''',[[b'abc',b'',b'd']]),(b'""#',[[b'#']]),(b'#a',7),(b'a#b',[[b'a#b']]),
(b'cat f 2>/dev/null | wc',[[b'cat',b'f'],[b'wc']]),(b'a >\t/dev/null',[[b'a']]),
(b'a >>/dev/null|b',[[b'a'],[b'b']]),(b'a >&2',[[b'a']]),(b'a &>/dev/null',[[b'a']]),
(b'a &>&1',3),(b'a x>/dev/null',6),(b'"a">/dev/null',6),(b'a 1>2',6),(b'a >/dev/null;',6),
(b'a||b',5),(b'| a',5),(b'a |',10),(b'ls * ;',4),(b'ls *|',10),(b'ls ~',11),(b'a=~',11),
(b"'x'~",[[b'x~']]),(b'ls \xff\xfe',[[b'ls',b'\xff\xfe']]),(b'a\0b',(12,0)),(b'',[]),(b'2>/dev/null',[])]
pairs=[(path(s,p if i<15 else p[:4]+[[b'/demo/**'],p[-1]]),out(v,s if c is None else c)) for i,(s,v,c) in enumerate(paths)]
pairs += [(cmd(s),line(e) if type(e)==list else bytes([0,e,0]) if type(e)==int else bytes([0,*e])) for s,e in lexes]
pairs += [(agg(b'a|b|c',b'\0\2\1'),bytes([0,1,2,0,0,0,0,2])),(agg(b'a|b|c',b'\4\1\5'),bytes([0,0,3,1,0,0,0,2]))]
globs=[('/demo/**','/demo/a\nb',0),('/demo/*','/demo/a\nb',1),('/demo/**','/demo/a\n',1),
('/demo/**','/demo/a\n\n',0),('/demo/*','/demo/',1),('**/x','/x',1),('/demo/?','/demo/😀',0),
('/demo/??','/demo/😀',1),('**/*.key','/demo/a.Key',1),('/i','/İ',0),('/DEMO/A','/demo/a',1),('','',1),('','\n',1)]
# D1 table in order. The safe row exempts only the canonical spelling.
def subtree(s,g=b'/demo/**',slot=0,safe=()):
    policy=[[],safe,[],[],[],[]]
    policy[slot]=[g]
    return path(s,policy)
pairs += [
    (subtree(b'/demo'),out(5,b'/demo')),
    (subtree(b'/demo/'),out(5,b'/demo')),
    (subtree(b'/demo\n',b'/D?mo/**'),out(5,b'/demo\n')),
    (subtree(b'/demo\n\n'),out(0,b'/demo\n\n')),
    (subtree(b'/demo/a\nb'),out(0,b'/demo/a\nb')),
    (subtree(b'/demo',b'/demo/**/**'),out(0,b'/demo')),
    (subtree(b'/demo',b'/demo/***'),out(0,b'/demo')),
    (subtree(b'/a/../demo'),out(5,b'/demo')),
    (subtree(b'/demo/',safe=[b'/demo']),out(5,b'/demo')),
    (subtree(b'/demo',slot=4),out(0,b'/demo')),
    (subtree(b'/demo',slot=2),out(8,b'/demo'))]
globs += [('/**','',0),('/**','\n',0),('/**','/',1),('*/**','',1),('*/**','\n',1),
          ('/demo/****','/demo',0),('/demo/**/**','/demo/',1),('/demo/**/**','/demo',0),
          ('/demo/*/**','/demo/\n\n',1),('/demo/**/x','/demo',0),('/demo/**','/demo/\n',1),
          ('/??/**','/😀',1),('/?/**','/😀',0),('/k/**','/K',1),('/a\n/**','/a\n\n',1)]
# D2 table in order, using the same path and canonical bytes throughout.
demo=[b'/demo']
tree=[b'/demo/**']
pairs += [(path(b'/demo',[[],[],gd,ov,al,dn]),out(v,b'/demo'))
          for gd,ov,al,dn,v in [
              (demo,[],demo,[],8),
              (tree,[],[b'/x'],[],8),
              (demo,[],demo,demo,7),  # D5: wire64 server denial wins
              (tree,demo,[b'/x'],[],6),
              (tree,tree,tree,[],0),
              (demo,demo,demo,demo,7),
              ([],demo,[],demo,8)]]  # D5: wire68 override is global only
# D3 also supersedes the earlier a-NUL-b success in wire46.
pairs += [
    (cmd(b'a\x00b'),bytes([0,12,0])),
    (cmd(b"'a\x1fb'"),bytes([0,12,31])),
    (cmd(b'"a\x7f"'),bytes([0,12,127])),
    (cmd(b'*"\x01'),bytes([0,12,1])),
    (cmd(b'"\x5c\x7f"'),bytes([0,12,127])),
    (cmd(b'"\x5c"\x00'),bytes([0,1,0])),
    (cmd(b'\x5c\x00'),bytes([0,8,92])),
    (cmd(b';/\x00'),bytes([0,4,0])),
    (cmd(b'>/dev/null\x00'),bytes([0,6,0])),
    (cmd(b'&'),bytes([0,3,0])),
    (cmd(b'a\tb'),line([[b'a',b'b']])),
    (cmd(b"'a\nb'"),line([[b'a\nb']])),
    (cmd(b'a\rb'),bytes([0,8,13])),
    (agg(b"'\x00'"),bytes([0,0,3,2,3,12,255,255])),
    (agg(b"'\x00'",r=1),bytes([0,0,3,1,3,12,255,255])),
    (agg(b'\x0b'),bytes([0,0,3,2,2,0,255,255])),
    (agg(b'\xff\x01'),bytes([0,0,3,2,1,0,255,255]))]
# D4, in table order. A raw-only denial has no decisive segment.
pairs += [
    (agg(b'a',b'\0'),bytes([0,2,0,0,0,0,255,255])),
    (agg(b'a',b'\0',1),bytes([0,0,3,1,0,0,255,255])),
    (agg(b'a|b',b'\3\1',1),bytes([0,0,3,1,0,0,255,255])),
    (agg(b'a|b|c',b'\3\5\5',1),bytes([0,0,3,1,0,0,0,1])),
    (agg(b'a\0',b'\5',1),bytes([0,0,3,1,3,12,255,255])),
    (agg(b'\xff',r=1),bytes([0,0,3,1,1,0,255,255])),
    (agg(b'\x0b',b'\5',1),bytes([0,0,3,1,2,0,255,255])),
    (agg(b'2>/dev/null',r=1),bytes([0,0,3,1,4,0,255,255])),
    (agg(b'a',r=1),b'\5')]
# D5 table is printed in protected, deny, globalDeny, override, allow order.
pairs += [(path(b'/demo',[pr,[],gd,ov,al,dn]),out(v,b'/demo'))
          for pr,dn,gd,ov,al,v in [
              ([],demo,[],demo,[],8),
              ([],tree,tree,tree,[],8),
              ([],tree,[],tree,[b'/x'],7),
              ([],tree,tree,[],tree,7),
              ([],[],tree,demo,[b'/x'],6),
              ([],[],tree,demo,tree,0),
              (tree,tree,[],tree,tree,5)]]
if __name__=='__main__':
    for a,b in pairs: check([(a,b)])
    check(pairs)
    for g,s,v in globs:
        if s.startswith('/') and not s.endswith('/'):
            check([(path(s.encode(),[[g.encode()]]+[[]]*5),out(5*v,s.encode()))])
    run(b'',b'')
    for suffix in [b'1',b'12',b'123',length(0),length(65537),length(2)+b'x',length(65536)]:
        run(frame(b'\xff')+suffix,frame(b'\2'),2)
    large=b'a'*24576
    check([(bytes(65536),b'\2'),(cmd(large),line([[large]])),(cmd(large+b'a'),b'\3'),
           (cmd(b'a '*513),b'\3'),(cmd(b'a '*513+b';'),b'\0\4\0'),(cmd(b'a|'*64+b'a'),b'\3'),
           (cmd(b'a')+b'!',b'\1'),(agg(b'a',b'\1\7'),b'\1'),(agg(b'a',b'\5\0'),b'\5'),
           (agg(b'\xff',b'\5'),bytes([0,0,3,2,1,0,255,255])),(agg(b' ',b'',2),b'\1'),
           (path(b'/',[[b'']*32758]+[[]]*5),b'\3'),(path(b'/',[[],[b'A']]+[[]]*4),b'\4'),
           (path(b'/'+b'a/'*2047),out(0,b'/'+b'a/'*2046+b'a'))])
    print('passed',len(pairs),'examples plus framing, limits, statuses and glob probes')
    for n in [1,10,100]:
        s=b'/'+b'a'*4095
        gs=[b'**'+b'?'*248+str(i).encode() for i in range(n)]
        t=time.monotonic()
        check([(path(s,[gs]+[[]]*5),out(0,s))])
        print('long unique patterns',n,round(time.monotonic()-t,3),flush=True)
