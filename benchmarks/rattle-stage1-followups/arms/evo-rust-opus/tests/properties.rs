//! Deterministic seeded property and fuzz tests, including invariants I1 to I4.
//!
//! `FUZZ_SCALE=n` multiplies every iteration count and `FUZZ_SEED=n` shifts
//! every seed, for longer soak runs; the defaults are fixed.

mod common;
use common::*;
use gate_filter::glob::matches;
use gate_filter::units::key;
use gate_filter::wire::{respond, MAX_FRAME};
use gate_filter::wrapper::{run, End};

/// Runs `body` for `count` seeded iterations and reports the count.
fn fuzz(name: &str, seed: u64, count: usize, mut body: impl FnMut(&mut Rng)) {
    let env = |k: &str| std::env::var(k).ok().and_then(|v| v.parse::<u64>().ok());
    let count = count * env("FUZZ_SCALE").unwrap_or(1) as usize;
    let mut rng = Rng(seed ^ env("FUZZ_SEED").unwrap_or(0).wrapping_mul(0xA076_1D64_78BD_642F));
    for _ in 0..count {
        body(&mut rng);
    }
    println!("fuzz {name}: {count} iterations");
}

/// Fails when a generator never reaches one of the outcomes it must cover.
fn assert_covered(name: &str, hits: &[usize]) {
    println!("coverage {name}: {hits:?}");
    assert!(hits.iter().all(|&h| h > 20), "{name} coverage: {hits:?}");
}

const TEXT: &[&[u8]] = &[
    b"a", b"b", b"A", b"k", b"K", b"/", b"/", b".", b"\n",
    b"\xE2\x84\xAA", b"\xC4\xB0", b"i", b"\xF0\x9F\x98\x80", b"\xF0\x90\x90\x80", b"\xC3\x89",
];
const PATH: &[&[u8]] = &[
    b"/", b"/", b"/a", b"/b", b"/A", b"/k", b"/\xE2\x84\xAA", b"/..", b"/.", b"/ab", b"/a.b",
    b"\n", b"/\xF0\x9F\x98\x80",
];
const DIRTY: &[&[u8]] = &[b"\xFF", b"*", b"?", b"[", b"]", b"\xE2\x82"];
const GLOB: &[&[u8]] = &[
    b"*", b"**", b"**", b"/**", b"/**", b"?", b"/a", b"/b", b"/A", b"/", b"a", b"b", b"k", b"/K", b".", b"\n",
    b"\xE2\x84\xAA", b"\xC4\xB0", b"\xF0\x9F\x98\x80",
];
const SHELL: &[&[u8]] = &[
    b"a", b"b", b"1", b"2", b" ", b" ", b" ", b"\t", b"|", b"|", b"'", b"'", b"\"", b"\"", b"\\",
    b"$", b"`", b"&", b";", b">", b">&1", b"2>&1", b">/dev/null", b" 2>/dev/null ",
    b" &>/dev/null ", b"/dev/null", b"#", b"<", b"(", b"\n", b"\r", b"*", b"?", b"[", b"]", b"~",
    b"=", b"=~", b"\xFF", b"\x00", b"\x0B", b"\x1F", b"\x7F", b"\xC3\xA9", b"''", b"\"\\\\\"", b"\\\"", b"\"\\\"",
];
/// Mostly well-formed pieces, so that long commands still lex.
const TAME: &[&[u8]] = &[
    b"cat", b"wc -l", b" ", b" ", b" f", b"'x y'", b"\"q\\\\\"", b"''", b" 2>/dev/null ", b"a=b",
    b" >&2 ", b"a|b", b" b | c ", b"\xC3\xA9", b" &>/dev/null ", b"x#",
];

fn text(b: Vec<u8>) -> String {
    String::from_utf8(b).unwrap()
}

fn gen_path(r: &mut Rng) -> Vec<u8> {
    let mut p = r.concat(6, PATH);
    if r.chance(95) {
        p.insert(0, b'/');
    }
    if r.chance(5) {
        let at = r.below(p.len() + 1);
        let junk = r.pick(DIRTY).to_vec();
        p.splice(at..at, junk);
    }
    p
}

fn gen_globs(r: &mut Rng, max: usize) -> Vec<Vec<u8>> {
    (0..r.below(max + 1)).map(|_| r.concat(5, GLOB)).collect()
}

