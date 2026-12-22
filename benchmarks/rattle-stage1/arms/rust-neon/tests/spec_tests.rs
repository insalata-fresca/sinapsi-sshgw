use std::io::{Read, Write};
use std::process::{Command, Stdio};

use gate_filter::glob::{glob_matches, tokenize, Token};
use gate_filter::lexer::{lex_command, LexCode, LexError};
use gate_filter::path_policy::{evaluate_path_policy, validate_policy, PathVerdict, RawPolicy};
use gate_filter::protocol::{
    process_frame, MAX_CLASSES, MAX_COMMAND_BYTES, MAX_FRAME_BODY, MAX_GLOB_BYTES, MAX_PATH_BYTES,
    MAX_SAFE_BYTES, MAX_SAFE_ENTRIES, MAX_SEGMENTS, MAX_TOKENS, MAX_TOTAL_GLOBS,
    OP_AGGREGATE_PIPELINE_VERDICT, OP_EVALUATE_PATH_POLICY, OP_LEX_COMMAND, STATUS_BAD_POLICY,
    STATUS_CLASS_COUNT_MISMATCH, STATUS_LIMIT_EXCEEDED, STATUS_MALFORMED, STATUS_OK,
    STATUS_UNKNOWN_OPCODE,
};
use gate_filter::unicode::{is_blank, key_of_str, lower_u16, LOWER_TABLE};
use gate_filter::verdict::{
    aggregate_pipeline_verdict, AggregateOutcome, Cause, Decision, DenyKind, PipelineVerdict,
    SegmentClass, Tier, DECISIVE_NONE,
};

// ---------------------------------------------------------------------------
// Wire encoding helpers for tests
// ---------------------------------------------------------------------------

fn enc_bytes(out: &mut Vec<u8>, b: &[u8]) {
    out.extend_from_slice(&(b.len() as u16).to_be_bytes());
    out.extend_from_slice(b);
}

fn enc_bytes_list(out: &mut Vec<u8>, list: &[&[u8]]) {
    out.extend_from_slice(&(list.len() as u16).to_be_bytes());
    for item in list {
        enc_bytes(out, item);
    }
}

fn req_path_policy(
    path: &[u8],
    protected: &[&[u8]],
    safe: &[&[u8]],
    global_deny: &[&[u8]],
    global_allow_override: &[&[u8]],
    allow: &[&[u8]],
    deny: &[&[u8]],
) -> Vec<u8> {
    let mut body = vec![OP_EVALUATE_PATH_POLICY];
    enc_bytes(&mut body, path);
    enc_bytes_list(&mut body, protected);
    enc_bytes_list(&mut body, safe);
    enc_bytes_list(&mut body, global_deny);
    enc_bytes_list(&mut body, global_allow_override);
    enc_bytes_list(&mut body, allow);
    enc_bytes_list(&mut body, deny);
    body
}

fn req_lex(cmd: &[u8]) -> Vec<u8> {
    let mut body = vec![OP_LEX_COMMAND];
    enc_bytes(&mut body, cmd);
    body
}

fn req_verdict(cmd: &[u8], raw_secret_hit: u8, classes: &[u8]) -> Vec<u8> {
    let mut body = vec![OP_AGGREGATE_PIPELINE_VERDICT];
    enc_bytes(&mut body, cmd);
    body.push(raw_secret_hit);
    body.extend_from_slice(&(classes.len() as u16).to_be_bytes());
    body.extend_from_slice(classes);
    body
}

fn frame(body: &[u8]) -> Vec<u8> {
    let mut f = Vec::with_capacity(4 + body.len());
    f.extend_from_slice(&(body.len() as u32).to_be_bytes());
    f.extend_from_slice(body);
    f
}

fn decode_path_resp(resp: &[u8]) -> (u8, Vec<u8>) {
    assert_eq!(resp[0], STATUS_OK);
    let verdict = resp[1];
    let len = u16::from_be_bytes([resp[2], resp[3]]) as usize;
    assert_eq!(resp.len(), 4 + len);
    (verdict, resp[4..].to_vec())
}

fn decode_lex_resp(resp: &[u8]) -> (u8, u8, Option<Vec<Vec<Vec<u8>>>>) {
    assert_eq!(resp[0], STATUS_OK);
    let code = resp[1];
    let detail = resp[2];
    if code != LexCode::Lexed as u8 {
        assert_eq!(resp.len(), 3);
        return (code, detail, None);
    }
    let mut pos = 3;
    let seg_count = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
    pos += 2;
    let mut segs = Vec::with_capacity(seg_count);
    for _ in 0..seg_count {
        let tok_count = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
        pos += 2;
        let mut seg = Vec::with_capacity(tok_count);
        for _ in 0..tok_count {
            let tlen = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
            pos += 2;
            seg.push(resp[pos..pos + tlen].to_vec());
            pos += tlen;
        }
        segs.push(seg);
    }
    assert_eq!(pos, resp.len());
    (code, detail, Some(segs))
}

fn decode_verdict_resp(resp: &[u8]) -> (u8, u8, u8, u8, u8, u16) {
    assert_eq!(resp.len(), 8);
    assert_eq!(resp[0], STATUS_OK);
    let decisive = u16::from_be_bytes([resp[6], resp[7]]);
    (resp[1], resp[2], resp[3], resp[4], resp[5], decisive)
}

