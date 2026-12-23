//! UTF-8 decoding, key folding and the whitespace set (section 3).

use crate::lower::lower;

/// Result of feeding one byte to the decoder.
pub enum Step {
    More,
    /// The next UTF-16 unit of the text.
    Unit(u16),
    Bad,
}

/// Incremental UTF-8 decoder with UTF-16 output. No byte completes more than
/// one unit: the high surrogate is known after the third of four bytes.
/// `lo..=hi` is the range allowed for the next
/// continuation byte, which excludes overlong forms, surrogates and values
/// above U+10FFFF.
pub struct Decoder {
    cp: u32,
    need: u8,
    lo: u8,
    hi: u8,
}

impl Decoder {
    pub fn new() -> Self {
        Decoder { cp: 0, need: 0, lo: 0x80, hi: 0xBF }
    }

    /// True between two scalars.
    pub fn at_boundary(&self) -> bool {
        self.need == 0
    }

    pub fn push(&mut self, b: u8) -> Step {
        if self.need == 0 {
            let (bits, need, lo, hi) = match b {
                0x00..=0x7F => return Step::Unit(b as u16),
                0xC2..=0xDF => (b & 0x1F, 1, 0x80, 0xBF),
                0xE0 => (0x00, 2, 0xA0, 0xBF),
                0xED => (0x0D, 2, 0x80, 0x9F),
                0xE1..=0xEF => (b & 0x0F, 2, 0x80, 0xBF),
                0xF0 => (0x00, 3, 0x90, 0xBF),
                0xF1..=0xF3 => (b & 0x07, 3, 0x80, 0xBF),
                0xF4 => (0x04, 3, 0x80, 0x8F),
                _ => return Step::Bad,
            };
            *self = Decoder { cp: bits as u32, need, lo, hi };
            Step::More
        } else if b < self.lo || b > self.hi {
            self.need = 0;
            Step::Bad
        } else {
            let cp = (self.cp << 6) | (b & 0x3F) as u32;
            *self = Decoder { cp, need: self.need - 1, lo: 0x80, hi: 0xBF };
            match self.need {
                0 if cp > 0xFFFF => Step::Unit(0xDC00 | (cp & 0x3FF) as u16),
                0 => Step::Unit(cp as u16),
                // `cp` lacks its last six bits: 15 bits here mean four bytes.
                1 if cp > 0x3FF => Step::Unit((0xD7C0 + (cp >> 4)) as u16),
                _ => Step::More,
            }
        }
    }
}

pub fn is_space(u: u16) -> bool {
    matches!(u, 0x09..=0x0D | 0x20 | 0x85 | 0xA0 | 0x1680 | 0x2000..=0x200A
        | 0x2028 | 0x2029 | 0x202F | 0x205F | 0x3000)
}

pub struct Folded {
    /// Number of key units written.
    pub n: usize,
    pub valid: bool,
    /// A byte in `* ? [ ]` was seen.
    pub wild: bool,
}

/// Writes `KEY(s)` into `key`, which holds at least `s.len()` units.
pub fn fold(s: &[u8], key: &mut [u16]) -> Folded {
    let mut d = Decoder::new();
    let mut f = Folded { n: 0, valid: true, wild: false };
    let mut i = 0;
    while i < key.len() {
        if i < s.len() {
            let b = s[i];
            f.wild |= matches!(b, b'*' | b'?' | b'[' | b']');
            match d.push(b) {
                Step::More => {}
                Step::Bad => f.valid = false,
                Step::Unit(u) => {
                    key[f.n] = lower(u);
                    f.n += 1;
                }
            }
        }
        i += 1;
    }
    f.valid &= d.at_boundary();
    f
}

/// `(valid UTF-8, blank)`; the second value is meaningful only for valid text.
pub fn inspect(s: &[u8]) -> (bool, bool) {
    let mut d = Decoder::new();
    let (mut valid, mut blank) = (true, true);
    let mut i = 0;
    while i < s.len() {
        match d.push(s[i]) {
            Step::More => {}
            Step::Bad => valid = false,
            Step::Unit(u) => blank &= is_space(u),
        }
        i += 1;
    }
    (valid && d.at_boundary(), blank)
}
