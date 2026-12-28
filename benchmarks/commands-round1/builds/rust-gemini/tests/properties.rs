#![forbid(unsafe_code)]

mod common;

use commands::handle_request;
use commands::proto::*;
use common::{ArgSpec, NodeSpec, OptSpec, TableSpec, decode_response, encode_request, spec_9_1_table};

/// Deterministic PRNG (SplitMix64): std-only, repeatable across runs.
struct Rng(u64);

impl Rng {
    fn new(seed: u64) -> Self {
        Self(seed)
    }
    fn next_u64(&mut self) -> u64 {
        self.0 = self.0.wrapping_add(0x9E37_79B9_7F4A_7C15);
        let mut z = self.0;
        z = (z ^ (z >> 30)).wrapping_mul(0xBF58_476D_1CE4_E5B9);
        z = (z ^ (z >> 27)).wrapping_mul(0x94D0_49BB_1331_11EB);
        z ^ (z >> 31)
    }
    fn usize(&mut self, bound: usize) -> usize {
        (self.next_u64() as usize) % bound
    }
    fn bool(&mut self) -> bool {
        (self.next_u64() & 1) == 1
    }
    fn byte(&mut self) -> u8 {
        self.next_u64() as u8
    }
}

fn gen_effect(rng: &mut Rng) -> u8 {
    match rng.usize(10) {
        0 => 3,
        1..=2 => 2,
        3..=5 => 1,
        _ => 0,
    }
}

fn gen_node_flags(rng: &mut Rng) -> u8 {
    let mut f = 0u8;
    if rng.bool() {
        f |= NF_DASHDASH;
    }
    if rng.bool() {
        f |= NF_INTERLEAVE;
    }
    if rng.usize(3) == 0 {
        f |= NF_WORD_STYLE;
    }
    if rng.bool() {
        f |= NF_STDIN;
    }
    if rng.usize(5) == 0 {
        f |= NF_SENDS;
    }
    if rng.usize(4) == 0 {
        f |= NF_RECURSES;
    }
    if rng.usize(6) == 0 {
        f |= NF_NEEDS_SELECTOR;
    }
    if rng.usize(3) == 0 {
        f |= NF_PIPE_STDIN;
    }
    f
}

fn gen_valid_table(rng: &mut Rng) -> TableSpec {
    let dir_pool: &[&[u8]] = &[b"/", b"/bin", b"/usr/bin", b"/demo/bin"];
    let mut verb_dirs = Vec::new();
    for &d in dir_pool {
        if rng.bool() {
            verb_dirs.push(d.to_vec());
        }
    }

    let mut nodes = Vec::new();
    let verbs: &[&[u8]] = &[b"alpha", b"beta", b"grp"];
    for &v in verbs {
        let is_group = v == b"grp" && rng.usize(4) != 0;
        if is_group {
            let mut g = NodeSpec::group(&[v]);
            g.effect = gen_effect(rng);
            g.flags = gen_node_flags(rng);
            g.options = gen_options(rng, (g.flags & NF_WORD_STYLE) != 0, true);
            nodes.push(g);

            for &sub in &[b"s1".as_slice(), b"s2"] {
                if rng.usize(5) == 0 {
                    continue;
                }
                nodes.push(gen_leaf(rng, &[v, sub]));
            }
        } else {
            nodes.push(gen_leaf(rng, &[v]));
        }
    }
    TableSpec { verb_dirs, nodes }
}

fn gen_arg(rng: &mut Rng) -> ArgSpec {
    let kind = (rng.usize(6) + 1) as u8;
    let mut a = ArgSpec::new(kind);
    if kind == ARG_PATH && rng.bool() {
        a.flags |= AF_TARGET;
    }
    if rng.usize(3) == 0 {
        a.seps = vec![b'@', b':'][..=rng.usize(2)].to_vec();
    }
    if kind == ARG_WORD {
        a.words = vec![b"on".to_vec(), b"off".to_vec(), b"fast".to_vec()];
    } else if kind == ARG_URL {
        a.words = vec![b"http".to_vec(), b"https".to_vec()];
    }
    a
}

