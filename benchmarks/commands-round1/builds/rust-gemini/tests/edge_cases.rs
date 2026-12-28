#![forbid(unsafe_code)]

mod common;

use commands::handle_request;
use commands::proto::*;
use common::{ArgSpec, NodeSpec, OptSpec, TableSpec, decode_response, encode_request, spec_9_1_table};

fn eval_one(table: &TableSpec, pos: usize, words: &[&[u8]]) -> StageEntry {
    let mut stages: Vec<Vec<Vec<u8>>> = Vec::new();
    for _ in 0..pos {
        stages.push(vec![b"__dummy__".to_vec()]);
    }
    stages.push(words.iter().map(|w| w.to_vec()).collect());
    let req = encode_request(table, &stages);
    let resp = handle_request(&req);
    let (status, entries) = decode_response(&resp);
    assert_eq!(status, STATUS_OK);
    entries.into_iter().nth(pos).unwrap()
}

fn status_of(table: &TableSpec, stages: &[Vec<Vec<u8>>]) -> u8 {
    let req = encode_request(table, stages);
    let resp = handle_request(&req);
    decode_response(&resp).0
}

fn simple_table() -> TableSpec {
    TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"cmd"])],
    }
}

#[test]
fn test_malformed_every_truncation_and_field() {
    let t = spec_9_1_table();
    let stages = vec![
        vec![b"demo".to_vec(), b"-n5".to_vec(), b"/a".to_vec()],
        vec![b"tool".to_vec(), b"show".to_vec(), b"--brief".to_vec()],
    ];
    let good = encode_request(&t, &stages);
    assert_eq!(decode_response(&handle_request(&good)).0, STATUS_OK);

    // Empty body -> MALFORMED
    assert_eq!(handle_request(&[]), vec![STATUS_MALFORMED]);

    // Every truncation from len 1..good.len() -> MALFORMED
    for cut in 1..good.len() {
        assert_eq!(
            handle_request(&good[..cut]),
            vec![STATUS_MALFORMED],
            "truncation at {cut}/{} should be MALFORMED",
            good.len()
        );
    }

    // Extra trailing bytes -> MALFORMED
    let mut with_extra = good.clone();
    with_extra.push(0x00);
    assert_eq!(handle_request(&with_extra), vec![STATUS_MALFORMED]);

    // Unknown opcodes 0x00, 0x02..=0xFF ignore rest of body even if truncated
    for op in (0u8..=255).filter(|&b| b != OP_EVAL) {
        assert_eq!(handle_request(&[op]), vec![STATUS_UNKNOWN_OPCODE]);
        assert_eq!(handle_request(&[op, 0xFF, 0xFF]), vec![STATUS_UNKNOWN_OPCODE]);
    }

    // Node path with 0 words -> MALFORMED
    let mut bad_path = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[])],
    };
    assert_eq!(status_of(&bad_path, &[]), STATUS_MALFORMED);
    bad_path.nodes.clear();

    // Out-of-range node kind (2..=255)
    for kind in [2u8, 3, 128, 255] {
        let mut t = simple_table();
        t.nodes[0].kind = kind;
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);
    }

    // Out-of-range node effect (4..=255)
    for eff in [4u8, 5, 255] {
        let mut t = simple_table();
        t.nodes[0].effect = eff;
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);
    }

    // Out-of-range option mode (5..=255)
    for mode in [5u8, 6, 255] {
        let mut t = simple_table();
        t.nodes[0].options.push(OptSpec {
            name: b"-a".to_vec(),
            mode,
            effect: 0,
            flags: 0,
            arg: Some(ArgSpec::new(ARG_TEXT)),
        });
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);
    }

    // Out-of-range option effect (4..=255)
    for eff in [4u8, 255] {
        let mut t = simple_table();
        t.nodes[0].options.push(OptSpec::none(b"-a").effect(eff));
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);
    }

    // Reserved option flag bits (6 and 7)
    for bit in [0x40u8, 0x80, 0xC0] {
        let mut t = simple_table();
        t.nodes[0].options.push(OptSpec::none(b"-a").flags(bit));
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);
    }

    // Out-of-range arg kind (0, 7, 255) in both slot and option arg
    for ak in [0u8, 7, 255] {
        let mut t = simple_table();
        t.nodes[0].max = 1;
        t.nodes[0].slots = vec![ArgSpec::new(ak)];
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);

        let mut t2 = simple_table();
        t2.nodes[0]
            .options
            .push(OptSpec::with_arg(b"-a", MODE_SEPARATE, ArgSpec::new(ak)));
        assert_eq!(status_of(&t2, &[]), STATUS_MALFORMED);
    }

    // Reserved arg flag bits (1..=7) in both slot and option arg
    for bit in 1u8..8 {
        let mut t = simple_table();
        t.nodes[0].max = 1;
        let mut a = ArgSpec::new(ARG_PATH);
        a.flags = 1 << bit;
        t.nodes[0].slots = vec![a.clone()];
        assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);

        let mut t2 = simple_table();
        t2.nodes[0]
            .options
            .push(OptSpec::with_arg(b"-a", MODE_SEPARATE, a));
        assert_eq!(status_of(&t2, &[]), STATUS_MALFORMED);
    }

    // Stage with 0 words -> MALFORMED
    assert_eq!(status_of(&simple_table(), &[vec![]]), STATUS_MALFORMED);
}

