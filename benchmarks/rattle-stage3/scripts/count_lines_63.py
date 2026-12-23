#!/usr/bin/env python3
"""Common reading-burden counter for Stage 3 protocol sections 6.1 to 6.3.

One script, one rule set, all five arms, all 15 builds. Sources are opened read
only. Standard library only. Output is deterministic: no clock, no host data.

Usage: count_lines_63.py [--stage1-arms DIR] [--stage3-arms DIR] [--out FILE]
                         [--check [FILE]] [--build BUILD ...] [--sample-blind] [--explain BUILD]

Public release: the source directories are arguments instead of fixed paths, and
--build compares one build with the archived result. The Stage 1 builds are in
../../rattle-stage1/arms and the Stage 3 builds in ../arms, which are the defaults.
The test scripts of rattle-opus were not published, so --check, which covers all 15
builds at once, needs the original directories. The counting rules are unchanged.

Rules, applied to every arm alike
---------------------------------
R1  Every physical line of every source file gets exactly one bucket. A line
    that serves two roles takes the first of: TCB shim, Specification,
    Executable, Proof or harness (section 6.1).
R2  raw = physical lines. net = lines that are neither blank nor only comment.
    wrapped = sum of ceil(characters / 100) over the net lines.
R3  Total = Executable + Specification + Proof or harness + TCB shim. Tests and
    Generated are shown beside it.
R4  Specification = formal model definitions, plus the statements of exported
    claims. A claim is exported if it is the contract of the entry point that
    the wrapper calls, the contract of `main` for a whole-program proof, or a
    theorem that the build registers as evidence for L2, L3 or L4. Contracts of
    other functions and statements of other lemmas are Proof (section 6.1
    names only "exported" contracts and statements).
    The variant `all_contracts` moves the contracts of internal executable
    functions to Specification. Several auditors counted that way.
R5  A declaration of the executable core that the formal model or an exported
    claim names is dual-role, hence Specification (shared types, constants and,
    in Lean 4 and Kani, functions). The subject of a claim, that is the
    function the claim is about, stays Executable.
R6  Examples evaluated by the prover validate the model. They do not define it,
    so they are Proof or harness, in every arm. In Kani harness files the
    asserted properties are Specification (section 6.1): every assert, assume
    and cover statement and, for harnesses that prove a claim, whatever the
    statement needs to have a meaning. That is the conditions that guard it, the
    local predicates, expected values, constants and helper functions that it
    names, and theirs in turn. So a property costs the same whether it is
    written inside the assert or in a named local. Symbolic inputs, frame
    buffers, counters and the call of the core are harness scaffolding.
R7  Termination measures, loop invariants, ghost code, tactics and embedded
    proof steps are Proof.
R8  Generated = the embedded Unicode table, as data or as a branch table with
    one arm for each row or range emitted by a generator. A lookup function
    that is not generated is code.
R9  Test, fuzz, generator and evidence scripts are Tests. Build manifests,
    documents, logs, tool output, snapshots and compiled output are not source
    files. Manifests are listed with their line counts, outside every bucket.
R10 A comment-only or blank line takes the bucket of the next code line of its
    file. It counts in raw only. Imports, module wrappers and closing lines
    take the home bucket of their file: Executable for core files, Specification
    for model files, Proof for proof files. A Verus file mixes the three, so
    there they take the bucket with the most net lines.
"""
import argparse
import fnmatch
import hashlib
import json
import math
import os
import re
import sys

PACKAGE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
S1 = '<stage1-arms>/'            # labels, as printed in the result file
S3 = '<stage3-arms>/'
ROOTS = {S1: os.path.join(os.path.dirname(PACKAGE), 'rattle-stage1', 'arms'),
         S3: os.path.join(PACKAGE, 'arms')}
AUDITS = os.path.join(PACKAGE, 'audits', '')
OUT = os.path.join(PACKAGE, 'recount-63.json')

E, S, P, T, X, G = ('Executable', 'Specification', 'Proof or harness',
                    'TCB shim', 'Tests', 'Generated')
C = 'internal contract'          # Proof in the headline, Specification in the variant
Q = '?'                          # scaffolding, resolved for each file by R10
BUCKETS = [E, S, P, T, X, G]
CORE4 = [E, S, P, T]
ORDER = {T: 0, S: 1, E: 2, C: 3, P: 4, Q: 5}

# --------------------------------------------------------------------------
# Build table. Patterns are matched in order, first match wins.
# Modes: exec shim test proof spec generated harness (Kani) and, for the
# parsed languages, `verus`, `rt`, `lean:<default>`, `antt:<default>`.
# --------------------------------------------------------------------------
STAGE1_DOCS = ['ARM_REPORT.json', '*.md', '*.tsv', '.gitignore', '*.log',
               'verdict.axioms', 'gate-filter*', 'started_at', '*.sha256',
               'l1-report.json']
STAGE3_DOCS = ['*.md', '*.tsv', '*.log', '*.json', '*.txt', '.start_utc', '.end_utc',
               'start_utc*', 'end_utc*', '*.sha256', 'evidence_st*', 'over_limit_full/*',
               'checkpoints/*', 'out/*', 'L1/*', 'Final/*', '*/__pycache__/*', 'gate', 'sha256*',
               'SHA256*']
MANIFEST = ['Cargo.toml', 'Cargo.lock', '.cargo/config.toml', '*BUILD.bazel',
            'lakefile.toml', 'lean-toolchain', 'lake-manifest.json']
SKIP_DIRS = {'target', '.lake', '.git', '__pycache__'}


def rust(shim):
    return dict(arm='Rust', dir=S1, docs=STAGE1_DOCS,
                files=[(s, 'shim') for s in shim] +
                      [('build.rs', 'exec'), ('src/*.rs', 'exec'), ('tests/*', 'test')],
                situation='rust')


