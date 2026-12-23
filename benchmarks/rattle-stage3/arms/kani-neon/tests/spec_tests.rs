use gate_core::aggregate::*;
use gate_core::glob::match_glob_utf8;
use gate_core::lexer::*;
use gate_core::path_policy::*;
use gate_core::utf8::{is_blank_valid_utf8, is_valid_utf8, key_of_valid_utf8, lower_unit};
use gate_core::wire::*;

fn push_bytes(out: &mut Vec<u8>, b: &[u8]) {
    out.extend_from_slice(&(b.len() as u16).to_be_bytes());
    out.extend_from_slice(b);
}

fn push_list_bytes(out: &mut Vec<u8>, list: &[&[u8]]) {
    out.extend_from_slice(&(list.len() as u16).to_be_bytes());
    for item in list {
        push_bytes(out, item);
    }
}

fn enc_eval_path(
    path: &[u8],
    protected: &[&[u8]],
    safe: &[&[u8]],
    global_deny: &[&[u8]],
    global_allow_override: &[&[u8]],
    allow: &[&[u8]],
    deny: &[&[u8]],
) -> Vec<u8> {
    let mut buf = vec![OPCODE_EVAL_PATH];
    push_bytes(&mut buf, path);
    push_list_bytes(&mut buf, protected);
    push_list_bytes(&mut buf, safe);
    push_list_bytes(&mut buf, global_deny);
    push_list_bytes(&mut buf, global_allow_override);
    push_list_bytes(&mut buf, allow);
    push_list_bytes(&mut buf, deny);
    buf
}

fn enc_lex(cmd: &[u8]) -> Vec<u8> {
    let mut buf = vec![OPCODE_LEX_COMMAND];
    push_bytes(&mut buf, cmd);
    buf
}

fn enc_agg(cmd: &[u8], raw_secret_hit: u8, classes: &[u8]) -> Vec<u8> {
    let mut buf = vec![OPCODE_AGGREGATE];
    push_bytes(&mut buf, cmd);
    buf.push(raw_secret_hit);
    buf.extend_from_slice(&(classes.len() as u16).to_be_bytes());
    buf.extend_from_slice(classes);
    buf
}

fn dec_eval_resp(resp: &[u8]) -> (u8, u8, Vec<u8>) {
    assert!(resp.len() >= 4);
    let status = resp[0];
    let verdict = resp[1];
    let len = u16::from_be_bytes([resp[2], resp[3]]) as usize;
    assert_eq!(resp.len(), 4 + len);
    (status, verdict, resp[4..].to_vec())
}

fn dec_lex_resp(resp: &[u8]) -> (u8, u8, u8, Option<Vec<Vec<Vec<u8>>>>) {
    assert!(resp.len() >= 3);
    let status = resp[0];
    let code = resp[1];
    let detail = resp[2];
    if code != LEX_OK {
        assert_eq!(resp.len(), 3);
        return (status, code, detail, None);
    }
    let mut pos = 3usize;
    let sc = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
    pos += 2;
    let mut segs = Vec::with_capacity(sc);
    for _ in 0..sc {
        let tc = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
        pos += 2;
        let mut seg = Vec::with_capacity(tc);
        for _ in 0..tc {
            let tl = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
            pos += 2;
            seg.push(resp[pos..pos + tl].to_vec());
            pos += tl;
        }
        segs.push(seg);
    }
    assert_eq!(pos, resp.len());
    (status, code, detail, Some(segs))
}

fn dec_agg_resp(resp: &[u8]) -> (u8, u8, u8, u8, u8, u8, u16) {
    assert_eq!(resp.len(), 8);
    (
        resp[0],
        resp[1],
        resp[2],
        resp[3],
        resp[4],
        resp[5],
        u16::from_be_bytes([resp[6], resp[7]]),
    )
}