#[test]
fn test_all_section_7_4_limits_exact_and_exceeded() {
    // 1. verbDirs count: 8 ok, 9 exceeded
    let mut t = simple_table();
    t.verb_dirs = vec![b"/a".to_vec(); 8];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    t.verb_dirs.push(b"/a".to_vec());
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 2. verbDir len: 256 ok, 257 exceeded
    let mut d256 = vec![b'/'];
    d256.extend(std::iter::repeat_n(b'a', 255));
    let mut t = simple_table();
    t.verb_dirs = vec![d256.clone()];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    d256.push(b'a');
    t.verb_dirs = vec![d256];
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 3. nodes count: 512 ok, 513 exceeded
    let make_nodes = |n: usize| TableSpec {
        verb_dirs: vec![],
        nodes: (0..n)
            .map(|i| NodeSpec::leaf(&[format!("n{i}").as_bytes()]))
            .collect(),
    };
    assert_eq!(status_of(&make_nodes(512), &[]), STATUS_OK);
    assert_eq!(status_of(&make_nodes(513), &[]), STATUS_LIMIT_EXCEEDED);

    // 4. node path words: 4 ok, 5 exceeded
    let t4 = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"a", b"b", b"c", b"d"])],
    };
    assert_eq!(status_of(&t4, &[]), STATUS_OK);
    let t5 = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"a", b"b", b"c", b"d", b"e"])],
    };
    assert_eq!(status_of(&t5, &[]), STATUS_LIMIT_EXCEEDED);

    // 5. node path word len: 64 ok, 65 exceeded
    let w64 = vec![b'a'; 64];
    let w65 = vec![b'a'; 65];
    assert_eq!(
        status_of(
            &TableSpec {
                verb_dirs: vec![],
                nodes: vec![NodeSpec::leaf(&[&w64])],
            },
            &[]
        ),
        STATUS_OK
    );
    assert_eq!(
        status_of(
            &TableSpec {
                verb_dirs: vec![],
                nodes: vec![NodeSpec::leaf(&[&w65])],
            },
            &[]
        ),
        STATUS_LIMIT_EXCEEDED
    );

    // 6. options per node: 128 ok, 129 exceeded
    let make_opts = |n: usize| -> Vec<OptSpec> {
        (0..n)
            .map(|i| OptSpec::none(format!("--o{i}").as_bytes()))
            .collect()
    };
    let mut t = simple_table();
    t.nodes[0].options = make_opts(128);
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    t.nodes[0].options = make_opts(129);
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 7. total options in table: 4096 ok (32 nodes * 128), 4097 exceeded
    let mut t_tot = TableSpec {
        verb_dirs: vec![],
        nodes: (0..32)
            .map(|i| NodeSpec::leaf(&[format!("n{i}").as_bytes()]).options(make_opts(128)))
            .collect(),
    };
    assert_eq!(status_of(&t_tot, &[]), STATUS_OK);
    t_tot
        .nodes
        .push(NodeSpec::leaf(&[b"extra"]).options(vec![OptSpec::none(b"--x")]));
    assert_eq!(status_of(&t_tot, &[]), STATUS_LIMIT_EXCEEDED);

    // 8. option name len: 64 ok ("--" + 62), 65 exceeded ("--" + 63)
    let mut o64 = b"--".to_vec();
    o64.extend(std::iter::repeat_n(b'a', 62));
    let mut t = simple_table();
    t.nodes[0].options = vec![OptSpec::none(&o64)];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    o64.push(b'a');
    t.nodes[0].options = vec![OptSpec::none(&o64)];
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 9. slots per node: 4 ok, 5 exceeded
    let mut t = simple_table();
    t.nodes[0].max = 4;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT); 4];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    t.nodes[0].slots.push(ArgSpec::new(ARG_TEXT));
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 10. seps len: 4 ok, 5 exceeded
    let mut t = simple_table();
    t.nodes[0].max = 1;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT).seps(b":=@,")];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT).seps(b":=@,;")];
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 11. words in one list: 64 ok, 65 exceeded; word len: 64 ok, 65 exceeded
    let mut t = simple_table();
    t.nodes[0].max = 1;
    let mut ws: Vec<Vec<u8>> = (0..64).map(|i| format!("w{i}").into_bytes()).collect();
    let mut a = ArgSpec::new(ARG_WORD);
    a.words = ws.clone();
    t.nodes[0].slots = vec![a.clone()];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    ws.push(b"w64".to_vec());
    a.words = ws;
    t.nodes[0].slots = vec![a];
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    let mut t = simple_table();
    t.nodes[0].max = 1;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_WORD).words(&[&w64])];
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    t.nodes[0].slots = vec![ArgSpec::new(ARG_WORD).words(&[&w65])];
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // 12. total words across all words lists: 2048 ok (32 * 64), 2049 exceeded
    let mut ws64: Vec<Vec<u8>> = (0..64).map(|i| format!("w{i}").into_bytes()).collect();
    let mut a64 = ArgSpec::new(ARG_WORD);
    a64.words = ws64.drain(..).collect();
    let mut t_w = TableSpec {
        verb_dirs: vec![],
        nodes: (0..32)
            .map(|i| {
                NodeSpec::leaf(&[format!("n{i}").as_bytes()])
                    .range(0, 1)
                    .slots(vec![a64.clone()])
            })
            .collect(),
    };
    assert_eq!(status_of(&t_w, &[]), STATUS_OK);
    t_w.nodes.push(
        NodeSpec::leaf(&[b"extra"])
            .range(0, 1)
            .slots(vec![ArgSpec::new(ARG_WORD).words(&[b"x"])]),
    );
    assert_eq!(status_of(&t_w, &[]), STATUS_LIMIT_EXCEEDED);

    // 13. stages count: 16 ok, 17 exceeded
    let t = simple_table();
    let st16 = vec![vec![b"cmd".to_vec()]; 16];
    assert_eq!(status_of(&t, &st16), STATUS_OK);
    let st17 = vec![vec![b"cmd".to_vec()]; 17];
    assert_eq!(status_of(&t, &st17), STATUS_LIMIT_EXCEEDED);

    // 14. total words over all stages: 512 ok, 513 exceeded
    let st512 = vec![vec![b"x".to_vec(); 256], vec![b"x".to_vec(); 256]];
    assert_eq!(status_of(&t, &st512), STATUS_OK);
    let st513 = vec![vec![b"x".to_vec(); 256], vec![b"x".to_vec(); 257]];
    assert_eq!(status_of(&t, &st513), STATUS_LIMIT_EXCEEDED);

    // 15. stage word len: 4096 ok, 4097 exceeded
    assert_eq!(status_of(&t, &[vec![vec![b'a'; 4096]]]), STATUS_OK);
    assert_eq!(
        status_of(&t, &[vec![vec![b'a'; 4097]]]),
        STATUS_LIMIT_EXCEEDED
    );

    // 16. total stage bytes: 24576 ok (6 * 4096), 24577 exceeded
    let mut b24k = vec![vec![vec![b'a'; 4096]; 6]];
    assert_eq!(status_of(&t, &b24k), STATUS_OK);
    b24k[0].push(vec![b'a']);
    assert_eq!(status_of(&t, &b24k), STATUS_LIMIT_EXCEEDED);
}

