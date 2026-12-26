// The L3 model: EVAL (section 5.2), the aggregation (section 6.4) and the complete response (section 7).
// Nothing in invariants.rs depends on this file.
use vstd::prelude::*;
use crate::defs::*;

verus! {

/// EVAL(p, policy): verdict byte of section 7.4 and canonical path.
pub open spec fn eval(p: Seq<u8>, pol: Policy) -> (u8, Seq<u8>) {
    let none = Seq::<u8>::empty();
    if p.len() == 0 || p[0] != 0x2F {
        (0x01, none)
    } else if !valid_utf8(p) {
        (0x02, none)
    } else if has_wildcard(p) {
        (0x03, none)
    } else {
        match canon(p) {
            None => (0x04, none),
            Some(c) => if prot(pol, c) || prot(pol, p) {
                (0x05, c)
            } else if any(pol.deny, c) {
                if pol.allow.len() > 0 {
                    (0x07, c)
                } else {
                    (0x08, c)
                }
            } else if any(pol.global_deny, c) && !any(pol.global_allow_override, c) {
                (0x08, c)
            } else if pol.allow.len() > 0 && !any(pol.allow, c) {
                (0x06, c)
            } else {
                (0x00, c)
            },
        }
    }
}

/// Result of section 6.4: a verdict or a non-OK status byte.
pub enum AggResult {
    Status(u8),
    Decided(Verdict),
}

pub open spec fn denied(deny_kind: u8, cause: u8, lex_code: u8) -> AggResult {
    AggResult::Decided(Verdict { decision: 0, tier: 3, deny_kind, cause, lex_code, decisive: 0xFFFF })
}

/// Step 5 from index `k` with accumulator `v` (which carries `d` in `decisive`), then step 6.
pub open spec fn fold_classes(cls: Seq<u8>, k: int, v: Verdict) -> Verdict
    decreases cls.len() - k,
{
    if 0 <= k < cls.len() {
        let c = cls[k];
        if c == 5 {
            Verdict { decision: 0, tier: 3, deny_kind: 1, cause: 0, lex_code: 0, decisive: k as u16 }
        } else if (c == 3 || c == 4) && v.decision != 0 {
            fold_classes(cls, k + 1,
                Verdict { decision: 0, tier: 3, deny_kind: 2, cause: 0, lex_code: 0, decisive: k as u16 })
        } else if (c == 1 || c == 2) && v.decision != 0 {
            let t = if v.tier == 2 { 2 } else { c };
            fold_classes(cls, k + 1,
                Verdict { decision: 1, tier: t, deny_kind: 0, cause: 0, lex_code: 0, decisive: k as u16 })
        } else {
            fold_classes(cls, k + 1, v)
        }
    } else {
        v
    }
}

/// Steps 1 to 6: the original result `r`, before the final rule for a raw secret hit.
pub open spec fn aggregate_steps(cmd: Seq<u8>, raw_secret_hit: bool, cls: Seq<u8>) -> AggResult {
    if !valid_utf8(cmd) {
        denied(2, 1, 0)
    } else if blank(cmd) {
        denied(2, 2, 0)
    } else {
        match lex(cmd) {
            LexResult::Error(e, _) => if e == 0x0B || raw_secret_hit { denied(1, 3, e) } else { denied(2, 3, e) },
            LexResult::Lexed(segs) => if segs.len() == 0 {
                denied(2, 4, 0)
            } else if !lex_within_caps(segs) {
                AggResult::Status(0x03)
            } else if cls.len() != segs.len() {
                AggResult::Status(0x05)
            } else {
                AggResult::Decided(fold_classes(cls, 0,
                    Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF }))
            },
        }
    }
}

/// Least index from `k` on with class SECRET, or 0xFFFF.
pub open spec fn first_secret(cls: Seq<u8>, k: int) -> int
    decreases cls.len() - k,
{
    if 0 <= k < cls.len() {
        if cls[k] == 5 { k } else { first_secret(cls, k + 1) }
    } else {
        0xFFFF
    }
}

