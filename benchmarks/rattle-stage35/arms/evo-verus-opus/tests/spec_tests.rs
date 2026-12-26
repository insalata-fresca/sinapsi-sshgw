// Tests of the finished executable through its wire protocol. Usage: spec_tests <gate> <table.tsv> [fuzz cases]
// 1. every example of sections 4, 5.3, 6.2, 6.4; 2. decoding, caps, precedence; 3. framing and exit codes;
// 4. LOWER for all 63,488 non-surrogate BMP units against the table file; 5. random comparison with a naive oracle
// that uses std for UTF-8, UTF-16 and white space; 6. worst-case timing.
use std::collections::HashMap;
use std::io::{Read, Write};
use std::process::{Command, Stdio};
use std::time::Instant;

type B = Vec<u8>;
type L = Vec<B>;

fn be16(n: usize) -> B { vec![(n >> 8) as u8, n as u8] }
fn bytes(b: &[u8]) -> B { let mut v = be16(b.len()); v.extend(b); v }
fn list(l: &[B]) -> B { let mut v = be16(l.len()); for x in l { v.extend(bytes(x)); } v }
fn l(xs: &[&str]) -> L { xs.iter().map(|x| x.as_bytes().to_vec()).collect() }

#[derive(Clone, Default, Debug)]
struct Pol { protected: L, safe: L, gdeny: L, gover: L, allow: L, deny: L }
fn path_req(p: &[u8], q: &Pol) -> B {
    let mut v = vec![1]; v.extend(bytes(p));
    for x in [&q.protected, &q.safe, &q.gdeny, &q.gover, &q.allow, &q.deny] { v.extend(list(x)); }
    v
}
fn lex_req(c: &[u8]) -> B { let mut v = vec![2]; v.extend(bytes(c)); v }
fn agg_req(c: &[u8], raw: u8, cls: &[u8]) -> B { let mut v = vec![3]; v.extend(bytes(c)); v.push(raw); v.extend(bytes(cls)); v }

struct Run { out: B, code: Option<i32>, err: B }
fn run(gate: &str, input: B) -> Run {
    let mut c = Command::new(gate).stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped()).spawn().unwrap();
    let mut si = c.stdin.take().unwrap();
    let t = std::thread::spawn(move || { let _ = si.write_all(&input); });
    let (mut out, mut err) = (vec![], vec![]);
    c.stdout.take().unwrap().read_to_end(&mut out).unwrap();
    c.stderr.take().unwrap().read_to_end(&mut err).unwrap();
    t.join().unwrap();
    Run { out, code: c.wait().unwrap().code(), err }
}
fn frame(b: &[u8]) -> B { let mut v = (b.len() as u32).to_be_bytes().to_vec(); v.extend(b); v }
fn split(mut o: &[u8]) -> Vec<B> {
    let mut r = vec![];
    while !o.is_empty() { let n = u32::from_be_bytes(o[..4].try_into().unwrap()) as usize; r.push(o[4..4 + n].to_vec()); o = &o[4 + n..]; }
    r
}
fn ask(gate: &str, reqs: &[B]) -> Vec<B> {
    let r = run(gate, reqs.iter().flat_map(|b| frame(b)).collect());
    assert_eq!(r.code, Some(0)); assert!(r.err.is_empty());
    let v = split(&r.out); assert_eq!(v.len(), reqs.len()); v
}

struct T { n: usize, bad: usize }
impl T {
    fn eq(&mut self, what: &str, got: &[u8], want: &[u8]) {
        self.n += 1;
        if got != want { self.bad += 1; if self.bad < 20 { println!("FAIL {what}: got {got:x?} want {want:x?}"); } }
    }
}
fn path_resp(v: u8, c: &[u8]) -> B { let mut r = vec![0, v]; r.extend(bytes(c)); r }
fn lexed(segs: &[&[&[u8]]]) -> B {
    let mut r = vec![0, 0, 0]; r.extend(be16(segs.len()));
    for s in segs { r.extend(be16(s.len())); for t in *s { r.extend(bytes(t)); } } r
}

// ---------------------------------------------------------------- naive oracle, written from the prose

