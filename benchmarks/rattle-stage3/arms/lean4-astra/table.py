from hashlib import sha256
from pathlib import Path
data = Path('rattle-stage1-unicode15-lower.tsv').read_bytes()
assert sha256(data).hexdigest() == '9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf'
pages = [[] for _ in range(256)]
for line in data.decode().splitlines():
    x,y = (int(c,16) for c in line.split())
    assert x != 304 and not 0xd800 <= x <= 0xdfff
    pages[x//256].append(f'({x}, {y})')
with open('Gate/Table.lean','w') as f:
    print("set_option maxRecDepth 4096",file=f)
    for i,p in enumerate(pages):
        if p:
            print(f'def page{i} : List (Nat × Nat) := ['+', '.join(p)+']',file=f)
    print('def pages : Array (List (Nat × Nat)) := #[',file=f)
    print(',\n'.join(f'  page{i}' if p else '  []' for i,p in enumerate(pages)),file=f)
    print(']',file=f)
