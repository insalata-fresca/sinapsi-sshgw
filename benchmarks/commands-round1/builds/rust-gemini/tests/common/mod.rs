#![forbid(unsafe_code)]
#![allow(dead_code)]

use commands::proto::{
    AF_TARGET, ARG_HOST, ARG_NUMBER, ARG_PATH, ARG_TEXT, ARG_URL, ARG_WORD, KIND_GROUP, KIND_LEAF,
    MODE_ATTACHED, MODE_EITHER, MODE_NONE, MODE_OPTIONAL, MODE_SEPARATE, NF_DASHDASH,
    NF_INTERLEAVE, NF_NEEDS_SELECTOR, NF_PIPE_STDIN, NF_RECURSES, NF_SENDS, NF_STDIN,
    NF_WORD_STYLE, OF_FILLS_FIRST, OF_FOLLOWS, OF_RECURSES, OF_REPEATABLE, OF_SELECTOR, OF_SENDS,
    OP_EVAL, PathHit, STATUS_OK, StageEntry,
};

#[derive(Clone, Debug)]
pub struct ArgSpec {
    pub kind: u8,
    pub flags: u8,
    pub seps: Vec<u8>,
    pub words: Vec<Vec<u8>>,
}

impl ArgSpec {
    pub fn new(kind: u8) -> Self {
        Self {
            kind,
            flags: 0,
            seps: Vec::new(),
            words: Vec::new(),
        }
    }
    pub fn target(mut self) -> Self {
        self.flags |= AF_TARGET;
        self
    }
    pub fn seps(mut self, s: &[u8]) -> Self {
        self.seps = s.to_vec();
        self
    }
    pub fn words(mut self, ws: &[&[u8]]) -> Self {
        self.words = ws.iter().map(|w| w.to_vec()).collect();
        self
    }
}

#[derive(Clone, Debug)]
pub struct OptSpec {
    pub name: Vec<u8>,
    pub mode: u8,
    pub effect: u8,
    pub flags: u8,
    pub arg: Option<ArgSpec>,
}

impl OptSpec {
    pub fn none(name: &[u8]) -> Self {
        Self {
            name: name.to_vec(),
            mode: MODE_NONE,
            effect: 0,
            flags: 0,
            arg: None,
        }
    }
    pub fn with_arg(name: &[u8], mode: u8, arg: ArgSpec) -> Self {
        Self {
            name: name.to_vec(),
            mode,
            effect: 0,
            flags: 0,
            arg: Some(arg),
        }
    }
    pub fn flags(mut self, f: u8) -> Self {
        self.flags |= f;
        self
    }
    pub fn effect(mut self, e: u8) -> Self {
        self.effect = e;
        self
    }
}

#[derive(Clone, Debug)]
pub struct NodeSpec {
    pub path: Vec<Vec<u8>>,
    pub kind: u8,
    pub effect: u8,
    pub flags: u8,
    pub min: u16,
    pub max: u16,
    pub slots: Vec<ArgSpec>,
    pub options: Vec<OptSpec>,
}

impl NodeSpec {
    pub fn leaf(path: &[&[u8]]) -> Self {
        Self {
            path: path.iter().map(|p| p.to_vec()).collect(),
            kind: KIND_LEAF,
            effect: 0,
            flags: 0,
            min: 0,
            max: 0,
            slots: Vec::new(),
            options: Vec::new(),
        }
    }
    pub fn group(path: &[&[u8]]) -> Self {
        Self {
            path: path.iter().map(|p| p.to_vec()).collect(),
            kind: KIND_GROUP,
            effect: 0,
            flags: 0,
            min: 0,
            max: 0,
            slots: Vec::new(),
            options: Vec::new(),
        }
    }
    pub fn flags(mut self, f: u8) -> Self {
        self.flags |= f;
        self
    }
    pub fn effect(mut self, e: u8) -> Self {
        self.effect = e;
        self
    }
    pub fn range(mut self, min: u16, max: u16) -> Self {
        self.min = min;
        self.max = max;
        self
    }
    pub fn slots(mut self, s: Vec<ArgSpec>) -> Self {
        self.slots = s;
        self
    }
    pub fn options(mut self, o: Vec<OptSpec>) -> Self {
        self.options = o;
        self
    }
}

