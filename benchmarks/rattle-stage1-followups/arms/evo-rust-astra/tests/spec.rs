#![forbid(unsafe_code)]
use gate_filter::filter;

fn count(v: &mut Vec<u8>, n: usize) {
    v.extend_from_slice(&u16::try_from(n).unwrap().to_be_bytes());
}
fn field(v: &mut Vec<u8>, data: &[u8]) {
    count(v, data.len());
    v.extend_from_slice(data);
}
fn command(op: u8, data: &[u8]) -> Vec<u8> {
    let mut v = vec![op];
    field(&mut v, data);
    v
}
fn pipeline(c: &[u8], raw: u8, cls: &[u8]) -> Vec<u8> {
    let mut v = command(3, c);
    v.push(raw);
    field(&mut v, cls);
    v
}
type Policy<'a> = [Vec<&'a [u8]>; 6];
fn empty<'a>() -> Policy<'a> {
    Default::default()
}
fn path(p: &[u8], rules: &Policy) -> Vec<u8> {
    let mut v = command(1, p);
    for list in rules {
        count(&mut v, list.len());
        for g in list {
            field(&mut v, g);
        }
    }
    v
}
fn check(p: &[u8], rules: &Policy, verdict: u8, c: &[u8]) {
    let mut want = vec![0, verdict];
    field(&mut want, c);
    assert_eq!(filter(&path(p, rules)), want, "{p:?}");
}

#[test]
fn policy_examples() {
    let mut r: Policy = [
        vec![b"/demo/dev/**", b"**/.demo-keys/**"],
        vec![b"/demo/dev/null"],
        vec![b"**/secrets/**"],
        vec![b"**/app/**/*.conf"],
        vec![],
        vec![b"/demo/private/**"],
    ];
    for (p, v, c) in [
        ("/demo/dev/null", 0, "/demo/dev/null"),
        ("/DEMO/DEV/NULL", 0, "/DEMO/DEV/NULL"),
        ("/demo/dev/null/", 5, "/demo/dev/null"),
        ("/demo/dev/./null", 5, "/demo/dev/null"),
        ("/demo/dev/null\n", 5, "/demo/dev/null\n"),
        ("/demo/x/../.demo-keys/../ok", 5, "/demo/ok"),
        ("/demo/secrets/token.txt", 8, "/demo/secrets/token.txt"),
        (
            "/demo/secrets/app/a/b.conf",
            0,
            "/demo/secrets/app/a/b.conf",
        ),
        ("/a//b/./c/", 0, "/a/b/c"),
        ("/a/..", 0, "/"),
        ("/..", 4, ""),
        ("demo", 1, ""),
        ("/a]", 3, ""),
    ] {
        check(p.as_bytes(), &r, v, c.as_bytes());
    }
    check(b"\xff", &r, 1, b"");
    check(b"/x\xff", &r, 2, b"");
    r[4].push(b"/demo/**");
    for (p, v) in [
        ("/demo/secrets/token.txt", 8),
        ("/demo/private/x", 7),
        ("/other", 6),
        ("/demo/dev/tty", 5),
    ] {
        check(p.as_bytes(), &r, v, p.as_bytes());
    }
}

#[test]
fn subtree_root_policy() {
    let mut r = empty();
    r[0].push(b"/demo/**");
    for (raw, verdict, clean) in [
        ("/demo", 5, "/demo"),
        ("/demo/", 5, "/demo"),
        ("/a/../demo", 5, "/demo"),
        ("/demo\n\n", 0, "/demo\n\n"),
        ("/demo/a\nb", 0, "/demo/a\nb"),
        ("/demonstration", 0, "/demonstration"),
    ] {
        check(raw.as_bytes(), &r, verdict, clean.as_bytes());
    }
    r[1].push(b"/demo");
    check(b"/DEMO", &r, 0, b"/DEMO");
    check(b"/demo/", &r, 5, b"/demo");
    check(b"/demo\n", &r, 5, b"/demo\n");

    let mut r = empty();
    r[2].push(b"/demo/**");
    check(b"/demo", &r, 8, b"/demo");
    r[3].push(b"/D?mo/**");
    check(b"/demo", &r, 0, b"/demo");
    r[5].push(b"/demo/**");
    check(b"/demo", &r, 8, b"/demo");
    r[4].push(b"/demo/**");
    check(b"/demo", &r, 7, b"/demo");
    r[5].clear();
    check(b"/demo", &r, 0, b"/demo");
    check(b"/demo2", &r, 6, b"/demo2");
}

