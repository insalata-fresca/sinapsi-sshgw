from pathlib import Path
from collections import defaultdict
import re
bins=['Executable','Specification','Proof or harness','TCB shim','Tests','Generated']
source=sorted([*Path('.').glob('*.lean'),*Path('Gate').glob('*.lean'),
               *Path('.').glob('*.py'),*Path('.').glob('*.sh'),Path('lakefile.toml'),Path('lean-toolchain'),Path('lake-manifest.json')])
totals=defaultdict(lambda:[0]*4)
def add(a,b):
    for j,x in enumerate(b): a[j]+=x
with open('LINEDETAIL.tsv','w') as detail:
    print('file','first','last','bucket',sep='\t',file=detail)
    for p in source:
        lean=p.suffix=='.lean'
        default={'Main':3,'Core':0,'Bits':0,'Language':1,'Model':1,'Wire':1,'Lexer':1,
                 'Table':5,'Examples':4,'test':4,'stress':4,'examples':4}.get(p.stem,2)
        start=1
        prev=None
        inStatement=False
        decl=False
        lines=p.read_text().splitlines()
        assert p.read_bytes().count(b'\n')==len(lines)
        for n,s in enumerate(lines,1):
            k=default
            if lean and default in (1,2):
                if s.startswith('theorem '): inStatement=True
                if s.startswith('def '): decl=bool(re.match(r'def (Closed|Framed|PathRequest|strengthen) ',s))
                if not s: decl=False
                if decl or inStatement: k=1
                if ':=' in s: inStatement=False
                if p.stem=='Lexer' and (9<=n<=25 or 28<=n<=38 or n==46): k=2
                if p.stem=='Language' and n>=155: k=0
            if prev!=k:
                if prev is not None: print(p,start,n-1,bins[prev],sep='\t',file=detail)
                start=n
                prev=k
            net=bool(s.strip()) and not s.strip().startswith('--' if lean else '#')
            wrap=max(1,(len(s)+99)//100)
            add(totals[k],[1,int(net),wrap,int(net)*wrap])
        print(p,start,len(lines),bins[prev],sep='\t',file=detail)
with open('LINES.tsv','w') as f:
    print('bucket','raw','net','wrapped','wrapped_net',sep='\t',file=f)
    total=[0]*4
    for k,b in enumerate(bins):
        print(b,*totals[k],sep='\t',file=f)
        if k<4: add(total,totals[k])
    print('Total',*total,sep='\t',file=f)
    print('Must-read (Specification + TCB shim)',*(a+b for a,b in zip(totals[1],totals[3])),sep='\t',file=f)
