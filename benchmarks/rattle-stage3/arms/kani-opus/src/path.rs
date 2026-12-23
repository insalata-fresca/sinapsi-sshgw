//! Path policy: canonicalizer, glob automaton and policy scan (sections 4, 5).

use crate::lower::lower;
use crate::{MAX_GLOB, MAX_GLOBS, MAX_SAFE};
use crate::text::{Decoder, Step};

const LF: u16 = 0x0A;
const SLASH: u16 = 0x2F;

/// Index of each policy list in wire order.
const PROTECTED: u8 = 0;
const SAFE: u8 = 1;
const GLOBAL_DENY: u8 = 2;
const GLOBAL_ALLOW_OVERRIDE: u8 = 3;
const ALLOW: u8 = 4;

/// Writes the canonical form of `p` (which starts with `/`) into `c` and
/// returns its length, or `None` when `..` leaves the root. `c` holds at least
/// `p.len()` bytes. `c[..w]` is the stack, each entry stored as `/seg`; the
/// current segment is staged behind it at `c[w + 1..]`.
pub fn canonicalize(p: &[u8], c: &mut [u8]) -> Option<usize> {
    let (mut w, mut len) = (0, 0);
    let mut escapes = false;
    let mut i = 1;
    while i <= c.len() {
        if i < p.len() && p[i] != b'/' {
            c[w + 1 + len] = p[i];
            len += 1;
        } else if i <= p.len() {
            let dot = len >= 1 && c[w + 1] == b'.';
            if len == 0 || (len == 1 && dot) {
                // empty and "." segments vanish
            } else if len == 2 && dot && c[w + 2] == b'.' {
                if w == 0 {
                    escapes = true;
                } else {
                    w = last_slash(c, w);
                }
            } else {
                c[w] = b'/';
                w += 1 + len;
            }
            len = 0;
        }
        i += 1;
    }
    if escapes {
        return None;
    }
    if w == 0 {
        c[0] = b'/';
        w = 1;
    }
    Some(w)
}

/// Position of the last `/` in `c[..w]`.
fn last_slash(c: &[u8], w: usize) -> usize {
    let mut at = 0;
    let mut j = 0;
    while j < w && j < c.len() {
        if c[j] == b'/' {
            at = j;
        }
        j += 1;
    }
    at
}

/// One glob token as a rule on key units. A unit passes when
/// `(unit == value) == equal`. The token takes exactly one passing unit, or
/// any number of them if `many` is set.
#[derive(Clone, Copy)]
struct Token {
    many: bool,
    value: u16,
    equal: bool,
}

const QMARK: Token = Token { many: false, value: SLASH, equal: false };
const STAR: Token = Token { many: true, value: SLASH, equal: false };
const DSTAR: Token = Token { many: true, value: LF, equal: false };

fn literal(u: u16) -> Token {
    Token { many: false, value: lower(u), equal: true }
}

/// A key together with the state of the glob automaton that reads it:
/// `row[j]` holds when the tokens so far match exactly `key[..j]`.
pub struct Subject<'a> {
    pub key: &'a [u16],
    pub row: &'a mut [bool],
    pub n: usize,
    /// No token yet: the row stands for `[true, false, ..]`.
    fresh: bool,
    /// Some position is still reachable.
    live: bool,
    /// The current `safe` entry equals the key so far.
    same: bool,
}

impl<'a> Subject<'a> {
    pub fn new(key: &'a [u16], row: &'a mut [bool], n: usize) -> Self {
        Subject { key, row, n, fresh: true, live: true, same: true }
    }

    fn begin(&mut self) {
        self.fresh = true;
        self.live = true;
        self.same = true;
    }

    fn advance(&mut self, t: Token) {
        if !self.live {
            return;
        }
        // Old row, new row and key unit at j - 1.
        let (mut old_left, mut new_left, mut unit) = (false, false, 0u16);
        let (key, row) = (self.key, &mut *self.row);
        let (n, fresh, mut live) = (self.n, self.fresh, false);
        let mut j = 0;
        while j <= n && j < row.len() {
            let old = if fresh { j == 0 } else { row[j] };
            let left = if t.many { new_left } else { old_left };
            let new = (t.many & old) | (left & ((unit == t.value) == t.equal));
            row[j] = new;
            live |= new;
            old_left = old;
            new_left = new;
            if j < key.len() {
                unit = key[j];
            }
            j += 1;
        }
        self.fresh = false;
        self.live = live;
    }

    fn reached(&self, j: usize) -> bool {
        if self.fresh {
            j == 0
        } else {
            self.live && self.row[j]
        }
    }

    /// The glob read so far matches the key; one final LF is free.
    fn accepts(&self) -> bool {
        self.reached(self.n)
            || (self.n > 0 && self.key[self.n - 1] == LF && self.reached(self.n - 1))
    }

    fn compare(&mut self, at: usize, b: u8) {
        self.same = self.same && at < self.n && self.key[at] == b as u16;
    }
}