// ---------------------------------------------------------------------------
// Section 3: Unicode & Blank
// ---------------------------------------------------------------------------

#[test]
fn section3_unicode_lowering() {
    assert_eq!(LOWER_TABLE.len(), 1172);
    assert_eq!(lower_u16(b'A' as u16), b'a' as u16);
    assert_eq!(lower_u16(b'Z' as u16), b'z' as u16);
    assert_eq!(lower_u16(b'a' as u16), b'a' as u16);
    // U+212A KELVIN SIGN -> 'k'
    assert_eq!(lower_u16(0x212A), b'k' as u16);
    // U+0130 LATIN CAPITAL LETTER I WITH DOT ABOVE -> unchanged
    assert_eq!(lower_u16(0x0130), 0x0130);
    // Surrogates unchanged
    for s in [0xD800u16, 0xD801, 0xDBFF, 0xDC00, 0xDFFF] {
        assert_eq!(lower_u16(s), s);
    }
    // U+10400 DESERET CAPITAL LETTER LONG I is surrogate pair (0xD801, 0xDC00), not folded
    let deseret = "\u{10400}";
    assert_eq!(key_of_str(deseret), vec![0xD801, 0xDC00]);
    let deseret_lower = "\u{10428}";
    assert_eq!(key_of_str(deseret_lower), vec![0xD801, 0xDC28]);
    assert_ne!(key_of_str(deseret), key_of_str(deseret_lower));

    // Exhaustive check over all 65,536 u16 code units:
    // - U+0130 and surrogates never fold
    // - No code unit folds to glob metacharacters '*', '?', '/', '\n'
    for u in 0u16..=u16::MAX {
        let l = lower_u16(u);
        if u == 0x0130 || (0xD800..=0xDFFF).contains(&u) {
            assert_eq!(l, u);
        }
        if l != u {
            assert!(!matches!(l, 0x002A | 0x003F | 0x002F | 0x000A));
        }
    }
}

#[test]
fn section3_blank_exact_set() {
    assert!(is_blank(""));
    let all_blank_chars = [
        '\u{0009}', '\u{000A}', '\u{000B}', '\u{000C}', '\u{000D}', '\u{0020}', '\u{0085}',
        '\u{00A0}', '\u{1680}', '\u{2000}', '\u{2001}', '\u{2002}', '\u{2003}', '\u{2004}',
        '\u{2005}', '\u{2006}', '\u{2007}', '\u{2008}', '\u{2009}', '\u{200A}', '\u{2028}',
        '\u{2029}', '\u{202F}', '\u{205F}', '\u{3000}',
    ];
    let combined: String = all_blank_chars.iter().collect();
    assert!(is_blank(&combined));
    for c in all_blank_chars {
        assert!(is_blank(&c.to_string()), "expected U+{:04X} blank", c as u32);
    }
    // Explicitly NOT whitespace per Section 3
    assert!(!is_blank("\u{180E}"));
    assert!(!is_blank("\u{200B}"));
    assert!(!is_blank(" \u{200B} "));
    assert!(!is_blank("\u{FEFF}"));
    assert!(!is_blank("a"));
}

// ---------------------------------------------------------------------------
// Section 4: Glob matching
// ---------------------------------------------------------------------------

#[test]
fn section4_tokenize_rules() {
    assert_eq!(
        tokenize(&key_of_str("***")),
        vec![Token::Dstar, Token::Star]
    );
    assert_eq!(
        tokenize(&key_of_str("****")),
        vec![Token::Dstar, Token::Dstar]
    );
    assert_eq!(
        tokenize(&key_of_str("[a]\\?")),
        vec![
            Token::Lit(b'[' as u16),
            Token::Lit(b'a' as u16),
            Token::Lit(b']' as u16),
            Token::Lit(b'\\' as u16),
            Token::Qmark,
        ]
    );
}

#[test]
fn section4_all_spec_examples() {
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
        ("/i", "/\u{0130}", false),
        ("/DEMO/A", "/demo/a", true),
        ("", "", true),
        ("", "\n", true),
        ("", "\n\n", false),
    ];
    for &(glob, input, expected) in cases {
        assert_eq!(
            glob_matches(glob, input),
            expected,
            "glob={glob:?} input={input:?}"
        );
    }
}

#[test]
fn section4_glob_edge_cases() {
    // Brackets and backslash are literals in globs
    assert!(glob_matches("/demo/[a-z]\\x", "/demo/[a-z]\\x"));
    assert!(!glob_matches("/demo/[a-z]", "/demo/b"));
    // QMARK matches LF, not '/'
    assert!(glob_matches("/a?b", "/a\nb"));
    assert!(!glob_matches("/a?b", "/a/b"));
    // QMARK matches half a surrogate pair
    assert!(glob_matches("/?\u{1F600}", "/a\u{1F600}"));
    // *** = DSTAR STAR: DSTAR matches "x/y", STAR matches "\nz" (no '/')
    assert!(glob_matches("/demo/***", "/demo/x/y\nz"));
    // *** cannot cross a '/' AFTER an LF (since STAR stops at '/')
    assert!(!glob_matches("/demo/***", "/demo/x\ny/z"));
    // Glob ending in literal LF + trailing free LF
    assert!(glob_matches("/a\n", "/a\n"));
    assert!(glob_matches("/a\n", "/a\n\n"));
    assert!(!glob_matches("/a\n", "/a\n\n\n"));
    assert!(!glob_matches("/a\n", "/a"));
    // Astral character case is NOT folded
    assert!(!glob_matches("/\u{10400}", "/\u{10428}"));
    assert!(glob_matches("/\u{10400}", "/\u{10400}"));
}