BUILDS = {
    'rust-opus': rust(['src/main.rs', 'src/wrapper.rs']),
    'rust-astra': rust(['src/main.rs']),
    'rust-neon': rust(['src/main.rs']),
    'rattle-opus': dict(
        arm='Rattle', dir=S1, docs=STAGE1_DOCS + ['src/stage1_gate/*'], situation='unbounded',
        note='src/stage1_gate is a byte-identical copy of src_stage1_gate and is counted once.',
        files=[('src_stage1_gate/text/src/table.rt', 'generated'),
               ('src_stage1_gate/text/specs/Table.antt', 'generated'),
               ('*.rt', 'rt'), ('*/specs/*.antt', 'antt:spec'), ('*/proofs/*.antt', 'antt:proof'),
               ('src/tests/*', 'test'), ('src/tools/*', 'test')],
        entry=['core', 'main'], wrapper='src_stage1_gate/filter/src/main.rt',
        claims=['its_claim', 'decode_inverts_encode', 'matches_means_match', 'same_table',
                'protected_dominance', 'deny_monotonicity', 'fail_closed', 'allows_reads',
                'secret_dominance', 'response_fits', 'path_fits', 'tokens_fit']),
    'rattle-astra': dict(
        arm='Rattle', dir=S1, docs=STAGE1_DOCS + ['attempts/*', 'l1-source/*'], situation='unbounded',
        files=[('src_stage1_gate/src/lower.rt', 'generated'),
               ('*.rt', 'rt'), ('*/specs/*.antt', 'antt:spec'), ('*/proofs/*.antt', 'antt:proof'),
               ('src_stage1_gate/*.py', 'test')],
        entry=['core_frame', 'main'],
        wrapper='src_stage1_gate/src/main.rt', wrapper_fns=['fetch', 'header', 'prefix', 'main', 'serve'],
        claims=['I1', 'I2', 'I3', 'I4', 'I1-response', 'I2-response']),
    'rattle-neon': dict(
        arm='Rattle', dir=S1, docs=STAGE1_DOCS, situation='unbounded',
        files=[('src_stage1_gate/unicode/src/table.rt', 'generated'),
               ('*.rt', 'rt'), ('*/specs/*.antt', 'antt:spec'), ('*/proofs/*.antt', 'antt:proof'),
               ('*/lemmas/*.antt', 'antt:proof')],
        entry=['handle_frame', 'main'], theorem_fns=['check_i2_deny_monotonicity'],
        wrapper='src_stage1_gate/gate_filter/src/main.rt',
        claims=['its_claim', 'i2_deny_monotonicity']),
    'verus-opus': dict(
        arm='Rust + Verus', dir=S3, docs=STAGE3_DOCS, situation='unbounded',
        files=[('shim/main.rs', 'shim'), ('core/lower_table.rs', 'generated'),
               ('core/examples.rs', 'proof'), ('core/*.rs', 'verus'),
               ('tests/*', 'test'), ('tools/*', 'test'), ('*.sh', 'test')],
        entry=['handle'],
        claims=['theorem_l3', 'theorem_i1', 'theorem_i2', 'theorem_i3', 'theorem_i4',
                'theorem_response_size']),
    'verus-astra': dict(
        arm='Rust + Verus', dir=S3, docs=STAGE3_DOCS, situation='unbounded',
        files=[('shim/main.rs', 'shim'), ('core/lib.rs', 'verus'),
               ('*.inc', 'test'), ('tests.rs', 'test'), ('*.py', 'test'), ('*.awk', 'test'),
               ('*.sh', 'test')],
        # The table is spread over 36 binary-search functions on each side. Only the
        # lines that hold a split point or a row are Generated, not the headers.
        generated_lines=[('core/lib.rs', r'^(?:s_)?lower[ab]*$',
                          r'^\s+(?:\} else )?if x (?:==|>=) |^\s+(?:\d+|\(x [+-] .*)$')],
        entry=['gate'],
        claims=['i1_protected', 'i2_monotone', 'i3_fail_closed', 'i4_secret_dominance']),
    'verus-neon': dict(
        arm='Rust + Verus', dir=S3, docs=STAGE3_DOCS, situation='unbounded',
        files=[('shim/main.rs', 'shim'), ('core/unicode_table.rs', 'generated'),
               ('core/spec_examples.rs', 'proof'), ('core/*.rs', 'verus'), ('tests/*', 'test')],
        entry=['handle_frame'],
        theorem_fns=['theorem_i1_protected_dominance', 'theorem_i2_deny_monotonicity',
                     'theorem_i3_fail_closed', 'theorem_i4_secret_dominance'],
        claims=[]),
    'kani-opus': dict(
        arm='Rust + Kani', dir=S3, docs=STAGE3_DOCS, situation='bounded',
        files=[('src/main.rs', 'shim'), ('src/lower.rs', 'generated'),
               ('src/lower_table.rs', 'generated'), ('src/tests.rs', 'test'),
               ('src/examples.rs', 'proof'), ('src/defs.rs', 'spec'), ('src/model.rs', 'spec'),
               ('src/proofs_*.rs', 'harness'), ('src/*.rs', 'exec'),
               ('tests/*', 'test'), ('tools/*', 'test')],
        entry=['respond'], example_harness=r'example|^compare$|_cases$'),
    'kani-astra': dict(
        arm='Rust + Kani', dir=S3, docs=STAGE3_DOCS, situation='bounded',
        files=[('src/main.rs', 'shim'), ('src/lower.rs', 'generated'),
               ('src/differential.rs', 'test'), ('src/examples.rs', 'proof'),
               ('src/model.rs', 'spec'), ('src/policy_spec.rs', 'spec'),
               ('src/predicates.rs', 'spec'), ('src/proofs.rs', 'harness'),
               ('src/validation.rs', 'harness'), ('src/*.rs', 'exec'),
               ('tests/*', 'test'), ('*.pl', 'test')],
        entry=['respond'], example_harness=r'example|^compare$|_cases$'),
    'kani-neon': dict(
        arm='Rust + Kani', dir=S3, docs=STAGE3_DOCS, situation='bounded',
        files=[('src/main.rs', 'shim'), ('src/spec_model.rs', 'spec'),
               ('src/spec_predicates.rs', 'spec'), ('src/proofs_*.rs', 'harness'),
               ('src/*.rs', 'exec'), ('tests/*', 'test')],
        generated_decls=[('src/unicode_lower.rs', 'UNICODE15_LOWER_TABLE')],
        entry=['handle_frame'], example_harness=r'example|^check_sec'),
    'lean4-opus': dict(
        arm='Lean 4', dir=S3, docs=STAGE3_DOCS, situation='unbounded',
        files=[('Main.lean', 'shim'), ('Gate/Table.lean', 'generated'),
               ('Gate/Spec/Examples.lean', 'proof'), ('Gate/Core.lean', 'lean:exec'),
               ('Gate/Types.lean', 'lean:exec'), ('Gate/Spec/*.lean', 'lean:spec'),
               ('Gate/Proof/*.lean', 'lean:proof'), ('Gate.lean', 'proof'),
               ('CheckAxioms.lean', 'proof'),
               ('tests/*', 'test'), ('tools/*', 'test'), ('*.sh', 'test')],
        entry=['Gate.gate'],
        claims=['Gate.Proof.L2_response_bounds', 'Gate.Proof.L3_equivalence',
                'Gate.Proof.I1_protected_dominance', 'Gate.Proof.I2_deny_monotonicity',
                'Gate.Proof.I3_fail_closed', 'Gate.Proof.I4_secret_dominance']),
    'lean4-astra': dict(
        arm='Lean 4', dir=S3, docs=STAGE3_DOCS, situation='unbounded',
        files=[('Main.lean', 'shim'), ('Gate/Table.lean', 'generated'),
               ('Gate/Examples.lean', 'proof'), ('Gate/Core.lean', 'lean:exec'),
               ('Gate/Bits.lean', 'lean:exec'), ('Gate/Model.lean', 'lean:spec'),
               ('Gate/Language.lean', 'lean:spec'), ('Gate/Wire.lean', 'lean:spec'),
               ('Gate/Lexer.lean', 'lean:spec'), ('Gate/*.lean', 'lean:proof'),
               ('Gate.lean', 'proof'), ('CheckAxioms.lean', 'proof'),
               ('*.py', 'test'), ('*.sh', 'test')],
        entry=['core'],
        claims=['Safety.L2', 'Proof.L3', 'Security.I1', 'Security.I2', 'Security.I3', 'Security.I4',
                'Security.allowExactly', 'Security.malformedPipe']),
    'lean4-neon': dict(
        arm='Lean 4', dir=S3, docs=STAGE3_DOCS, situation='unbounded',
        files=[('Main.lean', 'shim'), ('Gate/UnicodeTable.lean', 'generated'),
               ('Gate/Spec/Examples.lean', 'proof'), ('Gate/Core/*.lean', 'lean:exec'),
               ('Gate/Types.lean', 'lean:exec'), ('Gate/Spec/*.lean', 'lean:spec'),
               ('Gate/Proofs/*.lean', 'lean:proof'), ('Gate.lean', 'lean:exec'),
               ('CheckAxioms.lean', 'proof'), ('scripts/*', 'test')],
        entry=['Gate.Core.handleFrame', 'Gate.handleFrame'],
        # Two registered claims are about one component. That component is their subject.
        subjects=['Gate.Core.execEvalPathPolicy', 'Gate.Core.execAggregatePipelineVerdict'],
        claims=['Gate.Proofs.' + n for n in (
            'l2_handleFrame_unrestricted', 'l2_handleFrame_bounded',
            'l3_handleFrame_eq_specHandleFrame', 'l3_handleFrame_within_caps',
            'l3_evalPathPolicy_eq', 'l3_aggregatePipelineVerdict_eq',
            'l4_I1_protected_dominance', 'l4_I1_evalPathPolicy', 'l4_I2_deny_monotonicity',
            'l4_I2_evalPathPolicy', 'l4_op01_allow_nonvacuous', 'l4_I3_fail_closed',
            'l4_I3_allow_complete', 'l4_I4_secret_dominance')]),
}

# --------------------------------------------------------------------------
# Lexical layer
# --------------------------------------------------------------------------


def blank_out(buf, a, b):
    for k in range(a, b):
        if buf[k] != '\n':
            buf[k] = ' '


def fill(buf, a, b):
    for k in range(a, b):
        if buf[k] != '\n':
            buf[k] = '"'