fn gen_rules(r: &mut Rng) -> Rules {
    let safe: &[&[u8]] = &[b"/a", b"/b", b"/k", b"/ab", b"/", b"/a/k", b"/a.b"];
    Rules {
        protected: gen_globs(r, 2),
        safe: (0..r.below(3)).map(|_| r.pick(safe).to_vec()).collect(),
        global_deny: gen_globs(r, 2),
        global_allow_override: gen_globs(r, 2),
        allow: if r.chance(50) { gen_globs(r, 3) } else { vec![] },
        deny: gen_globs(r, 2),
    }
}

fn gen_cmd(r: &mut Rng) -> Vec<u8> {
    match r.below(10) {
        0 => r.bytes(20),
        1..=5 => r.concat(12, TAME),
        _ => r.concat(10, SHELL),
    }
}

fn gen_request(r: &mut Rng) -> Vec<u8> {
    match r.below(3) {
        0 => path_request(&gen_path(r), &gen_rules(r)),
        1 => lex_request(&gen_cmd(r)),
        _ => {
            let cls: Vec<u8> = (0..r.below(4)).map(|_| r.below(6) as u8).collect();
            agg_request(&gen_cmd(r), r.below(2) as u8, &cls)
        }
    }
}

#[test]
fn glob_agrees_with_model() {
    let mut hits = [0; 3];
    fuzz("glob", 1, 200_000, |r| {
        let (g, s) = (text(r.concat(7, GLOB)), text(r.concat(8, TEXT)));
        let got = matches(&g, &key(&s));
        assert_eq!(got, model_match(&g, &s), "{g:?} / {s:?}");
        hits[got as usize + (got && !model_match_full(&g, &s)) as usize] += 1;
    });
    assert_covered("glob no/yes/only as subtree root", &hits);
}

/// Every string of at most `max` characters over `alphabet`.
fn all_strings(alphabet: &str, max: usize) -> Vec<String> {
    let mut all = vec![String::new()];
    let mut from = 0;
    for _ in 0..max {
        let to = all.len();
        for i in from..to {
            all.extend(alphabet.chars().map(|c| format!("{}{c}", all[i])).collect::<Vec<_>>());
        }
        from = to;
    }
    all
}

#[test]
fn glob_agrees_with_model_on_all_short_inputs() {
    let inputs = all_strings("/a\n", 4);
    let keys: Vec<_> = inputs.iter().map(|s| key(s)).collect();
    for g in all_strings("/a*?\n", 5) {
        for (s, k) in inputs.iter().zip(&keys) {
            assert_eq!(matches(&g, k), model_match(&g, s), "{g:?} / {s:?}");
        }
    }
}

#[test]
fn subtree_glob_is_its_prefix_or_the_full_match() {
    // `P/**` gains exactly the full matches of `P`. When `P` itself ends in
    // `/**`, the root of `P` must not leak through.
    let mut hits = [0; 2];
    fuzz("glob-subtree", 8, 100_000, |r| {
        let (p, s) = (text(r.concat(5, GLOB)), text(r.concat(6, TEXT)));
        if p.is_empty() {
            return;
        }
        let k = key(&s);
        let got = matches(&format!("{p}/**"), &k);
        let want = model_match_full(&p, &s) || model_match_full(&format!("{p}/**"), &s);
        assert_eq!(got, want, "{p:?} / {s:?}");
        if !p.ends_with("/**") {
            assert!(got || !matches(&p, &k), "{p:?} / {s:?}");
        }
        hits[got as usize] += 1;
    });
    assert_covered("subtree no/yes", &hits);
}

#[test]
fn glob_derived_from_its_input_matches() {
    // Generalizing an input piece by piece must yield a glob that matches it.
    fuzz("glob-generalize", 2, 100_000, |r| {
        let s = text(r.concat(10, TEXT));
        let mut g = String::new();
        for c in s.chars() {
            match r.below(6) {
                0 if c != '/' => g.extend(std::iter::repeat_n('?', c.len_utf16())),
                1 if c != '/' && !g.ends_with('*') => g.push('*'),
                2 if c != '\n' && !g.ends_with('*') => g.push_str("**"),
                _ => g.push(c),
            }
        }
        assert!(matches(&g, &key(&s)), "{g:?} / {s:?}");
        if !s.ends_with('\n') {
            assert!(matches(&g, &key(&format!("{s}\n"))), "{g:?} / {s:?} + LF");
        }
    });
}

