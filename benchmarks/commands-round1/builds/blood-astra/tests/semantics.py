from wire import *

def semantics():
    cases = []
    def check(n,stage,e,other=()):
        cases.append((request([*other,n],[['x',*stage]]),ok(e)))
    for a,yes,no in [
        (arg(1),['a',b'\x00\xff','-e'],['','-']),
        (arg(2),['1','+0','-9','+'+'0'*18,'9'*18],['','+','-','--1','+ 1','01.','2\n','0'*19,b'\xff']),
        (arg(3,choices=[b'\xff','aa','aa']),['aa',b'\xff'],['a','','AA','aaa']),
        (arg(4),[':',':a._-','a'*253,'1','A'],['','_','-','.', 'a'*254,'a@','[::1]',b'x\0']),
        (arg(5,choices=['abc','def','abc://x','UP']),
         ['AbC://x','def://://','abc://a://b','abc://!~'],
         ['UP://x','abc://','abc:/','a://x','abc:// x','abc://[','abc://]','abc://{','abc://}','abc://\\',b'abc://\xff']),
        (arg(6),['',b'\xff\0','--'],[])]:
        for v in yes+no:
            expected = entry(paths=[(2,0,0)] if a[0]==1 else []) if v in yes else entry(4,13,2)
            check(node(flags=1,high=1,slots=[a]),['--',v],expected)
    n = node(flags=3,high=3,slots=[arg(2),arg(1,1,'@'),arg(6,seps='=')],opts=[
        opt('-e',3,arg(1,1),33),opt('-r',flags=4),opt('--ban',effect=3)])
    check(n,['a@b','-refoo','x=y'],entry(paths=[(1,0,1),(1,2,0),(2,3,1),(3,2,0)]))
    check(n,['a','b','-e','p','-eq','c'],entry(4,15,6))
    check(n,['x','--ban'],entry(4,13,1))
    check(n,['x','a','b','c'],entry(4,15,4))
    check(n,['x','--ban','-?'],entry(4,5,3,63))
    check(n,['-efoo','@'*64+'x','--ban'],entry(4,16))
    check(n,['-r'+ 'e' + 'Z'*4093],entry(paths=[(1,3,1)]))
    check(node(opts=[opt('-a',flags=1)]),[b'-'+b'a'*4094+b'\xff'],entry(4,5,1,255))
    check(node(opts=[opt('-a',flags=1)]),['-'+'a'*4095],entry())
    check(node(opts=[opt('-x',4,arg(6,seps=b'\xff'))]),[b'-x\xffz'],entry(paths=[(1,3,0)]))
    check(node(high=2,slots=[arg(6,seps='@'),arg(2)]),['@'*70,'x'],entry(4,13,2))
    check(node(high=1,slots=[arg(6,seps='@')]),['x'*4094+'@x'],entry(paths=[(1,4095,0)]))
    check(node(high=512,slots=[arg()]),['a']*511,entry(4,16))
    parents = [node('x',group=1,flags=255,opts=[opt('-a',flags=16)]),
               node('x/b',group=1,opts=[opt('-a',effect=2)]),node('x/b/c',group=1)]
    check(node('x/b/c/d',high=1,slots=[arg(1,1)]),['-a','b','-a','c','d','a'],entry(2,paths=[(6,0,1)]),parents)
    check(node('x/b/c/d',high=1,slots=[arg(1,1)]),['-a','b','c','d','-'],entry(4,13,5),parents)
    check(node('x/b/c/d',group=1),['b','c','d','e'],entry(4,3,4),parents)
    check(node('x/b/c/d'),['-a','b','c','d','--'],entry(4,11,5),parents)
    print('Semantic edge cases:',batch(cases))

if __name__ == '__main__':
    semantics()