def mask(text, lang):
    """Comments become spaces, string and char literals become quote marks."""
    buf = list(text)
    n = len(text)
    i = 0
    if lang in ('hash', 'none'):
        if lang == 'hash':
            pos = 0
            for line in text.split('\n'):
                s = line.strip()
                if s.startswith('#') and not s.startswith('#!'):
                    blank_out(buf, pos, pos + len(line))
                pos += len(line) + 1
        return ''.join(buf)
    line_c, open_c, close_c = {'c': ('//', '/*', '*/'), 'lean': ('--', '/-', '-/'),
                               'antt': ('--', '{-', '-}')}[lang]
    while i < n:
        if text.startswith(line_c, i):
            j = text.find('\n', i)
            j = n if j < 0 else j
            blank_out(buf, i, j)
            i = j
        elif text.startswith(open_c, i):
            depth, j = 1, i + 2
            while j < n and depth:
                if text.startswith(open_c, j):
                    depth += 1
                    j += 2
                elif text.startswith(close_c, j):
                    depth -= 1
                    j += 2
                else:
                    j += 1
            blank_out(buf, i, j)
            i = j
        elif lang == 'c' and (m := re.compile(r'\b(?:b|c)?r(#*)"').match(text, i)) and \
                (i == 0 or not (text[i - 1].isalnum() or text[i - 1] == '_')):
            j = text.find('"' + m.group(1), m.end())
            j = n if j < 0 else j + 1 + len(m.group(1))
            fill(buf, i, j)
            i = j
        elif text[i] == '"':
            j = i + 1
            while j < n and text[j] != '"':
                j += 2 if text[j] == '\\' else 1
            fill(buf, i, min(j + 1, n))
            i = j + 1
        elif text[i] == "'" and lang in ('c', 'lean') and \
                (m := re.compile(r"'(?:\\(?:x[0-9a-fA-F]{2}|u\{?[0-9a-fA-F]+\}?|.)|[^\\'\n])'").match(text, i)) \
                and not (lang == 'lean' and i and (text[i - 1].isalnum() or text[i - 1] in "_'")):
            fill(buf, i, m.end())
            i = m.end()
        else:
            i += 1
    return ''.join(buf)


LANG = {'.rs': 'c', '.rt': 'c', '.inc': 'c', '.lean': 'lean', '.antt': 'antt', '.py': 'hash',
        '.sh': 'hash', '.pl': 'hash', '.awk': 'hash', '': 'hash'}
OPEN, CLOSE = '([{', ')]}'


def matching(m, i):
    """Index just past the bracket group that opens at i."""
    depth = 0
    for j in range(i, len(m)):
        if m[j] in OPEN:
            depth += 1
        elif m[j] in CLOSE:
            depth -= 1
            if depth == 0:
                return j + 1
    raise ValueError('unbalanced bracket at %d' % i)


WS = re.compile(r'\s*')
WORD = re.compile(r'[A-Za-z_][A-Za-z0-9_]*')


def skip_ws(m, i):
    return WS.match(m, i).end()


class Decl:
    def __init__(self, name, a, b, kind, text, path, home):
        self.name, self.a, self.b, self.kind, self.text = name, a, b, kind, text
        self.path, self.home = path, home


class Source:
    def __init__(self, path, rel, mode):
        self.rel, self.mode = rel, mode
        with open(path, 'rb') as f:
            data = f.read()
        self.sha256 = hashlib.sha256(data).hexdigest()
        self.text = data.decode('utf-8')
        self.mask = mask(self.text, LANG[os.path.splitext(rel)[1]])
        self.role = [Q] * len(self.text)
        self.decls = []
        self.spec_text = []

    def paint(self, a, b, role):
        self.role[a:b] = [role] * (b - a)


# --------------------------------------------------------------------------
# Rust-like languages: Rust, Verus, Kani, Rattle .rt
# --------------------------------------------------------------------------
MODS = {'pub', 'open', 'closed', 'spec', 'proof', 'exec', 'broadcast', 'uninterp', 'unsafe',
        'extern', 'async', 'tracked', 'ghost', 'axiom', 'default'}
ITEM = {'fn', 'struct', 'enum', 'union', 'type', 'const', 'static', 'impl', 'trait', 'mod', 'use',
        'macro_rules', 'verus'}
CLAUSE = {'requires', 'ensures', 'returns', 'decreases', 'recommends', 'always', 'opens_invariants',
          'no_unwind', 'via', 'when'}
LOOP = {'invariant', 'invariant_except_break', 'decreases', 'ensures'}


def at_item(m, i):
    if i >= len(m) or m[i] in '}#':
        return True
    w = WORD.match(m, i)
    return bool(w) and (w.group() in ITEM or w.group() in MODS)


def parse_items(src, cfg, a, b, verus):
    m = src.mask
    i = skip_ws(m, a)
    while i < b:
        i = parse_item(src, cfg, i, b, verus)
        i = skip_ws(m, i)


def parse_item(src, cfg, i, end, verus):
    m, start = src.mask, i
    attrs = ''
    if m.startswith('#![', i):
        return matching(m, i + 2)
    while m.startswith('#[', i):
        j = matching(m, i + 1)
        attrs += src.text[i:j]
        i = skip_ws(m, j)
    mods = set()
    while True:
        w = WORD.match(m, i)
        if not w:
            raise ValueError('%s: no item at line %d' % (src.rel, m.count('\n', 0, i) + 1))
        word = w.group()
        nxt = skip_ws(m, w.end())
        follow = WORD.match(m, nxt)
        is_fn_mod = word == 'const' and follow and follow.group() in ('fn', 'unsafe')
        if word in MODS or is_fn_mod:
            if word == 'ghost' and m[nxt] == '{':
                j = skip_ws(m, matching(m, nxt))
                j += m.startswith(';', j)
                src.paint(start, j, C)
                return j
            mods.add(word)
            i = nxt
            if m[i] == '(':
                i = skip_ws(m, matching(m, i))
            if m[i] == '"':
                i = skip_ws(m, re.compile('"+').match(m, i).end())
            continue
        break
    kw, i = word, nxt
    if 'cfg(test)' in attrs:
        j = item_end(m, i)
        src.paint(start, j, X)
        return j
    if kw == 'verus' and m[i] == '!':
        i = skip_ws(m, i + 1)
        j = matching(m, i)
        parse_items(src, cfg, i + 1, j - 1, True)
        return j
    if kw in ('impl', 'trait'):
        k = i
        while m[k] != '{':
            k = matching(m, k) if m[k] in '([' else k + 1
        j = matching(m, k)
        parse_items(src, cfg, k + 1, j - 1, verus)
        kinds = {r for r, c in zip(src.role[k + 1:j - 1], m[k + 1:j - 1]) if not c.isspace()}
        role = S if kinds and kinds <= {S, P} else E
        src.paint(start, k + 1, role)
        src.paint(j - 1, j, role)
        name = [w for w in WORD.findall(m[i:k]) if w not in ('for', 'mut')]
        src.decls.append(Decl(name[-1] if name else '', start, j, 'impl', m[start:j], src, role))
        return j
    if kw in ('use', 'mod'):
        j = item_end(m, i)
        if 'kani' in attrs:
            src.paint(start, j, P)
        return j
    if kw == 'fn':
        return parse_fn(src, cfg, start, i, mods, verus)
    j = item_end(m, i)
    role = S if 'spec' in mods else P if 'ghost' in mods else E
    src.paint(start, j, role)
    name = WORD.match(m, i)
    src.decls.append(Decl(name.group() if name else '', start, j, 'type' if kw in (
        'struct', 'enum', 'type', 'union') else 'const', m[start:j], src, role))
    return j


def item_end(m, i):
    """End of an item that has no contract: `;` or the first brace group."""
    while m[i] != ';':
        if m[i] == '{':
            j = matching(m, i)
            k = skip_ws(m, j)
            if k < len(m) and m[k] == ';':
                return k + 1
            if k >= len(m) or at_item(m, k):
                return j
            i = j
            continue
        i = matching(m, i) if m[i] in '([' else i + 1
    return i + 1