#[test]
fn path_agrees_with_model_and_keeps_i1() {
    let mut verdicts = [0; 9];
    let mut protected = 0;
    fuzz("path+I1", 3, 150_000, |r| {
        let (p, rules) = (gen_path(r), gen_rules(r));
        let got = respond(&path_request(&p, &rules));
        let (v, c) = model_eval(&p, &rules);
        assert_eq!(got, path_response(v, &c), "{p:?} {rules:?}");
        verdicts[v as usize] += 1;

        // I1, plus the shape of canonical paths.
        if !c.is_empty() {
            let (raw, canon) = (text(p.clone()), text(c.clone()));
            if model_prot(&raw, &rules) || model_prot(&canon, &rules) {
                protected += 1;
                let other = Rules {
                    protected: rules.protected.clone(),
                    safe: rules.safe.clone(),
                    ..gen_rules(r)
                };
                assert_ne!(got[1], 0, "I1 {p:?} {rules:?}");
                assert_ne!(respond(&path_request(&p, &other))[1], 0, "I1 {p:?} {other:?}");
            }
            assert!(canon.starts_with('/') && (canon == "/" || !canon.ends_with('/')));
            assert!(canon.split('/').skip(1).all(|s| canon == "/" || !["", ".", ".."].contains(&s)));
            // Canonicalization is idempotent.
            assert_eq!(respond(&path_request(&c, &Rules::default())), path_response(0, &c));
        }
    });
    assert_covered("path verdicts", &verdicts);
    assert_covered("I1 premises", &[protected]);
}

#[test]
fn each_policy_list_acts_in_its_turn() {
    // D5, stated on verdicts of the filter itself: a policy decides like the
    // first of its lists that denies when it is the only one.
    let mut hits = [[0; 4]; 2]; // server deny, global deny, not allowlisted, allow
    fuzz("path-turns", 12, 150_000, |r| {
        let (p, rules) = (gen_path(r), gen_rules(r));
        let base = Rules { protected: rules.protected.clone(), safe: rules.safe.clone(), ..Rules::default() };
        let eval = |rules: &Rules| respond(&path_request(&p, rules));
        let (got, mut want) = (eval(&rules), eval(&base));
        if want[1] == 0 {
            let denies = |alone: Rules| eval(&alone)[1] != 0;
            let listed = !rules.allow.is_empty();
            let (turn, verdict) = if denies(Rules { deny: rules.deny.clone(), ..base.clone() }) {
                (0, if listed { 7 } else { 8 })
            } else if denies(Rules {
                global_deny: rules.global_deny.clone(),
                global_allow_override: rules.global_allow_override.clone(),
                ..base.clone()
            }) {
                (1, 8)
            } else if denies(Rules { allow: rules.allow.clone(), ..base.clone() }) {
                (2, 6)
            } else {
                (3, 0)
            };
            want[1] = verdict;
            hits[listed as usize][turn] += 1;
        }
        assert_eq!(got, want, "{p:?} {rules:?}");
    });
    let [default, allowlist] = hits;
    assert_eq!(default[2], 0, "an empty allowlist misses nothing");
    assert_covered("default server/global/allow", &[default[0], default[1], default[3]]);
    assert_covered("allowlist server/global/miss/allow", &allowlist);
}

#[test]
fn i2_adding_denials_never_grants() {
    let mut hits = [0; 4]; // default mode, then allowlist mode
    fuzz("I2", 4, 150_000, |r| {
        let (p, rules) = (gen_path(r), gen_rules(r));
        let mut stricter = rules.clone();
        stricter.deny.extend(gen_globs(r, 2));
        stricter.global_deny.extend(gen_globs(r, 2));
        stricter.protected.extend(gen_globs(r, 2));
        let before = respond(&path_request(&p, &rules))[1];
        let after = respond(&path_request(&p, &stricter))[1];
        assert!(after != 0 || before == 0, "I2 {p:?} {rules:?} {stricter:?}");
        if before == 0 {
            hits[2 * !rules.allow.is_empty() as usize + (after == 0) as usize] += 1;
        }
    });
    assert_covered("I2 allow then deny/allow", &hits);
}

