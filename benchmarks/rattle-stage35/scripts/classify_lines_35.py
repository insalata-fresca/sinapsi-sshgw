#!/usr/bin/env python3
"""Per-line classifier and churn calculator (precondition P9).

Extends count_lines_63.py, which must sit beside this file. The counting rules
are those of that engine; this file only exposes them line by line, adds the
"shared" flag and computes churn between two frozen trees.

Usage:
  classify_lines_35.py --check-d0 [--record FILE]
  classify_lines_35.py --lines  BUILD DIR [--out FILE]
  classify_lines_35.py --churn  BUILD DIR_PREV DIR_CURR [--out FILE]
  classify_lines_35.py --export-chain BUILD OUTDIR

Rules added for trees later than D0 (none of them changes a D0 count):
  A1 Only .rs .lean .py .sh .pl .awk .inc files are source. Symbolic links and
     scratch/, logs/, out/, submissions/ are never read.
  A2 A source file that no engine rule matches: scripts and Rust files under
     tests/ are Tests; a new Verus file is parsed as Verus; a new Lean file is
     a proof file if it holds a theorem, lemma or example, else a core file.
  A3 A new Lean file that the generic proof rule would catch, that holds no
     theorem, lemma or example and lies outside Spec/ and Proof(s)/, is a core
     file.
  A4 An exported claim added after D0 is a theorem (Lean), or a proof fn or
     theorem* fn (Verus), whose name did not exist at D0 and that the claim-name column of an L2, L3
     or L4 row of CLAIMS.md names. A D0 claim that no longer exists is
     reported, not fatal.
  A5 Shared = Specification lines of declarations that serve both core and
     model: the engine's shared list, plus, for Lean, compiled declarations of
     model files that the executable entry reaches.
"""
import argparse
import fnmatch
import glob
import hashlib
import importlib.util
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
HERE = os.path.dirname(os.path.abspath(__file__))
ENGINE_PATH = os.path.join(HERE, 'count_lines_63.py')
BASELINE_PATH = os.path.join(HERE, 'd0_baseline.json')
SCRATCH = os.path.join(os.path.dirname(HERE), 'scratch')

SOURCE_EXT = {'.rs', '.lean', '.py', '.sh', '.pl', '.awk', '.inc'}
NEVER = ['scratch/*', 'logs/*', 'out/*', 'submissions/*', '*__pycache__/*']
PROVER_ARMS = ('Rust + Verus', 'Lean 4')
HAS_THEOREM = re.compile(r'^(?:@\[[^\]]*\]\s*)*(?:(?:private|protected|nonrec)\s+)*'
                         r'(?:theorem|lemma|example)\b', re.M)
COLUMNS = ['Exec', 'Spec', 'Proof', 'Shim', 'Test', 'Generated', 'Shared']


def load_engine():
    spec = importlib.util.spec_from_file_location('count_lines_engine', ENGINE_PATH)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


engine = load_engine()
NAME = {engine.E: 'Exec', engine.S: 'Spec', engine.P: 'Proof', engine.T: 'Shim',
        engine.X: 'Test', engine.G: 'Generated'}


def sha(path):
    with open(path, 'rb') as f:
        return hashlib.sha256(f.read()).hexdigest()


def read(path):
    with open(path, 'rb') as f:
        return f.read().decode('utf-8', 'replace')


def is_lean(cfg):
    return cfg['arm'] == 'Lean 4'


def tree_files(root):
    out = []
    for rel in engine.walk(root):
        if not os.path.islink(os.path.join(root, rel)):
            out.append(rel)
    return out


def mode_of(cfg, rel):
    return next((mo for pat, mo in cfg['files'] if fnmatch.fnmatchcase(rel, pat)), None)


def source_files(cfg, root):
    """(source files the engine will read, files left out and why)."""
    used, out = [], {}
    for rel in engine.walk(root):
        path = os.path.join(root, rel)
        if os.path.islink(path):
            out[rel] = 'symbolic link'
        elif engine.first(NEVER, rel):
            out[rel] = 'excluded directory'
        elif engine.first(cfg['docs'], rel):
            out[rel] = 'document, log or output'
        elif engine.first(engine.MANIFEST, rel):
            out[rel] = 'manifest'
        elif os.path.splitext(rel)[1] not in SOURCE_EXT:
            out[rel] = 'not a source file'
        else:
            used.append(rel)
    return used, out