#[test]
fn test_unicode15_lower_table_exhaustive() {
    let tsv = include_str!("../rattle-stage1-unicode15-lower.tsv");
    let mut expected = [0u16; 65536];
    for u in 0u32..=0xFFFF {
        expected[u as usize] = u as u16;
    }
    let mut count = 0usize;
    for line in tsv.lines() {
        if line.is_empty() {
            continue;
        }
        let mut parts = line.split('\t');
        let a = u16::from_str_radix(parts.next().unwrap(), 16).unwrap();
        let b = u16::from_str_radix(parts.next().unwrap(), 16).unwrap();
        expected[a as usize] = b;
        count += 1;
    }
    assert_eq!(count, 1172);
    for u in 0u32..=0xFFFF {
        let u16v = u as u16;
        assert_eq!(lower_unit(u16v), expected[u as usize], "mismatch at U+{:04X}", u);
    }
    assert_eq!(lower_unit(0x0130), 0x0130);
    assert_eq!(lower_unit(0x212A), b'k' as u16);
    assert_eq!(lower_unit(b'A' as u16), b'a' as u16);
    assert_eq!(lower_unit(0xD801), 0xD801);
}

#[test]
fn test_utf8_and_blank_definitions() {
    // Compare all 1-byte and 2-byte sequences against std::str::from_utf8
    for b0 in 0u8..=255 {
        let s = [b0];
        assert_eq!(is_valid_utf8(&s), core::str::from_utf8(&s).is_ok());
    }
    for b0 in 0u8..=255 {
        for b1 in 0u8..=255 {
            let s = [b0, b1];
            assert_eq!(is_valid_utf8(&s), core::str::from_utf8(&s).is_ok());
        }
    }
    // Check 3-byte boundary cases: overlongs, surrogates, valid edges
    let cases_3: &[[u8; 3]] = &[
        [0xE0, 0x80, 0x80],
        [0xE0, 0x9F, 0xBF],
        [0xE0, 0xA0, 0x80],
        [0xED, 0x9F, 0xBF],
        [0xED, 0xA0, 0x80], // U+D800 surrogate
        [0xED, 0xBF, 0xBF], // U+DFFF surrogate
        [0xEE, 0x80, 0x80],
        [0xEF, 0xBF, 0xBF],
    ];
    for c in cases_3 {
        assert_eq!(is_valid_utf8(c), core::str::from_utf8(c).is_ok());
    }
    // Check 4-byte boundary cases: overlongs, >U+10FFFF, valid edges
    let cases_4: &[[u8; 4]] = &[
        [0xF0, 0x8F, 0xBF, 0xBF],
        [0xF0, 0x90, 0x80, 0x80],
        [0xF4, 0x8F, 0xBF, 0xBF],
        [0xF4, 0x90, 0x80, 0x80],
        [0xF5, 0x80, 0x80, 0x80],
    ];
    for c in cases_4 {
        assert_eq!(is_valid_utf8(c), core::str::from_utf8(c).is_ok());
    }
    // Surrogate pair key: U+10400 -> 0xD801, 0xDC00 unchanged
    let deseret = "\u{10400}".as_bytes();
    assert_eq!(key_of_valid_utf8(deseret), vec![0xD801, 0xDC00]);

    // Blank checks
    assert!(is_blank_valid_utf8(b""));
    assert!(is_blank_valid_utf8(b" \t\n\x0B\x0C\r"));
    for cp in [
        0x0009u32, 0x000A, 0x000B, 0x000C, 0x000D, 0x0020, 0x0085, 0x00A0, 0x1680, 0x2000,
        0x2005, 0x200A, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000,
    ] {
        let mut buf = [0u8; 4];
        let s = char::from_u32(cp).unwrap().encode_utf8(&mut buf);
        assert!(is_blank_valid_utf8(s.as_bytes()), "U+{:04X} should be blank", cp);
    }
    // U+180E and U+200B are NOT whitespace
    assert!(!is_blank_valid_utf8("\u{180E}".as_bytes()));
    assert!(!is_blank_valid_utf8("\u{200B}".as_bytes()));
    assert!(!is_blank_valid_utf8(b" a "));
}

