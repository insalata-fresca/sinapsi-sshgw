//! Both sides of every number and every byte set in the specification, with the wanted answers
//! written by hand.
mod common;

use common::model::*;

const OK: u8 = 0;
const MALFORMED: u8 = 1;
const LIMIT_EXCEEDED: u8 = 3;
const BAD_TABLE: u8 = 4;

fn text(text: &str) -> Text {
    text.as_bytes().to_vec()
}

fn texts(words: &[&str]) -> Vec<Text> {
    words.iter().map(|word| text(word)).collect()
}

fn leaf(name: &str) -> Node {
    Node { path: texts(&[name]), ..Node::default() }
}

fn arg(kind: u8) -> Arg {
    Arg { kind, ..Arg::default() }
}

fn option(name: &str) -> Opt {
    Opt { name: text(name), ..Opt::default() }
}

fn request(nodes: Vec<Node>, stage: &[&str]) -> Request {
    Request { table: Table { verb_dirs: vec![], nodes }, stages: vec![texts(stage)] }
}

fn status(request: &Request) -> u8 {
    let response = commands::respond(&request.encode());
    assert!(response[0] == OK || response.len() == 1);
    response[0]
}

/// The status of a table with this one node and a stage that always works.
fn node_status(node: Node) -> u8 {
    status(&request(vec![node], &["other"]))
}

fn only(nodes: Vec<Node>, stage: &[&str]) -> Entry {
    request(nodes, stage).answer().remove(0)
}

fn refused(code: &'static str, detail: u8, word: u16) -> Entry {
    Entry { class: 4, code, detail, word, paths: vec![] }
}

fn understood(paths: &[(u16, u16, u8)]) -> Entry {
    Entry { class: 0, code: "UNDERSTOOD", detail: 0, word: NO_WORD, paths: paths.to_vec() }
}

// ---- 7.4 ----

fn limit(at_limit: impl Fn(usize) -> Request, limit: usize) {
    assert_eq!(status(&at_limit(limit)), OK, "{limit}");
    assert_eq!(status(&at_limit(limit + 1)), LIMIT_EXCEEDED, "{limit} + 1");
}

fn with_table(change: impl Fn(&mut Table)) -> Request {
    let mut request = request(vec![leaf("v")], &["v"]);
    change(&mut request.table);
    request
}

fn long(size: usize) -> Text {
    vec![b'x'; size]
}

fn word_arg(count: usize) -> Arg {
    Arg { words: vec![text("w"); count], ..arg(WORD) }
}