fn gen_options(rng: &mut Rng, word_style: bool, is_group: bool) -> Vec<OptSpec> {
    let names: &[&[u8]] = if word_style {
        &[b"-a", b"-b", b"-opt", b"--long", b"--x"]
    } else {
        &[b"-a", b"-b", b"-c", b"--long", b"--x"]
    };
    let mut opts = Vec::new();
    for &name in names {
        if rng.usize(3) == 0 {
            continue;
        }
        let mode = rng.usize(5) as u8;
        let effect = gen_effect(rng);
        let mut flags = 0u8;
        if rng.bool() {
            flags |= OF_REPEATABLE;
        }
        if rng.usize(5) == 0 {
            flags |= OF_SENDS;
        }
        if rng.usize(5) == 0 {
            flags |= OF_RECURSES;
        }
        if rng.usize(6) == 0 {
            flags |= OF_FOLLOWS;
        }
        if rng.usize(3) == 0 {
            flags |= OF_SELECTOR;
        }
        if !is_group && rng.usize(5) == 0 {
            flags |= OF_FILLS_FIRST;
        }
        let arg = if mode == MODE_NONE {
            None
        } else {
            Some(gen_arg(rng))
        };
        opts.push(OptSpec {
            name: name.to_vec(),
            mode,
            effect,
            flags,
            arg,
        });
    }
    opts
}

fn gen_leaf(rng: &mut Rng, path: &[&[u8]]) -> NodeSpec {
    let mut n = NodeSpec::leaf(path);
    n.effect = gen_effect(rng);
    n.flags = gen_node_flags(rng);
    let slot_count = rng.usize(4);
    for _ in 0..slot_count {
        n.slots.push(gen_arg(rng));
    }
    if slot_count == 0 {
        n.min = 0;
        n.max = 0;
    } else {
        n.max = (rng.usize(4) + 1) as u16;
        n.min = rng.usize((n.max + 1) as usize) as u16;
    }
    n.options = gen_options(rng, (n.flags & NF_WORD_STYLE) != 0, false);
    if slot_count < 2 {
        for o in &mut n.options {
            o.flags &= !OF_FILLS_FIRST;
        }
    }
    n
}

fn gen_val_for_arg(rng: &mut Rng, arg: &ArgSpec, stdin_ok: bool) -> Vec<u8> {
    if rng.usize(10) == 0 {
        return b"bad!value".to_vec();
    }
    let sep_suffix: &[u8] = if !arg.seps.is_empty() && rng.bool() {
        b"@sub"
    } else {
        b""
    };
    match arg.kind {
        ARG_PATH => {
            if stdin_ok && rng.usize(5) == 0 {
                b"-".to_vec()
            } else {
                let mut v = b"/p/file".to_vec();
                v.extend_from_slice(sep_suffix);
                v
            }
        }
        ARG_NUMBER => match rng.usize(4) {
            0 => b"0".to_vec(),
            1 => b"42".to_vec(),
            2 => b"+7".to_vec(),
            _ => b"-9".to_vec(),
        },
        ARG_WORD => {
            if arg.words.is_empty() {
                b"nope".to_vec()
            } else {
                arg.words[rng.usize(arg.words.len())].clone()
            }
        }
        ARG_HOST => b"host.example:80".to_vec(),
        ARG_URL => {
            if arg.words.is_empty() {
                b"https://h/a".to_vec()
            } else {
                let mut u = arg.words[rng.usize(arg.words.len())].clone();
                if rng.bool() {
                    for b in &mut u {
                        *b = b.to_ascii_uppercase();
                    }
                }
                u.extend_from_slice(b"://h.invalid/x");
                u
            }
        }
        _ => {
            let mut v = b"txt".to_vec();
            v.extend_from_slice(sep_suffix);
            v
        }
    }
}

