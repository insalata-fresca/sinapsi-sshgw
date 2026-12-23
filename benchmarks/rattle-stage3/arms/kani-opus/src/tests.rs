//! Unit tests and a differential fuzz test of the core against the model.

use crate::{defs, examples, lower_table, model, respond, Scratch, MAX_BODY, MAX_PATH};

fn run(body: &[u8]) -> Vec<u8> {
    let (mut a, mut b) = (vec![7u16; MAX_PATH], vec![7u16; MAX_PATH]);
    let (mut c, mut d) = (vec![true; MAX_PATH + 1], vec![true; MAX_PATH + 1]);
    let mut out = vec![0xEE; MAX_BODY];
    let mut s = Scratch { canonical_key: &mut a, raw_key: &mut b, canonical_row: &mut c, raw_row: &mut d };
    let n = respond(body, &mut s, &mut out);
    out.truncate(n);
    out
}

fn spec(body: &[u8]) -> Vec<u8> {
    let r = model::respond::<48, 25, 12, 200, 48, 200>(body);
    r.b[..r.n].to_vec()
}

fn bytes(s: &[u8]) -> Vec<u8> {
    [&(s.len() as u16).to_be_bytes()[..], s].concat()
}

fn list(l: &[&[u8]]) -> Vec<u8> {
    let mut v = (l.len() as u16).to_be_bytes().to_vec();
    l.iter().for_each(|e| v.extend(bytes(e)));
    v
}

fn path_frame(p: &[u8], lists: [&[&[u8]]; 6]) -> Vec<u8> {
    let mut v = vec![1];
    v.extend(bytes(p));
    lists.iter().for_each(|l| v.extend(list(l)));
    v
}

fn lex_frame(c: &[u8]) -> Vec<u8> {
    [&[2], &bytes(c)[..]].concat()
}

fn pipe_frame(c: &[u8], raw: u8, classes: &[u8]) -> Vec<u8> {
    [&[3], &bytes(c)[..], &[raw], &bytes(classes)[..]].concat()
}

#[test]
fn table_is_the_frozen_file() {
    let t = include_str!("../rattle-stage1-unicode15-lower.tsv");
    let rows: Vec<_> = t
        .lines()
        .map(|l| (u16::from_str_radix(&l[..4], 16).unwrap(), u16::from_str_radix(&l[5..], 16).unwrap()))
        .collect();
    assert_eq!(rows, lower_table::TABLE);
    (0..=0xFFFF).for_each(|u| assert_eq!(crate::lower::lower(u), defs::lower_by_table(u)));
    examples::LOWER.iter().for_each(|(u, l)| assert_eq!(defs::lower_by_table(*u), *l));
}

#[test]
fn printed_examples() {
    for (g, s, want) in examples::MATCH {
        let (kg, ks) = (defs::key::<25>(&defs::Bytes::all(g)), defs::key::<25>(&defs::Bytes::all(s)));
        assert_eq!(defs::matches(&kg.0, &defs::subject(&ks.0)), want, "{g:?} {s:?}");
        // Through the core: `deny = [g]`. Inputs that are not paths get a "/".
        let (g, s) = if s.first() == Some(&b'/') { (g.to_vec(), s.to_vec()) } else { ([b"/", g].concat(), [b"/", s].concat()) };
        if !s.ends_with(b"/") || s.len() == 1 {
            let r = run(&path_frame(&s, [&[], &[], &[], &[], &[], &[&g]]));
            assert_eq!(r[1], if want { 8 } else { 0 }, "{g:?} {s:?}");
        }
    }
    for (lists, path, verdict, canonical) in examples::EVAL {
        let r = run(&path_frame(path, *lists));
        assert_eq!(r, [&[0, verdict], &bytes(canonical)[..]].concat(), "{path:?}");
        assert_eq!(r, spec(&path_frame(path, *lists)));
    }
    for (body, payload) in examples::LEX.iter().chain(examples::PIPELINE) {
        let r = run(body);
        assert!(examples::is_ok(&r, r.len(), payload), "{body:?}");
        assert_eq!(spec(body), r);
    }
}