#[test]
fn test_status_precedence_combinations() {
    // LIMIT_EXCEEDED + MALFORMED later in payload -> MALFORMED
    let mut t = simple_table();
    t.verb_dirs = vec![b"/a".to_vec(); 9]; // limit exceeded
    t.nodes[0].effect = 4; // malformed
    assert_eq!(status_of(&t, &[]), STATUS_MALFORMED);

    // LIMIT_EXCEEDED + empty stage later -> MALFORMED
    let mut t = simple_table();
    t.verb_dirs = vec![b"/a".to_vec(); 9];
    assert_eq!(status_of(&t, &[vec![]]), STATUS_MALFORMED);

    // LIMIT_EXCEEDED + BAD_TABLE -> LIMIT_EXCEEDED
    let mut t = simple_table();
    t.verb_dirs = vec![b"bad".to_vec(); 9]; // bad verb dir AND limit exceeded
    assert_eq!(status_of(&t, &[]), STATUS_LIMIT_EXCEEDED);

    // UNKNOWN_OPCODE + MALFORMED -> UNKNOWN_OPCODE
    let mut raw = encode_request(&simple_table(), &[]);
    raw[0] = 0x99;
    raw.truncate(3);
    assert_eq!(handle_request(&raw), vec![STATUS_UNKNOWN_OPCODE]);
}

#[test]
fn test_bad_table_all_seven_rules() {
    // Rule 1: verbDirs
    for good_vd in [b"/".as_slice(), b"/a", b"/a/b/c", b"/...", b"/.hidden", b"/a-b_c.1"] {
        let mut t = simple_table();
        t.verb_dirs = vec![good_vd.to_vec(), good_vd.to_vec()]; // duplicates allowed
        assert_eq!(status_of(&t, &[]), STATUS_OK, "vd {:?}", good_vd);
    }
    for bad_vd in [
        b"".as_slice(),
        b"a",
        b"a/b",
        b"//",
        b"/a/",
        b"/a//b",
        b"/.",
        b"/..",
        b"/a/./b",
        b"/a/../b",
        b"/a b",
        b"/a\x1f",
        b"/a\x7f",
        b"/a\x80",
    ] {
        let mut t = simple_table();
        t.verb_dirs = vec![bad_vd.to_vec()];
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE, "bad vd {:?}", bad_vd);
    }

    // Rule 2: node path words
    for bad_pw in [
        b"".as_slice(),
        b"-a",
        b"-",
        b"a/b",
        b"a=b",
        b"a b",
        b"a\x00",
        b"a\x7f",
        b"a\xff",
    ] {
        let t = TableSpec {
            verb_dirs: vec![],
            nodes: vec![NodeSpec::leaf(&[bad_pw])],
        };
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE, "bad pw {:?}", bad_pw);
    }
    // Allowed: internal '-', '.', '_'
    let t_ok = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"my-cmd_1.0"])],
    };
    assert_eq!(status_of(&t_ok, &[]), STATUS_OK);

    // Rule 3: duplicate node path, duplicate option on same node
    let t_dup_node = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"a", b"b"]), NodeSpec::leaf(&[b"a", b"b"])],
    };
    assert_eq!(status_of(&t_dup_node, &[]), STATUS_BAD_TABLE);

    let mut t_dup_opt = simple_table();
    t_dup_opt.nodes[0].options = vec![OptSpec::none(b"-a"), OptSpec::none(b"-a")];
    assert_eq!(status_of(&t_dup_opt, &[]), STATUS_BAD_TABLE);

    // Same option on DIFFERENT nodes is allowed
    let t_same_opt_diff_nodes = TableSpec {
        verb_dirs: vec![],
        nodes: vec![
            NodeSpec::leaf(&[b"a"]).options(vec![OptSpec::none(b"-a")]),
            NodeSpec::leaf(&[b"b"]).options(vec![OptSpec::none(b"-a")]),
        ],
    };
    assert_eq!(status_of(&t_same_opt_diff_nodes, &[]), STATUS_OK);

    // Rule 4: option name spelling
    for good_normal in [b"-a".as_slice(), b"-Z", b"-0", b"--a", b"--.a", b"--_a", b"--a-b.c_9"] {
        let mut t = simple_table();
        t.nodes[0].options = vec![OptSpec::none(good_normal)];
        assert_eq!(status_of(&t, &[]), STATUS_OK, "opt {:?}", good_normal);
    }
    for bad_normal in [
        b"".as_slice(),
        b"a",
        b"-",
        b"--",
        b"---a",
        b"-_",
        b"-.",
        b"-ab",
        b"--a=b",
        b"--a/b",
        b"--a b",
    ] {
        let mut t = simple_table();
        t.nodes[0].options = vec![OptSpec::none(bad_normal)];
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE, "bad opt {:?}", bad_normal);
    }
    // WORD_STYLE option names
    let mut ws63 = vec![b'-'];
    ws63.extend(std::iter::repeat_n(b'a', 62));
    let mut ws64 = vec![b'-'];
    ws64.extend(std::iter::repeat_n(b'a', 63)); // 63 bytes after '-': fits limit 64, fails Rule 4!
    for good_ws in [b"-a".as_slice(), b"-ab", b"-0_a.b-c", b"--long", ws63.as_slice()] {
        let mut t = simple_table();
        t.nodes[0].flags = NF_WORD_STYLE;
        t.nodes[0].options = vec![OptSpec::none(good_ws)];
        assert_eq!(status_of(&t, &[]), STATUS_OK, "ws opt {:?}", good_ws);
    }
    for bad_ws in [b"-_a".as_slice(), b"-.a", b"---a", b"--", b"-", ws64.as_slice()] {
        let mut t = simple_table();
        t.nodes[0].flags = NF_WORD_STYLE;
        t.nodes[0].options = vec![OptSpec::none(bad_ws)];
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE, "bad ws opt {:?}", bad_ws);
    }

    // Rule 5: LEAF constraints
    let mut t = simple_table();
    t.nodes[0].min = 2;
    t.nodes[0].max = 1;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT)];
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);

    let mut t = simple_table();
    t.nodes[0].max = 513;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT)];
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);

    let mut t = simple_table();
    t.nodes[0].max = 512;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT)];
    assert_eq!(status_of(&t, &[]), STATUS_OK);

    let mut t = simple_table();
    t.nodes[0].max = 1; // no slots
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);

    let mut t = simple_table();
    t.nodes[0].max = 0;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT)]; // slots with max=0
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);

    // FILLS_FIRST with 1 slot -> BAD_TABLE; with 2 slots -> OK
    let mut t = simple_table();
    t.nodes[0].max = 2;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT)];
    t.nodes[0].options = vec![OptSpec::none(b"-f").flags(OF_FILLS_FIRST)];
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
    t.nodes[0].slots.push(ArgSpec::new(ARG_PATH));
    assert_eq!(status_of(&t, &[]), STATUS_OK);

    // Rule 6: GROUP constraints
    let mut t = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::group(&[b"g"]).flags(0xFF)], // all leaf flags allowed on GROUP!
    };
    assert_eq!(status_of(&t, &[]), STATUS_OK);
    t.nodes[0].min = 1;
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
    t.nodes[0].min = 0;
    t.nodes[0].max = 1;
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
    t.nodes[0].max = 0;
    t.nodes[0].slots = vec![ArgSpec::new(ARG_TEXT)];
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
    t.nodes[0].slots.clear();
    t.nodes[0].options = vec![OptSpec::none(b"-f").flags(OF_FILLS_FIRST)];
    assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);

    // Rule 7: Arg constraints
    for non_path in [ARG_NUMBER, ARG_WORD, ARG_HOST, ARG_URL, ARG_TEXT] {
        let mut t = simple_table();
        t.nodes[0].max = 1;
        t.nodes[0].slots = vec![ArgSpec::new(non_path).target()];
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
    }
    for non_word_url in [ARG_PATH, ARG_NUMBER, ARG_HOST, ARG_TEXT] {
        let mut t = simple_table();
        t.nodes[0].max = 1;
        t.nodes[0].slots = vec![ArgSpec::new(non_word_url).words(&[b"a"])];
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
    }
    for word_or_url in [ARG_WORD, ARG_URL] {
        // Empty words list is allowed
        let mut t = simple_table();
        t.nodes[0].max = 1;
        t.nodes[0].slots = vec![ArgSpec::new(word_or_url)];
        assert_eq!(status_of(&t, &[]), STATUS_OK);
        // Empty string inside words is BAD_TABLE
        t.nodes[0].slots = vec![ArgSpec::new(word_or_url).words(&[b"ok", b""])];
        assert_eq!(status_of(&t, &[]), STATUS_BAD_TABLE);
        // Also on option arg
        let mut t2 = simple_table();
        t2.nodes[0].options = vec![OptSpec::with_arg(
            b"-w",
            MODE_SEPARATE,
            ArgSpec::new(word_or_url).words(&[b""]),
        )];
        assert_eq!(status_of(&t2, &[]), STATUS_BAD_TABLE);
    }
    // Orphan node (unreachable) still checked by Rule 7!
    let t_orphan = TableSpec {
        verb_dirs: vec![],
        nodes: vec![
            NodeSpec::leaf(&[b"ok"]),
            NodeSpec::leaf(&[b"missing", b"child"])
                .range(0, 1)
                .slots(vec![ArgSpec::new(ARG_TEXT).target()]),
        ],
    };
    assert_eq!(status_of(&t_orphan, &[]), STATUS_BAD_TABLE);
}