def parse_fn(src, cfg, start, i, mods, verus):
    m = src.mask
    name = WORD.match(m, i).group()
    k, body, clauses = i, None, []
    while True:
        k = skip_ws(m, k)
        if k >= len(m):
            raise ValueError('unterminated fn ' + name)
        if m[k] == ';':
            end = k + 1
            break
        if m[k] == '{':
            j = matching(m, k)
            n = skip_ws(m, j)
            if n >= len(m) or at_item(m, n):
                body, end = (k, j), j
                break
            k = j
            continue
        w = WORD.match(m, k)
        if w:
            if w.group() in CLAUSE:
                clauses.append((k, w.group()))
            k = w.end()
        else:
            k = matching(m, k) if m[k] in '([' else k + 1
    head_end = body[0] if body else end
    clauses = clauses if (verus or src.rel.endswith('.rt')) else []
    sig_end = clauses[0][0] if clauses else head_end
    spans = [(c, clauses[n + 1][0] if n + 1 < len(clauses) else head_end, w)
             for n, (c, w) in enumerate(clauses)]
    theorem = name in cfg.get('theorem_fns', []) or ('proof' in mods and name in cfg.get('claims', []))
    entry = name in cfg.get('entry', []) and 'proof' not in mods and 'spec' not in mods
    if 'spec' in mods:
        src.paint(start, end, S)
        for a, b, w in spans:
            if w in ('decreases', 'via'):
                src.paint(a, b, P)
        src.spec_text.append(m[start:end])
        return end
    if theorem or 'proof' in mods:
        src.paint(start, end, P)
        if theorem:
            src.paint(start, sig_end, S)
            for a, b, w in spans:
                src.paint(a, b, P if w == 'decreases' else S)
            src.spec_text.append(m[start:head_end])
            src.found.add(name)
        return end
    src.paint(start, end, E)
    contracted = verus or src.rel.endswith('.rt')
    if entry and contracted:
        src.paint(start, sig_end, S)
        src.spec_text.append(m[start:head_end])
        src.found.add(name)
    for a, b, w in spans:
        src.paint(a, b, P if w == 'decreases' else S if entry else C)
    if body and verus:
        ghost(src, body[0] + 1, body[1] - 1)
    src.decls.append(Decl(name, start, end, 'fn', m[start:end], src, E))
    return end


def ghost(src, a, b):
    """Paint the proof parts of a Verus exec body."""
    m, i = src.mask, a
    while i < b:
        w = WORD.search(m, i, b)
        if not w:
            return
        word, i = w.group(), w.end()
        n = skip_ws(m, i)
        if word == 'proof' and m[n] == '{':
            j = matching(m, n)
        elif word in LOOP:
            j = i
            while True:                      # the loop body opens alone on its line
                e = m.find('\n', j)
                if m[j:e].strip() == '{' and j > i:
                    break
                j = e + 1
        elif (word in ('assert', 'assume') and m[n] in '(f') or word == 'reveal' or (
                word == 'let' and re.compile(r'(?:ghost|tracked)\b').match(m, n)) or (
                word == 'broadcast'):
            j, by = i, False
            while j < b and m[j] != ';':
                x = WORD.match(m, j)
                if x:
                    by |= x.group() == 'by'
                    j = x.end()
                elif m[j] in OPEN:
                    was = m[j]
                    j = matching(m, j)
                    if by and was == '{':
                        k = skip_ws(m, j)
                        j = k if m[k] == ';' else j - 1
                        if m[k] != ';':
                            break
                else:
                    j += 1
            j = min(j + 1, b)
        else:
            continue
        src.paint(w.start(), j, P)
        i = j


ASSERTION = re.compile(r'\b(?:(?:debug_)?assert(?:_eq|_ne)?!|kani::assume|kani::cover!)\s*\(')


NAMED_CALL = re.compile(r'(?<!kani::)\b([A-Za-z_]\w*)\s*\(')


def called_names(text):
    """Functions that a piece of code calls, generic arguments removed."""
    out, i = [], 0
    while (j := text.find('::<', i)) >= 0:
        out.append(text[i:j])
        depth, i = 1, j + 3
        while i < len(text) and depth:
            depth += {'<': 1, '>': -1}.get(text[i], 0)
            i += 1
    return NAMED_CALL.findall(''.join(out) + text[i:])


VAR = re.compile(r'(?<![\w.:])([a-z_]\w*|[A-Z][A-Z0-9_]*)\b(?!\s*(?:\(|::|!))')
NOT_VAR = {'let', 'mut', 'if', 'else', 'match', 'while', 'for', 'in', 'return', 'as', 'ref', 'true',
           'false', 'usize', 'u8', 'u16', 'u32', 'u64', 'bool', 'const', 'fn', 'loop', '_', 'break',
           'continue', 'crate', 'self', 'super'}


def functions(m):
    """{name: (start, body start, end)} for each fn of a harness file."""
    out = {}
    for f in re.finditer(r'^[ \t]*(?:pub )?(?:const )?fn (\w+)', m, re.M):
        k = f.end()
        while m[k] != '{':
            k = matching(m, k) if m[k] in '([' else k + 1
        out[f.group(1)] = (f.start() + len(f.group()) - len(f.group().lstrip()), k, matching(m, k))
    return out


def statement_end(m, i, end):
    while i < end and m[i] != ';':
        i = matching(m, i) if m[i] in OPEN else i + 1
    return min(i + 1, end)


def headers(m, body, pos):
    """Spans of the block headers (if, while, for, match, arm) that enclose pos."""
    out, stack, begin = [], [], body + 1
    i = body + 1
    while i < pos:
        if m[i] == '{':
            stack.append((begin, i + 1))
            begin = i + 1
        elif m[i] == '}':
            opened = stack.pop()[0] if stack else i + 1
            n = skip_ws(m, i + 1)        # `if let X { a, b } = y {` is one header
            begin = opened if m[n] == '=' else i + 1
        elif m[i] == ';':
            begin = i + 1
        elif m[i] in '([':
            j = matching(m, i)
            if j > pos:
                break
            i = j
            continue
        i += 1
    for a, b in stack:
        out.append((skip_ws(m, a), b))
    return out


def property_slice(src, sources):
    """R6: paint what the asserted properties of the claim harnesses name."""
    m, cfg = src.mask, src.cfg
    fns = functions(m)
    peers = [s for s in sources if s.mode == 'harness']
    all_fns = {n: (s, v) for s in peers for n, v in functions(s.mask).items()}
    model = {n for s in sources if s.mode == 'spec' for n in re.findall(r'\bfn (\w+)', s.mask)}
    core = {n for s in sources if s.mode == 'exec' for n in re.findall(r'\bfn (\w+)', s.mask)}
    core = (core - model) | set(cfg['entry'])
    plumbing = {n for n, (s, v) in all_fns.items()
                if 'kani::any' in s.mask[v[1]:v[2]] or set(called_names(s.mask[v[1]:v[2]])) & core}
    consts = {(s, c.group(1)): (c.start(), statement_end(s.mask, c.start(), len(s.mask)))
              for s in peers for c in re.finditer(r'^[ \t]*(?:pub )?const (\w+)\s*:', s.mask, re.M)}

    def paint(s, a, b):
        if s.role[a:b].count(P):
            s.role[a:b] = [S if x == P else x for x in s.role[a:b]]
            return True
        return False

    def helper(name, seen):
        """A pure helper that a property calls belongs to the property."""
        if name in seen or name not in all_fns or name in plumbing or name in model:
            return
        seen.add(name)
        s, (a, k, b) = all_fns[name]
        paint(s, a, b)
        for n in called_names(s.mask[k:b]):
            helper(n, seen)

    for name, (start, body, end) in fns.items():
        if re.search(cfg['example_harness'], name):
            continue
        spans = []
        for a in ASSERTION.finditer(m, body, end):
            spans.append((a.start(), statement_end(m, a.start(), end)))
        done, seen_vars, seen_fns = set(), set(), set()
        while spans:
            a, b = spans.pop()
            if (a, b) in done:
                continue
            done.add((a, b))
            paint(src, a, b)
            spans += headers(m, body, a)
            text = m[a:b]
            for n in called_names(text):
                helper(n, seen_fns)
            for v in set(VAR.findall(text)) - NOT_VAR - seen_vars:
                seen_vars.add(v)
                for (s, c), (x, y) in consts.items():
                    if c == v and (s is not src or not (start <= x < end)):
                        paint(s, x, y)
                spans += bindings(m, body, end, v, core, plumbing, model)


