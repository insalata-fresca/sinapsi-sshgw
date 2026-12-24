"""Plants one bug at a time in a scratch copy and records whether the delivered tests notice."""
import shutil, subprocess, re
M = [
 ('core/text.blood', 'code >= 0x09 && code <= 0x0D', 'code >= 0x09 && code <= 0x0C'),
 ('core/text.blood', 'width == 3 { 0x800 }', 'width == 3 { 0x400 }'),
 ('core/text.blood', 'code < least || code > 0x10FFFF || is_surrogate(code)', 'code < least || code > 0x10FFFF'),
 ('core/text.blood', 'for _ in 0..11 {', 'for _ in 0..10 {'),
 ('core/text.blood', 'key.push(lower(c.code.to_u16()))', 'key.push(c.code.to_u16())'),
 ('core/glob.blood', 'once | ((once & wild) << 1)', 'once'),
 ('core/glob.blood', 'if unit != LINE_FEED { stay |= g.double[word] }', 'stay |= g.double[word]'),
 ('core/glob.blood', '                step |= g.single[word]\n', '                step |= 0\n'),
 ('core/glob.blood', 'if unit == LINE_FEED && at + 1 == key.len()', 'if unit == LINE_FEED && at + 1 >= key.len() && false'),
 ('core/glob.blood', 'carry = (ahead | (next & wild)) >> 63', 'carry = ahead >> 63'),
 ('core/path.blood', 'protected: protects(policy, key) || protects(policy, raw_key),', 'protected: protects(policy, key),'),
 ('core/path.blood', 'if f.protected { return .DenyProtected }\n    if f.allowlist_mode {', 'if f.allowlist_mode {\n        if f.allowed && f.protected { return .Allow }\n    }\n    if f.protected { return .DenyProtected }\n    if f.allowlist_mode {'),
 ('core/path.blood', '(f.globally_denied || f.denied) && !f.overridden', '(f.globally_denied && !f.overridden || f.denied)'),
 ('core/path.blood', 'if out.is_empty() { return .None }\n', 'if out.is_empty() { continue }\n'),
 ('core/path.blood', "b is '*' | '?' | '[' | ']'", "b is '*' | '?' | '['"),
 ('core/path.blood', "b < 0x20 || b > 0x7E", "b < 0x20 || b > 0x7F"),
 ('core/lex.blood', "c[i - 1] == '=')", "c[i - 1] == ':')"),
 ('core/lex.blood', 'if s.quoted { return .Err(.Redirect) }\n', ''),
 ('core/lex.blood', "at < c.len() && c[at] is ' ' | '\\t' | '|'", "at < c.len() && c[at] is ' ' | '\\t' | '|' | ';'"),
 ('core/lex.blood', 's.done.text.truncate(start)', 's.done.text.truncate(s.done.text.len())'),
 ('core/lex.blood', 'if expands { return .Err(.PathExpansion) }\n', ''),
 ('core/lex.blood', "if c[i + 1] == '\\\\' { resume = i + 2 }", ""),
 ('core/verdict.blood', "raw_secret_hit || fault is .PathExpansion", "raw_secret_hit"),
 ('core/verdict.blood', "return denied(.SecretPath, .Aggregated, .Some(k)),", "if !(v.decision is .Deny) { return denied(.SecretPath, .Aggregated, .Some(k)) },"),
 ('core/verdict.blood', "classes[k] is .WriteIrreversible || v.tier is .WriteIrreversible", "classes[k] is .WriteIrreversible"),
 ('core/verdict.blood', "if classes.len() != p.stages() { return .ClassCountMismatch }", "if classes.len() < p.stages() { return .ClassCountMismatch }"),
 ('core/verdict.blood', "MAX_TOKENS: u64 = 512", "MAX_TOKENS: u64 = 513"),
 ('core/gate.blood', "if flag > 1 { return .None }", ""),
 ('core/gate.blood', "MAX_PATH: u64 = 4_096", "MAX_PATH: u64 = 4_097"),
 ('core/gate.blood', "q.global_allow_override.len() + q.allow.len()", "q.allow.len()"),
 ('core/gate.blood', "if r.is_empty() { .Some(command) } else { .None }", ".Some(command)"),
 ('shim/main.blood', "length == 0 || length > MAX_BODY", "length > MAX_BODY"),
 ('shim/main.blood', "length == 0 || length > MAX_BODY", "length == 0 || length > MAX_BODY + 1"),
 ('shim/main.blood', "if pending.is_empty() { EXIT_CLEAN } else { EXIT_BROKEN }", "EXIT_CLEAN"),
 ('shim/main.blood', "at = start + length", "at = start + length + (if length == 1 { 1 } else { 0 })"),
]
D = '/tmp/mut'
shutil.rmtree(D, ignore_errors=True)
shutil.copytree('/work', D, ignore=shutil.ignore_patterns('checkpoints', 'out', 'devtools'))
import sys
caught = 0
if len(sys.argv) > 1: M = [M[int(i)] for i in sys.argv[1:]]
for f, a, b in M:
    src = open('/work/' + f).read()
    assert src.count(a) == 1, (f, a, src.count(a))
    open(f'{D}/{f}', 'w').write(src.replace(a, b))
    r = subprocess.run(['blood', 'test', f.split('/')[0]], cwd=D, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    open(f'{D}/{f}', 'w').write(src)
    m = re.search(r'passed=(\d+) failed=(\d+).*?refused=(\d+)', r.stdout)
    traps = sorted(set(re.findall(r'(ensures_violation|requires_violation|integer_overflow|bounds_check)', r.stdout)))
    ok = bool(m) and int(m.group(2)) > 0
    caught += ok
    print('caught  ' if ok else 'SURVIVED' if m and m.group(3) == '0' and r.returncode == 0 else 'NOBUILD ', f, '|', b.strip()[:70].replace('\n', ' ') or '(deleted) ' + a[:50], '| failed', m and m.group(2), traps, '' if ok else r.stdout[:600], flush=True)
print('caught', caught, 'of', len(M))