#[derive(Clone, Debug)]
pub struct TableSpec {
    pub verb_dirs: Vec<Vec<u8>>,
    pub nodes: Vec<NodeSpec>,
}

fn push_u16(out: &mut Vec<u8>, v: u16) {
    out.extend_from_slice(&v.to_be_bytes());
}

fn push_bytes(out: &mut Vec<u8>, b: &[u8]) {
    push_u16(out, b.len() as u16);
    out.extend_from_slice(b);
}

fn push_arg(out: &mut Vec<u8>, a: &ArgSpec) {
    out.push(a.kind);
    out.push(a.flags);
    push_bytes(out, &a.seps);
    push_u16(out, a.words.len() as u16);
    for w in &a.words {
        push_bytes(out, w);
    }
}

pub fn encode_request(table: &TableSpec, stages: &[Vec<Vec<u8>>]) -> Vec<u8> {
    let mut out = Vec::new();
    out.push(OP_EVAL);
    push_u16(&mut out, table.verb_dirs.len() as u16);
    for d in &table.verb_dirs {
        push_bytes(&mut out, d);
    }
    push_u16(&mut out, table.nodes.len() as u16);
    for n in &table.nodes {
        push_u16(&mut out, n.path.len() as u16);
        for pw in &n.path {
            push_bytes(&mut out, pw);
        }
        out.push(n.kind);
        out.push(n.effect);
        out.push(n.flags);
        push_u16(&mut out, n.min);
        push_u16(&mut out, n.max);
        push_u16(&mut out, n.slots.len() as u16);
        for s in &n.slots {
            push_arg(&mut out, s);
        }
        push_u16(&mut out, n.options.len() as u16);
        for o in &n.options {
            push_bytes(&mut out, &o.name);
            out.push(o.mode);
            out.push(o.effect);
            out.push(o.flags);
            if o.mode != MODE_NONE {
                let arg = o.arg.as_ref().expect("non-NONE mode requires arg");
                push_arg(&mut out, arg);
            }
        }
    }
    push_u16(&mut out, stages.len() as u16);
    for st in stages {
        push_u16(&mut out, st.len() as u16);
        for w in st {
            push_bytes(&mut out, w);
        }
    }
    out
}

pub fn decode_response(resp: &[u8]) -> (u8, Vec<StageEntry>) {
    assert!(!resp.is_empty(), "empty response");
    let status = resp[0];
    if status != STATUS_OK {
        assert_eq!(resp.len(), 1, "non-OK response must be 1 byte");
        return (status, Vec::new());
    }
    let mut pos = 1;
    let count = u16::from_be_bytes([resp[pos], resp[pos + 1]]) as usize;
    pos += 2;
    let mut entries = Vec::with_capacity(count);
    for _ in 0..count {
        let class = resp[pos];
        let code = resp[pos + 1];
        let detail = resp[pos + 2];
        let word = u16::from_be_bytes([resp[pos + 3], resp[pos + 4]]);
        let pcount = u16::from_be_bytes([resp[pos + 5], resp[pos + 6]]) as usize;
        pos += 7;
        let mut paths = Vec::with_capacity(pcount);
        for _ in 0..pcount {
            let pw = u16::from_be_bytes([resp[pos], resp[pos + 1]]);
            let po = u16::from_be_bytes([resp[pos + 2], resp[pos + 3]]);
            let pf = resp[pos + 4];
            pos += 5;
            paths.push(PathHit {
                word: pw,
                offset: po,
                flags: pf,
            });
        }
        entries.push(StageEntry {
            class,
            code,
            detail,
            word,
            paths,
        });
    }
    assert_eq!(pos, resp.len(), "trailing bytes in response");
    (status, entries)
}