def declared_theorems(cfg, root, files):
    """Names that can carry a claim: theorems (Lean), proof functions and theorem* functions (Verus)."""
    names = set()
    for rel in files:
        ext = os.path.splitext(rel)[1]
        if ext == '.lean' and is_lean(cfg):
            s = engine.Source(os.path.join(root, rel), rel, 'lean:proof')
            s.cfg, s.found = dict(cfg, claims=[]), set()
            engine.parse_lean(s, s.cfg, engine.P)
            names |= {d.name for d in s.decls if d.kind == 'theorem'}
        elif ext == '.rs' and not is_lean(cfg):
            masked = engine.mask(read(os.path.join(root, rel)), 'c')
            names |= set(re.findall(r'\bproof\s+fn\s+([A-Za-z_]\w*)', masked))
            names |= set(re.findall(r'\bfn\s+(theorem\w*)', masked))
    return names


def claims_md_names(root):
    """Identifiers in the claim-name column of L2, L3 and L4 rows of CLAIMS.md."""
    path = os.path.join(root, 'CLAIMS.md')
    if os.path.islink(path) or not os.path.isfile(path):
        return set()
    names, column = set(), None
    for line in read(path).split('\n'):
        if not line.strip().startswith('|'):
            column = None
            continue
        cells = [c.strip() for c in line.strip().strip('|').split('|')]
        if column is None:
            column = next((i for i, c in enumerate(cells) if re.search(r'theorem|evidence', c, re.I)), None)
            continue
        if column < len(cells) and re.search(r'\b(?:L[234]|I[1-4])\b', cells[0]):
            names |= set(re.findall(r"[A-Za-z_][\w'?!.]*", cells[column]))
    return {n.rstrip('.') for n in names}


def configure(build, root, baseline):
    """The engine entry for this tree, and what had to be added for it."""
    base = engine.BUILDS[build]
    files, left_out = source_files(base, root)
    meta = {'fallback_rules': [], 'claims_added': [], 'claims_missing': [], 'left_out': left_out}
    d0 = (baseline or {}).get(build)
    d0_files = set(d0['files']) if d0 else None
    before, after = [], []
    for rel in files:
        mode = mode_of(base, rel)
        ext = os.path.splitext(rel)[1]
        new = d0_files is not None and rel not in d0_files
        theorem = ext == '.lean' and bool(HAS_THEOREM.search(engine.mask(read(os.path.join(root, rel)), 'lean')))
        if new and mode == 'lean:proof' and not theorem and not re.search(r'(^|/)(Spec|Proofs?)/', rel):
            before.append((glob.escape(rel), 'lean:exec'))
            meta['fallback_rules'].append([rel, 'lean:exec', 'A3'])
        elif mode is None:
            if rel.startswith('tests/') or ext not in ('.rs', '.lean'):
                mode = 'test'
            elif ext == '.rs':
                mode = 'proof' if is_lean(base) else 'verus'
            else:
                mode = 'lean:proof' if theorem else 'lean:exec'
            after.append((glob.escape(rel), mode))
            meta['fallback_rules'].append([rel, mode, 'A2'])
    cfg = dict(base)
    cfg['files'] = before + list(base['files']) + after
    cfg['docs'] = list(base['docs']) + [glob.escape(r) for r, why in left_out.items() if why != 'manifest']
    declared = declared_theorems(base, root, files)
    for key in ('claims', 'theorem_fns'):
        listed = base.get(key, [])
        cfg[key] = [c for c in listed if c in declared]
        meta['claims_missing'] += [c for c in listed if c not in declared]
    if d0:
        named = claims_md_names(root)
        old = set(d0['theorems'])
        for n in sorted(declared - old):
            if n in named or any(n.endswith('.' + m) for m in named):
                meta['claims_added'].append(n)
        key = 'claims' if is_lean(base) else 'theorem_fns'
        cfg[key] = cfg[key] + meta['claims_added']
    return cfg, meta, sorted(declared)


