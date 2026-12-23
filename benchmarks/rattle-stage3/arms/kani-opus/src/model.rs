//! Reference model of the whole response (L3): EVAL (5.2), aggregation (6.4),
//! status precedence (7.2), caps (7.3) and response encoding (7.4 to 7.6).
//! Nothing in `proofs_l4.rs` depends on this file.

use crate::defs::*;

/// Sizes: paths shorter than `P` bytes, globs shorter than `G` bytes, `E` list entries, `T`
/// list items (6 counts and the entries), `M` command
/// bytes, `R` response bytes. Larger inputs fail an assertion.
pub struct Response<const R: usize> {
    pub b: [u8; R],
    pub n: usize,
}

impl<const R: usize> Response<R> {
    fn status(s: u8) -> Self {
        let mut b = [0; R];
        b[0] = s;
        Response { b, n: 1 }
    }
    fn u8(&mut self, v: u8) {
        self.b[self.n] = v;
        self.n += 1;
    }
    fn u16(&mut self, v: usize) {
        self.u8((v / 256) as u8);
        self.u8((v % 256) as u8);
    }
}

/// Precedence of section 7.2 for one frame body.
pub fn respond<const P: usize, const G: usize, const E: usize, const T: usize, const M: usize, const R: usize>(
    body: &[u8],
) -> Response<R> {
    match body[0] {
        0x01 => path_policy::<P, G, E, T, R>(body),
        0x02 => lex_command::<M, R>(body),
        0x03 => pipeline::<M, R>(body),
        _ => Response::status(0x02),
    }
}

// -------------------------------------------------------------- opcode 0x01

pub fn path_policy<const P: usize, const G: usize, const E: usize, const T: usize, const R: usize>(
    body: &[u8],
) -> Response<R> {
    let Some(r) = decode_policy::<E, T>(body) else { return Response::status(0x01) };
    if over_caps(&r) {
        return Response::status(0x03);
    }
    let (q, good) = r.policy::<G>();
    if !good {
        return Response::status(0x04);
    }
    let (verdict, c) = eval::<P, G, E>(&r.path, &q);
    let mut o = Response::status(0x00);
    o.u8(verdict);
    o.u16(c.n);
    each!(i in 0..P {
        if i < c.n {
            o.b[4 + i] = c.b[i];
        }
    });
    o.n = 4 + c.n;
    o
}

fn over_caps<const E: usize>(r: &Request<E>) -> bool {
    let globs = r.count[PROTECTED]
        + r.count[GLOBAL_DENY]
        + r.count[GLOBAL_ALLOW_OVERRIDE]
        + r.count[ALLOW]
        + r.count[DENY];
    let mut long = false;
    each!(i in 0..E {
        long |= i < r.entries && r.entry[i].len > 256;
    });
    r.path.len > 4096 || long || globs > 256 || r.count[SAFE] > 32
}

pub struct Canonical<const P: usize> {
    pub b: [u8; P],
    pub n: usize,
}

/// `EVAL(p, policy)` of section 5.2: wire verdict and canonical path.
pub fn eval<const P: usize, const G: usize, const E: usize>(p: &Bytes, q: &Policy<E, G>) -> (u8, Canonical<P>) {
    assert!(p.len < P);
    let none = Canonical { b: [0; P], n: 0 };
    // 1
    if p.len == 0 || p.at(0) != b'/' {
        return (0x01, none);
    }
    // 2
    let (kp, valid) = key::<P>(p);
    if !valid {
        return (0x02, none);
    }
    // 3
    let mut wildcard = false;
    each!(i in 0..P {
        if i < p.len {
            let b = p.at(i);
            wildcard = wildcard || b == b'*' || b == b'?' || b == b'[' || b == b']';
        }
    });
    if wildcard {
        return (0x03, none);
    }
    // 4 and 5
    let (c, escapes) = canonical::<P>(p);
    if escapes {
        return (0x04, none);
    }
    let kc = key::<P>(&Bytes { buf: &c.b, off: 0, len: c.n }).0;
    let (any_c, prot_p) = q.any(&kc, &kp);
    // 6
    if q.prot(&kc, any_c[PROTECTED]) || q.prot(&kp, prot_p) {
        return (0x05, c);
    }
    // 7
    if q.count[ALLOW] != 0 {
        if !any_c[ALLOW] {
            return (0x06, c);
        }
        if any_c[DENY] {
            return (0x07, c);
        }
        return (0x00, c);
    }
    // 8
    if (any_c[GLOBAL_DENY] || any_c[DENY]) && !any_c[GLOBAL_ALLOW_OVERRIDE] {
        return (0x08, c);
    }
    // 9
    (0x00, c)
}