#[test]
fn i2_server_deny_is_final() {
    // Past steps 1 to 6 a server deny match fixes the verdict, whatever the
    // global lists and the allowlist hold. Does not use the EVAL model.
    // Default then allowlist mode, then matches the other lists would have
    // allowed: exempted by the override, or allowlisted.
    let mut hits = [0; 4];
    fuzz("I2-server-deny", 15, 150_000, |r| {
        let (p, rules) = (gen_path(r), gen_rules(r));
        let base = Rules { protected: rules.protected.clone(), safe: rules.safe.clone(), ..Rules::default() };
        let passed = respond(&path_request(&p, &base));
        if passed[1] != 0 {
            return;
        }
        let c = text(passed[4..].to_vec());
        if !model_any(&rules.deny, &c) {
            return;
        }
        let listed = !rules.allow.is_empty();
        let want = path_response(if listed { 7 } else { 8 }, c.as_bytes());
        assert_eq!(respond(&path_request(&p, &rules)), want, "I2 {p:?} {rules:?}");
        hits[listed as usize] += 1;
        hits[2] += model_any(&rules.global_allow_override, &c) as usize;
        hits[3] += model_any(&rules.allow, &c) as usize;
    });
    assert_covered("I2 server deny default/allowlist/override/member", &hits);
}

#[test]
fn lexer_agrees_with_model() {
    let mut codes = [0; 13];
    fuzz("lexer", 5, 400_000, |r| {
        let cmd = gen_cmd(r);
        let got = respond(&lex_request(&cmd));
        let shown = String::from_utf8_lossy(&cmd).into_owned();
        match model_lex(&cmd) {
            Ok(segs) if model_within_limits(&segs) => {
                assert_eq!(got, lexed_response(&segs), "{shown:?}");
                assert!(segs.iter().all(|s| !s.is_empty()));
                assert!(!cmd.iter().any(|&b| model_forbidden(b)), "{shown:?}");
                codes[0] += 1;
            }
            Ok(_) => assert_eq!(got, [3], "{shown:?}"),
            Err((code, detail)) => {
                assert_eq!(got, [0, code, detail], "{shown:?}");
                codes[code as usize] += 1;
            }
        }
    });
    assert_covered("lexer codes", &codes);
}

#[test]
fn lexer_never_gets_past_a_forbidden_byte() {
    // Whatever surrounds it, a forbidden byte ends the scan: what follows is
    // never seen, and only an error the prefix already implies may win.
    let forbidden: Vec<u8> = (0..=u8::MAX).filter(|&b| model_forbidden(b)).collect();
    let mut hits = [0; 2];
    fuzz("lexer-forbidden", 13, 200_000, |r| {
        let mut cmd = gen_cmd(r);
        let b = forbidden[r.below(forbidden.len())];
        cmd.push(b);
        let got = respond(&lex_request(&cmd));
        assert!(got.len() == 3 && got[1] != 0, "{cmd:?}");
        assert!(![9, 10, 11].contains(&got[1]), "end-of-input error won: {cmd:?}");
        cmd.extend(gen_cmd(r));
        assert_eq!(respond(&lex_request(&cmd)), got, "{cmd:?}");
        hits[(got[1..] == [12, b]) as usize] += 1;
    });
    assert_covered("forbidden earlier error/rejected", &hits);
}

#[test]
fn lexer_inverts_quoting() {
    let mut hits = [0; 2];
    fuzz("lexer-roundtrip", 6, 100_000, |r| {
        let mut segs: Segs = (0..1 + r.below(4))
            .map(|_| (0..1 + r.below(4)).map(|_| r.bytes(6)).collect())
            .collect();
        if r.chance(70) {
            segs.iter_mut().flatten().for_each(|tok| tok.retain(|&b| !model_forbidden(b)));
        }
        let mut cmd = Vec::new();
        for (i, seg) in segs.iter().enumerate() {
            if i > 0 {
                cmd.push(b'|');
            }
            for tok in seg {
                cmd.push(b' ');
                // Single quotes hold everything but themselves and the
                // forbidden control bytes.
                cmd.push(b'\'');
                for &b in tok {
                    if b == b'\'' {
                        cmd.extend(b"'\"'\"'");
                    } else {
                        cmd.push(b);
                    }
                }
                cmd.push(b'\'');
            }
            if r.chance(30) {
                cmd.extend(r.pick::<[u8]>(&[b" 2>/dev/null", b" >&1", b" &>> /dev/null", b" "]));
            }
        }
        let bad = segs.iter().flatten().flatten().find(|&&b| model_forbidden(b));
        let want = bad.map_or_else(|| lexed_response(&segs), |&b| vec![0, 12, b]);
        assert_eq!(respond(&lex_request(&cmd)), want, "{cmd:?}");
        hits[bad.is_some() as usize] += 1;
    });
    assert_covered("quoting lexed/rejected", &hits);
}

