#![forbid(unsafe_code)]

use std::collections::{BTreeMap, BTreeSet};

use crate::proto::{
    AF_TARGET, ARG_HOST, ARG_NUMBER, ARG_PATH, ARG_TEXT, ARG_URL, ARG_WORD, Arg,
    CODE_BAD_ARGUMENT, CODE_CANDIDATE_LIMIT, CODE_DASHDASH_REFUSED, CODE_FOLLOWS_LINKS,
    CODE_FORBIDDEN_EFFECT, CODE_MISSING_SUBCOMMAND, CODE_MISSING_VALUE, CODE_NO_TARGET,
    CODE_OPTION_AFTER_OPERAND, CODE_OPTION_LIKE_VALUE, CODE_REPEATED_OPTION,
    CODE_SELECTOR_MISSING, CODE_SENDS_AFTER_PIPE, CODE_TOO_FEW_OPERANDS, CODE_TOO_MANY_OPERANDS,
    CODE_UNDERSTOOD, CODE_UNEXPECTED_VALUE, CODE_UNKNOWN_OPTION, CODE_UNKNOWN_SUBCOMMAND,
    CODE_UNKNOWN_VERB, CODE_VALUE_FORM, CODE_VERB_DIRECTORY, KIND_LEAF, MAX_CANDIDATES,
    MODE_ATTACHED, MODE_EITHER, MODE_NONE, MODE_OPTIONAL, MODE_SEPARATE, NF_DASHDASH,
    NF_INTERLEAVE, NF_NEEDS_SELECTOR, NF_PIPE_STDIN, NF_RECURSES, NF_SENDS, NF_STDIN,
    NF_WORD_STYLE, Node, OF_FILLS_FIRST, OF_FOLLOWS, OF_RECURSES, OF_REPEATABLE, OF_SELECTOR,
    OF_SENDS, OptionDef, PF_RECURSIVE, PathHit, Request, StageEntry, WORD_NONE,
};

fn is_printable_no_space(b: u8) -> bool {
    (0x21..=0x7E).contains(&b)
}

fn is_opt_char(b: u8) -> bool {
    b.is_ascii_alphanumeric() || matches!(b, b'.' | b'_' | b'-')
}

fn is_valid_verb_dir(d: &[u8]) -> bool {
    if d.is_empty() || !d.iter().all(|&b| is_printable_no_space(b)) {
        return false;
    }
    if d == b"/" {
        return true;
    }
    if d[0] != b'/' {
        return false;
    }
    d[1..]
        .split(|&b| b == b'/')
        .all(|part| !part.is_empty() && part != b"." && part != b"..")
}

fn is_valid_path_word(w: &[u8]) -> bool {
    !w.is_empty()
        && w[0] != b'-'
        && w.iter()
            .all(|&b| is_printable_no_space(b) && b != b'/' && b != b'=')
}

fn is_valid_option_name(name: &[u8], word_style: bool) -> bool {
    if let Some(rest) = name.strip_prefix(b"--") {
        (1..=62).contains(&rest.len())
            && is_opt_char(rest[0])
            && rest[0] != b'-'
            && rest[1..].iter().all(|&b| is_opt_char(b))
    } else if let Some(rest) = name.strip_prefix(b"-") {
        if word_style {
            (1..=62).contains(&rest.len())
                && rest[0].is_ascii_alphanumeric()
                && rest[1..].iter().all(|&b| is_opt_char(b))
        } else {
            rest.len() == 1 && rest[0].is_ascii_alphanumeric()
        }
    } else {
        false
    }
}

fn is_valid_arg(arg: &Arg<'_>) -> bool {
    if (arg.flags & AF_TARGET) != 0 && arg.kind != ARG_PATH {
        return false;
    }
    if !arg.words.is_empty() && arg.kind != ARG_WORD && arg.kind != ARG_URL {
        return false;
    }
    !arg.words.iter().any(|w| w.is_empty())
}

