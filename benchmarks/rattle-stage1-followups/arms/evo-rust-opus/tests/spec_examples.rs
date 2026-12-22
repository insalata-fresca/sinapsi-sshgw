//! Every example and stated edge case of the specification and of deltas D1 to
//! D4, in section order.

mod common;
use common::*;
use gate_filter::aggregate::{Class, MAX_SEGMENTS, MAX_TOKENS};
use gate_filter::glob::{matches, tokenize, Token};
use gate_filter::units::{is_blank, key, lower};
use gate_filter::wire::*;

fn glob(g: &str, s: &str) -> bool {
    let got = matches(g, &key(s));
    assert_eq!(got, model_match(g, s), "model disagrees on {g:?} / {s:?}");
    got
}

fn lexed(segs: &[&[&[u8]]]) -> Vec<u8> {
    let segs: Vec<Vec<Vec<u8>>> =
        segs.iter().map(|s| s.iter().map(|t| t.to_vec()).collect()).collect();
    lexed_response(&segs)
}

fn check_lex(cmd: &[u8], want: Vec<u8>) {
    let shown = String::from_utf8_lossy(cmd);
    assert_eq!(respond(&lex_request(cmd)), want, "{shown:?}");
    let model = match model_lex(cmd) {
        Ok(segs) => lexed_response(&segs),
        Err((code, detail)) => vec![0, code, detail],
    };
    assert_eq!(model, want, "model on {shown:?}");
}

fn check_lex_err(cmd: &[u8], code: u8, detail: u8) {
    check_lex(cmd, vec![0, code, detail]);
}

fn agg(cmd: &[u8], hit: u8, cls: &[u8]) -> Vec<u8> {
    let got = respond(&agg_request(cmd, hit, cls));
    assert_eq!(got, model_aggregate(cmd, hit == 1, cls), "model on {cmd:?} {hit} {cls:?}");
    got
}

// ---------- section 3 ----------

#[test]
fn lower_matches_the_table_for_every_unit() {
    assert_eq!(table().len(), 1172);
    for u in 0..=u16::MAX {
        assert_eq!(lower(u), *table().get(&u).unwrap_or(&u), "U+{u:04X}");
    }
    assert_eq!(lower(b'A' as u16), b'a' as u16);
    assert_eq!(lower(0x212A), b'k' as u16);
    assert_eq!(lower(0x0130), 0x0130);
    assert!((0xD800..=0xDFFF).all(|u| lower(u) == u));
}

#[test]
fn key_uses_utf16_units_and_leaves_supplementary_scalars_alone() {
    assert_eq!(key("A\u{212A}\u{0130}"), [0x61, 0x6B, 0x0130]);
    assert_eq!(key("\u{10400}"), [0xD801, 0xDC00]);
    assert_eq!(key("\u{1F600}"), [0xD83D, 0xDE00]);
    assert_eq!(key("\u{FFFF}\u{10000}\u{10FFFF}"), [0xFFFF, 0xD800, 0xDC00, 0xDBFF, 0xDFFF]);
}

#[test]
fn blank_is_exactly_the_listed_scalars() {
    assert!(is_blank(""));
    let listed = |c: u32| {
        matches!(c, 0x9..=0xD | 0x20 | 0x85 | 0xA0 | 0x1680 | 0x2000..=0x200A)
            || [0x2028, 0x2029, 0x202F, 0x205F, 0x3000].contains(&c)
    };
    for c in '\0'..=char::MAX {
        assert_eq!(is_blank(c.encode_utf8(&mut [0; 4])), listed(c as u32), "U+{:04X}", c as u32);
    }
    assert!(!is_blank(" a "));
}

// ---------- section 4 ----------

#[test]
fn glob_tokens() {
    use Token::*;
    assert_eq!(tokenize("*"), [Star]);
    assert_eq!(tokenize("**"), [DStar]);
    assert_eq!(tokenize("***"), [DStar, Star]);
    assert_eq!(tokenize("****"), [DStar, DStar]);
    assert_eq!(tokenize("*a**?"), [Star, Lit(0x61), DStar, QMark]);
    assert_eq!(tokenize("[]\\"), [Lit(0x5B), Lit(0x5D), Lit(0x5C)]);
}

#[test]
fn glob_table() {
    let cases: &[(&str, &str, bool)] = &[
        ("/demo/**", "/demo/a\nb", false),
        ("/demo/*", "/demo/a\nb", true),
        ("/demo/**", "/demo/a\n", true),
        ("/demo/**", "/demo/a\n\n", false),
        ("/demo/*", "/demo/", true),
        ("**/x", "/x", true),
        ("/demo/?", "/demo/\u{1F600}", false),
        ("/demo/??", "/demo/\u{1F600}", true),
        ("**/*.key", "/demo/a.\u{212A}ey", true),
        ("/i", "/\u{130}", false),
        ("/DEMO/A", "/demo/a", true),
        ("", "", true),
        ("", "\n", true),
    ];
    for &(g, s, want) in cases {
        assert_eq!(glob(g, s), want, "{g:?} / {s:?}");
    }
}

#[test]
fn glob_edges() {
    let cases: &[(&str, &str, bool)] = &[
        ("", "\n\n", false),
        ("", "a", false),
        ("a", "a\n", true),
        ("a", "a\n\n", false),
        ("a\n", "a\n", true),
        ("a\n", "a\n\n", true),
        ("a?", "a\n", true),
        ("a?", "a\n\n", true),
        ("a?", "a/", false),
        ("*", "\n\n\n", true),
        ("*", "a/b", false),
        ("*", "a/\n", false),
        ("**", "a/b/c", true),
        ("**", "\na", false),
        ("***", "a/b\nc", true),
        ("***", "a\n/b", false),
        ("**\n**", "/a\n/b", true),
        ("a*b*c", "aXbXbXc", true),
        ("a*b*c", "aXbXbX", false),
        ("a**b*c", "a/b/b/xc", false),
        ("a**b*c", "a/b/b/xbc", true),
        ("*?", "", false),
        ("*?", "a", true),
        ("[a]", "[a]", true),
        ("[a]", "a", false),
        ("\\*", "\\x", true),
        ("/\u{130}", "/\u{130}", true),
        ("/\u{130}", "/i", false),
        ("/k", "/\u{212A}", true),
        ("/\u{212A}", "/K", true),
        ("/\u{10400}", "/\u{10428}", false),
        ("/\u{1F600}", "/\u{1F600}", true),
        ("?\u{1F600}", "a\u{1F600}", true),
        ("/\u{3A3}", "/\u{3C3}", true),
        ("/\u{3A3}", "/\u{3C2}", false),
        ("*x", "/x", false),
        ("a", "", false),
    ];
    for &(g, s, want) in cases {
        assert_eq!(glob(g, s), want, "{g:?} / {s:?}");
    }
}