/// Steps 4 and 5. The stack holds for each entry the bounds of a segment of
/// `p`; the flag says that `..` met an empty stack.
fn canonical<const P: usize>(p: &Bytes) -> (Canonical<P>, bool) {
    let mut from = [0usize; P];
    let mut to = [0usize; P];
    let mut depth = 0;
    let mut start = 0; // of the current segment
    let mut escapes = false;
    each!(i in 0..P {
        // Segment p[start..i] ends at a slash or at the end of p.
        if i == p.len || (i < p.len && p.at(i) == b'/') {
            let len = i - start;
            if len == 0 || (len == 1 && p.at(start) == b'.') {
                // skip
            } else if len == 2 && p.at(start) == b'.' && p.at(start + 1) == b'.' {
                if depth == 0 {
                    escapes = true;
                } else {
                    depth -= 1;
                }
            } else {
                from[depth] = start;
                to[depth] = i;
                depth += 1;
            }
            start = i + 1;
        }
    });
    let mut c = Canonical { b: [0; P], n: 0 };
    if depth == 0 {
        c.b[0] = b'/';
        c.n = 1;
    }
    // "/" ++ JOIN(stack, "/"): each kept segment behind one slash. A kept
    // segment never moves right, so byte i of p goes to place i or before.
    let mut d = 0;
    each!(i in 0..P {
        if d < depth && i >= from[d] && i < to[d] {
            if i == from[d] {
                c.b[c.n] = b'/';
                c.n += 1;
            }
            c.b[c.n] = p.at(i);
            c.n += 1;
            if i + 1 == to[d] {
                d += 1;
            }
        }
    });
    (c, escapes)
}

// -------------------------------------------------------------- opcode 0x02

/// `list(list(bytes))` of a successful lex, behind status, code and detail. In
/// front of any item stand the segment count, one two-byte header for each
/// segment and token opened before it, and the token bytes before it.
fn put_segments<const M: usize, const R: usize>(o: &mut Response<R>, l: &Lex<M>) {
    assert!(R < 256 && o.n == 3);
    put16(o, 3, l.segments);
    each!(s in 0..M {
        if s < l.segments as usize {
            let t = l.first[s];
            put16(o, 5 + 2 * s as u8 + 2 * t + l.start[t as usize], l.size[s]);
        }
    });
    each!(t in 0..M {
        if t < l.tokens as usize {
            put16(o, 5 + 2 * (l.seg[t] + 1) + 2 * t as u8 + l.start[t], l.len[t]);
        }
    });
    each!(i in 0..M {
        if i < l.bytes as usize {
            let t = l.owner[i];
            let at = 5 + 2 * (l.seg[t as usize] + 1) + 2 * (t + 1) + i as u8;
            o.b[at as usize] = l.text[i];
        }
    });
    o.n = (5 + 2 * l.segments + 2 * l.tokens + l.bytes) as usize;
}

fn put16<const R: usize>(o: &mut Response<R>, at: u8, v: u8) {
    o.b[at as usize] = 0;
    o.b[at as usize + 1] = v;
}

