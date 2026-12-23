use crate::unicode_lower::lookup_unicode15_lower;

/// Single-byte-step RFC 3629 UTF-8 state machine (constant +1 loop stride).
struct Utf8Decoder {
    need: u8,
    min_cont: u8,
    max_cont: u8,
    cp: u32,
}

enum Step {
    NeedMore,
    Scalar(u32),
    Invalid,
}

impl Utf8Decoder {
    fn new() -> Self {
        Self {
            need: 0,
            min_cont: 0x80,
            max_cont: 0xBF,
            cp: 0,
        }
    }

    fn feed(&mut self, b: u8) -> Step {
        if self.need == 0 {
            if b <= 0x7F {
                return Step::Scalar(b as u32);
            }
            if (0xC2..=0xDF).contains(&b) {
                self.cp = (b & 0x1F) as u32;
                self.need = 1;
                self.min_cont = 0x80;
                self.max_cont = 0xBF;
                return Step::NeedMore;
            }
            if (0xE0..=0xEF).contains(&b) {
                self.cp = (b & 0x0F) as u32;
                self.need = 2;
                self.min_cont = if b == 0xE0 { 0xA0 } else { 0x80 };
                self.max_cont = if b == 0xED { 0x9F } else { 0xBF };
                return Step::NeedMore;
            }
            if (0xF0..=0xF4).contains(&b) {
                self.cp = (b & 0x07) as u32;
                self.need = 3;
                self.min_cont = if b == 0xF0 { 0x90 } else { 0x80 };
                self.max_cont = if b == 0xF4 { 0x8F } else { 0xBF };
                return Step::NeedMore;
            }
            return Step::Invalid;
        }

        if b < self.min_cont || b > self.max_cont {
            return Step::Invalid;
        }
        self.cp = (self.cp << 6) | ((b & 0x3F) as u32);
        self.need -= 1;
        self.min_cont = 0x80;
        self.max_cont = 0xBF;
        if self.need == 0 {
            Step::Scalar(self.cp)
        } else {
            Step::NeedMore
        }
    }

    fn is_done(&self) -> bool {
        self.need == 0
    }
}

/// Check whether `bytes` is well-formed UTF-8 per RFC 3629.
pub fn is_valid_utf8(bytes: &[u8]) -> bool {
    let mut dec = Utf8Decoder::new();
    let mut i = 0usize;
    while i < bytes.len() {
        if matches!(dec.feed(bytes[i]), Step::Invalid) {
            return false;
        }
        i += 1;
    }
    dec.is_done()
}

/// Apply `LOWER(u)` per Section 3 of the specification.
pub fn lower_unit(u: u16) -> u16 {
    if u < 0x0080 {
        if (0x0041..=0x005A).contains(&u) {
            return u + 32;
        }
        return u;
    }
    if u == 0x0130 || (0xD800..=0xDFFF).contains(&u) {
        return u;
    }
    lookup_unicode15_lower(u)
}

/// Compute `KEY(s)` = `LOWER` applied to every UTF-16 code unit of valid UTF-8 `bytes`.
pub fn key_of_valid_utf8(bytes: &[u8]) -> Vec<u16> {
    let n = bytes.len();
    let mut out = vec![0u16; n];
    let mut len = 0usize;
    let mut dec = Utf8Decoder::new();
    let mut i = 0usize;
    while i < n {
        match dec.feed(bytes[i]) {
            Step::Scalar(cp) => {
                if cp <= 0xFFFF {
                    out[len] = lower_unit(cp as u16);
                    len += 1;
                } else {
                    let adj = cp - 0x10000;
                    out[len] = (0xD800 + (adj >> 10)) as u16;
                    out[len + 1] = (0xDC00 + (adj & 0x3FF)) as u16;
                    len += 2;
                }
            }
            Step::NeedMore => {}
            Step::Invalid => break,
        }
        i += 1;
    }
    out.truncate(len);
    out
}

/// Check whether one Unicode scalar is whitespace per Section 3 (`Blank`).
pub fn is_blank_scalar(c: u32) -> bool {
    matches!(
        c,
        0x0009..=0x000D
            | 0x0020
            | 0x0085
            | 0x00A0
            | 0x1680
            | 0x2000..=0x200A
            | 0x2028
            | 0x2029
            | 0x202F
            | 0x205F
            | 0x3000
    )
}

/// Check whether a valid UTF-8 byte string is blank per Section 3.
pub fn is_blank_valid_utf8(bytes: &[u8]) -> bool {
    let mut dec = Utf8Decoder::new();
    let mut i = 0usize;
    while i < bytes.len() {
        match dec.feed(bytes[i]) {
            Step::Scalar(cp) => {
                if !is_blank_scalar(cp) {
                    return false;
                }
            }
            Step::NeedMore => {}
            Step::Invalid => return false,
        }
        i += 1;
    }
    dec.is_done()
}
