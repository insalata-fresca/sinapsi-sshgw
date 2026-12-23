use crate::predicates::{lexer, text, Lex};

pub struct Answer<const M: usize> {
    pub data: [u8; M],
    pub len: usize,
}
impl<const M: usize> Answer<M> {
    pub const fn start(status: u8) -> Self {
        let mut data = [0; M];
        data[0] = status;
        Self { data, len: 1 }
    }
    pub const fn byte(&mut self, v: u8) {
        self.data[self.len] = v;
        self.len += 1;
    }
    pub const fn short(&mut self, v: usize) {
        self.byte((v / 256) as u8);
        self.byte(v as u8)
    }
    pub fn as_slice(&self) -> &[u8] {
        &self.data[..self.len]
    }
}
const fn decision<const M: usize>(d: u8, t: u8, k: u8, c: u8, e: u8, index: usize) -> Answer<M> {
    let mut a = Answer::start(0);
    a.byte(d);
    a.byte(t);
    a.byte(k);
    a.byte(c);
    a.byte(e);
    a.short(index);
    a
}
// Select first secret, otherwise first classifier block, otherwise last
// writer. Track the highest requested tier independently of the index.
pub const fn fold<const M: usize>(classes: &[u8]) -> Answer<M> {
    let mut deny = 65535;
    let mut write = 65535;
    let mut tier = 0;
    let mut secret = 65535;
    let mut k = classes.len();
    while k > 0 {
        k -= 1;
        match classes[k] {
            5 => secret = k,
            3 | 4 => deny = k,
            1 | 2 => {
                if write == 65535 {
                    write = k
                }
                if tier < classes[k] {
                    tier = classes[k]
                }
            }
            _ => {}
        }
    }
    if secret != 65535 {
        decision(0, 3, 1, 0, 0, secret)
    } else if deny != 65535 {
        decision(0, 3, 2, 0, 0, deny)
    } else if tier > 0 {
        decision(1, tier, 0, 0, 0, write)
    } else {
        decision(2, 0, 0, 0, 0, 65535)
    }
}
pub const fn encode<const N: usize, const M: usize>(r: &Lex<N>) -> Answer<M> {
    let mut a = Answer::start(0);
    a.byte(r.code);
    a.byte(r.detail);
    if r.code != 0 {
        return a;
    }
    if r.segments > 64 || r.tokens > 512 {
        return Answer::start(3);
    }
    a.short(r.segments);
    let mut first = 0;
    let mut k = 0;
    let mut pos = 0;
    let mut header = 0;
    // Emit the token list as a stream of events, one header or data byte per step.
    while k < r.tokens {
        if pos == r.end[k] {
            if k == first {
                header = a.len;
                a.short(0)
            }
            a.short(r.end[k + 1] - pos);
        }
        if pos < r.end[k + 1] {
            a.byte(r.data[pos]);
            pos += 1;
        }
        if pos == r.end[k + 1] {
            k += 1;
            if r.cut[k - 1] {
                a.data[header] = ((k - first) / 256) as u8;
                a.data[header + 1] = (k - first) as u8;
                first = k
            }
        }
    }
    a
}
pub fn pipeline<const N: usize, const M: usize>(cmd: &[u8], raw: u8, cls: &[u8]) -> Answer<M> {
    let (valid, blank) = text(cmd);
    if !valid {
        return decision(0, 3, 2, 1, 0, 65535);
    }
    if blank {
        return decision(0, 3, 2, 2, 0, 65535);
    }
    let r = lexer::<N>(cmd);
    if r.code != 0 {
        return decision(
            0,
            3,
            if raw == 1 || r.code == 11 { 1 } else { 2 },
            3,
            r.code,
            65535,
        );
    }
    if r.segments == 0 {
        return decision(0, 3, 2, 4, 0, 65535);
    }
    if r.segments > 64 || r.tokens > 512 {
        return Answer::start(3);
    }
    if r.segments != cls.len() {
        return Answer::start(5);
    }
    fold(cls)
}
pub fn num(b: &[u8], at: usize) -> usize {
    u16::from_be_bytes([b[at], b[at + 1]]) as usize
}
pub fn reference<const N: usize, const M: usize>(storage: &[u8], length: usize) -> Answer<M> {
    let b = &storage[..length];
    if b[0] == 1 {
        if storage.len() < 15 || length < 15 {
            return Answer::start(1);
        }
        return crate::policy_spec::response(b);
    }
    if !matches!(b[0], 2 | 3) {
        return Answer::start(2);
    }
    if length < 3 {
        return Answer::start(1);
    }
    let n = num(b, 1);
    let payload = &b[3..];
    if n > payload.len() {
        return Answer::start(1);
    }
    let cmd = &payload[..n];
    let trailer = &payload[n..];
    if b[0] == 2 {
        if !trailer.is_empty() {
            return Answer::start(1);
        }
        if n > 24576 {
            return Answer::start(3);
        }
        return encode(&lexer::<N>(cmd));
    }
    if trailer.len() < 3 || trailer[0] >= 2 || num(trailer, 1) != trailer.len() - 3 {
        return Answer::start(1);
    }
    let classes = &trailer[3..];
    let mut i = classes.len();
    while i > 0 {
        i -= 1;
        if classes[i] >= 6 {
            return Answer::start(1);
        }
    }
    if n > 24576 || classes.len() > 64 {
        return Answer::start(3);
    }
    pipeline::<N, M>(cmd, trailer[0], classes)
}