#[test]
fn glob_subtree_root() {
    let cases: &[(&str, &str, bool)] = &[
        ("/demo/**", "/demo", true),
        ("/demo/**", "/demo/", true),
        ("/demo/**", "/DEMO", true),
        ("/demo/**", "/demo\n", true),
        ("/demo/**", "/demo\n\n", false),
        ("/demo/**", "/demo/\n", true),
        ("/demo/**", "/demo/\n\n", false),
        ("/demo/**", "/demo\n/", false),
        ("/demo/**", "/demox", false),
        ("/demo/**", "/dem", false),
        ("/demo/**", "", false),
        // A token of the prefix may consume an LF itself, before the free one.
        ("/demo?/**", "/demo\n", true),
        ("/demo?/**", "/demo\n\n", true),
        ("/demo?/**", "/demo\n\n\n", false),
        ("/demo*/**", "/demo\n\n\n", true),
        ("/demo\n/**", "/demo", false),
        ("/demo\n/**", "/demo\n\n", true),
        // The suffix must be exactly `/` and one DSTAR, after a nonempty prefix.
        ("/**", "", false),
        ("/**", "\n", false),
        ("/**", "/", true),
        ("//**", "/", true),
        ("//**", "", false),
        ("/demo/***", "/demo", false),
        ("/demo/***", "/demo/", true),
        ("/demo/****", "/demo", false),
        ("/demo/****", "/demo/", true),
        ("/demo/*", "/demo", false),
        ("/demo**", "/demo", true),
        ("/demo/**/", "/demo", false),
        ("/demo/**/x", "/demo/x", false),
        ("/demo/**/x", "/demo//x", true),
        ("/demo/**/x", "/demox", false),
        ("/demo/**a", "/demo", false),
        // The rule is not recursive, and no inner token becomes optional.
        ("/demo/**/**", "/demo", false),
        ("/demo/**/**", "/demo/", true),
        ("/demo/**/**", "/demo/a", true),
        ("/a/**/b/**", "/a/b", false),
        ("/a/**/b/**", "/a//b", true),
        ("/a/**/b/**", "/a/x/b", true),
        // A nonempty prefix may match the empty sequence.
        ("**/**", "", true),
        ("*/**", "", true),
        ("*/**", "\n", true),
        ("*/**", "a", true),
        ("?/**", "", false),
        ("**/.keys/**", "/a/.keys", true),
        ("**/.keys/**", "/a/x.keys", false),
    ];
    for &(g, s, want) in cases {
        assert_eq!(glob(g, s), want, "{g:?} / {s:?}");
    }
}

// ---------- section 5 ----------

fn demo_rules() -> Rules {
    Rules {
        protected: owned(&["/demo/dev/**", "**/.demo-keys/**"]),
        safe: owned(&["/demo/dev/null"]),
        global_deny: owned(&["**/secrets/**"]),
        global_allow_override: owned(&["**/app/**/*.conf"]),
        allow: vec![],
        deny: owned(&["/demo/private/**"]),
    }
}

fn check_path(p: &[u8], rules: &Rules, verdict: u8, canonical: &[u8]) {
    let shown = String::from_utf8_lossy(p);
    let want = path_response(verdict, canonical);
    assert_eq!(respond(&path_request(p, rules)), want, "{shown:?}");
    assert_eq!(model_eval(p, rules), (verdict, canonical.to_vec()), "model on {shown:?}");
}

#[test]
fn path_table() {
    let r = demo_rules();
    let cases: &[(&[u8], u8, &[u8])] = &[
        (b"/demo/dev/null", 0, b"/demo/dev/null"),
        (b"/DEMO/DEV/NULL", 0, b"/DEMO/DEV/NULL"),
        (b"/demo/dev/null/", 5, b"/demo/dev/null"),
        (b"/demo/dev/./null", 5, b"/demo/dev/null"),
        (b"/demo/dev/null\n", 5, b"/demo/dev/null\n"),
        (b"/demo/x/../.demo-keys/../ok", 5, b"/demo/ok"),
        (b"/demo/secrets/token.txt", 8, b"/demo/secrets/token.txt"),
        (b"/demo/secrets/app/a/b.conf", 0, b"/demo/secrets/app/a/b.conf"),
        (b"/a//b/./c/", 0, b"/a/b/c"),
        (b"/a/..", 0, b"/"),
        (b"/..", 4, b""),
        (b"demo", 1, b""),
        (b"\xFF", 1, b""),
        (b"/x\xFF", 2, b""),
        (b"/a]", 3, b""),
        // Beyond the table.
        (b"", 1, b""),
        (b"/", 0, b"/"),
        (b"///", 0, b"/"),
        (b"/a/../..", 4, b""),
        (b"/../a", 4, b""),
        (b"/...", 0, b"/..."),
        (b"/a/.. /b", 0, b"/a/.. /b"),
        (b"/..\n", 0, b"/..\n"),
        (b"/*\xFF", 2, b""),
        (b"/../*", 3, b""),
        (b"/a[", 3, b""),
        (b"/a?", 3, b""),
        (b"/a*", 3, b""),
        (b"/\xED\xA0\x80", 2, b""),
        (b"/\xC0\xAF", 2, b""),
        (b"/\xF4\x90\x80\x80", 2, b""),
        (b"/\xE2\x82", 2, b""),
        (b"/a\\b\x00c", 0, b"/a\\b\x00c"),
        (b"/demo/private/x", 8, b"/demo/private/x"),
        // The override does not lift the server `deny`.
        (b"/demo/private/app/x/y.conf", 8, b"/demo/private/app/x/y.conf"),
        (b"/demo/\xC3\x89/", 0, b"/demo/\xC3\x89"),
    ];
    for &(p, v, c) in cases {
        check_path(p, &r, v, c);
    }
}