/// Checks Section 3.2 rules on the entire table and returns a path -> node index map if valid.
pub fn validate_and_index_table<'a>(req: &'a Request<'a>) -> Option<BTreeMap<&'a [&'a [u8]], usize>> {
    if !req.verb_dirs.iter().all(|&d| is_valid_verb_dir(d)) {
        return None;
    }

    let mut node_map: BTreeMap<&'a [&'a [u8]], usize> = BTreeMap::new();
    for (idx, node) in req.nodes.iter().enumerate() {
        if !node.path.iter().all(|&w| is_valid_path_word(w)) {
            return None;
        }
        if node_map.insert(node.path.as_slice(), idx).is_some() {
            return None;
        }

        let has_fills_first = node
            .options
            .iter()
            .any(|o| (o.flags & OF_FILLS_FIRST) != 0);

        if node.kind == KIND_LEAF {
            if node.min > node.max
                || node.max > 512
                || node.slots.is_empty() != (node.max == 0)
                || (has_fills_first && node.slots.len() < 2)
            {
                return None;
            }
        } else if node.min != 0 || node.max != 0 || !node.slots.is_empty() || has_fills_first {
            return None;
        }

        if !node.slots.iter().all(is_valid_arg) {
            return None;
        }

        let word_style = (node.flags & NF_WORD_STYLE) != 0;
        let mut seen_opts: BTreeSet<&[u8]> = BTreeSet::new();
        for opt in &node.options {
            if !is_valid_option_name(opt.name, word_style) || !seen_opts.insert(opt.name) {
                return None;
            }
            if let Some(arg) = &opt.arg
                && !is_valid_arg(arg)
            {
                return None;
            }
        }
    }

    Some(node_map)
}

/// Section 3.1: IN(v, arg, node)
pub fn arg_matches(v: &[u8], arg: &Arg<'_>, node: &Node<'_>) -> bool {
    match arg.kind {
        ARG_PATH => !v.is_empty() && (v != b"-" || (node.flags & NF_STDIN) != 0),
        ARG_NUMBER => {
            let digits = match v.first() {
                Some(b'+') | Some(b'-') => &v[1..],
                _ => v,
            };
            (1..=18).contains(&digits.len()) && digits.iter().all(|b| b.is_ascii_digit())
        }
        ARG_WORD => arg.words.iter().any(|&w| w == v),
        ARG_HOST => {
            (1..=253).contains(&v.len())
                && (v[0].is_ascii_alphanumeric() || v[0] == b':')
                && v.iter().all(|&b| {
                    b.is_ascii_alphanumeric() || matches!(b, b'.' | b'_' | b':' | b'-')
                })
        }
        ARG_URL => {
            if !v.iter().all(|&b| {
                is_printable_no_space(b) && !matches!(b, b'{' | b'}' | b'[' | b']' | b'\\')
            }) {
                return false;
            }
            let Some(pos) = v.windows(3).position(|w| w == b"://") else {
                return false;
            };
            let scheme = &v[..pos];
            let rest = &v[pos + 3..];
            if rest.is_empty() {
                return false;
            }
            arg.words.iter().any(|&w| {
                w.len() == scheme.len()
                    && w.iter()
                        .zip(scheme.iter())
                        .all(|(&wb, &sb)| wb == sb.to_ascii_lowercase())
            })
        }
        ARG_TEXT => true,
        _ => false,
    }
}

struct UsedOpt {
    node_idx: usize,
    opt_idx: usize,
    word: u16,
}

struct ArgUse<'a> {
    word: u16,
    offset: u16,
    value: &'a [u8],
    arg: &'a Arg<'a>,
}

fn take_separate_value<'a>(
    words: &[&'a [u8]],
    opt_word_idx: usize,
    opt: &'a OptionDef<'a>,
    node: &Node<'a>,
    args: &mut Vec<ArgUse<'a>>,
) -> Result<usize, StageEntry> {
    let val_idx = opt_word_idx + 1;
    let Some(&val) = words.get(val_idx) else {
        return Err(StageEntry::unknown(
            CODE_MISSING_VALUE,
            0,
            opt_word_idx as u16,
        ));
    };
    let val_wi = val_idx as u16;
    if val.len() >= 2 && val[0] == b'-' {
        return Err(StageEntry::unknown(CODE_OPTION_LIKE_VALUE, 0, val_wi));
    }
    let Some(arg) = &opt.arg else {
        return Err(StageEntry::unknown(CODE_BAD_ARGUMENT, 0, val_wi));
    };
    if !arg_matches(val, arg, node) {
        return Err(StageEntry::unknown(CODE_BAD_ARGUMENT, 0, val_wi));
    }
    args.push(ArgUse {
        word: val_wi,
        offset: 0,
        value: val,
        arg,
    });
    Ok(opt_word_idx + 2)
}