#[test]
fn limits_of_the_table() {
    let dirs = |count| with_table(|t| t.verb_dirs = vec![text("/d"); count]);
    limit(dirs, 8);
    let dir = |size| with_table(|t| t.verb_dirs = vec![[text("/"), long(size - 1)].concat()]);
    limit(dir, 256);
    let leaves = |count: usize| (0..count).map(|n| leaf(&n.to_string())).collect::<Vec<_>>();
    limit(|count| with_table(|t| t.nodes = leaves(count)), 512);
    limit(|count| with_table(|t| t.nodes[0].path = texts(&vec!["p"; count])), 4);
    limit(|size| with_table(|t| t.nodes[0].path = vec![long(size)]), 64);
    let options = |count: usize| (0..count).map(|n| option(&format!("--{n}"))).collect::<Vec<_>>();
    limit(|count| with_table(|t| t.nodes[0].options = options(count)), 128);
    let all_options = |count: usize| {
        with_table(|t| {
            t.nodes = leaves(33);
            for (n, node) in t.nodes.iter_mut().enumerate() {
                node.options = options(count.saturating_sub(n * 128).min(128));
            }
        })
    };
    limit(all_options, 4096);
    let name = |size| {
        with_table(|t| t.nodes[0].options = vec![Opt { name: long(size), ..Opt::default() }])
    };
    assert_eq!(status(&name(64)), BAD_TABLE);
    assert_eq!(status(&name(65)), LIMIT_EXCEEDED);
    let slots = |slots: Vec<Arg>| {
        with_table(|t| t.nodes[0] = Node { max: 1, slots: slots.clone(), ..leaf("v") })
    };
    limit(|count| slots(vec![arg(TEXT); count]), 4);
    limit(|size| slots(vec![Arg { seps: long(size), ..arg(TEXT) }]), 4);
    limit(|size| slots(vec![Arg { words: vec![long(size)], ..arg(WORD) }]), 64);
    limit(|count| slots(vec![word_arg(count)]), 64);
    // The limits of an `Arg` hold for options too.
    let of_option = |arg: Arg| {
        let option = Opt { mode: EITHER, arg, ..option("--o") };
        with_table(|t| t.nodes[0].options = vec![option.clone()])
    };
    limit(|size| of_option(Arg { seps: long(size), ..arg(TEXT) }), 4);
    limit(|size| of_option(Arg { words: vec![long(size)], ..arg(URL) }), 64);
    limit(|count| of_option(word_arg(count)), 64);
    // Half of the strings are in slots, the others in options.
    let all_words = |count: usize| {
        with_table(|t| {
            t.nodes = leaves(17);
            for (n, node) in t.nodes.iter_mut().enumerate() {
                let arg = word_arg(count.saturating_sub(n * 128).min(128) / 2);
                *node = Node { max: 1, slots: vec![arg.clone()], ..node.clone() };
                node.options = vec![Opt { mode: EITHER, arg, ..option("--o") }];
            }
            let extra = word_arg(count % 2);
            t.nodes[16].slots.push(extra);
        })
    };
    limit(all_words, 2048);
}

#[test]
fn limits_of_the_stages() {
    let with_stages = |stages: Vec<Vec<Text>>| Request { stages, ..with_table(|_| {}) };
    limit(|count| with_stages(vec![texts(&["v"]); count]), 16);
    limit(|count| with_stages(vec![vec![long(1); count - 200], vec![long(1); 200]]), 512);
    limit(|size| with_stages(vec![vec![long(size)]]), 4096);
    let bytes = |size| {
        let mut stages = vec![vec![long(4096)]; 5];
        stages.push(vec![long(4000), long(size - 5 * 4096 - 4000)]);
        with_stages(stages)
    };
    limit(bytes, 24_576);
}

#[test]
fn limits_come_before_the_table_and_after_the_bytes() {
    let mut request = with_table(|t| t.nodes[0].min = 1);
    assert_eq!(status(&request), BAD_TABLE);
    request.stages = vec![texts(&["v"]); 17];
    assert_eq!(status(&request), LIMIT_EXCEEDED);
    request.stages[16].clear();
    assert_eq!(status(&request), MALFORMED);
}

// ---- 7.3 ----

#[test]
fn values_out_of_range_are_malformed() {
    let check = |change: &dyn Fn(&mut Node, u8), last_good: u8| {
        for value in 0..=255 {
            let mut node = Node { max: 1, slots: vec![arg(PATH)], ..leaf("v") };
            node.options = vec![Opt { mode: EITHER, arg: arg(PATH), ..option("-o") }];
            change(&mut node, value);
            assert_eq!(node_status(node) == MALFORMED, value > last_good, "{value}");
        }
    };
    check(&|node, value| node.kind = value, 1);
    check(&|node, value| node.effect = value, 3);
    check(&|node, value| node.flags = value, 255);
    check(&|node, value| node.options[0].mode = value, 4);
    check(&|node, value| node.options[0].effect = value, 3);
    check(&|node, value| node.options[0].flags = value, 0x3F);
    check(&|node, value| node.slots[0].flags = value, 1);
    check(&|node, value| node.options[0].arg.flags = value, 1);
    check(&|node, value| node.slots[0].kind = value.max(1), 6);
    check(&|node, value| node.options[0].arg.kind = value.max(1), 6);
    assert_eq!(node_status(Node { slots: vec![arg(0)], ..leaf("v") }), MALFORMED);
    assert_eq!(node_status(Node { path: vec![], ..leaf("v") }), MALFORMED);
}