def bindings(m, body, end, var, core, plumbing, model):
    """Statements that define `var`, or [] if it is scaffolding."""
    out = []
    for c in re.compile(r'\bconst %s\s*:' % var).finditer(m, body, end):
        out.append((c.start(), statement_end(m, c.start(), end)))
    for l in re.compile(r'(?<!if )(?<!while )\blet\b').finditer(m, body, end):
        stop = statement_end(m, l.start(), end)
        eq = re.compile(r'(?<![=!<>])=(?!=)').search(m, l.end(), stop)
        if not eq or var not in re.findall(r'\b[a-z_]\w*', m[l.end():eq.start()].split(':')[0]
                                           if '(' not in m[l.end():eq.start()] else m[l.end():eq.start()]):
            continue
        init = m[eq.end():stop].strip()
        calls = set(called_names(init))
        if 'kani::any' in init:
            return []
        if calls & model:
            out.append((l.start(), stop))
            continue
        if calls & (core | plumbing) or init.startswith('[') or \
                re.match(r'\d[\w]*\s*;$', init):
            return []
        out.append((l.start(), stop))
    if out:
        for x in re.compile(r'(?<=[;{}\s])%s\s*(?:[-+*|&^]?=)(?!=)' % var).finditer(m, body, end):
            if not re.search(r'\blet\s+(?:mut\s+)?$', m[body:x.start()]):
                out.append((x.start(), statement_end(m, x.start(), end)))
    return out


def harness(src):
    m = src.mask
    src.paint(0, len(m), P)
    for a in ASSERTION.finditer(m):
        j = matching(m, a.end() - 1)
        j += m.startswith(';', j)
        src.paint(a.start(), j, S)


def crate_paths(m):
    """Names that a Kani model file takes from the rest of the crate."""
    out = re.findall(r'\buse\s+(?:crate|super)\s*::[^;]*;', m)
    return out + re.findall(r'(?<!use )\b(?:crate|super)(?:::\w+)+', m)


def share(sources, kinds):
    """R5 for Rust-like code: core declarations that specification text names."""
    spec_words = set()
    declared = set()
    for s in sources:
        for t in s.spec_text:
            spec_words |= set(re.findall(r"[A-Za-z_][A-Za-z0-9_]*", t))
        if s.mode == 'spec':
            declared |= {d.name for d in s.decls}
    cands = [d for s in sources if s.mode in ('verus', 'rt', 'exec') for d in s.decls]
    subjects = set()
    for s in sources:
        subjects |= set(s.cfg.get('entry', []))
    shared, grew = {}, True
    while grew:
        grew = False
        for d in cands:
            key = (d.path.rel, d.a)
            if key in shared or d.name not in spec_words or d.name in declared or d.name in subjects:
                continue
            if d.kind not in kinds or d.home == S:
                continue
            shared[key] = d
            spec_words |= set(re.findall(r"[A-Za-z_][A-Za-z0-9_]*", d.text))
            grew = True
    for d in shared.values():
        for k in range(d.a, d.b):
            if d.path.role[k] == E:
                d.path.role[k] = S
    return sorted('%s:%s' % (d.path.rel, d.name) for d in shared.values())


# --------------------------------------------------------------------------
# Lean 4
# --------------------------------------------------------------------------
LEAN_MOD = r'(?:(?:private|protected|noncomputable|partial|unsafe|nonrec|local|scoped)\s+)*'
LEAN_CMD = re.compile(
    r'^(?:@\[[^\]]*\]\s*)*' + LEAN_MOD +
    r'(import|open|namespace|section|end|variable|universe|set_option|mutual|attribute|theorem|lemma|'
    r'example|def|abbrev|structure|inductive|instance|class|opaque|axiom|macro|syntax|notation|elab|#\w+)\b'
    r'[ \t]*([^\s:({\[]*)', re.M)
IDENT = re.compile(r"\.?[A-Za-z_Ͱ-Ͽ][\w'?!]*(?:\.[A-Za-z_Ͱ-Ͽ][\w'?!]*)*")


def lean_statement_end(m, a, b):
    """Offset of the `:=` that ends a theorem statement."""
    depth, i, lets = 0, a, 0
    while i < b:
        if m[i] in '([{⟨':
            depth += 1
        elif m[i] in ')]}⟩':
            depth -= 1
        elif depth == 0 and re.compile(r'\blet\b').match(m, i):
            lets += 1
        elif depth == 0 and m.startswith(':=', i):
            if not lets:
                return i
            lets -= 1
        i += 1
    raise ValueError('no statement end')


def parse_lean(src, cfg, default):
    m = src.mask
    cmds = [c for c in LEAN_CMD.finditer(m)]
    ns, opens = [], []
    for n, c in enumerate(cmds):
        a = c.start()
        b = cmds[n + 1].start() if n + 1 < len(cmds) else len(m)
        kw, name = c.group(1), c.group(2)
        line = m[a:m.find('\n', a)]
        if kw == 'namespace':
            ns.append(name)
        elif kw == 'section':
            ns.append(None)
        elif kw == 'mutual':
            ns.append(None)
        elif kw == 'end':
            if ns:
                ns.pop()
        elif kw == 'open':
            opens += line.split()[1:]
        if kw in ('theorem', 'lemma', 'example'):
            src.paint(a, b, P)
        elif kw in ('def', 'abbrev', 'structure', 'inductive', 'instance', 'class', 'opaque'):
            src.paint(a, b, default)
            t = re.compile(r'^[ \t]*(?:termination_by|decreasing_by)\b', re.M).search(m, a, b)
            if t:
                src.paint(t.start(), b, P)
            for h in re.compile(r'^([ \t]+)have\b.*\n(?:\1[ \t]+.*\n)*', re.M).finditer(m, a, b):
                src.paint(h.start(), h.end(), P)
        elif kw.startswith('#'):
            src.paint(a, b, P)
        scope = '.'.join(x for x in ns if x)
        full = name[7:] if name.startswith('_root_.') else (scope + '.' + name if scope else name)
        if kw in ('theorem', 'lemma'):
            d = Decl(full, a, b, 'theorem', None, src, P)
            if full in cfg.get('claims', []):
                stop = lean_statement_end(m, a, b)
                src.paint(a, stop + 2, S)
                d.text = m[c.end():stop]
                src.found.add(full)
        elif kw in ('def', 'abbrev', 'structure', 'inductive', 'class', 'opaque'):
            d = Decl(full, a, b, 'def', m[c.end():b], src, default)
        else:
            continue
        d.scope, d.opens = scope, list(opens)
        src.decls.append(d)


def lean_share(sources, cfg):
    """R5 for Lean: transitive closure from the exported statements and the model."""
    defs = {d.name: d for s in sources for d in s.decls if d.kind == 'def'}
    subjects = set(cfg['entry']) | set(cfg.get('subjects', []))
    by_last = {}
    for d in defs.values():
        by_last.setdefault(d.name.split('.')[-1], []).append(d)
    work = [d for s in sources for d in s.decls
            if (d.kind == 'theorem' and d.text is not None) or (d.kind == 'def' and d.home == S)]
    seen = {d.name for d in work}
    dotted = set()

    def scopes(d):
        out, parts = [], d.scope.split('.') if d.scope else []
        prefixes = ['.'.join(parts[:k]) for k in range(len(parts), -1, -1)]
        # A declaration A.B.c also resolves names inside A.B.
        if '.' in d.name:
            out.append(d.name.rsplit('.', 1)[0])
        out += prefixes
        for o in d.opens:
            out += [(p + '.' + o if p else o) for p in prefixes]
        return out

    def reach(d):
        if d.name not in seen and d.name not in subjects:
            seen.add(d.name)
            work.append(d)

    while work:
        while work:
            d = work.pop()
            for tok in IDENT.findall(d.text):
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
        for last in sorted(dotted):       # method notation x.f on a type already reached
            for d in by_last.get(last, []):
                if '.' in d.name and d.name.rsplit('.', 1)[0] in seen and \
                        d.name.rsplit('.', 1)[0] in defs:
                    reach(d)
    shared = []
    for name in seen:
        d = defs.get(name)
        if d and d.home != S and d.path.mode != 'generated':
            for k in range(d.a, d.b):
                if d.path.role[k] in (E, P) and not (d.path.role[k] == P and d.home == E):
                    d.path.role[k] = S
            shared.append('%s:%s' % (d.path.rel, name))
    return sorted(shared)