#[test]
fn test_arg_kinds_boundaries_and_non_utf8() {
    let t = TableSpec {
        verb_dirs: vec![],
        nodes: vec![
            NodeSpec::leaf(&[b"num"])
                .flags(NF_DASHDASH)
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_NUMBER)]),
            NodeSpec::leaf(&[b"host"])
                .flags(NF_DASHDASH)
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_HOST)]),
            NodeSpec::leaf(&[b"url"])
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_URL).words(&[b"http", b"https", b"a+b"])]),
            NodeSpec::leaf(&[b"raw"])
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_WORD).words(&[b"\xff\x00\xfe"])]),
            NodeSpec::leaf(&[b"path"])
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_PATH).seps(b"\xff")]),
        ],
    };

    // NUMBER: 1..18 digits with optional +/-
    for good in [
        b"0".as_slice(),
        b"+0",
        b"-0",
        b"123456789012345678",
        b"+123456789012345678",
        b"-123456789012345678",
    ] {
        let e = eval_one(&t, 0, &[b"num", b"--", good]);
        assert_eq!(e.code, CODE_UNDERSTOOD, "num {:?}", good);
    }
    for bad in [
        b"".as_slice(),
        b"+",
        b"-",
        b"1234567890123456789",
        b"+1234567890123456789",
        b"-1234567890123456789",
        b" 1",
        b"1 ",
        b"--1",
        b"1a",
    ] {
        let e = eval_one(&t, 0, &[b"num", b"--", bad]);
        assert_eq!(e.code, CODE_BAD_ARGUMENT, "bad num {:?}", bad);
        assert_eq!(e.word, 2);
    }

    // HOST: 1..253 bytes, leading alnum or ':'
    let h253 = vec![b'a'; 253];
    let h254 = vec![b'a'; 254];
    for good in [b"a".as_slice(), b"0", b":", b"::1", b"a_b-c.d:80", &h253] {
        let e = eval_one(&t, 0, &[b"host", b"--", good]);
        assert_eq!(e.code, CODE_UNDERSTOOD, "host len {}", good.len());
    }
    for bad in [b"".as_slice(), b".a", b"_a", b"-a", b"a/b", b"a b", &h254] {
        let e = eval_one(&t, 0, &[b"host", b"--", bad]);
        assert_eq!(e.code, CODE_BAD_ARGUMENT, "bad host {:?}", bad);
    }

    // URL: split at first ://, ascii-lower scheme, non-empty rest, 0x21..0x7E minus {}[]\
    for good in [
        b"http://x".as_slice(),
        b"HtTpS://a://b",
        b"A+B://x?y=1&z=2",
    ] {
        assert_eq!(eval_one(&t, 0, &[b"url", good]).code, CODE_UNDERSTOOD);
    }
    for bad in [
        b"http://".as_slice(),
        b"://x",
        b"ftp://x",
        b"http://a b",
        b"http://a{b",
        b"http://a}b",
        b"http://a[b",
        b"http://a]b",
        b"http://a\\b",
        b"http://a\x7fb",
        b"http://a\x80b",
    ] {
        assert_eq!(eval_one(&t, 0, &[b"url", bad]).code, CODE_BAD_ARGUMENT);
    }

    // Non-UTF-8 bytes in WORD and PATH with non-UTF-8 sep
    assert_eq!(eval_one(&t, 0, &[b"raw", b"\xff\x00\xfe"]).code, CODE_UNDERSTOOD);
    assert_eq!(eval_one(&t, 0, &[b"raw", b"\xff\x00"]).code, CODE_BAD_ARGUMENT);

    let e = eval_one(&t, 0, &[b"path", b"a\xffb\xff"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 1, offset: 0, flags: 0 },
            PathHit { word: 1, offset: 2, flags: 0 },
        ]
    );
}