fn push_node_options(rng: &mut Rng, node: &NodeSpec, out: &mut Vec<Vec<u8>>) {
    if node.options.is_empty() {
        return;
    }
    let stdin_ok = (node.flags & NF_STDIN) != 0;
    let word_style = (node.flags & NF_WORD_STYLE) != 0;
    let mut used = vec![false; node.options.len()];
    let tries = rng.usize(4);
    for _ in 0..tries {
        let idx = rng.usize(node.options.len());
        let o = &node.options[idx];
        if used[idx] && (o.flags & OF_REPEATABLE) == 0 && rng.usize(6) != 0 {
            continue;
        }
        used[idx] = true;
        let is_long = o.name.starts_with(b"--") || word_style;
        match o.mode {
            MODE_NONE => {
                // Occasionally cluster two short NONE options when not word_style
                if !is_long && rng.usize(3) == 0 {
                    if let Some((j, o2)) = node
                        .options
                        .iter()
                        .enumerate()
                        .find(|(j, x)| {
                            *j != idx
                                && x.mode == MODE_NONE
                                && !x.name.starts_with(b"--")
                                && (!used[*j] || (x.flags & OF_REPEATABLE) != 0)
                        })
                    {
                        used[j] = true;
                        let mut w = o.name.clone();
                        w.push(o2.name[1]);
                        out.push(w);
                        continue;
                    }
                }
                out.push(o.name.clone());
            }
            MODE_ATTACHED => {
                let val = gen_val_for_arg(rng, o.arg.as_ref().unwrap(), stdin_ok);
                let mut w = o.name.clone();
                if is_long {
                    w.push(b'=');
                }
                w.extend_from_slice(&val);
                out.push(w);
            }
            MODE_SEPARATE => {
                let val = gen_val_for_arg(rng, o.arg.as_ref().unwrap(), stdin_ok);
                out.push(o.name.clone());
                out.push(val);
            }
            MODE_EITHER => {
                let val = gen_val_for_arg(rng, o.arg.as_ref().unwrap(), stdin_ok);
                if rng.bool() {
                    let mut w = o.name.clone();
                    if is_long {
                        w.push(b'=');
                    }
                    w.extend_from_slice(&val);
                    out.push(w);
                } else {
                    out.push(o.name.clone());
                    out.push(val);
                }
            }
            MODE_OPTIONAL => {
                if rng.bool() {
                    out.push(o.name.clone());
                } else {
                    let val = gen_val_for_arg(rng, o.arg.as_ref().unwrap(), stdin_ok);
                    let mut w = o.name.clone();
                    if is_long {
                        w.push(b'=');
                    }
                    w.extend_from_slice(&val);
                    out.push(w);
                }
            }
            _ => {}
        }
    }
}

fn gen_stage_for_table(rng: &mut Rng, table: &TableSpec) -> Vec<Vec<u8>> {
    if table.nodes.is_empty() || rng.usize(6) == 0 {
        return gen_stage(rng);
    }
    // Pick a root node (path len 1)
    let roots: Vec<&NodeSpec> = table.nodes.iter().filter(|n| n.path.len() == 1).collect();
    if roots.is_empty() {
        return gen_stage(rng);
    }
    let mut cur = roots[rng.usize(roots.len())];
    let mut out = Vec::new();

    // Verb (sometimes prefixed with a valid verb_dir)
    if !table.verb_dirs.is_empty() && rng.usize(3) == 0 {
        let d = &table.verb_dirs[rng.usize(table.verb_dirs.len())];
        let mut w = d.clone();
        if d != b"/" {
            w.push(b'/');
        }
        w.extend_from_slice(&cur.path[0]);
        out.push(w);
    } else {
        out.push(cur.path[0].clone());
    }

    push_node_options(rng, cur, &mut out);

    // Descend if GROUP
    if cur.kind == KIND_GROUP {
        let children: Vec<&NodeSpec> = table
            .nodes
            .iter()
            .filter(|n| n.path.len() == 2 && n.path[0] == cur.path[0])
            .collect();
        if let Some(&child) = children.get(rng.usize(children.len().max(1))) {
            out.push(child.path[1].clone());
            cur = child;
            push_node_options(rng, cur, &mut out);
        } else {
            return out;
        }
    }

    if cur.kind == KIND_LEAF && !cur.slots.is_empty() {
        if (cur.flags & NF_DASHDASH) != 0 && rng.usize(4) == 0 {
            out.push(b"--".to_vec());
        }
        let target_ops = (cur.min as usize)
            + rng.usize((cur.max as usize).saturating_sub(cur.min as usize) + 1);
        let stdin_ok = (cur.flags & NF_STDIN) != 0;
        for x in 0..target_ops {
            let slot = &cur.slots[x.min(cur.slots.len() - 1)];
            let mut val = gen_val_for_arg(rng, slot, stdin_ok);
            // Avoid accidentally starting an operand with '-' unless after '--' or '-'
            if val.len() >= 2 && val[0] == b'-' && !out.iter().any(|t| t == b"--") {
                val[0] = b'1';
            }
            out.push(val);
        }
        if (cur.flags & NF_INTERLEAVE) != 0 && rng.usize(3) == 0 && !out.iter().any(|t| t == b"--")
        {
            push_node_options(rng, cur, &mut out);
        }
    }
    out
}