/// Builds the exact table from Section 9.1 of commands-spec.md.
pub fn spec_9_1_table() -> TableSpec {
    TableSpec {
        verb_dirs: vec![b"/demo/bin".to_vec()],
        nodes: vec![
            NodeSpec::leaf(&[b"demo"])
                .flags(NF_DASHDASH | NF_INTERLEAVE | NF_STDIN)
                .range(0, 3)
                .slots(vec![ArgSpec::new(ARG_PATH)])
                .options(vec![
                    OptSpec::none(b"-a"),
                    OptSpec::none(b"-b").flags(OF_REPEATABLE),
                    OptSpec::with_arg(b"-n", MODE_EITHER, ArgSpec::new(ARG_NUMBER)),
                    OptSpec::with_arg(b"-x", MODE_SEPARATE, ArgSpec::new(ARG_TEXT)),
                    OptSpec::none(b"--alpha"),
                    OptSpec::none(b"--alpha-two"),
                    OptSpec::with_arg(
                        b"--mode",
                        MODE_EITHER,
                        ArgSpec::new(ARG_WORD).words(&[b"fast", b"slow"]),
                    ),
                    OptSpec::with_arg(
                        b"--color",
                        MODE_OPTIONAL,
                        ArgSpec::new(ARG_WORD).words(&[b"never", b"auto"]),
                    ),
                    OptSpec::with_arg(b"--from", MODE_ATTACHED, ArgSpec::new(ARG_PATH)),
                    OptSpec::with_arg(
                        b"--head",
                        MODE_EITHER,
                        ArgSpec::new(ARG_TEXT).seps(b"@="),
                    ),
                    OptSpec::none(b"--push").flags(OF_SENDS),
                    OptSpec::with_arg(b"--save", MODE_SEPARATE, ArgSpec::new(ARG_PATH)).effect(1),
                    OptSpec::none(b"--wipe").effect(2),
                    OptSpec::none(b"--unsafe").effect(3),
                ]),
            NodeSpec::leaf(&[b"scan"])
                .flags(NF_INTERLEAVE | NF_STDIN | NF_PIPE_STDIN)
                .range(1, 512)
                .slots(vec![
                    ArgSpec::new(ARG_TEXT),
                    ArgSpec::new(ARG_PATH).target(),
                ])
                .options(vec![
                    OptSpec::none(b"-r").flags(OF_RECURSES),
                    OptSpec::none(b"-R").flags(OF_RECURSES | OF_FOLLOWS),
                    OptSpec::with_arg(b"-e", MODE_EITHER, ArgSpec::new(ARG_TEXT))
                        .flags(OF_REPEATABLE | OF_FILLS_FIRST),
                ]),
            NodeSpec::leaf(&[b"walk"])
                .flags(NF_INTERLEAVE | NF_WORD_STYLE | NF_RECURSES)
                .range(0, 16)
                .slots(vec![ArgSpec::new(ARG_PATH).target()])
                .options(vec![
                    OptSpec::none(b"-a"),
                    OptSpec::none(b"-b"),
                    OptSpec::with_arg(b"-name", MODE_SEPARATE, ArgSpec::new(ARG_TEXT))
                        .flags(OF_REPEATABLE),
                    OptSpec::none(b"-follow").flags(OF_FOLLOWS),
                    OptSpec::none(b"-purge").effect(2),
                ]),
            NodeSpec::group(&[b"tool"]).options(vec![
                OptSpec::with_arg(b"-C", MODE_SEPARATE, ArgSpec::new(ARG_PATH)),
                OptSpec::none(b"--quiet"),
            ]),
            NodeSpec::leaf(&[b"tool", b"show"])
                .flags(NF_NEEDS_SELECTOR)
                .range(0, 1)
                .slots(vec![ArgSpec::new(ARG_TEXT)])
                .options(vec![
                    OptSpec::none(b"--brief").flags(OF_SELECTOR),
                    OptSpec::none(b"--long"),
                ]),
            NodeSpec::leaf(&[b"tool", b"send"])
                .flags(NF_SENDS)
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_HOST)]),
            NodeSpec::leaf(&[b"tool", b"set"])
                .effect(1)
                .range(1, 2)
                .slots(vec![
                    ArgSpec::new(ARG_WORD).words(&[b"on", b"off"]),
                    ArgSpec::new(ARG_PATH),
                ]),
            NodeSpec::leaf(&[b"tool", b"drop"]).effect(3).range(0, 0),
            NodeSpec::leaf(&[b"get"])
                .range(1, 1)
                .slots(vec![ArgSpec::new(ARG_URL).words(&[b"https"])]),
        ],
    }
}

pub fn frame_bytes(body: &[u8]) -> Vec<u8> {
    let mut f = Vec::with_capacity(4 + body.len());
    f.extend_from_slice(&(body.len() as u32).to_be_bytes());
    f.extend_from_slice(body);
    f
}
