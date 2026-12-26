use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::aggregate::{AggExecResult, AggVerdict};
use crate::wire::{encode_u16_be_prim, encode_segs_prim};

verus! {

/// Formal specification of Section 5.2 (`EVAL(p, policy)`).
pub open spec fn spec_eval(p: Seq<u8>, pol: PolicySpec) -> (u8, Seq<u8>) {
    if p.len() == 0 || p[0] != b'/' {
        (VERDICT_REFUSED_RELATIVE, Seq::empty())
    } else if !is_valid_utf8(p) {
        (VERDICT_REFUSED_INVALID_UTF8, Seq::empty())
    } else if has_wildcard_byte(p) {
        (VERDICT_REFUSED_WILDCARD, Seq::empty())
    } else {
        match canonicalize_spec(p) {
            None => (VERDICT_REFUSED_ESCAPES_ROOT, Seq::empty()),
            Some(c) => {
                if prot_spec(pol.protected, pol.safe, c) || prot_spec(pol.protected, pol.safe, p) {
                    (VERDICT_DENY_PROTECTED, c)
                } else if any_glob_spec(pol.deny, c) {
                    if pol.allow.len() > 0 {
                        (VERDICT_DENY_RULE, c)
                    } else {
                        (VERDICT_DENY_DENYLIST, c)
                    }
                } else if any_glob_spec(pol.global_deny, c) && !any_glob_spec(pol.global_allow_override, c) {
                    (VERDICT_DENY_DENYLIST, c)
                } else if pol.allow.len() > 0 && !any_glob_spec(pol.allow, c) {
                    (VERDICT_DENY_NOT_ALLOWLISTED, c)
                } else {
                    (VERDICT_ALLOW, c)
                }
            }
        }
    }
}

/// Formal specification of Section 6.4 step 5 loop (`AggregatePipelineVerdict`).
pub open spec fn spec_agg_loop(
    classes: Seq<u8>,
    k: int,
    decision: u8,
    tier: u8,
    deny_kind: u8,
    decisive: u16,
) -> AggExecResult
    decreases classes.len() - k,
{
    if k < 0 || k >= classes.len() {
        AggExecResult::Ok(AggVerdict {
            decision,
            tier,
            deny_kind,
            cause: CAUSE_AGGREGATED,
            lex_code: 0u8,
            decisive,
        })
    } else {
        let c = classes[k];
        if c == CLASS_SECRET {
            AggExecResult::Ok(AggVerdict {
                decision: DEC_DENY,
                tier: TIER_UNKNOWN,
                deny_kind: DENY_KIND_SECRET_PATH,
                cause: CAUSE_AGGREGATED,
                lex_code: 0u8,
                decisive: k as u16,
            })
        } else if c == CLASS_FORBIDDEN || c == CLASS_UNKNOWN {
            if decision != DEC_DENY {
                spec_agg_loop(classes, k + 1, DEC_DENY, TIER_UNKNOWN, DENY_KIND_CLASSIFICATION, k as u16)
            } else {
                spec_agg_loop(classes, k + 1, decision, tier, deny_kind, decisive)
            }
        } else if c == CLASS_WRITE_REVERSIBLE || c == CLASS_WRITE_IRREVERSIBLE {
            if decision != DEC_DENY {
                let t0 = if c == CLASS_WRITE_REVERSIBLE { TIER_WRITE_REVERSIBLE } else { TIER_WRITE_IRREVERSIBLE };
                let t = if tier == TIER_WRITE_IRREVERSIBLE { TIER_WRITE_IRREVERSIBLE } else { t0 };
                spec_agg_loop(classes, k + 1, DEC_REQUIRES_APPROVAL, t, DENY_KIND_NONE, k as u16)
            } else {
                spec_agg_loop(classes, k + 1, decision, tier, deny_kind, decisive)
            }
        } else {
            spec_agg_loop(classes, k + 1, decision, tier, deny_kind, decisive)
        }
    }
}

/// Formal specification of Section 6.4 steps 1-6 before the D4 rawSecretHit final rule.
pub open spec fn spec_aggregate_base(cmd: Seq<u8>, raw_secret_hit: u8, classes: Seq<u8>) -> AggExecResult {
    if !is_valid_utf8(cmd) {
        AggExecResult::Ok(AggVerdict {
            decision: DEC_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: DENY_KIND_CLASSIFICATION,
            cause: CAUSE_INVALID_UTF8,
            lex_code: 0u8,
            decisive: DECISIVE_NONE,
        })
    } else if is_blank_spec(cmd) {
        AggExecResult::Ok(AggVerdict {
            decision: DEC_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: DENY_KIND_CLASSIFICATION,
            cause: CAUSE_BLANK,
            lex_code: 0u8,
            decisive: DECISIVE_NONE,
        })
    } else {
        match lex_spec(cmd) {
            LexResultSpec::Err(code, _detail) => {
                let dk = if code == LEX_PATH_EXPANSION || raw_secret_hit == 1u8 {
                    DENY_KIND_SECRET_PATH
                } else {
                    DENY_KIND_CLASSIFICATION
                };
                AggExecResult::Ok(AggVerdict {
                    decision: DEC_DENY,
                    tier: TIER_UNKNOWN,
                    deny_kind: dk,
                    cause: CAUSE_LEX_ERROR,
                    lex_code: code,
                    decisive: DECISIVE_NONE,
                })
            }
            LexResultSpec::Ok(segs) => {
                if segs.len() == 0 {
                    AggExecResult::Ok(AggVerdict {
                        decision: DEC_DENY,
                        tier: TIER_UNKNOWN,
                        deny_kind: DENY_KIND_CLASSIFICATION,
                        cause: CAUSE_NO_SEGMENTS,
                        lex_code: 0u8,
                        decisive: DECISIVE_NONE,
                    })
                } else if !lex_within_limits_spec(segs) {
                    AggExecResult::LimitExceeded
                } else if classes.len() != segs.len() {
                    AggExecResult::ClassCountMismatch
                } else {
                    spec_agg_loop(classes, 0, DEC_ALLOW, TIER_READ, DENY_KIND_NONE, DECISIVE_NONE)
                }
            }
        }
    }
}

/// Formal specification of Section 6.4 (`AggregatePipelineVerdict`) amended by D4.
pub open spec fn spec_aggregate(cmd: Seq<u8>, raw_secret_hit: u8, classes: Seq<u8>) -> AggExecResult {
    let r = spec_aggregate_base(cmd, raw_secret_hit, classes);
    match r {
        AggExecResult::Ok(v) => {
            if raw_secret_hit == 0u8 {
                r
            } else {
                let d = if v.cause == CAUSE_AGGREGATED {
                    match first_secret_index(classes) {
                        Some(k) => k as u16,
                        None => DECISIVE_NONE,
                    }
                } else {
                    DECISIVE_NONE
                };
                AggExecResult::Ok(AggVerdict {
                    decision: DEC_DENY,
                    tier: TIER_UNKNOWN,
                    deny_kind: DENY_KIND_SECRET_PATH,
                    cause: v.cause,
                    lex_code: v.lex_code,
                    decisive: d,
                })
            }
        }
        _ => r,
    }
}

proof fn lemma_first_secret_index_from_at(classes: Seq<u8>, i: int, k: int)
    requires
        0 <= i <= k < classes.len(),
        classes[k] == CLASS_SECRET,
        forall|j: int| i <= j < k ==> classes[j] != CLASS_SECRET,
    ensures
        first_secret_index_from(classes, i) == Some(k),
    decreases k - i,
{
    if i < k {
        lemma_first_secret_index_from_at(classes, i + 1, k);
    }
}

pub proof fn lemma_first_secret_index_at(classes: Seq<u8>, k: int)
    requires
        0 <= k < classes.len(),
        classes[k] == CLASS_SECRET,
        forall|j: int| 0 <= j < k ==> classes[j] != CLASS_SECRET,
    ensures
        first_secret_index(classes) == Some(k),
{
    lemma_first_secret_index_from_at(classes, 0, k);
}

proof fn lemma_first_secret_index_from_none(classes: Seq<u8>, i: int)
    requires
        0 <= i <= classes.len(),
        forall|j: int| i <= j < classes.len() ==> classes[j] != CLASS_SECRET,
    ensures
        first_secret_index_from(classes, i) == None::<int>,
    decreases classes.len() - i,
{
    if i < classes.len() {
        lemma_first_secret_index_from_none(classes, i + 1);
    }
}

pub proof fn lemma_first_secret_index_none(classes: Seq<u8>)
    requires
        forall|j: int| 0 <= j < classes.len() ==> classes[j] != CLASS_SECRET,
    ensures
        first_secret_index(classes) == None::<int>,
{
    lemma_first_secret_index_from_none(classes, 0);
}

/// Complete formal specification of Section 7 (`handle_frame`) over all frames in `1..=65536`.
pub open spec fn spec_handle_frame(frame: Seq<u8>) -> Seq<u8> {
    if frame.len() == 0 || frame.len() > MAX_FRAME_LEN as int {
        seq![STATUS_MALFORMED]
    } else {
        let op = frame[0];
        if op == OP_EVAL_PATH {
            match decode_op01_spec(frame) {
                None => seq![STATUS_MALFORMED],
                Some((path, pol)) => {
                    if !op01_within_caps_spec(path, pol) {
                        seq![STATUS_LIMIT_EXCEEDED]
                    } else if !is_valid_policy_spec(pol) {
                        seq![STATUS_BAD_POLICY]
                    } else {
                        let (verdict, c) = spec_eval(path, pol);
                        seq![STATUS_OK, verdict] + encode_u16_be_prim(c.len()) + c
                    }
                }
            }
        } else if op == OP_LEX_COMMAND {
            match decode_op02_spec(frame) {
                None => seq![STATUS_MALFORMED],
                Some(cmd) => {
                    if cmd.len() > MAX_CMD_LEN as int {
                        seq![STATUS_LIMIT_EXCEEDED]
                    } else {
                        match lex_spec(cmd) {
                            LexResultSpec::Err(code, detail) =>
                                seq![STATUS_OK, code, detail],
                            LexResultSpec::Ok(segs) => {
                                if !lex_within_limits_spec(segs) {
                                    seq![STATUS_LIMIT_EXCEEDED]
                                } else {
                                    seq![STATUS_OK, LEX_LEXED, 0u8]
                                        + encode_u16_be_prim(segs.len())
                                        + encode_segs_prim(segs)
                                }
                            }
                        }
                    }
                }
            }
        } else if op == OP_AGGREGATE_VERDICT {
            match decode_op03_spec(frame) {
                None => seq![STATUS_MALFORMED],
                Some((cmd, rsh, cls)) => {
                    if cmd.len() > MAX_CMD_LEN as int || cls.len() > MAX_CLASSES as int {
                        seq![STATUS_LIMIT_EXCEEDED]
                    } else {
                        match spec_aggregate(cmd, rsh, cls) {
                            AggExecResult::LimitExceeded => seq![STATUS_LIMIT_EXCEEDED],
                            AggExecResult::ClassCountMismatch => seq![STATUS_CLASS_COUNT_MISMATCH],
                            AggExecResult::Ok(v) =>
                                seq![STATUS_OK, v.decision, v.tier, v.deny_kind, v.cause, v.lex_code]
                                    + encode_u16_be_prim(v.decisive as nat),
                        }
                    }
                }
            }
        } else {
            seq![STATUS_UNKNOWN_OPCODE]
        }
    }
}

} // verus!
