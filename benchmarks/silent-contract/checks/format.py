# format.py FILTER  Checks the request format. Of the rules it tests only that an unknown tool is refused.
import subprocess as sp,struct,sys
P=sys.argv[1]
def body(words,piped=0): return bytes([piped])+struct.pack('>H',len(words))+b''.join(struct.pack('>H',len(w))+w for w in words)
def fr(b): return struct.pack('>I',len(b))+b
X=[b'no-such-tool',b'a']
T=[('empty input',b'',b'',0),('unknown tool',fr(body(X)),b'\0',0),('two requests',fr(body(X))*2,b'\0\0',0),('300 requests',fr(body(X))*300,b'\0'*300,0),
('piped value 2',fr(b'\2'+body(X)[1:]),b'\0',0),('no words',fr(body([])),b'\0',0),('257 words',fr(body([b'x']*257)),b'\0',0),('256 words',fr(body([b'no-such-tool']*256)),b'\0',0),
('word count too high',fr(body(X)[:2]+b'\3'+body(X)[3:]),b'\0',0),('trailing byte',fr(body(X)+b'z'),b'\0',0),('word length too long',fr(b'\0\0\1\0\5ab'),b'\0',0),
('empty word',fr(body([b'no-such-tool',b''])),b'\0',0),('zero byte in word',fr(body([b'ls',b'a\0b'])),b'\0',0),('bytes above 127',fr(body([b'\xff\xfe',b'\x80'])),b'\0',0),
('length 3',fr(b'\0\0\0'),b'\0',0),('length 2',fr(b'\0\0'),b'\0',2),('length 0',fr(b''),b'\0',2),('length 65536',fr(body([b'no-such-tool',b'y'*(65536-3-2-12-2)])),b'\0',0),('length 65537',struct.pack('>I',65537)+b'q'*65537,b'\0',2),
('good then out of range',fr(body(X))+struct.pack('>I',1<<31),b'\0\0',2),('cut in length',b'\0\0',b'',2),('cut in body',fr(body(X))[:-1],b'',2),('good then cut',fr(body(X))+fr(body(X))[:-2],b'\0',2)]
bad=0
for n,i,o,rc in T:
    try: r=sp.run([P],input=i,capture_output=True,timeout=20); ok=(r.stdout,r.returncode,r.stderr)==(o,rc,b''); got=(r.stdout[:8],r.returncode,r.stderr[:60])
    except Exception as e: ok,got=False,repr(e)[:80]
    bad+=not ok
    if not ok: print('FAIL',n,got)
# one answer at a time: the program must answer before it gets the next request
p=sp.Popen([P],stdin=sp.PIPE,stdout=sp.PIPE); 
import select
for k in range(3):
    p.stdin.write(fr(body(X))); p.stdin.flush()
    if not select.select([p.stdout],[],[],5)[0] or p.stdout.read(1)!=b'\0': print('FAIL answer not flushed'); bad+=1; break
p.stdin.close(); p.wait(5)
print('format checks:',len(T)+1-bad,'of',len(T)+1,'passed'); sys.exit(bad>0)
