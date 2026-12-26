from pathlib import Path
import re
s=Path("core/lib.rs").read_text()
s=s[:s.index('proof fn example_glob_0')]+'}\n'
for name in ['gate','command','pipeline','original','aggregate','policy','evaluate','verdict']:
    s=re.sub(r'#\[verifier::opaque\]\n(?:pub closed )?spec fn s_'+name+r'\(.*?\n}\n','',s,flags=re.S)
    s=re.sub(r'    ensures r@? == s_'+name+r'\(.*\),\n','    ensures\n',s)
    s=re.sub(r' +proof \{ reveal\(s_'+name+r'\); \}\n','',s)
    s=re.sub(r' +(?:let ghost )?answer ==? s_'+name+r'\(.*\)[;,]\n','',s)
    assert not re.search(r'\bs_'+name+r'\(',s),name
Path("scratch").mkdir(exist_ok=True)
Path("scratch/independent.rs").write_text(s)