#[test]
fn aggregate_agrees_with_model_and_keeps_i3_i4() {
    // Deny, approval, allow, count mismatch, then I4: raw hit, secret class
    // without and with a raw hit.
    let mut hits = [0; 7];
    fuzz("aggregate+I3+I4", 7, 300_000, |r| {
        let cmd = gen_cmd(r);
        let lexed = model_lex(&cmd);
        // Usually the right count, and often all reads, so ALLOW is reachable.
        let mut n = lexed.as_ref().map_or(1, |s| s.len()).min(64);
        if r.chance(10) {
            n = r.below(5);
        }
        let top = [1, 2, 3, 6][r.below(4)];
        let cls: Vec<u8> = (0..n).map(|_| r.below(top) as u8).collect();
        let hit = r.chance(50);

        let got = respond(&agg_request(&cmd, hit as u8, &cls));
        let shown = String::from_utf8_lossy(&cmd).into_owned();
        assert_eq!(got, model_aggregate(&cmd, hit, &cls), "{shown:?} {hit} {cls:?}");
        if got == [5] {
            hits[3] += 1;
            return;
        }
        if got.len() == 1 {
            return;
        }
        hits[got[1] as usize] += 1;

        let valid = std::str::from_utf8(&cmd).is_ok_and(|t| !t.trim().is_empty());
        let runnable = valid && lexed.is_ok_and(|s| !s.is_empty());
        let all_read = cls.iter().all(|&c| c == 0);
        assert_eq!(got[1] == 2, runnable && all_read && !hit, "I3 {shown:?} {hit} {cls:?}");
        if hit {
            hits[4] += 1;
            assert_eq!([got[1], got[3]], [0, 1], "I4.1 {shown:?} {cls:?}");
        }
        if let Some(k) = cls.iter().position(|&c| c == 5).filter(|_| runnable) {
            hits[5 + hit as usize] += 1;
            assert_eq!([got[1], got[3], got[6], got[7]], [0, 1, 0, k as u8], "I4.2 {shown:?} {hit} {cls:?}");
        }
    });
    assert_covered("aggregate", &hits);
}

#[test]
fn raw_hit_changes_only_the_verdict() {
    let mut hits = [0; 7]; // by cause, then statuses
    fuzz("raw-hit", 14, 200_000, |r| {
        let cmd = gen_cmd(r);
        let n = match model_lex(&cmd) {
            Ok(segs) if r.chance(90) => segs.len().min(64),
            _ => r.below(4),
        };
        let cls: Vec<u8> = (0..n).map(|_| r.below(6) as u8).collect();
        let clear = respond(&agg_request(&cmd, 0, &cls));
        let raw = respond(&agg_request(&cmd, 1, &cls));
        if clear[0] != 0 {
            assert_eq!(raw, clear, "status {cmd:?} {cls:?}");
            hits[5] += 1;
            return;
        }
        assert_eq!(raw[..4], [0, 0, 3, 1], "{cmd:?} {cls:?}");
        assert_eq!(raw[4..6], clear[4..6], "cause and code {cmd:?} {cls:?}");
        // Without the flag, a secret deny already names the secret segment.
        let index = if clear[3] == 1 { &clear[6..] } else { &[0xFF, 0xFF] };
        assert_eq!(&raw[6..], index, "{cmd:?} {cls:?}");
        hits[clear[4] as usize] += 1;
        hits[6] += (raw != clear) as usize;
    });
    assert_covered("raw-hit causes/status/changed", &hits);
}

/// Checks the response invariants that hold for every body.
fn check_response(body: &[u8]) -> u8 {
    let out = respond(body);
    assert!(!out.is_empty() && out.len() <= MAX_FRAME && out[0] <= 5);
    assert!(out[0] == 0 || out.len() == 1, "non-OK carries no payload");
    assert_eq!(out[0] == 2, !(1..=3).contains(&body[0]), "UNKNOWN_OPCODE precedence");
    if out[0] == 0 {
        match body[0] {
            1 => assert!(out[1] <= 8 && out.len() == 4 + usize::from(out[2]) * 256 + usize::from(out[3])),
            2 => assert!(out[1] <= 12 && (out[1] == 0 || out.len() == 3)),
            _ => assert!(out.len() == 8 && out[1] <= 2 && out[2] <= 3 && out[3] <= 2 && out[4] <= 4 && out[5] <= 12),
        }
    }
    assert_eq!(respond(body), out, "deterministic");
    out[0]
}

