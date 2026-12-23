// Declarative model. Capacities are parameters of the finite model.
// Fold by searching the supplied rows directly, independently of generated code.
use super::model::{num, Answer};
const fn hex(b: &[u8], i: usize) -> u16 {
    let mut n = 0;
    let mut j = 0;
    while j < 4 {
        let x = b[i + j];
        n = 16 * n + (if x >= 65 { x - 55 } else { x - 48 }) as u16;
        j += 1
    }
    n
}
const fn lower(u: u16) -> u16 {
    let bytes = include_bytes!("../rattle-stage1-unicode15-lower.tsv");
    if u == 304 || (u >= 0xd800 && u <= 0xdfff) {
        return u;
    }
    let mut l = 0;
    let mut h = bytes.len() / 10;
    while l < h {
        let m = (l + h) / 2;
        let k = hex(bytes, m * 10);
        if u == k {
            return hex(bytes, m * 10 + 5);
        }
        if u < k {
            h = m
        } else {
            l = m + 1
        }
    }
    u
}
const fn units<const N: usize>(s: &[u8]) -> ([u16; N], usize) {
    let mut a = [0; N];
    let mut n = 0;
    let mut i = 0;
    while i < s.len() {
        let lead = s[i];
        i += 1;
        let mut c = match lead {
            0..=127 => lead,
            192..=223 => lead & 31,
            224..=239 => lead & 15,
            _ => lead & 7,
        } as u32;
        while i < s.len() && s[i] >> 6 == 2 {
            c = c * 64 + (s[i] & 63) as u32;
            i += 1
        }
        if c > 65535 {
            c -= 65536;
            a[n] = 0xd800 + (c >> 10) as u16;
            n += 1;
            a[n] = 0xdc00 + (c & 1023) as u16;
        } else {
            a[n] = lower(c as u16)
        }
        n += 1;
    }
    (a, n)
}
// Enumerate all admissible end positions per token from each reachable start.
pub const fn language<const N: usize>(g: &str, s: &[u8]) -> bool {
    let (a, m) = units::<N>(g.as_bytes());
    let (b, n) = units::<N>(s);
    let mut starts = [false; N];
    starts[0] = true;
    let mut i = 0;
    while i < m {
        let x = a[i];
        i += 1;
        let two = x == 42 && i < m && a[i] == 42;
        if two {
            i += 1
        }
        let mut ends = [false; N];
        let mut j = 0;
        while j <= n {
            if starts[j] {
                if x == 42 {
                    let mut k = j;
                    ends[k] = true;
                    while k < n && b[k] != if two { 10 } else { 47 } {
                        k += 1;
                        ends[k] = true
                    }
                } else if j < n && (if x == 63 { b[j] != 47 } else { b[j] == x }) {
                    ends[j + 1] = true
                }
            }
            j += 1
        }
        starts = ends
    }
    starts[n] || (n > 0 && b[n - 1] == 10 && starts[n - 1])
}
const fn any<const N: usize>(gs: &[&str], p: &[u8]) -> bool {
    let mut i = 0;
    while i < gs.len() {
        if language::<N>(gs[i], p) {
            return true;
        }
        i += 1
    }
    false
}
const fn prot<const N: usize>(gs: &[&str], safe: &[&str], p: &[u8]) -> bool {
    if gs.is_empty() {
        return false;
    }
    let (k, n) = units::<N>(p);
    let mut i = 0;
    while i < safe.len() {
        let q = safe[i].as_bytes();
        let mut j = 0;
        while j < n && j < q.len() && k[j] == q[j] as u16 {
            j += 1
        }
        if j == n && j == q.len() {
            return false;
        }
        i += 1
    }
    any::<N>(gs, p)
}
pub const fn eval<const N: usize>(p: &[u8], ls: [&[&str]; 6]) -> (u8, [u8; N], usize) {
    let mut c = [0; N];
    if p.is_empty() || p[0] != 47 {
        return (1, c, 0);
    }
    if !crate::predicates::text(p).0 {
        return (2, c, 0);
    }
    let mut j = 0;
    while j < p.len() {
        if matches!(p[j], 42 | 63 | 91 | 93) {
            return (3, c, 0);
        }
        j += 1
    }
    let mut stack = [(0, 0); N];
    let mut depth = 0;
    let mut start = 0;
    let mut i = 0;
    while i <= p.len() {
        if i == p.len() || p[i] == 47 {
            let size = i - start;
            if size == 2 && p[start] == 46 && p[start + 1] == 46 {
                if depth == 0 {
                    return (4, c, 0);
                }
                depth -= 1;
            } else if size > 0 && (size != 1 || p[start] != 46) {
                stack[depth] = (start, i);
                depth += 1
            }
            start = i + 1
        }
        i += 1
    }
    let mut n = 1;
    c[0] = 47;
    let mut k = 0;
    while k < depth {
        if k > 0 {
            c[n] = 47;
            n += 1
        }
        let (mut u, end) = stack[k];
        while u < end {
            c[n] = p[u];
            n += 1;
            u += 1
        }
        k += 1
    }
    let path = c.split_at(n).0;
    let v = if prot::<N>(ls[0], ls[1], path) || prot::<N>(ls[0], ls[1], p) {
        5
    } else if ls[4].is_empty() {
        if !any::<N>(ls[3], path) && (any::<N>(ls[2], path) || any::<N>(ls[5], path)) {
            8
        } else {
            0
        }
    } else if !any::<N>(ls[4], path) {
        6
    } else if any::<N>(ls[5], path) {
        7
    } else {
        0
    };
    (v, c, n)
}
pub fn response<const M: usize>(b: &[u8]) -> Answer<M> {
    let malformed = Answer::start(1);
    let size = num(b, 1);
    if size + 15 > b.len() {
        return malformed;
    }
    let path = &b[3..size + 3];
    let mut pos = size + 3;
    let mut rules = 0;
    let mut lists: [Vec<&[u8]>; 6] = Default::default();
    for (i, l) in lists.iter_mut().enumerate() {
        if pos + 2 > b.len() {
            return malformed;
        }
        let count = num(b, pos);
        pos += 2;
        if i != 1 {
            rules += count
        }
        for _ in 0..count {
            if pos + 2 > b.len() {
                return malformed;
            }
            let width = num(b, pos);
            pos += 2;
            if pos + width > b.len() {
                return malformed;
            }
            l.push(&b[pos..pos + width]);
            pos += width;
        }
    }
    if pos != b.len() {
        return malformed;
    }
    if size > 4096
        || rules > 256
        || lists[1].len() > 32
        || lists.iter().flatten().any(|s| s.len() > 256)
    {
        return Answer::start(3);
    }
    let mut valid: [Vec<&str>; 6] = Default::default();
    for (i, l) in lists.iter().enumerate() {
        for s in l {
            let Ok(t) = std::str::from_utf8(s) else {
                return Answer::start(4);
            };
            if i == 1 && !s.iter().all(|&x| matches!(x,32..=64|91..=126)) {
                return Answer::start(4);
            }
            valid[i].push(t);
        }
    }
    let (v, c, n) = eval::<4097>(path, valid.each_ref().map(|x| x.as_slice()));
    let mut a = Answer::start(0);
    a.byte(v);
    a.short(n);
    for &x in &c[..n] {
        a.byte(x)
    }
    a
}

