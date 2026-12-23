use super::{set, word};

mod lower {
    include!("lower.rs");
}
fn key(s: &str) -> Vec<u16> {
    s.encode_utf16().map(lower::fold).collect()
}
fn matches(g: &str, s: &[u16]) -> bool {
    let pattern = key(g);
    let mut row = vec![false; s.len() + 1];
    row[0] = true;
    let mut i = 0;
    while i < pattern.len() {
        let t = pattern[i];
        i += 1;
        if t == 42 {
            let double = i < pattern.len() && pattern[i] == 42;
            if double {
                i += 1
            }
            let stop = if double { 10 } else { 47 };
            for j in 0..s.len() {
                row[j + 1] |= row[j] && s[j] != stop
            }
        } else {
            for j in (0..s.len()).rev() {
                row[j + 1] = row[j] && if t == 63 { s[j] != 47 } else { t == s[j] }
            }
            row[0] = false;
        }
    }
    row[s.len()] || (s.last() == Some(&10) && row[s.len() - 1])
}
fn take<'a>(b: &'a [u8], i: &mut usize) -> Option<&'a [u8]> {
    if *i + 2 > b.len() {
        return None;
    }
    let n = word(b, *i);
    *i += 2;
    let s = b.get(*i..*i + n)?;
    *i += n;
    Some(s)
}
// The stack is the emitted byte prefix. A pop scans bytes that are then
// discarded, so the total work over all pops is linear.
fn canonical(p: &[u8], dst: &mut [u8]) -> Result<usize, u8> {
    if p.is_empty() || p[0] != 47 {
        return Err(1);
    }
    if super::blank(p).is_none() {
        return Err(2);
    }
    for &x in p {
        if matches!(x, 42 | 63 | 91 | 93) {
            return Err(3);
        }
    }
    let mut w = 0;
    let mut i = 1;
    while i < p.len() {
        let start = i;
        while i < p.len() && p[i] != 47 {
            i += 1
        }
        let n = i - start;
        if n == 2 && p[start] == 46 && p[start + 1] == 46 {
            if w == 0 {
                return Err(4);
            }
            w -= 1;
            while dst[w] != 47 {
                w -= 1
            }
        } else if n != 0 && !(n == 1 && p[start] == 46) {
            dst[w] = 47;
            w += 1;
            dst[w..w + n].copy_from_slice(&p[start..i]);
            w += n;
        }
        i += 1;
    }
    if w == 0 {
        dst[0] = 47;
        w = 1
    }
    Ok(w)
}

fn hit(g: &[u8], p: &[u8], safe: bool) -> bool {
    // Absolute paths always start with slash. A one-byte pattern has
    // no DSTAR and neither QMARK nor STAR can consume that first unit.
    if g.len() <= 1 {
        return g.len() == 1
            && g[0] == 47
            && (p.len() == 1 || (!safe && p.len() == 2 && p[1] == 10));
    }
    let k = key(std::str::from_utf8(p).unwrap());
    if safe {
        g.iter().map(|&x| x as u16).eq(k)
    } else {
        matches(std::str::from_utf8(g).unwrap(), &k)
    }
}

struct Policy<'a> {
    body: &'a [u8],
    pos: usize,
    raw: &'a [u8],
    canon: &'a [u8],
    big: bool,
    bad: bool,
    rules: usize,
    allow_mode: bool,
}
impl Policy<'_> {
    fn list(&mut self, kind: usize) -> Option<(bool, bool)> {
        let b = self.body;
        if self.pos + 2 > b.len() {
            return None;
        }
        let count = word(b, self.pos);
        self.pos += 2;
        let safe = kind == 1;
        if safe {
            self.big |= count > 32
        } else {
            self.rules += count;
            self.big |= self.rules > 256
        }
        if kind == 4 {
            self.allow_mode = count != 0
        }
        let mut c = false;
        let mut r = false;
        for _ in 0..count {
            let v = take(b, &mut self.pos)?;
            self.big |= v.len() > 256;
            if self.big || self.bad {
                continue;
            }
            if safe {
                for &x in v {
                    if !(32..=126).contains(&x) || x.is_ascii_uppercase() {
                        self.bad = true
                    }
                }
            } else if super::blank(v).is_none() {
                self.bad = true
            }
            if !self.bad && !self.canon.is_empty() {
                c |= hit(v, self.canon, safe);
                if kind <= 1 {
                    r |= hit(v, self.raw, safe)
                }
            }
        }
        Some((c, r))
    }
}

pub(super) fn evaluate(b: &[u8], out: &mut [u8]) -> Option<usize> {
    let mut i = 1;
    let p = take(b, &mut i)?;
    let big = p.len() > 4096;
    let result = if big {
        Err(1)
    } else {
        canonical(p, &mut out[4..])
    };
    let n = result.unwrap_or(0);
    let mut policy = Policy {
        body: b,
        pos: i,
        raw: p,
        canon: &out[4..4 + n],
        big,
        bad: false,
        rules: 0,
        allow_mode: false,
    };
    let (pc, pr) = policy.list(0)?;
    let (sc, sr) = policy.list(1)?;
    let default = policy.list(2)?.0;
    let exception = policy.list(3)?.0;
    let allowed = policy.list(4)?.0;
    let denied = policy.list(5)?.0;
    if policy.pos != b.len() {
        return None;
    }
    if policy.big {
        out[0] = 3;
        return Some(1);
    }
    if policy.bad {
        out[0] = 4;
        return Some(1);
    }
    let verdict = if let Err(e) = result {
        e
    } else if pc && !sc || pr && !sr {
        5
    } else if policy.allow_mode {
        if !allowed {
            6
        } else if denied {
            7
        } else {
            0
        }
    } else if (default || denied) && !exception {
        8
    } else {
        0
    };
    out[0] = 0;
    out[1] = verdict;
    set(out, 2, n);
    Some(4 + n)
}
#[cfg(test)]
#[test]
fn printed_globs() {
    for &(g, s, m) in crate::examples::GLOBS {
        assert_eq!(matches(g, &key(s)), m);
    }
}
