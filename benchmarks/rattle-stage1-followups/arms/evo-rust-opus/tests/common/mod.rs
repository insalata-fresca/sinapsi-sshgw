//! Shared test support: request builders, a seeded generator, and reference
//! models written from the specification in a different style than `src/`.
#![allow(dead_code)]

use std::collections::HashMap;
use std::sync::OnceLock;

// ---------- request and response building ----------

pub fn be16(n: usize) -> [u8; 2] {
    u16::try_from(n).unwrap().to_be_bytes()
}

pub fn put(out: &mut Vec<u8>, b: &[u8]) {
    out.extend(be16(b.len()));
    out.extend(b);
}

pub fn put_list(out: &mut Vec<u8>, list: &[Vec<u8>]) {
    out.extend(be16(list.len()));
    list.iter().for_each(|b| put(out, b));
}

/// Raw rule lists in wire order.
#[derive(Clone, Debug, Default)]
pub struct Rules {
    pub protected: Vec<Vec<u8>>,
    pub safe: Vec<Vec<u8>>,
    pub global_deny: Vec<Vec<u8>>,
    pub global_allow_override: Vec<Vec<u8>>,
    pub allow: Vec<Vec<u8>>,
    pub deny: Vec<Vec<u8>>,
}

impl Rules {
    pub fn lists(&self) -> [&Vec<Vec<u8>>; 6] {
        [
            &self.protected,
            &self.safe,
            &self.global_deny,
            &self.global_allow_override,
            &self.allow,
            &self.deny,
        ]
    }
}

pub fn owned(list: &[&str]) -> Vec<Vec<u8>> {
    list.iter().map(|s| s.as_bytes().to_vec()).collect()
}

pub fn path_request(path: &[u8], rules: &Rules) -> Vec<u8> {
    let mut out = vec![0x01];
    put(&mut out, path);
    rules.lists().iter().for_each(|l| put_list(&mut out, l));
    out
}

pub fn lex_request(cmd: &[u8]) -> Vec<u8> {
    let mut out = vec![0x02];
    put(&mut out, cmd);
    out
}

pub fn agg_request(cmd: &[u8], hit: u8, classes: &[u8]) -> Vec<u8> {
    let mut out = vec![0x03];
    put(&mut out, cmd);
    out.push(hit);
    put(&mut out, classes); // count:u16 then u8 items has the same layout as bytes
    out
}

pub fn path_response(verdict: u8, canonical: &[u8]) -> Vec<u8> {
    let mut out = vec![0x00, verdict];
    put(&mut out, canonical);
    out
}

pub fn lexed_response(segs: &[Vec<Vec<u8>>]) -> Vec<u8> {
    let mut out = vec![0, 0, 0];
    out.extend(be16(segs.len()));
    segs.iter().for_each(|s| put_list(&mut out, s));
    out
}

pub fn frame(body: &[u8]) -> Vec<u8> {
    let mut out = (body.len() as u32).to_be_bytes().to_vec();
    out.extend(body);
    out
}

// ---------- seeded generator (SplitMix64) ----------

pub struct Rng(pub u64);

impl Rng {
    pub fn next(&mut self) -> u64 {
        self.0 = self.0.wrapping_add(0x9E37_79B9_7F4A_7C15);
        let mut z = self.0;
        z = (z ^ (z >> 30)).wrapping_mul(0xBF58_476D_1CE4_E5B9);
        z = (z ^ (z >> 27)).wrapping_mul(0x94D0_49BB_1331_11EB);
        z ^ (z >> 31)
    }

    /// Uniform enough in `0..n`.
    pub fn below(&mut self, n: usize) -> usize {
        (self.next() % n as u64) as usize
    }

    pub fn chance(&mut self, percent: usize) -> bool {
        self.below(100) < percent
    }

