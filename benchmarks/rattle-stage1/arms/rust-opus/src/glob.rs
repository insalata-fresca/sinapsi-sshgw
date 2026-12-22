//! Glob matching over folded UTF-16 units (section 4).

use crate::units::key;

const SLASH: u16 = b'/' as u16;
const LF: u16 = b'\n' as u16;
const ASTERISK: u16 = b'*' as u16;
const QUESTION: u16 = b'?' as u16;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Token {
    Lit(u16),
    /// `?`: one unit other than `/`.
    QMark,
    /// `*`: any run of units other than `/`.
    Star,
    /// `**`: any run of units other than `LF`.
    DStar,
}

/// Tokenizes the key of `glob`, left to right, preferring `**` over `*`.
pub fn tokenize(glob: &str) -> Vec<Token> {
    let units = key(glob);
    let mut tokens = Vec::with_capacity(units.len());
    let mut rest = units.as_slice();
    while let Some((&first, tail)) = rest.split_first() {
        rest = tail;
        tokens.push(match first {
            ASTERISK if tail.first() == Some(&ASTERISK) => {
                rest = &tail[1..];
                Token::DStar
            }
            ASTERISK => Token::Star,
            QUESTION => Token::QMark,
            u => Token::Lit(u),
        });
    }
    tokens
}

/// `ANY(list, s)` where `k = KEY(s)`.
pub fn any(globs: &[&str], k: &[u16]) -> bool {
    globs.iter().any(|g| matches(g, k))
}

/// `MATCH(glob, s)` where `k = KEY(s)`.
///
/// Tracks the set of prefix lengths of `k` that the tokens read so far can
/// consume. Time is O(tokens * units) whatever the glob: no backtracking.
pub fn matches(glob: &str, k: &[u16]) -> bool {
    let n = k.len();
    let mut reach = Reach::start(n);
    for token in tokenize(glob) {
        match token {
            Token::Lit(u) => reach.step(k, |x| x == u),
            Token::QMark => reach.step(k, |x| x != SLASH),
            Token::Star => reach.spread(k, |x| x != SLASH),
            Token::DStar => reach.spread(k, |x| x != LF),
        }
        if reach.is_empty() {
            return false;
        }
    }
    // Rule 1, or rule 2: one final LF is free.
    reach.at[n] || (k.last() == Some(&LF) && reach.at[n - 1])
}

/// A set of positions `0..=n`; every member lies in `lo..=hi`.
struct Reach {
    at: Vec<bool>,
    lo: usize,
    hi: usize,
}

impl Reach {
    fn start(n: usize) -> Self {
        let mut at = vec![false; n + 1];
        at[0] = true;
        Reach { at, lo: 0, hi: 0 }
    }

    fn is_empty(&self) -> bool {
        self.lo > self.hi
    }

    /// Every member advances by exactly one unit accepted by `ok`, or drops out.
    fn step(&mut self, k: &[u16], ok: impl Fn(u16) -> bool) {
        let mut carry = false;
        for (at, &u) in self.at[self.lo..=self.hi].iter_mut().zip(&k[self.lo..]) {
            let next = *at && ok(u);
            *at = carry;
            carry = next;
        }
        if self.hi < k.len() {
            self.hi += 1;
        }
        // At the end of `k` there is no unit left: position n is only
        // reachable through the carry.
        self.at[self.hi] = carry;
        self.lo += 1;
        while self.lo <= self.hi && !self.at[self.lo] {
            self.lo += 1;
        }
    }

    /// Every member also reaches all positions across a run accepted by `ok`.
    fn spread(&mut self, k: &[u16], ok: impl Fn(u16) -> bool) {
        for i in self.lo..k.len() {
            if self.at[i] {
                if ok(k[i]) {
                    self.at[i + 1] = true;
                    self.hi = self.hi.max(i + 1);
                }
            } else if i >= self.hi {
                break;
            }
        }
    }
}