// ---------------------------------------------------------------------------
// Section 5: Path policy
// ---------------------------------------------------------------------------

#[test]
fn section5_3_all_examples_default_mode() {
    let raw = RawPolicy {
        protected: vec![b"/demo/dev/**", b"**/.demo-keys/**"],
        safe: vec![b"/demo/dev/null"],
        global_deny: vec![b"**/secrets/**"],
        global_allow_override: vec![b"**/app/**/*.conf"],
        allow: vec![],
        deny: vec![b"/demo/private/**"],
    };
    let policy = validate_policy(&raw).expect("valid policy");

    let cases: &[(&[u8], PathVerdict, &[u8])] = &[
        (b"/demo/dev/null", PathVerdict::Allow, b"/demo/dev/null"),
        (b"/DEMO/DEV/NULL", PathVerdict::Allow, b"/DEMO/DEV/NULL"),
        (
            b"/demo/dev/null/",
            PathVerdict::DenyProtected,
            b"/demo/dev/null",
        ),
        (
            b"/demo/dev/./null",
            PathVerdict::DenyProtected,
            b"/demo/dev/null",
        ),
        (
            b"/demo/dev/null\n",
            PathVerdict::DenyProtected,
            b"/demo/dev/null\n",
        ),
        (
            b"/demo/x/../.demo-keys/../ok",
            PathVerdict::DenyProtected,
            b"/demo/ok",
        ),
        (
            b"/demo/secrets/token.txt",
            PathVerdict::DenyDenylist,
            b"/demo/secrets/token.txt",
        ),
        (
            b"/demo/secrets/app/a/b.conf",
            PathVerdict::Allow,
            b"/demo/secrets/app/a/b.conf",
        ),
        (b"/a//b/./c/", PathVerdict::Allow, b"/a/b/c"),
        (b"/a/..", PathVerdict::Allow, b"/"),
        (b"/..", PathVerdict::RefusedEscapesRoot, b""),
        (b"demo", PathVerdict::RefusedRelative, b""),
        (b"\xFF", PathVerdict::RefusedRelative, b""),
        (b"/x\xFF", PathVerdict::RefusedInvalidUtf8, b""),
        (b"/a]", PathVerdict::RefusedWildcard, b""),
        // Step 2 precedes step 3
        (b"/*\xFF", PathVerdict::RefusedInvalidUtf8, b""),
        // Backslash is NOT a path wildcard
        (b"/a\\b", PathVerdict::Allow, b"/a\\b"),
        // Override also suppresses explicit `deny` in default mode (Section 5.2 step 8)
        (
            b"/demo/private/app/x/y.conf",
            PathVerdict::Allow,
            b"/demo/private/app/x/y.conf",
        ),
        (
            b"/demo/private/x",
            PathVerdict::DenyDenylist,
            b"/demo/private/x",
        ),
    ];

    for &(input, expected_verdict, expected_canon) in cases {
        let (v, c) = evaluate_path_policy(input, &policy);
        assert_eq!(
            (v, c.as_slice()),
            (expected_verdict, expected_canon),
            "input={input:?}"
        );
    }
}

#[test]
fn section5_3_allowlist_mode_examples() {
    let raw = RawPolicy {
        protected: vec![b"/demo/dev/**", b"**/.demo-keys/**"],
        safe: vec![b"/demo/dev/null"],
        global_deny: vec![b"**/secrets/**"],
        global_allow_override: vec![b"**/app/**/*.conf"],
        allow: vec![b"/demo/**"],
        deny: vec![b"/demo/private/**"],
    };
    let policy = validate_policy(&raw).expect("valid policy");

    assert_eq!(
        evaluate_path_policy(b"/demo/secrets/token.txt", &policy),
        (PathVerdict::Allow, b"/demo/secrets/token.txt".to_vec())
    );
    assert_eq!(
        evaluate_path_policy(b"/demo/private/x", &policy),
        (PathVerdict::DenyRule, b"/demo/private/x".to_vec())
    );
    // In allowlist mode, globalAllowOverride does NOT override `deny`!
    assert_eq!(
        evaluate_path_policy(b"/demo/private/app/a/b.conf", &policy),
        (
            PathVerdict::DenyRule,
            b"/demo/private/app/a/b.conf".to_vec()
        )
    );
    assert_eq!(
        evaluate_path_policy(b"/other", &policy),
        (PathVerdict::DenyNotAllowlisted, b"/other".to_vec())
    );
    assert_eq!(
        evaluate_path_policy(b"/demo/dev/tty", &policy),
        (PathVerdict::DenyProtected, b"/demo/dev/tty".to_vec())
    );
}