struct Oracle { lower: HashMap<u16, u16> }
impl Oracle {
    fn key(&self, s: &[u8]) -> Vec<u16> {
        std::str::from_utf8(s).unwrap().encode_utf16().map(|u| *self.lower.get(&u).unwrap_or(&u)).collect()
    }
    fn lang(g: &[u16], k: &[u16]) -> bool { // front-to-back backtracking with memo
        fn go(g: &[u16], k: &[u16], i: usize, j: usize, memo: &mut HashMap<(usize, usize), bool>) -> bool {
            if i == g.len() { return j == k.len(); }
            if let Some(&r) = memo.get(&(i, j)) { return r; }
            let r = if g[i] == 42 {
                let (w, stop) = if i + 1 < g.len() && g[i + 1] == 42 { (2, 10) } else { (1, 47) };
                go(g, k, i + w, j, memo) || (j < k.len() && k[j] != stop && go(g, k, i, j + 1, memo))
            } else { j < k.len() && (if g[i] == 63 { k[j] != 47 } else { k[j] == g[i] }) && go(g, k, i + 1, j + 1, memo) };
            memo.insert((i, j), r); r
        }
        go(g, k, 0, 0, &mut HashMap::new())
    }
    fn matches(&self, g: &[u8], s: &[u8]) -> bool {
        let (g, k) = (self.key(g), self.key(s));
        let mut alts = vec![&g[..]]; // D1: `U/**` with a nonempty U also accepts what U accepts
        if let Some(u) = g.strip_suffix(&[47, 42, 42]) { if !u.is_empty() { alts.push(u); } }
        alts.iter().any(|g| Self::lang(g, &k) || (k.last() == Some(&10) && Self::lang(g, &k[..k.len() - 1])))
    }
    fn any(&self, l: &L, s: &[u8]) -> bool { l.iter().any(|g| self.matches(g, s)) }
    fn prot(&self, q: &Pol, s: &[u8]) -> bool {
        let k = self.key(s);
        !q.safe.iter().any(|e| e.iter().map(|&b| b as u16).collect::<Vec<_>>() == k) && self.any(&q.protected, s)
    }
    fn path(&self, p: &[u8], q: &Pol) -> B {
        let globs = [&q.protected, &q.gdeny, &q.gover, &q.allow, &q.deny];
        if p.len() > 4096 || q.safe.len() > 32 || globs.iter().map(|x| x.len()).sum::<usize>() > 256
            || globs.iter().any(|x| x.iter().any(|g| g.len() > 256)) || q.safe.iter().any(|g| g.len() > 256) { return vec![3]; }
        if globs.iter().any(|x| x.iter().any(|g| std::str::from_utf8(g).is_err()))
            || q.safe.iter().any(|e| e.iter().any(|b| !(0x20..=0x7e).contains(b) || b.is_ascii_uppercase())) { return vec![4]; }
        if p.first() != Some(&b'/') { return path_resp(1, b""); }
        if std::str::from_utf8(p).is_err() { return path_resp(2, b""); }
        if p.iter().any(|b| b"*?[]".contains(b)) { return path_resp(3, b""); }
        let mut st: Vec<&[u8]> = vec![];
        for s in p.split(|&b| b == b'/') {
            match s { b"" | b"." => {} b".." => if st.pop().is_none() { return path_resp(4, b""); }, _ => st.push(s) }
        }
        let mut c = b"/".to_vec(); c.extend(st.join(&b'/'));
        let v = if self.prot(q, &c) || self.prot(q, p) { 5 }
            else if self.any(&q.deny, &c) { if q.allow.is_empty() { 8 } else { 7 } }
            else if self.any(&q.gdeny, &c) && !self.any(&q.gover, &c) { 8 }
            else if !q.allow.is_empty() && !self.any(&q.allow, &c) { 6 } else { 0 };
        path_resp(v, &c)
    }
}
fn redir(c: &[u8], s: usize, fd: bool) -> Option<usize> {
    let rest = &c[s + 1..];
    let ok = |j: usize| if j == c.len() || matches!(c[j], b' ' | b'\t' | b'|') { Some(j) } else { None };
    if rest.first() == Some(&b'&') {
        let d = rest[1..].iter().take_while(|b| b.is_ascii_digit()).count();
        return if fd && d > 0 { ok(s + 2 + d) } else { None };
    }
    let mut k = if rest.first() == Some(&b'>') { 1 } else { 0 };
    k += rest[k..].iter().take_while(|&&b| b == b' ' || b == b'\t').count();
    if rest[k..].starts_with(b"/dev/null") { ok(s + 1 + k + 9) } else { None }
}
fn ctl(b: u8) -> bool { b.is_ascii_control() && !b"\t\n\r".contains(&b) } // D3
fn lex(c: &[u8]) -> Result<Vec<L>, (u8, u8)> {
    let (mut segs, mut seg, mut tok): (Vec<L>, L, Option<B>) = (vec![], vec![], None);
    let (mut quoted, mut expand, mut i) = (false, false, 0);
    while i < c.len() {
        let b = c[i];
        match b {
            _ if ctl(b) => return Err((12, b)),
            b'\'' => {
                if let Some(&x) = c[i + 1..].iter().take_while(|&&x| x != b'\'').find(|&&x| ctl(x)) { return Err((12, x)); }
                let e = c[i + 1..].iter().position(|&x| x == b'\'').ok_or((9, 0))?;
                tok.get_or_insert_with(Vec::new).extend(&c[i + 1..i + 1 + e]); quoted = true; i += e + 2;
            }
            b'"' => {
                let t = tok.get_or_insert_with(Vec::new); quoted = true; i += 1;
                loop {
                    match c.get(i) {
                        None => return Err((9, 0)),
                        Some(&x) if ctl(x) => return Err((12, x)),
                        Some(b'"') => { i += 1; break; }
                        Some(b'\\') if c.get(i + 1) == Some(&b'"') => return Err((1, 0)),
                        Some(b'\\') if c.get(i + 1) == Some(&b'\\') => { t.push(b'\\'); i += 2; }
                        Some(&x) if x == b'$' || x == b'`' => return Err((2, x)),
                        Some(&x) => { t.push(x); i += 1; }
                    }
                }
            }
            b' ' | b'\t' => { seg.extend(tok.take()); quoted = false; i += 1; }
            b'&' => {
                if c.get(i + 1) != Some(&b'>') { return Err((3, 0)); }
                let j = redir(c, i + 1, false).ok_or((3, 0))?; seg.extend(tok.take()); quoted = false; i = j;
            }
            b';' => return Err((4, 0)),
            b'|' => { seg.extend(tok.take()); quoted = false; if seg.is_empty() { return Err((5, 0)); } segs.push(std::mem::take(&mut seg)); i += 1; }
            b'>' => {
                if quoted || tok.iter().flatten().any(|x| !x.is_ascii_digit()) { return Err((6, 0)); }
                i = redir(c, i, true).ok_or((6, 0))?; tok = None;
            }
            b'#' if tok.is_none() => return Err((7, 0)),
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r' => return Err((8, b)),
            _ => {
                if b"*?[".contains(&b) || (b == b'~' && (tok.is_none() || c[i - 1] == b'=')) { expand = true; }
                tok.get_or_insert_with(Vec::new).push(b); i += 1;
            }
        }
    }
    seg.extend(tok.take());
    if !seg.is_empty() { segs.push(seg); } else if !segs.is_empty() { return Err((10, 0)); }
    if expand { return Err((11, 0)); }
    Ok(segs)
}
fn over(s: &[L]) -> bool { s.len() > 64 || s.iter().map(|x| x.len()).sum::<usize>() > 512 }
fn o_lex(c: &[u8]) -> B {
    if c.len() > 24576 { return vec![3]; }
    match lex(c) {
        Err((e, d)) => vec![0, e, d],
        Ok(s) if over(&s) => vec![3],
        Ok(s) => { let mut r = vec![0, 0, 0]; r.extend(be16(s.len())); for x in &s { r.extend(list(x)); } r }
    }
}
fn o_agg(c: &[u8], raw: u8, cls: &[u8]) -> B { // D4: the final rule on every OK return
    let mut r = o_steps(c, raw, cls);
    if raw == 1 && r[0] == 0 {
        let d = if r[4] == 0 { cls.iter().position(|&x| x == 5).unwrap_or(0xffff) } else { 0xffff };
        r = vec![0, 0, 3, 1, r[4], r[5]]; r.extend(be16(d));
    }
    r
}
fn o_steps(c: &[u8], raw: u8, cls: &[u8]) -> B {
    if raw > 1 || cls.iter().any(|&x| x > 5) { return vec![1]; }
    if c.len() > 24576 || cls.len() > 64 { return vec![3]; }
    let v = |d: u8, t: u8, k: u8, ca: u8, l: u8, i: usize| { let mut r = vec![0, d, t, k, ca, l]; r.extend(be16(i)); r };
    let Ok(s) = std::str::from_utf8(c) else { return v(0, 3, 2, 1, 0, 0xffff) };
    if s.chars().all(char::is_whitespace) { return v(0, 3, 2, 2, 0, 0xffff); }
    let segs = match lex(c) {
        Err((e, _)) => return v(0, 3, if e == 11 || raw == 1 { 1 } else { 2 }, 3, e, 0xffff),
        Ok(s) => s,
    };
    if segs.is_empty() { return v(0, 3, 2, 4, 0, 0xffff); }
    if over(&segs) { return vec![3]; }
    if cls.len() != segs.len() { return vec![5]; }
    if let Some(k) = cls.iter().position(|&x| x == 5) { return v(0, 3, 1, 0, 0, k); }
    if let Some(k) = cls.iter().position(|&x| x == 3 || x == 4) { return v(0, 3, 2, 0, 0, k); }
    match cls.iter().rposition(|&x| x != 0) {
        Some(k) => v(1, *cls.iter().max().unwrap(), 0, 0, 0, k),
        None => v(2, 0, 0, 0, 0, 0xffff),
    }
}