#[test]
fn status_precedence_and_malformed() {
    let g = |l: &[&[u8]]| path_frame(b"/a", [l, &[], &[], &[], &[], &[]]);
    for op in [0u8, 4, 9, 0xFF] {
        assert_eq!(run(&[op]), [2]);
        assert_eq!(run(&[op, 1, 2, 3]), [2]);
    }
    let good: [Vec<u8>; 3] = [
        path_frame(b"/a", [&[b"/x"], &[b"/a"], &[b"b"], &[b""], &[b"/**"], &[b"q"]]),
        lex_frame(b"a | b"),
        pipe_frame(b"a | b", 1, &[0, 5]),
    ];
    for f in &good {
        assert_eq!(run(f)[0], 0);
        (1..f.len()).for_each(|n| assert_eq!(run(&f[..n]), [1], "{n}"));
        assert_eq!(run(&[&f[..], &[0]].concat()), [1]);
    }
    assert_eq!(run(&pipe_frame(b"a", 2, &[0])), [1]);
    assert_eq!(run(&pipe_frame(b"\xFF", 0, &[6])), [1]);
    assert_eq!(run(&pipe_frame(b"a", 0, &[0, 0])), [5]);
    assert_eq!(run(&pipe_frame(b"a", 0, &[])), [5]);
    assert_eq!(run(&g(&[b"\xFF"])), [4]);
    assert_eq!(run(&g(&[b"\xE2\x84"])), [4]);
    assert_eq!(run(&path_frame(b"rel", [&[], &[b"A"], &[], &[], &[], &[]])), [4]);
    assert_eq!(run(&path_frame(b"rel", [&[], &[b"\x7F"], &[], &[], &[], &[]])), [4]);
    // LIMIT_EXCEEDED outranks BAD_POLICY, MALFORMED outranks both.
    let mut f = path_frame(&[b'/'; 4097], [&[b"\xFF"], &[], &[], &[], &[], &[]]);
    assert_eq!(run(&f), [3]);
    f.push(0);
    assert_eq!(run(&f), [1]);
}