/// The aggregation: steps 1 to 6, then the final rule on every return.
pub open spec fn aggregate(cmd: Seq<u8>, raw_secret_hit: bool, cls: Seq<u8>) -> AggResult {
    match aggregate_steps(cmd, raw_secret_hit, cls) {
        AggResult::Status(s) => AggResult::Status(s),
        AggResult::Decided(r) => if !raw_secret_hit {
            AggResult::Decided(r)
        } else {
            AggResult::Decided(Verdict {
                decision: 0,
                tier: 3,
                deny_kind: 1,
                cause: r.cause,
                lex_code: r.lex_code,
                decisive: if r.cause == 0 { first_secret(cls, 0) as u16 } else { 0xFFFF },
            })
        },
    }
}

// ---------------------------------------------------------------- response encoding

pub open spec fn be16(n: int) -> Seq<u8> {
    seq![(n / 256) as u8, (n % 256) as u8]
}

pub open spec fn enc_bytes(s: Seq<u8>) -> Seq<u8> {
    be16(s.len() as int) + s
}

pub open spec fn enc_tokens(seg: Seq<Seq<u8>>) -> Seq<u8>
    decreases seg.len(),
{
    if seg.len() == 0 { Seq::<u8>::empty() } else { enc_tokens(seg.drop_last()) + enc_bytes(seg.last()) }
}

pub open spec fn enc_segments(segs: Seq<Seq<Seq<u8>>>) -> Seq<u8>
    decreases segs.len(),
{
    if segs.len() == 0 {
        Seq::<u8>::empty()
    } else {
        enc_segments(segs.drop_last()) + (be16(segs.last().len() as int) + enc_tokens(segs.last()))
    }
}

pub open spec fn respond_path(b: Seq<u8>) -> Seq<u8> {
    match parse_path(b) {
        None => seq![0x01u8],
        Some(r) => if !path_req_within_caps(r) {
            seq![0x03u8]
        } else if !policy_ok(r.pol) {
            seq![0x04u8]
        } else {
            let (verdict, c) = eval(r.path, r.pol);
            seq![0x00u8, verdict] + enc_bytes(c)
        },
    }
}

pub open spec fn respond_lex(b: Seq<u8>) -> Seq<u8> {
    match parse_cmd(b) {
        None => seq![0x01u8],
        Some(cmd) => if cmd.len() > 24576 {
            seq![0x03u8]
        } else {
            match lex(cmd) {
                LexResult::Error(e, d) => seq![0x00u8, e, d],
                LexResult::Lexed(segs) => if !lex_within_caps(segs) {
                    seq![0x03u8]
                } else {
                    seq![0x00u8, 0x00u8, 0x00u8] + (be16(segs.len() as int) + enc_segments(segs))
                },
            }
        },
    }
}

pub open spec fn respond_agg(b: Seq<u8>) -> Seq<u8> {
    match parse_agg(b) {
        None => seq![0x01u8],
        Some(r) => if !agg_req_within_caps(r) {
            seq![0x03u8]
        } else {
            match aggregate(r.cmd, r.raw_secret_hit, r.cls) {
                AggResult::Status(s) => seq![s],
                AggResult::Decided(v) =>
                    seq![0x00u8, v.decision, v.tier, v.deny_kind, v.cause, v.lex_code] + be16(v.decisive as int),
            }
        },
    }
}

/// The complete response body for a complete frame body (section 7.2). An empty body cannot
/// arrive (section 7.1); it is given the MALFORMED response here so that the function is total.
pub open spec fn response(b: Seq<u8>) -> Seq<u8> {
    if b.len() == 0 {
        seq![0x01u8]
    } else if b[0] == 0x01 {
        respond_path(b)
    } else if b[0] == 0x02 {
        respond_lex(b)
    } else if b[0] == 0x03 {
        respond_agg(b)
    } else {
        seq![0x02u8]
    }
}

} // verus!