/// Evaluates one stage (Sections 4 and 5).
pub fn eval_stage<'a>(
    req: &'a Request<'a>,
    node_map: &BTreeMap<&'a [&'a [u8]], usize>,
    pos: usize,
    words: &[&'a [u8]],
) -> StageEntry {
    // 4.1 The verb
    let Some(&w0) = words.first() else {
        return StageEntry::unknown(CODE_UNKNOWN_VERB, 0, 0);
    };
    let verb_name = if let Some(slash) = w0.iter().rposition(|&b| b == b'/') {
        let dir_ok = req.verb_dirs.iter().any(|&d| {
            if d == b"/" {
                slash == 0
            } else {
                slash == d.len() && &w0[..slash] == d
            }
        });
        if !dir_ok {
            return StageEntry::unknown(CODE_VERB_DIRECTORY, 0, 0);
        }
        &w0[slash + 1..]
    } else {
        w0
    };

    let verb_key = [verb_name];
    let Some(&first_idx) = node_map.get(verb_key.as_slice()) else {
        return StageEntry::unknown(CODE_UNKNOWN_VERB, 0, 0);
    };

    // 4.2 The walk & 4.3 Options
    let mut cur_idx = first_idx;
    let mut chain: Vec<(usize, u16)> = Vec::with_capacity(4);
    chain.push((cur_idx, 0));
    let mut used_on_node: Vec<bool> = vec![false; req.nodes[cur_idx].options.len()];
    let mut used_opts: Vec<UsedOpt> = Vec::new();
    let mut args: Vec<ArgUse<'a>> = Vec::new();
    let mut ops: Vec<(u16, &'a [u8])> = Vec::new();
    let mut ended = false;
    let mut i: usize = 1;

    while i < words.len() {
        let w = words[i];
        let wi = i as u16;
        let node = &req.nodes[cur_idx];

        if !ended && w == b"--" {
            if !ops.is_empty() && (node.flags & NF_INTERLEAVE) == 0 {
                return StageEntry::unknown(CODE_OPTION_AFTER_OPERAND, 0, wi);
            }
            if node.kind != KIND_LEAF || (node.flags & NF_DASHDASH) == 0 {
                return StageEntry::unknown(CODE_DASHDASH_REFUSED, 0, wi);
            }
            ended = true;
            i += 1;
        } else if !ended && w.len() >= 2 && w[0] == b'-' {
            if !ops.is_empty() && (node.flags & NF_INTERLEAVE) == 0 {
                return StageEntry::unknown(CODE_OPTION_AFTER_OPERAND, 0, wi);
            }
            if w.starts_with(b"--") || (node.flags & NF_WORD_STYLE) != 0 {
                // Long form
                let (name, attached) = match w.iter().position(|&b| b == b'=') {
                    Some(eq) => (&w[..eq], Some(((eq + 1) as u16, &w[eq + 1..]))),
                    None => (w, None),
                };
                let Some(opt_idx) = node.options.iter().position(|o| o.name == name) else {
                    return StageEntry::unknown(CODE_UNKNOWN_OPTION, 0, wi);
                };
                let opt = &node.options[opt_idx];
                if used_on_node[opt_idx] && (opt.flags & OF_REPEATABLE) == 0 {
                    return StageEntry::unknown(CODE_REPEATED_OPTION, 0, wi);
                }
                used_on_node[opt_idx] = true;
                used_opts.push(UsedOpt {
                    node_idx: cur_idx,
                    opt_idx,
                    word: wi,
                });
                match attached {
                    Some((offset, val)) => match opt.mode {
                        MODE_NONE => return StageEntry::unknown(CODE_UNEXPECTED_VALUE, 0, wi),
                        MODE_SEPARATE => return StageEntry::unknown(CODE_VALUE_FORM, 0, wi),
                        _ => {
                            let Some(arg) = &opt.arg else {
                                return StageEntry::unknown(CODE_BAD_ARGUMENT, 0, wi);
                            };
                            if !arg_matches(val, arg, node) {
                                return StageEntry::unknown(CODE_BAD_ARGUMENT, 0, wi);
                            }
                            args.push(ArgUse {
                                word: wi,
                                offset,
                                value: val,
                                arg,
                            });
                            i += 1;
                        }
                    },
                    None => match opt.mode {
                        MODE_NONE | MODE_OPTIONAL => i += 1,
                        MODE_ATTACHED => return StageEntry::unknown(CODE_MISSING_VALUE, 0, wi),
                        MODE_SEPARATE | MODE_EITHER => {
                            match take_separate_value(words, i, opt, node, &mut args) {
                                Ok(next_i) => i = next_i,
                                Err(entry) => return entry,
                            }
                        }
                        _ => return StageEntry::unknown(CODE_UNKNOWN_OPTION, 0, wi),
                    },
                }
            } else {
                // Cluster form
                let mut next_i = i + 1;
                for j in 1..w.len() {
                    let ch = w[j];
                    let short_name = [b'-', ch];
                    let Some(opt_idx) = node.options.iter().position(|o| o.name == short_name)
                    else {
                        return StageEntry::unknown(CODE_UNKNOWN_OPTION, ch, wi);
                    };
                    let opt = &node.options[opt_idx];
                    if used_on_node[opt_idx] && (opt.flags & OF_REPEATABLE) == 0 {
                        return StageEntry::unknown(CODE_REPEATED_OPTION, 0, wi);
                    }
                    used_on_node[opt_idx] = true;
                    used_opts.push(UsedOpt {
                        node_idx: cur_idx,
                        opt_idx,
                        word: wi,
                    });
                    if opt.mode == MODE_NONE {
                        continue;
                    }
                    let rest = &w[j + 1..];
                    if !rest.is_empty() {
                        if opt.mode == MODE_SEPARATE || rest[0] == b'=' {
                            return StageEntry::unknown(CODE_VALUE_FORM, 0, wi);
                        }
                        let Some(arg) = &opt.arg else {
                            return StageEntry::unknown(CODE_BAD_ARGUMENT, 0, wi);
                        };
                        if !arg_matches(rest, arg, node) {
                            return StageEntry::unknown(CODE_BAD_ARGUMENT, 0, wi);
                        }
                        args.push(ArgUse {
                            word: wi,
                            offset: (j + 1) as u16,
                            value: rest,
                            arg,
                        });
                        next_i = i + 1;
                        break;
                    } else {
                        match opt.mode {
                            MODE_OPTIONAL => {
                                next_i = i + 1;
                                break;
                            }
                            MODE_ATTACHED => return StageEntry::unknown(CODE_MISSING_VALUE, 0, wi),
                            MODE_SEPARATE | MODE_EITHER => {
                                match take_separate_value(words, i, opt, node, &mut args) {
                                    Ok(ni) => {
                                        next_i = ni;
                                        break;
                                    }
                                    Err(entry) => return entry,
                                }
                            }
                            _ => return StageEntry::unknown(CODE_UNKNOWN_OPTION, ch, wi),
                        }
                    }
                }
                i = next_i;
            }
        } else if node.kind != KIND_LEAF {
            let mut next_path: Vec<&[u8]> = Vec::with_capacity(node.path.len() + 1);
            next_path.extend_from_slice(&node.path);
            next_path.push(w);
            let Some(&child_idx) = node_map.get(next_path.as_slice()) else {
                return StageEntry::unknown(CODE_UNKNOWN_SUBCOMMAND, 0, wi);
            };
            cur_idx = child_idx;
            chain.push((cur_idx, wi));
            used_on_node = vec![false; req.nodes[cur_idx].options.len()];
            i += 1;
        } else {
            ops.push((wi, w));
            i += 1;
        }
    }

    let leaf = &req.nodes[cur_idx];
    if leaf.kind != KIND_LEAF {
        return StageEntry::unknown(CODE_MISSING_SUBCOMMAND, 0, WORD_NONE);
    }

    // 4.4 Operands
    let k = ops.len();
    let s: usize = if used_opts
        .iter()
        .any(|u| (req.nodes[u.node_idx].options[u.opt_idx].flags & OF_FILLS_FIRST) != 0)
    {
        1
    } else {
        0
    };
    if k + s < leaf.min as usize {
        return StageEntry::unknown(CODE_TOO_FEW_OPERANDS, 0, WORD_NONE);
    }
    if k + s > leaf.max as usize {
        let offender = (leaf.max as usize).saturating_sub(s);
        let word = ops.get(offender).map_or(WORD_NONE, |&(w, _)| w);
        return StageEntry::unknown(CODE_TOO_MANY_OPERANDS, 0, word);
    }
    for (x, &(wi, val)) in ops.iter().enumerate() {
        let slot_idx = (x + s).min(leaf.slots.len().saturating_sub(1));
        let Some(slot) = leaf.slots.get(slot_idx) else {
            return StageEntry::unknown(CODE_BAD_ARGUMENT, 0, wi);
        };
        if !arg_matches(val, slot, leaf) {
            return StageEntry::unknown(CODE_BAD_ARGUMENT, 0, wi);
        }
        args.push(ArgUse {
            word: wi,
            offset: 0,
            value: val,
            arg: slot,
        });
    }
    args.sort_unstable_by_key(|a| a.word);

    // 4.5 Path candidates
    let mut candidates: Vec<(PathHit, bool)> = Vec::new();
    let mut has_target = false;
    for a in &args {
        let is_target = (a.arg.flags & AF_TARGET) != 0 && a.value != b"-";
        if is_target {
            has_target = true;
        }
        if a.arg.kind == ARG_PATH && a.value != b"-" {
            if candidates.len() == MAX_CANDIDATES {
                return StageEntry::unknown(CODE_CANDIDATE_LIMIT, 0, WORD_NONE);
            }
            candidates.push((
                PathHit {
                    word: a.word,
                    offset: a.offset,
                    flags: 0,
                },
                is_target,
            ));
        }
        if !a.arg.seps.is_empty() && a.value.len() > 1 {
            for (idx, &byte) in a.value[..a.value.len() - 1].iter().enumerate() {
                if a.arg.seps.contains(&byte) {
                    if candidates.len() == MAX_CANDIDATES {
                        return StageEntry::unknown(CODE_CANDIDATE_LIMIT, 0, WORD_NONE);
                    }
                    candidates.push((
                        PathHit {
                            word: a.word,
                            offset: a.offset + (idx as u16) + 1,
                            flags: 0,
                        },
                        false,
                    ));
                }
            }
        }
    }

    // 5. Checks on a reading
    // 5.1 Effect
    let mut forbidden_word: Option<u16> = None;
    let mut max_effect: u8 = 0;
    for &(ni, wi) in &chain {
        let eff = req.nodes[ni].effect;
        if eff == 3 {
            forbidden_word = Some(forbidden_word.map_or(wi, |cur| cur.min(wi)));
        }
        if eff > max_effect {
            max_effect = eff;
        }
    }
    for u in &used_opts {
        let eff = req.nodes[u.node_idx].options[u.opt_idx].effect;
        if eff == 3 {
            forbidden_word = Some(forbidden_word.map_or(u.word, |cur| cur.min(u.word)));
        }
        if eff > max_effect {
            max_effect = eff;
        }
    }
    if let Some(wi) = forbidden_word {
        return StageEntry::forbidden(CODE_FORBIDDEN_EFFECT, wi);
    }

    // 5.2 Selector
    let needs_selector = chain
        .iter()
        .any(|&(ni, _)| (req.nodes[ni].flags & NF_NEEDS_SELECTOR) != 0);
    let has_selector = used_opts
        .iter()
        .any(|u| (req.nodes[u.node_idx].options[u.opt_idx].flags & OF_SELECTOR) != 0);
    if needs_selector && !has_selector {
        return StageEntry::forbidden(CODE_SELECTOR_MISSING, WORD_NONE);
    }

    // 5.3 Sending
    let sends = chain
        .iter()
        .any(|&(ni, _)| (req.nodes[ni].flags & NF_SENDS) != 0)
        || used_opts
            .iter()
            .any(|u| (req.nodes[u.node_idx].options[u.opt_idx].flags & OF_SENDS) != 0);
    if pos > 0 && sends {
        return StageEntry::forbidden(CODE_SENDS_AFTER_PIPE, WORD_NONE);
    }

    // 5.4 Walks
    let recurses = chain
        .iter()
        .any(|&(ni, _)| (req.nodes[ni].flags & NF_RECURSES) != 0)
        || used_opts
            .iter()
            .any(|u| (req.nodes[u.node_idx].options[u.opt_idx].flags & OF_RECURSES) != 0);
    if recurses {
        let pipe_stdin_bypass = !has_target && (leaf.flags & NF_PIPE_STDIN) != 0 && pos > 0;
        if !pipe_stdin_bypass {
            let follows = used_opts
                .iter()
                .any(|u| (req.nodes[u.node_idx].options[u.opt_idx].flags & OF_FOLLOWS) != 0);
            if follows {
                return StageEntry::forbidden(CODE_FOLLOWS_LINKS, WORD_NONE);
            }
            if !has_target {
                return StageEntry::forbidden(CODE_NO_TARGET, WORD_NONE);
            }
        }
    }

    let paths = candidates
        .into_iter()
        .map(|(mut hit, is_target_first)| {
            if recurses && is_target_first {
                hit.flags = PF_RECURSIVE;
            }
            hit
        })
        .collect();

    StageEntry {
        class: max_effect,
        code: CODE_UNDERSTOOD,
        detail: 0,
        word: WORD_NONE,
        paths,
    }
}