#[test]
fn allowlist_global_exclusions_use_only_canonical_keys() {
    let raw = "/gone/../Key/.//".as_bytes();
    let clean = "/Key".as_bytes();
    let mut r = empty();
    r[2].push(b"/gone/**");
    r[4].push(b"/key/**");
    check(raw, &r, 0, clean);

    r[2].push(b"/key/**");
    r[3].push(b"/gone/**");
    check(raw, &r, 8, clean);
    r[5].push(b"/key/**");
    check(raw, &r, 7, clean);
    r[4][0] = b"/gone/**";
    check(raw, &r, 7, clean);

    r[3].push(b"/key/**");
    check(raw, &r, 7, clean);
    r[5][0] = b"/gone/**";
    check(raw, &r, 6, clean);
    r[5].push(b"/key/**");
    r[4].push(b"/key/**");
    check(raw, &r, 7, clean);
    r[5].pop();
    check(raw, &r, 0, clean);
}

#[test]
fn policy_precedence_and_bytes() {
    let mut r = empty();
    for p in [
        b"/\xc0\x80".as_slice(),
        b"/\xed\xa0\x80",
        b"/\xf4\x90\x80\x80",
        b"/\xe2",
        b"/?/\xff",
    ] {
        check(p, &r, 2, b"");
    }
    for p in ["/../*", "/?", "/[", "/]"] {
        check(p.as_bytes(), &r, 3, b"");
    }
    check(b"", &r, 1, b"");
    check(b"/a/../../b", &r, 4, b"");
    check(
        "/\0/../😀/\n/./.../".as_bytes(),
        &r,
        0,
        "/😀/\n/...".as_bytes(),
    );
    check(b"///./", &r, 0, b"/");
    check(b"/a\0b", &r, 0, b"/a\0b");
    r[0].push(b"/k");
    r[1].push(b"/k");
    check("/K".as_bytes(), &r, 0, "/K".as_bytes());
    r[1].clear();
    check(b"/x/../k", &r, 5, b"/k");
    r[5].push(b"**");
    r[3].push(b"/a");
    check(b"/a", &r, 8, b"/a");
    r[4].push(b"/a");
    check(b"/a", &r, 7, b"/a");
    check(b"/b", &r, 7, b"/b");
    check(b"/k", &r, 5, b"/k");
}

#[test]
fn malformed_before_caps_and_semantics() {
    for op in 0..=255u8 {
        if !(1..=3).contains(&op) {
            assert_eq!(filter(&[op, 255, 255, 42]), [2]);
        }
    }
    for mut v in [
        path(
            b"/foo",
            &[vec![b"**"], vec![b""], vec![], vec![], vec![], vec![b"a"]],
        ),
        command(2, b"foo"),
        pipeline(b"foo", 0, &[5, 2]),
        command(2, &vec![0; 24577]),
    ] {
        for i in 0..v.len() {
            assert_eq!(filter(&v[..i]), [1]);
        }
        v.push(0);
        assert_eq!(filter(&v), [1]);
    }
    for c in [b"".as_slice(), b"\xff", b"*", b"a|b", &vec![0; 24577]] {
        assert_eq!(filter(&pipeline(c, 2, &[])), [1]);
        assert_eq!(filter(&pipeline(c, 0, &[5, 6])), [1]);
        assert_eq!(filter(&pipeline(c, 1, &[255; 65])), [1]);
    }
    for op in 1..=3 {
        assert_eq!(filter(&[op, 255, 255]), [1]);
    }
    let mut r = empty();
    r[5].push(b"\xff");
    let mut v = path(&vec![0; 4097], &r);
    assert_eq!(filter(&v), [3]);
    v.pop();
    assert_eq!(filter(&v), [1]);
}

#[test]
fn policy_caps_and_validation() {
    for i in 0..6 {
        let mut r = empty();
        r[i].push(b"\xff");
        assert_eq!(filter(&path(b"", &r)), [4]);
        r[i] = vec![&[b'a'; 256]];
        check(b"", &r, 1, b"");
        r[i] = vec![&[0xff; 257]];
        assert_eq!(filter(&path(b"", &r)), [3]);
    }
    for invalid in [
        b"A".as_slice(),
        b"aZ",
        b"\x1f",
        b"\x7f",
        b"\n",
        "K".as_bytes(),
    ] {
        let mut r = empty();
        r[1].push(invalid);
        assert_eq!(filter(&path(b"/", &r)), [4]);
    }
    let mut r = empty();
    r[1] = vec![b" ~"; 32];
    r[0] = vec![b""; 100];
    r[2] = vec![b""; 156];
    check(&[b'/'; 4096], &r, 0, b"/");
    assert_eq!(filter(&path(&[b'/'; 4097], &r)), [3]);
    r[5].push(b"");
    assert_eq!(filter(&path(b"/", &r)), [3]);
    r[5].clear();
    r[1].push(b"A");
    assert_eq!(filter(&path(b"/", &r)), [3]);
}

