use std::io::Write;
use std::process::{Command, Stdio};
use std::thread;
use std::time::Instant;

fn push_u16(buf: &mut Vec<u8>, v: u16) {
    buf.extend_from_slice(&v.to_be_bytes());
}

fn push_bytes(buf: &mut Vec<u8>, b: &[u8]) {
    push_u16(buf, b.len() as u16);
    buf.extend_from_slice(b);
}

fn push_list_bytes(buf: &mut Vec<u8>, items: &[&[u8]]) {
    push_u16(buf, items.len() as u16);
    for it in items {
        push_bytes(buf, it);
    }
}

fn frame_wrap(body: &[u8]) -> Vec<u8> {
    let mut out = Vec::with_capacity(4 + body.len());
    out.extend_from_slice(&(body.len() as u32).to_be_bytes());
    out.extend_from_slice(body);
    out
}

fn build_op01(
    path: &[u8],
    protected: &[&[u8]],
    safe: &[&[u8]],
    global_deny: &[&[u8]],
    global_allow_override: &[&[u8]],
    allow: &[&[u8]],
    deny: &[&[u8]],
) -> Vec<u8> {
    let mut f = vec![0x01];
    push_bytes(&mut f, path);
    push_list_bytes(&mut f, protected);
    push_list_bytes(&mut f, safe);
    push_list_bytes(&mut f, global_deny);
    push_list_bytes(&mut f, global_allow_override);
    push_list_bytes(&mut f, allow);
    push_list_bytes(&mut f, deny);
    f
}

fn build_op02(cmd: &[u8]) -> Vec<u8> {
    let mut f = vec![0x02];
    push_bytes(&mut f, cmd);
    f
}

fn build_op03(cmd: &[u8], raw_secret_hit: u8, classes: &[u8]) -> Vec<u8> {
    let mut f = vec![0x03];
    push_bytes(&mut f, cmd);
    f.push(raw_secret_hit);
    push_u16(&mut f, classes.len() as u16);
    f.extend_from_slice(classes);
    f
}

fn run_raw(input: &[u8]) -> (i32, Vec<u8>, Vec<u8>) {
    let mut child = Command::new("./out/gate")
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("spawn ./out/gate");
    let mut stdin = child.stdin.take().unwrap();
    let data = input.to_vec();
    let writer = thread::spawn(move || {
        let _ = stdin.write_all(&data);
    });
    let output = child.wait_with_output().unwrap();
    let _ = writer.join();
    (output.status.code().unwrap_or(-1), output.stdout, output.stderr)
}

fn run_frames(frames: &[Vec<u8>]) -> Vec<Vec<u8>> {
    let mut wire = Vec::new();
    for f in frames {
        wire.extend_from_slice(&frame_wrap(f));
    }
    let (code, stdout, stderr) = run_raw(&wire);
    assert_eq!(code, 0, "expected exit 0, got {}", code);
    assert!(stderr.is_empty(), "non-empty stderr: {:?}", stderr);

    let mut pos = 0;
    let mut resps = Vec::new();
    while pos < stdout.len() {
        assert!(pos + 4 <= stdout.len(), "truncated response header");
        let len = u32::from_be_bytes([stdout[pos], stdout[pos+1], stdout[pos+2], stdout[pos+3]]) as usize;
        pos += 4;
        assert!(len >= 1 && len <= 65536, "bad response length {}", len);
        assert!(pos + len <= stdout.len(), "truncated response body");
        resps.push(stdout[pos..pos+len].to_vec());
        pos += len;
    }
    assert_eq!(resps.len(), frames.len(), "response count mismatch");
    resps
}

fn parse_op01_ok(resp: &[u8]) -> (u8, Vec<u8>) {
    assert!(resp.len() >= 4 && resp[0] == 0x00, "not OK op01: {:?}", resp);
    let verdict = resp[1];
    let clen = u16::from_be_bytes([resp[2], resp[3]]) as usize;
    assert_eq!(resp.len(), 4 + clen, "bad op01 len: {:?}", resp);
    (verdict, resp[4..].to_vec())
}

fn parse_op02_ok(resp: &[u8]) -> (u8, u8, Option<Vec<Vec<Vec<u8>>>>) {
    assert!(resp.len() >= 3 && resp[0] == 0x00, "not OK op02: {:?}", resp);
    let code = resp[1];
    let detail = resp[2];
    if code != 0x00 {
        assert_eq!(resp.len(), 3, "err op02 should have no segments: {:?}", resp);
        return (code, detail, None);
    }
    assert_eq!(detail, 0x00);
    let mut pos = 3;
    let scount = u16::from_be_bytes([resp[pos], resp[pos+1]]) as usize;
    pos += 2;
    let mut segs = Vec::with_capacity(scount);
    for _ in 0..scount {
        let tcount = u16::from_be_bytes([resp[pos], resp[pos+1]]) as usize;
        pos += 2;
        let mut seg = Vec::with_capacity(tcount);
        for _ in 0..tcount {
            let tlen = u16::from_be_bytes([resp[pos], resp[pos+1]]) as usize;
            pos += 2;
            seg.push(resp[pos..pos+tlen].to_vec());
            pos += tlen;
        }
        segs.push(seg);
    }
    assert_eq!(pos, resp.len(), "trailing bytes in op02 resp");
    (code, detail, Some(segs))
}

