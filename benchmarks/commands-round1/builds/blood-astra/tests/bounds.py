from wire import *
from examples import demo

def boundaries():
    cases = []
    def expect(status, nodes=(), stages=(), dirs=()):
        q = request(nodes,stages,dirs)
        assert len(q) <= 262144
        cases.append((q,bytes([status]) if status else ok(*[entry(4,1,0)]*len(stages))))
    def bad(*a, **kw):
        expect(4,*a,**kw)
    for path in [b'', b'-', b'--x', b'a=b', b'a/b', b'\x7f', b' ', b'\xff']:
        bad([node([path])])
    for directory in ['', '.', 'x', '//','/./x','/x/..','/a/','/x//y','/a b',b'/\x7f']:
        bad(dirs=[directory])
    expect(0,dirs=['/','/','/...','/x./..x','/!~'])
    for name in ['', '-', '--','---','---alpha','-ab','-.','-_','-+','-!', '--=',b'-\xff']:
        bad([node(opts=[opt(name)])])
    for name in ['-.a','-_x','-'+'a'*63,'-0:','---abc']:
        bad([node(flags=4,opts=[opt(name)])])
    expect(0,[node(flags=4,opts=list(map(opt,['--.', '--_', '-0','-'+'a'*62,'--'+'a'*62,'-A._-'])))])
    for n in [node(low=1),node(high=513,slots=[arg()]),node(high=1),node(slots=[arg()]),
              node(opts=[opt('-a'),opt('-a',effect=1)]),node(high=1,slots=[arg()],opts=[opt('-z',flags=32)]),
              node(group=1,low=1),node(group=1,high=1,slots=[arg()]),node(group=1,opts=[opt('--foo',flags=32)])]:
        bad([n])
    for a in [arg(6,1),arg(3,choices=['']),arg(5,choices=['a','']),arg(1,choices=['x'])]:
        bad([node('missing/leaf',high=1,slots=[a])])
        bad([node(opts=[opt('-a',4,a)])])
    expect(0,[node('absent/a/b/c',high=512,slots=[arg(3),arg(5,choices=['x','x'])]),node(group=1,flags=255)])
    good = node(opts=[opt('-a',1,arg())])
    for n in [node([]),node(group=2),node(effect=4),node(opts=[opt('-x',5,arg())]),
              node(opts=[opt('-x',effect=4)]),node(opts=[opt('-x',flags=64)]),node(opts=[opt('-x',flags=128)])] + [
              node(slots=[a]) for a in [arg(0),arg(7),arg(1,2),arg(1,128)]]:
        expect(1,[n],dirs=['bad']*9)
    for count in [0,1]:
        x = 3*count
        expect(x,dirs=['/']*(8+count))
        expect(x,dirs=['/'+'a'*(255+count)])
        expect(x,[node(str(i)) for i in range(512+count)])
        expect(x,[node(['a']*(4+count))])
        expect(x,[node('a'*(64+count))])
        expect(x,[node(opts=[opt('--'+'a'*(62+count))])])
        opts = [opt('--'+str(i)) for i in range(128+count)]
        expect(x,[node(opts=opts)])
        expect(x,[node(str(i),opts=opts[:128]) for i in range(32)]+[node(opts=opts[:count])])
        expect(x,[node(high=1,slots=[arg()]*(4+count))])
        for a in [arg(seps='x'*(4+count)),arg(3,choices=['x']*(64+count)),arg(5,choices=['x'*(64+count)])]:
            expect(x,[node(high=1,slots=[a])])
        expect(x,[node(str(i),high=1,slots=[arg(3,choices=['a']*64)]) for i in range(32)] +
               [node(high=1,slots=[arg(3,choices=['b']*count)])])
        expect(x,stages=[['']]*(16+count))
        expect(x,stages=[['']*256,['']*(256+count)])
        expect(x,stages=[['x'*(4096+count)]])
        expect(x,stages=[['a'*4096]*3,['a'*4096]*3+['a'*count]])
    expect(1,[good],[['a']]*17+[[]])
    expect(3,[good,good],[['a']]*17)
    expect(3,stages=[['']*65535])
    expect(3,dirs=['x'*65535])
    table,dirs = demo()
    q = request(table,[['demo','--mode=slow'],['walk','a']],dirs)
    cases.extend((q[:i],b'\1') for i in range(1,len(q)))
    cases += [(q+b'\0',b'\1'),(b'\x01\xff\xff',b'\1'), (b'\0',b'\2'),(b'\xff'+q,b'\2')]
    print('Bounds and structure:',batch(cases))

if __name__ == '__main__':
    boundaries()