#[test]
fn a_body_that_is_cut_or_longer_is_malformed() {
    let mut request = request(common::notation::table().nodes, &["demo", "", "a"]);
    request.table.verb_dirs = texts(&["/a", "/b"]);
    let mut body = request.encode();
    for end in 1..body.len() {
        assert_eq!(commands::respond(&body[..end]), [MALFORMED], "{end}");
    }
    assert_eq!(commands::respond(&body)[0], OK);
    body.push(0);
    assert_eq!(commands::respond(&body), [MALFORMED]);
    for op in (0..=255).filter(|&op| op != 1) {
        body[0] = op;
        assert_eq!(commands::respond(&body), [2]);
        assert_eq!(commands::respond(&[op]), [2]);
    }
}

// ---- 3.2 ----

#[test]
fn verb_directories() {
    let status_of = |dir: &[u8]| status(&with_table(|t| t.verb_dirs = vec![dir.to_vec()]));
    for good in ["/", "/a", "/a/b", "/...", "/.a", "/a..", "/-", "/!~", "/a=b"] {
        assert_eq!(status_of(good.as_bytes()), OK, "{good}");
    }
    let bad = ["", "a", "a/b", "/a/", "//", "//a", "/a//b", "/.", "/..", "/./a", "/a/../b", "/a b"];
    for bad in bad {
        assert_eq!(status_of(bad.as_bytes()), BAD_TABLE, "{bad}");
    }
    for byte in 0..=255 {
        let good = (0x21..=0x7E).contains(&byte) && byte != b'/';
        assert_eq!(status_of(&[b'/', b'a', byte]) == OK, good, "{byte}");
    }
}

#[test]
fn words_of_a_node_path() {
    for byte in 0..=255 {
        let good = (0x21..=0x7E).contains(&byte) && byte != b'/' && byte != b'=';
        let node = |word: Text| Node { path: vec![text("v"), word], ..leaf("v") };
        assert_eq!(node_status(node(vec![b'a', byte])) == OK, good, "{byte}");
        assert_eq!(node_status(node(vec![byte])) == OK, good && byte != b'-', "{byte}");
    }
    assert_eq!(node_status(leaf("")), BAD_TABLE);
}

#[test]
fn option_names() {
    let name_status = |name: &[u8], flags| {
        let option = Opt { name: name.to_vec(), ..Opt::default() };
        node_status(Node { flags, options: vec![option], ..leaf("v") })
    };
    let x = |size| [text("-"), long(size)].concat();
    for flags in [0, WORD_STYLE, !WORD_STYLE] {
        let words = flags == WORD_STYLE;
        for byte in 0..=255u8 {
            let letter = byte.is_ascii_alphanumeric();
            let other = letter || b"._-".contains(&byte);
            assert_eq!(name_status(&[b'-', byte], flags) == OK, letter, "{byte}");
            assert_eq!(name_status(&[b'-', b'-', byte], flags) == OK, other && byte != b'-');
            assert_eq!(name_status(&[b'-', b'-', b'a', byte], flags) == OK, other);
            assert_eq!(name_status(&[b'-', b'a', byte], flags) == OK, other && words);
            assert_eq!(name_status(&[byte, b'a'], flags) == OK, byte == b'-');
        }
        for bad in ["", "-", "--", "---", "---a", "a", "ab"] {
            assert_eq!(name_status(bad.as_bytes(), flags), BAD_TABLE, "{bad}");
        }
        assert_eq!(name_status(&[b"-", &x(62)[..]].concat(), flags), OK);
        assert_eq!(name_status(&x(62), flags) == OK, words);
        assert_eq!(name_status(&x(63), flags), BAD_TABLE);
    }
}