#[test]
fn test_deep_chains_propagation_and_word_order_effects() {
    // 4-level chain: [g1] -> [g1, g2] -> [g1, g2, g3] -> [g1, g2, g3, leaf]
    let t = TableSpec {
        verb_dirs: vec![],
        nodes: vec![
            NodeSpec::group(&[b"g1"])
                .flags(NF_WORD_STYLE | NF_STDIN | NF_DASHDASH | NF_PIPE_STDIN)
                .options(vec![
                    OptSpec::with_arg(b"-cfg", MODE_SEPARATE, ArgSpec::new(ARG_PATH)),
                    OptSpec::none(b"-sel").flags(OF_SELECTOR),
                    OptSpec::none(b"-fol").flags(OF_FOLLOWS),
                    OptSpec::none(b"-forb").effect(3),
                    OptSpec::none(b"-rev").effect(1),
                ]),
            NodeSpec::group(&[b"g1", b"g2"])
                .flags(NF_NEEDS_SELECTOR | NF_RECURSES)
                .effect(0)
                .options(vec![OptSpec::none(b"-x").flags(OF_SENDS)]),
            NodeSpec::group(&[b"g1", b"g2", b"g3"]).effect(2),
            NodeSpec::leaf(&[b"g1", b"g2", b"g3", b"leaf"])
                .range(0, 2)
                .slots(vec![ArgSpec::new(ARG_PATH).target().seps(b":")])
                .options(vec![OptSpec::none(b"--bad").effect(3)]),
            // Depth-4 group (cannot have children)
            NodeSpec::group(&[b"g1", b"g2", b"g3", b"dead"]),
        ],
    };

    // Depth-4 group: MISSING_SUBCOMMAND and UNKNOWN_SUBCOMMAND
    assert_eq!(
        eval_one(&t, 0, &[b"g1", b"g2", b"g3", b"dead"]).code,
        CODE_MISSING_SUBCOMMAND
    );
    let e = eval_one(&t, 0, &[b"g1", b"g2", b"g3", b"dead", b"sub"]);
    assert_eq!(e.code, CODE_UNKNOWN_SUBCOMMAND);
    assert_eq!(e.word, 4);

    // STDIN on g1 allows `-` on g1's `-cfg`, but does NOT propagate to `leaf`!
    let e = eval_one(&t, 0, &[b"g1", b"-cfg", b"-", b"-sel", b"g2", b"g3", b"leaf", b"-"]);
    assert_eq!(e.code, CODE_BAD_ARGUMENT);
    assert_eq!(e.word, 7);

    // PIPE_STDIN on g1 does NOT propagate to `leaf`!
    let e = eval_one(&t, 1, &[b"g1", b"-sel", b"g2", b"g3", b"leaf"]);
    assert_eq!(e.code, CODE_NO_TARGET);

    // SELECTOR on g1 satisfies NEEDS_SELECTOR on g2; effect 2 on g3 propagates!
    // TARGET PATH with sep `:` -> ONLY first candidate gets PF_RECURSIVE!
    let e = eval_one(&t, 0, &[b"g1", b"-cfg", b"/p", b"-sel", b"g2", b"g3", b"leaf", b"dir:sub"]);
    assert_eq!(e.class, CLASS_IRREVERSIBLE);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 2, offset: 0, flags: 0 },
            PathHit { word: 7, offset: 0, flags: PF_RECURSIVE },
            PathHit { word: 7, offset: 4, flags: 0 },
        ]
    );

    // FOLLOWS on g1 triggers FOLLOWS_LINKS because g2 has RECURSES!
    let e = eval_one(&t, 0, &[b"g1", b"-sel", b"-fol", b"g2", b"g3", b"leaf", b"dir"]);
    assert_eq!(e.code, CODE_FOLLOWS_LINKS);

    // SENDS on g2 option triggers SENDS_AFTER_PIPE at pos=1
    let e = eval_one(&t, 1, &[b"g1", b"-sel", b"g2", b"-x", b"g3", b"leaf", b"dir"]);
    assert_eq!(e.code, CODE_SENDS_AFTER_PIPE);

    // FORBIDDEN_EFFECT picks FIRST word in word order (-forb at word 1 beats --bad at word 5)
    let e = eval_one(&t, 0, &[b"g1", b"-forb", b"g2", b"g3", b"leaf", b"--bad"]);
    assert_eq!(e.class, CLASS_FORBIDDEN);
    assert_eq!(e.code, CODE_FORBIDDEN_EFFECT);
    assert_eq!(e.word, 1);

    // Without -forb, --bad at word 4 is picked
    let e = eval_one(&t, 0, &[b"g1", b"g2", b"g3", b"leaf", b"--bad"]);
    assert_eq!(e.class, CLASS_FORBIDDEN);
    assert_eq!(e.code, CODE_FORBIDDEN_EFFECT);
    assert_eq!(e.word, 4);
}