#[test]
fn section5_1_bad_policy_validation() {
    // Uppercase in safe -> BAD_POLICY
    let resp = process_frame(&req_path_policy(
        b"/a",
        &[],
        &[b"/demo/Dev/null"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(resp, vec![STATUS_BAD_POLICY]);

    // Byte < 0x20 in safe -> BAD_POLICY
    let resp = process_frame(&req_path_policy(
        b"/a",
        &[],
        &[b"/demo/\t"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(resp, vec![STATUS_BAD_POLICY]);

    // Byte > 0x7E (0x7F or non-ASCII) in safe -> BAD_POLICY
    for bad_safe in [&b"/demo/\x7F"[..], &b"/demo/\xC3\xA9"[..]] {
        let resp = process_frame(&req_path_policy(
            b"/a",
            &[],
            &[bad_safe],
            &[],
            &[],
            &[],
            &[],
        ));
        assert_eq!(resp, vec![STATUS_BAD_POLICY]);
    }

    // Empty safe entry is valid (vacuously 0x20..=0x7E and no A..Z)
    let resp = process_frame(&req_path_policy(b"/a", &[], &[b""], &[], &[], &[], &[]));
    assert_eq!(decode_path_resp(&resp), (PathVerdict::Allow as u8, b"/a".to_vec()));

    // Invalid UTF-8 in each of the 5 glob lists -> BAD_POLICY
    let bad_utf8: &[&[u8]] = &[b"/\xFF"];
    for idx in 0..5 {
        let mut lists: [&[&[u8]]; 5] = [&[]; 5];
        lists[idx] = bad_utf8;
        let resp = process_frame(&req_path_policy(
            b"relative-still-bad-policy-first",
            lists[0],
            &[],
            lists[1],
            lists[2],
            lists[3],
            lists[4],
        ));
        assert_eq!(resp, vec![STATUS_BAD_POLICY], "glob list index {idx}");
    }
}

// ---------------------------------------------------------------------------
// Section 6.1 & 6.2: Lexer
// ---------------------------------------------------------------------------

#[test]
fn section6_2_all_spec_examples() {
    let ok_cases: &[(&[u8], Vec<Vec<&[u8]>>)] = &[
        (b"a \"\\\\\" b", vec![vec![b"a", b"\\", b"b"]]),
        (b"a\"\\q\"", vec![vec![b"a\\q"]]),
        (b"a\"b\"c '' d", vec![vec![b"abc", b"", b"d"]]),
        (b"\"\"#", vec![vec![b"#"]]),
        (b"a#b", vec![vec![b"a#b"]]),
        (
            b"cat f 2>/dev/null | wc",
            vec![vec![b"cat", b"f"], vec![b"wc"]],
        ),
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

    for (input, expected) in ok_cases {
        let got = lex_command(input).unwrap_or_else(|e| panic!("input={input:?} failed: {e:?}"));
        let exp: Vec<Vec<Vec<u8>>> = expected
            .iter()
            .map(|seg| seg.iter().map(|tok| tok.to_vec()).collect())
            .collect();
        assert_eq!(got, exp, "input={input:?}");
    }

    let err_cases: &[(&[u8], LexCode, u8)] = &[
        (b"a\"\\$\"", LexCode::DquoteExpansion, b'$'),
        (b"#a", LexCode::Comment, 0),
        (b"a &>&1", LexCode::Ampersand, 0),
        (b"a x>/dev/null", LexCode::Redirect, 0),
        (b"\"a\">/dev/null", LexCode::Redirect, 0),
        (b"a 1>2", LexCode::Redirect, 0),
        (b"a >/dev/null;", LexCode::Redirect, 0),
        (b"a||b", LexCode::EmptyStage, 0),
        (b"| a", LexCode::EmptyStage, 0),
        (b"a |", LexCode::EmptyFinalStage, 0),
        (b"ls * ;", LexCode::Semicolon, 0),
        (b"ls *|", LexCode::EmptyFinalStage, 0),
        (b"ls ~", LexCode::PathExpansion, 0),
        (b"a=~", LexCode::PathExpansion, 0),
    ];

    for &(input, code, detail) in err_cases {
        let got = lex_command(input);
        assert_eq!(
            got,
            Err(LexError { code, detail }),
            "input={input:?}"
        );
    }
}

#[test]
fn section6_1_lexer_edge_cases() {
    // Escaped dquote and backslash runs inside double quotes
    assert_eq!(
        lex_command(b"\"\\\"\""),
        Err(LexError {
            code: LexCode::EscapedDquote,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"\"\\\\\\\"\""),
        Err(LexError {
            code: LexCode::EscapedDquote,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"\"\\\\\\\\\""),
        Ok(vec![vec![b"\\\\".to_vec()]])
    );
    assert_eq!(
        lex_command(b"\"abc\\"),
        Err(LexError {
            code: LexCode::UnterminatedQuote,
            detail: 0
        })
    );
    // Double quote backtick expansion
    assert_eq!(
        lex_command(b"\"a`b\""),
        Err(LexError {
            code: LexCode::DquoteExpansion,
            detail: b'`'
        })
    );
    // Single quotes treat backslash, $, `, ", *, ~ as literals
    assert_eq!(
        lex_command(b"'\\$`\"*~'"),
        Ok(vec![vec![b"\\$`\"*~".to_vec()]])
    );

    // Every CONTROL byte reports itself as detail
    for &b in b"<(){}`$\\\n\r" {
        let input = [b'a', b' ', b];
        assert_eq!(
            lex_command(&input),
            Err(LexError {
                code: LexCode::Control,
                detail: b
            }),
            "control byte 0x{b:02X}"
        );
    }

    // Redirect boundaries: 9-byte /dev/null check, quoted digits, &>/dev/null flushing
    assert_eq!(
        lex_command(b"a >/dev/nul"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a >/dev/null2"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a >/dev/null\n"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"\"2\">/dev/null"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"\"\"2>/dev/null"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"2>&"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"2>&1a"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a 2>&1|b"),
        Ok(vec![vec![b"a".to_vec()], vec![b"b".to_vec()]])
    );
    // `a&>/dev/null` calls END() so `a` is kept!
    assert_eq!(lex_command(b"a&>/dev/null"), Ok(vec![vec![b"a".to_vec()]]));
    assert_eq!(
        lex_command(b"a&>>/dev/null|b"),
        Ok(vec![vec![b"a".to_vec()], vec![b"b".to_vec()]])
    );
    assert_eq!(lex_command(b"123>/dev/null"), Ok(vec![]));

    // Tilde and bracket rules
    assert_eq!(lex_command(b"ls a]"), Ok(vec![vec![b"ls".to_vec(), b"a]".to_vec()]]));
    assert_eq!(
        lex_command(b"ls a["),
        Err(LexError {
            code: LexCode::PathExpansion,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"ls a?"),
        Err(LexError {
            code: LexCode::PathExpansion,
            detail: 0
        })
    );
    assert_eq!(lex_command(b"a=b~"), Ok(vec![vec![b"a=b~".to_vec()]]));
    assert_eq!(lex_command(b"'='~"), Ok(vec![vec![b"=~".to_vec()]]));
    assert_eq!(lex_command(b"\"\"~"), Ok(vec![vec![b"~".to_vec()]]));
    assert_eq!(
        lex_command(b"=~"),
        Err(LexError {
            code: LexCode::PathExpansion,
            detail: 0
        })
    );

    // Deferred path expansion loses to unterminated quote and empty final stage
    assert_eq!(
        lex_command(b"ls * \""),
        Err(LexError {
            code: LexCode::UnterminatedQuote,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"ls ~ |"),
        Err(LexError {
            code: LexCode::EmptyFinalStage,
            detail: 0
        })
    );
    // Additional subtle redirect & stage boundary cases
    assert_eq!(
        lex_command(b"2>/dev/null|a"),
        Err(LexError {
            code: LexCode::EmptyStage,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a|2>/dev/null"),
        Err(LexError {
            code: LexCode::EmptyFinalStage,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a >>&1"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a >>>/dev/null"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"\"\"&>/dev/null"),
        Ok(vec![vec![b"".to_vec()]])
    );
    assert_eq!(
        lex_command(b"1\"\"2>/dev/null"),
        Err(LexError {
            code: LexCode::Redirect,
            detail: 0
        })
    );
    assert_eq!(
        lex_command(b"a\x0Bb"),
        Ok(vec![vec![b"a\x0Bb".to_vec()]])
    );
}

// ---------------------------------------------------------------------------
// Section 6.3 & 6.4: AggregatePipelineVerdict
// ---------------------------------------------------------------------------

#[test]
fn section6_4_all_spec_examples_and_rules() {
    // Positive ALLOW
    assert_eq!(
        aggregate_pipeline_verdict(b"cat /demo/a | wc -l", false, &[SegmentClass::Read, SegmentClass::Read]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Allow,
            tier: Tier::Read,
            deny_kind: DenyKind::None,
            cause: Cause::Aggregated,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );

    // Spec example 1: [READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE]
    assert_eq!(
        aggregate_pipeline_verdict(
            b"a | b | c",
            false,
            &[
                SegmentClass::Read,
                SegmentClass::WriteIrreversible,
                SegmentClass::WriteReversible,
            ]
        ),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::RequiresApproval,
            tier: Tier::WriteIrreversible,
            deny_kind: DenyKind::None,
            cause: Cause::Aggregated,
            lex_code: 0,
            decisive: 2,
        })
    );

    // Spec example 2: [UNKNOWN, WRITE_REVERSIBLE, SECRET]
    assert_eq!(
        aggregate_pipeline_verdict(
            b"a | b | c",
            false,
            &[
                SegmentClass::Unknown,
                SegmentClass::WriteReversible,
                SegmentClass::Secret,
            ]
        ),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
            cause: Cause::Aggregated,
            lex_code: 0,
            decisive: 2,
        })
    );

    // First FORBIDDEN/UNKNOWN fixes classification deny; later approval does not overwrite decisive
    assert_eq!(
        aggregate_pipeline_verdict(
            b"a | b | c",
            false,
            &[
                SegmentClass::Forbidden,
                SegmentClass::Unknown,
                SegmentClass::WriteIrreversible,
            ]
        ),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::Aggregated,
            lex_code: 0,
            decisive: 0,
        })
    );

    // Secret stops at first secret
    assert_eq!(
        aggregate_pipeline_verdict(
            b"a | b | c",
            false,
            &[
                SegmentClass::Forbidden,
                SegmentClass::Secret,
                SegmentClass::Secret,
            ]
        ),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
            cause: Cause::Aggregated,
            lex_code: 0,
            decisive: 1,
        })
    );

    // Invalid UTF-8 (ignores rawSecretHit & cls)
    assert_eq!(
        aggregate_pipeline_verdict(b"\xFF", true, &[SegmentClass::Read, SegmentClass::Secret]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::InvalidUtf8,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );

    // Blank (Unicode whitespace)
    assert_eq!(
        aggregate_pipeline_verdict("\u{3000}\u{00A0}\t".as_bytes(), true, &[SegmentClass::Read]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::Blank,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );

    // U+200B is NOT blank -> lexes as 1 segment
    assert_eq!(
        aggregate_pipeline_verdict("\u{200B}".as_bytes(), false, &[SegmentClass::Read]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Allow,
            tier: Tier::Read,
            deny_kind: DenyKind::None,
            cause: Cause::Aggregated,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );

    // LEX_ERROR: PATH_EXPANSION -> SECRET_PATH even when raw_secret_hit == false
    assert_eq!(
        aggregate_pipeline_verdict(b"ls *", false, &[]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
            cause: Cause::LexError,
            lex_code: LexCode::PathExpansion as u8,
            decisive: DECISIVE_NONE,
        })
    );

    // LEX_ERROR: other error with raw_secret_hit false vs true
    assert_eq!(
        aggregate_pipeline_verdict(b"a ; b", false, &[]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::LexError,
            lex_code: LexCode::Semicolon as u8,
            decisive: DECISIVE_NONE,
        })
    );
    assert_eq!(
        aggregate_pipeline_verdict(b"a ; b", true, &[]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
            cause: Cause::LexError,
            lex_code: LexCode::Semicolon as u8,
            decisive: DECISIVE_NONE,
        })
    );

    // NO_SEGMENTS beats CLASS_COUNT_MISMATCH
    assert_eq!(
        aggregate_pipeline_verdict(b"2>/dev/null", true, &[SegmentClass::Read]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::NoSegments,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );

    // CLASS_COUNT_MISMATCH
    assert_eq!(
        aggregate_pipeline_verdict(b"a | b", false, &[SegmentClass::Read]),
        AggregateOutcome::ClassCountMismatch
    );
}

// ---------------------------------------------------------------------------
// Section 7: Wire protocol precedence & exact caps
// ---------------------------------------------------------------------------

#[test]
fn section7_2_precedence_rules() {
    // 1. UNKNOWN_OPCODE ignores garbage rest of body
    assert_eq!(process_frame(&[0x00]), vec![STATUS_UNKNOWN_OPCODE]);
    assert_eq!(process_frame(&[0x04, 0xFF, 0xFF]), vec![STATUS_UNKNOWN_OPCODE]);
    assert_eq!(process_frame(&[0xFF]), vec![STATUS_UNKNOWN_OPCODE]);

    // 2. MALFORMED beats LIMIT_EXCEEDED and BAD_POLICY
    // Opcode 0x01: trailing byte even with over-cap path & bad policy
    let mut bad01 = req_path_policy(
        &vec![b'a'; MAX_PATH_BYTES + 10],
        &[b"\xFF"],
        &[b"UPPER"],
        &[],
        &[],
        &[],
        &[],
    );
    bad01.push(0x00); // trailing byte
    assert_eq!(process_frame(&bad01), vec![STATUS_MALFORMED]);

    // Opcode 0x02: trailing byte even with over-cap command
    let mut bad02 = req_lex(&vec![b'a'; MAX_COMMAND_BYTES + 10]);
    bad02.push(0x00);
    assert_eq!(process_frame(&bad02), vec![STATUS_MALFORMED]);

    // Opcode 0x03: invalid class byte (0x06) beats LIMIT_EXCEEDED (>64 classes) and INVALID_UTF8
    let mut over_classes_bad_enum = vec![0x00u8; MAX_CLASSES + 1];
    over_classes_bad_enum[MAX_CLASSES] = 0x06;
    assert_eq!(
        process_frame(&req_verdict(b"\xFF", 0, &over_classes_bad_enum)),
        vec![STATUS_MALFORMED]
    );

    // Opcode 0x03: rawSecretHit > 1 -> MALFORMED even when command over cap
    assert_eq!(
        process_frame(&req_verdict(&vec![b'a'; MAX_COMMAND_BYTES + 1], 2, &[])),
        vec![STATUS_MALFORMED]
    );

    // 3. LIMIT_EXCEEDED beats BAD_POLICY
    let resp = process_frame(&req_path_policy(
        &vec![b'a'; MAX_PATH_BYTES + 1],
        &[b"\xFF"],
        &[b"UPPER"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(resp, vec![STATUS_LIMIT_EXCEEDED]);

    // 5. Lexer error outranks output segment cap (65 segments + ';' or '*')
    let mut segs_65_star = b"*".to_vec();
    for _ in 0..64 {
        segs_65_star.extend_from_slice(b"|a");
    }
    let resp = process_frame(&req_lex(&segs_65_star));
    assert_eq!(decode_lex_resp(&resp), (LexCode::PathExpansion as u8, 0, None));

    // Output segment cap outranks CLASS_COUNT_MISMATCH in opcode 0x03
    let segs_65_valid: Vec<u8> = (0..65).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    assert_eq!(
        process_frame(&req_verdict(&segs_65_valid, 0, &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
}

#[test]
fn section7_3_exact_cap_boundaries() {
    // Path cap: 4096 OK, 4097 LIMIT_EXCEEDED
    let mut p_ok = vec![b'/'];
    p_ok.resize(MAX_PATH_BYTES, b'a');
    let resp = process_frame(&req_path_policy(&p_ok, &[], &[], &[], &[], &[], &[]));
    assert_eq!(resp[0], STATUS_OK);
    let mut p_over = p_ok.clone();
    p_over.push(b'a');
    assert_eq!(
        process_frame(&req_path_policy(&p_over, &[], &[], &[], &[], &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Single glob cap: 256 OK, 257 LIMIT_EXCEEDED
    let g_ok = vec![b'a'; MAX_GLOB_BYTES];
    let g_over = vec![b'a'; MAX_GLOB_BYTES + 1];
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &[&g_ok], &[], &[], &[], &[], &[]))[0],
        STATUS_OK
    );
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &[&g_over], &[], &[], &[], &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Total globs across all 5 lists: 256 OK, 257 LIMIT_EXCEEDED
    assert_eq!(MAX_TOTAL_GLOBS, 256);
    let g60: Vec<&[u8]> = vec![b"/x"; 60];
    let g16: Vec<&[u8]> = vec![b"/x"; 16];
    let g17: Vec<&[u8]> = vec![b"/x"; 17];
    // 60 + 60 + 60 + 60 + 16 = 256
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &g60, &[], &g60, &g60, &g60, &g16))[0],
        STATUS_OK
    );
    // 60 + 60 + 60 + 60 + 17 = 257
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &g60, &[], &g60, &g60, &g60, &g17)),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Safe entries cap: 32 OK, 33 LIMIT_EXCEEDED; each <= 256 bytes
    let s32: Vec<&[u8]> = vec![b"/a"; MAX_SAFE_ENTRIES];
    let s33: Vec<&[u8]> = vec![b"/a"; MAX_SAFE_ENTRIES + 1];
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &[], &s32, &[], &[], &[], &[]))[0],
        STATUS_OK
    );
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &[], &s33, &[], &[], &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
    let safe_ok = vec![b'a'; MAX_SAFE_BYTES];
    let safe_over = vec![b'a'; MAX_SAFE_BYTES + 1];
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &[], &[&safe_ok], &[], &[], &[], &[]))[0],
        STATUS_OK
    );
    assert_eq!(
        process_frame(&req_path_policy(b"/a", &[], &[&safe_over], &[], &[], &[], &[])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Command cap: 24576 OK, 24577 LIMIT_EXCEEDED (0x02 and 0x03)
    let cmd_ok = vec![b'a'; MAX_COMMAND_BYTES];
    let cmd_over = vec![b'a'; MAX_COMMAND_BYTES + 1];
    assert_eq!(process_frame(&req_lex(&cmd_ok))[0], STATUS_OK);
    assert_eq!(process_frame(&req_lex(&cmd_over)), vec![STATUS_LIMIT_EXCEEDED]);
    assert_eq!(process_frame(&req_verdict(&cmd_ok, 0, &[0]))[0], STATUS_OK);
    assert_eq!(
        process_frame(&req_verdict(&cmd_over, 0, &[0])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Segments cap: 64 OK, 65 LIMIT_EXCEEDED
    let seg64: Vec<u8> = (0..MAX_SEGMENTS).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    let seg65: Vec<u8> = (0..=MAX_SEGMENTS).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    assert_eq!(process_frame(&req_lex(&seg64))[0], STATUS_OK);
    assert_eq!(process_frame(&req_lex(&seg65)), vec![STATUS_LIMIT_EXCEEDED]);
    assert_eq!(
        process_frame(&req_verdict(&seg64, 0, &vec![0u8; MAX_SEGMENTS]))[0],
        STATUS_OK
    );

    // Tokens cap: 512 OK, 513 LIMIT_EXCEEDED
    let tok512: Vec<u8> = (0..MAX_TOKENS).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    let tok513: Vec<u8> = (0..=MAX_TOKENS).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    assert_eq!(process_frame(&req_lex(&tok512))[0], STATUS_OK);
    assert_eq!(process_frame(&req_lex(&tok513)), vec![STATUS_LIMIT_EXCEEDED]);
    assert_eq!(process_frame(&req_verdict(&tok512, 0, &[0]))[0], STATUS_OK);
    assert_eq!(
        process_frame(&req_verdict(&tok513, 0, &[0])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Classes cap: 64 OK, 65 LIMIT_EXCEEDED
    assert_eq!(
        process_frame(&req_verdict(b"a", 0, &vec![0u8; MAX_CLASSES])),
        vec![STATUS_CLASS_COUNT_MISMATCH]
    );
    assert_eq!(
        process_frame(&req_verdict(b"a", 0, &vec![0u8; MAX_CLASSES + 1])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
}

// ---------------------------------------------------------------------------
// Section 7.1 & Section 8 (W1-W5): Subprocess framing tests on gate-filter
// ---------------------------------------------------------------------------

fn run_bin(input: &[u8]) -> (i32, Vec<u8>) {
    let bin = env!("CARGO_BIN_EXE_gate-filter");
    let mut child = Command::new(bin)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("failed to spawn gate-filter");
    {
        let mut stdin = child.stdin.take().unwrap();
        let _ = stdin.write_all(input);
    }
    let output = child.wait_with_output().expect("wait failed");
    (output.status.code().unwrap_or(-1), output.stdout)
}

fn parse_frames(mut raw: &[u8]) -> Vec<Vec<u8>> {
    let mut frames = Vec::new();
    while !raw.is_empty() {
        assert!(raw.len() >= 4);
        let len = u32::from_be_bytes([raw[0], raw[1], raw[2], raw[3]]) as usize;
        raw = &raw[4..];
        assert!(raw.len() >= len);
        frames.push(raw[..len].to_vec());
        raw = &raw[len..];
    }
    frames
}

#[test]
fn wrapper_w1_to_w5_framing_and_exit_codes() {
    // W2: Empty stdin -> exit 0, empty stdout
    let (code, out) = run_bin(&[]);
    assert_eq!(code, 0);
    assert!(out.is_empty());

    // Multi-frame stream with all 3 opcodes + error statuses + recovery
    let mut stream = Vec::new();
    stream.extend_from_slice(&frame(&req_path_policy(
        b"/demo/dev/null",
        &[b"/demo/dev/**"],
        &[b"/demo/dev/null"],
        &[],
        &[],
        &[],
        &[],
    )));
    stream.extend_from_slice(&frame(&[0x99, 1, 2, 3]));
    stream.extend_from_slice(&frame(&req_lex(b"cat f 2>/dev/null | wc")));
    stream.extend_from_slice(&frame(&req_verdict(
        b"a | b | c",
        0,
        &[0x00, 0x02, 0x01],
    )));
    let (code, out) = run_bin(&stream);
    assert_eq!(code, 0);
    let resps = parse_frames(&out);
    assert_eq!(resps.len(), 4);
    assert_eq!(
        decode_path_resp(&resps[0]),
        (PathVerdict::Allow as u8, b"/demo/dev/null".to_vec())
    );
    assert_eq!(resps[1], vec![STATUS_UNKNOWN_OPCODE]);
    assert_eq!(
        decode_lex_resp(&resps[2]),
        (
            0,
            0,
            Some(vec![
                vec![b"cat".to_vec(), b"f".to_vec()],
                vec![b"wc".to_vec()],
            ])
        )
    );
    assert_eq!(decode_verdict_resp(&resps[3]), (1, 2, 0, 0, 0, 2));

    // W3: Length 0 after valid frame -> valid frame flushed, then exit 2 with no response for bad frame
    let mut bad_zero = frame(&req_lex(b"ok"));
    bad_zero.extend_from_slice(&0u32.to_be_bytes());
    let (code, out) = run_bin(&bad_zero);
    assert_eq!(code, 2);
    assert_eq!(parse_frames(&out).len(), 1);

    // W3: Length 65537 -> exit 2
    let mut bad_over = Vec::new();
    bad_over.extend_from_slice(&((MAX_FRAME_BODY as u32) + 1).to_be_bytes());
    let (code, out) = run_bin(&bad_over);
    assert_eq!(code, 2);
    assert!(out.is_empty());

    // Exact max frame body 65536 (unknown opcode 0xEE + 65535 padding bytes) -> exit 0!
    let mut max_body = vec![0xEE; MAX_FRAME_BODY];
    max_body[0] = 0xEE;
    let (code, out) = run_bin(&frame(&max_body));
    assert_eq!(code, 0);
    assert_eq!(parse_frames(&out), vec![vec![STATUS_UNKNOWN_OPCODE]]);

    // W3: Truncated header (1, 2, 3 bytes) -> exit 2
    for trunc_len in 1..=3 {
        let (code, out) = run_bin(&[0u8; 3][..trunc_len]);
        assert_eq!(code, 2);
        assert!(out.is_empty());
    }

    // W3: Truncated body -> exit 2, no response for truncated frame
    let mut trunc_body = frame(&req_lex(b"ok"));
    trunc_body.extend_from_slice(&10u32.to_be_bytes());
    trunc_body.extend_from_slice(&[0x02; 9]);
    let (code, out) = run_bin(&trunc_body);
    assert_eq!(code, 2);
    assert_eq!(parse_frames(&out).len(), 1);
}

#[test]
fn wrapper_w4_interactive_streaming_flush() {
    // Verify the filter flushes each response immediately before reading the next frame.
    let bin = env!("CARGO_BIN_EXE_gate-filter");
    let mut child = Command::new(bin)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("spawn failed");

    let mut stdin = child.stdin.take().unwrap();
    let mut stdout = child.stdout.take().unwrap();

    for i in 0..5u8 {
        let req = frame(&req_lex(&[b'a' + i]));
        stdin.write_all(&req).unwrap();
        stdin.flush().unwrap();

        let mut hdr = [0u8; 4];
        stdout.read_exact(&mut hdr).unwrap();
        let len = u32::from_be_bytes(hdr) as usize;
        let mut resp = vec![0u8; len];
        stdout.read_exact(&mut resp).unwrap();
        let (code, detail, segs) = decode_lex_resp(&resp);
        assert_eq!((code, detail), (0, 0));
        assert_eq!(segs, Some(vec![vec![vec![b'a' + i]]]));
    }

    drop(stdin);
    let status = child.wait().unwrap();
    assert_eq!(status.code(), Some(0));
}
