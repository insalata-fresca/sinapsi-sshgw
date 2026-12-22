use std::io::{Read, Write};
use std::process::{Command, Stdio};

use gate_filter::glob::{glob_matches, tokenize, Token};
use gate_filter::lexer::{is_forbidden_control_byte, lex_command, LexCode, LexError};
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
// D1: Include the subtree root
// ---------------------------------------------------------------------------

#[test]
fn d1_glob_subtree_root_semantics() {
    // Basic eligible suffix: U ++ [LIT('/'), DSTAR] with |U| >= 1
    assert!(glob_matches("/demo/**", "/demo"));
    assert!(glob_matches("/demo/**", "/demo/"));
    assert!(glob_matches("/demo/**", "/demo/a"));
    assert!(glob_matches("/demo/**", "/demo\n"));
    assert!(glob_matches("/demo/**", "/demo/\n"));
    assert!(!glob_matches("/demo/**", "/demo\n\n"));
    assert!(!glob_matches("/demo/**", "/demo/a\nb"));
    assert!(!glob_matches("/demo/**", "/demo2"));
    assert!(!glob_matches("/demo/**", "/dem"));

    // Case folding and wildcards inside U
    assert!(glob_matches("/D?mo/**", "/demo"));
    assert!(glob_matches("/D?mo/**", "/demo\n"));
    assert!(glob_matches("/D?mo/**", "/d\nmo"));
    assert!(glob_matches("/D?mo/**", "/d\nmo\n"));
    assert!(!glob_matches("/D?mo/**", "/demo\n\n"));
    assert!(glob_matches("/DEMO/**", "/demo"));
    assert!(glob_matches("/demo/**", "/DEMO"));
    assert!(glob_matches("/\u{212A}/**", "/k"));
    assert!(glob_matches("/k/**", "/\u{212A}"));
    assert!(!glob_matches("/i/**", "/\u{0130}"));
    assert!(glob_matches("/??/**", "/\u{1F600}"));
    assert!(!glob_matches("/?/**", "/\u{1F600}"));

    // Non-eligible suffixes: no prefix, STAR suffix, two DSTARs, trailing slash
    assert!(!glob_matches("/**", ""));
    assert!(!glob_matches("/**", "\n"));
    assert!(glob_matches("/**", "/"));
    assert!(glob_matches("/**", "/\n"));

    assert!(!glob_matches("/demo/***", "/demo"));
    assert!(glob_matches("/demo/***", "/demo/"));
    assert!(glob_matches("/demo/***", "/demo/a\nb"));

    assert!(!glob_matches("/demo/****", "/demo"));
    assert!(glob_matches("/demo/****", "/demo/"));

    // Non-recursive: /demo/**/** has U = /demo/** which requires a trailing '/'
    assert!(!glob_matches("/demo/**/**", "/demo"));
    assert!(glob_matches("/demo/**/**", "/demo/"));
    assert!(glob_matches("/demo/**/**", "/demo/a"));
    assert!(glob_matches("/demo/**/**", "/demo/a/b"));
    assert!(!glob_matches("/demo/**/**", "/demo/a\nb"));

    // No token is optional elsewhere
    assert!(!glob_matches("/demo/**/foo", "/demo/foo"));
    assert!(glob_matches("/demo/**/foo", "/demo//foo"));
    assert!(glob_matches("/demo/**/foo", "/demo/x/foo"));
    assert!(!glob_matches("/demo/**/", "/demo"));
    assert!(!glob_matches("/demo/**/", "/demo/"));
    assert!(glob_matches("/demo/**/", "/demo//"));

    // Nonempty prefix U that itself matches an empty sequence
    assert!(glob_matches("*/**", ""));
    assert!(glob_matches("*/**", "\n"));
    assert!(glob_matches("*/**", "\n\n"));
    assert!(glob_matches("*/**", "a\nb"));
    assert!(glob_matches("*/**", "/"));
    assert!(glob_matches("*/**", "a/b"));

    assert!(glob_matches("**/**", ""));
    assert!(glob_matches("**/**", "\n"));
    assert!(!glob_matches("**/**", "\n\n"));
    assert!(glob_matches("**/**", "a"));
    assert!(glob_matches("**/**", "a\n"));
    assert!(!glob_matches("**/**", "a\n\n"));

    // Single-token prefixes
    assert!(glob_matches("//**", "/"));
    assert!(glob_matches("//**", "/\n"));
    assert!(glob_matches("//**", "//"));
    assert!(!glob_matches("//**", ""));
    assert!(!glob_matches("//**", "/a"));

    assert!(glob_matches("a/**", "a"));
    assert!(glob_matches("a/**", "a/"));
    assert!(glob_matches("a/**", "a\n"));
    assert!(!glob_matches("a/**", "ab"));

    // Prefix consuming LF via LIT('\n') or QMARK before final free LF
    assert!(glob_matches("/demo\n/**", "/demo\n"));
    assert!(glob_matches("/demo\n/**", "/demo\n\n"));
    assert!(!glob_matches("/demo\n/**", "/demo"));
    assert!(!glob_matches("/demo\n/**", "/demo\n\n\n"));

    assert!(glob_matches("/demo/?/**", "/demo/\n"));
    assert!(glob_matches("/demo/?/**", "/demo/\n\n"));
    assert!(!glob_matches("/demo/?/**", "/demo/"));
    assert!(!glob_matches("/demo/?/**", "/demo/\n\n\n"));

    assert!(glob_matches("/demo/*/**", "/demo/"));
    assert!(glob_matches("/demo/*/**", "/demo/a\nb"));
    assert!(glob_matches("/demo/*/**", "/demo/a\nb/c")); // STAR matches "a\nb", '/' matches '/', DSTAR matches "c"
    assert!(!glob_matches("/demo/*/**", "/demo"));
    assert!(!glob_matches("/demo/*/**", "/demo/a/b\nc")); // DSTAR cannot cross LF
}