#[test]
fn test_section_5_check_precedence_and_seps_and_slots() {
    // Check exact Section 5 order: Effect (1) > Selector (2) > Sending (3) > Walks (4: Follows > NoTarget)
    let t = TableSpec {
        verb_dirs: vec![b"/".to_vec(), b"/bin".to_vec()],
        nodes: vec![
            NodeSpec::leaf(&[b"all"])
                .flags(NF_NEEDS_SELECTOR | NF_SENDS | NF_RECURSES | NF_STDIN | NF_PIPE_STDIN)
                .range(0, 5)
                .slots(vec![
                    ArgSpec::new(ARG_NUMBER),
                    ArgSpec::new(ARG_WORD).words(&[b"ok"]),
                    ArgSpec::new(ARG_PATH).target().seps(b"@@"), // duplicate sep byte!
                ])
                .options(vec![
                    OptSpec::none(b"-s").flags(OF_SELECTOR),
                    OptSpec::none(b"-f").flags(OF_FOLLOWS),
                    OptSpec::none(b"-b").effect(3),
                    OptSpec::none(b"-r").effect(1),
                    OptSpec::none(b"-i").effect(2),
                    OptSpec::with_arg(b"-a", MODE_ATTACHED, ArgSpec::new(ARG_TEXT)),
                    OptSpec::with_arg(b"-o", MODE_OPTIONAL, ArgSpec::new(ARG_PATH)),
                ]),
            NodeSpec::leaf(&[b"gverb"]).effect(3),
        ],
    };

    // Verb dir `/` + `/` alone -> UNKNOWN_VERB at 0
    let e = eval_one(&t, 0, &[b"/"]);
    assert_eq!(e.code, CODE_UNKNOWN_VERB);
    assert_eq!(e.word, 0);

    // Verb dir `/` + `/all` works
    let e = eval_one(&t, 0, &[b"/all", b"-s", b"1", b"ok", b"p@q"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    // Duplicate `@` in seps must emit only ONE candidate at offset 2, NOT two!
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 4, offset: 0, flags: PF_RECURSIVE },
            PathHit { word: 4, offset: 2, flags: 0 },
        ]
    );

    // Section 5 precedence:
    // Effect > Selector > Sends > Follows > NoTarget
    assert_eq!(eval_one(&t, 1, &[b"all", b"-b", b"-f"]).code, CODE_FORBIDDEN_EFFECT);
    assert_eq!(eval_one(&t, 1, &[b"all", b"-f"]).code, CODE_SELECTOR_MISSING);
    assert_eq!(eval_one(&t, 1, &[b"all", b"-s", b"-f"]).code, CODE_SENDS_AFTER_PIPE);
    // At pos=0 (no pipe), Sends passes -> Follows beats NoTarget!
    assert_eq!(eval_one(&t, 0, &[b"all", b"-s", b"-f"]).code, CODE_FOLLOWS_LINKS);
    assert_eq!(eval_one(&t, 0, &[b"all", b"-s"]).code, CODE_NO_TARGET);

    // Verb node itself with effect 3 reports word 0
    let e = eval_one(&t, 0, &[b"gverb"]);
    assert_eq!(e.code, CODE_FORBIDDEN_EFFECT);
    assert_eq!(e.word, 0);

    // Last slot repeats for operand 2, 3, 4 (all get TARGET + RECURSIVE)
    let e = eval_one(&t, 0, &[b"all", b"-s", b"-r", b"-i", b"1", b"ok", b"p1", b"p2", b"p3"]);
    assert_eq!(e.class, CLASS_IRREVERSIBLE);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 6, offset: 0, flags: PF_RECURSIVE },
            PathHit { word: 7, offset: 0, flags: PF_RECURSIVE },
            PathHit { word: 8, offset: 0, flags: PF_RECURSIVE },
        ]
    );

    // PIPE_STDIN with target `-` (not a target!) and pos=1 bypasses FOLLOWS_LINKS + NO_TARGET
    let mut t_no_send = t.clone();
    t_no_send.nodes[0].flags &= !NF_SENDS;
    let e = eval_one(&t_no_send, 1, &[b"all", b"-s", b"-f", b"1", b"ok", b"-"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert!(e.paths.is_empty());

    // ATTACHED empty `=` on TEXT is ok; OPTIONAL empty `=` on PATH is BAD_ARGUMENT
    let mut t_long = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"z"]).options(vec![
            OptSpec::with_arg(b"--at", MODE_ATTACHED, ArgSpec::new(ARG_TEXT)),
            OptSpec::with_arg(b"--op", MODE_OPTIONAL, ArgSpec::new(ARG_PATH)),
        ])],
    };
    assert_eq!(eval_one(&t_long, 0, &[b"z", b"--at="]).code, CODE_UNDERSTOOD);
    assert_eq!(eval_one(&t_long, 0, &[b"z", b"--op="]).code, CODE_BAD_ARGUMENT);
    assert_eq!(eval_one(&t_long, 0, &[b"z", b"--op"]).code, CODE_UNDERSTOOD);
    t_long.nodes.clear();
}

