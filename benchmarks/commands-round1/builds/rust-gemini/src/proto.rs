#![forbid(unsafe_code)]

pub const MAX_FRAME_LEN: usize = 262_144;
pub const OP_EVAL: u8 = 0x01;

// Response statuses (Section 7.3)
pub const STATUS_OK: u8 = 0x00;
pub const STATUS_MALFORMED: u8 = 0x01;
pub const STATUS_UNKNOWN_OPCODE: u8 = 0x02;
pub const STATUS_LIMIT_EXCEEDED: u8 = 0x03;
pub const STATUS_BAD_TABLE: u8 = 0x04;

// Stage classes (Section 2)
pub const CLASS_READ: u8 = 0;
pub const CLASS_REVERSIBLE: u8 = 1;
pub const CLASS_IRREVERSIBLE: u8 = 2;
pub const CLASS_FORBIDDEN: u8 = 3;
pub const CLASS_UNKNOWN: u8 = 4;

// Reason codes (Section 6)
pub const CODE_UNDERSTOOD: u8 = 0x00;
pub const CODE_UNKNOWN_VERB: u8 = 0x01;
pub const CODE_VERB_DIRECTORY: u8 = 0x02;
pub const CODE_UNKNOWN_SUBCOMMAND: u8 = 0x03;
pub const CODE_MISSING_SUBCOMMAND: u8 = 0x04;
pub const CODE_UNKNOWN_OPTION: u8 = 0x05;
pub const CODE_UNEXPECTED_VALUE: u8 = 0x06;
pub const CODE_MISSING_VALUE: u8 = 0x07;
pub const CODE_VALUE_FORM: u8 = 0x08;
pub const CODE_OPTION_LIKE_VALUE: u8 = 0x09;
pub const CODE_REPEATED_OPTION: u8 = 0x0A;
pub const CODE_DASHDASH_REFUSED: u8 = 0x0B;
pub const CODE_OPTION_AFTER_OPERAND: u8 = 0x0C;
pub const CODE_BAD_ARGUMENT: u8 = 0x0D;
pub const CODE_TOO_FEW_OPERANDS: u8 = 0x0E;
pub const CODE_TOO_MANY_OPERANDS: u8 = 0x0F;
pub const CODE_CANDIDATE_LIMIT: u8 = 0x10;
pub const CODE_FORBIDDEN_EFFECT: u8 = 0x11;
pub const CODE_SELECTOR_MISSING: u8 = 0x12;
pub const CODE_SENDS_AFTER_PIPE: u8 = 0x13;
pub const CODE_FOLLOWS_LINKS: u8 = 0x14;
pub const CODE_NO_TARGET: u8 = 0x15;

pub const WORD_NONE: u16 = 0xFFFF;

// Node kind
pub const KIND_LEAF: u8 = 0;
pub const KIND_GROUP: u8 = 1;

// Node flags
pub const NF_DASHDASH: u8 = 1 << 0;
pub const NF_INTERLEAVE: u8 = 1 << 1;
pub const NF_WORD_STYLE: u8 = 1 << 2;
pub const NF_STDIN: u8 = 1 << 3;
pub const NF_SENDS: u8 = 1 << 4;
pub const NF_RECURSES: u8 = 1 << 5;
pub const NF_NEEDS_SELECTOR: u8 = 1 << 6;
pub const NF_PIPE_STDIN: u8 = 1 << 7;

// Option mode
pub const MODE_NONE: u8 = 0;
pub const MODE_ATTACHED: u8 = 1;
pub const MODE_SEPARATE: u8 = 2;
pub const MODE_EITHER: u8 = 3;
pub const MODE_OPTIONAL: u8 = 4;

// Option flags
pub const OF_REPEATABLE: u8 = 1 << 0;
pub const OF_SENDS: u8 = 1 << 1;
pub const OF_RECURSES: u8 = 1 << 2;
pub const OF_FOLLOWS: u8 = 1 << 3;
pub const OF_SELECTOR: u8 = 1 << 4;
pub const OF_FILLS_FIRST: u8 = 1 << 5;
pub const OF_RESERVED_MASK: u8 = 0xC0;