#[test]
fn d1_all_spec_table_examples_and_policy_lists() {
    // All 11 rows from deltas/D1.md Examples table via wire protocol (Opcode 0x01)
    let table: &[(
        &[&[u8]], // protected
        &[&[u8]], // safe
        &[&[u8]], // globalDeny
        &[&[u8]], // globalAllowOverride
        &[&[u8]], // allow
        &[&[u8]], // deny
        &[u8],    // path
        PathVerdict,
        &[u8], // canonical
    )] = &[
        // Row 1
        (&[b"/demo/**"], &[], &[], &[], &[], &[], b"/demo", PathVerdict::DenyProtected, b"/demo"),
        // Row 2
        (&[b"/demo/**"], &[], &[], &[], &[], &[], b"/demo/", PathVerdict::DenyProtected, b"/demo"),
        // Row 3
        (&[b"/D?mo/**"], &[], &[], &[], &[], &[], b"/demo\n", PathVerdict::DenyProtected, b"/demo\n"),
        // Row 4
        (&[b"/demo/**"], &[], &[], &[], &[], &[], b"/demo\n\n", PathVerdict::Allow, b"/demo\n\n"),
        // Row 5
        (&[b"/demo/**"], &[], &[], &[], &[], &[], b"/demo/a\nb", PathVerdict::Allow, b"/demo/a\nb"),
        // Row 6
        (&[b"/demo/**/**"], &[], &[], &[], &[], &[], b"/demo", PathVerdict::Allow, b"/demo"),
        // Row 7
        (&[b"/demo/***"], &[], &[], &[], &[], &[], b"/demo", PathVerdict::Allow, b"/demo"),
        // Row 8
        (&[b"/demo/**"], &[], &[], &[], &[], &[], b"/a/../demo", PathVerdict::DenyProtected, b"/demo"),
        // Row 9
        (&[b"/demo/**"], &[b"/demo"], &[], &[], &[], &[], b"/demo/", PathVerdict::DenyProtected, b"/demo"),
        // Row 10
        (&[], &[], &[], &[], &[b"/demo/**"], &[], b"/demo", PathVerdict::Allow, b"/demo"),
        // Row 11
        (&[], &[], &[b"/demo/**"], &[], &[], &[], b"/demo", PathVerdict::DenyDenylist, b"/demo"),
    ];

    for (idx, &(prot, safe, gdeny, gallow, allow, deny, path, exp_verdict, exp_canon)) in
        table.iter().enumerate()
    {
        let resp = process_frame(&req_path_policy(
            path, prot, safe, gdeny, gallow, allow, deny,
        ));
        assert_eq!(
            decode_path_resp(&resp),
            (exp_verdict as u8, exp_canon.to_vec()),
            "D1 table row {}",
            idx + 1
        );
    }

    // Additional Section 5 policy-list interactions under D1:
    // 1. Safe exact key exempts /demo and /DEMO and /a/../demo (raw does not match /demo/**),
    //    but NOT /demo/, /demo/x/.., or /demo\n.
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(decode_path_resp(&resp), (PathVerdict::Allow as u8, b"/demo".to_vec()));

    let resp = process_frame(&req_path_policy(
        b"/DEMO",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(decode_path_resp(&resp), (PathVerdict::Allow as u8, b"/DEMO".to_vec()));

    let resp = process_frame(&req_path_policy(
        b"/a/../demo",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(decode_path_resp(&resp), (PathVerdict::Allow as u8, b"/demo".to_vec()));

    let resp = process_frame(&req_path_policy(
        b"/demo/x/..",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyProtected as u8, b"/demo".to_vec())
    );

    let resp = process_frame(&req_path_policy(
        b"/demo\n",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyProtected as u8, b"/demo\n".to_vec())
    );

    // 2. globalAllowOverride uses D1 MATCH (subtree root exempted)
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[],
        &[],
    ));
    assert_eq!(decode_path_resp(&resp), (PathVerdict::Allow as u8, b"/demo".to_vec()));

    // 3. Per-server deny uses D1 MATCH in allowlist mode
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[],
        &[],
        &[],
        &[],
        &[b"/**"],
        &[b"/demo/**"],
    ));
    assert_eq!(decode_path_resp(&resp), (PathVerdict::DenyRule as u8, b"/demo".to_vec()));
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
        // D5: globalAllowOverride exempts ONLY globalDeny, NOT explicit `deny` in default mode.
        (
            b"/demo/private/app/x/y.conf",
            PathVerdict::DenyDenylist,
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

    // D2: Section 5.3's allowlisted `/demo/secrets/token.txt` now returns DENY_DENYLIST.
    assert_eq!(
        evaluate_path_policy(b"/demo/secrets/token.txt", &policy),
        (
            PathVerdict::DenyDenylist,
            b"/demo/secrets/token.txt".to_vec()
        )
    );
    // D2: globalAllowOverride exempts the globalDeny match when also allowlisted and not denied.
    assert_eq!(
        evaluate_path_policy(b"/demo/secrets/app/a/b.conf", &policy),
        (
            PathVerdict::Allow,
            b"/demo/secrets/app/a/b.conf".to_vec()
        )
    );
    // D2: non-exempt globalDeny wins over allow miss.
    assert_eq!(
        evaluate_path_policy(b"/other/secrets/token.txt", &policy),
        (
            PathVerdict::DenyDenylist,
            b"/other/secrets/token.txt".to_vec()
        )
    );
    // D2: globalAllowOverride does NOT grant membership when allow misses.
    assert_eq!(
        evaluate_path_policy(b"/other/secrets/app/a/b.conf", &policy),
        (
            PathVerdict::DenyNotAllowlisted,
            b"/other/secrets/app/a/b.conf".to_vec()
        )
    );
    // D5: server `deny` wins over non-exempt `globalDeny` in allowlist mode.
    assert_eq!(
        evaluate_path_policy(b"/demo/private/secrets/x", &policy),
        (
            PathVerdict::DenyRule,
            b"/demo/private/secrets/x".to_vec()
        )
    );
    // D2: globalAllowOverride exempts globalDeny, but does NOT waive server deny.
    assert_eq!(
        evaluate_path_policy(b"/demo/private/secrets/app/a/b.conf", &policy),
        (
            PathVerdict::DenyRule,
            b"/demo/private/secrets/app/a/b.conf".to_vec()
        )
    );
    assert_eq!(
        evaluate_path_policy(b"/demo/private/x", &policy),
        (PathVerdict::DenyRule, b"/demo/private/x".to_vec())
    );
    // In allowlist mode, globalAllowOverride does NOT override `deny`.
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
    // Protected still precedes globalDeny in allowlist mode.
    assert_eq!(
        evaluate_path_policy(b"/demo/dev/secrets/tty", &policy),
        (
            PathVerdict::DenyProtected,
            b"/demo/dev/secrets/tty".to_vec()
        )
    );
}

// ---------------------------------------------------------------------------
// D2: Enforce global exclusions in allowlist mode
// ---------------------------------------------------------------------------

#[test]
fn d2_all_spec_table_examples_and_precedence() {
    // All 7 rows from deltas/D2.md Examples table via wire protocol (Opcode 0x01).
    let table: &[(
        &[&[u8]], // globalDeny
        &[&[u8]], // globalAllowOverride
        &[&[u8]], // allow
        &[&[u8]], // deny
        PathVerdict,
    )] = &[
        // Row 1: globalDeny matches allowlisted path -> DENY_DENYLIST
        (&[b"/demo"], &[], &[b"/demo"], &[], PathVerdict::DenyDenylist),
        // Row 2: D1 subtree root globalDeny wins over allow miss -> DENY_DENYLIST
        (&[b"/demo/**"], &[], &[b"/x"], &[], PathVerdict::DenyDenylist),
        // Row 3 (superseded by D5): server deny wins over non-exempt globalDeny in allowlist mode -> DENY_RULE
        (&[b"/demo"], &[], &[b"/demo"], &[b"/demo"], PathVerdict::DenyRule),
        // Row 4: override exempts globalDeny, does NOT grant allow membership -> DENY_NOT_ALLOWLISTED
        (&[b"/demo/**"], &[b"/demo"], &[b"/x"], &[], PathVerdict::DenyNotAllowlisted),
        // Row 5: D1 subtree root globalDeny + override + allow -> ALLOW
        (&[b"/demo/**"], &[b"/demo/**"], &[b"/demo/**"], &[], PathVerdict::Allow),
        // Row 6: override exempts globalDeny, does NOT waive server deny -> DENY_RULE
        (&[b"/demo"], &[b"/demo"], &[b"/demo"], &[b"/demo"], PathVerdict::DenyRule),
        // Row 7 (superseded by D5): default mode override no longer waives server deny -> DENY_DENYLIST
        (&[], &[b"/demo"], &[], &[b"/demo"], PathVerdict::DenyDenylist),
    ];

    for (idx, &(gdeny, gallow, allow, deny, exp_verdict)) in table.iter().enumerate() {
        let resp = process_frame(&req_path_policy(
            b"/demo", &[], &[], gdeny, gallow, allow, deny,
        ));
        assert_eq!(
            decode_path_resp(&resp),
            (exp_verdict as u8, b"/demo".to_vec()),
            "D2 table row {}",
            idx + 1
        );
    }

    // D2 canonical-only matching (unlike PROT which checks both raw and canonical):
    // Raw spelling touches `/demo/secrets/`, canonical collapses to `/demo/ok`.
    let resp = process_frame(&req_path_policy(
        b"/demo/secrets/../ok",
        &[],
        &[],
        &[b"**/secrets/**"],
        &[],
        &[b"/demo/**"],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::Allow as u8, b"/demo/ok".to_vec())
    );

    // Canonicalization before D2 step 7 preserves canonical bytes on every allowlist verdict.
    let resp = process_frame(&req_path_policy(
        b"/a/../DEMO//./",
        &[],
        &[],
        &[b"/demo/**"],
        &[],
        &[b"/x"],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyDenylist as u8, b"/DEMO".to_vec())
    );

    let resp = process_frame(&req_path_policy(
        b"/a/../demo/",
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[b"/x"],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyNotAllowlisted as u8, b"/demo".to_vec())
    );

    let resp = process_frame(&req_path_policy(
        b"/a/../demo/",
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyRule as u8, b"/demo".to_vec())
    );

    // Protected wins over non-exempt globalDeny, and globalAllowOverride cannot waive protection.
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[b"/demo/**"],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyProtected as u8, b"/demo".to_vec())
    );

    // Protected raw spelling wins even when canonical is allowlisted and globalDeny matches canonical.
    let resp = process_frame(&req_path_policy(
        b"/demo/dev/../ok",
        &[b"/demo/dev/**"],
        &[],
        &[b"/demo/ok"],
        &[],
        &[b"/demo/**"],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyProtected as u8, b"/demo/ok".to_vec())
    );
}