#[test]
fn test_option_modes_cluster_repeat_and_target_option() {
    let t = TableSpec {
        verb_dirs: vec![],
        nodes: vec![NodeSpec::leaf(&[b"m"])
            .flags(NF_RECURSES | NF_STDIN | NF_INTERLEAVE)
            .range(0, 1)
            .slots(vec![ArgSpec::new(ARG_TEXT), ArgSpec::new(ARG_PATH)])
            .options(vec![
                OptSpec::none(b"-a"),
                OptSpec::with_arg(b"-o", MODE_OPTIONAL, ArgSpec::new(ARG_TEXT)),
                OptSpec::with_arg(b"-t", MODE_ATTACHED, ArgSpec::new(ARG_PATH).target().seps(b",")),
                OptSpec::with_arg(b"-f", MODE_EITHER, ArgSpec::new(ARG_TEXT))
                    .flags(OF_FILLS_FIRST | OF_REPEATABLE),
                OptSpec::none(b"--flag"),
            ])],
    };

    // Cluster with OPTIONAL: empty rest ok, non-empty rest attached, `=` -> VALUE_FORM
    let e = eval_one(&t, 0, &[b"m", b"-ao", b"-t/dir,sub"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 2, offset: 2, flags: PF_RECURSIVE },
            PathHit { word: 2, offset: 7, flags: 0 },
        ]
    );
    assert_eq!(eval_one(&t, 0, &[b"m", b"-aoval", b"-t/d"]).code, CODE_UNDERSTOOD);
    assert_eq!(eval_one(&t, 0, &[b"m", b"-ao=val", b"-t/d"]).code, CODE_VALUE_FORM);

    // Cluster with ATTACHED: empty rest -> MISSING_VALUE, `=` -> VALUE_FORM
    assert_eq!(eval_one(&t, 0, &[b"m", b"-at"]).code, CODE_MISSING_VALUE);
    assert_eq!(eval_one(&t, 0, &[b"m", b"-at=x"]).code, CODE_VALUE_FORM);

    // Cluster with non-ASCII unknown byte reports exact byte in detail
    let e = eval_one(&t, 0, &[b"m", b"-a\xff"]);
    assert_eq!(e.code, CODE_UNKNOWN_OPTION);
    assert_eq!(e.detail, 0xFF);
    assert_eq!(e.word, 1);

    // Repeated option checked BEFORE UNEXPECTED_VALUE
    let e = eval_one(&t, 0, &[b"m", b"--flag", b"--flag=1"]);
    assert_eq!(e.code, CODE_REPEATED_OPTION);
    assert_eq!(e.word, 2);

    // FILLS_FIRST with max=1: 1 operand overflows to TOO_MANY_OPERANDS at operand 0 (word 3)
    let e = eval_one(&t, 0, &[b"m", b"-f", b"p", b"extra"]);
    assert_eq!(e.code, CODE_TOO_MANY_OPERANDS);
    assert_eq!(e.word, 3);

    // Target option with `-` is NOT a target -> NO_TARGET
    let e = eval_one(&t, 0, &[b"m", b"-t-"]);
    assert_eq!(e.code, CODE_NO_TARGET);
}

#[test]
fn test_operand_check_precedence_and_candidate_limit_vs_forbidden() {
    let t = TableSpec {
        verb_dirs: vec![],
        nodes: vec![
            NodeSpec::leaf(&[b"op"])
                .range(2, 2)
                .slots(vec![ArgSpec::new(ARG_NUMBER)]),
            NodeSpec::leaf(&[b"forb"])
                .effect(3)
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_TEXT).seps(b"@")]),
        ],
    };

    // TOO_FEW_OPERANDS beats BAD_ARGUMENT
    let e = eval_one(&t, 0, &[b"op", b"notanumber"]);
    assert_eq!(e.code, CODE_TOO_FEW_OPERANDS);
    assert_eq!(e.word, WORD_NONE);

    // TOO_MANY_OPERANDS beats BAD_ARGUMENT (offender is operand #2 = word 3)
    let e = eval_one(&t, 0, &[b"op", b"bad1", b"bad2", b"extra"]);
    assert_eq!(e.code, CODE_TOO_MANY_OPERANDS);
    assert_eq!(e.word, 3);

    // CANDIDATE_LIMIT (Section 4.5) beats FORBIDDEN_EFFECT (Section 5.1)
    let mut w65 = vec![b'@'; 65];
    w65.push(b'x');
    let e = eval_one(&t, 0, &[b"forb", &w65]);
    assert_eq!(e.class, CLASS_UNKNOWN);
    assert_eq!(e.code, CODE_CANDIDATE_LIMIT);

    // 64 candidates proceeds to Section 5 -> FORBIDDEN_EFFECT at word 0
    let mut w64 = vec![b'@'; 64];
    w64.push(b'x');
    let e = eval_one(&t, 0, &[b"forb", &w64]);
    assert_eq!(e.class, CLASS_FORBIDDEN);
    assert_eq!(e.code, CODE_FORBIDDEN_EFFECT);
    assert_eq!(e.word, 0);
}