#[test]
fn caps() {
    let e: [&[u8]; 0] = [];
    let p = |n: usize| [&b"/"[..], &vec![b'a'; n - 1]].concat();
    let r = run(&path_frame(&p(4096), [&e; 6]));
    assert_eq!((r.len(), r[0], r[1]), (4100, 0, 0));
    assert_eq!(run(&path_frame(&p(4097), [&e; 6])), [3]);
    for l in 0..6 {
        for (len, want) in [(256, 0), (257, 3)] {
            let g = vec![b'g'; len];
            let mut lists: [&[&[u8]]; 6] = [&e; 6];
            let one = [&g[..]];
            lists[l] = &one;
            assert_eq!(run(&path_frame(b"/a", lists))[0], want);
        }
    }
    let many = |n: usize| vec![&b"x"[..]; n];
    assert_eq!(run(&path_frame(b"/a", [&many(128), &many(32), &many(100), &many(20), &e, &many(8)]))[0], 0);
    assert_eq!(run(&path_frame(b"/a", [&many(128), &many(32), &many(100), &many(20), &many(1), &many(8)])), [3]);
    assert_eq!(run(&path_frame(b"/a", [&e, &many(33), &e, &e, &e, &e])), [3]);
    // Commands: the longest encodings fit the buffer although they exceed a cap.
    for unit in ["a|", "a ", "''|", "'' ", "|", "a"] {
        let c = unit.repeat(24_576 / unit.len());
        let want = match unit {
            "|" => vec![0, 5, 0],
            "a|" | "''|" => vec![0, 10, 0],
            "a" => [&[0, 0, 0, 0, 1, 0, 1, 0x60, 0], c.as_bytes()].concat(),
            _ => vec![3],
        };
        assert_eq!(run(&lex_frame(c.as_bytes())), want, "{unit}");
    }
    let c = "a|".repeat(12_287) + "a";
    assert_eq!(run(&lex_frame(c.as_bytes())), [3]);
    assert_eq!(run(&pipe_frame(c.as_bytes(), 0, &[0; 64])), [3]);
    assert_eq!(run(&lex_frame(&[b'a'; 24_577])), [3]);
    let segs = |n: usize| vec!["a"; n].join("|").into_bytes();
    let toks = |n: usize| vec!["a"; n].join(" ").into_bytes();
    assert_eq!(run(&lex_frame(&segs(64)))[..5], [0, 0, 0, 0, 64]);
    assert_eq!(run(&lex_frame(&segs(65))), [3]);
    assert_eq!(run(&lex_frame(&toks(512)))[..7], [0, 0, 0, 0, 1, 2, 0]);
    assert_eq!(run(&lex_frame(&toks(513))), [3]);
    assert_eq!(run(&lex_frame(&[&toks(513)[..], b" *"].concat())), [0, 11, 0]);
    assert_eq!(run(&pipe_frame(&segs(64), 0, &[0; 64])), [0, 2, 0, 0, 0, 0, 0xFF, 0xFF]);
    assert_eq!(run(&pipe_frame(&segs(65), 0, &[0; 65])), [3]);
    assert_eq!(run(&pipe_frame(&segs(65), 0, &[0; 64])), [3]);
    assert_eq!(run(&pipe_frame(&segs(63), 0, &[0; 64])), [5]);
    assert_eq!(run(&pipe_frame(b"\xFF", 0, &[0; 65])), [3]);
    let mut k = [1; 64];
    k[63] = 5;
    assert_eq!(run(&pipe_frame(&segs(64), 0, &k)), [0, 0, 3, 1, 0, 0, 0, 63]);
    // Blank text with every listed space, and the two that are not.
    let ws = "\t\n\x0B\x0C\r \u{85}\u{A0}\u{1680}\u{2000}\u{200A}\u{2028}\u{2029}\u{202F}\u{205F}\u{3000}";
    assert_eq!(run(&pipe_frame(ws.as_bytes(), 1, &[]))[..5], [0, 0, 3, 2, 2]);
    assert_eq!(run(&pipe_frame("\u{180E}".as_bytes(), 1, &[0]))[..5], [0, 2, 0, 0, 0]);
    assert_eq!(run(&pipe_frame("\u{200B}".as_bytes(), 1, &[0]))[..5], [0, 2, 0, 0, 0]);
}

/// Slowest admissible policy: every token keeps the whole row alive.
#[test]
fn worst_case_is_fast() {
    let path = [&b"/"[..], &vec![b'a'; 4095]].concat();
    for unit in [&b"**"[..], b"*?", b"*a", b"?"] {
        let mut glob = b"/".to_vec();
        while glob.len() + unit.len() < 256 {
            glob.extend(unit);
        }
        glob.push(b'*');
        let l = vec![&glob[..]; 236];
        let f = path_frame(&path, [&l, &[], &[], &[], &[], &[]]);
        assert!(f.len() <= MAX_BODY);
        let t = std::time::Instant::now();
        assert_eq!(run(&f)[..2], [0, 5]);
        eprintln!("worst case: {:?}", t.elapsed());
    }
}

struct Rng(u64);
impl Rng {
    fn below(&mut self, n: usize) -> usize {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        (self.0 >> 20) as usize % n
    }
    fn text(&mut self, alphabet: &[&[u8]], max: usize) -> Vec<u8> {
        let n = self.below(max + 1);
        let mut v = vec![];
        for _ in 0..n {
            v.extend(alphabet[self.below(alphabet.len())]);
        }
        v.truncate(max);
        v
    }
}