def lean_reach(out, cfg):
    """Compiled declarations reachable from the executable entry (same name lookup as the engine)."""
    defs = {d.name: d for s, _ in out for d in s.decls if d.kind == 'def'}
    by_last = {}
    for d in defs.values():
        by_last.setdefault(d.name.split('.')[-1], []).append(d)
    work = [defs[n] for n in list(cfg['entry']) + list(cfg.get('subjects', [])) if n in defs]
    seen, dotted = {d.name for d in work}, set()

    def scopes(d):
        res, parts = [], d.scope.split('.') if d.scope else []
        prefixes = ['.'.join(parts[:k]) for k in range(len(parts), -1, -1)]
        if '.' in d.name:
            res.append(d.name.rsplit('.', 1)[0])
        res += prefixes
        for o in d.opens:
            res += [(p + '.' + o if p else o) for p in prefixes]
        return res

    def reach(d):
        if d.name not in seen:
            seen.add(d.name)
            work.append(d)

    while work:
        while work:
            d = work.pop()
            for tok in engine.IDENT.findall(d.text):
                if tok.startswith('.'):
                    dotted.add(tok.split('.')[1])
                    continue
                parts = tok.split('.')
                for cut in range(len(parts), 0, -1):
                    head = '.'.join(parts[:cut])
                    hit = next((defs[q] for q in ((sc + '.' + head if sc else head)
                                                  for sc in scopes(d)) if q in defs), None)
                    if hit:
                        reach(hit)
                        break
                dotted.update(parts[1:])
        for last in sorted(dotted):
            for d in by_last.get(last, []):
                if '.' in d.name and d.name.rsplit('.', 1)[0] in seen and d.name.rsplit('.', 1)[0] in defs:
                    reach(d)
    return [defs[n] for n in seen]


def classify(build, tree, baseline):
    """Per-line classification of one tree. Returns a plain, deterministic dict."""
    root = os.path.realpath(tree)
    if not os.path.isdir(root):
        raise SystemExit('not a directory: %s' % tree)
    cfg, meta, declared = configure(build, root, baseline)
    name = os.path.basename(root)
    saved = engine.BUILDS.get(name)
    original = engine.BUILDS[build]
    engine.BUILDS[name] = dict(cfg, dir=os.path.dirname(root) + os.sep)
    try:
        cfg_run, out, _, shared = engine.classify(name)
    finally:
        if saved is None:
            del engine.BUILDS[name]
        else:
            engine.BUILDS[name] = saved
        engine.BUILDS[build] = original

    shared_decls = []
    wanted = set(shared)
    for s, _ in out:
        shared_decls += [d for d in s.decls if '%s:%s' % (s.rel, d.name) in wanted]
    if is_lean(cfg_run):
        shared_decls += [d for d in lean_reach(out, cfg_run)
                         if d.home == engine.S and d.path.mode not in ('generated', 'shim')]
    spans, names = {}, set()
    for d in shared_decls:
        s = d.path
        end = d.a + len(s.mask[d.a:d.b].rstrip())
        lo = s.text.count('\n', 0, d.a)
        hi = s.text.count('\n', 0, end)
        spans.setdefault(s.rel, set()).update(range(lo, hi + 1))
        names.add('%s:%s' % (s.rel, d.name))

    files = []
    for s, rows in sorted(out, key=lambda p: p[0].rel):
        lines = []
        for n, r in enumerate(rows):
            lines.append({'n': n + 1, 'bucket': NAME[r[0]], 'net': bool(r[2]), 'wrapped': r[3],
                          'shared': n in spans.get(s.rel, ()) and r[0] == engine.S})
        files.append({'file': s.rel, 'sha256': s.sha256, 'mode': s.mode, 'lines': lines})
    totals = {c: {'raw': 0, 'net': 0, 'wrapped': 0} for c in COLUMNS}
    for f in files:
        for ln in f['lines']:
            for c in [ln['bucket']] + (['Shared'] if ln['shared'] else []):
                totals[c]['raw'] += 1
                totals[c]['net'] += ln['net']
                totals[c]['wrapped'] += ln['wrapped']
    return {'engine_sha256': sha(ENGINE_PATH), 'build': build, 'totals': totals,
            'shared_declarations': sorted(names), 'claims_added': meta['claims_added'],
            'claims_missing': meta['claims_missing'], 'fallback_rules': meta['fallback_rules'],
            'left_out': meta['left_out'], 'files': files, '_theorems': declared}


