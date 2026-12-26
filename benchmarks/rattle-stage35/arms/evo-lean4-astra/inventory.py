"""Source inventory. Never infer the expected declaration list from a build."""
from pathlib import Path
import re,sys
modules=Path('MODULES.txt').read_text().splitlines()
items=[]
for m in modules:
    file=Path(m.replace('.','/')+'.lean')
    namespace=''
    items.append((m,file,1,'module'))
    for n,line in enumerate(file.read_text().splitlines(),1):
        if line.startswith('namespace '): namespace=line.split()[1]+'.'
        if line.startswith('end '): namespace=''
        match=re.match(r'^(theorem|def|inductive|structure|abbrev)\s+(\w+)',line)
        if match:
            kind,name=match.groups()
            items.append((namespace+name,file,n,kind))
assert len(items)==len(set(row[0] for row in items))
if sys.argv[1]=='generate':
    with open('CheckAxioms.lean','w') as f:
        print('import Gate\nimport Main',file=f)
        for name,_,_,kind in items:
            if kind=='module': continue
            print(('#print axioms ' if kind=='theorem' else '#check ')+name,file=f)
else:
    log=Path('verify.log').read_text().splitlines()
    axioms=Path('AXIOMS.txt').read_text()
    assert not re.search(r'\b(error:|sorryAx|_native\.|warning:)',axioms)
    allowed={'propext','Classical.choice','Quot.sound'}
    for dep in re.findall(r'depends on axioms:\s*\[([^]]+)\]',axioms):
        assert {x.strip() for x in dep.split(',')} <= allowed,dep
    with open('INVENTORY.tsv','w') as f:
        print('name','source','line','kind','verify_log_line',sep='\t',file=f)
        for name,file,line,kind in items:
            if kind=='module':
                pat=r'^replayed '+re.escape(name)+'$'
            elif kind=='theorem':
                pat=r"^'"+re.escape(name)+r"' (?:depends on axioms:|does not depend on any axioms)"
            else: pat=r'^'+re.escape(name)+r'(?:[.{\s]|$)'
            rows=[i for i,l in enumerate(log,1) if re.match(pat,l)]
            assert rows,(name,pat)
            print(name,file,line,kind,rows[0],sep='\t',file=f)
            if kind=='theorem': assert re.search(pat,axioms,re.M)
    markers=[name.split('.')[1] for name,_,_,kind in items if name.startswith('Examples.') and kind=='def']
    assert len(markers)>=129
    for marker in markers:
        assert any(f'("{marker}", true)' in l for l in log),marker
    print('Matched',len(items),'source items including',len(modules),'modules and',
          sum(x[-1]=='theorem' for x in items),'explicit theorems. Example checks',len(markers))
