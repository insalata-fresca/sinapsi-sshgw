from pathlib import Path
import re
from collections import defaultdict
d=defaultdict(lambda:[0,0,0])
def record(k,l):
    net=int(bool(l.strip()) and not l.strip().startswith('//'))
    a=d[k]
    a[0]+=1
    a[1]+=net
    a[2]+=net*((len(l)+99)//100)
E,S,P,T,X,G='Executable','Specification','Proof or harness','TCB shim','Tests','Generated'
state=E
contract=inv=False
for i,l in enumerate(Path('core/lib.rs').read_text().splitlines(),1):
    t=l.strip()
    if re.match('^(pub closed )?spec fn |^type ',l):state=S
    if re.match('^(pub )?fn ',l):state=E
    if l.startswith('proof fn '):state=P
    k=state
    if t.startswith('#[verifier::opaque]'):k=S
    if t.startswith('#[verifier::loop_isolation'):k=P
    if t.startswith(('requires ','ensures')):contract=True
    if t.startswith('invariant'):inv=True
    if t=='{':contract=inv=False
    if contract or ' ensures ' in l:k=S
    if inv or t.startswith(('assert','let ghost','proof {','decreases')):k=P
    if 73<=i<=76:k=P
    if 1086<=i<=2356 and re.match(r'^(?:    (?:} else )?if x (?:==|>=)|        (?:\d+$|\(x [+-]))',l):k=G
    if i==4395:k=E
    record(k,l)
for k,f in [(T,'shim/main.rs'),(X,'tests.rs'),(X,'stress.inc'),(X,'extra.inc'),(X,'examples.rs.inc'),(X,'d1.inc'),(X,'d2.inc'),(X,'d3.inc'),(X,'d4.inc'),(X,'d5.inc')]:
    for l in Path(f).read_text().splitlines():record(k,l)
print('bucket','raw','net','wrapped',sep='\t')
for k in [E,S,P,T,'Total',X,G]:
    if k=='Total':d[k]=[sum(d[j][i] for j in (E,S,P,T)) for i in range(3)]
    print(k,*d[k],sep='\t')
