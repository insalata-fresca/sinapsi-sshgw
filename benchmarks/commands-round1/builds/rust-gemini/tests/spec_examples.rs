#![forbid(unsafe_code)]

mod common;

use commands::frame::run_stream;
use commands::handle_request;
use commands::proto::*;
use common::{decode_response, encode_request, spec_9_1_table};

fn parse_stage(s: &str) -> Vec<Vec<u8>> {
    s.split(' ')
        .map(|tok| {
            if tok == "\"\"" {
                Vec::new()
            } else if let Some(rest) = tok.strip_prefix("--head=@{") {
                // handles "--head=@{64}x" and "--head=@{65}x"
                let close = rest.find('}').unwrap();
                let n: usize = rest[..close].parse().unwrap();
                let mut v = b"--head=".to_vec();
                v.extend(std::iter::repeat_n(b'@', n));
                v.extend_from_slice(rest[close + 1..].as_bytes());
                v
            } else {
                tok.as_bytes().to_vec()
            }
        })
        .collect()
}

fn parse_paths(s: &str) -> Vec<PathHit> {
    if s == "-" {
        return Vec::new();
    }
    if s == "1:8 to 1:71" {
        return (8u16..=71)
            .map(|o| PathHit {
                word: 1,
                offset: o,
                flags: 0,
            })
            .collect();
    }
    s.split(' ')
        .map(|item| {
            let (body, flags) = if let Some(b) = item.strip_suffix('r') {
                (b, PF_RECURSIVE)
            } else {
                (item, 0)
            };
            let (w, o) = body.split_once(':').unwrap();
            PathHit {
                word: w.parse().unwrap(),
                offset: o.parse().unwrap(),
                flags,
            }
        })
        .collect()
}

fn code_by_name(name: &str) -> u8 {
    match name {
        "UNDERSTOOD" => CODE_UNDERSTOOD,
        "UNKNOWN_VERB" => CODE_UNKNOWN_VERB,
        "VERB_DIRECTORY" => CODE_VERB_DIRECTORY,
        "UNKNOWN_SUBCOMMAND" => CODE_UNKNOWN_SUBCOMMAND,
        "MISSING_SUBCOMMAND" => CODE_MISSING_SUBCOMMAND,
        "UNKNOWN_OPTION" => CODE_UNKNOWN_OPTION,
        "UNEXPECTED_VALUE" => CODE_UNEXPECTED_VALUE,
        "MISSING_VALUE" => CODE_MISSING_VALUE,
        "VALUE_FORM" => CODE_VALUE_FORM,
        "OPTION_LIKE_VALUE" => CODE_OPTION_LIKE_VALUE,
        "REPEATED_OPTION" => CODE_REPEATED_OPTION,
        "DASHDASH_REFUSED" => CODE_DASHDASH_REFUSED,
        "OPTION_AFTER_OPERAND" => CODE_OPTION_AFTER_OPERAND,
        "BAD_ARGUMENT" => CODE_BAD_ARGUMENT,
        "TOO_FEW_OPERANDS" => CODE_TOO_FEW_OPERANDS,
        "TOO_MANY_OPERANDS" => CODE_TOO_MANY_OPERANDS,
        "CANDIDATE_LIMIT" => CODE_CANDIDATE_LIMIT,
        "FORBIDDEN_EFFECT" => CODE_FORBIDDEN_EFFECT,
        "SELECTOR_MISSING" => CODE_SELECTOR_MISSING,
        "SENDS_AFTER_PIPE" => CODE_SENDS_AFTER_PIPE,
        "FOLLOWS_LINKS" => CODE_FOLLOWS_LINKS,
        "NO_TARGET" => CODE_NO_TARGET,
        other => panic!("unknown code name: {other}"),
    }
}

fn check_row(
    table: &common::TableSpec,
    pos: usize,
    stage_str: &str,
    class: u8,
    code_name: &str,
    detail: u8,
    word: Option<u16>,
    paths_str: &str,
) {
    let mut stages = Vec::new();
    if pos == 1 {
        stages.push(vec![b"demo".to_vec()]);
    }
    stages.push(parse_stage(stage_str));
    let req = encode_request(table, &stages);
    let resp = handle_request(&req);
    let (status, entries) = decode_response(&resp);
    assert_eq!(status, STATUS_OK, "stage `{stage_str}` failed status");
    assert_eq!(entries.len(), stages.len());
    let got = &entries[pos];
    let expected = StageEntry {
        class,
        code: code_by_name(code_name),
        detail,
        word: word.unwrap_or(WORD_NONE),
        paths: parse_paths(paths_str),
    };
    assert_eq!(
        got, &expected,
        "mismatch for pos={pos} stage=`{stage_str}`"
    );
}

