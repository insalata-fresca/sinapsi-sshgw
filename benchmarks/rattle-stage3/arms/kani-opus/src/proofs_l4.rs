//! L2 (no panic, termination) and L4 (invariants I3 and I4) on raw frame bodies.
//! The invariants are direct predicates over the bytes that the core returns.
//! They use the notions of `defs.rs` that their text names and nothing from
//! `model.rs`.

use crate::defs::{self, *};
use crate::proofs_base::*;

const OK: u8 = 0x00;
const D_DENY: u8 = 0x00; // opcode 0x03
const D_ALLOW: u8 = 0x02;

/// Command and classes of a well-formed opcode `0x03` body.
fn command_and_classes(body: &[u8]) -> (Bytes<'_>, usize) {
    let len = 256 * body[1] as usize + body[2] as usize;
    (Bytes { buf: body, off: 3, len }, 3 + len + 3)
}

const NF: usize = 12;
/// I3: `ALLOW` needs a valid, nonblank command that lexes to at least one
/// segment, and only `READ` classes, one for each segment.
/// I4: if steps 1 to 4 pass and some class is `SECRET`, the result is
/// `(DENY, SECRET_PATH)`.
#[kani::proof]
#[kani::unwind(14)]
fn i3_fail_closed_i4_secret_dominance() {
    let mut raw: [u8; NF] = kani::any();
    raw[0] = 0x03;
    let body = any_prefix(&raw);
    let (o, _) = answer::<1, 2, { 9 + 5 * (NF - 6) / 2 }>(body);
    if o[0] != 0x01 {
        // Not MALFORMED, so the fields are where section 7.6 puts them.
        let (cmd, classes) = command_and_classes(body);
        let count = body.len() - classes;
        let (valid, blank) = utf8_and_blank::<{ NF - 6 }>(&cmd);
        let l = defs::lex::<{ NF - 6 }>(&cmd);
        let lexed = valid && !blank && l.code == LEXED && l.segments >= 1;
        // `k` stands for any class.
        let k: usize = kani::any();
        kani::assume(k < NF);
        let class = if k >= classes && k < body.len() { Some(body[k]) } else { None };
        let allow = o[0] == OK && o[1] == D_ALLOW;
        if allow {
            assert!(lexed); // I3, command
            assert!(count == l.segments as usize && (class.is_none() || class == Some(0x00))); // I3, classes
        }
        let secret = lexed && l.segments as usize == count && class == Some(0x05);
        if secret {
            assert!(o[0] == OK && o[1] == D_DENY && o[3] == 0x01); // I4
        }
        kani::cover!(allow && count == 1);
        kani::cover!(allow && count == 2);
        kani::cover!(o[0] == OK && !allow && !secret);
        kani::cover!(secret && count == 1);
        kani::cover!(secret && count == 2 && body[classes] == 0x03);
    }
}
