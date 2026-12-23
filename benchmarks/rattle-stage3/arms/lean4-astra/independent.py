"""Replay only the security development, without the response model."""
import tempfile,shutil,subprocess as sp
from pathlib import Path
with tempfile.TemporaryDirectory() as tmp:
    root=Path(tmp)
    (root/'Gate').mkdir()
    for name in ['lakefile.toml','lean-toolchain','lake-manifest.json']:
        shutil.copy(name,root/name)
    modules=[]
    for src in sorted(Path('Gate').glob('*.lean')):
        if src.stem in {'Model','Equivalence','Examples','Total'}: continue
        shutil.copy(src,root/src)
        modules.append('Gate.'+src.stem)
    (root/'Gate.lean').write_text(''.join('import '+m+'\n' for m in modules))
    (root/'CheckAxioms.lean').write_text('import Gate\n'+''.join(
        f'#print axioms Security.I{i}\n' for i in range(1,5)))
    for cmd in [['lake','build','Gate'],['lake','env','leanchecker','Gate',*modules],
                ['lake','env','lean','CheckAxioms.lean']]:
        print(*cmd,flush=True)
        sp.run(cmd,cwd=root,check=True,timeout=600)
    print('Independent replay succeeded.')