// ---------------------------------------------------------------------------
// D5: Give explicit server denials priority
// ---------------------------------------------------------------------------

#[test]
fn d5_all_spec_table_examples_and_collisions() {
    // All 7 rows from deltas/D5.md Examples table via wire protocol (Opcode 0x01).
    let table: &[(
        &[&[u8]], // protected
        &[&[u8]], // deny
        &[&[u8]], // globalDeny
        &[&[u8]], // globalAllowOverride
        &[&[u8]], // allow
        PathVerdict,
    )] = &[
        // Row 1: default mode deny beats globalAllowOverride -> DENY_DENYLIST
        (&[], &[b"/demo"], &[], &[b"/demo"], &[], PathVerdict::DenyDenylist),
        // Row 2: default mode D1 subtree deny beats globalDeny + globalAllowOverride -> DENY_DENYLIST
        (&[], &[b"/demo/**"], &[b"/demo/**"], &[b"/demo/**"], &[], PathVerdict::DenyDenylist),
        // Row 3: allowlist mode deny beats allow miss & globalAllowOverride -> DENY_RULE
        (&[], &[b"/demo/**"], &[], &[b"/demo/**"], &[b"/x"], PathVerdict::DenyRule),
        // Row 4: allowlist mode deny beats non-exempt globalDeny -> DENY_RULE
        (&[], &[b"/demo/**"], &[b"/demo/**"], &[], &[b"/demo/**"], PathVerdict::DenyRule),
        // Row 5: no deny, exempt globalDeny, allow miss -> DENY_NOT_ALLOWLISTED
        (&[], &[], &[b"/demo/**"], &[b"/demo"], &[b"/x"], PathVerdict::DenyNotAllowlisted),
        // Row 6: no deny, exempt globalDeny, allow hit -> ALLOW
        (&[], &[], &[b"/demo/**"], &[b"/demo"], &[b"/demo/**"], PathVerdict::Allow),
        // Row 7: protected beats deny, allow, and override -> DENY_PROTECTED
        (&[b"/demo/**"], &[b"/demo/**"], &[], &[b"/demo/**"], &[b"/demo/**"], PathVerdict::DenyProtected),
    ];

    for (idx, &(prot, deny, gdeny, gallow, allow, exp_verdict)) in table.iter().enumerate() {
        let resp = process_frame(&req_path_policy(
            b"/demo", prot, &[], gdeny, gallow, allow, deny,
        ));
        assert_eq!(
            decode_path_resp(&resp),
            (exp_verdict as u8, b"/demo".to_vec()),
            "D5 table row {}",
            idx + 1
        );
    }

    // Additional collision checks in both modes:
    // 1. Allowlist mode: deny + non-exempt globalDeny + allow miss -> DENY_RULE
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[],
        &[],
        &[b"/demo/**"],
        &[],
        &[b"/x"],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyRule as u8, b"/demo".to_vec())
    );

    // 2. Default mode: deny + non-exempt globalDeny -> DENY_DENYLIST
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[],
        &[],
        &[b"/demo/**"],
        &[],
        &[],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyDenylist as u8, b"/demo".to_vec())
    );

    // 3. Default mode: no deny, exempt globalDeny -> ALLOW
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::Allow as u8, b"/demo".to_vec())
    );

    // 4. Protected + exact safe key exempts /demo from protected, then server deny applies:
    //    allowlist mode -> DENY_RULE; default mode -> DENY_DENYLIST.
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyRule as u8, b"/demo".to_vec())
    );
    let resp = process_frame(&req_path_policy(
        b"/demo",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[b"/demo/**"],
        &[],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyDenylist as u8, b"/demo".to_vec())
    );

    // 5. Raw spelling `/demo/` fails safe exemption -> DENY_PROTECTED still beats server deny.
    let resp = process_frame(&req_path_policy(
        b"/demo/",
        &[b"/demo/**"],
        &[b"/demo"],
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyProtected as u8, b"/demo".to_vec())
    );

    // 6. Server deny uses canonical spelling only (raw `/demo/private/../ok` -> canonical `/demo/ok`).
    let resp = process_frame(&req_path_policy(
        b"/demo/private/../ok",
        &[],
        &[],
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/private/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::Allow as u8, b"/demo/ok".to_vec())
    );
    let resp = process_frame(&req_path_policy(
        b"/demo/private/../ok",
        &[],
        &[],
        &[],
        &[],
        &[],
        &[b"/demo/private/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::Allow as u8, b"/demo/ok".to_vec())
    );

    // 7. Canonical bytes and case folding preserved on D5 deny collisions.
    let resp = process_frame(&req_path_policy(
        b"/a/../DEMO//./",
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[b"/other"],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyRule as u8, b"/DEMO".to_vec())
    );
    let resp = process_frame(&req_path_policy(
        b"/a/../DEMO//./",
        &[],
        &[],
        &[b"/demo/**"],
        &[b"/demo/**"],
        &[],
        &[b"/demo/**"],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::DenyDenylist as u8, b"/DEMO".to_vec())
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
        // D3 supersedes the D0 `a\x00b` success example (now LEX_CONTROL_CHAR 0x0C 0x00).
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
    // D3 supersedes D0 acceptance of 0x0B (now LEX_CONTROL_CHAR 0x0C 0x0B).
    assert_eq!(
        lex_command(b"a\x0Bb"),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x0B
        })
    );
}