fn lexed(c: &[u8], segments: &[&[&[u8]]]) {
    let mut want = vec![0, 0, 0];
    count(&mut want, segments.len());
    for seg in segments {
        count(&mut want, seg.len());
        for t in *seg {
            field(&mut want, t);
        }
    }
    assert_eq!(filter(&command(2, c)), want, "{c:?}");
}
fn error(c: &[u8], code: u8, detail: u8) {
    assert_eq!(filter(&command(2, c)), [0, code, detail], "{c:?}");
    for raw in 0..=1 {
        let kind = if raw == 1 || code == 11 { 1 } else { 2 };
        assert_eq!(
            filter(&pipeline(c, raw, &[5, 4, 3])),
            [0, 0, 3, kind, 3, code, 255, 255],
            "{c:?}"
        );
    }
}

#[test]
fn quoting_and_arbitrary_bytes() {
    lexed(br#"a "\\" b"#, &[&[b"a", b"\\", b"b"]]);
    lexed(br#"a"\q""#, &[&[br"a\q"]]);
    error(br#"a"\$""#, 2, b'$');
    lexed(br#"a"b"c '' d"#, &[&[b"abc", b"", b"d"]]);
    lexed(b"\"\"#", &[&[b"#"]]);
    lexed(b"a#b", &[&[b"a#b"]]);
    error(b"#a", 7, 0);
    lexed(b"ls \xff\xfe", &[&[b"ls", b"\xff\xfe"]]);
    error(b"a\0b", 0x0c, 0);
    lexed(b"'x'~ ] a~", &[&[b"x~", b"]", b"a~"]]);
    lexed(
        b"'*?$|#;\x60[]~\\\r\n' \"|&;\n\"",
        &[&[b"*?$|#;\x60[]~\\\r\n", b"|&;\n"]],
    );
    lexed(b"a=''~", &[&[b"a=~"]]);
    lexed(b"''|\"\"", &[&[b""], &[b""]]);
    for c in [
        b"".as_slice(),
        b" \t ",
        b"2>/dev/null",
        b">&22",
        b"&>>/dev/null",
    ] {
        lexed(c, &[]);
    }
}

#[test]
fn control_byte_transitions() {
    for b in 0..=255u8 {
        let bare = [b'a', b, b'b'];
        let single = [b'\'', b'a', b, b'b', b'\''];
        let double = [b'"', b'a', b, b'b', b'"'];
        if matches!(b, b'\t' | b'\n' | b'\r') || !b.is_ascii() {
            lexed(&single, &[&[&bare]]);
            lexed(&double, &[&[&bare]]);
            match b {
                b'\t' => lexed(&bare, &[&[b"a", b"b"]]),
                b'\n' | b'\r' => error(&bare, 8, b),
                _ => lexed(&bare, &[&[&bare]]),
            }
        } else if b.is_ascii_control() {
            for c in [bare.as_slice(), &single, &double] {
                error(c, 0x0c, b);
            }
        }
    }
}

#[test]
fn control_error_precedence() {
    error(b"&", 3, 0);
    error(b";/\0", 4, 0);
    error(b"\\\0", 8, b'\\');
    error(b"\"\\\"\0", 1, 0);
    error(b"\"\\\x7f\"", 0x0c, 0x7f);
    error(b"*\"\x01", 0x0c, 1);
    error(b"a|\x1f\0;", 0x0c, 0x1f);
    error(b">/dev/null\0", 6, 0);
    error(b">&2\x0b", 6, 0);
    error(b"&>/dev/null\x7f", 3, 0);
    error(b"a 2>/dev/null \0", 0x0c, 0);
    error(b"a >&2|\x0b", 0x0c, 0x0b);
    error(b"a &>/dev/null\t\x7f", 0x0c, 0x7f);

    for b in [0x0b, 0x0c] {
        assert_eq!(filter(&command(2, &[b])), [0, 0x0c, b]);
        assert_eq!(
            filter(&pipeline(&[b], 0, &[])),
            [0, 0, 3, 2, 2, 0, 255, 255]
        );
    }
    for c in [[0xff, 1], [1, 0xff]] {
        assert_eq!(filter(&command(2, &c)), [0, 0x0c, 1]);
        assert_eq!(filter(&pipeline(&c, 0, &[])), [0, 0, 3, 2, 1, 0, 255, 255]);
    }
    assert_eq!(filter(&pipeline(b"\0", 0, &[6])), [1]);
    assert_eq!(filter(&pipeline(b"\0", 0, &[0; 65])), [3]);
    assert_eq!(filter(&command(2, &vec![0; 24577])), [3]);
}

#[test]
fn redirects_and_boundaries() {
    lexed(b"cat f 2>/dev/null | wc", &[&[b"cat", b"f"], &[b"wc"]]);
    for c in [
        "a >\t/dev/null",
        "a >&2",
        "a &>/dev/null",
        "a&>> /dev/null",
        "a 012345>&98765",
        "a 0>>\t/dev/null\t",
    ] {
        lexed(c.as_bytes(), &[&[b"a"]]);
    }
    for c in ["a >>/dev/null|b", "a 34>&2|b", "a&>/dev/null|b"] {
        lexed(c.as_bytes(), &[&[b"a"], &[b"b"]]);
    }
    lexed(b"12&>/dev/null", &[&[b"12"]]);
    for c in ["a &>&1", "a &", "&&", "a &>/dev/nul", "a &>/dev/nullx"] {
        error(c.as_bytes(), 3, 0);
    }
    for c in [
        "a x>/dev/null",
        "\"a\">/dev/null",
        "a 1>2",
        "a >/dev/null;",
        "a '2'>/dev/null",
        "a ''>/dev/null",
        "a 12''>/dev/null",
        "a >&",
        "a >& 2",
        "a >&1a",
        "a >/dev/null/",
        "a >/dev/null\n",
        "a >>>/dev/null",
        "a >/DEV/NULL",
        "a > &2",
        "a >/dev/null#",
    ] {
        error(c.as_bytes(), 6, 0);
    }
    for n in 0..9 {
        error(&b"a >/dev/null"[..3 + n], 6, 0);
    }
    lexed(b"a >/dev/null", &[&[b"a"]]);
}

#[test]
fn lexer_errors_and_deferred_expansion() {
    for (c, code) in [
        ("a||b", 5),
        ("| a", 5),
        ("a |", 10),
        ("ls * ;", 4),
        ("ls *|", 10),
        ("ls ~", 11),
        ("a=~", 11),
        ("a?", 11),
        ("a[", 11),
        ("* '", 9),
        ("* #", 7),
        ("* ||", 5),
        ("* &", 3),
        ("* >", 6),
        ("* | 2>/dev/null", 10),
        ("~ \"\\\"", 1),
        ("'abc", 9),
        ("\"foo\\", 9),
        ("2>/dev/null|x", 5),
        ("x|''|", 10),
    ] {
        error(c.as_bytes(), code, 0);
    }
    for b in b"<(){}\x60$\\\n\r" {
        error(&[b'*', *b, b';'], 8, *b);
    }
    for b in [b'$', 0x60] {
        error(&[b'~', b'"', b], 2, b);
    }
}

#[test]
fn command_caps_and_precedence() {
    let big = vec![b'x'; 24576];
    lexed(&big, &[&[&big]]);
    assert_eq!(
        filter(&pipeline(&big, 0, &[0])),
        [0, 2, 0, 0, 0, 0, 255, 255]
    );
    assert_eq!(filter(&command(2, &vec![b';'; 24577])), [3]);
    assert_eq!(filter(&pipeline(&vec![0xff; 24577], 0, &[])), [3]);
    assert_eq!(filter(&pipeline(b";", 0, &[0; 65])), [3]);
    let stages = vec!["a"; 64].join("|");
    let tokens = "a ".repeat(512);
    assert_eq!(
        filter(&pipeline(stages.as_bytes(), 0, &[0; 64])),
        [0, 2, 0, 0, 0, 0, 255, 255]
    );
    assert_eq!(
        filter(&pipeline(tokens.as_bytes(), 0, &[0])),
        [0, 2, 0, 0, 0, 0, 255, 255]
    );
    for s in [
        stages + "|a",
        tokens + "b",
        "a ".repeat(256) + "|" + &"b ".repeat(257),
    ] {
        assert_eq!(filter(&command(2, s.as_bytes())), [3]);
        assert_eq!(filter(&pipeline(s.as_bytes(), 1, &[])), [3]);
        error(format!("{s} *").as_bytes(), 11, 0);
        error(format!("{s};").as_bytes(), 4, 0);
        error(format!("{s}\0").as_bytes(), 0x0c, 0);
        error(format!("{s}|").as_bytes(), 10, 0);
    }
}

#[test]
fn aggregation_prechecks() {
    for c in [
        "",
        "\t\n\r ",
        "\u{b}\u{c}\u{85}\u{a0}\u{1680}",
        "\u{2028}\u{2029}\u{202f}\u{205f}\u{3000}",
    ] {
        assert_eq!(
            filter(&pipeline(c.as_bytes(), 0, &[5])),
            [0, 0, 3, 2, 2, 0, 255, 255]
        );
    }
    for n in 0x2000..=0x200a {
        let c = char::from_u32(n).unwrap().to_string();
        assert_eq!(
            filter(&pipeline(c.as_bytes(), 0, &[])),
            [0, 0, 3, 2, 2, 0, 255, 255]
        );
    }
    for c in ["\u{180e}", "\u{200b}", "''", "a", "😀"] {
        assert_eq!(
            filter(&pipeline(c.as_bytes(), 0, &[0])),
            [0, 2, 0, 0, 0, 0, 255, 255]
        );
    }
    assert_eq!(
        filter(&pipeline(b";\xff", 0, &[5])),
        [0, 0, 3, 2, 1, 0, 255, 255]
    );
    assert_eq!(
        filter(&pipeline(b"2>/dev/null", 0, &[5])),
        [0, 0, 3, 2, 4, 0, 255, 255]
    );
    for cls in [&[][..], &[0], &[5, 0, 0]] {
        assert_eq!(filter(&pipeline(b"x|y", 0, cls)), [5]);
    }
}

#[test]
fn raw_secret_preserves_cause_and_status() {
    for (cmd, cause, code) in [
        (b"\xff".as_slice(), 1, 0),
        (b"\x0b", 2, 0),
        (b"a\0", 3, 0x0c),
        (b"2>/dev/null", 4, 0),
    ] {
        for cls in [&[][..], &[5]] {
            assert_eq!(
                filter(&pipeline(cmd, 1, cls)),
                [0, 0, 3, 1, cause, code, 255, 255]
            );
        }
    }
    assert_eq!(filter(&pipeline(b"a", 1, &[])), [5]);
    assert_eq!(filter(&pipeline(b"a", 1, &[5, 5])), [5]);
    assert_eq!(filter(&pipeline(b"\xff", 1, &[5; 65])), [3]);
    assert_eq!(filter(&pipeline(&vec![0xff; 24577], 1, &[5])), [3]);
    assert_eq!(filter(&pipeline(b"\xff", 1, &[5, 6])), [1]);
}

#[test]
fn raw_secret_uses_only_the_first_secret_index() {
    for (cmd, cls) in [
        (b"a".as_slice(), &[0][..]),
        (b"a|b", &[3, 1]),
        (b"a|b", &[2, 1]),
        (b"a|b", &[0, 4]),
    ] {
        assert_eq!(filter(&pipeline(cmd, 1, cls)), [0, 0, 3, 1, 0, 0, 255, 255]);
    }
    for cls in [[3, 5, 5], [4, 5, 5]] {
        assert_eq!(
            filter(&pipeline(b"a|b|c", 1, &cls)),
            [0, 0, 3, 1, 0, 0, 0, 1]
        );
    }
}

#[test]
fn decisive_index_and_sticky_tier() {
    for (cls, expected) in [
        ([0, 2, 1], [0, 1, 2, 0, 0, 0, 0, 2]),
        ([4, 1, 5], [0, 0, 3, 1, 0, 0, 0, 2]),
        ([3, 5, 5], [0, 0, 3, 1, 0, 0, 0, 1]),
        ([1, 4, 3], [0, 0, 3, 2, 0, 0, 0, 1]),
        ([3, 2, 1], [0, 0, 3, 2, 0, 0, 0, 0]),
        ([1, 1, 0], [0, 1, 1, 0, 0, 0, 0, 1]),
        ([0, 0, 0], [0, 2, 0, 0, 0, 0, 255, 255]),
        ([2, 0, 0], [0, 1, 2, 0, 0, 0, 0, 0]),
    ] {
        assert_eq!(filter(&pipeline(b"a|b|c", 0, &cls)), expected);
    }
}

#[path = "support/properties.rs"]
mod properties;