#[test]
fn path_allowlist_mode() {
    let r = Rules { allow: owned(&["/demo/**"]), ..demo_rules() };
    check_path(b"/demo/secrets/token.txt", &r, 8, b"/demo/secrets/token.txt");
    check_path(b"/demo/secrets/app/a/b.conf", &r, 0, b"/demo/secrets/app/a/b.conf");
    // A global match wins over an allow miss; the override grants no membership.
    check_path(b"/other/secrets/x", &r, 8, b"/other/secrets/x");
    check_path(b"/other/secrets/app/a/b.conf", &r, 6, b"/other/secrets/app/a/b.conf");
    check_path(b"/demo/private/x", &r, 7, b"/demo/private/x");
    check_path(b"/other", &r, 6, b"/other");
    check_path(b"/demo/dev/tty", &r, 5, b"/demo/dev/tty");
    // The override does not lift `deny`, and `deny` wins over an allow miss.
    check_path(b"/demo/private/app/x/y.conf", &r, 7, b"/demo/private/app/x/y.conf");
    let elsewhere = Rules { allow: owned(&["/x"]), ..r };
    check_path(b"/demo/private/secrets/x", &elsewhere, 7, b"/demo/private/secrets/x");
}

#[test]
fn path_global_exclusions_table() {
    let cases: [(&[&str], &[&str], &[&str], &[&str], u8); 7] = [
        (&["/demo"], &[], &["/demo"], &[], 8),
        (&["/demo/**"], &[], &["/x"], &[], 8),
        (&["/demo"], &[], &["/demo"], &["/demo"], 7),
        (&["/demo/**"], &["/demo"], &["/x"], &[], 6),
        (&["/demo/**"], &["/demo/**"], &["/demo/**"], &[], 0),
        (&["/demo"], &["/demo"], &["/demo"], &["/demo"], 7),
        (&[], &["/demo"], &[], &["/demo"], 8),
    ];
    for (global_deny, global_allow_override, allow, deny, v) in cases {
        let r = Rules {
            global_deny: owned(global_deny),
            global_allow_override: owned(global_allow_override),
            allow: owned(allow),
            deny: owned(deny),
            ..Rules::default()
        };
        check_path(b"/demo", &r, v, b"/demo");
    }
}

#[test]
fn path_server_deny_table() {
    // protected, deny, globalDeny, globalAllowOverride, allow.
    let cases: [([&[&str]; 5], u8); 7] = [
        ([&[], &["/demo"], &[], &["/demo"], &[]], 8),
        ([&[], &["/demo/**"], &["/demo/**"], &["/demo/**"], &[]], 8),
        ([&[], &["/demo/**"], &[], &["/demo/**"], &["/x"]], 7),
        ([&[], &["/demo/**"], &["/demo/**"], &[], &["/demo/**"]], 7),
        ([&[], &[], &["/demo/**"], &["/demo"], &["/x"]], 6),
        ([&[], &[], &["/demo/**"], &["/demo"], &["/demo/**"]], 0),
        ([&["/demo/**"], &["/demo/**"], &[], &["/demo/**"], &["/demo/**"]], 5),
    ];
    for (lists, v) in cases {
        let [protected, deny, global_deny, global_allow_override, allow] = lists.map(owned);
        let r = Rules { protected, deny, global_deny, global_allow_override, allow, safe: vec![] };
        check_path(b"/demo", &r, v, b"/demo");
    }
}

#[test]
fn path_precedence_for_every_combination_of_matches() {
    // Each list is empty, misses, or matches. Written as a first-return rule.
    let list = |state: usize| owned([&[][..], &["/miss"], &["/demo"]][state]);
    for n in 0..3usize.pow(5) {
        let [p, g, o, a, d] = [81, 27, 9, 3, 1].map(|place| n / place % 3);
        let r = Rules {
            protected: list(p),
            global_deny: list(g),
            global_allow_override: list(o),
            allow: list(a),
            deny: list(d),
            ..Rules::default()
        };
        let want = if p == 2 {
            5
        } else if d == 2 {
            if a == 0 { 8 } else { 7 }
        } else if g == 2 && o != 2 {
            8
        } else if a == 1 {
            6
        } else {
            0
        };
        check_path(b"/x/..//Demo/", &r, want, b"/Demo");
    }
}

#[test]
fn path_lists_after_protected_see_only_the_canonical_path() {
    let base = Rules { allow: owned(&["/demo"]), ..Rules::default() };
    // The raw spelling alone triggers neither deny list nor the override.
    let denied = Rules { global_deny: owned(&["/x/**"]), ..base.clone() };
    check_path(b"/x/../demo", &denied, 0, b"/demo");
    let server = Rules { deny: owned(&["/x/**"]), ..base.clone() };
    check_path(b"/x/../demo", &server, 0, b"/demo");
    let lifted = Rules {
        global_deny: owned(&["/demo"]),
        global_allow_override: owned(&["/x/**"]),
        ..base
    };
    check_path(b"/x/../demo", &lifted, 8, b"/demo");
}

#[test]
fn path_safe_entry_compares_folded_units() {
    let r = Rules { protected: owned(&["**"]), safe: owned(&["/k"]), ..Rules::default() };
    check_path("/\u{212A}".as_bytes(), &r, 0, "/\u{212A}".as_bytes());
    check_path(b"/K", &r, 0, b"/K");
    check_path(b"/k/", &r, 5, b"/k");
    check_path(b"/j", &r, 5, b"/j");
}

#[test]
fn path_empty_policy_allows() {
    check_path(b"/x", &Rules::default(), 0, b"/x");
}

#[test]
fn path_subtree_root_table() {
    let protected = |g: &str| Rules { protected: owned(&[g]), ..Rules::default() };
    let cases: &[(&str, &[u8], u8, &[u8])] = &[
        ("/demo/**", b"/demo", 5, b"/demo"),
        ("/demo/**", b"/demo/", 5, b"/demo"),
        ("/D?mo/**", b"/demo\n", 5, b"/demo\n"),
        ("/demo/**", b"/demo\n\n", 0, b"/demo\n\n"),
        ("/demo/**", b"/demo/a\nb", 0, b"/demo/a\nb"),
        ("/demo/**/**", b"/demo", 0, b"/demo"),
        ("/demo/***", b"/demo", 0, b"/demo"),
        ("/demo/**", b"/a/../demo", 5, b"/demo"),
        // Beyond the table: only the raw spelling reaches the protected root.
        ("/demo/x/../**", b"/demo/x/..", 5, b"/demo"),
        ("/**", b"/", 5, b"/"),
    ];
    for &(g, p, v, c) in cases {
        check_path(p, &protected(g), v, c);
    }

    let g = || owned(&["/demo/**"]);
    let safe = Rules { safe: owned(&["/demo"]), ..protected("/demo/**") };
    check_path(b"/demo/", &safe, 5, b"/demo");
    check_path(b"/demo", &safe, 0, b"/demo");
    check_path(b"/demo", &Rules { allow: g(), ..Rules::default() }, 0, b"/demo");
    check_path(b"/demo", &Rules { global_deny: g(), ..Rules::default() }, 8, b"/demo");
    // The remaining two lists use the same matcher.
    check_path(b"/demo", &Rules { deny: g(), ..Rules::default() }, 8, b"/demo");
    check_path(b"/demo", &Rules { allow: g(), deny: g(), ..Rules::default() }, 7, b"/demo");
    let lifted = Rules { global_deny: g(), global_allow_override: g(), ..Rules::default() };
    check_path(b"/demo", &lifted, 0, b"/demo");
}