#[test]
fn doubles() {
    let node = |path: &[&str]| Node { path: texts(path), ..leaf("") };
    let two = |a: &[&str], b: &[&str]| status(&request(vec![node(a), leaf("x"), node(b)], &["x"]));
    assert_eq!(two(&["a", "b"], &["a", "b"]), BAD_TABLE);
    assert_eq!(two(&["a", "b"], &["a"]), OK);
    assert_eq!(two(&["a", "b"], &["ab"]), OK);
    let options = |names: &[&str]| {
        node_status(Node { options: names.iter().map(|name| option(name)).collect(), ..leaf("v") })
    };
    assert_eq!(options(&["-a", "-b", "-a"]), BAD_TABLE);
    assert_eq!(options(&["-a", "-b", "--a", "-A"]), OK);
}

#[test]
fn numbers_of_operands() {
    let node = |kind, min, max, slots, flags| {
        let options = vec![Opt { flags, ..option("-o") }];
        node_status(Node { kind, min, max, slots: vec![arg(TEXT); slots], options, ..leaf("v") })
    };
    for (min, max, slots, flags, wanted) in [
        (0, 0, 0, 0, OK),
        (1, 1, 1, 0, OK),
        (0, 512, 1, 0, OK),
        (512, 512, 1, 0, OK),
        (0, 513, 1, 0, BAD_TABLE),
        (2, 1, 1, 0, BAD_TABLE),
        (1, 0, 0, 0, BAD_TABLE),
        (0, 1, 0, 0, BAD_TABLE),
        (0, 0, 1, 0, BAD_TABLE),
        (0, 1, 2, FILLS_FIRST, OK),
        (0, 1, 1, FILLS_FIRST, BAD_TABLE),
        (0, 0, 0, FILLS_FIRST, BAD_TABLE),
        (0, 1, 1, 0x1F, OK),
    ] {
        assert_eq!(node(LEAF, min, max, slots, flags), wanted, "{min} {max} {slots} {flags}");
    }
    assert_eq!(node(GROUP, 0, 0, 0, 0x1F), OK);
    assert_eq!(node(GROUP, 1, 0, 0, 0), BAD_TABLE);
    assert_eq!(node(GROUP, 0, 1, 0, 0), BAD_TABLE);
    assert_eq!(node(GROUP, 0, 1, 1, 0), BAD_TABLE);
    assert_eq!(node(GROUP, 0, 0, 1, 0), BAD_TABLE);
    assert_eq!(node(GROUP, 0, 0, 0, FILLS_FIRST), BAD_TABLE);
}

#[test]
fn arguments_of_slots_and_options() {
    let check = |arg: Arg, wanted: u8| {
        let slot = Node { max: 1, slots: vec![arg.clone()], ..leaf("v") };
        assert_eq!(node_status(slot), wanted, "{arg:?}");
        let option = Opt { mode: OPTIONAL, arg: arg.clone(), ..option("-o") };
        assert_eq!(node_status(Node { options: vec![option], ..leaf("v") }), wanted, "{arg:?}");
    };
    for kind in PATH..=TEXT {
        let good = |good: bool| if good { OK } else { BAD_TABLE };
        check(arg(kind), OK);
        check(Arg { flags: TARGET, ..arg(kind) }, good(kind == PATH));
        let has_words = kind == WORD || kind == URL;
        check(Arg { words: texts(&["a", "a"]), ..arg(kind) }, good(has_words));
        check(Arg { words: texts(&["a", ""]), ..arg(kind) }, BAD_TABLE);
    }
}

#[test]
fn a_bad_node_that_is_never_reached_counts() {
    let nodes = vec![leaf("v"), Node { path: texts(&["w", "x"]), min: 1, ..leaf("") }];
    assert_eq!(status(&request(nodes, &["v"])), BAD_TABLE);
}

// ---- 3.1 ----

/// Whether the attached value fits, on a node with and without `STDIN`.
fn fits(arg: &Arg, value: &[u8], flags: u8) -> bool {
    let options = vec![Opt { mode: ATTACHED, arg: arg.clone(), ..option("--o") }];
    let mut request = request(vec![Node { flags, options, ..leaf("v") }], &["v"]);
    request.stages[0].push([b"--o=", value].concat());
    let entry = request.answer().remove(0);
    assert!(entry.class == 0 || entry == refused("BAD_ARGUMENT", 0, 1));
    entry.class == 0
}