#[test]
fn test_section4_glob_examples() {
    assert!(!match_glob_utf8(b"/demo/**", b"/demo/a\nb"));
    assert!(match_glob_utf8(b"/demo/*", b"/demo/a\nb"));
    assert!(match_glob_utf8(b"/demo/**", b"/demo/a\n"));
    assert!(!match_glob_utf8(b"/demo/**", b"/demo/a\n\n"));
    assert!(match_glob_utf8(b"/demo/*", b"/demo/"));
    assert!(match_glob_utf8(b"**/x", b"/x"));
    assert!(!match_glob_utf8(b"/demo/?", b"/demo/\xF0\x9F\x98\x80"));
    assert!(match_glob_utf8(b"/demo/??", b"/demo/\xF0\x9F\x98\x80"));
    assert!(match_glob_utf8(b"**/*.key", b"/demo/a.\xE2\x84\xAAey"));
    assert!(!match_glob_utf8(b"/i", b"/\xC4\xB0"));
    assert!(match_glob_utf8(b"/DEMO/A", b"/demo/a"));
    assert!(match_glob_utf8(b"", b""));
    assert!(match_glob_utf8(b"", b"\n"));
    assert!(!match_glob_utf8(b"", b"\n\n"));
    // Literals [, ], \, and ***/**** tokenization
    assert!(match_glob_utf8(b"/[a]\\b", b"/[a]\\b"));
    assert!(match_glob_utf8(b"***", b"a/b\nc"));
    assert!(!match_glob_utf8(b"***", b"a/b\nc/d"));
    assert!(match_glob_utf8(b"****", b"a/b/c"));
    assert!(!match_glob_utf8(b"****", b"a\nb"));
}

#[test]
fn test_section5_3_path_policy_examples() {
    let prot: &[&[u8]] = &[b"/demo/dev/**", b"**/.demo-keys/**"];
    let safe: &[&[u8]] = &[b"/demo/dev/null"];
    let gdeny: &[&[u8]] = &[b"**/secrets/**"];
    let gover: &[&[u8]] = &[b"**/app/**/*.conf"];
    let deny: &[&[u8]] = &[b"/demo/private/**"];

    let cases: &[(&[u8], u8, &[u8])] = &[
        (b"/demo/dev/null", VERDICT_ALLOW, b"/demo/dev/null"),
        (b"/DEMO/DEV/NULL", VERDICT_ALLOW, b"/DEMO/DEV/NULL"),
        (b"/demo/dev/null/", VERDICT_DENY_PROTECTED, b"/demo/dev/null"),
        (b"/demo/dev/./null", VERDICT_DENY_PROTECTED, b"/demo/dev/null"),
        (b"/demo/dev/null\n", VERDICT_DENY_PROTECTED, b"/demo/dev/null\n"),
        (b"/demo/x/../.demo-keys/../ok", VERDICT_DENY_PROTECTED, b"/demo/ok"),
        (b"/demo/secrets/token.txt", VERDICT_DENY_DENYLIST, b"/demo/secrets/token.txt"),
        (b"/demo/secrets/app/a/b.conf", VERDICT_ALLOW, b"/demo/secrets/app/a/b.conf"),
        (b"/a//b/./c/", VERDICT_ALLOW, b"/a/b/c"),
        (b"/a/..", VERDICT_ALLOW, b"/"),
        (b"/..", VERDICT_REFUSED_ESCAPES_ROOT, b""),
        (b"demo", VERDICT_REFUSED_RELATIVE, b""),
        (b"\xFF", VERDICT_REFUSED_RELATIVE, b""),
        (b"/x\xFF", VERDICT_REFUSED_INVALID_UTF8, b""),
        (b"/a]", VERDICT_REFUSED_WILDCARD, b""),
    ];

    for (path, exp_v, exp_c) in cases {
        let frame = enc_eval_path(path, prot, safe, gdeny, gover, &[], deny);
        let resp = handle_frame(&frame);
        let (st, v, c) = dec_eval_resp(&resp);
        assert_eq!(st, STATUS_OK);
        assert_eq!(v, *exp_v, "path={:?}", String::from_utf8_lossy(path));
        assert_eq!(c.as_slice(), *exp_c, "path={:?}", String::from_utf8_lossy(path));
    }

    // Allowlist mode examples
    let allow: &[&[u8]] = &[b"/demo/**"];
    let allow_cases: &[(&[u8], u8, &[u8])] = &[
        (b"/demo/secrets/token.txt", VERDICT_ALLOW, b"/demo/secrets/token.txt"),
        (b"/demo/private/x", VERDICT_DENY_RULE, b"/demo/private/x"),
        (b"/other", VERDICT_DENY_NOT_ALLOWLISTED, b"/other"),
        (b"/demo/dev/tty", VERDICT_DENY_PROTECTED, b"/demo/dev/tty"),
    ];
    for (path, exp_v, exp_c) in allow_cases {
        let frame = enc_eval_path(path, prot, safe, gdeny, gover, allow, deny);
        let resp = handle_frame(&frame);
        let (st, v, c) = dec_eval_resp(&resp);
        assert_eq!(st, STATUS_OK);
        assert_eq!(v, *exp_v);
        assert_eq!(c.as_slice(), *exp_c);
    }

    // globalAllowOverride exempts deny in default mode (Section 5.2 note 3)
    let frame = enc_eval_path(b"/demo/private/app/x/y.conf", prot, safe, gdeny, gover, &[], deny);
    let (st, v, _) = dec_eval_resp(&handle_frame(&frame));
    assert_eq!((st, v), (STATUS_OK, VERDICT_ALLOW));
}