fn gen_stage(rng: &mut Rng) -> Vec<Vec<u8>> {
    let verbs: &[&[u8]] = &[
        b"alpha",
        b"beta",
        b"grp",
        b"/bin/alpha",
        b"/demo/bin/grp",
        b"/alpha",
        b"unknown",
    ];
    let toks: &[&[u8]] = &[
        b"s1",
        b"s2",
        b"-a",
        b"-b",
        b"-ab",
        b"-c5",
        b"-opt",
        b"--long",
        b"--long=on",
        b"--x=https://h/p",
        b"--x=/a@b",
        b"--",
        b"-",
        b"on",
        b"42",
        b"/tmp/f",
        b"k:v@p",
        b"https://h.invalid/1",
        b"host.example",
        b"",
    ];
    let len = 1 + rng.usize(7);
    let mut st = Vec::with_capacity(len);
    st.push(verbs[rng.usize(verbs.len())].to_vec());
    for _ in 1..len {
        st.push(toks[rng.usize(toks.len())].to_vec());
    }
    st
}

fn shrink_table(rng: &mut Rng, t: &TableSpec) -> TableSpec {
    let mut sub = t.clone();
    sub.verb_dirs.retain(|_| rng.usize(3) != 0);
    sub.nodes.retain(|_| rng.usize(4) != 0);
    for n in &mut sub.nodes {
        n.options.retain(|_| rng.usize(3) != 0);
        for s in &mut n.slots {
            s.words.retain(|_| rng.usize(3) != 0);
        }
        for o in &mut n.options {
            if let Some(a) = &mut o.arg {
                a.words.retain(|_| rng.usize(3) != 0);
            }
        }
    }
    sub
}