#[test]
fn paths_numbers_words_and_texts() {
    for (value, wanted) in [("", false), ("--", true), ("a b", true), ("\0", true)] {
        assert_eq!(fits(&arg(PATH), value.as_bytes(), 0), wanted, "{value}");
    }
    assert!(!fits(&arg(PATH), b"-", !STDIN & !NODE_RECURSES & !NEEDS_SELECTOR));
    assert!(fits(&arg(PATH), b"-", STDIN));

    let digits = "123456789012345678";
    for good in ["0", "+0", "-9", "007", digits, &format!("+{digits}"), &format!("-{digits}")] {
        assert!(fits(&arg(NUMBER), good.as_bytes(), 0), "{good}");
    }
    let bad = ["", "+", "-", "+-1", "--1", "1-", "1 ", " 1", "1.0", "0x1", "1a", "/", ":", "٣"];
    for bad in bad {
        assert!(!fits(&arg(NUMBER), bad.as_bytes(), 0), "{bad}");
    }
    assert!(!fits(&arg(NUMBER), format!("{digits}9").as_bytes(), 0));
    assert!(!fits(&arg(NUMBER), format!("-{digits}9").as_bytes(), 0));

    let word = Arg { words: texts(&["ab", "c", "-"]), ..arg(WORD) };
    for good in ["ab", "c", "-"] {
        assert!(fits(&word, good.as_bytes(), 0), "{good}");
    }
    for bad in ["", "a", "b", "abc", "AB"] {
        assert!(!fits(&word, bad.as_bytes(), 0), "{bad}");
    }
    assert!(!fits(&arg(WORD), b"a", 0) && !fits(&arg(WORD), b"", 0));
    assert!(fits(&arg(TEXT), b"", 0) && fits(&arg(TEXT), b"\xFF\x00=", 0));
}

#[test]
fn hosts() {
    let host = |value: &[u8]| fits(&arg(HOST), value, 0);
    for byte in 0..=255u8 {
        let first = byte.is_ascii_alphanumeric() || byte == b':';
        assert_eq!(host(&[byte]), first, "{byte}");
        assert_eq!(host(&[b'a', byte]), first || b"._-".contains(&byte), "{byte}");
    }
    assert!(!host(b""));
    assert!(host(&long(253)));
    assert!(!host(&long(254)));
}

#[test]
fn urls() {
    let url = |value: &[u8]| {
        fits(&Arg { words: texts(&["http", "a:", "UP", "x+y"]), ..arg(URL) }, value, 0)
    };
    let good =
        ["http://a", "HtTp://A", "http://://", "http:///", "x+Y://-", "http://a://b", "a:://b"];
    for good in good {
        assert!(url(good.as_bytes()), "{good}");
    }
    let bad = [
        "", "http", "http:", "http:/", "http://", "://a", "https://a", "xhttp://a", "UP://a",
        "up://a", "http:/a", "ttp://a", " http://a", "a://b", "b://http://a",
    ];
    for bad in bad {
        assert!(!url(bad.as_bytes()), "{bad}");
    }
    for byte in 0..=255u8 {
        let good = (0x21..=0x7E).contains(&byte) && !b"{}[]\\".contains(&byte);
        assert_eq!(url(&[b"http://", &[byte][..]].concat()), good, "{byte}");
        assert_eq!(url(&[b"http://a", &[byte][..], b"b"].concat()), good, "{byte}");
    }
}

// ---- 4 and 5 ----

#[test]
fn verbs_are_bytes() {
    let mut request = with_table(|t| t.verb_dirs = texts(&["/", "/a/b"]));
    let mut verb = |word: &[u8]| {
        request.stages = vec![vec![word.to_vec()]];
        request.answer().remove(0).code
    };
    for good in ["v", "/v", "/a/b/v"] {
        assert_eq!(verb(good.as_bytes()), "UNDERSTOOD", "{good}");
    }
    let bad =
        ["//v", "/a/v", "a/b/v", "/a/b//v", "//a/b/v", "/a/b/./v", "v/v", "/b/v", "//", "///v"];
    for bad in bad {
        assert_eq!(verb(bad.as_bytes()), "VERB_DIRECTORY", "{bad}");
    }
    for bad in [&b"/"[..], b"/a/b/", b"", b"\xFF", b"v\0", b"-", b"--", b"/V"] {
        assert_eq!(verb(bad), "UNKNOWN_VERB", "{bad:?}");
    }
}

