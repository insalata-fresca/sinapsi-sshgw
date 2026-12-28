# Lines that are neither blank nor only a comment. Program = what is in the binary, tests = all test code of the builder, without test data and shell scripts.
import re,glob,os
os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)),".."))
A={'go-astra':(['src/stage.go','src/table.go','src/wire.go'],['src/*_test.go']),
'go-opus':(['main.go','core/core.go','core/reading.go','core/classify.go','core/wire.go','core/table.go'],['main_test.go','core/*_test.go','mutate/*.go']),
'rust-astra':(['src/*.rs'],['tests/*.rs']),
'rust-opus':(['src/*.rs'],['tests/*.rs','tests/common/*.rs','mutants/*.rs']),
'blood-astra':(['core/package.blood','core/decode.blood','core/table.blood','core/walk.blood','core/answer.blood','shim/package.blood','shim/main.blood'],['core/*_tests.blood','shim/*_tests.blood','tests/*.py']),
'blood-opus':(['core/package.blood','core/wire.blood','core/table.blood','core/answer.blood','core/read.blood','shim/main.blood','shim/package.blood'],['core/*_tests.blood','shim/*_tests.blood','tests/*.py']),
'rattle-astra':(['pkg/src/*.rt'],['pkg/test.py']),
'rattle-opus':(['pkg/src/*.rt'],['pkg/tests/*.py']),
'go-gemini':(['wire.go','eval.go','wrapper.go','cmd/commands/main.go'],['*_test.go']),
'rust-gemini':(['src/*.rs'],['tests/*.rs','tests/common/*.rs']),
'blood-gemini':(['core/package.blood','shim/package.blood','core/src/wire.blood','core/src/core.blood','core/src/validate.blood','core/src/eval.blood','core/src/types.blood','shim/src/shim.blood'],['core/src/*_tests.blood','shim/src/*_tests.blood','tests/*.py']),
'rattle-gemini':(['pkg/src/*.rt','pkg/eval/src/*.rt','pkg/wire/src/*.rt'],['pkg/tests/*.py'])}
def n(a,pats):
    t=0; fs=[]
    for p in pats:
        g=sorted(glob.glob(f'builds/{a}/{p}'))
        if not g: print('  missing',a,p)
        for f in g:
            fs.append(f)
            for l in open(f,encoding='utf-8',errors='replace'):
                s=l.strip()
                if s and not re.match(r'(//|#(?!\[)|--|/\*|\*)',s): t+=1
    return t,len(fs)
for a,(p,t) in A.items(): print(a,'program',n(a,p),'tests',n(a,t))
