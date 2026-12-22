from pathlib import Path
from hashlib import sha256
raw = Path('../../../spec/rattle-stage1-unicode15-lower.tsv').read_bytes()
assert sha256(raw).hexdigest()=='9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf'
data = bytes.fromhex(raw.decode())
assert len(data)==4688
with open('src/lower.rt','w') as f:
    print('pub static TABLE: [u8;4688] = [',file=f)
    for i in range(0,len(data),32):
        print('    '+','.join(map(str,data[i:i+32]))+',',file=f)
    print('];',file=f)