pub fn lex_command<const M: usize, const R: usize>(body: &[u8]) -> Response<R> {
    if body.len() < 3 {
        return Response::status(0x01);
    }
    let n = body[1] as usize * 256 + body[2] as usize;
    if body.len() != 3 + n {
        return Response::status(0x01);
    }
    if n > 24_576 {
        return Response::status(0x03);
    }
    let l = lex::<M>(&Bytes { buf: body, off: 3, len: n });
    if l.code == LEXED && (l.segments > 64 || l.tokens as usize > 512) {
        return Response::status(0x03);
    }
    let mut o = Response::status(0x00);
    o.u8(l.code);
    o.u8(l.detail);
    if l.code == LEXED {
        put_segments(&mut o, &l);
    }
    o
}

// -------------------------------------------------------------- opcode 0x03

/// `(decision, tier, denyKind, decisive)` of steps 5 and 6 of section 6.4,
/// stated without a loop state: the first SECRET wins, else the first
/// FORBIDDEN or UNKNOWN, else the last approval, else ALLOW.
pub fn aggregate(class: &[u8]) -> (u8, u8, u8, u16) {
    let mut first_secret = None;
    let mut first_deny = None;
    let mut last_approval = None;
    let mut irreversible = false;
    let n = class.len();
    each!(k in 0..n {
        match class[k] {
            0x05 if first_secret.is_none() => first_secret = Some(k),
            0x03 | 0x04 if first_deny.is_none() => first_deny = Some(k),
            0x01 => last_approval = Some(k),
            0x02 => {
                last_approval = Some(k);
                irreversible = true;
            }
            _ => {}
        }
    });
    if let Some(k) = first_secret {
        (0x00, 0x03, 0x01, k as u16)
    } else if let Some(k) = first_deny {
        (0x00, 0x03, 0x02, k as u16)
    } else if let Some(k) = last_approval {
        (0x01, if irreversible { 0x02 } else { 0x01 }, 0x00, k as u16)
    } else {
        (0x02, 0x00, 0x00, 0xFFFF)
    }
}

pub fn pipeline<const M: usize, const R: usize>(body: &[u8]) -> Response<R> {
    let malformed = Response::status(0x01);
    if body.len() < 3 {
        return malformed;
    }
    let n = body[1] as usize * 256 + body[2] as usize;
    // command, rawSecretHit, class count, classes
    if body.len() < 3 + n + 3 || body[3 + n] > 1 {
        return malformed;
    }
    let count = body[4 + n] as usize * 256 + body[5 + n] as usize;
    if body.len() != 6 + n + count {
        return malformed;
    }
    let class = &body[6 + n..];
    let mut out_of_range = false;
    each!(k in 0..count {
        out_of_range = out_of_range || class[k] > 5;
    });
    if out_of_range {
        return malformed;
    }
    if n > 24_576 || count > 64 {
        return Response::status(0x03);
    }
    let cmd = Bytes { buf: body, off: 3, len: n };
    let raw_secret_hit = body[3 + n] == 1;
    let mut o = Response::status(0x00);
    let mut put = |decision: u8, tier: u8, kind: u8, cause: u8, code: u8, decisive: u16| {
        o.u8(decision);
        o.u8(tier);
        o.u8(kind);
        o.u8(cause);
        o.u8(code);
        o.u16(decisive as usize);
    };
    let (valid, blank) = utf8_and_blank::<M>(&cmd);
    if !valid {
        put(0, 3, 2, 0x01, 0, 0xFFFF);
    } else if blank {
        put(0, 3, 2, 0x02, 0, 0xFFFF);
    } else {
        let l = lex::<M>(&cmd);
        if l.code == PATH_EXPANSION {
            put(0, 3, 1, 0x03, 0x0B, 0xFFFF);
        } else if l.code != LEXED {
            put(0, 3, if raw_secret_hit { 1 } else { 2 }, 0x03, l.code, 0xFFFF);
        } else if l.segments == 0 {
            put(0, 3, 2, 0x04, 0, 0xFFFF);
        } else if l.segments > 64 || l.tokens as usize > 512 {
            return Response::status(0x03);
        } else if count != l.segments as usize {
            return Response::status(0x05);
        } else {
            let (decision, tier, kind, decisive) = aggregate(class);
            put(decision, tier, kind, 0x00, 0, decisive);
        }
    }
    o
}