/// Independent verifier for P1, P2, P3, P5, P6 on any `possible` (class 0/1/2) entry.
fn verify_promises_on_possible(
    table: &TableSpec,
    pos: usize,
    stage: &[Vec<u8>],
    entry: &StageEntry,
) {
    assert_eq!(entry.code, CODE_UNDERSTOOD);
    assert_eq!(entry.detail, 0);
    assert_eq!(entry.word, WORD_NONE);

    // P1: verify verb & verb_dir
    let w0 = &stage[0];
    let verb = if let Some(s) = w0.iter().rposition(|&b| b == b'/') {
        let dir_ok = table.verb_dirs.iter().any(|d| {
            if d == b"/" {
                s == 0
            } else {
                s == d.len() && &w0[..s] == d.as_slice()
            }
        });
        assert!(dir_ok, "P1: verb dir not allowed");
        &w0[s + 1..]
    } else {
        w0.as_slice()
    };
    let mut cur = table
        .nodes
        .iter()
        .find(|n| n.path.len() == 1 && n.path[0] == verb)
        .expect("P1: verb not in table");

    let mut max_eff = cur.effect;
    let mut sends = (cur.flags & NF_SENDS) != 0;
    let mut recurses = (cur.flags & NF_RECURSES) != 0;
    let mut follows = false;
    let mut fills_first = false;
    let mut args: Vec<(usize, usize, &[u8], &ArgSpec)> = Vec::new();
    let mut ops: Vec<(usize, &[u8])> = Vec::new();
    let mut dashdash_count = 0usize;
    let mut i = 1usize;

    while i < stage.len() {
        let w = stage[i].as_slice();
        if dashdash_count == 0 && w == b"--" {
            assert_eq!(cur.kind, KIND_LEAF, "P1: -- on GROUP");
            assert!((cur.flags & NF_DASHDASH) != 0, "P1: -- without DASHDASH");
            dashdash_count += 1;
            i += 1;
        } else if dashdash_count == 0 && w.len() >= 2 && w[0] == b'-' {
            if w.starts_with(b"--") || (cur.flags & NF_WORD_STYLE) != 0 {
                let (name, att) = match w.iter().position(|&b| b == b'=') {
                    Some(eq) => (&w[..eq], Some((eq + 1, &w[eq + 1..]))),
                    None => (w, None),
                };
                let o = cur
                    .options
                    .iter()
                    .find(|o| o.name == name)
                    .expect("P1: unknown long option");
                max_eff = max_eff.max(o.effect);
                sends |= (o.flags & OF_SENDS) != 0;
                recurses |= (o.flags & OF_RECURSES) != 0;
                follows |= (o.flags & OF_FOLLOWS) != 0;
                fills_first |= (o.flags & OF_FILLS_FIRST) != 0;
                if let Some((off, val)) = att {
                    args.push((i, off, val, o.arg.as_ref().unwrap()));
                    i += 1;
                } else if o.mode == MODE_SEPARATE || o.mode == MODE_EITHER {
                    args.push((i + 1, 0, &stage[i + 1], o.arg.as_ref().unwrap()));
                    i += 2;
                } else {
                    i += 1;
                }
            } else {
                let mut next_i = i + 1;
                for j in 1..w.len() {
                    let sname = [b'-', w[j]];
                    let o = cur
                        .options
                        .iter()
                        .find(|o| o.name == sname)
                        .expect("P1: unknown cluster option");
                    max_eff = max_eff.max(o.effect);
                    sends |= (o.flags & OF_SENDS) != 0;
                    recurses |= (o.flags & OF_RECURSES) != 0;
                    follows |= (o.flags & OF_FOLLOWS) != 0;
                    fills_first |= (o.flags & OF_FILLS_FIRST) != 0;
                    if o.mode == MODE_NONE {
                        continue;
                    }
                    let rest = &w[j + 1..];
                    if !rest.is_empty() {
                        args.push((i, j + 1, rest, o.arg.as_ref().unwrap()));
                        next_i = i + 1;
                        break;
                    } else if o.mode == MODE_SEPARATE || o.mode == MODE_EITHER {
                        args.push((i + 1, 0, &stage[i + 1], o.arg.as_ref().unwrap()));
                        next_i = i + 2;
                        break;
                    } else {
                        next_i = i + 1;
                        break;
                    }
                }
                i = next_i;
            }
        } else if cur.kind == KIND_GROUP {
            let mut next_path = cur.path.clone();
            next_path.push(w.to_vec());
            cur = table
                .nodes
                .iter()
                .find(|n| n.path == next_path)
                .expect("P1: unknown subcommand");
            max_eff = max_eff.max(cur.effect);
            sends |= (cur.flags & NF_SENDS) != 0;
            recurses |= (cur.flags & NF_RECURSES) != 0;
            i += 1;
        } else {
            ops.push((i, w));
            i += 1;
        }
    }
    assert_eq!(cur.kind, KIND_LEAF, "P1: ended on GROUP");
    assert!(dashdash_count <= 1, "P1: more than one --");

    let s = usize::from(fills_first);
    assert!(ops.len() + s >= cur.min as usize, "P1: too few ops");
    assert!(ops.len() + s <= cur.max as usize, "P1: too many ops");
    for (x, &(wi, val)) in ops.iter().enumerate() {
        let slot = &cur.slots[(x + s).min(cur.slots.len() - 1)];
        args.push((wi, 0, val, slot));
    }
    args.sort_by_key(|a| a.0);

    // P2: highest effect counts
    assert_eq!(entry.class, max_eff, "P2: class != max_effect");
    assert!(max_eff < 3, "P2: forbidden effect passed");

    // P5: no sending after pipe
    if pos > 0 {
        assert!(!sends, "P5: SENDS passed after pipe");
    }

    // P3 & P6: paths & walks
    let mut expected_paths = Vec::new();
    let mut has_target = false;
    for &(wi, off, val, arg) in &args {
        let is_target = (arg.flags & AF_TARGET) != 0 && val != b"-";
        has_target |= is_target;
        if arg.kind == ARG_PATH && val != b"-" {
            expected_paths.push(PathHit {
                word: wi as u16,
                offset: off as u16,
                flags: if recurses && is_target { PF_RECURSIVE } else { 0 },
            });
        }
        if val.len() > 1 {
            for (k, &b) in val[..val.len() - 1].iter().enumerate() {
                if arg.seps.contains(&b) {
                    expected_paths.push(PathHit {
                        word: wi as u16,
                        offset: (off + k + 1) as u16,
                        flags: 0,
                    });
                }
            }
        }
    }
    assert_eq!(entry.paths, expected_paths, "P3: paths mismatch");
    let mut prev: Option<(u16, u16)> = None;
    for p in &entry.paths {
        let w = &stage[p.word as usize];
        assert!((p.offset as usize) < w.len(), "P3: path out of word or empty");
        if let Some(pr) = prev {
            assert!((p.word, p.offset) > pr, "P3: paths not strictly ascending");
        }
        prev = Some((p.word, p.offset));
    }
    if recurses {
        let pipe_bypass = !has_target && (cur.flags & NF_PIPE_STDIN) != 0 && pos > 0;
        if pipe_bypass {
            assert!(
                entry.paths.iter().all(|p| (p.flags & PF_RECURSIVE) == 0),
                "P6: pipe bypass should not mark recursive"
            );
        } else {
            assert!(!follows, "P6: FOLLOWS passed while recursing");
            assert!(has_target, "P6: recursing without target");
            assert!(
                entry.paths.iter().any(|p| (p.flags & PF_RECURSIVE) != 0),
                "P6: target missing RECURSIVE flag"
            );
        }
    }
}