// ---------------------------------------------------------------------------
// D3: Reject embedded control bytes
// ---------------------------------------------------------------------------

#[test]
fn d3_all_spec_table_examples_opcode_02_and_03() {
    // All 13 rows from deltas/D3.md Opcode 0x02 Examples table via wire protocol.
    let op02_table: &[(&[u8], u8, u8, Option<Vec<Vec<&[u8]>>>)] = &[
        (b"a\x00b", 0x0C, 0x00, None),
        (b"'a\x1Fb'", 0x0C, 0x1F, None),
        (b"\"a\x7F\"", 0x0C, 0x7F, None),
        (b"*\"\x01", 0x0C, 0x01, None),
        (b"\"\x5C\x7F\"", 0x0C, 0x7F, None),
        (b"\"\x5C\"\x00", 0x01, 0x00, None),
        (b"\x5C\x00", 0x08, 0x5C, None),
        (b";/\x00", 0x04, 0x00, None),
        (b">/dev/null\x00", 0x06, 0x00, None),
        (b"&", 0x03, 0x00, None),
        (b"a\tb", 0x00, 0x00, Some(vec![vec![b"a", b"b"]])),
        (b"'a\nb'", 0x00, 0x00, Some(vec![vec![b"a\nb"]])),
        (b"a\rb", 0x08, 0x0D, None),
    ];

    for (idx, (cmd, exp_code, exp_detail, exp_segs)) in op02_table.iter().enumerate() {
        let resp = process_frame(&req_lex(cmd));
        let (code, detail, segs) = decode_lex_resp(&resp);
        let expected_owned: Option<Vec<Vec<Vec<u8>>>> = exp_segs
            .as_ref()
            .map(|ss| ss.iter().map(|s| s.iter().map(|t| t.to_vec()).collect()).collect());
        assert_eq!(
            (code, detail, segs),
            (*exp_code, *exp_detail, expected_owned),
            "D3 opcode 0x02 table row {}",
            idx + 1
        );
    }

    // All 4 rows from deltas/D3.md Opcode 0x03 Examples table via wire protocol.
    let op03_table: &[(&[u8], u8, DenyKind, Cause, u8)] = &[
        (b"'\x00'", 0, DenyKind::Classification, Cause::LexError, 0x0C),
        (b"'\x00'", 1, DenyKind::SecretPath, Cause::LexError, 0x0C),
        (b"\x0B", 0, DenyKind::Classification, Cause::Blank, 0x00),
        (b"\xFF\x01", 0, DenyKind::Classification, Cause::InvalidUtf8, 0x00),
    ];

    for (idx, &(cmd, raw_secret, exp_deny_kind, exp_cause, exp_lex_code)) in
        op03_table.iter().enumerate()
    {
        let resp = process_frame(&req_verdict(cmd, raw_secret, &[]));
        assert_eq!(
            decode_verdict_resp(&resp),
            (
                Decision::Deny as u8,
                Tier::Unknown as u8,
                exp_deny_kind as u8,
                exp_cause as u8,
                exp_lex_code,
                DECISIVE_NONE
            ),
            "D3 opcode 0x03 table row {}",
            idx + 1
        );
    }
}

