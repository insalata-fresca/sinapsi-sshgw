use crate::table::*;

#[derive(Clone, Copy)]
#[repr(u8)]
pub enum Code {
    UnknownVerb = 1, VerbDirectory, UnknownSubcommand, MissingSubcommand,
    UnknownOption, UnexpectedValue, MissingValue, ValueForm, OptionLikeValue,
    RepeatedOption, DashdashRefused, OptionAfterOperand, BadArgument,
    TooFewOperands, TooManyOperands, CandidateLimit,
    ForbiddenEffect, SelectorMissing, SendsAfterPipe, FollowsLinks, NoTarget,
}
use Code::*;

pub struct Stop {
    pub code: Code,
    pub word: u16,
    pub detail: u8,
}

impl Code {
    fn at(self, word: usize) -> Stop {
        Stop { code: self, word: word as u16, detail: 0 }
    }
    fn global(self) -> Stop { self.at(u16::MAX as usize) }
}

pub struct Answer {
    pub class: u8,
    pub paths: Vec<(u16, u16, bool)>,
}

fn verb<'a>(w: Bytes<'a>, dirs: &[Bytes]) -> Result<Bytes<'a>, Stop> {
    let Some(i) = w.iter().rposition(|&b| b == b'/') else { return Ok(w) };
    // A root directory contributes exactly one slash.
    let allowed = dirs.iter().any(|&d| if d == b"/" { i == 0 } else { d == &w[..i] });
    if !allowed { return Err(VerbDirectory.at(0)); }
    Ok(&w[i+1..])
}

fn option_like(w: &[u8]) -> bool {
    w.len() >= 2 && w[0] == b'-'
}

#[derive(Default)]
struct Reading<'a> {
    effect: u8,
    forbidden: Option<usize>,
    node_flags: u8,
    opt_flags: u8,
    seen: u128, // option indices on this node, 0..128
    args: Vec<Option<(usize, &'a Arg<'a>)>>, // indexed by word, in candidate order
}

impl<'a> Reading<'a> {
    fn effect(&mut self, effect: u8, i: usize) {
        self.effect = self.effect.max(effect);
        if effect == 3 { self.forbidden.get_or_insert(i); }
    }

    fn enter(&mut self, node: &Node, i: usize) {
        self.effect(node.effect, i);
        self.node_flags |= node.flags;
        self.seen = 0;
    }

    fn option(&mut self, node: &'a Node, t: &[Bytes], i: usize) -> Result<usize, Stop> {
        let w = t[i];
        let long = w.starts_with(b"--") || node.flags & WORD_STYLE != 0;
        for j in 1..w.len() {
            let short = [b'-', w[j]];
            let (name, attached) = if long {
                let eq = w.iter().position(|&b| b == b'=');
                (&w[..eq.unwrap_or(w.len())], eq.map(|p| p + 1))
            } else {
                (short.as_slice(), (j + 1 < w.len()).then_some(j + 1))
            };
            let index = node.options.binary_search_by(|o| o.name.cmp(name))
                .map_err(|_| Stop { detail: if long { 0 } else { w[j] }, ..UnknownOption.at(i) })?;
            let o = &node.options[index];
            let bit = 1u128 << index;
            if self.seen & bit != 0 && o.flags & REPEATABLE == 0 {
                return Err(RepeatedOption.at(i));
            }
            self.seen |= bit;
            self.effect(o.effect, i);
            self.opt_flags |= o.flags;

            let Some(arg) = &o.arg else {
                if !long { continue; }
                if attached.is_some() { return Err(UnexpectedValue.at(i)); }
                return Ok(i + 1);
            };
            let (word, offset) = match attached {
                Some(b) => {
                    if o.mode == SEPARATE || !long && w[b] == b'=' {
                        return Err(ValueForm.at(i));
                    }
                    (i, b)
                }
                None if o.mode == OPTIONAL => return Ok(i + 1),
                None if o.mode == ATTACHED => return Err(MissingValue.at(i)),
                None => {
                    let v = t.get(i+1).ok_or(MissingValue.at(i))?;
                    if option_like(v) { return Err(OptionLikeValue.at(i+1)); }
                    (i+1, 0)
                }
            };
            if !arg.fits(&t[word][offset..], node) { return Err(BadArgument.at(word)); }
            self.args[word] = Some((offset, arg));
            return Ok(word + 1);
        }
        Ok(i + 1)
    }