# --------------------------------------------------------------------------
# AnTT
# --------------------------------------------------------------------------
ANTT_HEAD = re.compile(r'^(?:(?:abbrev|pub|unfoldable|data|record|ruleset|mod|from|use|instance)\s+)*'
                       r'([^\s:({]+)', re.M)


def parse_antt(src, cfg, default):
    m = src.mask
    src.paint(0, len(m), default)
    lines, pos = [], 0
    for line in m.split('\n'):
        lines.append((pos, line))
        pos += len(line) + 1
    heads = [(p, l) for p, l in lines if l and not l[0].isspace() and l[0] not in ')]}']
    for n, (p, line) in enumerate(heads):
        q = heads[n + 1][0] if n + 1 < len(heads) else len(m)
        if re.match(r'(?:pub )?(?:from|use|mod)\b', line):
            src.paint(p, q, Q)
            continue
        name = ANTT_HEAD.match(line).group(1)
        is_sig = not re.match(re.escape(name) + r'[^:]*=', line)
        if default == P and name in cfg.get('claims', []) and is_sig and name not in src.found:
            src.paint(p, q, S)
            src.found.add(name)
            src.spec_text.append(m[p:q])
        elif default == P:
            src.decls.append(Decl(name, p, q, 'antt', m[p:q], src, P))
    if default == S:
        src.spec_text.append(m)


def antt_share(sources):
    """Definitions in a proof file that an exported statement of that file names."""
    model = set()
    for s in sources:
        if s.mode == 'antt:spec':
            model |= {ANTT_HEAD.match(x).group(1) for x in s.mask.split('\n')
                      if x and not x[0].isspace() and x[0] not in ')]}'}
    out = []
    for s in sources:
        if s.mode != 'antt:proof':
            continue
        words = set(re.findall(r"[^\s(){}\[\],.;]+", ' '.join(s.spec_text))) - model
        types = {d.name for d in s.decls if re.match(r'(?:unfoldable |pub )*(?:abbrev|data|record)', d.text)}
        for d in s.decls:
            if d.name in types and d.name in words:
                s.paint(d.a, d.b, S)
                out.append('%s:%s' % (s.rel, d.name))
    return sorted(set(out))


# --------------------------------------------------------------------------
# One build
# --------------------------------------------------------------------------
PLAIN = {'exec': E, 'shim': T, 'test': X, 'proof': P, 'spec': S, 'generated': G}


def first(patterns, rel):
    return any(fnmatch.fnmatchcase(rel, p) for p in patterns)


def walk(root):
    for d, dirs, files in os.walk(root):
        dirs[:] = sorted(x for x in dirs if x not in SKIP_DIRS)
        for f in sorted(files):
            yield os.path.relpath(os.path.join(d, f), root)


def lines_of(text):
    parts = text.split('\n')
    return parts[:-1] if parts[-1] == '' else parts


def classify(name):
    cfg = BUILDS[name]
    root = os.path.join(ROOTS[cfg['dir']], name)
    if not os.path.isdir(root):
        raise SystemExit('%s: no such directory: %s' % (name, root))
    # Stage 1 published the Rattle sources as stage1_gate, recorded here as src_stage1_gate.
    renamed = cfg['arm'] == 'Rattle' and not os.path.isdir(os.path.join(root, 'src_stage1_gate'))
    sources, manifests, unknown = [], [], []
    for path in walk(root):
        rel = 'src_' + path if renamed and path.startswith('stage1_gate/') else path
        if first(cfg['docs'], rel):
            continue
        if first(MANIFEST, rel):
            with open(os.path.join(root, path), encoding='utf-8') as f:
                manifests.append({'file': rel, 'raw': len(lines_of(f.read()))})
            continue
        mode = next((mo for pat, mo in cfg['files'] if fnmatch.fnmatchcase(rel, pat)), None)
        if mode is None:
            unknown.append(rel)
            continue
        s = Source(os.path.join(root, path), rel, mode)
        s.cfg, s.found = cfg, set()
        sources.append(s)
    if unknown:
        raise SystemExit('%s: files without a rule: %s' % (name, unknown))

    for s in sources:
        kind, _, default = s.mode.partition(':')
        if kind in ('shim', 'test', 'proof', 'generated'):
            s.paint(0, len(s.text), PLAIN[kind])
        elif kind == 'spec':
            parse_items(s, dict(cfg, entry=[]), 0, len(s.mask), False)
            s.paint(0, len(s.text), S)
            s.spec_text = crate_paths(s.mask)
        elif kind in ('exec', 'verus', 'rt'):
            parse_items(s, cfg, 0, len(s.mask), False)
        elif kind == 'harness':
            harness(s)
        elif kind == 'lean':
            parse_lean(s, cfg, {'exec': E, 'spec': S, 'proof': P}[default])
        elif kind == 'antt':
            parse_antt(s, cfg, {'spec': S, 'proof': P}[default])

    for s in sources:
        if s.mode == 'harness':
            property_slice(s, sources)

    shared = []
    if cfg['arm'] == 'Lean 4':
        shared = lean_share(sources, cfg)
    elif cfg['arm'] == 'Rattle':
        shared = share(sources, ('type', 'const')) + antt_share(sources)
    elif cfg['arm'] == 'Rust + Verus':
        shared = share(sources, ('type', 'const'))
    elif cfg['arm'] == 'Rust + Kani':
        shared = share(sources, ('type', 'const', 'fn'))

    want = set(cfg.get('claims', [])) | set(cfg.get('theorem_fns', []))
    if cfg['arm'] in ('Rattle', 'Rust + Verus'):
        want |= set(cfg['entry'])
    missing = want - set().union(*(s.found for s in sources))
    if missing:
        raise SystemExit('%s: claims not found in the source: %s' % (name, sorted(missing)))

    out = []
    for s in sources:
        out.append((s, line_roles(s, cfg)))
    return cfg, out, manifests, shared


def line_roles(s, cfg):
    """[(headline bucket, variant bucket, net, wrapped, text)] for each line."""
    rows, pos = [], 0
    gen = [(re.compile(f), re.compile(l)) for rel, f, l in cfg.get('generated_lines', []) if rel == s.rel]
    gen_at = set()
    for f, l in gen:
        for d in re.finditer(r'^(?:pub )?(?:spec )?fn (\w+)', s.mask, re.M):
            if f.match(d.group(1)):
                b = s.mask.index('\n}', d.start())
                q = s.mask.rfind('\n', 0, d.start()) + 1
                while q < b:
                    e = s.mask.find('\n', q)
                    if l.match(s.mask[q:e]):
                        gen_at.add(q)
                    q = e + 1
    for rel, decl in cfg.get('generated_decls', []):
        if rel == s.rel:
            for d in s.decls:
                if d.name == decl:
                    s.paint(d.a, d.b, G)
    for line in lines_of(s.text):
        code = s.mask[pos:pos + len(line)]
        roles = {r for r, ch in zip(s.role[pos:pos + len(line)], code) if not ch.isspace()}
        net = bool(roles)
        if pos in gen_at or G in roles:
            head = var = G
        elif X in roles:
            head = var = X
        elif not roles:
            head = var = None
        else:
            head = min(roles, key=ORDER.get)
            head = P if head == C else head
            var = min((S if r == C else r for r in roles), key=ORDER.get)
        rows.append([head, var, net, math.ceil(len(line) / 100) if net else 0, line])
        pos += len(line) + 1
    votes = {}
    for r in rows:
        if r[2] and r[0] != Q:
            votes[r[0]] = votes.get(r[0], 0) + 1
    home = {'exec': E, 'rt': E, 'lean:exec': E, 'lean:spec': S, 'antt:spec': S}.get(s.mode, P)
    dominant = max(sorted(votes), key=votes.get) if votes and s.mode == 'verus' else home
    for r in rows:
        for k in (0, 1):
            if r[k] == Q:
                r[k] = dominant
    nxt = None
    for r in reversed(rows):                 # R10: comments and blanks look ahead
        if r[0] is None:
            r[0], r[1] = nxt or (dominant, dominant)
        else:
            nxt = (r[0], r[1])
    return rows


ZERO = ('raw', 'net', 'wrapped')


def add(acc, row, k):
    c = acc[row[k]]
    c['raw'] += 1
    c['net'] += row[2]
    c['wrapped'] += row[3]