fn parse_op03_ok(resp: &[u8]) -> (u8, u8, u8, u8, u8, u16) {
    assert_eq!(resp.len(), 8, "bad op03 resp len: {:?}", resp);
    assert_eq!(resp[0], 0x00, "not OK op03: {:?}", resp);
    (resp[1], resp[2], resp[3], resp[4], resp[5], u16::from_be_bytes([resp[6], resp[7]]))
}

fn main() {
    // ---- 1. Section 5.3 examples (default mode: 15 cases + allowlist mode: 4 cases) ----
    let prot: &[&[u8]] = &[b"/demo/dev/**", b"**/.demo-keys/**"];
    let safe: &[&[u8]] = &[b"/demo/dev/null"];
    let gdeny: &[&[u8]] = &[b"**/secrets/**"];
    let gover: &[&[u8]] = &[b"**/app/**/*.conf"];
    let deny: &[&[u8]] = &[b"/demo/private/**"];

    let cases_53: &[(&[u8], u8, &[u8])] = &[
        (b"/demo/dev/null",               0x00, b"/demo/dev/null"),
        (b"/DEMO/DEV/NULL",               0x00, b"/DEMO/DEV/NULL"),
        (b"/demo/dev/null/",              0x05, b"/demo/dev/null"),
        (b"/demo/dev/./null",             0x05, b"/demo/dev/null"),
        (b"/demo/dev/null\n",             0x05, b"/demo/dev/null\n"),
        (b"/demo/x/../.demo-keys/../ok",  0x05, b"/demo/ok"),
        (b"/demo/secrets/token.txt",      0x08, b"/demo/secrets/token.txt"),
        (b"/demo/secrets/app/a/b.conf",   0x00, b"/demo/secrets/app/a/b.conf"),
        (b"/a//b/./c/",                   0x00, b"/a/b/c"),
        (b"/a/..",                        0x00, b"/"),
        (b"/..",                          0x04, b""),
        (b"demo",                         0x01, b""),
        (b"\xFF",                         0x01, b""),
        (b"/x\xFF",                       0x02, b""),
        (b"/a]",                          0x03, b""),
    ];

    let frames: Vec<Vec<u8>> = cases_53.iter()
        .map(|(p, _, _)| build_op01(p, prot, safe, gdeny, gover, &[], deny))
        .collect();
    let resps = run_frames(&frames);
    for (i, ((p, exp_v, exp_c), resp)) in cases_53.iter().zip(resps.iter()).enumerate() {
        let (v, c) = parse_op01_ok(resp);
        assert_eq!((v, c.as_slice()), (*exp_v, *exp_c), "5.3 default case {} ({:?})", i, p);
    }

    // Allowlist mode (4 cases; /demo/secrets/token.txt superseded by D2 -> DENY_DENYLIST)
    let allow: &[&[u8]] = &[b"/demo/**"];
    let cases_53_allow: &[(&[u8], u8, &[u8])] = &[
        (b"/demo/secrets/token.txt", 0x08, b"/demo/secrets/token.txt"),
        (b"/demo/private/x",         0x07, b"/demo/private/x"),
        (b"/other",                  0x06, b"/other"),
        (b"/demo/dev/tty",           0x05, b"/demo/dev/tty"),
    ];
    let frames_a: Vec<Vec<u8>> = cases_53_allow.iter()
        .map(|(p, _, _)| build_op01(p, prot, safe, gdeny, gover, allow, deny))
        .collect();
    let resps_a = run_frames(&frames_a);
    for (i, ((p, exp_v, exp_c), resp)) in cases_53_allow.iter().zip(resps_a.iter()).enumerate() {
        let (v, c) = parse_op01_ok(resp);
        assert_eq!((v, c.as_slice()), (*exp_v, *exp_c), "5.3 allow case {} ({:?})", i, p);
    }
    // Check default mode: under D5, Section 10 #2 is superseded — explicit deny is NOT exempted by globalAllowOverride
    let r_over = run_frames(&[build_op01(b"/demo/private/app/a/b.conf", prot, safe, gdeny, gover, &[], deny)]);
    assert_eq!(parse_op01_ok(&r_over[0]), (0x08, b"/demo/private/app/a/b.conf".to_vec()));
    println!("[PASS] Section 5.3 path policy: all 19 printed examples + D5 deny-override verified");

    // ---- 1b. D1 subtree root examples (all 11 printed rows + edge cases) ----
    let d1_frames = vec![
        build_op01(b"/demo",          &[b"/demo/**"],    &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo/",         &[b"/demo/**"],    &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo\n",        &[b"/D?mo/**"],    &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo\n\n",      &[b"/demo/**"],    &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo/a\nb",     &[b"/demo/**"],    &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo",          &[b"/demo/**/**"], &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo",          &[b"/demo/***"],   &[],         &[],            &[], &[],            &[]),
        build_op01(b"/a/../demo",     &[b"/demo/**"],    &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo/",         &[b"/demo/**"],    &[b"/demo"], &[],            &[], &[],            &[]),
        build_op01(b"/demo",          &[],               &[],         &[],            &[], &[b"/demo/**"], &[]),
        build_op01(b"/demo",          &[],               &[],         &[b"/demo/**"], &[], &[],            &[]),
        // Extra D1 edge cases: safe on exact /demo, globalAllowOverride on /demo, deny on /demo, /**, /demo/****, /demo/**/** on /demo/
        build_op01(b"/demo",          &[b"/demo/**"],    &[b"/demo"], &[],            &[], &[],            &[]),
        build_op01(b"/demo",          &[],               &[],         &[b"/demo/**"], &[b"/demo/**"], &[], &[]),
        build_op01(b"/demo",          &[],               &[],         &[],            &[], &[],            &[b"/demo/**"]),
        build_op01(b"/demo",          &[b"/demo/****"],  &[],         &[],            &[], &[],            &[]),
        build_op01(b"/demo/",         &[b"/demo/**/**"], &[],         &[],            &[], &[],            &[]),
        build_op01(b"/",              &[b"//**"],        &[],         &[],            &[], &[],            &[]),
    ];
    let d1_expected: &[(u8, &[u8])] = &[
        (0x05, b"/demo"),
        (0x05, b"/demo"),
        (0x05, b"/demo\n"),
        (0x00, b"/demo\n\n"),
        (0x00, b"/demo/a\nb"),
        (0x00, b"/demo"),
        (0x00, b"/demo"),
        (0x05, b"/demo"),
        (0x05, b"/demo"),
        (0x00, b"/demo"),
        (0x08, b"/demo"),
        // Extras
        (0x00, b"/demo"),
        (0x00, b"/demo"),
        (0x08, b"/demo"),
        (0x00, b"/demo"),
        (0x05, b"/demo"),
        (0x05, b"/"),
    ];
    let d1_resps = run_frames(&d1_frames);
    for (i, ((exp_v, exp_c), resp)) in d1_expected.iter().zip(d1_resps.iter()).enumerate() {
        let (v, c) = parse_op01_ok(resp);
        assert_eq!((v, c.as_slice()), (*exp_v, *exp_c), "D1 case {}", i);
    }
    println!("[PASS] D1 subtree root: all 11 printed examples + 6 edge cases verified");

    // ---- 1c. D2 allowlist globalDeny examples (all 7 printed rows + extras) ----
    let d2_frames = vec![
        build_op01(b"/demo", &[], &[], &[b"/demo"],    &[],            &[b"/demo"],    &[]),
        build_op01(b"/demo", &[], &[], &[b"/demo/**"], &[],            &[b"/x"],       &[]),
        build_op01(b"/demo", &[], &[], &[b"/demo"],    &[],            &[b"/demo"],    &[b"/demo"]),
        build_op01(b"/demo", &[], &[], &[b"/demo/**"], &[b"/demo"],    &[b"/x"],       &[]),
        build_op01(b"/demo", &[], &[], &[b"/demo/**"], &[b"/demo/**"], &[b"/demo/**"], &[]),
        build_op01(b"/demo", &[], &[], &[b"/demo"],    &[b"/demo"],    &[b"/demo"],    &[b"/demo"]),
        build_op01(b"/demo", &[], &[], &[],            &[b"/demo"],    &[],            &[b"/demo"]),
        // Extras: protected still beats override in allowlist mode; raw-only globalDeny does NOT trigger (canonical c only)
        build_op01(b"/demo", &[b"/demo"], &[], &[b"/demo"], &[b"/demo"], &[b"/demo"], &[]),
        build_op01(b"/a/../demo", &[], &[], &[b"/a/**"], &[], &[b"/demo"], &[]),
    ];
    // D2 rows 3 and 7 superseded by D5: row 3 -> DENY_RULE (0x07), row 7 -> DENY_DENYLIST (0x08)
    let d2_expected: &[(u8, &[u8])] = &[
        (0x08, b"/demo"),
        (0x08, b"/demo"),
        (0x07, b"/demo"),
        (0x06, b"/demo"),
        (0x00, b"/demo"),
        (0x07, b"/demo"),
        (0x08, b"/demo"),
        // Extras
        (0x05, b"/demo"),
        (0x00, b"/demo"),
    ];
    let d2_resps = run_frames(&d2_frames);
    for (i, ((exp_v, exp_c), resp)) in d2_expected.iter().zip(d2_resps.iter()).enumerate() {
        let (v, c) = parse_op01_ok(resp);
        assert_eq!((v, c.as_slice()), (*exp_v, *exp_c), "D2 case {}", i);
    }
    println!("[PASS] D2 allowlist globalDeny: all 7 rows (with D5 updates) + 2 edge cases verified");

    // ---- 1d. D5 explicit server-deny priority (all 7 printed rows + extras) ----
    let d5_frames = vec![
        build_op01(b"/demo", &[],            &[], &[],            &[b"/demo"],    &[],            &[b"/demo"]),
        build_op01(b"/demo", &[],            &[], &[b"/demo/**"], &[b"/demo/**"], &[],            &[b"/demo/**"]),
        build_op01(b"/demo", &[],            &[], &[],            &[b"/demo/**"], &[b"/x"],       &[b"/demo/**"]),
        build_op01(b"/demo", &[],            &[], &[b"/demo/**"], &[],            &[b"/demo/**"], &[b"/demo/**"]),
        build_op01(b"/demo", &[],            &[], &[b"/demo/**"], &[b"/demo"],    &[b"/x"],       &[]),
        build_op01(b"/demo", &[],            &[], &[b"/demo/**"], &[b"/demo"],    &[b"/demo/**"], &[]),
        build_op01(b"/demo", &[b"/demo/**"], &[], &[],            &[b"/demo/**"], &[b"/demo/**"], &[b"/demo/**"]),
        // Extra: safe exempts protected, then deny still wins with DENY_RULE in allowlist mode
        build_op01(b"/demo", &[b"/demo/**"], &[b"/demo"], &[],    &[b"/demo/**"], &[b"/x"],       &[b"/demo/**"]),
    ];
    let d5_expected: &[(u8, &[u8])] = &[
        (0x08, b"/demo"),
        (0x08, b"/demo"),
        (0x07, b"/demo"),
        (0x07, b"/demo"),
        (0x06, b"/demo"),
        (0x00, b"/demo"),
        (0x05, b"/demo"),
        (0x07, b"/demo"),
    ];
    let d5_resps = run_frames(&d5_frames);
    for (i, ((exp_v, exp_c), resp)) in d5_expected.iter().zip(d5_resps.iter()).enumerate() {
        let (v, c) = parse_op01_ok(resp);
        assert_eq!((v, c.as_slice()), (*exp_v, *exp_c), "D5 case {}", i);
    }
    println!("[PASS] D5 explicit server-deny priority: all 7 printed examples + edge case verified");

    // ---- 2. Section 6.2 lexer examples (all 28 inputs) ----
    let lex_ok_cases: &[(&[u8], &[&[&[u8]]])] = &[
        (b"a \"\\\\\" b",              &[&[b"a", b"\\", b"b"]]),
        (b"a\"\\q\"",                  &[&[b"a\\q"]]),
        (b"a\"b\"c '' d",              &[&[b"abc", b"", b"d"]]),
        (b"\"\"#",                     &[&[b"#"]]),
        (b"a#b",                       &[&[b"a#b"]]),
        (b"cat f 2>/dev/null | wc",    &[&[b"cat", b"f"], &[b"wc"]]),
        (b"a >\t/dev/null",            &[&[b"a"]]),
        (b"a >>/dev/null|b",           &[&[b"a"], &[b"b"]]),
        (b"a >&2",                     &[&[b"a"]]),
        (b"a &>/dev/null",             &[&[b"a"]]),
        (b"'x'~",                      &[&[b"x~"]]),
        (b"ls \xFF\xFE",               &[&[b"ls", b"\xFF\xFE"]]),
        // a\x00b superseded by D3 -> moved to lex_err_cases (LEX_CONTROL_CHAR 0C 00)
        (b"",                          &[]),
        (b"2>/dev/null",               &[]),
        // Extra subtle lexer cases
        (b"a&>/dev/null",              &[&[b"a"]]),
        (b"a &>>/dev/null",            &[&[b"a"]]),
        (b"a]",                        &[&[b"a]"]]),          // ] is literal in lexer
        (b"'='~",                      &[&[b"=~"]]),          // c[i-1] is '\'' not '='
        (b"a ''",                      &[&[b"a", b""]]),
        (b"a \"\" ",                   &[&[b"a", b""]]),
        // D3 OK rows
        (b"a\tb",                      &[&[b"a", b"b"]]),
        (b"'a\nb'",                    &[&[b"a\nb"]]),
        (b"'a\x80\xFFb'",              &[&[b"a\x80\xFFb"]]),
    ];
    let lex_ok_frames: Vec<Vec<u8>> = lex_ok_cases.iter().map(|(c, _)| build_op02(c)).collect();
    let lex_ok_resps = run_frames(&lex_ok_frames);
    for (i, ((cmd, exp_segs), resp)) in lex_ok_cases.iter().zip(lex_ok_resps.iter()).enumerate() {
        let (code, detail, segs) = parse_op02_ok(resp);
        let exp: Vec<Vec<Vec<u8>>> = exp_segs.iter().map(|s| s.iter().map(|t| t.to_vec()).collect()).collect();
        assert_eq!((code, detail, segs), (0x00, 0x00, Some(exp)), "6.2 ok case {} ({:?})", i, cmd);
    }

    let lex_err_cases: &[(&[u8], u8, u8)] = &[
        (b"a\"\\$\"",          0x02, b'$'),  // DQUOTE_EXPANSION $
        (b"a\"`\"",            0x02, b'`'),  // DQUOTE_EXPANSION `
        (b"\"\\\"\"",          0x01, 0x00),  // ESCAPED_DQUOTE
        (b"#a",                0x07, 0x00),  // COMMENT
        (b"a &>&1",            0x03, 0x00),  // AMPERSAND
        (b"a x>/dev/null",     0x06, 0x00),  // REDIRECT
        (b"\"a\">/dev/null",   0x06, 0x00),  // REDIRECT
        (b"a 1>2",             0x06, 0x00),  // REDIRECT
        (b"a >/dev/null;",     0x06, 0x00),  // REDIRECT
        (b"''>/dev/null",      0x06, 0x00),  // REDIRECT (quoted)
        (b"a >&/dev/null",     0x06, 0x00),  // REDIRECT (>& with no digits)
        (b"a||b",              0x05, 0x00),  // EMPTY_STAGE
        (b"| a",               0x05, 0x00),  // EMPTY_STAGE
        (b"2>/dev/null|wc",    0x05, 0x00),  // EMPTY_STAGE
        (b"a |",               0x0A, 0x00),  // EMPTY_FINAL_STAGE
        (b"ls * ;",            0x04, 0x00),  // SEMICOLON beats PATH_EXPANSION
        (b"ls *|",             0x0A, 0x00),  // EMPTY_FINAL_STAGE beats PATH_EXPANSION
        (b"ls * \"",           0x09, 0x00),  // UNTERMINATED_QUOTE beats PATH_EXPANSION
        (b"ls ~",              0x0B, 0x00),  // PATH_EXPANSION
        (b"a=~",               0x0B, 0x00),  // PATH_EXPANSION
        (b"ls ?",              0x0B, 0x00),  // PATH_EXPANSION
        (b"ls [a]",            0x0B, 0x00),  // PATH_EXPANSION
        (b"a<b",               0x08, b'<'),  // CONTROL
        (b"a(b)",              0x08, b'('),  // CONTROL
        (b"a\nb",              0x08, 0x0A),  // CONTROL LF
        (b"a\rb",              0x08, 0x0D),  // CONTROL CR
        (b"a\\b",              0x08, b'\\'), // CONTROL backslash
        (b"a$b",               0x08, b'$'),  // CONTROL $
        (b"\"\\",              0x09, 0x00),  // UNTERMINATED_QUOTE (trailing backslash)
        // D3 embedded control byte cases (all 13 rows from D3.md)
        (b"a\x00b",            0x0C, 0x00),  // LEX_CONTROL_CHAR 00 (supersedes 6.2 NUL example)
        (b"'a\x1Fb'",          0x0C, 0x1F),  // LEX_CONTROL_CHAR 1F
        (b"\"a\x7F\"",         0x0C, 0x7F),  // LEX_CONTROL_CHAR 7F
        (b"*\"\x01",           0x0C, 0x01),  // LEX_CONTROL_CHAR 01 (beats unterminated quote & expansion)
        (b"\"\\\x7F\"",        0x0C, 0x7F),  // LEX_CONTROL_CHAR 7F after backslash in dquote
        (b"\"\\\"\x00",        0x01, 0x00),  // ESCAPED_DQUOTE beats later NUL
        (b"\\\x00",            0x08, 0x5C),  // CONTROL backslash beats later NUL
        (b";/\x00",            0x04, 0x00),  // SEMICOLON beats later NUL
        (b">/dev/null\x00",    0x06, 0x00),  // REDIRECT (NUL is not boundary)
        (b"&",                 0x03, 0x00),  // AMPERSAND unchanged
        (b"a\rb",              0x08, 0x0D),  // CONTROL CR
        (b"a\x08b",            0x0C, 0x08),  // upper edge of 00..08
        (b"a\x0Bb",            0x0C, 0x0B),  // 0B
        (b"a\x0Cb",            0x0C, 0x0C),  // 0C
        (b"a\x0Eb",            0x0C, 0x0E),  // lower edge of 0E..1F
        (b"'a\x0Cb'",          0x0C, 0x0C),  // inside single quotes
    ];
    let lex_err_frames: Vec<Vec<u8>> = lex_err_cases.iter().map(|(c, _, _)| build_op02(c)).collect();
    let lex_err_resps = run_frames(&lex_err_frames);
    for (i, ((cmd, exp_c, exp_d), resp)) in lex_err_cases.iter().zip(lex_err_resps.iter()).enumerate() {
        let (code, detail, segs) = parse_op02_ok(resp);
        assert_eq!((code, detail, segs), (*exp_c, *exp_d, None), "6.2 err case {} ({:?})", i, cmd);
    }
    println!("[PASS] Section 6.2 lexer: all printed examples + edge cases verified");

    // ---- 3. Section 6.4 aggregation examples + all causes ----
    let agg_frames = vec![
        // [READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE] -> (REQUIRES_APPROVAL=1, WRITE_IRREVERSIBLE=2, NONE=0, AGGREGATED=0, 0, 2)
        build_op03(b"a | b | c", 0, &[0, 2, 1]),
        // [UNKNOWN, WRITE_REVERSIBLE, SECRET] -> (DENY=0, UNKNOWN=3, SECRET_PATH=1, AGGREGATED=0, 0, 2)
        build_op03(b"a | b | c", 0, &[4, 1, 5]),
        // [READ, READ] with raw=0 -> (ALLOW=2, READ=0, NONE=0, AGGREGATED=0, 0, 0xFFFF)
        build_op03(b"a | b", 0, &[0, 0]),
        // [FORBIDDEN, UNKNOWN] -> decisive=0
        build_op03(b"a | b", 0, &[3, 4]),
        // [SECRET, SECRET] -> decisive=0
        build_op03(b"a | b", 0, &[5, 5]),
        // invalid UTF-8 with raw=1 -> INVALID_UTF8 (1), SECRET_PATH (1) under D4
        build_op03(b"\xFF", 1, &[5, 5, 5]),
        // blank (Unicode U+3000) with raw=1 -> BLANK (2), SECRET_PATH (1) under D4
        build_op03("\u{3000} \t\n".as_bytes(), 1, &[0]),
        // LEX_ERROR PATH_EXPANSION with rawSecretHit=0 -> SECRET_PATH (1)!
        build_op03(b"ls *", 0, &[]),
        // LEX_ERROR SEMICOLON with rawSecretHit=0 -> CLASSIFICATION (2)
        build_op03(b"ls ;", 0, &[]),
        // LEX_ERROR SEMICOLON with rawSecretHit=1 -> SECRET_PATH (1)
        build_op03(b"ls ;", 1, &[]),
        // NO_SEGMENTS (2>/dev/null) with raw=1 -> NO_SEGMENTS (4), SECRET_PATH (1) under D4
        build_op03(b"2>/dev/null", 1, &[5]),
        // CLASS_COUNT_MISMATCH
        build_op03(b"a | b", 0, &[0]),
        // D3 opcode 0x03 examples (4 rows)
        build_op03(b"'\x00'", 0, &[]),
        build_op03(b"'\x00'", 1, &[]),
        build_op03(b"\x0B", 0, &[]),
        build_op03(b"\xFF\x01", 0, &[]),
        // D4 opcode 0x03 examples (all 9 rows from D4.md)
        build_op03(b"a", 0, &[0]),
        build_op03(b"a", 1, &[0]),
        build_op03(b"a|b", 1, &[3, 1]),
        build_op03(b"a|b|c", 1, &[3, 5, 5]),
        build_op03(b"a\x00", 1, &[5]),
        build_op03(b"\xFF", 1, &[]),
        build_op03(b"\x0B", 1, &[5]),
        build_op03(b"2>/dev/null", 1, &[]),
        build_op03(b"a", 1, &[]),
    ];
    let agg_resps = run_frames(&agg_frames);
    assert_eq!(parse_op03_ok(&agg_resps[0]), (1, 2, 0, 0, 0, 2));
    assert_eq!(parse_op03_ok(&agg_resps[1]), (0, 3, 1, 0, 0, 2));
    assert_eq!(parse_op03_ok(&agg_resps[2]), (2, 0, 0, 0, 0, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[3]), (0, 3, 2, 0, 0, 0));
    assert_eq!(parse_op03_ok(&agg_resps[4]), (0, 3, 1, 0, 0, 0));
    assert_eq!(parse_op03_ok(&agg_resps[5]), (0, 3, 1, 1, 0, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[6]), (0, 3, 1, 2, 0, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[7]), (0, 3, 1, 3, 0x0B, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[8]), (0, 3, 2, 3, 0x04, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[9]), (0, 3, 1, 3, 0x04, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[10]), (0, 3, 1, 4, 0, 0xFFFF));
    assert_eq!(agg_resps[11], vec![0x05]); // CLASS_COUNT_MISMATCH
    assert_eq!(parse_op03_ok(&agg_resps[12]), (0, 3, 2, 3, 0x0C, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[13]), (0, 3, 1, 3, 0x0C, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[14]), (0, 3, 2, 2, 0x00, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[15]), (0, 3, 2, 1, 0x00, 0xFFFF));
    // D4 9 rows
    assert_eq!(parse_op03_ok(&agg_resps[16]), (2, 0, 0, 0, 0x00, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[17]), (0, 3, 1, 0, 0x00, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[18]), (0, 3, 1, 0, 0x00, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[19]), (0, 3, 1, 0, 0x00, 0x0001));
    assert_eq!(parse_op03_ok(&agg_resps[20]), (0, 3, 1, 3, 0x0C, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[21]), (0, 3, 1, 1, 0x00, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[22]), (0, 3, 1, 2, 0x00, 0xFFFF));
    assert_eq!(parse_op03_ok(&agg_resps[23]), (0, 3, 1, 4, 0x00, 0xFFFF));
    assert_eq!(agg_resps[24], vec![0x05]); // CLASS_COUNT_MISMATCH
    println!("[PASS] Section 6.4 aggregation + D3 + D4 0x03 examples: all verified");

    // ---- 4. Section 7.2 precedence and Section 7.3 exact caps ----
    let mut over_path_with_trailing = build_op01(&vec![b'a'; 4097], &[], &[], &[], &[], &[], &[]);
    over_path_with_trailing.push(0x00); // trailing byte -> MALFORMED beats LIMIT_EXCEEDED
    let over_path_bad_pol = build_op01(&vec![b'a'; 4097], &[b"\xFF"], &[], &[], &[], &[], &[]); // LIMIT_EXCEEDED beats BAD_POLICY
    let exact_path_ok = build_op01(&{ let mut p = vec![b'/']; p.extend(vec![b'a'; 4095]); p }, &[], &[], &[], &[], &[], &[]);
    let over_glob_len = build_op01(b"/a", &[&vec![b'a'; 257]], &[], &[], &[], &[], &[]);
    let exact_glob_len = build_op01(b"/a", &[&vec![b'a'; 256]], &[], &[], &[], &[], &[]);
    let bad_safe_upper = build_op01(b"rel", &[], &[b"/A"], &[], &[], &[], &[]); // BAD_POLICY beats REFUSED_RELATIVE
    let bad_safe_ctrl = build_op01(b"/a", &[], &[b"/a\x1F"], &[], &[], &[], &[]);
    let bad_safe_del = build_op01(b"/a", &[], &[b"/a\x7F"], &[], &[], &[], &[]);
    let valid_safe_empty = build_op01(b"/a", &[], &[b""], &[], &[], &[], &[]);
    let glob_257: Vec<&[u8]> = vec![b"/x"; 257];
    let over_glob_cnt = build_op01(b"/a", &glob_257, &[], &[], &[], &[], &[]);
    let glob_256: Vec<&[u8]> = vec![b"/x"; 256];
    let exact_glob_cnt = build_op01(b"/a", &glob_256, &[], &[], &[], &[], &[]);
    let safe_33: Vec<&[u8]> = vec![b"/x"; 33];
    let over_safe_cnt = build_op01(b"/a", &[], &safe_33, &[], &[], &[], &[]);
    let safe_32: Vec<&[u8]> = vec![b"/x"; 32];
    let exact_safe_cnt = build_op01(b"/a", &[], &safe_32, &[], &[], &[], &[]);
    // 65 segments vs 64 segments; 65 segments + semicolon
    let segs_64: Vec<u8> = (0..64).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    let segs_65: Vec<u8> = (0..65).map(|_| "a").collect::<Vec<_>>().join("|").into_bytes();
    let mut segs_65_semi = segs_65.clone();
    segs_65_semi.push(b';');
    let toks_512: Vec<u8> = (0..512).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    let toks_513: Vec<u8> = (0..513).map(|_| "a").collect::<Vec<_>>().join(" ").into_bytes();
    // 0x03 invalid enum byte + over-cap cmd -> MALFORMED beats LIMIT_EXCEEDED
    let op03_bad_cls_over_cmd = build_op03(&vec![b'a'; 24577], 0, &[0x06]);
    let op03_bad_rsh_over_cmd = build_op03(&vec![b'a'; 24577], 2, &[0x00]);
    let op03_over_cls = build_op03(b"a", 0, &vec![0u8; 65]);
    let op03_65_segs_1_cls = build_op03(&segs_65, 0, &[0]); // LIMIT_EXCEEDED beats CLASS_COUNT_MISMATCH

    let prec_frames = vec![
        vec![0x00, 0xFF],           // 0: UNKNOWN_OPCODE
        vec![0x04],                 // 1: UNKNOWN_OPCODE
        vec![0x02],                 // 2: MALFORMED (truncated)
        over_path_with_trailing,    // 3: MALFORMED
        over_path_bad_pol,          // 4: LIMIT_EXCEEDED
        exact_path_ok,              // 5: OK
        over_glob_len,              // 6: LIMIT_EXCEEDED
        exact_glob_len,             // 7: OK
        bad_safe_upper,             // 8: BAD_POLICY
        bad_safe_ctrl,              // 9: BAD_POLICY
        bad_safe_del,               // 10: BAD_POLICY
        valid_safe_empty,           // 11: OK
        over_glob_cnt,              // 12: LIMIT_EXCEEDED
        exact_glob_cnt,             // 13: OK
        over_safe_cnt,              // 14: LIMIT_EXCEEDED
        exact_safe_cnt,             // 15: OK
        build_op02(&segs_64),       // 16: OK
        build_op02(&segs_65),       // 17: LIMIT_EXCEEDED
        build_op02(&segs_65_semi),  // 18: OK (SEMICOLON beats output cap)
        build_op02(&toks_512),      // 19: OK
        build_op02(&toks_513),      // 20: LIMIT_EXCEEDED
        build_op02(&vec![b'a'; 24576]), // 21: OK (exact cmd cap)
        build_op02(&vec![b'a'; 24577]), // 22: LIMIT_EXCEEDED
        op03_bad_cls_over_cmd,      // 23: MALFORMED
        op03_bad_rsh_over_cmd,      // 24: MALFORMED
        op03_over_cls,              // 25: LIMIT_EXCEEDED
        op03_65_segs_1_cls,         // 26: LIMIT_EXCEEDED
    ];
    let prec_resps = run_frames(&prec_frames);
    assert_eq!(prec_resps[0], vec![0x02]);
    assert_eq!(prec_resps[1], vec![0x02]);
    assert_eq!(prec_resps[2], vec![0x01]);
    assert_eq!(prec_resps[3], vec![0x01]);
    assert_eq!(prec_resps[4], vec![0x03]);
    assert_eq!(prec_resps[5][0], 0x00);
    assert_eq!(prec_resps[6], vec![0x03]);
    assert_eq!(prec_resps[7][0], 0x00);
    assert_eq!(prec_resps[8], vec![0x04]);
    assert_eq!(prec_resps[9], vec![0x04]);
    assert_eq!(prec_resps[10], vec![0x04]);
    assert_eq!(prec_resps[11][0], 0x00);
    assert_eq!(prec_resps[12], vec![0x03]);
    assert_eq!(prec_resps[13][0], 0x00);
    assert_eq!(prec_resps[14], vec![0x03]);
    assert_eq!(prec_resps[15][0], 0x00);
    assert_eq!(parse_op02_ok(&prec_resps[16]).2.unwrap().len(), 64);
    assert_eq!(prec_resps[17], vec![0x03]);
    assert_eq!(parse_op02_ok(&prec_resps[18]), (0x04, 0x00, None));
    assert_eq!(parse_op02_ok(&prec_resps[19]).2.unwrap()[0].len(), 512);
    assert_eq!(prec_resps[20], vec![0x03]);
    assert_eq!(prec_resps[21][0], 0x00);
    assert_eq!(prec_resps[22], vec![0x03]);
    assert_eq!(prec_resps[23], vec![0x01]);
    assert_eq!(prec_resps[24], vec![0x01]);
    assert_eq!(prec_resps[25], vec![0x03]);
    assert_eq!(prec_resps[26], vec![0x03]);
    println!("[PASS] Section 7.2 precedence and Section 7.3 exact caps verified");

    // ---- 5. Framing W1-W5 tests ----
    // Empty input -> exit 0, empty output
    let (code, out, err) = run_raw(&[]);
    assert_eq!((code, out.len(), err.len()), (0, 0, 0));
    // Length 0 -> exit 2, empty output
    let (code, out, err) = run_raw(&0u32.to_be_bytes());
    assert_eq!((code, out.len(), err.len()), (2, 0, 0));
    // Length 65537 -> exit 2, empty output
    let (code, out, err) = run_raw(&65537u32.to_be_bytes());
    assert_eq!((code, out.len(), err.len()), (2, 0, 0));
    // Exact max frame length 65536 (unknown opcode 0x99 + 65535 garbage bytes) -> exit 0, UNKNOWN_OPCODE
    let mut max_frame = vec![0x99u8; 65536];
    let rmax = run_frames(&[max_frame.clone()]);
    assert_eq!(rmax[0], vec![0x02]);
    // Truncated header (1, 2, 3 bytes) -> exit 2
    for k in 1..=3 {
        let (code, out, err) = run_raw(&vec![0u8; k]);
        assert_eq!((code, out.len(), err.len()), (2, 0, 0));
    }
    // Valid frame followed by truncated body -> first frame answered, then exit 2
    let mut mixed = frame_wrap(&vec![0x99]);
    mixed.extend_from_slice(&10u32.to_be_bytes());
    mixed.extend_from_slice(&[0u8; 5]);
    let (code, out, err) = run_raw(&mixed);
    assert_eq!(code, 2);
    assert!(err.is_empty());
    assert_eq!(out, frame_wrap(&[0x02]));
    max_frame.clear();
    println!("[PASS] Framing W1-W5 tests verified");

    // ---- 6. Worst-case performance benchmark ----
    // 256 globs of 256 bytes each (pathological alternating "**a" pattern) against 4096-byte path
    let mut big_path = vec![b'/'];
    big_path.extend(vec![b'a'; 4095]);
    let pat: Vec<u8> = "**a".repeat(85).into_bytes(); // 255 bytes
    let mut big_glob = vec![b'/'];
    big_glob.extend_from_slice(&pat);
    assert_eq!(big_glob.len(), 256);
    // Pack max globs that fit in 65536 frame: 230 globs of 256 bytes
    let globs_230: Vec<&[u8]> = vec![big_glob.as_slice(); 230];
    let perf_frame2 = build_op01(&big_path, &globs_230, &[], &[], &[], &[], &[]);
    assert!(perf_frame2.len() <= 65536);
    let t0 = Instant::now();
    let rperf = run_frames(&[perf_frame2]);
    let elapsed_ms = t0.elapsed().as_millis();
    assert_eq!(rperf[0][0], 0x00);
    assert_eq!(rperf[0][1], 0x05); // DENY_PROTECTED
    assert!(elapsed_ms < 1000, "worst-case glob perf too slow: {} ms", elapsed_ms);
    println!("[PASS] Worst-case perf (230 x 256B pathological globs vs 4096B path): {} ms (limit 2000 ms)", elapsed_ms);

    // Also test non-matching pathological globs (so all 230 globs run to completion on both c and p!)
    let mut big_glob_nomatch = vec![b'/'];
    big_glob_nomatch.extend_from_slice(&"**a".repeat(84).into_bytes()); // 252 bytes
    big_glob_nomatch.extend_from_slice(b"**b"); // 255 bytes -> ends with 'b' so never matches '/aaa...'
    let globs_nomatch: Vec<&[u8]> = vec![big_glob_nomatch.as_slice(); 230];
    let perf_frame3 = build_op01(&big_path, &globs_nomatch, &[], &[], &[], &[], &[]);
    assert!(perf_frame3.len() <= 65536);
    let t1 = Instant::now();
    let rperf3 = run_frames(&[perf_frame3]);
    let elapsed_ms3 = t1.elapsed().as_millis();
    assert_eq!(rperf3[0][0], 0x00);
    assert_eq!(rperf3[0][1], 0x00); // ALLOW
    assert!(elapsed_ms3 < 1000, "worst-case nomatch glob perf too slow: {} ms", elapsed_ms3);
    println!("[PASS] Worst-case nomatch perf (230 x 256B non-matching globs vs 4096B path, both c & p): {} ms", elapsed_ms3);

    // Also test worst-case matching prefix + failing at very first token: "b" + "**a"*85
    let mut big_glob_fail_first = vec![b'b'];
    big_glob_fail_first.extend_from_slice(&"**a".repeat(85).into_bytes());
    assert_eq!(big_glob_fail_first.len(), 256);
    let globs_fail_first: Vec<&[u8]> = vec![big_glob_fail_first.as_slice(); 230];
    let perf_frame4 = build_op01(&big_path, &globs_fail_first, &[], &[], &[], &[], &[]);
    assert!(perf_frame4.len() <= 65536);
    let t2 = Instant::now();
    let rperf4 = run_frames(&[perf_frame4]);
    let elapsed_ms4 = t2.elapsed().as_millis();
    assert_eq!(rperf4[0][0], 0x00);
    assert_eq!(rperf4[0][1], 0x00); // ALLOW
    assert!(elapsed_ms4 < 1000, "worst-case fail-first glob perf too slow: {} ms", elapsed_ms4);
    println!("[PASS] Worst-case fail-first perf (230 x 256B full DP globs vs 4096B path, both c & p): {} ms", elapsed_ms4);

    // D1 worst-case: 230 x 256B globs ending in /** with fail-first against 4096B path ending in \n
    let mut big_path_lf = vec![b'/'];
    big_path_lf.extend(vec![b'a'; 4094]);
    big_path_lf.push(b'\n');
    let mut big_glob_d1 = vec![b'b'];
    big_glob_d1.extend_from_slice(&"**a".repeat(84).into_bytes());
    big_glob_d1.extend_from_slice(b"/**");
    assert_eq!(big_glob_d1.len(), 256);
    let globs_d1: Vec<&[u8]> = vec![big_glob_d1.as_slice(); 230];
    let perf_frame5 = build_op01(&big_path_lf, &globs_d1, &[], &[], &[], &[], &[]);
    assert!(perf_frame5.len() <= 65536);
    let t3 = Instant::now();
    let rperf5 = run_frames(&[perf_frame5]);
    let elapsed_ms5 = t3.elapsed().as_millis();
    assert_eq!(rperf5[0][0], 0x00);
    assert_eq!(rperf5[0][1], 0x00); // ALLOW
    assert!(elapsed_ms5 < 2000, "worst-case D1 glob perf too slow: {} ms", elapsed_ms5);
    println!("[PASS] Worst-case D1 perf (230 x 256B /** globs vs 4096B \\n path): {} ms", elapsed_ms5);
}