#[test]
fn test_promises_p1_to_p7_random_tables() {
    let mut rng = Rng::new(0xC0DE_5AFE_1234_5678);
    let mut possible_count = 0usize;
    let mut forbidden_count = 0usize;
    let mut unknown_count = 0usize;
    let mut p4_checked = 0usize;

    for _ in 0..2_500 {
        let table = gen_valid_table(&mut rng);
        let stage_count = 1 + rng.usize(4);
        let stages: Vec<Vec<Vec<u8>>> = (0..stage_count)
            .map(|_| gen_stage_for_table(&mut rng, &table))
            .collect();

        let body = encode_request(&table, &stages);
        let resp1 = handle_request(&body);
        let resp2 = handle_request(&body);
        // P7: determinism
        assert_eq!(resp1, resp2);

        let (status, entries) = decode_response(&resp1);
        assert_eq!(status, STATUS_OK);
        // P7: one entry per stage
        assert_eq!(entries.len(), stages.len());

        for (pos, (stage, entry)) in stages.iter().zip(entries.iter()).enumerate() {
            // P7 stage independence
            let mut isolated = Vec::new();
            for _ in 0..pos {
                isolated.push(vec![b"unrelated".to_vec()]);
            }
            isolated.push(stage.clone());
            let (_, iso_entries) =
                decode_response(&handle_request(&encode_request(&table, &isolated)));
            assert_eq!(&iso_entries[pos], entry, "P7 stage independence failed");

            match entry.class {
                CLASS_READ | CLASS_REVERSIBLE | CLASS_IRREVERSIBLE => {
                    possible_count += 1;
                    verify_promises_on_possible(&table, pos, stage, entry);
                }
                CLASS_FORBIDDEN => {
                    forbidden_count += 1;
                    assert!(entry.paths.is_empty());
                    assert!((CODE_FORBIDDEN_EFFECT..=CODE_NO_TARGET).contains(&entry.code));
                }
                CLASS_UNKNOWN => {
                    unknown_count += 1;
                    assert!(entry.paths.is_empty());
                    assert!((CODE_UNKNOWN_VERB..=CODE_CANDIDATE_LIMIT).contains(&entry.code));
                }
                other => panic!("invalid class {other}"),
            }
        }

        // P4: A smaller table never allows more (if entry with T' is not UNKNOWN, entry with T is identical)
        let sub = shrink_table(&mut rng, &table);
        let sub_body = encode_request(&sub, &stages);
        let (sub_status, sub_entries) = decode_response(&handle_request(&sub_body));
        assert_eq!(sub_status, STATUS_OK);
        for (e_full, e_sub) in entries.iter().zip(sub_entries.iter()) {
            if e_sub.class != CLASS_UNKNOWN {
                p4_checked += 1;
                assert_eq!(e_full, e_sub, "P4 monotonicity violated!");
            }
        }
    }

    assert!(possible_count > 200, "too few possible cases: {possible_count}");
    assert!(forbidden_count > 100, "too few forbidden cases: {forbidden_count}");
    assert!(unknown_count > 200, "too few unknown cases: {unknown_count}");
    assert!(p4_checked > 200, "too few P4 checks: {p4_checked}");
}