/// A leaf `v` that takes everything.
fn wide(flags: u8, slot: Arg, options: Vec<Opt>) -> Vec<Node> {
    vec![Node { flags, max: 512, slots: vec![slot], options, ..leaf("v") }]
}

#[test]
fn clusters_and_long_names() {
    let path = Opt { mode: EITHER, arg: arg(PATH), ..option("-p") };
    let maybe = Opt { mode: OPTIONAL, arg: arg(PATH), ..option("-m") };
    let fixed = Opt { mode: ATTACHED, arg: arg(PATH), ..option("-f") };
    let after = Opt { mode: SEPARATE, arg: arg(PATH), ..option("-s") };
    let nodes = || {
        let options = vec![option("-a"), path.clone(), maybe.clone(), fixed.clone(), after.clone()];
        wide(INTERLEAVE, arg(PATH), options)
    };
    let given = |stage: &[&str]| only(nodes(), stage);
    assert_eq!(given(&["v", "-apx"]), understood(&[(1, 3, 0)]));
    assert_eq!(given(&["v", "-ap", "x"]), understood(&[(2, 0, 0)]));
    assert_eq!(given(&["v", "-am", "x"]), understood(&[(2, 0, 0)]));
    assert_eq!(given(&["v", "-amx"]), understood(&[(1, 3, 0)]));
    assert_eq!(given(&["v", "-m=x"]), refused("VALUE_FORM", 0, 1));
    assert_eq!(given(&["v", "-f=x"]), refused("VALUE_FORM", 0, 1));
    assert_eq!(given(&["v", "-fx=y"]), understood(&[(1, 2, 0)]));
    assert_eq!(given(&["v", "-f", "x"]), refused("MISSING_VALUE", 0, 1));
    assert_eq!(given(&["v", "-sx"]), refused("VALUE_FORM", 0, 1));
    assert_eq!(given(&["v", "-s", "--"]), refused("OPTION_LIKE_VALUE", 0, 2));
    assert_eq!(given(&["v", "-s", ""]), refused("BAD_ARGUMENT", 0, 2));
    assert_eq!(given(&["v", "-paa", "-aa"]), refused("REPEATED_OPTION", 0, 2));
    assert_eq!(given(&["v", "-a-"]), refused("UNKNOWN_OPTION", b'-', 1));
    assert_eq!(given(&["v", "--="]), refused("UNKNOWN_OPTION", 0, 1));
    assert_eq!(given(&["v", "--a"]), refused("UNKNOWN_OPTION", 0, 1));
    let mut request = request(nodes(), &["v"]);
    request.stages[0].push(vec![b'-', 0xE9]);
    assert_eq!(request.answer(), [refused("UNKNOWN_OPTION", 0xE9, 1)]);
}

#[test]
fn used_options_belong_to_one_node() {
    let node = |path: &[&str], kind, name: &str| {
        Node { path: texts(path), kind, options: vec![option(name)], ..leaf("") }
    };
    let nodes = vec![
        node(&["g"], GROUP, "-a"),
        node(&["g", "s"], GROUP, "-a"),
        node(&["g", "s", "t"], LEAF, "-a"),
    ];
    let given = |stage: &[&str]| only(nodes.clone(), stage);
    assert_eq!(given(&["g", "-a", "s", "-a", "t", "-a"]), understood(&[]));
    assert_eq!(given(&["g", "-a", "s", "-a", "t", "-aa"]), refused("REPEATED_OPTION", 0, 5));
    assert_eq!(given(&["g", "s", "x"]), refused("UNKNOWN_SUBCOMMAND", 0, 2));
    assert_eq!(given(&["g", "s", "s"]), refused("UNKNOWN_SUBCOMMAND", 0, 2));
}