    pub fn pick<'a, T: ?Sized>(&mut self, items: &[&'a T]) -> &'a T {
        items[self.below(items.len())]
    }

    /// Concatenates up to `max` picks.
    pub fn concat(&mut self, max: usize, items: &[&[u8]]) -> Vec<u8> {
        (0..self.below(max + 1)).flat_map(|_| self.pick(items).to_vec()).collect()
    }

    pub fn bytes(&mut self, max: usize) -> Vec<u8> {
        (0..self.below(max + 1)).map(|_| self.next() as u8).collect()
    }
}

// ---------- reference models ----------

pub fn table() -> &'static HashMap<u16, u16> {
    static TABLE: OnceLock<HashMap<u16, u16>> = OnceLock::new();
    TABLE.get_or_init(|| {
        include_str!("../../rattle-stage1-unicode15-lower.tsv")
            .lines()
            .map(|l| {
                let hex = |s| u16::from_str_radix(s, 16).unwrap();
                (hex(&l[..4]), hex(&l[5..]))
            })
            .collect()
    })
}

pub fn model_key(s: &str) -> Vec<u16> {
    let mut units = Vec::new();
    for c in s.chars().map(|c| c as u32) {
        if c > 0xFFFF {
            units.push(0xD800 + ((c - 0x10000) >> 10) as u16);
            units.push(0xDC00 + ((c - 0x10000) & 0x3FF) as u16);
        } else {
            units.push(c as u16);
        }
    }
    units.iter().map(|u| *table().get(u).unwrap_or(u)).collect()
}

/// D1 `MATCH`. A `/` always starts a token, so the token suffix `/`, `**` is
/// exactly the text suffix `/**`, and cutting it leaves the tokens of `U`.
pub fn model_match(glob: &str, s: &str) -> bool {
    model_match_full(glob, s)
        || glob.strip_suffix("/**").is_some_and(|u| !u.is_empty() && model_match_full(u, s))
}

/// Every token is consumed (`L(T)`), plus one free final LF, by memoized
/// recursion on (glob suffix, key suffix).
pub fn model_match_full(glob: &str, s: &str) -> bool {
    let (g, k) = (model_key(glob), model_key(s));
    fn go(g: &[u16], k: &[u16], memo: &mut HashMap<(usize, usize), bool>) -> bool {
        if let Some(&hit) = memo.get(&(g.len(), k.len())) {
            return hit;
        }
        const STAR: u16 = 0x2A;
        let result = match g {
            [] => k.is_empty(),
            [STAR, STAR, rest @ ..] => {
                go(rest, k, memo) || (!k.is_empty() && k[0] != 0x0A && go(g, &k[1..], memo))
            }
            [STAR, rest @ ..] => {
                go(rest, k, memo) || (!k.is_empty() && k[0] != 0x2F && go(g, &k[1..], memo))
            }
            [0x3F, rest @ ..] => !k.is_empty() && k[0] != 0x2F && go(rest, &k[1..], memo),
            [u, rest @ ..] => k.first() == Some(u) && go(rest, &k[1..], memo),
        };
        memo.insert((g.len(), k.len()), result);
        result
    }
    go(&g, &k, &mut HashMap::new())
        || (k.last() == Some(&0x0A) && go(&g, &k[..k.len() - 1], &mut HashMap::new()))
}

pub fn model_any(list: &[Vec<u8>], s: &str) -> bool {
    list.iter().any(|g| model_match(std::str::from_utf8(g).unwrap(), s))
}

pub fn model_prot(s: &str, r: &Rules) -> bool {
    let key = model_key(s);
    let safe = r.safe.iter().any(|e| e.iter().map(|&b| b as u16).collect::<Vec<_>>() == key);
    !safe && model_any(&r.protected, s)
}