def table():
    return {b: dict.fromkeys(ZERO, 0) for b in BUCKETS}


def plus(t, buckets):
    return {z: sum(t[b][z] for b in buckets) for z in ZERO}


FORMULA = {'rust': [E, T], 'unbounded': [S, T], 'bounded': [S, T, E]}


def wrapper_lines(cfg, classified):
    """Rattle only: executable lines of the framing and I/O wrapper."""
    t = dict.fromkeys(ZERO, 0)
    for s, rows in classified:
        if s.rel != cfg['wrapper']:
            continue
        keep = None
        if 'wrapper_fns' in cfg:
            keep = set()
            for d in s.decls:
                if d.name in cfg['wrapper_fns']:
                    keep |= set(range(s.text.count('\n', 0, d.a), s.text.count('\n', 0, d.b) + 1))
        for n, r in enumerate(rows):
            entry_sig = r[0] == S and re.match(r'\s*(?:pub )?fn ', r[4])
            if (r[0] == E or entry_sig) and (keep is None or n in keep):
                t['raw'] += 1
                t['net'] += r[2]
                t['wrapped'] += r[3]
    return t


def count_build(name):
    cfg, classified, manifests, shared = classify(name)
    total, variant, files = table(), table(), []
    for s, rows in classified:
        one = table()
        for r in rows:
            add(one, r, 0)
            add(total, r, 0)
            add(variant, r, 1)
        files.append({'file': s.rel, 'sha256': s.sha256, 'mode': s.mode,
                      'lines': len(rows),
                      'buckets': {b: v for b, v in one.items() if v['raw']}})
    assert sum(f['lines'] for f in files) == sum(v['raw'] for v in total.values())
    formula = FORMULA[cfg['situation']]
    res = {
        'arm': cfg['arm'], 'source_root': cfg['dir'] + name,
        'buckets': total, 'Total': plus(total, CORE4),
        'must_read_formula': ' + '.join(formula),
        'must_read': plus(total, formula),
        'variant_all_contracts': {
            'Specification': variant[S], 'Proof or harness': variant[P], 'Executable': variant[E],
            'must_read': plus(variant, formula)},
        'shared_declarations_counted_as_specification': shared,
        'exported_claims': sorted(set(cfg.get('claims', [])) | set(cfg.get('theorem_fns', [])) |
                                  set(cfg.get('entry', []))),
        'files': files, 'manifests_not_counted': manifests,
    }
    if cfg['arm'] == 'Rust':
        res['exported_claims'] = []
    if cfg['arm'] == 'Rattle':
        w = wrapper_lines(cfg, classified)
        res['wrapper_executable_lines'] = w
        res['must_read_if_wrapper_is_read'] = {z: res['must_read'][z] + w[z] for z in ZERO}
    if 'note' in cfg:
        res['note'] = cfg['note']
    return res, classified


def compare_build(name):
    """Recount one build and compare its complete entry with the archived result."""
    got = count_build(name)[0]
    with open(OUT, encoding='utf-8') as f:
        want = json.load(f)['builds'][name]
    rows = [(b, got['buckets'][b], want['buckets'][b]) for b in BUCKETS]
    rows.append(('Must-read', got['must_read'], want['must_read']))
    for label, g, w in rows:
        print('%-17s net %5d  raw %5d  wrapped %5d  %s' % (
            label, g['net'], g['raw'], g['wrapped'], 'same' if g == w else 'DIFFERENT'))
    same = json.dumps(got) == json.dumps(want)
    print('%s: %s' % (name, 'complete entry identical' if same else 'entry DIFFERENT'))
    return same


# --------------------------------------------------------------------------
# Stratified sample of 50 net lines
# --------------------------------------------------------------------------
SEED = 'rattle-stage3-section-6.3-sample-3'
# Labels given by reading each line in its context, before the script's label was
# shown. Key: build, file, line. The reviewer is the author of this script, so
# this is a self-check, not an independent audit.
REVIEWED = {
    'kani-astra:src/path.rs:71': E,
    'kani-astra:src/predicates.rs:197': S,
    'kani-astra:src/proofs.rs:345': P,
    'kani-neon:src/main.rs:21': T,
    'kani-neon:src/main.rs:62': T,
    'kani-neon:src/path_policy.rs:155': E,
    'kani-neon:src/spec_predicates.rs:72': S,
    'kani-neon:src/unicode_lower.rs:82': G,
    'kani-neon:tests/wrapper_tests.rs:98': X,
    'kani-opus:src/proofs_l3.rs:20': P,
    'lean4-astra:Gate/Wire.lean:30': S,
    'lean4-astra:Main.lean:21': T,
    'lean4-astra:Main.lean:8': T,
    'lean4-neon:Gate/Core/Aggregate.lean:59': E,
    'lean4-neon:Gate/Core/Lexer.lean:24': E,
    'lean4-neon:Gate/Proofs/L4.lean:336': S,
    'lean4-neon:Gate/Proofs/Utf8.lean:261': P,
    'lean4-neon:Gate/Proofs/Utf8.lean:318': P,
    'lean4-neon:Gate/Spec/Predicates.lean:714': S,
    'lean4-neon:Gate/UnicodeTable.lean:102': G,
    'lean4-neon:Main.lean:34': T,
    'lean4-neon:scripts/test_gate.py:177': X,
    'lean4-opus:Gate/Core.lean:69': E,
    'lean4-opus:Gate/Proof/Lex.lean:114': P,
    'rattle-astra:src_stage1_gate/specs/Lib.antt:192': S,
    'rattle-neon:src_stage1_gate/aggregate/specs/Lib.antt:28': S,
    'rattle-neon:src_stage1_gate/core_proto/proofs/Invariants.antt:54': P,
    'rattle-neon:src_stage1_gate/core_proto/specs/Lib.antt:221': S,
    'rattle-neon:src_stage1_gate/gate_filter/proofs/Lib.antt:239': P,
    'rattle-neon:src_stage1_gate/policy/src/lib.rt:212': E,
    'rattle-neon:src_stage1_gate/unicode/proofs/Lib.antt:6': P,
    'rattle-opus:src/tests/oracle.py:166': X,
    'rattle-opus:src_stage1_gate/path/src/lib.rt:163': E,
    'rattle-opus:src_stage1_gate/path/src/lib.rt:177': E,
    'rattle-opus:src_stage1_gate/text/src/table.rt:34': G,
    'rust-astra:src/command.rs:134': E,
    'rust-astra:src/main.rs:34': T,
    'rust-neon:src/lexer.rs:51': E,
    'rust-neon:src/main.rs:81': T,
    'rust-neon:tests/spec_tests.rs:890': X,
    'verus-astra:core/lib.rs:262': E,
    'verus-astra:tests.rs:58': X,
    'verus-neon:core/path_policy.rs:533': P,
    'verus-neon:core/spec_primitives.rs:189': S,
    'verus-neon:core/unicode_table.rs:835': G,
    'verus-neon:core/wire.rs:551': E,
    'verus-neon:shim/main.rs:62': T,
    'verus-opus:core/examples.rs:274': P,
    'verus-opus:core/lexer.rs:22': S,
    'verus-opus:shim/main.rs:10': T,
}


def digest(*parts):
    return hashlib.sha256('\x00'.join(map(str, parts)).encode()).hexdigest()


def draw(all_classified, size=50):
    strata = {}
    for name in BUILDS:
        for s, rows in all_classified[name]:
            for n, r in enumerate(rows, 1):
                if r[2]:
                    strata.setdefault((BUILDS[name]['arm'], r[0]), []).append((name, s.rel, n, r))
    keys = sorted(strata)
    for k in keys:
        strata[k].sort(key=lambda t: digest(SEED, t[0], t[1], t[2]))
    picked, depth = [], 0
    core = [k for k in keys if k[1] in CORE4]
    side = [k for k in keys if k[1] not in CORE4]
    for k in core + side:                    # one line for every stratum
        picked.append((k, strata[k][0]))
    while len(picked) < size:                # then further rounds over the four core buckets
        depth += 1
        for k in core:
            if len(picked) < size and depth < len(strata[k]):
                picked.append((k, strata[k][depth]))
    return picked[:size], {'%s / %s' % k: len(v) for k, v in strata.items()}