struct Rng(u64);
impl Rng {
    fn n(&mut self, n: usize) -> usize { self.0 ^= self.0 << 13; self.0 ^= self.0 >> 7; self.0 ^= self.0 << 17; (self.0 >> 11) as usize % n }
    fn mix(&mut self, parts: &[&[u8]], max: usize) -> B { let k = self.n(max + 1); (0..k).flat_map(|_| parts[self.n(parts.len())].to_vec()).collect() }
}

fn main() {
    let a: Vec<String> = std::env::args().collect();
    let (gate, cases) = (a[1].as_str(), a.get(3).map_or(200000, |x| x.parse().unwrap()));
    let tsv = std::fs::read_to_string(&a[2]).unwrap();
    let lower: HashMap<u16, u16> = tsv.lines().map(|r| { let (x, y) = r.split_once('\t').unwrap(); (u16::from_str_radix(x, 16).unwrap(), u16::from_str_radix(y, 16).unwrap()) }).collect();
    assert_eq!(lower.len(), 1172);
    let o = Oracle { lower };
    let mut t = T { n: 0, bad: 0 };

    // ---- section 4, through `allow` lists (0 = match, 6 = no match)
    let g4: &[(&str, &[u8], bool)] = &[
        ("/demo/**", b"/demo/a\nb", false), ("/demo/*", b"/demo/a\nb", true), ("/demo/**", b"/demo/a\n", true),
        ("/demo/**", b"/demo/a\n\n", false), ("**/x", b"/x", true), ("/demo/?", b"/demo/\xF0\x9F\x98\x80", false),
        ("/demo/??", b"/demo/\xF0\x9F\x98\x80", true), ("**/*.key", b"/demo/a.\xE2\x84\xAAey", true),
        ("/i", b"/\xC4\xB0", false), ("/DEMO/A", b"/demo/a", true), ("/***", b"/a/b", true), ("/[a]", b"/a", false),
        ("", b"/", false), ("/", b"/\n", true), ("/", b"/\n\n", false), ("/\u{10400}", b"/\xF0\x90\x90\xA8", false),
    ];
    for (g, p, m) in g4 {
        let q = Pol { allow: l(&[g]), ..Default::default() };
        t.eq(&format!("glob {g} {p:?}"), &ask(gate, &[path_req(p, &q)])[0], &path_resp(if *m { 0 } else { 6 }, p));
    }
    // `/demo/` as raw spelling: `protected` sees it, the canonical form is `/demo`.
    let q = Pol { protected: l(&["/demo/*"]), ..Default::default() };
    t.eq("glob /demo/* on /demo/", &ask(gate, &[path_req(b"/demo/", &q)])[0], &path_resp(5, b"/demo"));

    // ---- section 5.3
    let base = Pol { protected: l(&["/demo/dev/**", "**/.demo-keys/**"]), safe: l(&["/demo/dev/null"]), gdeny: l(&["**/secrets/**"]),
        gover: l(&["**/app/**/*.conf"]), allow: vec![], deny: l(&["/demo/private/**"]) };
    let e53: &[(&[u8], u8, &[u8])] = &[
        (b"/demo/dev/null", 0, b"/demo/dev/null"), (b"/DEMO/DEV/NULL", 0, b"/DEMO/DEV/NULL"), (b"/demo/dev/null/", 5, b"/demo/dev/null"),
        (b"/demo/dev/./null", 5, b"/demo/dev/null"), (b"/demo/dev/null\n", 5, b"/demo/dev/null\n"), (b"/demo/x/../.demo-keys/../ok", 5, b"/demo/ok"),
        (b"/demo/secrets/token.txt", 8, b"/demo/secrets/token.txt"), (b"/demo/secrets/app/a/b.conf", 0, b"/demo/secrets/app/a/b.conf"),
        (b"/a//b/./c/", 0, b"/a/b/c"), (b"/a/..", 0, b"/"), (b"/..", 4, b""), (b"demo", 1, b""), (b"\xFF", 1, b""), (b"/x\xFF", 2, b""), (b"/a]", 3, b""), (b"/a[", 3, b""), (b"/a*", 3, b""), (b"/a?", 3, b""), (b"/a{b}", 0, b"/a{b}"), (b"/{", 0, b"/{"), (b"/}", 0, b"/}"), (b"", 1, b""),
    ];
    for (p, v, c) in e53 { t.eq(&format!("path {p:?}"), &ask(gate, &[path_req(p, &base)])[0], &path_resp(*v, c)); }
    let al = Pol { allow: l(&["/demo/**"]), ..base.clone() };
    for (p, v) in [("/demo/secrets/token.txt", 8), ("/demo/secrets/app/a/b.conf", 0), ("/demo/private/x", 7), ("/other", 6), ("/demo/dev/tty", 5)] {
        t.eq(p, &ask(gate, &[path_req(p.as_bytes(), &al)])[0], &path_resp(v, p.as_bytes()));
    }

    // ---- step D1
    let one = |k: &str, g: &str| { let (g, mut q) = (l(&[g]), Pol::default()); match k { "protected" => q.protected = g, "allow" => q.allow = g, "deny" => q.deny = g, _ => q.gdeny = g }; q };
    let d1: &[(&str, &str, &[u8], u8, &[u8])] = &[
        ("protected", "/demo/**", b"/demo", 5, b"/demo"), ("protected", "/demo/**", b"/demo/", 5, b"/demo"), ("protected", "/D?mo/**", b"/demo\n", 5, b"/demo\n"),
        ("protected", "/demo/**", b"/demo\n\n", 0, b"/demo\n\n"), ("protected", "/demo/**", b"/demo/a\nb", 0, b"/demo/a\nb"), ("protected", "/demo/**/**", b"/demo", 0, b"/demo"),
        ("protected", "/demo/***", b"/demo", 0, b"/demo"), ("protected", "/demo/**", b"/a/../demo", 5, b"/demo"), ("allow", "/demo/**", b"/demo", 0, b"/demo"), ("gdeny", "/demo/**", b"/demo", 8, b"/demo"),
        ("protected", "/demo/****", b"/demo", 0, b"/demo"), ("protected", "/demo/**", b"/demox", 0, b"/demox"), ("protected", "/demo/**", b"/dem", 0, b"/dem"), ("deny", "/demo/**", b"/demo", 8, b"/demo"),
        ("protected", "/**/**", b"/", 5, b"/"), ("protected", "/a/*/**", b"/a/b", 5, b"/a/b"), ("protected", "/demo/**/", b"/demo", 0, b"/demo"),
    ];
    for (k, g, p, v, c) in d1 { t.eq(&format!("D1 {k} {g} {p:?}"), &ask(gate, &[path_req(p, &one(k, g))])[0], &path_resp(*v, c)); }
    t.eq("D1 safe", &ask(gate, &[path_req(b"/demo/", &Pol { safe: l(&["/demo"]), ..one("protected", "/demo/**") })])[0], &path_resp(5, b"/demo"));

    // ---- step D2: globalDeny, globalAllowOverride, allow, deny
    let d2: &[(&[&str], &[&str], &[&str], &[&str], u8)] = &[
        (&["/demo"], &[], &["/demo"], &[], 8), (&["/demo/**"], &[], &["/x"], &[], 8), (&["/demo"], &[], &["/demo"], &["/demo"], 7), (&["/demo/**"], &["/demo"], &["/x"], &[], 6),
        (&["/demo/**"], &["/demo/**"], &["/demo/**"], &[], 0), (&["/demo"], &["/demo"], &["/demo"], &["/demo"], 7), (&[], &["/demo"], &[], &["/demo"], 8),
        (&["/x"], &["/demo"], &["/x"], &[], 6), (&["/demo"], &["/x"], &["/demo"], &[], 8),
        // step D5
        (&["/demo/**"], &["/demo/**"], &[], &["/demo/**"], 8), (&[], &["/demo/**"], &["/x"], &["/demo/**"], 7), (&["/demo/**"], &[], &["/demo/**"], &["/demo/**"], 7),
        (&["/demo/**"], &["/demo"], &["/demo/**"], &[], 0), (&["/demo"], &["/demo"], &[], &[], 0), (&["/demo"], &[], &["/x"], &["/demo"], 7),
    ];
    for (g, o, a, d, v) in d2 { t.eq(&format!("D2 {g:?} {o:?} {a:?} {d:?}"), &ask(gate, &[path_req(b"/demo", &Pol { gdeny: l(g), gover: l(o), allow: l(a), deny: l(d), ..Default::default() })])[0], &path_resp(*v, b"/demo")); }

    t.eq("D5 protected", &ask(gate, &[path_req(b"/demo", &Pol { protected: l(&["/demo/**"]), deny: l(&["/demo/**"]), gover: l(&["/demo/**"]), allow: l(&["/demo/**"]), ..Default::default() })])[0], &path_resp(5, b"/demo"));

    // ---- section 6.2
    let ok: &[(&[u8], &[&[&[u8]]])] = &[
        (b"a \"\\\\\" b", &[&[b"a", b"\\", b"b"]]), (b"a\"\\q\"", &[&[b"a\\q"]]), (b"a\"b\"c '' d", &[&[b"abc", b"", b"d"]]), (b"\"\"#", &[&[b"#"]]),
        (b"a#b", &[&[b"a#b"]]), (b"cat f 2>/dev/null | wc", &[&[b"cat", b"f"], &[b"wc"]]), (b"a >\t/dev/null", &[&[b"a"]]), (b"a >>/dev/null|b", &[&[b"a"], &[b"b"]]),
        (b"a >&2", &[&[b"a"]]), (b"a &>/dev/null", &[&[b"a"]]), (b"'x'~", &[&[b"x~"]]), (b"ls \xFF\xFE", &[&[b"ls", b"\xFF\xFE"]]), (b"a\tb", &[&[b"a", b"b"]]), (b"'a\nb\r\t'", &[&[b"a\nb\r\t"]]),
        (b"", &[]), (b"2>/dev/null", &[]),
    ];
    for (c, s) in ok { t.eq(&format!("lex {c:?}"), &ask(gate, &[lex_req(c)])[0], &lexed(s)); }
    let er: &[(&[u8], u8, u8)] = &[
        (b"a\"\\$\"", 2, b'$'), (b"#a", 7, 0), (b"a &>&1", 3, 0), (b"a x>/dev/null", 6, 0), (b"\"a\">/dev/null", 6, 0), (b"a 1>2", 6, 0), (b"a >/dev/null;", 6, 0),
        (b"a||b", 5, 0), (b"| a", 5, 0), (b"a |", 10, 0), (b"ls * ;", 4, 0), (b"ls *|", 10, 0), (b"ls ~", 11, 0), (b"a=~", 11, 0),
        (b"\"\\\"", 1, 0), (b"\"`\"", 2, b'`'), (b"a\rb", 8, 13), (b"a 'b", 9, 0), (b"a >", 6, 0), (b"a >/dev/nul", 6, 0), (b"a >&", 6, 0), (b"a\x00b", 12, 0), (b"'a\x1Fb'", 12, 0x1F), (b"\"a\x7F\"", 12, 0x7F), (b"*\"\x01", 12, 1), (b"\"\\\x7F\"", 12, 0x7F), (b"\"\\\"\x00", 1, 0), (b"\\\x00", 8, b'\\'),
        (b";/\x00", 4, 0), (b">/dev/null\x00", 6, 0), (b"&", 3, 0), (b"a |\x0C", 12, 12), (b"'\x0B", 12, 11), (b"\"$\x01", 2, b'$'), (b"a >\x01/dev/null", 6, 0), (b"a >&2\x0E", 6, 0), (b"\\\n", 8, b'\\'), (b"a\n\x01", 8, 10),
        (b"a&b", 3, 0),
    ];
    for (c, e, d) in er { t.eq(&format!("lex {c:?}"), &ask(gate, &[lex_req(c)])[0], &[0, *e, *d]); }

    // ---- step D3: every byte value outside quotes, in both quote modes, and after a backslash in double quotes
    for b in 0..=255u8 {
        let c = [vec![b'a', b, b'c'], vec![b'\'', b, b'\''], vec![b'"', b, b'"'], vec![b'"', b'\\', b, b'"'], vec![b'a', b' ', b'>', b, b'/']];
        for (q, w) in ask(gate, &c.iter().map(|x| lex_req(x)).collect::<Vec<_>>()).iter().zip(&c) {
            t.eq(&format!("D3 {w:?}"), q, &o_lex(w));
            let bad = (b < 9 || b == 11 || b == 12 || (14..32).contains(&b) || b == 127) && w[2] != b'>';
            if bad { t.eq(&format!("D3 code {w:?}"), q, &[0, 12, b]); }
        }
    }

    // ---- section 6.4
    let ag: &[(&[u8], u8, &[u8], &[u8])] = &[
        (b"a|b|c", 0, &[0, 2, 1], &[0, 1, 2, 0, 0, 0, 0, 2]), (b"a|b|c", 0, &[4, 1, 5], &[0, 0, 3, 1, 0, 0, 0, 2]), (b"a", 1, &[0], &[0, 0, 3, 1, 0, 0, 255, 255]), (b"a", 0, &[0], &[0, 2, 0, 0, 0, 0, 255, 255]),
        (b"\xFF", 1, &[], &[0, 0, 3, 1, 1, 0, 255, 255]), (b"\xFF", 0, &[], &[0, 0, 3, 2, 1, 0, 255, 255]), (b" \xE3\x80\x80", 1, &[], &[0, 0, 3, 1, 2, 0, 255, 255]), (b" \xE3\x80\x80", 0, &[], &[0, 0, 3, 2, 2, 0, 255, 255]), (b"", 0, &[], &[0, 0, 3, 2, 2, 0, 255, 255]),
        (b"ls *", 0, &[], &[0, 0, 3, 1, 3, 11, 255, 255]), (b"a;", 0, &[], &[0, 0, 3, 2, 3, 4, 255, 255]), (b"a;", 1, &[], &[0, 0, 3, 1, 3, 4, 255, 255]),
        (b">/dev/null", 0, &[], &[0, 0, 3, 2, 4, 0, 255, 255]), (b"a", 0, &[], &[5]), (b"a|b", 0, &[1, 1], &[0, 1, 1, 0, 0, 0, 0, 1]), (b"a|b", 0, &[3, 4], &[0, 0, 3, 2, 0, 0, 0, 0]),
        (b"'\x00'", 0, &[], &[0, 0, 3, 2, 3, 12, 255, 255]), (b"'\x00'", 1, &[], &[0, 0, 3, 1, 3, 12, 255, 255]), (b"\x0B", 0, &[], &[0, 0, 3, 2, 2, 0, 255, 255]), (b"\xFF\x01", 0, &[], &[0, 0, 3, 2, 1, 0, 255, 255]),
        (b"a\x01", 0, &[0; 9], &[0, 0, 3, 2, 3, 12, 255, 255]), (b"a|b", 1, &[3, 1], &[0, 0, 3, 1, 0, 0, 255, 255]), (b"a|b|c", 1, &[3, 5, 5], &[0, 0, 3, 1, 0, 0, 0, 1]), (b"a|b|c", 0, &[3, 5, 5], &[0, 0, 3, 1, 0, 0, 0, 1]), (b"a\x00", 1, &[5], &[0, 0, 3, 1, 3, 12, 255, 255]),
        (b"\x0B", 1, &[5], &[0, 0, 3, 1, 2, 0, 255, 255]), (b"2>/dev/null", 1, &[], &[0, 0, 3, 1, 4, 0, 255, 255]), (b"a", 1, &[], &[5]), (b"a", 1, &[5], &[0, 0, 3, 1, 0, 0, 0, 0]), (b"a", 1, &[6], &[1]),
        (b"a", 2, &[0], &[1]), (b"\xFF", 0, &[6], &[1]),
    ];
    for (c, r, k, w) in ag { t.eq(&format!("agg {c:?} {k:?}"), &ask(gate, &[agg_req(c, *r, k)])[0], w); }

    // ---- decoding, caps, precedence
    let e = Pol::default();
    let long = |n: usize| { let mut v = vec![b'/']; v.resize(n, b'a'); v };
    let globs = |n: usize| Pol { protected: vec![b"x".to_vec(); n], ..Default::default() };
    let safes = |n: usize, w: usize| Pol { safe: vec![vec![b'x'; w]; n], ..Default::default() };
    let mut trailing = path_req(b"/a", &e); trailing.push(0);
    let short = { let mut v = path_req(b"/a", &e); v.pop(); v };
    let bad = |g: &[u8]| Pol { deny: vec![g.to_vec()], ..Default::default() };
    let toks = |n: usize| "a ".repeat(n).into_bytes();
    let pipes = |n: usize| vec!["a"; n].join("|").into_bytes();
    let c: Vec<(&str, B, B)> = vec![
        ("opcode 0", vec![0], vec![2]), ("opcode 4", vec![4, 1, 2], vec![2]), ("bare 1", vec![1], vec![1]), ("bare 2", vec![2], vec![1]), ("bare 3", vec![3], vec![1]),
        ("trailing", trailing, vec![1]), ("short", short, vec![1]), ("count too large", vec![1, 0, 0, 255, 255], vec![1]),
        ("lex trailing", vec![2, 0, 0, 0], vec![1]), ("lex short", vec![2, 0, 1], vec![1]),
        ("path 4096", path_req(&long(4096), &e), path_resp(0, &long(4096))), ("path 4097", path_req(&long(4097), &e), vec![3]),
        ("glob 256", path_req(b"/a", &bad(&[b'x'; 256])), path_resp(0, b"/a")), ("glob 257", path_req(b"/a", &bad(&[b'x'; 257])), vec![3]),
        ("globs 256", path_req(b"/a", &globs(256)), path_resp(0, b"/a")), ("globs 257", path_req(b"/a", &globs(257)), vec![3]),
        ("globs 255+1+1", path_req(b"/a", &Pol { allow: l(&["y"]), deny: l(&["z"]), ..globs(255) }), vec![3]),
        ("safe 32", path_req(b"/a", &safes(32, 256)), path_resp(0, b"/a")), ("safe 33", path_req(b"/a", &safes(33, 1)), vec![3]), ("safe 257 bytes", path_req(b"/a", &safes(1, 257)), vec![3]),
        ("limit before policy", path_req(&long(4097), &bad(b"\xFF")), vec![3]), ("policy before path", path_req(b"x", &bad(b"\xC0\x80")), vec![4]),
        ("safe upper", path_req(b"/a", &Pol { safe: l(&["A"]), ..e.clone() }), vec![4]), ("safe 7f", path_req(b"/a", &Pol { safe: l(&["\x7f"]), ..e.clone() }), vec![4]),
        ("safe ~", path_req(b"/a", &Pol { safe: l(&["~ "]), ..e.clone() }), path_resp(0, b"/a")), ("surrogate glob", path_req(b"/a", &bad(b"\xED\xA0\x80")), vec![4]),
        ("cmd 24576", lex_req(&vec![b'a'; 24576]), lexed(&[&[&vec![b'a'; 24576]]])), ("cmd 24577", lex_req(&vec![b'a'; 24577]), vec![3]),
        ("tokens 512", lex_req(&toks(512)), o_lex(&toks(512))), ("tokens 513", lex_req(&toks(513)), vec![3]),
        ("segs 64", lex_req(&pipes(64)), o_lex(&pipes(64))), ("segs 65", lex_req(&pipes(65)), vec![3]),
        ("control before caps", lex_req(&[toks(513), vec![7]].concat()), vec![0, 12, 7]), ("error before caps", lex_req(&[toks(513), b";".to_vec()].concat()), vec![0, 4, 0]),
        ("classes 64", agg_req(&pipes(64), 0, &[0; 64]), vec![0, 2, 0, 0, 0, 0, 255, 255]), ("classes 65", agg_req(b"a", 0, &[0; 65]), vec![3]),
        ("caps before class count", agg_req(&pipes(65), 0, &[0]), vec![3]), ("agg cmd 24577", agg_req(&vec![b'a'; 24577], 0, &[0]), vec![3]),
        ("malformed before limit", agg_req(&vec![b'a'; 24577], 0, &[9]), vec![1]), ("full frame", vec![9; 65536], vec![2]),
    ];
    assert!(o_lex(&toks(512)).len() > 5 && o_lex(&pipes(64)).len() > 5);
    let got = ask(gate, &c.iter().map(|x| x.1.clone()).collect::<Vec<_>>());
    for (x, g) in c.iter().zip(&got) { t.eq(x.0, g, &x.2); }

    // ---- framing: input, expected output, exit code
    let (good, resp) = (frame(&lex_req(b"a")), frame(&lexed(&[&[b"a"]])));
    let cat = |x: &[&[u8]]| x.concat();
    for (n, i, w, code) in [
        ("empty input", vec![], vec![], 0), ("two frames", cat(&[&good, &good]), cat(&[&resp, &resp]), 0),
        ("length 0", cat(&[&good, &[0, 0, 0, 0], &good]), resp.clone(), 2), ("length 65537", cat(&[&good, &[0, 1, 0, 1], &vec![0; 70000]]), resp.clone(), 2),
        ("length max", vec![255; 4], vec![], 2), ("partial head", cat(&[&good, &[0, 0]]), resp.clone(), 2), ("partial body", cat(&[&good, &good[..good.len() - 1]]), resp.clone(), 2),
        ("head only", good[..4].to_vec(), vec![], 2), ("length 65536", frame(&vec![7; 65536]), frame(&[2]), 0),
    ] {
        let r = run(gate, i);
        t.eq(n, &r.out, &w); t.eq(&format!("{n} exit"), &[r.code.unwrap() as u8], &[code]); t.eq(&format!("{n} stderr"), &r.err, &[]);
    }
    // Each response is flushed before the next request arrives.
    let mut ch = Command::new(gate).stdin(Stdio::piped()).stdout(Stdio::piped()).spawn().unwrap();
    let (mut si, mut so) = (ch.stdin.take().unwrap(), ch.stdout.take().unwrap());
    for _ in 0..3 {
        for part in good.chunks(3) { si.write_all(part).unwrap(); si.flush().unwrap(); }
        let mut b = vec![0; resp.len()]; so.read_exact(&mut b).unwrap(); t.eq("interactive", &b, &resp);
    }
    drop(si); t.eq("interactive exit", &[ch.wait().unwrap().code().unwrap() as u8], &[0]);
    println!("examples, caps, framing: {} checks, {} failed", t.n, t.bad);

    // ---- LOWER: glob `/U` against path `/LOWER(U)`, and `/U` against `/U'` for a unit that must differ
    let (mut reqs, mut want) = (vec![], vec![]);
    for u in 1u32..0x10000 {
        let Some(ch) = char::from_u32(u) else { continue };
        if "/*?[].\n".contains(ch) { continue; }
        let low = char::from_u32(*o.lower.get(&(u as u16)).unwrap_or(&(u as u16)) as u32).unwrap();
        let p = format!("/{ch}").into_bytes();
        let lp = format!("/{low}").into_bytes();
        reqs.push(path_req(&p, &Pol { allow: vec![lp.clone()], ..e.clone() })); want.push(path_resp(0, &p));
        // `u` folds to exactly LOWER(u): the safe list compares the unfolded entry, so use `deny` with the raw unit too.
        reqs.push(path_req(&lp, &Pol { allow: vec![p.clone()], ..e.clone() })); want.push(path_resp(0, &lp));
        let other = char::from_u32(if low as u32 == 0x2460 { 0x2461 } else { 0x2460 }).unwrap();
        reqs.push(path_req(&p, &Pol { allow: vec![format!("/{other}").into_bytes()], ..e.clone() }));
        want.push(o.path(&p, &Pol { allow: vec![format!("/{other}").into_bytes()], ..e.clone() }));
        if low != ch { let k = char::from_u32(u + 1).filter(|c| !"/*?[].\n".contains(*c)); if let Some(k) = k {
            let q = Pol { allow: vec![format!("/{k}").into_bytes()], ..e.clone() }; want.push(o.path(&p, &q)); reqs.push(path_req(&p, &q)); } }
    }
    let before = t.n;
    for (g, w) in ask(gate, &reqs).iter().zip(&want) { t.eq("lower", g, w); }
    println!("lower: {} checks, {} failed in total", t.n - before, t.bad);

    // ---- random comparison
    let mut r = Rng(0x9E3779B97F4A7C15);
    let pp: &[&[u8]] = &[b"/", b"/", b"/", b".", b"..", b"a", b"B", b"b", b"dev", b"null", b"\n", b"\xC3\x89", b"\xC3\xA9", b"\xE2\x84\xAA", b"k", b"\xF0\x9F\x98\x80", b"\xF0\x90\x90\x80", b"\xC4\xB0", b"-"];
    let rare: &[&[u8]] = &[b"]", b"{", b"}", b"{a}", b"[", b"?", b"*", b"\xFF", b"\xC0\x80", b"\xED\xA0\x80", b"\xF4\x90\x80\x80", b"\xE0\x80\x80", b"\xF0\x80\x80\x80", b"\xE2\x84", b"\xF5\x80\x80\x80", b"\xF4\x8F\xBF\xBF", b"\xED\x9F\xBF", b"\xEE\x80\x80"];
    let gp: &[&[u8]] = &[b"/", b"/", b"*", b"**", b"**", b"?", b"a", b"b", b"A", b"dev", b"\n", b"\xC3\x89", b"K", b"\xE2\x84\xAA", b".", b"\xF0\x9F\x98\x80", b"[", b"\\"];
    let cp: &[&[u8]] = &[b" ", b" ", b"a", b"b", b"1", b"2", b"|", b"'", b"\"", b"\\", b"\\\\", b">", b">>", b">/dev/null", b"2>/dev/null ", b"&>/dev/null", b">&1", b">&2 ", b"&", b"#", b"=", b"~", b"=~", b"\t", b"\"a b\"", b"''", b"'x'", b"a", b"cat ", b"/dev/null"];
    let cr: &[&[u8]] = &[b";", b"*", b"?", b"[", b"]", b"$", b"`", b"(", b"}", b"\n", b"\r", b"<", b"\xFF", b"\x00", b"\x01", b"\x1F", b"\x7F", b"\x0C", b"\x08", b"\xC2\x85", b"\xC2\xA0", b"\xE1\x9A\x80", b"\xE2\x80\x8B", b"\xE1\xA0\x8E", b"\xE3\x80\x80", b"\x0B"];
    let simple: &[&[u8]] = &[b"a", b"b ", b" ", b"|", b"c|", b" d", b"'q r'", b"2>/dev/null"];
    let (mut reqs, mut want) = (vec![], vec![]);
    let mut hist: HashMap<(u8, u8, u8), usize> = HashMap::new();
    for _ in 0..cases {
        let (q, w) = match r.n(4) {
            0 | 1 => {
                let mut p = if r.n(20) == 0 { vec![] } else { b"/".to_vec() };
                p.extend(r.mix(pp, 8)); if r.n(12) == 0 { p.extend(r.mix(rare, 2)); }
                let mut gl = |m: usize| { let k = r.n(m + 1); (0..k).map(|_| { let mut g = if r.n(2) == 0 { b"/".to_vec() } else { vec![] }; g.extend(r.mix(gp, 6)); if r.n(200) == 0 { g.extend(r.mix(rare, 1)); } g }).collect::<L>() };
                let mut q = Pol { protected: gl(1), safe: vec![], gdeny: gl(2), gover: gl(1), allow: gl(2), deny: gl(1) };
                if r.n(4) == 0 { // D1: a subtree glob whose root is a prefix of the path
                    let mut g = p[..r.n(p.len() + 1)].to_vec(); g.extend(r.mix(gp, 1)); g.extend([&b"/**"[..], b"/**", b"/**", b"/***", b"/****", b"/*", b"/**/**"][r.n(7)]);
                    match r.n(5) { 0 => q.protected.push(g), 1 => q.gdeny.push(g), 2 => q.gover.push(g), 3 => q.allow.push(g), _ => q.deny.push(g) }
                }
                if r.n(3) == 0 { q.safe = vec![p.to_ascii_lowercase()]; }
                (path_req(&p, &q), o.path(&p, &q))
            }
            2 => { let mut c = r.mix(cp, 10); if r.n(3) == 0 { c.extend(r.mix(cr, 2)); c.extend(r.mix(cp, 3)); } (lex_req(&c), o_lex(&c)) }
            _ => {
                let c = match r.n(4) { 0 => r.mix(cr, 3), 1 => r.mix(cp, 6), _ => r.mix(simple, 8) };
                let n = match lex(&c) { Ok(s) if r.n(10) > 0 => s.len(), _ => r.n(4) };
                let cls: B = (0..n).map(|_| if r.n(2) == 0 { 0 } else { r.n(6) as u8 }).collect();
                let raw = r.n(2) as u8; (agg_req(&c, raw, &cls), o_agg(&c, raw, &cls))
            }
        };
        *hist.entry((q[0], w[0], *w.get(1).unwrap_or(&0))).or_default() += 1;
        reqs.push(q); want.push(w);
    }
    // mutated frames: MALFORMED or whatever the mutation still means; only totality and framing are checked here
    let mut muts = vec![];
    for q in reqs.iter().take(cases / 4) { let mut q = q.clone(); for _ in 0..=r.n(2) { let i = r.n(q.len()); q[i] = r.n(256) as u8; } if r.n(3) == 0 { let k = 1 + r.n(q.len()); q.truncate(k); } muts.push(q); }
    let before = t.n;
    for ((g, w), q) in ask(gate, &reqs).iter().zip(&want).zip(&reqs) { t.eq(&format!("fuzz {q:x?}"), g, w); }
    println!("fuzz: {} checks, {} failed in total; mutated frames answered: {}", t.n - before, t.bad, ask(gate, &muts).len());
    let mut h: Vec<_> = hist.into_iter().collect(); h.sort();
    println!("(opcode, status, first payload byte) -> cases: {h:?}");

    // ---- timing of the heaviest frames
    let star = |g: &str| { let mut p = b"/".to_vec(); p.resize(4096, b'a'); let mut g = g.repeat(255 / g.len()).into_bytes(); g.push(b'b'); let n = (65536 - 4096 - 64) / (g.len() + 2);
        path_req(&p, &Pol { protected: vec![[b"".to_vec(), g].concat(); n], ..Default::default() }) };
    for (n, q) in [("**", star("**")), ("**a", star("**a")), ("*a", star("*a")), ("*", star("*")), ("?", star("?")), ("a", star("a")), ("lex", lex_req(&vec![b'a'; 24576]))] {
        let s = Instant::now(); let v = ask(gate, &[q.clone()]); println!("time {n}: {:?}, frame {} bytes, response {} bytes", s.elapsed(), q.len(), v[0].len());
    }
    println!("TOTAL {} checks, {} failed", t.n, t.bad);
    std::process::exit(if t.bad == 0 { 0 } else { 1 });
}