#[test]
fn d3_exhaustive_all_256_bytes_all_quote_modes() {
    let mut forbidden_count = 0usize;
    for b in 0u8..=0xFF {
        let forbidden = matches!(b, 0x00..=0x08 | 0x0B..=0x0C | 0x0E..=0x1F | 0x7F);
        assert_eq!(is_forbidden_control_byte(b), forbidden);
        if forbidden {
            forbidden_count += 1;
        }

        // 1. Single-quoted mode: 'a<b>b' (skip literal single quote)
        if b != b'\'' {
            let cmd = [b'\'', b'a', b, b'b', b'\''];
            let res = lex_command(&cmd);
            if forbidden {
                assert_eq!(
                    res,
                    Err(LexError {
                        code: LexCode::LexControlChar,
                        detail: b
                    }),
                    "single-quoted byte 0x{b:02X}"
                );
            } else {
                assert_eq!(res, Ok(vec![vec![vec![b'a', b, b'b']]]), "single-quoted byte 0x{b:02X}");
            }
        }

        // 2. Double-quoted mode: "a<b>b" (skip ", \, $, `)
        if !matches!(b, b'"' | b'\\' | b'$' | b'`') {
            let cmd = [b'"', b'a', b, b'b', b'"'];
            let res = lex_command(&cmd);
            if forbidden {
                assert_eq!(
                    res,
                    Err(LexError {
                        code: LexCode::LexControlChar,
                        detail: b
                    }),
                    "double-quoted byte 0x{b:02X}"
                );
            } else {
                assert_eq!(res, Ok(vec![vec![vec![b'a', b, b'b']]]), "double-quoted byte 0x{b:02X}");
            }
        }

        // 3. Unquoted mode: a<b>b for control range 0x00..=0x1F, 0x7F, and high bytes 0x80..=0xFF
        if b <= 0x1F || b >= 0x7F {
            let cmd = [b'a', b, b'b'];
            let res = lex_command(&cmd);
            if forbidden {
                assert_eq!(
                    res,
                    Err(LexError {
                        code: LexCode::LexControlChar,
                        detail: b
                    }),
                    "unquoted byte 0x{b:02X}"
                );
            } else if b == b'\t' {
                assert_eq!(res, Ok(vec![vec![b"a".to_vec(), b"b".to_vec()]]));
            } else if b == b'\n' || b == b'\r' {
                assert_eq!(
                    res,
                    Err(LexError {
                        code: LexCode::Control,
                        detail: b
                    })
                );
            } else {
                assert_eq!(res, Ok(vec![vec![vec![b'a', b, b'b']]]), "high byte 0x{b:02X}");
            }
        }
    }
    assert_eq!(forbidden_count, 30);
}