def public(result):
    return {k: v for k, v in result.items() if not k.startswith('_')}


# --------------------------------------------------------------------------
# Churn
# --------------------------------------------------------------------------
def git(args, cwd):
    env = {'PATH': '/usr/bin:/bin', 'GIT_CONFIG_GLOBAL': '/dev/null', 'GIT_CONFIG_NOSYSTEM': '1',
           'HOME': cwd, 'LC_ALL': 'C.UTF-8'}
    p = subprocess.run(['git', '-c', 'core.quotePath=false', 'diff', '--no-index', '--no-color',
                        '--no-ext-diff', '--no-textconv'] + args, cwd=cwd, env=env,
                       capture_output=True)
    if p.returncode not in (0, 1):
        raise SystemExit('git diff failed: %s' % p.stderr.decode('utf-8', 'replace'))
    return p.stdout.decode('utf-8', 'replace')


def parse_patch(text):
    """[(old path or None, new path or None, removed line numbers, added line numbers)]."""
    res, cur = [], None
    hunk = re.compile(r'^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@')
    in_hunk = False
    for line in text.split('\n'):
        if line.startswith('diff --git '):
            cur, in_hunk = [None, None, [], []], False
            res.append(cur)
        elif cur is None:
            continue
        elif m := hunk.match(line):
            in_hunk = True
            a, na, b, nb = int(m[1]), int(m[2] or 1), int(m[3]), int(m[4] or 1)
            cur[2] += range(a, a + na)
            cur[3] += range(b, b + nb)
        elif not in_hunk and line.startswith('--- ') and not line.startswith('--- /dev/null'):
            cur[0] = line[4:].split('\t')[0].split('/', 2)[-1]
        elif not in_hunk and line.startswith('+++ ') and not line.startswith('+++ /dev/null'):
            cur[1] = line[4:].split('\t')[0].split('/', 2)[-1]
    return res


def ratio(num, den):
    return 'n/a' if den == 0 else round(num / den, 4)