#[test]
fn test_section_9_2_all_examples() {
    let t = spec_9_1_table();
    let cases: &[(usize, &str, u8, &str, u8, Option<u16>, &str)] = &[
        // the verb
        (0, "demo", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "/demo/bin/demo", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "/demo/bin//demo", 4, "VERB_DIRECTORY", 0, Some(0), "-"),
        (0, "/demo/other/demo", 4, "VERB_DIRECTORY", 0, Some(0), "-"),
        (0, "./demo", 4, "VERB_DIRECTORY", 0, Some(0), "-"),
        (0, "/demo", 4, "VERB_DIRECTORY", 0, Some(0), "-"),
        (0, "/demo/bin/", 4, "UNKNOWN_VERB", 0, Some(0), "-"),
        (0, "Demo", 4, "UNKNOWN_VERB", 0, Some(0), "-"),
        (0, "dem", 4, "UNKNOWN_VERB", 0, Some(0), "-"),
        (0, "\"\"", 4, "UNKNOWN_VERB", 0, Some(0), "-"),
        (0, "tool/show", 4, "VERB_DIRECTORY", 0, Some(0), "-"),
        // clusters
        (0, "demo -ab", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -bb -b", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -abq", 4, "UNKNOWN_OPTION", b'q', Some(1), "-"),
        (0, "demo -aa", 4, "REPEATED_OPTION", 0, Some(1), "-"),
        (0, "demo -a -a", 4, "REPEATED_OPTION", 0, Some(2), "-"),
        (0, "demo -n5", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -an5", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -an 5", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -n=5", 4, "VALUE_FORM", 0, Some(1), "-"),
        (0, "demo -na", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "demo -n x", 4, "BAD_ARGUMENT", 0, Some(2), "-"),
        (0, "demo -n", 4, "MISSING_VALUE", 0, Some(1), "-"),
        (0, "demo -n -a", 4, "OPTION_LIKE_VALUE", 0, Some(2), "-"),
        (0, "demo -n -5", 4, "OPTION_LIKE_VALUE", 0, Some(2), "-"),
        (0, "demo -n-5", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -n -", 4, "BAD_ARGUMENT", 0, Some(2), "-"),
        (0, "demo -a=1", 4, "UNKNOWN_OPTION", b'=', Some(1), "-"),
        (0, "demo -x v", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -x \"\"", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo -xv", 4, "VALUE_FORM", 0, Some(1), "-"),
        // long options
        (0, "demo --alpha", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --alph", 4, "UNKNOWN_OPTION", 0, Some(1), "-"),
        (0, "demo --alpha-t", 4, "UNKNOWN_OPTION", 0, Some(1), "-"),
        (0, "demo --ALPHA", 4, "UNKNOWN_OPTION", 0, Some(1), "-"),
        (0, "demo --alpha=1", 4, "UNEXPECTED_VALUE", 0, Some(1), "-"),
        (0, "demo --mode=fast", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --mode fast", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --mode=Fast", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "demo --mode=", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "demo --mode", 4, "MISSING_VALUE", 0, Some(1), "-"),
        (0, "demo --color", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --color=never", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --color never", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "demo --from /demo/a", 4, "MISSING_VALUE", 0, Some(1), "-"),
        (0, "demo --save=/demo/a", 4, "VALUE_FORM", 0, Some(1), "-"),
        // operands, two dashes and standard input
        (0, "demo /demo/a", 0, "UNDERSTOOD", 0, None, "1:0"),
        (0, "demo a b c", 0, "UNDERSTOOD", 0, None, "1:0 2:0 3:0"),
        (0, "demo a b c d", 4, "TOO_MANY_OPERANDS", 0, Some(4), "-"),
        (0, "demo a -b c", 0, "UNDERSTOOD", 0, None, "1:0 3:0"),
        (0, "demo -- -a", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "demo -- --", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "demo a -- b", 0, "UNDERSTOOD", 0, None, "1:0 3:0"),
        (0, "demo -", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo - a", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "demo \"\"", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "get -- https://h.invalid/a", 4, "DASHDASH_REFUSED", 0, Some(1), "-"),
        // paths inside words
        (0, "demo --from=/demo/a", 0, "UNDERSTOOD", 0, None, "1:7"),
        (0, "demo --from=-", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --head=/demo/a", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --head=@/demo/a", 0, "UNDERSTOOD", 0, None, "1:8"),
        (0, "demo --head k=@/demo/a", 0, "UNDERSTOOD", 0, None, "2:2 2:3"),
        (0, "demo --head=a@", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --head=@{64}x", 0, "UNDERSTOOD", 0, None, "1:8 to 1:71"),
        (0, "demo --head=@{65}x", 4, "CANDIDATE_LIMIT", 0, None, "-"),
        (0, "demo b --head @a c", 0, "UNDERSTOOD", 0, None, "1:0 3:1 4:0"),
        // effects
        (0, "demo --save /demo/a", 1, "UNDERSTOOD", 0, None, "2:0"),
        (0, "demo --wipe", 2, "UNDERSTOOD", 0, None, "-"),
        (0, "demo --wipe --save x -a", 2, "UNDERSTOOD", 0, None, "3:0"),
        (0, "demo --unsafe", 3, "FORBIDDEN_EFFECT", 0, Some(1), "-"),
        (0, "demo --wipe --unsafe", 3, "FORBIDDEN_EFFECT", 0, Some(2), "-"),
        (0, "demo --unsafe --nope", 4, "UNKNOWN_OPTION", 0, Some(2), "-"),
        (0, "demo -- --wipe", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "tool set on", 1, "UNDERSTOOD", 0, None, "-"),
        (0, "tool set off /demo/a", 1, "UNDERSTOOD", 0, None, "3:0"),
        (0, "tool set up", 4, "BAD_ARGUMENT", 0, Some(2), "-"),
        (0, "tool drop", 3, "FORBIDDEN_EFFECT", 0, Some(1), "-"),
        (0, "tool drop x", 4, "TOO_MANY_OPERANDS", 0, Some(2), "-"),
        (0, "walk /demo/log -purge", 2, "UNDERSTOOD", 0, None, "1:0r"),
        // groups and selectors
        (0, "tool", 4, "MISSING_SUBCOMMAND", 0, None, "-"),
        (0, "tool --quiet", 4, "MISSING_SUBCOMMAND", 0, None, "-"),
        (0, "tool nope", 4, "UNKNOWN_SUBCOMMAND", 0, Some(1), "-"),
        (0, "tool - show", 4, "UNKNOWN_SUBCOMMAND", 0, Some(1), "-"),
        (0, "tool -- show", 4, "DASHDASH_REFUSED", 0, Some(1), "-"),
        (0, "tool -C /demo/a show --brief", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "tool -C - show --brief", 4, "BAD_ARGUMENT", 0, Some(2), "-"),
        (0, "tool show --brief -C /demo/a", 4, "UNKNOWN_OPTION", b'C', Some(3), "-"),
        (0, "tool show", 3, "SELECTOR_MISSING", 0, None, "-"),
        (0, "tool show --long", 3, "SELECTOR_MISSING", 0, None, "-"),
        (0, "tool show x --brief", 4, "OPTION_AFTER_OPERAND", 0, Some(3), "-"),
        (0, "tool show x --", 4, "OPTION_AFTER_OPERAND", 0, Some(3), "-"),
        // sending
        (0, "tool send h.invalid", 0, "UNDERSTOOD", 0, None, "-"),
        (1, "tool send h.invalid", 3, "SENDS_AFTER_PIPE", 0, None, "-"),
        (0, "demo --push", 0, "UNDERSTOOD", 0, None, "-"),
        (1, "demo --push", 3, "SENDS_AFTER_PIPE", 0, None, "-"),
        (1, "demo --push --unsafe", 3, "FORBIDDEN_EFFECT", 0, Some(2), "-"),
        (1, "demo", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "tool send h/1", 4, "BAD_ARGUMENT", 0, Some(2), "-"),
        (0, "tool send -h", 4, "UNKNOWN_OPTION", b'h', Some(2), "-"),
        (0, "tool send .h", 4, "BAD_ARGUMENT", 0, Some(2), "-"),
        // walks and options that fill the first slot
        (0, "scan pat /demo/a", 0, "UNDERSTOOD", 0, None, "2:0"),
        (0, "scan -r pat /demo/log", 0, "UNDERSTOOD", 0, None, "3:0r"),
        (0, "scan -r pat a b", 0, "UNDERSTOOD", 0, None, "3:0r 4:0r"),
        (0, "scan -r pat", 3, "NO_TARGET", 0, None, "-"),
        (1, "scan -r pat", 0, "UNDERSTOOD", 0, None, "-"),
        (1, "scan -R pat", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "scan -R pat", 3, "FOLLOWS_LINKS", 0, None, "-"),
        (1, "scan -R pat a", 3, "FOLLOWS_LINKS", 0, None, "-"),
        (0, "scan -r pat -", 3, "NO_TARGET", 0, None, "-"),
        (0, "scan -e pat a", 0, "UNDERSTOOD", 0, None, "3:0"),
        (0, "scan -epat -e q a -r", 0, "UNDERSTOOD", 0, None, "4:0r"),
        (0, "scan a -e pat", 0, "UNDERSTOOD", 0, None, "1:0"),
        (0, "scan -e pat", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "scan", 4, "TOO_FEW_OPERANDS", 0, None, "-"),
        // options of whole words
        (0, "walk a -name x", 0, "UNDERSTOOD", 0, None, "1:0r"),
        (0, "walk a -name x -name y -a -b", 0, "UNDERSTOOD", 0, None, "1:0r"),
        (0, "walk a -nam x", 4, "UNKNOWN_OPTION", 0, Some(2), "-"),
        (0, "walk a -ab", 4, "UNKNOWN_OPTION", 0, Some(2), "-"),
        (0, "walk a -name=x", 4, "VALUE_FORM", 0, Some(2), "-"),
        (0, "walk a -follow", 3, "FOLLOWS_LINKS", 0, None, "-"),
        (0, "walk", 3, "NO_TARGET", 0, None, "-"),
        // hosts and addresses
        (0, "get https://h.invalid/a", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "get HTTPS://h.invalid/a", 0, "UNDERSTOOD", 0, None, "-"),
        (0, "get https://", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "get h.invalid", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "get other://h.invalid/", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "get https://h.invalid/{a}", 4, "BAD_ARGUMENT", 0, Some(1), "-"),
        (0, "get https://a.invalid https://b.invalid", 4, "TOO_MANY_OPERANDS", 0, Some(2), "-"),
    ];
    for &(pos, stage, class, code, detail, word, paths) in cases {
        check_row(&t, pos, stage, class, code, detail, word, paths);
    }
}

#[test]
fn test_section_9_3_variants() {
    let base = spec_9_1_table();

    let mut t_root = base.clone();
    t_root.verb_dirs = vec![b"/".to_vec()];
    check_row(&t_root, 0, "/demo", 0, "UNDERSTOOD", 0, None, "-");
    check_row(&t_root, 0, "//demo", 4, "VERB_DIRECTORY", 0, Some(0), "-");
    check_row(&t_root, 0, "demo", 0, "UNDERSTOOD", 0, None, "-");
    check_row(&t_root, 0, "/demo/bin/demo", 4, "VERB_DIRECTORY", 0, Some(0), "-");

    let mut t_no_vd = base.clone();
    t_no_vd.verb_dirs.clear();
    check_row(&t_no_vd, 0, "/demo/bin/demo", 4, "VERB_DIRECTORY", 0, Some(0), "-");

    let mut t_no_a2 = base.clone();
    t_no_a2.nodes[0].options.retain(|o| o.name != b"--alpha-two");
    check_row(&t_no_a2, 0, "demo --alpha-t", 4, "UNKNOWN_OPTION", 0, Some(1), "-");
    check_row(&t_no_a2, 0, "demo --alpha", 0, "UNDERSTOOD", 0, None, "-");

    let mut t_no_n = base.clone();
    t_no_n.nodes[0].options.retain(|o| o.name != b"-n");
    check_row(&t_no_n, 0, "demo -an5", 4, "UNKNOWN_OPTION", b'n', Some(1), "-");

    let mut t_no_show = base.clone();
    t_no_show.nodes.retain(|n| n.path != vec![b"tool".to_vec(), b"show".to_vec()]);
    check_row(&t_no_show, 0, "tool show --brief", 4, "UNKNOWN_SUBCOMMAND", 0, Some(1), "-");

    let mut t_no_tool = base.clone();
    t_no_tool.nodes.retain(|n| n.path != vec![b"tool".to_vec()]);
    check_row(&t_no_tool, 0, "tool show --brief", 4, "UNKNOWN_VERB", 0, Some(0), "-");
}

#[test]
fn test_section_9_4_frame_and_statuses() {
    let base: Vec<u8> = vec![
        0x01, 0x00, 0x00, 0x00, 0x01,
        0x00, 0x01, 0x00, 0x04, b'd', b'e', b'm', b'o',
        0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
        0x00, 0x01, 0x00, 0x01, 0x00, 0x04, b'd', b'e', b'm', b'o',
    ];
    // none
    assert_eq!(
        handle_request(&base),
        vec![0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0x00, 0x00]
    );

    // no stage
    let mut no_stage = base[..24].to_vec();
    no_stage.extend_from_slice(&[0x00, 0x00]);
    assert_eq!(handle_request(&no_stage), vec![0x00, 0x00, 0x00]);

    // op 02
    let mut op02 = base.clone();
    op02[0] = 0x02;
    assert_eq!(handle_request(&op02), vec![0x02]);

    // one more byte at the end
    let mut extra = base.clone();
    extra.push(0x00);
    assert_eq!(handle_request(&extra), vec![0x01]);

    // a stage without a word
    let mut empty_stage = base[..24].to_vec();
    empty_stage.extend_from_slice(&[0x00, 0x01, 0x00, 0x00]);
    assert_eq!(handle_request(&empty_stage), vec![0x01]);

    // node effect 04
    let mut eff04 = base.clone();
    eff04[14] = 0x04;
    assert_eq!(handle_request(&eff04), vec![0x01]);

    // 17 stages
    let mut st17 = base[..24].to_vec();
    st17.extend_from_slice(&17u16.to_be_bytes());
    for _ in 0..17 {
        st17.extend_from_slice(&[0x00, 0x01, 0x00, 0x04, b'd', b'e', b'm', b'o']);
    }
    assert_eq!(handle_request(&st17), vec![0x03]);

    // the node twice
    let node_bytes = &base[5..24];
    let mut dup = vec![0x01, 0x00, 0x00, 0x00, 0x02];
    dup.extend_from_slice(node_bytes);
    dup.extend_from_slice(node_bytes);
    dup.extend_from_slice(&base[24..]);
    assert_eq!(handle_request(&dup), vec![0x04]);

    // the node gets the option -ab, mode none
    let mut bad_opt = base[..22].to_vec();
    bad_opt.extend_from_slice(&[0x00, 0x01, 0x00, 0x03, b'-', b'a', b'b', 0x00, 0x00, 0x00]);
    bad_opt.extend_from_slice(&base[24..]);
    assert_eq!(handle_request(&bad_opt), vec![0x04]);

    // 17 stages and one more byte at the end -> 01
    let mut st17_extra = st17.clone();
    st17_extra.push(0x99);
    assert_eq!(handle_request(&st17_extra), vec![0x01]);

    // 17 stages and the node twice -> 03
    let mut st17_dup = vec![0x01, 0x00, 0x00, 0x00, 0x02];
    st17_dup.extend_from_slice(node_bytes);
    st17_dup.extend_from_slice(node_bytes);
    st17_dup.extend_from_slice(&17u16.to_be_bytes());
    for _ in 0..17 {
        st17_dup.extend_from_slice(&[0x00, 0x01, 0x00, 0x04, b'd', b'e', b'm', b'o']);
    }
    assert_eq!(handle_request(&st17_dup), vec![0x03]);
}

#[test]
fn test_section_9_5_lengths() {
    for &(len, expect_resp, expect_exit) in &[
        (0u32, false, 2),
        (65_537u32, true, 0),
        (262_144u32, true, 0),
        (262_145u32, false, 2),
    ] {
        let mut input = Vec::new();
        input.extend_from_slice(&len.to_be_bytes());
        input.resize(4 + len as usize, 0x00);
        let mut out = Vec::new();
        let code = run_stream(input.as_slice(), &mut out, handle_request);
        assert_eq!(code, expect_exit, "length={len}");
        if expect_resp {
            assert_eq!(out, vec![0, 0, 0, 1, 0x02], "length={len}");
        } else {
            assert!(out.is_empty(), "length={len}");
        }
    }
}