def sample_report(all_classified):
    picked, strata = draw(all_classified)
    rows, agree = [], 0
    for (arm, bucket), (name, rel, n, r) in picked:
        label = REVIEWED.get('%s:%s:%d' % (name, rel, n))
        agree += label == bucket
        rows.append({'build': name, 'file': rel, 'line': n, 'script_bucket': bucket,
                     'reviewed_bucket': label, 'agree': label == bucket, 'text': r[4].strip()[:160]})
    return {'size': len(rows), 'seed': SEED, 'agreements': agree,
            'disagreements': [x for x in rows if not x['agree']],
            'method': 'Net lines grouped by arm and bucket, ordered by SHA-256 of seed, build, file '
                      'and line. One line for every stratum, then further rounds over the four core '
                      'buckets. Labels were given by reading each line in context before the '
                      'script label was shown. The reviewer wrote this script: self-check, not an '
                      'independent audit. This is the third sample. The first gave 49 of 50 and led to '
                      'a correction of rule R10. The second gave 50 of 50. The third was drawn and '
                      'labelled afresh after the correction of rule R6. In addition, every net line '
                      'of the Kani harness files was read against the script label.',
            'strata_net_lines': strata, 'lines': rows}


# --------------------------------------------------------------------------
# Auditor figures
# --------------------------------------------------------------------------


def auditor_figures(name):
    with open(AUDITS + name + '/audit-metrics.json', encoding='utf-8') as f:
        a = json.load(f)
    if name == 'verus-opus':
        return a['lines']['must_read']['net'], None
    if name == 'verus-astra':
        return a['lines']['must_read']['net'], a['lines']['must_read_exported_contracts_only']['net']
    if name == 'verus-neon':
        return a['lines']['must_read']['net'], a['lines']['must_read_net_without_internal_contracts']
    if name == 'kani-opus':
        return a['reading']['must_read'][1], None
    if name == 'kani-astra':
        return a['reading_burden_net']['protocol_6_3_must_read'], None
    if name == 'kani-neon':
        return a['reading_burden_net']['audit']['must_read'], None
    if name == 'lean4-opus':
        return a['reading_burden']['must_read'][1], None
    if name == 'lean4-astra':
        return a['reading_burden']['must_read_net'], None
    return a['reading_burden_net']['must_read'], None


WHY = {
    'verus-opus': 'The auditor counted public proof statements and exported contracts, read here as every pub item: 57 net contract lines of public core functions, 63 of public lemmas and some constants of examples.rs. The common script counts only the contract of handle and the six registered theorems, and adds the core types that the model names. The audit has no line record, so this split is approximate.',
    'verus-astra': "The auditor's headline counts the contracts of all internal functions. The auditor's own exported-only figure is 4 lines from the common script.",
    'verus-neon': "The auditor's headline includes 289 net lines of internal contracts. The auditor's own exported-only figure is 4 lines from the common script.",
    'kani-opus': 'Two effects. Example tables (103 net lines) are Proof or harness, not Specification, and 16 lines of module declarations that only the verifier or the tests compile leave Executable. Guards, named predicates, expected values, constants and one helper of the asserted properties (24 lines) become Specification.',
    'kani-astra': "Example tables (95 net lines) and the compile-time evaluation of the examples (50) are Proof or harness, not Specification. The auditor's count already held most named predicates. The guards of the asserted properties add 4 lines.",
    'kani-neon': 'Guards, named predicates, expected values, frame decoding and three helpers of the asserted properties (86 net lines) become Specification. The auditor had counted them as harness. The lookup function with range rules (231 net lines) is dual-role code, as the auditor ruled.',
    'lean4-opus': 'The auditor counted 30 net lines of witness and validation statements, 9 lines of build manifests and 2 namespace lines. None of the statements is registered for L2, L3 or L4.',
    'lean4-astra': 'Two import lines of model files. Otherwise identical.',
    'lean4-neon': 'The auditor counted 92 net lines of evaluated examples. The common script leaves them out, but adds 148 net lines of core functions that the exported I1, I2 and I3 statements name (caps check, canonicaliser, decoder, encoders), and moves 10 import and namespace lines.',
}


def main():
    ap = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    ap.add_argument('--stage1-arms', '--stage1-dir', metavar='DIR', default=ROOTS[S1], help='default: %(default)s')
    ap.add_argument('--stage3-arms', '--stage3-dir', metavar='DIR', default=ROOTS[S3], help='default: %(default)s')
    ap.add_argument('--build', metavar='BUILD', nargs='+', choices=sorted(BUILDS),
                    help='recount these builds and compare them with the archived result')
    ap.add_argument('--out', default=OUT)
    ap.add_argument('--check', metavar='FILE', nargs='?', const=OUT,
                    help='compare with FILE (default: %(const)s), write nothing')
    ap.add_argument('--sample-blind', action='store_true', help='print the sample without labels')
    ap.add_argument('--explain', metavar='BUILD', help='print every net line of BUILD with its bucket')
    args = ap.parse_args()
    ROOTS.update({S1: args.stage1_arms, S3: args.stage3_arms})
    if args.build:
        sys.exit(not all([compare_build(name) for name in args.build]))
    if args.explain:
        for s, rows in classify(args.explain)[1]:
            for n, r in enumerate(rows, 1):
                if r[2]:
                    print('%-8.8s %s:%d: %s' % (r[0], s.rel, n, r[4][:150]))
        return
    builds, classified = {}, {}
    for name in BUILDS:
        builds[name], classified[name] = count_build(name)
    if args.sample_blind:
        for (arm, bucket), (name, rel, n, r) in sorted(
                draw(classified)[0], key=lambda t: digest('order', t[1][0], t[1][1], t[1][2])):
            print('%s:%s:%d' % (name, rel, n))
        return
    arms = {}
    for name, b in builds.items():
        a = arms.setdefault(b['arm'], {'builds': [], 'must_read_formula': b['must_read_formula']})
        a['builds'].append(name)
    for a in arms.values():
        for z in ZERO:
            v = [builds[n]['must_read'][z] for n in a['builds']]
            a['must_read_%s_range' % z] = [min(v), max(v)]
    deltas = {}
    for name in BUILDS:
        if builds[name]['source_root'].startswith(S3):
            aud, exported = auditor_figures(name)
            got = builds[name]['must_read']['net']
            deltas[name] = {'auditor_net': aud, 'common_script_net': got, 'delta': got - aud,
                            'auditor_net_exported_contracts_only': exported,
                            'common_script_net_all_contracts':
                                builds[name]['variant_all_contracts']['must_read']['net'],
                            'why': WHY.get(name)}
    doc = {
        'title': 'Common reading-burden recount, protocol sections 6.1 to 6.3',
        'script': 'scripts/count_lines_63.py',
        'rules': [' '.join(r.split()) for r in re.findall(
            r'^(R\d+ .*?)(?=^R\d+ |\Z)', __doc__, re.M | re.S)],
        'prose_lines_shown_once': 564,
        'arms': arms, 'builds': builds, 'auditor_comparison': deltas,
        'sample_check': sample_report(classified),
    }
    text = json.dumps(doc, indent=1, ensure_ascii=False) + '\n'
    if args.check:
        with open(args.check, encoding='utf-8') as f:
            same = f.read() == text
        print('identical' if same else 'DIFFERENT')
        sys.exit(not same)
    with open(args.out, 'w', encoding='utf-8') as f:
        f.write(text)
    print('%-13s %6s %6s %6s %6s %6s %6s %6s | %6s %6s %6s | %s' % (
        'net', 'exec', 'spec', 'proof', 'shim', 'total', 'tests', 'gen', 'must', 'raw', 'wrap', 'allC'))
    for name, b in builds.items():
        t = b['buckets']
        print('%-13s %6d %6d %6d %6d %6d %6d %6d | %6d %6d %6d | %d' % (
            (name,) + tuple(t[k]['net'] for k in CORE4) + (b['Total']['net'], t[X]['net'], t[G]['net'],
             b['must_read']['net'], b['must_read']['raw'], b['must_read']['wrapped'],
             b['variant_all_contracts']['must_read']['net'])))
    s = doc['sample_check']
    print('sample: %d of %d labels agree' % (s['agreements'], s['size']))


if __name__ == '__main__':
    main()