// Arg kind
pub const ARG_PATH: u8 = 1;
pub const ARG_NUMBER: u8 = 2;
pub const ARG_WORD: u8 = 3;
pub const ARG_HOST: u8 = 4;
pub const ARG_URL: u8 = 5;
pub const ARG_TEXT: u8 = 6;

// Arg flags
pub const AF_TARGET: u8 = 1 << 0;
pub const AF_RESERVED_MASK: u8 = 0xFE;

// Output path flags
pub const PF_RECURSIVE: u8 = 1 << 0;

// Limits (Section 7.4 & 4.5)
pub const MAX_VERB_DIRS: usize = 8;
pub const MAX_VERB_DIR_LEN: usize = 256;
pub const MAX_NODES: usize = 512;
pub const MAX_NODE_PATH_WORDS: usize = 4;
pub const MAX_NODE_OPTIONS: usize = 128;
pub const MAX_TOTAL_OPTIONS: usize = 4_096;
pub const MAX_NAME_LEN: usize = 64;
pub const MAX_SLOTS: usize = 4;
pub const MAX_SEPS_LEN: usize = 4;
pub const MAX_ARG_WORDS: usize = 64;
pub const MAX_TOTAL_ARG_WORDS: usize = 2_048;
pub const MAX_STAGES: usize = 16;
pub const MAX_TOTAL_STAGE_WORDS: usize = 512;
pub const MAX_STAGE_WORD_LEN: usize = 4_096;
pub const MAX_TOTAL_STAGE_BYTES: usize = 24_576;
pub const MAX_CANDIDATES: usize = 64;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Request<'a> {
    pub verb_dirs: Vec<&'a [u8]>,
    pub nodes: Vec<Node<'a>>,
    pub stages: Vec<Vec<&'a [u8]>>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Node<'a> {
    pub path: Vec<&'a [u8]>,
    pub kind: u8,
    pub effect: u8,
    pub flags: u8,
    pub min: u16,
    pub max: u16,
    pub slots: Vec<Arg<'a>>,
    pub options: Vec<OptionDef<'a>>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OptionDef<'a> {
    pub name: &'a [u8],
    pub mode: u8,
    pub effect: u8,
    pub flags: u8,
    pub arg: Option<Arg<'a>>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Arg<'a> {
    pub kind: u8,
    pub flags: u8,
    pub seps: &'a [u8],
    pub words: Vec<&'a [u8]>,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct PathHit {
    pub word: u16,
    pub offset: u16,
    pub flags: u8,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct StageEntry {
    pub class: u8,
    pub code: u8,
    pub detail: u8,
    pub word: u16,
    pub paths: Vec<PathHit>,
}

impl StageEntry {
    pub fn unknown(code: u8, detail: u8, word: u16) -> Self {
        Self {
            class: CLASS_UNKNOWN,
            code,
            detail,
            word,
            paths: Vec::new(),
        }
    }

    pub fn forbidden(code: u8, word: u16) -> Self {
        Self {
            class: CLASS_FORBIDDEN,
            code,
            detail: 0,
            word,
            paths: Vec::new(),
        }
    }
}

struct Decoder<'a> {
    buf: &'a [u8],
    pos: usize,
    limit_exceeded: bool,
    total_options: usize,
    total_arg_words: usize,
    total_stage_words: usize,
    total_stage_bytes: usize,
}

impl<'a> Decoder<'a> {
    fn new(buf: &'a [u8]) -> Self {
        Self {
            buf,
            pos: 1,
            limit_exceeded: false,
            total_options: 0,
            total_arg_words: 0,
            total_stage_words: 0,
            total_stage_bytes: 0,
        }
    }

    fn read_u8(&mut self) -> Result<u8, ()> {
        let b = *self.buf.get(self.pos).ok_or(())?;
        self.pos += 1;
        Ok(b)
    }

    fn read_u16(&mut self) -> Result<u16, ()> {
        let end = self.pos.checked_add(2).ok_or(())?;
        let slice = self.buf.get(self.pos..end).ok_or(())?;
        self.pos = end;
        Ok(u16::from_be_bytes([slice[0], slice[1]]))
    }

    fn read_bytes(&mut self) -> Result<&'a [u8], ()> {
        let len = self.read_u16()? as usize;
        let end = self.pos.checked_add(len).ok_or(())?;
        let slice = self.buf.get(self.pos..end).ok_or(())?;
        self.pos = end;
        Ok(slice)
    }

    fn read_arg(&mut self, store: bool) -> Result<Option<Arg<'a>>, ()> {
        let kind = self.read_u8()?;
        let flags = self.read_u8()?;
        if !(ARG_PATH..=ARG_TEXT).contains(&kind) || (flags & AF_RESERVED_MASK) != 0 {
            return Err(());
        }
        let seps = self.read_bytes()?;
        if seps.len() > MAX_SEPS_LEN {
            self.limit_exceeded = true;
        }
        let words_count = self.read_u16()? as usize;
        if words_count > MAX_ARG_WORDS {
            self.limit_exceeded = true;
        }
        self.total_arg_words = self.total_arg_words.saturating_add(words_count);
        if self.total_arg_words > MAX_TOTAL_ARG_WORDS {
            self.limit_exceeded = true;
        }
        let mut words = if store && !self.limit_exceeded {
            Vec::with_capacity(words_count)
        } else {
            Vec::new()
        };
        for _ in 0..words_count {
            let w = self.read_bytes()?;
            if w.len() > MAX_NAME_LEN {
                self.limit_exceeded = true;
            }
            if store && !self.limit_exceeded {
                words.push(w);
            }
        }
        if store && !self.limit_exceeded {
            Ok(Some(Arg {
                kind,
                flags,
                seps,
                words,
            }))
        } else {
            Ok(None)
        }
    }

    fn read_option(&mut self, store: bool) -> Result<Option<OptionDef<'a>>, ()> {
        let name = self.read_bytes()?;
        if name.len() > MAX_NAME_LEN {
            self.limit_exceeded = true;
        }
        let mode = self.read_u8()?;
        let effect = self.read_u8()?;
        let flags = self.read_u8()?;
        if mode > MODE_OPTIONAL || effect > 3 || (flags & OF_RESERVED_MASK) != 0 {
            return Err(());
        }
        let arg = if mode != MODE_NONE {
            self.read_arg(store && !self.limit_exceeded)?
        } else {
            None
        };
        if store && !self.limit_exceeded {
            Ok(Some(OptionDef {
                name,
                mode,
                effect,
                flags,
                arg,
            }))
        } else {
            Ok(None)
        }
    }

    fn read_node(&mut self, store: bool) -> Result<Option<Node<'a>>, ()> {
        let path_count = self.read_u16()? as usize;
        if path_count == 0 {
            return Err(());
        }
        if path_count > MAX_NODE_PATH_WORDS {
            self.limit_exceeded = true;
        }
        let mut path = if store && !self.limit_exceeded {
            Vec::with_capacity(path_count)
        } else {
            Vec::new()
        };
        for _ in 0..path_count {
            let w = self.read_bytes()?;
            if w.len() > MAX_NAME_LEN {
                self.limit_exceeded = true;
            }
            if store && !self.limit_exceeded {
                path.push(w);
            }
        }
        let kind = self.read_u8()?;
        let effect = self.read_u8()?;
        let flags = self.read_u8()?;
        if kind > KIND_GROUP || effect > 3 {
            return Err(());
        }
        let min = self.read_u16()?;
        let max = self.read_u16()?;

        let slots_count = self.read_u16()? as usize;
        if slots_count > MAX_SLOTS {
            self.limit_exceeded = true;
        }
        let mut slots = if store && !self.limit_exceeded {
            Vec::with_capacity(slots_count)
        } else {
            Vec::new()
        };
        for _ in 0..slots_count {
            if let Some(arg) = self.read_arg(store && !self.limit_exceeded)? {
                slots.push(arg);
            }
        }

        let opts_count = self.read_u16()? as usize;
        if opts_count > MAX_NODE_OPTIONS {
            self.limit_exceeded = true;
        }
        self.total_options = self.total_options.saturating_add(opts_count);
        if self.total_options > MAX_TOTAL_OPTIONS {
            self.limit_exceeded = true;
        }
        let mut options = if store && !self.limit_exceeded {
            Vec::with_capacity(opts_count)
        } else {
            Vec::new()
        };
        for _ in 0..opts_count {
            if let Some(opt) = self.read_option(store && !self.limit_exceeded)? {
                options.push(opt);
            }
        }

        if store && !self.limit_exceeded {
            Ok(Some(Node {
                path,
                kind,
                effect,
                flags,
                min,
                max,
                slots,
                options,
            }))
        } else {
            Ok(None)
        }
    }
}

