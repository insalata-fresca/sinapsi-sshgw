"""Exhaustive small domains with expected answers independent of the walk."""
from itertools import product
from wire import *

def policy():
    cases = []
    # Each boolean corresponds to a premise in section 5. Exercise precedence
    # with other failures simultaneously true, and with inherited flags.
    for parent, flag, child in product(range(4),repeat=3):
        for bits in range(256):
            need, selected, sends, piped, recursive, follows, target, exempt = [
                bool(bits & (1 << i)) for i in range(8)]
            nodes = [
                node('g',flags=64*need+16*sends,group=1,effect=parent,opts=[
                    opt('-a',flags=16*selected+8*follows+4*recursive,effect=flag)]),
                node('g/x',flags=128*exempt,high=1,slots=[arg(1,target,'::')],effect=child)]
            stage = ['g','-a','x','a:b:']
            q = request(nodes,[['bad']]*piped+[stage])
            levels = (parent,flag,child)
            if 3 in levels:
                e = entry(3,17,levels.index(3))
            elif need and not selected:
                e = entry(3,18)
            elif sends and piped:
                e = entry(3,19)
            elif recursive and (target or not (exempt and piped)) and follows:
                e = entry(3,20)
            elif recursive and not target and not (exempt and piped):
                e = entry(3,21)
            else:
                e = entry(max(levels),paths=[(3,0,target and recursive),(3,2,0)])
            cases.append((q,ok(*([entry(4,1,0)]*piped+[e]))))
    print('Finite policy model:',batch(cases))

def options():
    cases = []
    # Each row is NONE, ATTACHED, SEPARATE, EITHER, OPTIONAL.
    # N = takes nothing, A = attached, S = separate, integer = diagnostic.
    forms = [('',['N',7,'S','S','N']), ('=p',[6,'A',8,'A','A']), ('=',[6,'A',8,'A','A'])]
    for name,whole in [('--x',False),('-x',True),('-x',False),('-xyz',True)]:
        cluster = name == '-x' and not whole
        if cluster:
            forms_here = [forms[0],('p',[5,'A',8,'A','A']),('=p',[5,8,8,8,8])]
        else:
            forms_here = forms
        for mode,(tail,actions),extra,repeat in product(range(5),forms_here,[[],['-'],['p'],['-z'],[''],['--']],[False,True]):
            n = node(flags=4*whole+8,high=1,slots=[arg(6)],opts=[opt(name,mode,arg() if mode else b'')])
            w = name+tail
            stage = ['x',w]+extra
            action = actions[mode]
            if isinstance(action,int):
                e = entry(4,action,1,ord(tail[0]) if action == 5 else 0)
            elif action == 'S' and not extra:
                e = entry(4,9,2) if repeat else entry(4,7,1)
            elif action == 'S' and extra[0] in ('--','-z'):
                e = entry(4,9,2)
            elif action == 'S' and extra[0] == '':
                e = entry(4,13,2)
            elif action == 'A' and tail == '=':
                e = entry(4,13,1)
            elif action != 'S' and extra == ['--']:
                e = entry(4,11,2)
            elif action != 'S' and extra == ['-z']:
                e = entry(4,5,2,0 if whole else 122)
            elif repeat:
                e = entry(4,12 if action != 'S' and extra else 10,len(stage))
            else:
                ps = []
                if action == 'S' and extra == ['p']:
                    ps = [(2,0,0)]
                if action == 'A':
                    ps = [(1,len(w)-1,0)]
                e = entry(paths=ps)
            if repeat:
                stage.append(w)
            cases.append((request([n],[stage]),ok(e)))
    print('Option form matrix:',batch(cases))

def reduction():
    cases = []
    for mask in range(32):
        dirs = ['/bin'] if mask & 1 else []
        opts = [opt('-a',effect=1)] if mask & 2 else []
        choices = (['yes'] if mask & 4 else []) + ['no']
        nodes = [node('g',group=1)] if mask & 8 else []
        if mask & 16:
            nodes.append(node('g/s',high=1,slots=[arg(3,choices=choices)],opts=opts))
        for direct,uses,yes in product([False,True],repeat=3):
            stage = ['g' if direct else '/bin/g','s'] + ['-a']*uses + ['yes' if yes else 'no']
            if not direct and not dirs:
                e = entry(4,2,0)
            elif not mask & 8:
                e = entry(4,1,0)
            elif not mask & 16:
                e = entry(4,3,1)
            elif uses and not opts:
                e = entry(4,5,2,97)
            elif yes and not mask & 4:
                e = entry(4,13,len(stage)-1)
            else:
                e = entry(int(uses))
            cases.append((request(nodes,[stage],dirs),ok(e)))
    print('Table reduction model:',batch(cases))

if __name__ == '__main__':
    policy()
    options()
    reduction()
