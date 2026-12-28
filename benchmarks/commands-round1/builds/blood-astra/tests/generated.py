"""Build legal readings from their parts and track paths as they are spelled."""
from random import Random
from wire import *

def generated():
    rng = Random(775719)
    cases = []
    for trial in range(1000):
        depth = rng.randint(1,4)
        levels = [rng.randrange(3) for _ in range(depth)]
        nodes = []
        path = []
        stage = []
        paths = []
        recurse = rng.randrange(2)
        for i in range(depth):
            name = 'n' + str(i)
            path.append(name)
            stage.append(('/ok/' if i==0 else '') + name)
            leaf = i+1 == depth
            a = arg(1,1,b'::\0')
            opts = [opt('-a',flags=1), opt('-p',3,a,1),opt('--dir',3,a,1)]
            nodes.append(node(path,2+32*(i==0 and recurse),0,512 if leaf else 0,[a] if leaf else [],
                              opts,levels[i],not leaf))
            for _ in range(rng.randint(1,5)):
                v = rng.choice([b'x',b'a:b',b'\0\xff\0',b'::p:x',b':',b'\xff',b'a:b::'])
                form = rng.choice([b'-p',b'-aaap',b'--dir=',b'--dir',b'-ap'] + ([b''] if leaf else []))
                if form in (b'--dir',b'-ap'):
                    stage.append(form)
                    form = b''
                k = len(stage)
                paths.append((k,len(form),recurse))
                for j,c in enumerate(v[:-1]):
                    if c in (0,58):
                        paths.append((k,len(form)+j+1,0))
                stage.append(form+v)
        rng.shuffle(nodes)
        expected = entry(max(levels),paths=paths)
        cases.append((request(nodes,[stage],['/ok']),ok(expected)))
        # Change only neighboring stages and add unreachable definitions.
        cases.append((request(nodes+[node('z',effect=3)], [['z'],stage,['?']],['/ok','/']),
                      ok(entry(3,17,0),expected,entry(4,1,0))))
    n = node(high=1,slots=[arg(6,seps=':')])
    e = entry(paths=[(1,i,0) for i in range(1,65)])
    cases.append((request([n],[['x',':'*64+'z']]*16),ok(*([e]*16))))
    cases.append((request([n],[['x','']]),ok(entry())))
    # Exactly 262144 bytes, with four fully encoded oversized strings.
    q = request(dirs=[bytes(65535)]*3+[bytes(65524)])
    assert len(q) == 262144
    cases.append((q,b'\3'))
    cases.append((q[:-5]+b'X'+q[-4:],b'\3'))
    cases.append((q[:-1],b'\1'))
    print('Generated readings and frame maxima:',batch(cases))

if __name__ == '__main__':
    generated()