/// Section 5.2 with the D5 steps 7 to 9, for rule lists that are valid.
pub fn model_eval(p: &[u8], r: &Rules) -> (u8, Vec<u8>) {
    if !p.starts_with(b"/") {
        return (1, vec![]);
    }
    let Ok(raw) = String::from_utf8(p.to_vec()) else { return (2, vec![]) };
    if p.iter().any(|b| b"*?[]".contains(b)) {
        return (3, vec![]);
    }
    // Rewrites the canonical prefix in place instead of keeping a stack.
    let mut c = String::new();
    for seg in raw.split('/').filter(|s| !s.is_empty() && *s != ".") {
        if seg != ".." {
            c.push('/');
            c.push_str(seg);
        } else if c.is_empty() {
            return (4, vec![]);
        } else {
            c.truncate(c.rfind('/').unwrap());
        }
    }
    if c.is_empty() {
        c.push('/');
    }
    let verdict = if model_prot(&c, r) || model_prot(&raw, r) {
        5
    } else {
        let [global, exempt, member, deny] =
            [&r.global_deny, &r.global_allow_override, &r.allow, &r.deny].map(|l| model_any(l, &c));
        match (r.allow.is_empty(), deny, global, exempt, member) {
            (true, true, ..) => 8,
            (false, true, ..) => 7,
            (_, false, true, false, _) => 8,
            (false, false, _, _, false) => 6,
            (true, false, ..) | (false, false, _, _, true) => 0,
        }
    };
    (verdict, c.into_bytes())
}

pub type Segs = Vec<Vec<Vec<u8>>>;

/// The bytes D3 rejects: ASCII controls other than TAB, LF and CR.
pub fn model_forbidden(b: u8) -> bool {
    b.is_ascii_control() && !b"\t\n\r".contains(&b)
}

/// Section 6.1 with D3 in two passes. Pass one resolves quoting and records the first
/// quoting or control byte error with its position; pass two parses the unquoted syntax and
/// reports that error only if nothing failed earlier.
pub fn model_lex(c: &[u8]) -> Result<Segs, (u8, u8)> {
    #[derive(Clone, Copy, PartialEq)]
    enum Item {
        Open,
        Quoted(u8),
        Plain(u8),
        Fail(u8, u8),
    }
    let mut items = Vec::new();
    let mut open = None;
    let mut it = c.iter().copied().peekable();
    while let Some(b) = it.next() {
        items.push(match (open, b) {
            _ if model_forbidden(b) => Item::Fail(12, b),
            (None, b'\'' | b'"') => {
                open = Some(b);
                Item::Open
            }
            (None, _) => Item::Plain(b),
            (Some(q), _) if q == b => {
                open = None;
                continue;
            }
            (Some(b'"'), b'\\') if it.peek() == Some(&b'"') => Item::Fail(1, 0),
            (Some(b'"'), b'\\') if it.peek() == Some(&b'\\') => {
                it.next();
                Item::Quoted(b)
            }
            (Some(b'"'), b'$' | b'`') => Item::Fail(2, b),
            _ => Item::Quoted(b),
        });
    }
    // A closing quote leaves no item, which matters only for `=~` adjacency:
    // `'='~` never has a Plain('=') before the tilde, so nothing is lost,
    // except `=''~`, where the empty quote still leaves its Open item.
    let plain = |i: usize| match items.get(i) {
        Some(Item::Plain(b)) => Some(*b),
        _ => None,
    };
    let bound = |j: usize| j == items.len() || matches!(plain(j), Some(b' ' | b'\t' | b'|'));
    let redir = |mut i: usize, fd: bool| -> Option<usize> {
        // `i` is just past the '>'.
        if plain(i) == Some(b'&') {
            let start = i + 1;
            i = start;
            while plain(i).is_some_and(|b| b.is_ascii_digit()) {
                i += 1;
            }
            return (fd && i > start && bound(i)).then_some(i);
        }
        if plain(i) == Some(b'>') {
            i += 1;
        }
        while matches!(plain(i), Some(b' ' | b'\t')) {
            i += 1;
        }
        let ok = b"/dev/null".iter().enumerate().all(|(k, b)| plain(i + k) == Some(*b));
        (ok && bound(i + 9)).then_some(i + 9)
    };

    // Each segment is a list of tokens; `cur` holds the items of a live token.
    let mut segs: Segs = vec![vec![]];
    let mut cur: Option<Vec<Item>> = None;
    let mut expand = false;
    fn close(cur: &mut Option<Vec<Item>>, segs: &mut Segs) {
        if let Some(t) = cur.take() {
            let text = t.iter().filter_map(|x| match x {
                Item::Plain(b) | Item::Quoted(b) => Some(*b),
                _ => None,
            });
            segs.last_mut().unwrap().push(text.collect());
        }
    }
    let mut i = 0;
    while i < items.len() {
        let item = items[i];
        i += 1;
        let b = match item {
            Item::Fail(code, detail) => return Err((code, detail)),
            Item::Open | Item::Quoted(_) => {
                cur.get_or_insert_with(Vec::new).push(item);
                continue;
            }
            Item::Plain(b) => b,
        };
        match b {
            b' ' | b'\t' => close(&mut cur, &mut segs),
            b'|' => {
                close(&mut cur, &mut segs);
                if segs.last().unwrap().is_empty() {
                    return Err((5, 0));
                }
                segs.push(vec![]);
            }
            b'&' => {
                let end = if plain(i) == Some(b'>') { redir(i + 1, false) } else { None };
                i = end.ok_or((3, 0))?;
                close(&mut cur, &mut segs);
            }
            b'>' => {
                let fd = cur.take().unwrap_or_default();
                if !fd.iter().all(|x| matches!(x, Item::Plain(b'0'..=b'9'))) {
                    return Err((6, 0));
                }
                i = redir(i, true).ok_or((6, 0))?;
            }
            b';' => return Err((4, 0)),
            b'#' if cur.is_none() => return Err((7, 0)),
            _ if b"<(){}`$\\\n\r".contains(&b) => return Err((8, b)),
            _ => {
                expand |= b"*?[".contains(&b);
                expand |= b == b'~'
                    && (cur.is_none() || (i >= 2 && items[i - 2] == Item::Plain(b'=')));
                cur.get_or_insert_with(Vec::new).push(item);
            }
        }
    }
    if open.is_some() {
        return Err((9, 0));
    }
    close(&mut cur, &mut segs);
    if segs.last().unwrap().is_empty() {
        segs.pop();
        if !segs.is_empty() {
            return Err((10, 0));
        }
    }
    if expand { Err((11, 0)) } else { Ok(segs) }
}

