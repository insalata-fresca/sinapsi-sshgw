import os
import random
import select
from wire import *
from examples import demo

def streams():
    table,dirs = demo()
    q = request(table,[['demo','-a','--from=p']],dirs)
    stream = frame(q)
    want = frame(ok(entry(paths=[(2,7,0)])))
    assert run(b'') == b''
    for length in [0,262145,2**31,2**32-1]:
        assert run(stream + pack('>I',length) + stream,2) == want
    for i in [1,2,3,4,5,9,len(stream)-1]:
        assert run(stream + stream[:i],2) == want
    for length in [1,255,256,65535,65536,65537,262143,262144]:
        assert run(frame(bytes(length))+stream) == frame(b'\2') + want
    assert run((stream+frame(b'\1'))*1000) == (want+frame(b'\1'))*1000
    # A reply must be immediately available with the input pipe still open.
    with subprocess.Popen(['out/commands'],stdin=subprocess.PIPE,stdout=subprocess.PIPE,bufsize=0) as p:
        try:
            for size in [1,2,3,17,len(stream)]:
                for start in range(0,len(stream),size):
                    p.stdin.write(stream[start:start+size])
                buf = b''
                while len(buf) < len(want):
                    assert select.select([p.stdout],[],[],4)[0], 'no flush'
                    more = os.read(p.stdout.fileno(),len(want)-len(buf))
                    assert more
                    buf += more
                assert buf == want
            p.stdin.close()
            assert p.wait(timeout=5) == 0 and not p.stdout.read()
        finally:
            if p.poll() is None:
                p.kill()
    print('Stream cuts, lengths, read-ahead and flush passed')

def fuzz():
    rng = random.Random(2471)
    table,dirs = demo()
    seeds = [request(table,[['demo','-ab','--unsafe'],['tool','send','h']],dirs),
             request([node('z',high=3,slots=[arg(6,seps='@')])],[['z','@a','b']]), request()]
    samples = []
    for i in range(12000):
        data = bytearray(rng.choice(seeds))
        for j in range(rng.randint(1,5)):
            at = rng.randrange(len(data))
            data[at] = rng.randrange(256)
        if i % 4 == 0:
            data = bytearray(b'\1'+rng.randbytes(rng.randrange(1024)))
        samples.append(frame(data))
    for size in [65535,131072,262144]:
        samples.extend([frame(b'\1'+rng.randbytes(size-1)),frame(b'\1'+bytes(size-1))])
    corpus = b''.join(samples)
    out = run(corpus)
    assert run(corpus) == out
    at = 0
    for sample in samples:
        n = int.from_bytes(out[at:at+4],'big')
        at += 4
        b = out[at:at+n]
        at += n
        assert 1 <= n <= 5235 and len(b) == n
        assert (sample[4] != 1) == (b == b'\2')
        if b[0]:
            assert b[0] <= 4 and n == 1
            continue
        k = int.from_bytes(b[1:3],'big')
        assert k <= 16
        j = 3
        for i in range(k):
            level,code,detail = b[j:j+3]
            count = int.from_bytes(b[j+5:j+7],'big')
            assert count <= 64
            assert (level <= 2 and code == 0) or (level == 3 and 17 <= code <= 21) or (level == 4 and 1 <= code <= 16)
            assert not (count and code) and (code == 5 or detail == 0)
            j += 7
            last = (-1,-1)
            for _ in range(count):
                pair = (int.from_bytes(b[j:j+2],'big'),int.from_bytes(b[j+2:j+4],'big'))
                assert last < pair and pair[0] < 512 and pair[1] < 4096 and b[j+4] <= 1
                last = pair
                j += 5
        assert j == n
    assert at == len(out)
    print('Deterministic fuzz cases:',len(samples))

if __name__ == '__main__':
    streams()
    fuzz()
