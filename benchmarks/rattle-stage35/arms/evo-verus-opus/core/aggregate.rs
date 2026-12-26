// Executable aggregation (section 6.4).
use vstd::prelude::*;
use crate::defs::*;
use crate::invariants::*;
use crate::lexer::*;
use crate::text::*;
use crate::model::{aggregate, aggregate_steps, denied, first_secret, fold_classes, AggResult}; // [L3]

verus! {

/// A verdict, or the status byte of a non-OK response.
pub enum Outcome {
    Status(u8),
    Decided(Verdict),
}

fn deny(deny_kind: u8, cause: u8, lex_code: u8) -> (r: Outcome)
    ensures
        r == Outcome::Decided(Verdict { decision: 0, tier: 3, deny_kind, cause, lex_code, decisive: 0xFFFF }),
{
    Outcome::Decided(Verdict { decision: 0, tier: 3, deny_kind, cause, lex_code, decisive: 0xFFFF })
}

/// Steps 5 and 6.
fn fold_x(cls: &Vec<u8>) -> (v: Verdict)
    requires
        cls@.len() <= 64,
        forall|j: int| 0 <= j < cls@.len() ==> #[trigger] cls@[j] <= 5,
    ensures
        v == fold_classes(cls@, 0, Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF }), // [L3]
        v.decision == 2 ==> all_read(cls@),
        has_secret(cls@) ==> v.decision == 0 && v.deny_kind == 1 && least_secret(cls@, v.decisive as int),
        v.cause == 0,
{
    let mut v = Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF };
    let mut k: usize = 0;
    while k < cls.len()
        invariant
            k <= cls@.len() <= 64,
            forall|j: int| 0 <= j < cls@.len() ==> #[trigger] cls@[j] <= 5,
            fold_classes(cls@, 0, Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF }) == fold_classes(cls@, k as int, v), // [L3]
            forall|j: int| 0 <= j < k ==> #[trigger] cls@[j] != 5,
            v.decision == 2 ==> forall|j: int| 0 <= j < k ==> #[trigger] cls@[j] == 0,
            v.cause == 0,
        decreases cls@.len() - k,
    {
        let c = cls[k];
        if c == 5 {
            return Verdict { decision: 0, tier: 3, deny_kind: 1, cause: 0, lex_code: 0, decisive: k as u16 };
        }
        if (c == 3 || c == 4) && v.decision != 0 {
            v = Verdict { decision: 0, tier: 3, deny_kind: 2, cause: 0, lex_code: 0, decisive: k as u16 };
        } else if (c == 1 || c == 2) && v.decision != 0 {
            let t = if v.tier == 2 { 2 } else { c };
            v = Verdict { decision: 1, tier: t, deny_kind: 0, cause: 0, lex_code: 0, decisive: k as u16 };
        }
        k = k + 1;
    }
    v
}

/// Steps 1 to 6.
fn aggregate_steps_x(cmd: &Vec<u8>, raw_secret_hit: bool, cls: &Vec<u8>) -> (r: Outcome)
    requires
        cls@.len() <= 64,
        forall|j: int| 0 <= j < cls@.len() ==> #[trigger] cls@[j] <= 5,
    ensures
        match r { Outcome::Status(s) => AggResult::Status(s), Outcome::Decided(v) => AggResult::Decided(v) } == aggregate_steps(cmd@, raw_secret_hit, cls@), // [L3]
        r matches Outcome::Status(s) ==> s != 0,
        r matches Outcome::Decided(v) && v.decision == 2 ==> clean_command(cmd@, cls@),
        reaches_step_5(cmd@, cls@) && has_secret(cls@) ==> (r matches Outcome::Decided(v) && v.decision == 0
            && v.deny_kind == 1 && v.cause == 0 && least_secret(cls@, v.decisive as int)),
{
    let cs = match decode_utf8(cmd) {
        None => return deny(2, 1, 0),
        Some(cs) => cs,
    };
    if is_blank(&cs) {
        return deny(2, 2, 0);
    }
    let segs = match lex_x(cmd) {
        Lexed::Error(e, _) => return if e == 0x0B || raw_secret_hit { deny(1, 3, e) } else { deny(2, 3, e) },
        Lexed::Segments(segs) => segs,
    };
    if segs.len() == 0 {
        return deny(2, 4, 0);
    }
    if !within_caps_x(&segs) {
        return Outcome::Status(0x03);
    }
    if cls.len() != segs.len() {
        return Outcome::Status(0x05);
    }
    Outcome::Decided(fold_x(cls))
}

/// Least index with class SECRET, or 0xFFFF.
fn first_secret_x(cls: &Vec<u8>) -> (d: u16)
    requires
        cls@.len() <= 64,
    ensures
        d == first_secret(cls@, 0), // [L3]
        has_secret(cls@) ==> least_secret(cls@, d as int),
{
    let mut k: usize = 0;
    while k < cls.len()
        invariant
            k <= cls@.len() <= 64,
            first_secret(cls@, 0) == first_secret(cls@, k as int), // [L3]
            forall|j: int| 0 <= j < k ==> #[trigger] cls@[j] != 5,
        decreases cls@.len() - k,
    {
        if cls[k] == 5 {
            return k as u16;
        }
        k = k + 1;
    }
    0xFFFF
}

/// Steps 1 to 6, then the final rule for a raw secret hit on every return.
pub fn aggregate_x(cmd: &Vec<u8>, raw_secret_hit: bool, cls: &Vec<u8>) -> (r: Outcome)
    requires
        cls@.len() <= 64,
        forall|j: int| 0 <= j < cls@.len() ==> #[trigger] cls@[j] <= 5,
    ensures
        match r { Outcome::Status(s) => AggResult::Status(s), Outcome::Decided(v) => AggResult::Decided(v) } == aggregate(cmd@, raw_secret_hit, cls@), // [L3]
        r matches Outcome::Status(s) ==> s != 0,
        r matches Outcome::Decided(v) && v.decision == 2 ==> clean_command(cmd@, cls@) && !raw_secret_hit,
        raw_secret_hit ==> (r matches Outcome::Decided(v) ==> v.decision == 0 && v.deny_kind == 1),
        reaches_step_5(cmd@, cls@) && has_secret(cls@) ==> (r matches Outcome::Decided(v) && v.decision == 0
            && v.deny_kind == 1 && least_secret(cls@, v.decisive as int)),
{
    match aggregate_steps_x(cmd, raw_secret_hit, cls) {
        Outcome::Status(s) => Outcome::Status(s),
        Outcome::Decided(r) => if !raw_secret_hit {
            Outcome::Decided(r)
        } else {
            let decisive = if r.cause == 0 { first_secret_x(cls) } else { 0xFFFF };
            Outcome::Decided(Verdict { decision: 0, tier: 3, deny_kind: 1, cause: r.cause, lex_code: r.lex_code, decisive })
        },
    }
}

} // verus!