// ---------- section 6.1 and 6.2 ----------

#[test]
fn lexer_table() {
    check_lex(br#"a "\\" b"#, lexed(&[&[b"a", b"\\", b"b"]]));
    check_lex(br#"a"\q""#, lexed(&[&[b"a\\q"]]));
    check_lex_err(br#"a"\$""#, 2, b'$');
    check_lex(br#"a"b"c '' d"#, lexed(&[&[b"abc", b"", b"d"]]));
    check_lex(b"\"\"#", lexed(&[&[b"#"]]));
    check_lex_err(b"#a", 7, 0);
    check_lex(b"a#b", lexed(&[&[b"a#b"]]));
    check_lex(b"cat f 2>/dev/null | wc", lexed(&[&[b"cat", b"f"], &[b"wc"]]));
    check_lex(b"a >\t/dev/null", lexed(&[&[b"a"]]));
    check_lex(b"a >>/dev/null|b", lexed(&[&[b"a"], &[b"b"]]));
    check_lex(b"a >&2", lexed(&[&[b"a"]]));
    check_lex(b"a &>/dev/null", lexed(&[&[b"a"]]));
    check_lex_err(b"a &>&1", 3, 0);
    check_lex_err(b"a x>/dev/null", 6, 0);
    check_lex_err(b"\"a\">/dev/null", 6, 0);
    check_lex_err(b"a 1>2", 6, 0);
    check_lex_err(b"a >/dev/null;", 6, 0);
    check_lex_err(b"a||b", 5, 0);
    check_lex_err(b"| a", 5, 0);
    check_lex_err(b"a |", 10, 0);
    check_lex_err(b"ls * ;", 4, 0);
    check_lex_err(b"ls *|", 10, 0);
    check_lex_err(b"ls ~", 11, 0);
    check_lex_err(b"a=~", 11, 0);
    check_lex(b"'x'~", lexed(&[&[b"x~"]]));
    check_lex(b"ls \xFF\xFE", lexed(&[&[b"ls", b"\xFF\xFE"]]));
    check_lex_err(b"a\x00b", 12, 0x00); // superseded by D3
    check_lex(b"", lexed(&[]));
    check_lex(b"2>/dev/null", lexed(&[]));
}

#[test]
fn lexer_quoting() {
    check_lex_err(br#"a "\"" "#, 1, 0);
    check_lex_err(b"\"`\"", 2, b'`');
    check_lex(b"'$`\\\"|;&\n*~'", lexed(&[&[b"$`\\\"|;&\n*~"]]));
    check_lex(b"\"'|;&\n\r*?[~#<>(){}\"", lexed(&[&[b"'|;&\n\r*?[~#<>(){}"]]));
    check_lex(br#""\\\\""#, lexed(&[&[br"\\"]]));
    check_lex_err(br#""\\\"""#, 1, 0);
    check_lex_err(br#""\\$""#, 2, b'$');
    check_lex_err(br#""\"#, 9, 0);
    check_lex_err(br#""\\"#, 9, 0);
    check_lex_err(b"'a", 9, 0);
    check_lex_err(b"* 'a", 9, 0);
    check_lex_err(b"a | 'b", 9, 0);
    check_lex(b"''", lexed(&[&[b""]]));
    check_lex(b"''|\"\"", lexed(&[&[b""], &[b""]]));
}

#[test]
fn lexer_redirects() {
    check_lex(b"a 12>/dev/null b", lexed(&[&[b"a", b"b"]]));
    check_lex(b"a 2>&1 b", lexed(&[&[b"a", b"b"]]));
    check_lex(b"a 2>&12|b", lexed(&[&[b"a"], &[b"b"]]));
    check_lex(b"a2&>/dev/null", lexed(&[&[b"a2"]]));
    check_lex(b"a&>>/dev/null b", lexed(&[&[b"a", b"b"]]));
    check_lex(b"''&>/dev/null", lexed(&[&[b""]]));
    check_lex(b"a > \t /dev/null\tb", lexed(&[&[b"a", b"b"]]));
    check_lex(b">/dev/null>/dev/null", vec![0, 6, 0]);
    check_lex(b">/dev/null >/dev/null", lexed(&[]));
    check_lex(b"a 2 >/dev/null", lexed(&[&[b"a", b"2"]]));
    check_lex(b"a >&2 'x'", lexed(&[&[b"a", b"x"]]));
    for bad in [
        &b"a >"[..], b"a >>", b"a >>>/dev/null", b"a >& 1", b"a >&", b"a >&-", b"a >&1x",
        b"a >&1;", b"a > /dev/nul", b"a >/dev/nullx", b"a >/dev/null/", b"a >/dev/null\n",
        b"a >'/dev/null'", b"a >/DEV/NULL", b"''>/dev/null", b"'2'>/dev/null", b"2''>&1",
        b"a >> &1", b"a >/dev/null&", b"a >\n/dev/null", b"a=1>/dev/null",
    ] {
        check_lex_err(bad, 6, 0);
    }
    for bad in [
        &b"a &"[..], b"a && b", b"a & b", b"a &>", b"a &>x", b"a &>&", b"a &> /dev/nul",
        b"a &>/dev/null;", b"&", b"a &>>>/dev/null",
    ] {
        check_lex_err(bad, 3, 0);
    }
    check_lex_err(b"&>/dev/null | a", 5, 0);
    check_lex_err(b"a | 2>/dev/null", 10, 0);
    check_lex_err(b"* >/dev/null", 11, 0);
}

#[test]
fn lexer_dev_null_bounds() {
    // Every truncation of the target fails without reading past the end.
    let full = b"a >/dev/null";
    for end in 3..full.len() {
        check_lex_err(&full[..end], 6, 0);
        let amp = [b"a &", &full[2..end]].concat();
        check_lex_err(&amp, 3, 0);
    }
    check_lex(full, lexed(&[&[b"a"]]));
}

#[test]
fn lexer_boundary_byte_is_exact() {
    for b in 0..=u8::MAX {
        for cmd in [&b"a >/dev/null"[..], b"a >&1"] {
            let got = respond(&lex_request(&[cmd, &[b]].concat()));
            match b {
                b' ' | b'\t' => assert_eq!(got, lexed(&[&[b"a"]])),
                b'|' => assert_eq!(got, [0, 10, 0]),
                b'0'..=b'9' if cmd.ends_with(b"1") => assert_eq!(got, lexed(&[&[b"a"]])),
                _ => assert_eq!(got, [0, 6, 0], "{b:02X}"),
            }
        }
    }
}

#[test]
fn lexer_single_byte_classes() {
    for b in 0..=u8::MAX {
        let want = match b {
            b'\'' | b'"' => vec![0, 9, 0],
            b' ' | b'\t' => lexed(&[&[b"a"]]),
            b'&' => vec![0, 3, 0],
            b';' => vec![0, 4, 0],
            b'|' => vec![0, 10, 0],
            b'>' => vec![0, 6, 0],
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r' => {
                vec![0, 8, b]
            }
            b'*' | b'?' | b'[' => vec![0, 11, 0],
            0x00..=0x08 | 0x0B | 0x0C | 0x0E..=0x1F | 0x7F => vec![0, 12, b],
            _ => lexed(&[&[&[b'a', b]]]),
        };
        check_lex(&[b'a', b], want);
    }
}

#[test]
fn lexer_single_byte_classes_inside_quotes() {
    for q in [b'\'', b'"'] {
        for b in 0..=u8::MAX {
            let want = match b {
                0x00..=0x08 | 0x0B | 0x0C | 0x0E..=0x1F | 0x7F => vec![0, 12, b],
                b'$' | b'`' if q == b'"' => vec![0, 2, b],
                b'\\' if q == b'"' => vec![0, 1, 0], // it escapes the closing quote
                _ if b == q => vec![0, 9, 0],         // the last quote opens anew
                _ => lexed(&[&[&[b'a', b]]]),
            };
            check_lex(&[q, b'a', b, q], want);
        }
    }
}

#[test]
fn lexer_control_char_table() {
    check_lex_err(b"a\x00b", 12, 0x00);
    check_lex_err(b"'a\x1Fb'", 12, 0x1F);
    check_lex_err(b"\"a\x7F\"", 12, 0x7F);
    check_lex_err(b"*\"\x01", 12, 0x01);
    check_lex_err(b"\"\x5C\x7F\"", 12, 0x7F);
    check_lex_err(b"\"\x5C\"\x00", 1, 0);
    check_lex_err(b"\x5C\x00", 8, 0x5C);
    check_lex_err(b";/\x00", 4, 0);
    check_lex_err(b">/dev/null\x00", 6, 0);
    check_lex_err(b"&", 3, 0);
    check_lex(b"a\tb", lexed(&[&[b"a", b"b"]]));
    check_lex(b"'a\nb'", lexed(&[&[b"a\nb"]]));
    check_lex_err(b"a\rb", 8, 0x0D);
}

#[test]
fn lexer_control_char_precedence() {
    // Data in either quote mode, and high bytes everywhere, are untouched.
    check_lex(b"'\t\r\n' \"\t\r\n\"", lexed(&[&[b"\t\r\n", b"\t\r\n"]]));
    check_lex(b"\x80\x9F '\x80' \"\xFF\"", lexed(&[&[b"\x80\x9F", b"\x80", b"\xFF"]]));
    // It wins over every error found only at the end of the input.
    check_lex_err(b"'\x01", 12, 1);
    check_lex_err(b"a|\x01", 12, 1);
    check_lex_err(b"* ~ \x01", 12, 1);
    // The first offending byte wins.
    check_lex_err(b"\x02\x01", 12, 2);
    check_lex_err(b"\x01;", 12, 1);
    check_lex_err(b"\x01&", 12, 1);
    check_lex_err(b"\"$\x01\"", 2, b'$');
    check_lex_err(b"||\x01", 5, 0);
    check_lex_err(b"#\x01", 7, 0);
    check_lex_err(b"\n\x01", 8, b'\n');
    check_lex_err(b"\"\\\\\x01\"", 12, 1);
    // Redirections: rejected at the introducer, or resumed at the boundary.
    check_lex_err(b"a &>/dev/null\x01", 3, 0);
    check_lex_err(b"a &\x01", 3, 0);
    check_lex_err(b"a >\x01/dev/null", 6, 0);
    check_lex_err(b"a >&1\x01", 6, 0);
    check_lex_err(b"\x01>/dev/null", 12, 1);
    check_lex_err(b"a >/dev/null \x01", 12, 1);
    check_lex_err(b"a 2>&1|\x01", 12, 1);
}

#[test]
fn lexer_expansion_and_precedence() {
    check_lex(b"a~", lexed(&[&[b"a~"]]));
    check_lex(b"a]", lexed(&[&[b"a]"]]));
    check_lex(b"a='~'", lexed(&[&[b"a=~"]]));
    check_lex(b"'='~", lexed(&[&[b"=~"]]));
    check_lex(b"=''~", lexed(&[&[b"=~"]]));
    check_lex(b"''~", lexed(&[&[b"~"]]));
    check_lex(b"a=b~", lexed(&[&[b"a=b~"]]));
    check_lex_err(b"a|~", 11, 0);
    check_lex_err(b"a==~x", 11, 0);
    check_lex_err(b"2>&1 ~", 11, 0);
    check_lex_err(b"~ #", 7, 0);
    check_lex_err(b"* \"$", 2, b'$');
    check_lex_err(b"? x>y", 6, 0);
    check_lex_err(b"[ \n", 8, b'\n');
    check_lex_err(b"~ &", 3, 0);
    check_lex_err(b"* | | a", 5, 0);
    check_lex_err(b"a; $", 4, 0);
    check_lex_err(b"$ ;", 8, b'$');
    check_lex_err(b"a |#", 7, 0);
}

// ---------- section 6.4 ----------

const NONE: [u8; 2] = [0xFF, 0xFF];

fn verdict(fields: [u8; 5], decisive: [u8; 2]) -> Vec<u8> {
    [&[0][..], &fields, &decisive].concat()
}

#[test]
fn aggregate_examples() {
    assert_eq!(agg(b"a|b|c", 0, &[0, 2, 1]), verdict([1, 2, 0, 0, 0], [0, 2]));
    assert_eq!(agg(b"a|b|c", 0, &[4, 1, 5]), verdict([0, 3, 1, 0, 0], [0, 2]));
}

#[test]
fn aggregate_allows_reads() {
    let allow = verdict([2, 0, 0, 0, 0], NONE);
    assert_eq!(agg(b"cat f", 0, &[0]), allow);
    assert_eq!(agg(b"cat f | wc -l", 0, &[0, 0]), allow);
    assert_eq!(agg(b"cat f 2>/dev/null | wc", 0, &[0, 0]), allow);
    // All reads no longer suffice once there is a raw finding (D4).
    assert_eq!(agg(b"cat f", 1, &[0]), verdict([0, 3, 1, 0, 0], NONE));
    let wide = vec!["a"; MAX_SEGMENTS].join("|");
    assert_eq!(agg(wide.as_bytes(), 0, &[0; MAX_SEGMENTS]), allow);
}

#[test]
fn aggregate_dominance() {
    assert_eq!(agg(b"a|b", 0, &[3, 5]), verdict([0, 3, 1, 0, 0], [0, 1]));
    assert_eq!(agg(b"a|b", 0, &[5, 5]), verdict([0, 3, 1, 0, 0], [0, 0]));
    assert_eq!(agg(b"a|b", 0, &[3, 4]), verdict([0, 3, 2, 0, 0], [0, 0]));
    assert_eq!(agg(b"a|b|c", 0, &[2, 4, 1]), verdict([0, 3, 2, 0, 0], [0, 1]));
    assert_eq!(agg(b"a|b", 0, &[1, 0]), verdict([1, 1, 0, 0, 0], [0, 0]));
    assert_eq!(agg(b"a|b", 0, &[1, 2]), verdict([1, 2, 0, 0, 0], [0, 1]));
    assert_eq!(agg(b"a|b|c|d", 0, &[2, 1, 1, 0]), verdict([1, 2, 0, 0, 0], [0, 2]));
}

#[test]
fn aggregate_all_class_triples_match_the_model() {
    for n in 0..216 {
        let cls = [(n / 36) as u8, (n / 6 % 6) as u8, (n % 6) as u8];
        agg(b"a|b|c", 0, &cls);
        let secret = cls.iter().position(|&c| c == 5).map_or(NONE, |k| [0, k as u8]);
        assert_eq!(agg(b"a|b|c", 1, &cls), verdict([0, 3, 1, 0, 0], secret));
    }
}

#[test]
fn aggregate_fails_closed_before_classes() {
    assert_eq!(agg(b"a\xFF", 1, &[0]), verdict([0, 3, 1, 1, 0], NONE));
    assert_eq!(agg(b"", 1, &[]), verdict([0, 3, 1, 2, 0], NONE));
    assert_eq!(agg("\u{3000}\u{85} \n".as_bytes(), 1, &[0]), verdict([0, 3, 1, 2, 0], NONE));
    assert_eq!(agg(b"\xFF$", 0, &[0]), verdict([0, 3, 2, 1, 0], NONE));
    // U+200B and U+180E are not whitespace: they lex as a token.
    assert_eq!(agg("\u{200B}\u{180E}".as_bytes(), 0, &[0]), verdict([2, 0, 0, 0, 0], NONE));
    // U+3000 is blank alone but a token byte next to other text.
    assert_eq!(agg("\u{3000}|a".as_bytes(), 0, &[0, 0]), verdict([2, 0, 0, 0, 0], NONE));
    assert_eq!(agg(b"2>/dev/null", 0, &[5]), verdict([0, 3, 2, 4, 0], NONE));
    assert_eq!(agg(b"2>/dev/null", 1, &[5]), verdict([0, 3, 1, 4, 0], NONE));
    assert_eq!(agg(b"ls *", 0, &[0]), verdict([0, 3, 1, 3, 0x0B], NONE));
    assert_eq!(agg(b"ls *", 1, &[0]), verdict([0, 3, 1, 3, 0x0B], NONE));

    let failing: [(&[u8], u8); 11] = [
        (b"\"\\\"", 1), (b"\"$\"", 2), (b"a&", 3), (b"a;b", 4), (b"|", 5),
        (b"a>b", 6), (b"#", 7), (b"$x", 8), (b"'", 9), (b"a|", 10),
        (b"a\x7F", 12),
    ];
    for (cmd, code) in failing {
        assert_eq!(agg(cmd, 0, &[0]), verdict([0, 3, 2, 3, code], NONE));
        assert_eq!(agg(cmd, 1, &[0]), verdict([0, 3, 1, 3, code], NONE));
    }
}

#[test]
fn aggregate_control_char_table() {
    assert_eq!(agg(b"'\x00'", 0, &[]), verdict([0, 3, 2, 3, 0x0C], NONE));
    assert_eq!(agg(b"'\x00'", 1, &[]), verdict([0, 3, 1, 3, 0x0C], NONE));
    assert_eq!(agg(b"\x0B", 0, &[]), verdict([0, 3, 2, 2, 0], NONE));
    assert_eq!(agg(b"\xFF\x01", 0, &[]), verdict([0, 3, 2, 1, 0], NONE));
    // A blank command may hold forbidden bytes; next to text they are errors.
    assert_eq!(agg(b" \x0B\x0C", 1, &[]), verdict([0, 3, 1, 2, 0], NONE));
    assert_eq!(agg(b"a\x0B", 0, &[0]), verdict([0, 3, 2, 3, 0x0C], NONE));
    // U+001F is not whitespace, so it reaches the lexer.
    assert_eq!(agg(b"\x1F", 0, &[0]), verdict([0, 3, 2, 3, 0x0C], NONE));
    // Deferred expansion no longer decides the kind.
    assert_eq!(agg(b"* \x01", 0, &[0]), verdict([0, 3, 2, 3, 0x0C], NONE));
    // The error outranks a count mismatch and the output caps.
    assert_eq!(agg(b"a|b\x01", 0, &[0]), verdict([0, 3, 2, 3, 0x0C], NONE));
    let wide = [vec!["a"; MAX_SEGMENTS + 1].join("|").as_bytes(), b"\x01"].concat();
    assert_eq!(agg(&wide, 0, &[0]), verdict([0, 3, 2, 3, 0x0C], NONE));
    assert_eq!(respond(&lex_request(&wide)), [0, 12, 1]);
    // Input validation still comes first.
    assert_eq!(respond(&agg_request(b"\x01", 0, &[6])), [1]);
    assert_eq!(respond(&agg_request(b"\x01", 0, &[0; MAX_CLASSES + 1])), [3]);
    assert_eq!(respond(&lex_request(&vec![1; MAX_COMMAND + 1])), [3]);
}

#[test]
fn aggregate_raw_hit_table() {
    let secret = |cause, code, at| verdict([0, 3, 1, cause, code], at);
    assert_eq!(agg(b"a", 0, &[0]), verdict([2, 0, 0, 0, 0], NONE));
    assert_eq!(agg(b"a", 1, &[0]), secret(0, 0, NONE));
    assert_eq!(agg(b"a|b", 1, &[3, 1]), secret(0, 0, NONE));
    assert_eq!(agg(b"a|b|c", 1, &[3, 5, 5]), secret(0, 0, [0, 1]));
    assert_eq!(agg(b"a\x00", 1, &[5]), secret(3, 0x0C, NONE));
    assert_eq!(agg(b"\xFF", 1, &[]), secret(1, 0, NONE));
    assert_eq!(agg(b"\x0B", 1, &[5]), secret(2, 0, NONE));
    assert_eq!(agg(b"2>/dev/null", 1, &[]), secret(4, 0, NONE));
    assert_eq!(agg(b"a", 1, &[]), [5]);
}

#[test]
fn aggregate_raw_hit_edges() {
    let secret = |cause, code, at| verdict([0, 3, 1, cause, code], at);
    // An approval's index is dropped, an unknown never masks a secret, and
    // index zero and the last segment are reported.
    assert_eq!(agg(b"a|b", 1, &[1, 2]), secret(0, 0, NONE));
    assert_eq!(agg(b"a|b", 1, &[4, 5]), secret(0, 0, [0, 1]));
    assert_eq!(agg(b"a", 1, &[5]), secret(0, 0, [0, 0]));
    let wide = vec!["a"; MAX_SEGMENTS].join("|");
    let mut cls = [0; MAX_SEGMENTS];
    cls[MAX_SEGMENTS - 1] = 5;
    assert_eq!(agg(wide.as_bytes(), 1, &cls), secret(0, 0, [0, 63]));
    // Early returns never borrow the index of a secret class.
    assert_eq!(agg(b"ls *", 1, &[5]), secret(3, 0x0B, NONE));
    assert_eq!(agg(b"a\xFF", 1, &[5]), secret(1, 0, NONE));
    // Every status outranks the flag.
    let over = [&wide, "|a"].concat();
    assert_eq!(agg(over.as_bytes(), 1, &[5; 64]), [3]);
    assert_eq!(agg(vec!["a"; MAX_TOKENS + 1].join(" ").as_bytes(), 1, &[5]), [3]);
    assert_eq!(agg(b"a|b", 1, &[5]), [5]);
    assert_eq!(respond(&agg_request(&vec![b'$'; MAX_COMMAND + 1], 1, &[5])), [3]);
    assert_eq!(respond(&agg_request(b"$", 1, &[5; MAX_CLASSES + 1])), [3]);
    assert_eq!(respond(&agg_request(b"a", 1, &[6])), [1]);
}

#[test]
fn aggregate_statuses_after_the_lexer() {
    let wide = vec!["a"; MAX_SEGMENTS + 1].join("|");
    assert_eq!(agg(wide.as_bytes(), 0, &[0; 64]), [3]); // limit outranks the count mismatch
    assert_eq!(agg(b"a|b", 0, &[0]), [5]);
    assert_eq!(agg(b"a|b", 0, &[5, 5, 5]), [5]);
    assert_eq!(agg(b"a", 0, &[]), [5]);
    assert_eq!(agg(b"$", 0, &[]), verdict([0, 3, 2, 3, 8], NONE)); // lexer outranks it
}

#[test]
fn class_bytes() {
    assert!((0..=5).all(|b| Class::from_byte(b).is_some()));
    assert!((6..=255).all(|b| Class::from_byte(b).is_none()));
}

// ---------- section 7 ----------

#[test]
fn unknown_opcodes_ignore_the_rest() {
    for op in (0..=u8::MAX).filter(|op| !(1..=3).contains(op)) {
        assert_eq!(respond(&[op]), [2]);
        assert_eq!(respond(&[op, 0xFF, 0xFF, 0xFF]), [2]);
        assert_eq!(respond(&[&[op][..], &[0xAA; MAX_FRAME - 1]].concat()), [2]);
    }
}

#[test]
fn malformed_payloads() {
    let requests = [
        path_request(b"/demo/x", &demo_rules()),
        lex_request(b"a | b"),
        agg_request(b"a | b", 1, &[0, 5]),
    ];
    for full in requests {
        assert_eq!(respond(&full)[0], 0);
        for end in 1..full.len() {
            assert_eq!(respond(&full[..end]), [1], "cut at {end}");
        }
        assert_eq!(respond(&[&full[..], &[0]].concat()), [1]);
    }
    assert_eq!(respond(&[]), [1]);
    assert_eq!(respond(&agg_request(b"a", 2, &[0])), [1]);
    assert_eq!(respond(&agg_request(b"a", 0, &[6])), [1]);
    assert_eq!(respond(&agg_request(b"a", 0, &[5, 6])), [1]); // evaluation stops earlier
    assert_eq!(respond(&[1, 0, 0, 0xFF, 0xFF]), [1]); // count far beyond the payload
}

#[test]
fn malformed_outranks_everything_else() {
    let long = vec![b'a'; MAX_COMMAND + 1];
    assert_eq!(respond(&[lex_request(&long), vec![0]].concat()), [1]);
    assert_eq!(respond(&agg_request(&long, 2, &[])), [1]);
    assert_eq!(respond(&agg_request(b"\xFF", 0, &[9])), [1]);
    assert_eq!(respond(&agg_request(b"$", 0, &[&[0; 64][..], &[7]].concat())), [1]);
    let bad = Rules { protected: vec![vec![0xFF; MAX_GLOB + 1]], ..Rules::default() };
    assert_eq!(respond(&[path_request(b"/", &bad), vec![0]].concat()), [1]);
}

#[test]
fn input_caps_are_inclusive() {
    let empty = Rules::default();
    let path = |n: usize| [&b"/"[..], &vec![b'a'; n - 1]].concat();
    assert_eq!(respond(&path_request(&path(MAX_PATH), &empty)), path_response(0, &path(MAX_PATH)));
    assert_eq!(respond(&path_request(&path(MAX_PATH + 1), &empty)), [3]);
    assert_eq!(respond(&path_request(&vec![0xFF; MAX_PATH + 1], &empty)), [3]);

    let cmd = |n: usize| vec![b'a'; n];
    assert_eq!(respond(&lex_request(&cmd(MAX_COMMAND))), lexed(&[&[&cmd(MAX_COMMAND)]]));
    assert_eq!(respond(&lex_request(&cmd(MAX_COMMAND + 1))), [3]);
    assert_eq!(respond(&lex_request(&vec![b'$'; MAX_COMMAND + 1])), [3]);
    assert_eq!(respond(&agg_request(&cmd(MAX_COMMAND), 0, &[0]))[..2], [0, 2]);
    assert_eq!(respond(&agg_request(&cmd(MAX_COMMAND + 1), 0, &[0])), [3]);
    assert_eq!(respond(&agg_request(b"$", 0, &[0; MAX_CLASSES]))[..2], [0, 0]);
    assert_eq!(respond(&agg_request(b"$", 0, &[0; MAX_CLASSES + 1])), [3]);
}

#[test]
fn policy_caps_and_precedence() {
    let status = |r: &Rules| respond(&path_request(b"/x", r))[0];
    let g = |n: usize| vec![b"q".to_vec(); n];

    // Glob length, in each of the five glob lists.
    for len in [MAX_GLOB, MAX_GLOB + 1] {
        let one = vec![vec![b'q'; len]];
        let want = if len > MAX_GLOB { 3 } else { 0 };
        for r in [
            Rules { protected: one.clone(), ..Rules::default() },
            Rules { global_deny: one.clone(), ..Rules::default() },
            Rules { global_allow_override: one.clone(), ..Rules::default() },
            Rules { allow: one.clone(), ..Rules::default() },
            Rules { deny: one.clone(), ..Rules::default() },
            Rules { safe: one.clone(), ..Rules::default() },
        ] {
            assert_eq!(status(&r), want);
        }
    }
    // The glob count is shared by the five lists and excludes `safe`.
    let mut r = Rules {
        protected: g(50),
        safe: g(MAX_SAFE_ENTRIES),
        global_deny: g(50),
        global_allow_override: g(50),
        allow: g(50),
        deny: g(MAX_GLOBS - 200),
    };
    assert_eq!(status(&r), 0);
    r.deny.push(b"q".to_vec());
    assert_eq!(status(&r), 3);
    assert_eq!(status(&Rules { safe: g(MAX_SAFE_ENTRIES + 1), ..Rules::default() }), 3);

    // Limit outranks bad policy; bad policy outranks path refusals.
    let bad = vec![vec![0xFF]];
    assert_eq!(status(&Rules { allow: bad.clone(), safe: g(33), ..Rules::default() }), 3);
    for r in [
        Rules { protected: bad.clone(), ..Rules::default() },
        Rules { global_deny: bad.clone(), ..Rules::default() },
        Rules { global_allow_override: bad.clone(), ..Rules::default() },
        Rules { allow: bad.clone(), ..Rules::default() },
        Rules { deny: bad.clone(), ..Rules::default() },
        Rules { safe: bad.clone(), ..Rules::default() },
    ] {
        assert_eq!(status(&r), 4);
        assert_eq!(respond(&path_request(b"relative", &r)), [4]);
    }
}

#[test]
fn safe_entry_alphabet() {
    for b in 0..=u8::MAX {
        let r = Rules { safe: vec![vec![b]], ..Rules::default() };
        let ok = (0x20..=0x7E).contains(&b) && !b.is_ascii_uppercase();
        assert_eq!(respond(&path_request(b"/x", &r))[0], if ok { 0 } else { 4 }, "{b:02X}");
    }
    assert_eq!(respond(&path_request(b"/x", &Rules { safe: vec![vec![]], ..Rules::default() }))[0], 0);
}

#[test]
fn output_caps_are_inclusive_and_follow_the_lexer() {
    let segs = |n: usize| vec!["a"; n].join("|").into_bytes();
    assert_eq!(respond(&lex_request(&segs(MAX_SEGMENTS)))[..5], [0, 0, 0, 0, 64]);
    assert_eq!(respond(&lex_request(&segs(MAX_SEGMENTS + 1))), [3]);
    let toks = |n: usize| vec!["a"; n].join(" ").into_bytes();
    assert_eq!(respond(&lex_request(&toks(MAX_TOKENS)))[..7], [0, 0, 0, 0, 1, 2, 0]);
    assert_eq!(respond(&lex_request(&toks(MAX_TOKENS + 1))), [3]);
    let spread = [toks(256), b"|".to_vec(), toks(257)].concat();
    assert_eq!(respond(&lex_request(&spread)), [3]);
    // Any lexer error, the deferred ones included, outranks an output cap.
    assert_eq!(respond(&lex_request(&[toks(600), b" *".to_vec()].concat())), [0, 11, 0]);
    assert_eq!(respond(&lex_request(&[segs(100), b"|".to_vec()].concat())), [0, 10, 0]);
}

#[test]
fn worst_case_frame_stays_fast() {
    // Fills the frame with globs that keep the whole key live to the end.
    let path = [&b"/"[..], &vec![b'a'; MAX_PATH - 2], b"/"].concat();
    let glob = [&b"**"[..], &b"a**?"[..].repeat(58), b"zz"].concat();
    let rules = Rules { protected: vec![glob; 256], ..Rules::default() };
    let body = path_request(&path, &rules);
    assert!(body.len() <= MAX_FRAME, "{}", body.len());
    let start = std::time::Instant::now();
    assert_eq!(respond(&body)[..2], [0, 0]);
    println!("worst-case path frame: {:?}", start.elapsed());
    assert!(start.elapsed().as_secs() < 20);
}