#[test]
fn test_section6_2_lexer_examples() {
    let ok_cases: &[(&[u8], Vec<Vec<&[u8]>>)] = &[
        (b"a \"\\\\\" b", vec![vec![b"a", b"\\", b"b"]]),
        (b"a\"\\q\"", vec![vec![b"a\\q"]]),
        (b"a\"b\"c '' d", vec![vec![b"abc", b"", b"d"]]),
        (b"\"\"#", vec![vec![b"#"]]),
        (b"a#b", vec![vec![b"a#b"]]),
        (b"cat f 2>/dev/null | wc", vec![vec![b"cat", b"f"], vec![b"wc"]]),
        (b"a >\t/dev/null", vec![vec![b"a"]]),
        (b"a >>/dev/null|b", vec![vec![b"a"], vec![b"b"]]),
        (b"a >&2", vec![vec![b"a"]]),
        (b"a &>/dev/null", vec![vec![b"a"]]),
        (b"'x'~", vec![vec![b"x~"]]),
        (b"ls \xFF\xFE", vec![vec![b"ls", b"\xFF\xFE"]]),
        (b"a\x00b", vec![vec![b"a\x00b"]]),
        (b"", vec![]),
        (b"2>/dev/null", vec![]),
    ];
    for (cmd, expected) in ok_cases {
        let resp = handle_frame(&enc_lex(cmd));
        let (st, code, detail, segs) = dec_lex_resp(&resp);
        assert_eq!((st, code, detail), (STATUS_OK, LEX_OK, 0), "cmd={:?}", cmd);
        let got = segs.unwrap();
        let exp_owned: Vec<Vec<Vec<u8>>> = expected
            .iter()
            .map(|s| s.iter().map(|t| t.to_vec()).collect())
            .collect();
        assert_eq!(got, exp_owned, "cmd={:?}", cmd);
    }

    let err_cases: &[(&[u8], u8, u8)] = &[
        (b"a\"\\$\"", LEX_DQUOTE_EXPANSION, b'$'),
        (b"\"`\"", LEX_DQUOTE_EXPANSION, b'`'),
        (b"\"\\\"\"", LEX_ESCAPED_DQUOTE, 0),
        (b"#a", LEX_COMMENT, 0),
        (b"a &>&1", LEX_AMPERSAND, 0),
        (b"a x>/dev/null", LEX_REDIRECT, 0),
        (b"\"a\">/dev/null", LEX_REDIRECT, 0),
        (b"\"\">/dev/null", LEX_REDIRECT, 0),
        (b"a 1>2", LEX_REDIRECT, 0),
        (b"a >/dev/null;", LEX_REDIRECT, 0),
        (b"a||b", LEX_EMPTY_STAGE, 0),
        (b"| a", LEX_EMPTY_STAGE, 0),
        (b"a |", LEX_EMPTY_FINAL_STAGE, 0),
        (b"ls * ;", LEX_SEMICOLON, 0),
        (b"ls *|", LEX_EMPTY_FINAL_STAGE, 0),
        (b"ls ~", LEX_PATH_EXPANSION, 0),
        (b"a=~", LEX_PATH_EXPANSION, 0),
        (b"'unterminated", LEX_UNTERMINATED_QUOTE, 0),
        (b"a < b", LEX_CONTROL, b'<'),
        (b"a\nb", LEX_CONTROL, b'\n'),
        (b"a\rb", LEX_CONTROL, b'\r'),
    ];
    for (cmd, exp_code, exp_detail) in err_cases {
        let resp = handle_frame(&enc_lex(cmd));
        let (st, code, detail, segs) = dec_lex_resp(&resp);
        assert_eq!(st, STATUS_OK);
        assert_eq!((code, detail), (*exp_code, *exp_detail), "cmd={:?}", cmd);
        assert!(segs.is_none());
    }
}