/// Decodes the full payload, enforcing exact Section 7.3 precedence:
/// UNKNOWN_OPCODE -> MALFORMED (whole payload) -> LIMIT_EXCEEDED -> Ok.
pub fn decode_request<'a>(body: &'a [u8]) -> Result<Request<'a>, u8> {
    let Some(&op) = body.first() else {
        return Err(STATUS_MALFORMED);
    };
    if op != OP_EVAL {
        return Err(STATUS_UNKNOWN_OPCODE);
    }

    let mut dec = Decoder::new(body);
    let parse_res: Result<Request<'a>, ()> = (|| {
        let vd_count = dec.read_u16()? as usize;
        if vd_count > MAX_VERB_DIRS {
            dec.limit_exceeded = true;
        }
        let mut verb_dirs = if !dec.limit_exceeded {
            Vec::with_capacity(vd_count)
        } else {
            Vec::new()
        };
        for _ in 0..vd_count {
            let d = dec.read_bytes()?;
            if d.len() > MAX_VERB_DIR_LEN {
                dec.limit_exceeded = true;
            }
            if !dec.limit_exceeded {
                verb_dirs.push(d);
            }
        }

        let node_count = dec.read_u16()? as usize;
        if node_count > MAX_NODES {
            dec.limit_exceeded = true;
        }
        let mut nodes = if !dec.limit_exceeded {
            Vec::with_capacity(node_count)
        } else {
            Vec::new()
        };
        for _ in 0..node_count {
            if let Some(node) = dec.read_node(!dec.limit_exceeded)? {
                nodes.push(node);
            }
        }

        let stages_count = dec.read_u16()? as usize;
        if stages_count > MAX_STAGES {
            dec.limit_exceeded = true;
        }
        let mut stages = if !dec.limit_exceeded {
            Vec::with_capacity(stages_count)
        } else {
            Vec::new()
        };
        for _ in 0..stages_count {
            let word_count = dec.read_u16()? as usize;
            if word_count == 0 {
                return Err(());
            }
            dec.total_stage_words = dec.total_stage_words.saturating_add(word_count);
            if dec.total_stage_words > MAX_TOTAL_STAGE_WORDS {
                dec.limit_exceeded = true;
            }
            let mut stage = if !dec.limit_exceeded {
                Vec::with_capacity(word_count)
            } else {
                Vec::new()
            };
            for _ in 0..word_count {
                let w = dec.read_bytes()?;
                if w.len() > MAX_STAGE_WORD_LEN {
                    dec.limit_exceeded = true;
                }
                dec.total_stage_bytes = dec.total_stage_bytes.saturating_add(w.len());
                if dec.total_stage_bytes > MAX_TOTAL_STAGE_BYTES {
                    dec.limit_exceeded = true;
                }
                if !dec.limit_exceeded {
                    stage.push(w);
                }
            }
            if !dec.limit_exceeded {
                stages.push(stage);
            }
        }

        if dec.pos != dec.buf.len() {
            return Err(());
        }

        Ok(Request {
            verb_dirs,
            nodes,
            stages,
        })
    })();

    let req = match parse_res {
        Ok(r) => r,
        Err(()) => return Err(STATUS_MALFORMED),
    };
    if dec.limit_exceeded {
        return Err(STATUS_LIMIT_EXCEEDED);
    }
    Ok(req)
}

pub fn encode_ok_response(entries: &[StageEntry]) -> Vec<u8> {
    let path_total: usize = entries.iter().map(|e| e.paths.len()).sum();
    let mut out = Vec::with_capacity(3 + entries.len() * 7 + path_total * 5);
    out.push(STATUS_OK);
    out.extend_from_slice(&(entries.len() as u16).to_be_bytes());
    for e in entries {
        out.push(e.class);
        out.push(e.code);
        out.push(e.detail);
        out.extend_from_slice(&e.word.to_be_bytes());
        out.extend_from_slice(&(e.paths.len() as u16).to_be_bytes());
        for p in &e.paths {
            out.extend_from_slice(&p.word.to_be_bytes());
            out.extend_from_slice(&p.offset.to_be_bytes());
            out.push(p.flags);
        }
    }
    out
}