#[test]
fn test_p4_monotonicity_on_spec_9_1_table() {
    let mut rng = Rng::new(0x1234_ABCD_5678_EF01);
    let full = spec_9_1_table();
    let stages: Vec<Vec<Vec<u8>>> = vec![
        vec![b"/demo/bin/demo".to_vec(), b"-an5".to_vec(), b"--mode=fast".to_vec(), b"/a".to_vec()],
        vec![b"demo".to_vec(), b"--push".to_vec(), b"--wipe".to_vec()],
        vec![b"scan".to_vec(), b"-r".to_vec(), b"-e".to_vec(), b"pat".to_vec(), b"/dir".to_vec()],
        vec![b"scan".to_vec(), b"-R".to_vec(), b"pat".to_vec()],
        vec![b"walk".to_vec(), b"/a".to_vec(), b"-name".to_vec(), b"x".to_vec(), b"-purge".to_vec()],
        vec![b"tool".to_vec(), b"-C".to_vec(), b"/d".to_vec(), b"show".to_vec(), b"--brief".to_vec()],
        vec![b"tool".to_vec(), b"send".to_vec(), b"h.invalid".to_vec()],
        vec![b"tool".to_vec(), b"set".to_vec(), b"on".to_vec(), b"/f".to_vec()],
        vec![b"tool".to_vec(), b"drop".to_vec()],
        vec![b"get".to_vec(), b"HTTPS://h.invalid/a".to_vec()],
    ];
    let (st_full, full_entries) = decode_response(&handle_request(&encode_request(&full, &stages)));
    assert_eq!(st_full, STATUS_OK);

    let mut non_unknown_sub = 0usize;
    for _ in 0..300 {
        let sub = shrink_table(&mut rng, &full);
        let (st_sub, sub_entries) = decode_response(&handle_request(&encode_request(&sub, &stages)));
        assert_eq!(st_sub, STATUS_OK);
        for (ef, es) in full_entries.iter().zip(sub_entries.iter()) {
            if es.class != CLASS_UNKNOWN {
                non_unknown_sub += 1;
                assert_eq!(ef, es, "P4 failed on spec 9.1 sub-table");
            }
        }
    }
    assert!(non_unknown_sub > 500);
}

#[test]
fn test_p7_fuzz_arbitrary_and_mutated_bodies() {
    let mut rng = Rng::new(0xF00D_FACE_DEAD_BEEF);
    let seed_table = spec_9_1_table();
    let seed_valid = encode_request(
        &seed_table,
        &[
            vec![b"demo".to_vec(), b"--head=@a".to_vec(), b"-n5".to_vec()],
            vec![b"scan".to_vec(), b"-r".to_vec(), b"pat".to_vec(), b"/d".to_vec()],
        ],
    );

    // 1. 10,000 completely random bodies of lengths 0..=512 plus some up to 262,144
    for iter in 0..10_000 {
        let len = if iter % 500 == 0 {
            MAX_FRAME_LEN
        } else if iter % 50 == 0 {
            1 + rng.usize(4096)
        } else {
            rng.usize(256)
        };
        let mut buf = vec![0u8; len];
        if iter % 3 == 0 && len > 0 {
            buf[0] = OP_EVAL; // bias towards exercising decoder
            for b in &mut buf[1..] {
                *b = rng.byte();
            }
        } else {
            for b in &mut buf {
                *b = rng.byte();
            }
        }
        let r1 = handle_request(&buf);
        let r2 = handle_request(&buf);
        assert_eq!(r1, r2, "P7 non-deterministic");
        let (st, _) = decode_response(&r1);
        assert!(st <= STATUS_BAD_TABLE);
    }

    // 2. 10,000 structured mutations of a valid complex request
    for _ in 0..10_000 {
        let mut buf = seed_valid.clone();
        let edits = 1 + rng.usize(5);
        for _ in 0..edits {
            match rng.usize(4) {
                0 if !buf.is_empty() => {
                    let idx = rng.usize(buf.len());
                    buf[idx] ^= 1 << rng.usize(8);
                }
                1 if !buf.is_empty() => {
                    let idx = rng.usize(buf.len());
                    buf[idx] = rng.byte();
                }
                2 if buf.len() > 1 => {
                    let new_len = rng.usize(buf.len());
                    buf.truncate(new_len);
                }
                _ => {
                    let extra = rng.usize(8);
                    for _ in 0..extra {
                        buf.push(rng.byte());
                    }
                }
            }
        }
        let r1 = handle_request(&buf);
        let r2 = handle_request(&buf);
        assert_eq!(r1, r2);
        let (st, _) = decode_response(&r1);
        assert!(st <= STATUS_BAD_TABLE);
    }
}