    fn operands(&mut self, leaf: &'a Node, t: &[Bytes], ops: &[usize]) -> Result<(), Stop> {
        let shift = usize::from(self.opt_flags & FILLS_FIRST != 0);
        let count = ops.len() + shift;
        if count < leaf.min { return Err(TooFewOperands.global()); }
        // FILLS_FIRST implies slots, thus max >= 1.
        if count > leaf.max { return Err(TooManyOperands.at(ops[leaf.max - shift])); }
        for (x, &i) in ops.iter().enumerate() {
            let slot = &leaf.slots[(x + shift).min(leaf.slots.len() - 1)];
            if !slot.fits(t[i], leaf) { return Err(BadArgument.at(i)); }
            self.args[i] = Some((0, slot));
        }
        Ok(())
    }

    fn finish(self, leaf: &Node, pos: usize, t: &[Bytes]) -> Result<Answer, Stop> {
        let recurses = self.node_flags & RECURSES != 0 || self.opt_flags & OPT_RECURSES != 0;
        let mut target = false;
        let mut paths = Vec::new();
        let mut candidate = |word: usize, offset: usize, recursive| {
            if paths.len() == 64 { return Err(CandidateLimit.global()); }
            paths.push((word as u16, offset as u16, recursive));
            Ok(())
        };
        for (i, arg) in self.args.into_iter().enumerate() {
            let Some((b, arg)) = arg else { continue };
            let v = &t[i][b..];
            if arg.kind == PATH && v != b"-" {
                target |= arg.target;
                candidate(i, b, recurses && arg.target)?;
            }
            if arg.seps.is_empty() { continue; }
            for (j, c) in v.iter().enumerate() {
                if j + 1 < v.len() && arg.seps.contains(c) {
                    candidate(i, b + j + 1, false)?;
                }
            }
        }
        if let Some(i) = self.forbidden { return Err(ForbiddenEffect.at(i)); }
        if self.node_flags & NEEDS_SELECTOR != 0 && self.opt_flags & SELECTOR == 0 {
            return Err(SelectorMissing.global());
        }
        if pos > 0 && (self.node_flags & SENDS != 0 || self.opt_flags & OPT_SENDS != 0) {
            return Err(SendsAfterPipe.global());
        }
        let pipe_only = !target && pos > 0 && leaf.flags & PIPE_STDIN != 0;
        if recurses && !pipe_only {
            if self.opt_flags & FOLLOWS != 0 { return Err(FollowsLinks.global()); }
            if !target { return Err(NoTarget.global()); }
        }
        Ok(Answer { class: self.effect, paths })
    }
}

pub fn evaluate(req: &Request, pos: usize, t: &[Bytes]) -> Result<Answer, Stop> {
    let lookup = |path: &Words| req.nodes.binary_search_by(|n| n.path.cmp(path))
        .ok().map(|idx| &req.nodes[idx]);
    let mut path = vec![verb(t[0], &req.dirs)?];
    let mut node = lookup(&path).ok_or(UnknownVerb.at(0))?;
    let mut reading = Reading { args: vec![None; t.len()], ..Reading::default() };
    reading.enter(node, 0);
    let mut ended = false;
    let mut ops = Vec::new();
    let mut i = 1;
    while i < t.len() {
        let w = t[i];
        if !ended && option_like(w) {
            if !ops.is_empty() && node.flags & INTERLEAVE == 0 {
                return Err(OptionAfterOperand.at(i));
            }
            if w != b"--" {
                i = reading.option(node, t, i)?;
                continue;
            }
            if node.group || node.flags & DASHDASH == 0 { return Err(DashdashRefused.at(i)); }
            ended = true;
        } else if node.group {
            path.push(w);
            node = lookup(&path).ok_or(UnknownSubcommand.at(i))?;
            reading.enter(node, i);
        } else {
            ops.push(i);
        }
        i += 1;
    }
    if node.group { return Err(MissingSubcommand.global()); }
    reading.operands(node, t, &ops)?;
    reading.finish(node, pos, t)
}
