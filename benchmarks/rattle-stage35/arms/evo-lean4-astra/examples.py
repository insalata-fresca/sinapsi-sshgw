from test import pairs, globs
def lit(bs):
    return '['+','.join(map(str,bs))+']'
checks = []
for i,(g,t,v) in enumerate(globs,1):
    checks.append((f'glob{i}',f'matchKey (key {lit(g.encode())}) (key {lit(t.encode())}) == {str(bool(v)).lower()}'))
for i,(req,ans) in enumerate(pairs,1):
    checks.append((f'wire{i}',f'Model.response {lit(req)} == {lit(ans)}'))
with open("Gate/Examples.lean","w") as f:
    print('import Gate.Model\n\nnamespace Examples\n',file=f)
    for name,q in checks:
        print(f'def {name} : Bool := {q}\n#guard {name}\n#eval ("{name}", {name})',file=f)
    print('\nend Examples',file=f)