#[test]
fn d3_precedence_no_prescan_caps_and_path_unchanged() {
    // Earlier immediate errors beat a later forbidden control byte (no pre-scan).
    let earlier_wins: &[(&[u8], LexCode, u8)] = &[
        (b"\"\\\"\x00", LexCode::EscapedDquote, 0x00),
        (b"\"$\x00\"", LexCode::DquoteExpansion, b'$'),
        (b"\"`\x7F\"", LexCode::DquoteExpansion, b'`'),
        (b"&\x00", LexCode::Ampersand, 0x00),
        (b"&>\x00/dev/null", LexCode::Ampersand, 0x00),
        (b"&>/dev/null\x00", LexCode::Ampersand, 0x00),
        (b";\x01", LexCode::Semicolon, 0x00),
        (b"|\x00", LexCode::EmptyStage, 0x00),
        (b"a||\x00", LexCode::EmptyStage, 0x00),
        (b"2>/dev/null|\x00", LexCode::EmptyStage, 0x00),
        (b">\x00/dev/null", LexCode::Redirect, 0x00),
        (b">/dev/null\x00", LexCode::Redirect, 0x00),
        (b"2>&1\x00", LexCode::Redirect, 0x00),
        (b"x>/dev/null\x00", LexCode::Redirect, 0x00),
        (b"#\x00", LexCode::Comment, 0x00),
        (b"\\\x00", LexCode::Control, b'\\'),
        (b"a\n\x00", LexCode::Control, b'\n'),
        (b"a\r\x00", LexCode::Control, b'\r'),
        (b"<\x00", LexCode::Control, b'<'),
    ];
    for &(cmd, code, detail) in earlier_wins {
        assert_eq!(lex_command(cmd), Err(LexError { code, detail }), "cmd={cmd:?}");
    }

    // Backslash inside double quotes before a forbidden byte is data; next byte fails with 0x0C.
    assert_eq!(
        lex_command(b"\"\\\x00\""),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x00
        })
    );
    assert_eq!(
        lex_command(b"\"\\\\\x01\""),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x01
        })
    );

    // After a valid redirection, a subsequent forbidden byte is visited and rejected.
    assert_eq!(
        lex_command(b"a 2>/dev/null \x00"),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x00
        })
    );
    assert_eq!(
        lex_command(b"a 2>/dev/null|\x0E"),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x0E
        })
    );

    // Visited forbidden byte wins over UNTERMINATED_QUOTE, EMPTY_FINAL_STAGE, and PATH_EXPANSION.
    assert_eq!(
        lex_command(b"'abc\x08"),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x08
        })
    );
    assert_eq!(
        lex_command(b"ls * | a\x0C |"),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x0C
        })
    );
    assert_eq!(
        lex_command(b"~ \x1E"),
        Err(LexError {
            code: LexCode::LexControlChar,
            detail: 0x1E
        })
    );

    // D3 error outranks output segment/token caps in 0x02 and 0x03, and CLASS_COUNT_MISMATCH in 0x03.
    let mut segs_65_ctrl: Vec<u8> = (0..65).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    segs_65_ctrl.push(0x00);
    assert_eq!(
        decode_lex_resp(&process_frame(&req_lex(&segs_65_ctrl))),
        (0x0C, 0x00, None)
    );
    assert_eq!(
        decode_verdict_resp(&process_frame(&req_verdict(&segs_65_ctrl, 0, &[]))),
        (
            Decision::Deny as u8,
            Tier::Unknown as u8,
            DenyKind::Classification as u8,
            Cause::LexError as u8,
            0x0C,
            DECISIVE_NONE
        )
    );

    let mut toks_513_ctrl: Vec<u8> = (0..513).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    toks_513_ctrl.push(0x7F);
    assert_eq!(
        decode_lex_resp(&process_frame(&req_lex(&toks_513_ctrl))),
        (0x0C, 0x7F, None)
    );
    assert_eq!(
        decode_verdict_resp(&process_frame(&req_verdict(&toks_513_ctrl, 1, &[0, 0]))),
        (
            Decision::Deny as u8,
            Tier::Unknown as u8,
            DenyKind::SecretPath as u8,
            Cause::LexError as u8,
            0x0C,
            DECISIVE_NONE
        )
    );

    // Input caps and MALFORMED still precede LEX_CONTROL_CHAR.
    let mut over_cmd = vec![b'a'; MAX_COMMAND_BYTES];
    over_cmd.push(0x00);
    assert_eq!(process_frame(&req_lex(&over_cmd)), vec![STATUS_LIMIT_EXCEEDED]);
    assert_eq!(process_frame(&req_verdict(&over_cmd, 0, &[])), vec![STATUS_LIMIT_EXCEEDED]);
    assert_eq!(process_frame(&req_verdict(b"\x00", 2, &[])), vec![STATUS_MALFORMED]);
    assert_eq!(process_frame(&req_verdict(b"\x00", 0, &[0x06])), vec![STATUS_MALFORMED]);
    assert_eq!(
        process_frame(&req_verdict(b"\x00", 0, &vec![0u8; MAX_CLASSES + 1])),
        vec![STATUS_LIMIT_EXCEEDED]
    );

    // Opcode 0x03: BLANK (\x0B, \x0C, mixed whitespace) precedes lexing.
    // Under D4, rawSecretHit=0 yields CLASSIFICATION while rawSecretHit=1 yields SECRET_PATH,
    // both preserving Cause::Blank, lexCode=0x00, and decisive=0xFFFF.
    for blank_cmd in [&b"\x0B"[..], &b"\x0C"[..], &b" \t\x0B\x0C\n\r "[..]] {
        assert_eq!(
            decode_verdict_resp(&process_frame(&req_verdict(blank_cmd, 0, &[0]))),
            (
                Decision::Deny as u8,
                Tier::Unknown as u8,
                DenyKind::Classification as u8,
                Cause::Blank as u8,
                0x00,
                DECISIVE_NONE
            )
        );
        assert_eq!(
            decode_verdict_resp(&process_frame(&req_verdict(blank_cmd, 1, &[5]))),
            (
                Decision::Deny as u8,
                Tier::Unknown as u8,
                DenyKind::SecretPath as u8,
                Cause::Blank as u8,
                0x00,
                DECISIVE_NONE
            )
        );
    }
    // Non-blank with \x0B or \x0C reaches lexer and reports LEX_CONTROL_CHAR (0x0C).
    for cmd in [&b"a\x0B"[..], &b"a\x0C"[..]] {
        assert_eq!(
            decode_verdict_resp(&process_frame(&req_verdict(cmd, 0, &[0]))),
            (
                Decision::Deny as u8,
                Tier::Unknown as u8,
                DenyKind::Classification as u8,
                Cause::LexError as u8,
                0x0C,
                DECISIVE_NONE
            )
        );
    }

    // Opcode 0x01 path/policy byte rules are unchanged by D3.
    let resp = process_frame(&req_path_policy(
        b"/demo/\x00\x0B\x1F\x7F",
        &[],
        &[],
        &[],
        &[],
        &[],
        &[],
    ));
    assert_eq!(
        decode_path_resp(&resp),
        (PathVerdict::Allow as u8, b"/demo/\x00\x0B\x1F\x7F".to_vec())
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

    // Invalid UTF-8: rawSecretHit=false -> CLASSIFICATION; rawSecretHit=true -> SECRET_PATH (D4), never borrows class index
    assert_eq!(
        aggregate_pipeline_verdict(b"\xFF", false, &[SegmentClass::Read, SegmentClass::Secret]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::InvalidUtf8,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );
    assert_eq!(
        aggregate_pipeline_verdict(b"\xFF", true, &[SegmentClass::Read, SegmentClass::Secret]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
            cause: Cause::InvalidUtf8,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );

    // Blank (Unicode whitespace): rawSecretHit=false -> CLASSIFICATION; rawSecretHit=true -> SECRET_PATH (D4)
    assert_eq!(
        aggregate_pipeline_verdict("\u{3000}\u{00A0}\t".as_bytes(), false, &[SegmentClass::Read]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::Blank,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );
    assert_eq!(
        aggregate_pipeline_verdict("\u{3000}\u{00A0}\t".as_bytes(), true, &[SegmentClass::Secret]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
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

    // NO_SEGMENTS beats CLASS_COUNT_MISMATCH; D4 applies rawSecretHit to NO_SEGMENTS too
    assert_eq!(
        aggregate_pipeline_verdict(b"2>/dev/null", false, &[SegmentClass::Secret]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::NoSegments,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        })
    );
    assert_eq!(
        aggregate_pipeline_verdict(b"2>/dev/null", true, &[SegmentClass::Secret]),
        AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::SecretPath,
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
// D4: Make raw secret hits decisive
// ---------------------------------------------------------------------------

#[test]
fn d4_all_spec_table_examples() {
    const R: u8 = SegmentClass::Read as u8;
    const W: u8 = SegmentClass::WriteReversible as u8;
    const F: u8 = SegmentClass::Forbidden as u8;
    const S: u8 = SegmentClass::Secret as u8;

    // Rows 1-8 (status OK) from deltas/D4.md Examples table via wire protocol.
    let ok_rows: &[(&[u8], u8, &[u8], Decision, Tier, DenyKind, Cause, u8, u16)] = &[
        (
            b"a",
            0,
            &[R],
            Decision::Allow,
            Tier::Read,
            DenyKind::None,
            Cause::Aggregated,
            0x00,
            0xFFFF,
        ),
        (
            b"a",
            1,
            &[R],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::Aggregated,
            0x00,
            0xFFFF,
        ),
        (
            b"a|b",
            1,
            &[F, W],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::Aggregated,
            0x00,
            0xFFFF,
        ),
        (
            b"a|b|c",
            1,
            &[F, S, S],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::Aggregated,
            0x00,
            0x0001,
        ),
        (
            b"a\x00",
            1,
            &[S],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::LexError,
            0x0C,
            0xFFFF,
        ),
        (
            b"\xFF",
            1,
            &[],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::InvalidUtf8,
            0x00,
            0xFFFF,
        ),
        (
            b"\x0B",
            1,
            &[S],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::Blank,
            0x00,
            0xFFFF,
        ),
        (
            b"2>/dev/null",
            1,
            &[],
            Decision::Deny,
            Tier::Unknown,
            DenyKind::SecretPath,
            Cause::NoSegments,
            0x00,
            0xFFFF,
        ),
    ];

    for (idx, &(cmd, raw, classes, dec, tier, kind, cause, lex_code, decisive)) in
        ok_rows.iter().enumerate()
    {
        let resp = process_frame(&req_verdict(cmd, raw, classes));
        assert_eq!(
            decode_verdict_resp(&resp),
            (
                dec as u8,
                tier as u8,
                kind as u8,
                cause as u8,
                lex_code,
                decisive
            ),
            "D4 table row {}",
            idx + 1
        );
    }

    // Row 9: CLASS_COUNT_MISMATCH (status 0x05, empty payload) even with raw=1.
    assert_eq!(
        process_frame(&req_verdict(b"a", 1, &[])),
        vec![STATUS_CLASS_COUNT_MISMATCH]
    );
}

#[test]
fn d4_every_exit_path_and_non_ok_status_precedence() {
    const R: u8 = SegmentClass::Read as u8;
    const WR: u8 = SegmentClass::WriteReversible as u8;
    const WI: u8 = SegmentClass::WriteIrreversible as u8;
    const F: u8 = SegmentClass::Forbidden as u8;
    const U: u8 = SegmentClass::Unknown as u8;
    const S: u8 = SegmentClass::Secret as u8;

    // 1. AGGREGATED with no SECRET class: raw=1 overrides ALLOW, REQUIRES_APPROVAL, and CLASSIFICATION DENY
    //    and resets decisive to 0xFFFF (never keeps a FORBIDDEN/UNKNOWN/WRITE index).
    let no_secret_cases: &[(&[u8], &[u8], Decision, Tier, DenyKind, u16)] = &[
        (b"a|b", &[R, R], Decision::Allow, Tier::Read, DenyKind::None, DECISIVE_NONE),
        (b"a|b", &[R, WR], Decision::RequiresApproval, Tier::WriteReversible, DenyKind::None, 1),
        (b"a|b", &[WI, WR], Decision::RequiresApproval, Tier::WriteIrreversible, DenyKind::None, 1),
        (b"a|b", &[F, R], Decision::Deny, Tier::Unknown, DenyKind::Classification, 0),
        (b"a|b", &[R, U], Decision::Deny, Tier::Unknown, DenyKind::Classification, 1),
    ];
    for &(cmd, classes, dec0, tier0, kind0, idx0) in no_secret_cases {
        assert_eq!(
            decode_verdict_resp(&process_frame(&req_verdict(cmd, 0, classes))),
            (dec0 as u8, tier0 as u8, kind0 as u8, Cause::Aggregated as u8, 0, idx0)
        );
        assert_eq!(
            decode_verdict_resp(&process_frame(&req_verdict(cmd, 1, classes))),
            (
                Decision::Deny as u8,
                Tier::Unknown as u8,
                DenyKind::SecretPath as u8,
                Cause::Aggregated as u8,
                0,
                DECISIVE_NONE
            )
        );
    }

    // 2. AGGREGATED with SECRET class: least SECRET index preserved for both raw=0 and raw=1,
    //    even after earlier FORBIDDEN, UNKNOWN, WRITE_REVERSIBLE, or WRITE_IRREVERSIBLE.
    let secret_cases: &[(&[u8], &[u8], u16)] = &[
        (b"a", &[S], 0),
        (b"a|b|c", &[U, WI, S], 2),
        (b"a|b|c|d", &[F, S, F, S], 1),
        (b"a|b|c", &[S, S, S], 0),
    ];
    for &(cmd, classes, exp_idx) in secret_cases {
        for raw in [0u8, 1u8] {
            assert_eq!(
                decode_verdict_resp(&process_frame(&req_verdict(cmd, raw, classes))),
                (
                    Decision::Deny as u8,
                    Tier::Unknown as u8,
                    DenyKind::SecretPath as u8,
                    Cause::Aggregated as u8,
                    0,
                    exp_idx
                ),
                "secret case cmd={cmd:?} raw={raw}"
            );
        }
    }

    // 3. Every lexer error code (0x01..=0x0C) keeps its lexCode and decisive=0xFFFF with raw=1,
    //    even when classes contains SECRET.
    let lex_err_cmds: &[(&[u8], u8)] = &[
        (b"\"\\\"\"", 0x01),
        (b"\"$x\"", 0x02),
        (b"a & b", 0x03),
        (b"a ; b", 0x04),
        (b"| a", 0x05),
        (b"a > b", 0x06),
        (b"# c", 0x07),
        (b"a < b", 0x08),
        (b"'abc", 0x09),
        (b"a |", 0x0A),
        (b"ls *", 0x0B),
        (b"a\x00b", 0x0C),
    ];
    for &(cmd, exp_lex_code) in lex_err_cmds {
        assert_eq!(
            decode_verdict_resp(&process_frame(&req_verdict(cmd, 1, &[S, S]))),
            (
                Decision::Deny as u8,
                Tier::Unknown as u8,
                DenyKind::SecretPath as u8,
                Cause::LexError as u8,
                exp_lex_code,
                DECISIVE_NONE
            ),
            "lex error cmd={cmd:?}"
        );
    }

    // 4. Non-OK statuses remain non-OK with empty payload even when rawSecretHit=1 and SECRET classes exist.
    // MALFORMED: invalid class byte
    assert_eq!(
        process_frame(&req_verdict(b"a", 1, &[S, 0x06])),
        vec![STATUS_MALFORMED]
    );
    // MALFORMED: rawSecretHit > 1
    assert_eq!(
        process_frame(&req_verdict(b"a", 2, &[S])),
        vec![STATUS_MALFORMED]
    );
    // MALFORMED: trailing byte
    let mut trailing = req_verdict(b"a", 1, &[S]);
    trailing.push(0x00);
    assert_eq!(process_frame(&trailing), vec![STATUS_MALFORMED]);
    // LIMIT_EXCEEDED: command > 24576
    assert_eq!(
        process_frame(&req_verdict(&vec![b'a'; MAX_COMMAND_BYTES + 1], 1, &[S])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
    // LIMIT_EXCEEDED: classes > 64
    assert_eq!(
        process_frame(&req_verdict(b"a", 1, &vec![S; MAX_CLASSES + 1])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
    // LIMIT_EXCEEDED: output segments > 64
    let seg65: Vec<u8> = (0..=MAX_SEGMENTS).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    assert_eq!(
        process_frame(&req_verdict(&seg65, 1, &[S])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
    // LIMIT_EXCEEDED: output tokens > 512
    let tok513: Vec<u8> = (0..=MAX_TOKENS).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    assert_eq!(
        process_frame(&req_verdict(&tok513, 1, &[S])),
        vec![STATUS_LIMIT_EXCEEDED]
    );
    // CLASS_COUNT_MISMATCH: too few and too many classes
    assert_eq!(
        process_frame(&req_verdict(b"a | b", 1, &[S])),
        vec![STATUS_CLASS_COUNT_MISMATCH]
    );
    assert_eq!(
        process_frame(&req_verdict(b"a", 1, &[S, S])),
        vec![STATUS_CLASS_COUNT_MISMATCH]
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