#[test]
fn five_hundred_and_eleven_operands() {
    let slots = vec![arg(NUMBER), arg(WORD), arg(TEXT)];
    let mut node = Node { min: 511, max: 511, slots, ..leaf("v") };
    node.slots[1].words = texts(&["w"]);
    let mut words = vec!["v", "1", "w"];
    words.resize(511, "x");
    assert_eq!(only(vec![node.clone()], &words), refused("TOO_FEW_OPERANDS", 0, NO_WORD));
    words.push("x");
    assert_eq!(only(vec![node.clone()], &words), understood(&[]));
    node.min = 0;
    node.max = 510;
    assert_eq!(only(vec![node], &words), refused("TOO_MANY_OPERANDS", 0, 511));
}

#[test]
fn an_option_fills_the_first_slot() {
    let slots = vec![arg(NUMBER), arg(PATH)];
    let options = vec![Opt { flags: FILLS_FIRST | REPEATABLE, ..option("-f") }];
    let node = Node { flags: INTERLEAVE, min: 1, max: 2, slots, options, ..leaf("v") };
    let given = |stage: &[&str]| only(vec![node.clone()], stage);
    assert_eq!(given(&["v", "a"]), refused("BAD_ARGUMENT", 0, 1));
    assert_eq!(given(&["v", "a", "-f"]), understood(&[(1, 0, 0)]));
    assert_eq!(given(&["v", "-ff"]), understood(&[]));
    assert_eq!(given(&["v", "a", "b", "-f"]), refused("TOO_MANY_OPERANDS", 0, 2));
    assert_eq!(given(&["v", "1", "b", "c"]), refused("TOO_MANY_OPERANDS", 0, 3));
}

#[test]
fn candidates_in_a_path_with_separators() {
    let slot = Arg { flags: TARGET, seps: text("-:"), ..arg(PATH) };
    let nodes = wide(STDIN | NODE_RECURSES, slot, vec![]);
    let given = |stage: &[&str]| only(nodes.clone(), stage);
    let both = understood(&[(1, 0, 1), (1, 2, 0), (2, 0, 1), (2, 1, 0)]);
    assert_eq!(given(&["v", "a:b-", ":x"]), both);
    assert_eq!(given(&["v", "-", "a"]), understood(&[(2, 0, 1)]));
    // 64 over the whole stage: 1 + 62 in the first word, 1 in the second.
    let many = format!("{}x", ":".repeat(62));
    assert_eq!(given(&["v", &many, "a"]).paths.len(), 64);
    assert_eq!(given(&["v", &many, "a", "b"]), refused("CANDIDATE_LIMIT", 0, NO_WORD));
}

#[test]
fn the_candidate_limit_comes_before_the_checks() {
    let mut nodes = wide(0, arg(PATH), vec![]);
    nodes[0].effect = 3;
    let mut words = vec!["v"; 65];
    assert_eq!(only(nodes.clone(), &words).code, "FORBIDDEN_EFFECT");
    words.push("v");
    assert_eq!(only(nodes, &words).code, "CANDIDATE_LIMIT");
}

#[test]
fn checks_come_in_order() {
    let mut node = wide(NEEDS_SELECTOR | NODE_SENDS | NODE_RECURSES, arg(PATH), vec![]).remove(0);
    node.options = vec![
        Opt { effect: 3, ..option("-e") },
        Opt { flags: SELECTOR, ..option("-s") },
        Opt { flags: FOLLOWS, ..option("-f") },
    ];
    let code = |flags: u8, stage: &[&str]| {
        let node = Node { flags: node.flags & !flags, ..node.clone() };
        let stages = vec![texts(&["other"]), texts(stage)];
        Request { stages, ..request(vec![node], &[]) }.answer()[1].code
    };
    assert_eq!(code(0, &["v", "-fe"]), "FORBIDDEN_EFFECT");
    assert_eq!(code(0, &["v", "-f"]), "SELECTOR_MISSING");
    assert_eq!(code(0, &["v", "-fs"]), "SENDS_AFTER_PIPE");
    assert_eq!(code(NODE_SENDS, &["v", "-fs"]), "FOLLOWS_LINKS");
    assert_eq!(code(NODE_SENDS, &["v", "-s"]), "NO_TARGET");
    assert_eq!(code(NODE_SENDS | NODE_RECURSES, &["v", "-fs"]), "UNDERSTOOD");
}

