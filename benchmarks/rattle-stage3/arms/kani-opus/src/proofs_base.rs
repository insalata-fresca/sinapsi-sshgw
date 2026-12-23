//! Harness support, and lemmas on the shared definitions.

use crate::defs::each;
use crate::{defs, examples, respond, Scratch};

/// Every nonempty prefix of `raw`: a raw frame body of 1 to `N` bytes.
pub fn any_prefix<const N: usize>(raw: &[u8; N]) -> &[u8] {
    let len: usize = kani::any();
    kani::assume(len >= 1 && len <= N);
    &raw[..len]
}

/// Calls the core with buffers of `P` units, `Q = P + 1` positions and `R`
/// response bytes, all with arbitrary old contents.
pub fn answer<const P: usize, const Q: usize, const R: usize>(body: &[u8]) -> ([u8; R], usize) {
    let mut out: [u8; R] = kani::any();
    let (mut a, mut b): ([u16; P], [u16; P]) = (kani::any(), kani::any());
    let (mut c, mut d): ([bool; Q], [bool; Q]) = (kani::any(), kani::any());
    let mut s = Scratch { canonical_key: &mut a, raw_key: &mut b, canonical_row: &mut c, raw_row: &mut d };
    let n = respond(body, &mut s, &mut out);
    (out, n)
}

/// `LOWER` in range form equals the frozen table on all 65,536 units.
#[kani::proof]
#[kani::unwind(1173)]
fn lower_is_the_table() {
    let u: u16 = kani::any();
    let l = defs::lower_by_table(u);
    assert!(crate::lower::lower(u) == l);
    kani::cover!(l != u);
    kani::cover!(l == u);
    for (x, y) in examples::LOWER {
        assert!(defs::lower_by_table(x) == y);
    }
}

/// Section 4: every row of the example table.
#[kani::proof]
#[kani::unwind(20)]
fn examples_match() {
    each!(i in 0..{ examples::MATCH.len() } {
        let (g, s, want) = examples::MATCH[i];
        let g = defs::key::<17>(&defs::Bytes::all(g)).0;
        let s = defs::key::<17>(&defs::Bytes::all(s)).0;
        assert!(defs::matches(&g, &defs::subject(&s)) == want);
    });
    kani::cover!(true);
}