#[test]
fn differential_fuzz() {
    let rounds = std::env::var("FUZZ").ok().and_then(|v| v.parse().ok()).unwrap_or(100_000);
    let mut r = Rng(std::env::var("SEED").ok().and_then(|v| v.parse().ok()).unwrap_or(0x9E37_79B9_7F4A_7C15));
    let paths: [&[u8]; 18] = [
        b"/", b"/", b"/", b".", b"..", b"/..", b"a", b"B", b"b", b"\n", b"k", b"K", b"\xE2\x84\xAA",
        b"\xF0\x9F\x98\x80", b"\xC4\xB0", b"\xCE\xA9", b"*", b"\xFF",
    ];
    let globs: [&[u8]; 18] = [
        b"/", b"/", b"*", b"**", b"**/", b"?", b"a", b"b", b"B", b"\n", b"K", b"k", b"\xE2\x84\xAA",
        b"\xF0\x9F\x98\x80", b"\xC4\xB0", b"\xCF\x89", b".", b"[",
    ];
    let cmds: [&[u8]; 34] = [
        b"a", b"b", b" ", b" ", b"\t", b"|", b"|", b"'", b"\"", b"\\", b"\\\\", b"$", b"`", b"&", b";", b"#",
        b">", b"2>", b"&>", b">&", b">>", b"/dev/null", b" >/dev/null", b" &>/dev/null ", b" 2>&1", b"/dev/nul",
        b"~", b"=", b"*", b"\n", b"\xFF", b"\xC2\xA0", b"7", b"(",
    ];
    let mut seen = std::collections::BTreeMap::new();
    for _ in 0..rounds {
        let mut f = match r.below(3) {
            0 => {
                // Drop bad and wild characters most of the time.
                let k = if r.below(4) == 0 { 18 } else { 16 };
                let mut p = r.text(&paths[..k], 14);
                if r.below(12) != 0 {
                    p.insert(0, b'/');
                }
                let mut store: [Vec<Vec<u8>>; 6] = Default::default();
                for _ in 0..r.below(7) {
                    let l = r.below(6);
                    let g = if l == 1 || r.below(5) == 0 { p.to_ascii_lowercase() } else { r.text(&globs, 10) };
                    store[l].push(g);
                }
                let v: Vec<Vec<&[u8]>> = store.iter().map(|l| l.iter().map(|e| &e[..]).collect()).collect();
                path_frame(&p, [&v[0], &v[1], &v[2], &v[3], &v[4], &v[5]])
            }
            1 => lex_frame(&r.text(&cmds, 40)),
            _ => {
                let kinds = if r.below(2) == 0 { 7 } else { 34 };
                let c = r.text(&cmds[..kinds], 30);
                let n = c.iter().filter(|b| **b == b'|').count() + if r.below(8) == 0 { 0 } else { 1 };
                let top = if r.below(3) == 0 { 6 } else { 3 };
                let k: Vec<u8> = (0..n).map(|_| r.below(top) as u8).collect();
                pipe_frame(&c, r.below(2) as u8, &k)
            }
        };
        if r.below(10) == 0 {
            let i = r.below(f.len());
            match r.below(3) {
                0 => f.truncate(i.max(1)),
                1 => f[i] = r.below(8) as u8,
                _ => f.push(0),
            }
            if f[0] == 1 && defs::decode_policy::<200, 200>(&f).is_some_and(|q| q.entries > 12 || q.path.len > 47 || q.entry.iter().any(|e| e.len > 24 && e.off != 3)) {
                continue;
            }
        }
        let got = run_small(&f);
        assert_eq!(got, spec(&f), "{f:?}");
        let key = if got[0] == 0 { (f[0], got[0], got[1], if f[0] == 3 { got[4] } else { 0 }) } else { (f[0], got[0], 0, 0) };
        *seen.entry(key).or_insert(0usize) += 1;
    }
    eprintln!("(opcode, status, first byte, cause) -> count: {seen:?}");
}

/// Like `run`, without clearing large buffers for each case.
fn run_small(body: &[u8]) -> Vec<u8> {
    let (mut a, mut b, mut c, mut d) = ([7u16; 64], [7u16; 64], [true; 65], [true; 65]);
    let mut out = [0xEE; 400];
    let mut s = Scratch { canonical_key: &mut a, raw_key: &mut b, canonical_row: &mut c, raw_row: &mut d };
    let n = respond(body, &mut s, &mut out);
    out[..n].to_vec()
}