def churn(build, dir_prev, dir_curr, baseline):
    prev, curr = classify(build, dir_prev, baseline), classify(build, dir_curr, baseline)
    os.makedirs(SCRATCH, exist_ok=True) if os.access(os.path.dirname(HERE), os.W_OK) else None
    tmp = tempfile.mkdtemp(prefix='churn-', dir=SCRATCH if os.path.isdir(SCRATCH) else None)
    try:
        for side, res, root in (('old', prev, dir_prev), ('new', curr, dir_curr)):
            os.makedirs(os.path.join(tmp, side))
            for f in res['files']:
                dst = os.path.join(tmp, side, f['file'])
                os.makedirs(os.path.dirname(dst), exist_ok=True)
                shutil.copyfile(os.path.join(os.path.realpath(root), f['file']), dst)
                os.chmod(dst, 0o644)
        numstat = git(['--numstat', 'old', 'new'], tmp)
        patch = parse_patch(git(['-U0', 'old', 'new'], tmp))
    finally:
        shutil.rmtree(tmp)
    lines = {side: {f['file']: f['lines'] for f in res['files']}
             for side, res in (('old', prev), ('new', curr))}
    zero = lambda: {'added': {'raw': 0, 'net': 0}, 'removed': {'raw': 0, 'net': 0}}
    total = {c: zero() for c in COLUMNS}
    changed, per_file = [], []
    for old, new, removed, added in patch:
        for side, path, numbers, kind in (('old', old, removed, 'removed'), ('new', new, added, 'added')):
            for n in numbers:
                ln = lines[side][path][n - 1]
                for c in [ln['bucket']] + (['Shared'] if ln['shared'] else []):
                    total[c][kind]['raw'] += 1
                    total[c][kind]['net'] += ln['net']
                changed.append({'file': path, 'line': n, 'change': kind, 'bucket': ln['bucket'],
                                'net': ln['net'], 'shared': ln['shared']})
        if removed or added:
            per_file.append({'old': old, 'new': new, 'added': len(added), 'removed': len(removed)})
    stat = [l.split('\t') for l in numstat.split('\n') if l]
    stat_add, stat_del = sum(int(x[0]) for x in stat), sum(int(x[1]) for x in stat)
    got_add = sum(f['added'] for f in per_file)
    got_del = sum(f['removed'] for f in per_file)
    if (stat_add, stat_del) != (got_add, got_del):
        raise SystemExit('numstat %s and patch %s disagree' % ((stat_add, stat_del), (got_add, got_del)))

    ratios = {}
    for z in ('net', 'raw'):
        v = {c: total[c]['added'][z] + total[c]['removed'][z] for c in COLUMNS}
        ratios[z] = {'PCR': ratio(v['Proof'], v['Exec']),
                     'SPCR': ratio(v['Spec'] + v['Proof'], v['Exec']),
                     'PCR_shared_as_exec': ratio(v['Proof'], v['Exec'] + v['Shared'])}
    proof_raw = total['Proof']['added']['raw'] + total['Proof']['removed']['raw']
    d0 = (baseline or {}).get(build)
    ratios['relative_proof_churn'] = ratio(proof_raw, d0['proof_raw']) if d0 else 'n/a'
    ratios['relative_proof_churn_basis'] = ('raw changed proof lines / %s raw proof lines at D0'
                                            % (d0['proof_raw'] if d0 else '?'))
    keep = ('claims_added', 'claims_missing', 'fallback_rules', 'shared_declarations')
    return {'engine_sha256': prev['engine_sha256'], 'build': build,
            'method': 'git diff --no-index --numstat, default algorithm, default rename detection',
            'columns': total, 'ratios': ratios, 'numstat_total': {'added': stat_add, 'removed': stat_del},
            'files': per_file, 'prev': {k: prev[k] for k in keep}, 'curr': {k: curr[k] for k in keep},
            'changed_lines': changed}


def load_baseline():
    if not os.path.isfile(BASELINE_PATH):
        return None
    with open(BASELINE_PATH) as f:
        return json.load(f)


def emit(doc, out):
    text = json.dumps(doc, indent=1, sort_keys=True) + '\n'
    if out:
        with open(out, 'w') as f:
            f.write(text)
    else:
        sys.stdout.write(text)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    what = ap.add_mutually_exclusive_group(required=True)
    what.add_argument('--check-d0', action='store_true')
    what.add_argument('--lines', nargs=2, metavar=('BUILD', 'DIR'))
    what.add_argument('--churn', nargs=3, metavar=('BUILD', 'DIR_PREV', 'DIR_CURR'))
    what.add_argument('--export-chain', nargs=2, metavar=('BUILD', 'OUTDIR'))
    ap.add_argument('--out')
    ap.add_argument('--record')
    a = ap.parse_args()
    if a.check_d0 or a.export_chain:
        import classify_admin_35 as admin  # not part of a per-chain bundle
    if a.check_d0:
        return admin.check_d0(a.record or a.out)
    name = (a.lines or a.churn or a.export_chain)[0]
    if name not in engine.BUILDS:
        raise SystemExit('unknown build %s; known: %s' % (name, ', '.join(sorted(engine.BUILDS))))
    if a.export_chain:
        admin.export_chain(*a.export_chain)
    elif a.lines:
        emit(public(classify(a.lines[0], a.lines[1], load_baseline())), a.out)
    else:
        emit(churn(*a.churn, load_baseline()), a.out)
    return 0


if __name__ == '__main__':
    sys.exit(main())