/// The flags of a group count for its leaf, except those that belong to one node.
#[test]
fn flags_of_a_group() {
    let given = |flags, options: Vec<Opt>, stage: &[&str]| {
        let group = Node { kind: GROUP, flags, options, ..leaf("g") };
        let slots = vec![Arg { flags: TARGET, ..arg(PATH) }];
        let child = Node { path: texts(&["g", "s"]), max: 9, slots, ..leaf("") };
        let stages = vec![texts(&["other"]), texts(stage)];
        Request { stages, ..request(vec![child, group], &[]) }.answer()[1].clone()
    };
    assert_eq!(given(NODE_SENDS, vec![], &["g", "s"]).code, "SENDS_AFTER_PIPE");
    assert_eq!(given(NEEDS_SELECTOR, vec![], &["g", "s"]).code, "SELECTOR_MISSING");
    let selector = vec![Opt { flags: SELECTOR, ..option("-s") }];
    assert_eq!(given(NEEDS_SELECTOR, selector, &["g", "-s", "s"]), understood(&[]));
    assert_eq!(given(NODE_RECURSES, vec![], &["g", "s", "a"]), understood(&[(2, 0, 1)]));
    assert_eq!(given(NODE_RECURSES | PIPE_STDIN, vec![], &["g", "s"]).code, "NO_TARGET");
    assert_eq!(given(INTERLEAVE | DASHDASH, vec![], &["g", "s", "--"]).code, "DASHDASH_REFUSED");
    assert_eq!(given(INTERLEAVE | DASHDASH, vec![], &["g", "--", "s"]).code, "DASHDASH_REFUSED");
    assert_eq!(given(INTERLEAVE, vec![], &["g", "s", "a", "-x"]).code, "OPTION_AFTER_OPERAND");
    assert_eq!(given(STDIN, vec![], &["g", "s", "-"]), refused("BAD_ARGUMENT", 0, 2));
    // The value of an option is checked with the node that lists the option.
    let path = vec![Opt { mode: SEPARATE, arg: arg(PATH), ..option("-p") }];
    assert_eq!(given(STDIN, path.clone(), &["g", "-p", "-", "s"]), understood(&[]));
    assert_eq!(given(0, path, &["g", "-p", "-", "s"]), refused("BAD_ARGUMENT", 0, 2));
}

/// The largest bodies end quickly, whatever they hold.
#[test]
fn large_bodies() {
    let started = std::time::Instant::now();
    for byte in [0, 1, 2, 0xFF] {
        let mut body = vec![byte; commands::MAX_BODY];
        body[0] = 1;
        assert_eq!(commands::respond(&body), [MALFORMED]);
    }
    let empties = Request { stages: vec![vec![vec![]; 65_535]; 2], ..Request::default() };
    assert_eq!(status(&empties), LIMIT_EXCEEDED);

    // The longest search: 128 options, the one that is used is the last, 24,576 bytes of it.
    let mut options: Vec<Opt> = (0..127).map(|n| option(&format!("--{n}"))).collect();
    options.push(Opt { flags: REPEATABLE, ..option("-z") });
    let mut request = request(wide(0, arg(TEXT), options), &[]);
    let cluster = [vec![b'-'], vec![b'z'; 4094]].concat();
    request.stages = vec![[vec![text("v")], vec![cluster; 6]].concat()];
    assert_eq!(request.answer(), [understood(&[])]);
    assert!(started.elapsed().as_secs() < 5, "{:?}", started.elapsed());
}
