import re
from wire import *

spec = open('commands-spec.md').read()
def rows(name):
    block = spec.split('```' + name + '\n')[1].split('```')[0]
    return [line for line in block.splitlines() if line and not line.startswith('#')]

def demo(change=''):
    p, num, text = arg(), arg(2), arg(6)
    target = arg(1,1)
    d = [opt('-a'), opt('-b',flags=1), opt('-n',3,num), opt('-x',2,text),
         opt('--alpha'),opt('--alpha-two'),opt('--mode',3,arg(3,choices=['fast','slow'])),
         opt('--color',4,arg(3,choices=['never','auto'])),opt('--from',1,p),
         opt('--head',3,arg(6,seps='@=')),opt('--push',flags=2),opt('--save',2,p,effect=1),
         opt('--wipe',effect=2),opt('--unsafe',effect=3)]
    if change.startswith('remove demo '):
        d = [o for o in d if not o.startswith(blob(change.split()[-1]))]
    table = [
        node('demo',11,0,3,[p],d),
        node('scan',138,1,512,[text,target],[opt('-r',flags=4),opt('-R',flags=12),opt('-e',3,text,33)]),
        node('walk',38,0,16,[target],[opt('-a'),opt('-b'),opt('-name',2,text,1),
                                     opt('-follow',flags=8),opt('-purge',effect=2)]),
        node('tool',opts=[opt('-C',2,p),opt('--quiet')],group=1),
        node('tool/show',64,0,1,[text],[opt('--brief',flags=16),opt('--long')]),
        node('tool/send',16,1,1,[arg(4)]),
        node('tool/set',0,1,2,[arg(3,choices=['on','off']),p],effect=1),
        node('tool/drop',effect=3),node('get',0,1,1,[arg(5,choices=['https'])])]
    if change in ('remove tool','remove tool/show'):
        table.pop(3 if change == 'remove tool' else 4)
    dirs = {'verbdirs=/':['/'],'remove verbdirs /demo/bin':[]}.get(change,['/demo/bin'])
    return table, dirs

def examples():
    codes = dict((name,int(code,16)) for code,name in re.findall(r'\| `0x(..)` \| `([A-Z_]+)`',spec.split('## 6. Codes')[1].split('## 7.')[0]))
    cases = []
    for row in rows('examples') + rows('variants'):
        *change,pos,stage,level,code,detail,word,paths = map(str.strip,row.split('|'))
        table,dirs = demo(*change)
        stage = re.sub(r'(.)\{(\d+)\}',lambda m:m[1]*int(m[2]),stage)
        stages = [['demo']]*int(pos) + [['' if w=='""' else w for w in stage.split()]]
        if ' to ' in paths:
            ps = [(1,i,0) for i in range(8,72)]
        else:
            ps = [(int(w),int(o),int(bool(r))) for w,o,r in re.findall(r'(\d+):(\d+)(r?)',paths)]
        e = entry(int(level),codes[code],65535 if word=='-' else int(word),
                  ord(detail[1]) if detail.startswith("'") else int(detail),ps)
        cases.append((request(table,stages,dirs),ok(*([entry()]*int(pos)+[e]))))
    n = node('demo')
    q = request([n],[['demo']])
    assert q == bytes.fromhex(''.join(rows('frame')))
    bodies = [q,request([n]),b'\2'+q[1:],q+b'x',request([n],[[]]),request([node('demo',effect=4)],[['demo']]),
              request([n],[['demo']]*17),request([n,n],[['demo']]),request([node('demo',opts=[opt('-ab')])],[['demo']])]
    bodies += [bodies[6]+b'x',request([n,n],[['demo']]*17)]
    for body,row in zip(bodies,rows('status'),strict=True):
        cases.append((body,bytes.fromhex(row.split('|')[1])))
    print('Spec examples:',batch(cases))

if __name__ == '__main__':
    examples()