pub fn model_within_limits(segs: &Segs) -> bool {
    segs.len() <= 64 && segs.concat().len() <= 512
}

/// Section 6.4 as a full response body, stated declaratively.
pub fn model_aggregate(cmd: &[u8], hit: bool, cls: &[u8]) -> Vec<u8> {
    let out = |d: u8, tier: u8, kind: u8, cause: u8, code: u8, at: Option<usize>| {
        // D4: a raw hit denies as secret and keeps only a secret segment's index.
        let (d, tier, kind, at) =
            if hit { (0, 3, 1, at.filter(|_| kind == 1)) } else { (d, tier, kind, at) };
        let at = at.map_or(0xFFFF, |k| k as u16).to_be_bytes();
        vec![0, d, tier, kind, cause, code, at[0], at[1]]
    };
    let Ok(text) = std::str::from_utf8(cmd) else { return out(0, 3, 2, 1, 0, None) };
    if text.trim().is_empty() {
        return out(0, 3, 2, 2, 0, None);
    }
    let segs = match model_lex(cmd) {
        Err((code, _)) => {
            return out(0, 3, if code == 11 { 1 } else { 2 }, 3, code, None);
        }
        Ok(segs) => segs,
    };
    if segs.is_empty() {
        return out(0, 3, 2, 4, 0, None);
    }
    if !model_within_limits(&segs) {
        return vec![3];
    }
    if cls.len() != segs.len() {
        return vec![5];
    }
    if let Some(k) = cls.iter().position(|&c| c == 5) {
        return out(0, 3, 1, 0, 0, Some(k));
    }
    if let Some(k) = cls.iter().position(|&c| c == 3 || c == 4) {
        return out(0, 3, 2, 0, 0, Some(k));
    }
    if let Some(k) = cls.iter().rposition(|&c| c != 0) {
        return out(1, *cls.iter().max().unwrap(), 0, 0, 0, Some(k));
    }
    out(2, 0, 0, 0, 0, None)
}