#[test]
fn arbitrary_and_mutated_frames_never_panic() {
    let mut statuses = [0; 6];
    fuzz("frames", 8, 400_000, |r| {
        let mut body = gen_request(r);
        if r.chance(15) {
            body = r.bytes(64);
            body.insert(0, r.below(5) as u8);
        }
        for _ in 0..r.below(4) {
            let at = r.below(body.len());
            match r.below(5) {
                0 => body[at] = r.next() as u8,
                1 => body[at] ^= 1 << r.below(8),
                2 => body.insert(at, r.next() as u8),
                3 if body.len() > 1 => {
                    body.remove(at);
                }
                _ => {
                    // Adjusts a byte by one: hits length and count fields.
                    body[at] = body[at].wrapping_add([1, 255][r.below(2)]);
                }
            }
        }
        statuses[check_response(&body) as usize] += 1;
    });
    assert_covered("frame statuses", &[&statuses[..3], &statuses[4..]].concat());
}

#[test]
fn truncated_or_extended_requests_are_malformed() {
    fuzz("cut-extend", 9, 100_000, |r| {
        let body = gen_request(r);
        if body.len() > 1 {
            let cut = 1 + r.below(body.len() - 1);
            assert_eq!(respond(&body[..cut]), [1], "{body:?} cut at {cut}");
        }
        let mut longer = body;
        longer.extend(r.bytes(4));
        longer.push(0);
        assert_eq!(respond(&longer), [1]);
    });
}

#[test]
fn large_frames_never_panic() {
    fuzz("large-frames", 10, 2_000, |r| {
        let big = |r: &mut Rng, max: usize, items: &[&[u8]]| {
            let n = r.below(max);
            let mut out = Vec::with_capacity(n + 32);
            while out.len() < n {
                out.extend(r.pick(items));
            }
            out
        };
        let body = match r.below(4) {
            0 => {
                let mut b = r.bytes(MAX_FRAME - 1);
                b.insert(0, r.below(5) as u8);
                b
            }
            1 => lex_request(&big(r, 25_500, TAME)),
            2 => {
                let items = if r.chance(50) { TAME } else { SHELL };
                let cmd = big(r, 25_500, items);
                let n = r.below(66);
                agg_request(&cmd, r.below(2) as u8, &vec![r.below(6) as u8; n])
            }
            _ => {
                let mut rules = gen_rules(r);
                for _ in 0..r.below(200) {
                    let g = big(r, 258, GLOB);
                    let list = [&mut rules.protected, &mut rules.deny, &mut rules.allow];
                    list.into_iter().nth(r.below(3)).unwrap().push(g);
                }
                path_request(&[b"/".to_vec(), big(r, 4_150, PATH)].concat(), &rules)
            }
        };
        if body.len() <= MAX_FRAME {
            check_response(&body);
        }
    });
}

/// A reader that returns short reads and spurious interrupts.
struct Choppy<'a> {
    data: &'a [u8],
    rng: Rng,
}

impl std::io::Read for Choppy<'_> {
    fn read(&mut self, buf: &mut [u8]) -> std::io::Result<usize> {
        if self.rng.chance(20) {
            return Err(std::io::ErrorKind::Interrupted.into());
        }
        let n = (1 + self.rng.below(9)).min(buf.len()).min(self.data.len());
        buf[..n].copy_from_slice(&self.data[..n]);
        self.data = &self.data[n..];
        Ok(n)
    }
}

#[test]
fn wrapper_answers_exactly_the_complete_frames() {
    let mut ends = [0; 2];
    fuzz("wrapper", 11, 40_000, |r| {
        let bodies: Vec<_> = (0..r.below(5)).map(|_| gen_request(r)).collect();
        let mut stream: Vec<u8> = bodies.iter().flat_map(|b| frame(b)).collect();
        match r.below(4) {
            0 => stream.truncate(r.below(stream.len() + 1)),
            1 => stream.extend([[0, 0, 0, 0, 9], [0, 1, 0, 1, 9], [255; 5]][r.below(3)]),
            _ => {}
        }
        // Expected: the responses of the frames that fit, and a clean end only
        // when they use up the stream.
        let (mut want, mut used) = (Vec::new(), 0);
        for b in &bodies {
            if used + 4 + b.len() > stream.len() {
                break;
            }
            used += 4 + b.len();
            want.extend(frame(&respond(b)));
        }
        let clean = used == stream.len();
        let mut out = Vec::new();
        let end = run(&mut Choppy { data: &stream, rng: Rng(r.next()) }, &mut out).unwrap();
        assert_eq!(end, if clean { End::Clean } else { End::BadFrame });
        assert_eq!(out, want);
        ends[clean as usize] += 1;
    });
    assert_covered("wrapper bad/clean", &ends);
}