#[test]
fn test_section6_4_aggregate_examples() {
    // [READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE] -> (REQUIRES_APPROVAL, WRITE_IRREVERSIBLE, NONE, AGGREGATED, 0, 2)
    let r1 = handle_frame(&enc_agg(
        b"a | b | c",
        0,
        &[CLASS_READ, CLASS_WRITE_IRREVERSIBLE, CLASS_WRITE_REVERSIBLE],
    ));
    assert_eq!(
        dec_agg_resp(&r1),
        (
            STATUS_OK,
            DECISION_REQUIRES_APPROVAL,
            TIER_WRITE_IRREVERSIBLE,
            DENY_KIND_NONE,
            CAUSE_AGGREGATED,
            0,
            2
        )
    );

    // [UNKNOWN, WRITE_REVERSIBLE, SECRET] -> (DENY, UNKNOWN, SECRET_PATH, AGGREGATED, 0, 2)
    let r2 = handle_frame(&enc_agg(
        b"a | b | c",
        0,
        &[CLASS_UNKNOWN, CLASS_WRITE_REVERSIBLE, CLASS_SECRET],
    ));
    assert_eq!(
        dec_agg_resp(&r2),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_SECRET_PATH,
            CAUSE_AGGREGATED,
            0,
            2
        )
    );

    // All READ -> ALLOW
    let r3 = handle_frame(&enc_agg(b"a | b", 1, &[CLASS_READ, CLASS_READ]));
    assert_eq!(
        dec_agg_resp(&r3),
        (
            STATUS_OK,
            DECISION_ALLOW,
            TIER_READ,
            DENY_KIND_NONE,
            CAUSE_AGGREGATED,
            0,
            DECISIVE_NONE
        )
    );

    // Invalid UTF-8 ignores rawSecretHit and classes
    let r4 = handle_frame(&enc_agg(b"\xFF", 1, &[CLASS_SECRET]));
    assert_eq!(
        dec_agg_resp(&r4),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_CLASSIFICATION,
            CAUSE_INVALID_UTF8,
            0,
            DECISIVE_NONE
        )
    );

    // Blank ignores rawSecretHit and classes
    let r5 = handle_frame(&enc_agg(b"  \t ", 1, &[CLASS_SECRET]));
    assert_eq!(
        dec_agg_resp(&r5),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_CLASSIFICATION,
            CAUSE_BLANK,
            0,
            DECISIVE_NONE
        )
    );

    // PATH_EXPANSION -> SECRET_PATH even when rawSecretHit = 0
    let r6 = handle_frame(&enc_agg(b"ls *", 0, &[]));
    assert_eq!(
        dec_agg_resp(&r6),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_SECRET_PATH,
            CAUSE_LEX_ERROR,
            LEX_PATH_EXPANSION,
            DECISIVE_NONE
        )
    );

    // Other lex error respects rawSecretHit
    let r7 = handle_frame(&enc_agg(b"a ; b", 1, &[]));
    assert_eq!(
        dec_agg_resp(&r7),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_SECRET_PATH,
            CAUSE_LEX_ERROR,
            LEX_SEMICOLON,
            DECISIVE_NONE
        )
    );
    let r8 = handle_frame(&enc_agg(b"a ; b", 0, &[]));
    assert_eq!(
        dec_agg_resp(&r8),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_CLASSIFICATION,
            CAUSE_LEX_ERROR,
            LEX_SEMICOLON,
            DECISIVE_NONE
        )
    );

    // NO_SEGMENTS (valid UTF-8, non-blank, lexes to [])
    let r9 = handle_frame(&enc_agg(b"2>/dev/null", 1, &[CLASS_SECRET]));
    assert_eq!(
        dec_agg_resp(&r9),
        (
            STATUS_OK,
            DECISION_DENY,
            TIER_UNKNOWN,
            DENY_KIND_CLASSIFICATION,
            CAUSE_NO_SEGMENTS,
            0,
            DECISIVE_NONE
        )
    );

    // CLASS_COUNT_MISMATCH
    let r10 = handle_frame(&enc_agg(b"a | b", 0, &[CLASS_READ]));
    assert_eq!(r10, vec![STATUS_CLASS_COUNT_MISMATCH]);
}