/// What one pass over the six lists establishes.
#[derive(Clone, Copy, Default)]
pub struct Hits {
    /// The lists do not end exactly at the end of the body.
    pub malformed: bool,
    /// A list or entry cap is exceeded.
    pub over: bool,
    /// A glob is not valid UTF-8 or a `safe` entry has a forbidden byte.
    pub bad: bool,
    protected_c: bool,
    protected_p: bool,
    safe_c: bool,
    safe_p: bool,
    global_deny: bool,
    global_allow_override: bool,
    has_allow: bool,
    allow: bool,
    deny: bool,
}

impl Hits {
    fn finish_entry(&mut self, list: u8, len: usize, c: &Subject, p: &Subject) {
        if list == SAFE {
            self.safe_c |= c.same && len == c.n;
            self.safe_p |= p.same && len == p.n;
            return;
        }
        let hit = c.accepts();
        match list {
            PROTECTED => {
                self.protected_c |= hit;
                self.protected_p |= p.accepts();
            }
            GLOBAL_DENY => self.global_deny |= hit,
            GLOBAL_ALLOW_OVERRIDE => self.global_allow_override |= hit,
            ALLOW => {
                self.has_allow = true;
                self.allow |= hit;
            }
            _ => self.deny |= hit,
        }
    }

    /// Steps 6 to 9 of section 5.2, as a wire verdict.
    pub fn verdict(&self) -> u8 {
        if (self.protected_c && !self.safe_c) || (self.protected_p && !self.safe_p) {
            0x05
        } else if self.has_allow {
            if !self.allow {
                0x06
            } else if self.deny {
                0x07
            } else {
                0x00
            }
        } else if (self.global_deny || self.deny) && !self.global_allow_override {
            0x08
        } else {
            0x00
        }
    }
}

#[derive(PartialEq)]
enum Phase {
    High,
    Low,
    Entry,
}

/// Reads the six encoded lists once, byte by byte: checks their structure, the
/// caps and the content of every entry, and runs every glob against the
/// canonical key `c` (and `protected` against the raw key `p` as well).
pub fn scan(lists: &[u8], c: &mut Subject, p: &mut Subject) -> Hits {
    let mut h = Hits::default();
    let mut phase = Phase::High;
    let mut high = 0u8;
    let mut next_list = 0u8; // list whose count comes next
    let mut left = 0u16; // entries left in the current list
    let (mut at, mut len) = (0u16, 0u16); // position in and length of the entry
    let mut dec = Decoder::new();
    let mut second_star = false;
    let mut globs = 0u32; // declared globs in all lists
    let mut i = 0;
    while i < lists.len() {
        let b = lists[i];
        let list = next_list.wrapping_sub(1);
        let mut entry_ends = false;
        if phase == Phase::High {
            h.malformed = h.malformed || (next_list == 6 && left == 0); // trailing bytes
            high = b;
            phase = Phase::Low;
        } else if phase == Phase::Low {
            let v = (high as u16) << 8 | b as u16;
            phase = Phase::High;
            if left == 0 {
                if next_list == SAFE {
                    h.over = h.over || v as usize > MAX_SAFE;
                } else {
                    globs = globs.wrapping_add(v as u32); // at most 32,768 counts
                }
                next_list = next_list.wrapping_add(1);
                left = v;
            } else {
                at = 0;
                len = v;
                h.over = h.over || v as usize > MAX_GLOB; // the cap of a safe entry too
                dec = Decoder::new();
                second_star = false;
                c.begin();
                p.begin();
                if v > 0 {
                    phase = Phase::Entry;
                } else {
                    entry_ends = true;
                }
            }
        } else {
            if list == SAFE {
                h.bad = h.bad || b < 0x20 || b > 0x7E || (b >= b'A' && b <= b'Z');
                c.compare(at as usize, b);
                p.compare(at as usize, b);
            } else {
                match dec.push(b) {
                    Step::More => {}
                    Step::Bad => h.bad = true,
                    Step::Unit(_) if second_star => second_star = false,
                    Step::Unit(u) => {
                        let token = if u == b'?' as u16 {
                            QMARK
                        } else if u != b'*' as u16 {
                            literal(u)
                        } else if at + 1 < len && i + 1 < lists.len() && lists[i + 1] == b'*' {
                            second_star = true;
                            DSTAR
                        } else {
                            STAR
                        };
                        c.advance(token);
                        if list == PROTECTED {
                            p.advance(token);
                        }
                    }
                }
            }
            at = at.wrapping_add(1);
            if at == len {
                h.bad = h.bad || !dec.at_boundary();
                phase = Phase::High;
                entry_ends = true;
            }
        }
        if entry_ends {
            h.finish_entry(list, len as usize, c, p);
            left = left.wrapping_sub(1);
        }
        i += 1;
    }
    h.malformed = h.malformed || next_list != 6 || left != 0 || phase != Phase::High;
    h.over = h.over || globs as usize > MAX_GLOBS;
    h
}