// Finite specialization for path "/." and one-byte list entries. Compute
// the exact equivalence classes from MATCH and KEY. A rule cannot match
// both a different raw spelling and the root in this shape.
#[cfg(kani)]
const fn singleton_keys() -> [bool; 128] {
    let mut a = [false; 128];
    let mut i = 0;
    while i < 128 {
        let data = [i as u8];
        let Ok(s) = std::str::from_utf8(&data) else {
            panic!()
        };
        assert!(!language::<4>(s, b"/."));
        a[i] = language::<4>(s, b"/");
        let (u, n) = units::<4>(b"/");
        assert!(a[i] == (n == 1 && u[0] == i as u16));
        i += 1
    }
    a
}
#[cfg(kani)]
const fn singleton_evals(with_allow: bool) -> [[u8; 5]; 64] {
    let mut answers = [[0; 5]; 64];
    let mut i = 0;
    while i < 64 {
        let mut lists: [&[&str]; 6] = [&[]; 6];
        let mut k = 0;
        while k < 6 {
            if k != 4 || with_allow {
                lists[k] = if i & (1 << k) != 0 { &["/"] } else { &["x"] };
            }
            k += 1;
        }
        let (v, c, n) = eval::<4>(b"/.", lists);
        assert!(n == 1);
        answers[i] = [0, v, 0, n as u8, c[0]];
        i += 1;
    }
    answers
}
#[cfg(kani)]
pub fn singleton(g: [u8; 6], with_allow: bool) -> Answer<5> {
    const KEYS: [bool; 128] = singleton_keys();
    const ALLOW: [[u8; 5]; 64] = singleton_evals(true);
    const DEFAULT: [[u8; 5]; 64] = singleton_evals(false);
    let mut mask = 0;
    if !matches!(g[1],32..=64|91..=126) {
        return Answer::start(4);
    }
    let mut i = 0;
    while i < 6 {
        if i != 4 || with_allow {
            if g[i] >= 128 {
                return Answer::start(4);
            }
            if KEYS[g[i] as usize] {
                mask |= 1 << i
            }
        }
        i += 1;
    }
    Answer {
        data: if with_allow {
            ALLOW[mask]
        } else {
            DEFAULT[mask]
        },
        len: 5,
    }
}