#[test]
fn test_wire_precedence_and_caps() {
    // 1. UNKNOWN_OPCODE ignores malformed body
    assert_eq!(handle_frame(&[0x00, 0xFF]), vec![STATUS_UNKNOWN_OPCODE]);
    assert_eq!(handle_frame(&[0x04]), vec![STATUS_UNKNOWN_OPCODE]);

    // 2. MALFORMED outranks LIMIT_EXCEEDED
    let mut bad_cls_over_cap = vec![OPCODE_AGGREGATE, 0, 0, 0, 0, 65];
    bad_cls_over_cap.extend(vec![0u8; 64]);
    bad_cls_over_cap.push(0x06); // invalid class enum byte!
    assert_eq!(handle_frame(&bad_cls_over_cap), vec![STATUS_MALFORMED]);

    // 65 valid classes -> LIMIT_EXCEEDED
    let ok_cls_over_cap = enc_agg(b"a", 0, &vec![CLASS_READ; 65]);
    assert_eq!(handle_frame(&ok_cls_over_cap), vec![STATUS_LIMIT_EXCEEDED]);

    // Trailing byte -> MALFORMED
    let mut trailing = enc_lex(b"a");
    trailing.push(0x00);
    assert_eq!(handle_frame(&trailing), vec![STATUS_MALFORMED]);

    // Over-cap path 4096 ok vs 4097 LIMIT_EXCEEDED
    let mut p4096 = vec![b'/'];
    p4096.extend(vec![b'a'; 4095]);
    assert_eq!(
        handle_frame(&enc_eval_path(&p4096, &[], &[], &[], &[], &[], &[]))[0],
        STATUS_OK
    );
    let mut p4097 = vec![b'/'];
    p4097.extend(vec![b'a'; 4096]);
    assert_eq!(
        handle_frame(&enc_eval_path(&p4097, &[], &[], &[], &[], &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // BAD_POLICY outranks REFUSED_RELATIVE
    assert_eq!(
        handle_frame(&enc_eval_path(b"rel", &[b"\xFF"], &[], &[], &[], &[], &[])),
        vec![STATUS_BAD_POLICY]
    );
    assert_eq!(
        handle_frame(&enc_eval_path(b"rel", &[], &[b"/A"], &[], &[], &[], &[])),
        vec![STATUS_BAD_POLICY]
    );
    assert_eq!(
        handle_frame(&enc_eval_path(b"rel", &[], &[b"\x1F"], &[], &[], &[], &[])),
        vec![STATUS_BAD_POLICY]
    );
    assert_eq!(
        handle_frame(&enc_eval_path(b"rel", &[], &[b"\x7F"], &[], &[], &[], &[])),
        vec![STATUS_BAD_POLICY]
    );

    // Total globs cap: 256 ok vs 257 LIMIT_EXCEEDED (split across lists)
    let g100: Vec<&[u8]> = vec![b"/a"; 100];
    let g56: Vec<&[u8]> = vec![b"/a"; 56];
    let g57: Vec<&[u8]> = vec![b"/a"; 57];
    assert_eq!(
        handle_frame(&enc_eval_path(b"/x", &g100, &[], &g100, &g56, &[], &[]))[0],
        STATUS_OK
    );
    assert_eq!(
        handle_frame(&enc_eval_path(b"/x", &g100, &[], &g100, &g57, &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Safe entries cap: 32 ok vs 33 LIMIT_EXCEEDED
    let s32: Vec<&[u8]> = vec![b"/a"; 32];
    let s33: Vec<&[u8]> = vec![b"/a"; 33];
    assert_eq!(
        handle_frame(&enc_eval_path(b"/x", &[], &s32, &[], &[], &[], &[]))[0],
        STATUS_OK
    );
    assert_eq!(
        handle_frame(&enc_eval_path(b"/x", &[], &s33, &[], &[], &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Output caps (64 segs, 512 toks) vs later lexer error precedence!
    let mut segs65 = Vec::new();
    for i in 0..65 {
        if i > 0 {
            segs65.push(b'|');
        }
        segs65.push(b'a');
    }
    assert_eq!(handle_frame(&enc_lex(&segs65)), vec![STATUS_LIMIT_EXCEEDED]);
    // 65 segs followed by ';' -> LEX_SEMICOLON outranks LIMIT_EXCEEDED!
    let mut segs65_semi = segs65.clone();
    segs65_semi.push(b';');
    let (st, code, _, _) = dec_lex_resp(&handle_frame(&enc_lex(&segs65_semi)));
    assert_eq!((st, code), (STATUS_OK, LEX_SEMICOLON));

    // 65 segs in 0x03 with 1 class -> LIMIT_EXCEEDED outranks CLASS_COUNT_MISMATCH!
    assert_eq!(
        handle_frame(&enc_agg(&segs65, 0, &[CLASS_READ])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // 512 tokens ok vs 513 tokens LIMIT_EXCEEDED
    let toks512: Vec<u8> = (0..512).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    let toks513: Vec<u8> = (0..513).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    assert_eq!(handle_frame(&enc_lex(&toks512))[0], STATUS_OK);
    assert_eq!(handle_frame(&enc_lex(&toks513)), vec![STATUS_LIMIT_EXCEEDED]);

    // Command cap: 24576 ok vs 24577 LIMIT_EXCEEDED
    let cmd_ok = vec![b'a'; 24_576];
    let cmd_over = vec![b'a'; 24_577];
    assert_eq!(handle_frame(&enc_lex(&cmd_ok))[0], STATUS_OK);
    assert_eq!(handle_frame(&enc_lex(&cmd_over)), vec![STATUS_LIMIT_EXCEEDED]);
}
