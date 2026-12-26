//! L4 security invariants I1 to I4 (Section 8 of the specification).
//!
//! Strictly independent of `spec_l3`: this module imports ZERO symbols from `spec_l3`.
//! Each theorem calls the executable core entry point `handle_frame` directly and
//! speaks about the exact response bytes it returns (Gate G8, Section 3.2).

use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::path_policy::{path_passes_prechecks, path_passes_steps_1_to_6};
use crate::handle_frame;

verus! {

/// `list2` is `list1` with zero or more entries appended (`list1` is a prefix of `list2`).
pub open spec fn is_prefix_seq<T>(a: Seq<T>, b: Seq<T>) -> bool {
    a.len() <= b.len() && forall|i: int| 0 <= i < a.len() ==> a[i] == b[i]
}

/// `pol2` equals `pol1` with entries appended to `deny`, `global_deny`, or `protected`
/// (all other lists unchanged).
pub open spec fn policy_deny_extended(pol1: PolicySpec, pol2: PolicySpec) -> bool {
    is_prefix_seq(pol1.protected, pol2.protected)
        && pol1.safe == pol2.safe
        && is_prefix_seq(pol1.global_deny, pol2.global_deny)
        && pol1.global_allow_override == pol2.global_allow_override
        && pol1.allow == pol2.allow
        && is_prefix_seq(pol1.deny, pol2.deny)
}

proof fn lemma_any_glob_monotone(g1: Seq<Seq<u8>>, g2: Seq<Seq<u8>>, s: Seq<u8>)
    requires
        is_prefix_seq(g1, g2),
        any_glob_spec(g1, s),
    ensures
        any_glob_spec(g2, s),
{
    let i = choose|i: int| 0 <= i < g1.len() && match_glob_spec(g1[i], s);
    assert(g2[i] == g1[i]);
}

proof fn lemma_prot_monotone(
    p1: Seq<Seq<u8>>,
    p2: Seq<Seq<u8>>,
    safe: Seq<Seq<u8>>,
    s: Seq<u8>,
)
    requires
        is_prefix_seq(p1, p2),
        prot_spec(p1, safe, s),
    ensures
        prot_spec(p2, safe, s),
{
    lemma_any_glob_monotone(p1, p2, s);
}

/// **I1 Protected dominance (unbounded, independent of L3).**
///
/// For every valid in-cap opcode `0x01` frame `frame`, if `p` passes canonicalization
/// yielding `c` and `PROT(c)` or `PROT(p)` holds, then `handle_frame(frame)` does NOT
/// return `(OK, ALLOW)`, for every content of `allow`, `deny`, `globalDeny` and
/// `globalAllowOverride`.
pub fn theorem_i1_protected_dominance(frame: &[u8]) -> (out: Vec<u8>)
    requires
        1 <= frame@.len() <= MAX_FRAME_LEN,
        match decode_op01_spec(frame@) {
            Some((p, pol)) =>
                op01_within_caps_spec(p, pol)
                && is_valid_policy_spec(pol)
                && path_passes_prechecks(p)
                && (prot_spec(pol.protected, pol.safe, canonicalize_spec(p).unwrap())
                    || prot_spec(pol.protected, pol.safe, p)),
            None => false,
        },
    ensures
        !(out@.len() >= 2 && out@[0] == STATUS_OK && out@[1] == VERDICT_ALLOW),
{
    handle_frame(frame)
}

/// **I2 Deny monotonicity + D5 explicit server-deny priority (unbounded, independent of L3).**
///
/// 1. Append monotonicity: for any two valid in-cap opcode `0x01` frames with the same path `p`,
///    where `pol2` equals `pol1` with entries appended to `deny`, `globalDeny`, or `protected`:
///    if `handle_frame(frame2)` returns `(OK, ALLOW)`, then `handle_frame(frame1)` returns `(OK, ALLOW)`.
/// 2. D5 server-deny priority: for either frame, whenever steps 1–6 pass and `ANY(deny, c)` holds,
///    `handle_frame` returns `DENY_RULE` in allowlist mode or `DENY_DENYLIST` in default mode,
///    regardless of `globalAllowOverride`, `globalDeny`, and `allow` membership.
pub fn theorem_i2_deny_monotonicity(frame1: &[u8], frame2: &[u8]) -> (outs: (Vec<u8>, Vec<u8>))
    requires
        1 <= frame1@.len() <= MAX_FRAME_LEN,
        1 <= frame2@.len() <= MAX_FRAME_LEN,
        match (decode_op01_spec(frame1@), decode_op01_spec(frame2@)) {
            (Some((p1, pol1)), Some((p2, pol2))) =>
                p1 == p2
                && op01_within_caps_spec(p1, pol1)
                && is_valid_policy_spec(pol1)
                && op01_within_caps_spec(p2, pol2)
                && is_valid_policy_spec(pol2)
                && policy_deny_extended(pol1, pol2),
            _ => false,
        },
    ensures
        (outs.1@.len() >= 2 && outs.1@[0] == STATUS_OK && outs.1@[1] == VERDICT_ALLOW)
            ==> (outs.0@.len() >= 2 && outs.0@[0] == STATUS_OK && outs.0@[1] == VERDICT_ALLOW),
        // D5 explicit server-deny priority on frame1
        match decode_op01_spec(frame1@) {
            Some((p1, pol1)) =>
                (path_passes_steps_1_to_6(p1, pol1) && any_glob_spec(pol1.deny, canonicalize_spec(p1).unwrap()))
                    ==> (outs.0@.len() >= 2
                        && outs.0@[0] == STATUS_OK
                        && outs.0@[1] == if pol1.allow.len() > 0 { VERDICT_DENY_RULE } else { VERDICT_DENY_DENYLIST }),
            None => true,
        },
        // D5 explicit server-deny priority on frame2
        match decode_op01_spec(frame2@) {
            Some((p2, pol2)) =>
                (path_passes_steps_1_to_6(p2, pol2) && any_glob_spec(pol2.deny, canonicalize_spec(p2).unwrap()))
                    ==> (outs.1@.len() >= 2
                        && outs.1@[0] == STATUS_OK
                        && outs.1@[1] == if pol2.allow.len() > 0 { VERDICT_DENY_RULE } else { VERDICT_DENY_DENYLIST }),
            None => true,
        },
{
    let out1 = handle_frame(frame1);
    let out2 = handle_frame(frame2);
    proof {
        let (p, pol1) = decode_op01_spec(frame1@).unwrap();
        let (_, pol2) = decode_op01_spec(frame2@).unwrap();
        if out2@.len() >= 2 && out2@[0] == STATUS_OK && out2@[1] == VERDICT_ALLOW {
            let c = canonicalize_spec(p).unwrap();
            if prot_spec(pol1.protected, pol1.safe, c) {
                lemma_prot_monotone(pol1.protected, pol2.protected, pol1.safe, c);
                assert(false);
            }
            if prot_spec(pol1.protected, pol1.safe, p) {
                lemma_prot_monotone(pol1.protected, pol2.protected, pol1.safe, p);
                assert(false);
            }
            if any_glob_spec(pol1.deny, c) {
                lemma_any_glob_monotone(pol1.deny, pol2.deny, c);
                assert(false);
            }
            if any_glob_spec(pol1.global_deny, c) {
                lemma_any_glob_monotone(pol1.global_deny, pol2.global_deny, c);
            }
        }
    }
    (out1, out2)
}

/// **I2 (D5 clause) Explicit server-deny priority (unbounded, independent of L3).**
///
/// Whenever steps 1–6 pass and `ANY(deny, c)` holds, `handle_frame(frame)` returns
/// `(OK, DENY_RULE, ...)` in allowlist mode or `(OK, DENY_DENYLIST, ...)` in default mode,
/// regardless of `globalAllowOverride`, `globalDeny`, and `allow` membership.
pub fn theorem_i2_server_deny_priority(frame: &[u8]) -> (out: Vec<u8>)
    requires
        1 <= frame@.len() <= MAX_FRAME_LEN,
        match decode_op01_spec(frame@) {
            Some((p, pol)) =>
                op01_within_caps_spec(p, pol)
                && is_valid_policy_spec(pol)
                && path_passes_steps_1_to_6(p, pol)
                && any_glob_spec(pol.deny, canonicalize_spec(p).unwrap()),
            None => false,
        },
    ensures
        out@.len() >= 2,
        out@[0] == STATUS_OK,
        out@[1] == if decode_op01_spec(frame@).unwrap().1.allow.len() > 0 { VERDICT_DENY_RULE } else { VERDICT_DENY_DENYLIST },
{
    handle_frame(frame)
}

/// **I3 Fail closed (unbounded, independent of L3, amended by D4).**
///
/// For every opcode `0x03` frame `frame`, if `handle_frame(frame)` returns `(OK, ALLOW, ...)`,
/// then `frame` decodes to `(cmd, rawSecretHit, classes)` within caps, `rawSecretHit == 0`,
/// `cmd` is valid UTF-8 and not blank, `LEX(cmd)` succeeds with at least one segment within
/// output caps, `classes.len() == segs.len()`, and every class is `READ`.
pub fn theorem_i3_fail_closed(frame: &[u8]) -> (out: Vec<u8>)
    requires
        1 <= frame@.len() <= MAX_FRAME_LEN,
        frame@[0] == OP_AGGREGATE_VERDICT,
    ensures
        (out@.len() >= 2 && out@[0] == STATUS_OK && out@[1] == DEC_ALLOW)
            ==> match decode_op03_spec(frame@) {
                Some((cmd, rsh, cls)) =>
                    cmd.len() <= MAX_CMD_LEN
                    && cls.len() <= MAX_CLASSES
                    && rsh == 0u8
                    && is_valid_utf8(cmd)
                    && !is_blank_spec(cmd)
                    && match lex_spec(cmd) {
                        LexResultSpec::Ok(segs) =>
                            segs.len() >= 1
                            && lex_within_limits_spec(segs)
                            && cls.len() == segs.len()
                            && (forall|k: int| 0 <= k < cls.len() ==> cls[k] == CLASS_READ),
                        LexResultSpec::Err(_, _) => false,
                    },
                None => false,
            },
{
    handle_frame(frame)
}

/// **I4 Secret dominance (unbounded, independent of L3, replaced by D4 conjunction).**
///
/// 1. Every OK aggregation (`0x03`) with `rawSecretHit == 1` returns `DENY` and `SECRET_PATH`.
/// 2. Whenever steps 1 to 4 of Section 6.4 pass and any class is `SECRET`, `handle_frame(frame)`
///    returns `OK` with `decision == DENY`, `denyKind == SECRET_PATH`, and the least zero-based
///    `SECRET` index, regardless of `rawSecretHit`.
pub fn theorem_i4_secret_dominance(frame: &[u8]) -> (out: Vec<u8>)
    requires
        1 <= frame@.len() <= MAX_FRAME_LEN,
        frame@[0] == OP_AGGREGATE_VERDICT,
    ensures
        // Part 1: every OK aggregation with rawSecretHit == 1 returns DENY and SECRET_PATH
        (out@.len() >= 1 && out@[0] == STATUS_OK
            && match decode_op03_spec(frame@) {
                Some((_cmd, rsh, _cls)) => rsh == 1u8,
                None => false,
            }) ==> (out@.len() == 8 && out@[0] == STATUS_OK && out@[1] == DEC_DENY && out@[3] == DENY_KIND_SECRET_PATH),
        // Part 2: steps 1-4 pass & any class is SECRET ==> DENY, SECRET_PATH, and least SECRET index
        match decode_op03_spec(frame@) {
            Some((cmd, _rsh, cls)) =>
                (cmd.len() <= MAX_CMD_LEN
                    && cls.len() <= MAX_CLASSES
                    && is_valid_utf8(cmd)
                    && !is_blank_spec(cmd)
                    && match lex_spec(cmd) {
                        LexResultSpec::Ok(segs) =>
                            segs.len() >= 1
                            && lex_within_limits_spec(segs)
                            && cls.len() == segs.len(),
                        LexResultSpec::Err(_, _) => false,
                    }
                    && (exists|k: int| 0 <= k < cls.len() && cls[k] == CLASS_SECRET))
                ==> (out@.len() == 8
                    && out@[0] == STATUS_OK
                    && out@[1] == DEC_DENY
                    && out@[3] == DENY_KIND_SECRET_PATH
                    && is_least_secret_index(cls, u16_be_spec(out@[6], out@[7]) as int)),
            None => true,
        },
{
    handle_frame(frame)
}

} // verus!