#[test]
fn test_subtle_mutation_killers() {
    // 1. Cluster with PATH attached at j > 1, SEPARATE at j > 1, repeat inside cluster
    let t = TableSpec {
        verb_dirs: vec![b"/!".to_vec(), b"/~".to_vec()],
        nodes: vec![
            NodeSpec::leaf(&[b"c"])
                .flags(NF_DASHDASH | NF_STDIN | NF_INTERLEAVE)
                .range(0, 5)
                .slots(vec![ArgSpec::new(ARG_PATH)])
                .options(vec![
                    OptSpec::none(b"-a"),
                    OptSpec::none(b"-b").flags(OF_REPEATABLE),
                    OptSpec::with_arg(b"-f", MODE_EITHER, ArgSpec::new(ARG_PATH)),
                    OptSpec::with_arg(b"-x", MODE_SEPARATE, ArgSpec::new(ARG_TEXT)),
                    OptSpec::with_arg(b"-p", MODE_SEPARATE, ArgSpec::new(ARG_PATH)),
                    OptSpec::with_arg(b"--h", MODE_EITHER, ArgSpec::new(ARG_TEXT).seps(b"=")),
                ]),
            NodeSpec::leaf(&[b"ws"])
                .flags(NF_WORD_STYLE | NF_RECURSES | NF_PIPE_STDIN)
                .range(0, 2)
                .slots(vec![ArgSpec::new(ARG_PATH).target()])
                .options(vec![
                    OptSpec::with_arg(b"-from", MODE_ATTACHED, ArgSpec::new(ARG_PATH)),
                    OptSpec::with_arg(b"--from", MODE_ATTACHED, ArgSpec::new(ARG_PATH)),
                    OptSpec::none(b"-a"),
                ]),
            NodeSpec::group(&[b"gp"])
                .effect(1)
                .flags(NF_SENDS | NF_NEEDS_SELECTOR)
                .options(vec![OptSpec::with_arg(
                    b"-C",
                    MODE_SEPARATE,
                    ArgSpec::new(ARG_PATH),
                )]),
            NodeSpec::leaf(&[b"gp", b"go"])
                .flags(NF_RECURSES | NF_PIPE_STDIN)
                .range(0, 1)
                .slots(vec![ArgSpec::new(ARG_PATH).target()])
                .options(vec![OptSpec::none(b"--sel").flags(OF_SELECTOR)]),
        ],
    };

    // Verb dir boundary chars 0x21 ('!') and 0x7E ('~')
    assert_eq!(eval_one(&t, 0, &[b"/!/c"]).code, CODE_UNDERSTOOD);
    assert_eq!(eval_one(&t, 0, &[b"/~/c"]).code, CODE_UNDERSTOOD);

    // Cluster `-af/tmp/x` -> offset MUST be 3 (j + 1)
    let e = eval_one(&t, 0, &[b"c", b"-af/tmp/x"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(e.paths, vec![PathHit { word: 1, offset: 3, flags: 0 }]);

    // Cluster with SEPARATE option at j > 1
    assert_eq!(eval_one(&t, 0, &[b"c", b"-ax", b"val"]).code, CODE_UNDERSTOOD);
    assert_eq!(eval_one(&t, 0, &[b"c", b"-axv"]).code, CODE_VALUE_FORM);
    assert_eq!(eval_one(&t, 0, &[b"c", b"-ax"]).code, CODE_MISSING_VALUE);
    let e = eval_one(&t, 0, &[b"c", b"-ax", b"-b"]);
    assert_eq!(e.code, CODE_OPTION_LIKE_VALUE);
    assert_eq!(e.word, 2);

    // Separate value `--` is OPTION_LIKE_VALUE even when DASHDASH is set
    let e = eval_one(&t, 0, &[b"c", b"-x", b"--"]);
    assert_eq!(e.code, CODE_OPTION_LIKE_VALUE);
    assert_eq!(e.word, 2);

    // Separate value `-` is NOT OPTION_LIKE_VALUE (TEXT accepts it, PATH+STDIN accepts with no path)
    assert_eq!(eval_one(&t, 0, &[b"c", b"-x", b"-"]).code, CODE_UNDERSTOOD);
    let e = eval_one(&t, 0, &[b"c", b"-p", b"-"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert!(e.paths.is_empty());

    // Cluster repeats: `-aba` fails, `-bab` succeeds
    assert_eq!(eval_one(&t, 0, &[b"c", b"-aba"]).code, CODE_REPEATED_OPTION);
    assert_eq!(eval_one(&t, 0, &[b"c", b"-bab"]).code, CODE_UNDERSTOOD);

    // Multiple `=` in long option value with `=` as sep: `--h=a=b=c` -> offsets 4+1+1=6, 4+3+1=8
    let e = eval_one(&t, 0, &[b"c", b"--h=a=b=c"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 1, offset: 6, flags: 0 },
            PathHit { word: 1, offset: 8, flags: 0 },
        ]
    );

    // WORD_STYLE with both `-from=` and `--from=` and `-a=1` -> UNEXPECTED_VALUE (not UNKNOWN_OPTION!)
    let e = eval_one(&t, 1, &[b"ws", b"-from=/x", b"--from=/y"]);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    // PIPE_STDIN bypass preserves non-target option paths with flags=0!
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 1, offset: 6, flags: 0 },
            PathHit { word: 2, offset: 7, flags: 0 },
        ]
    );
    let e = eval_one(&t, 1, &[b"ws", b"-a=1"]);
    assert_eq!(e.code, CODE_UNEXPECTED_VALUE);
    assert_eq!(e.detail, 0);

    // GROUP effect=1, SENDS, NEEDS_SELECTOR satisfied by LEAF option `--sel`
    let e = eval_one(&t, 0, &[b"gp", b"-C", b"/cfg", b"go", b"--sel", b"/tgt"]);
    assert_eq!(e.class, CLASS_REVERSIBLE);
    assert_eq!(e.code, CODE_UNDERSTOOD);
    assert_eq!(
        e.paths,
        vec![
            PathHit { word: 2, offset: 0, flags: 0 },
            PathHit { word: 5, offset: 0, flags: PF_RECURSIVE },
        ]
    );
    // Same at pos=1 hits SENDS_AFTER_PIPE from GROUP
    assert_eq!(
        eval_one(&t, 1, &[b"gp", b"go", b"--sel", b"/tgt"]).code,
        CODE_SENDS_AFTER_PIPE
    );

    // Total arg words limit 2048 vs 2049 when 2049th word is in an OPTION arg
    let ws64: Vec<Vec<u8>> = (0..64).map(|i| format!("w{i}").into_bytes()).collect();
    let mut a64 = ArgSpec::new(ARG_WORD);
    a64.words = ws64;
    let mut t_words = TableSpec {
        verb_dirs: vec![],
        nodes: (0..32)
            .map(|i| {
                NodeSpec::leaf(&[format!("n{i}").as_bytes()])
                    .range(0, 1)
                    .slots(vec![a64.clone()])
            })
            .collect(),
    };
    assert_eq!(status_of(&t_words, &[]), STATUS_OK);
    t_words.nodes[0].options.push(OptSpec::with_arg(
        b"-w",
        MODE_SEPARATE,
        ArgSpec::new(ARG_WORD).words(&[b"overflow"]),
    ));
    assert_eq!(status_of(&t_words, &[]), STATUS_LIMIT_EXCEEDED);

    // MALFORMED inside option arg AFTER limit_exceeded was triggered -> MALFORMED wins!
    let mut t_prec = simple_table();
    t_prec.verb_dirs = vec![b"/a".to_vec(); 9];
    t_prec.nodes[0].options.push(OptSpec::with_arg(
        b"-a",
        MODE_SEPARATE,
        ArgSpec::new(0), // malformed arg kind
    ));
    assert_eq!(status_of(&t_prec, &[]), STATUS_MALFORMED);
}
