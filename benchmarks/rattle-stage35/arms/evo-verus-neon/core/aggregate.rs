use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::utf8::*;
use crate::lexer::*;

verus! {

#[derive(Copy, Clone, PartialEq, Eq)]
pub struct AggVerdict {
    pub decision: u8,
    pub tier: u8,
    pub deny_kind: u8,
    pub cause: u8,
    pub lex_code: u8,
    pub decisive: u16,
}

#[derive(Copy, Clone, PartialEq, Eq)]
pub enum AggExecResult {
    Ok(AggVerdict),
    LimitExceeded,
    ClassCountMismatch,
}

pub open spec fn agg_verdict_from_state(decision: u8, tier: u8, deny_kind: u8, decisive: u16) -> AggVerdict {
    AggVerdict {
        decision,
        tier,
        deny_kind,
        cause: CAUSE_AGGREGATED,
        lex_code: 0u8,
        decisive,
    }
}

pub fn aggregate_pipeline_verdict_exec(
    cmd: &[u8],
    raw_secret_hit: u8,
    classes: &[u8],
) -> (res: AggExecResult)
    requires
        cmd@.len() <= MAX_CMD_LEN,
        raw_secret_hit <= 1u8,
        classes@.len() <= MAX_CLASSES,
        all_valid_classes(classes@),
    ensures
        // L4-independent I3 (fail closed, D4): ALLOW implies rawSecretHit == 0, valid UTF-8, not blank, LEXED with >= 1 seg, all READ
        match res {
            AggExecResult::Ok(v) => v.decision == DEC_ALLOW ==> (
                raw_secret_hit == 0u8
                && is_valid_utf8(cmd@)
                && !is_blank_spec(cmd@)
                && match lex_spec(cmd@) {
                    LexResultSpec::Ok(segs) =>
                        segs.len() >= 1
                        && lex_within_limits_spec(segs)
                        && classes@.len() == segs.len()
                        && (forall|k: int| 0 <= k < classes@.len() ==> classes@[k] == CLASS_READ),
                    LexResultSpec::Err(_, _) => false,
                }
            ),
            _ => true,
        },
        // L4-independent I4 part 1 (D4): every OK aggregation with rawSecretHit == 1 returns (DENY, SECRET_PATH)
        match res {
            AggExecResult::Ok(v) => raw_secret_hit == 1u8 ==> (
                v.decision == DEC_DENY && v.deny_kind == DENY_KIND_SECRET_PATH
            ),
            _ => true,
        },
        // L4-independent I4 part 2 (D4): steps 1-4 pass & any class == SECRET ==> (DENY, SECRET_PATH) with least SECRET index
        (is_valid_utf8(cmd@)
            && !is_blank_spec(cmd@)
            && match lex_spec(cmd@) {
                LexResultSpec::Ok(segs) =>
                    segs.len() >= 1
                    && lex_within_limits_spec(segs)
                    && classes@.len() == segs.len(),
                LexResultSpec::Err(_, _) => false,
            }
            && (exists|k: int| 0 <= k < classes@.len() && classes@[k] == CLASS_SECRET))
            ==> match res {
                AggExecResult::Ok(v) =>
                    v.decision == DEC_DENY
                    && v.deny_kind == DENY_KIND_SECRET_PATH
                    && is_least_secret_index(classes@, v.decisive as int),
                _ => false,
            },
        // L3 exact equivalence (separable — removed in L4 independence check)
        res == crate::spec_l3::spec_aggregate(cmd@, raw_secret_hit, classes@),
{
    let early_dk = if raw_secret_hit == 1u8 {
        DENY_KIND_SECRET_PATH
    } else {
        DENY_KIND_CLASSIFICATION
    };

    // Step 1: valid UTF-8
    if !is_valid_utf8_exec(cmd) {
        return AggExecResult::Ok(AggVerdict {
            decision: DEC_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: early_dk,
            cause: CAUSE_INVALID_UTF8,
            lex_code: 0u8,
            decisive: DECISIVE_NONE,
        });
    }

    // Step 2: blank
    if is_blank_exec(cmd) {
        return AggExecResult::Ok(AggVerdict {
            decision: DEC_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: early_dk,
            cause: CAUSE_BLANK,
            lex_code: 0u8,
            decisive: DECISIVE_NONE,
        });
    }

    // Step 3: lex
    let segs = match lex_command_exec(cmd) {
        LexExecResult::Err(code, _detail) => {
            let dk = if code == LEX_PATH_EXPANSION || raw_secret_hit == 1u8 {
                DENY_KIND_SECRET_PATH
            } else {
                DENY_KIND_CLASSIFICATION
            };
            return AggExecResult::Ok(AggVerdict {
                decision: DEC_DENY,
                tier: TIER_UNKNOWN,
                deny_kind: dk,
                cause: CAUSE_LEX_ERROR,
                lex_code: code,
                decisive: DECISIVE_NONE,
            });
        }
        LexExecResult::Ok(s) => s,
    };

    // Step 4: empty / limits / class count
    if segs.len() == 0 {
        return AggExecResult::Ok(AggVerdict {
            decision: DEC_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: early_dk,
            cause: CAUSE_NO_SEGMENTS,
            lex_code: 0u8,
            decisive: DECISIVE_NONE,
        });
    }
    if !check_lex_limits_exec(&segs) {
        return AggExecResult::LimitExceeded;
    }
    if classes.len() != segs.len() {
        return AggExecResult::ClassCountMismatch;
    }

    // Step 5: aggregate loop
    let n = classes.len();
    let mut decision: u8 = DEC_ALLOW;
    let mut tier: u8 = TIER_READ;
    let mut deny_kind: u8 = DENY_KIND_NONE;
    let mut decisive: u16 = DECISIVE_NONE;
    let mut k: usize = 0;

    while k < n
        invariant
            k <= n,
            n == classes@.len(),
            n <= MAX_CLASSES,
            all_valid_classes(classes@),
            // I3 loop invariant (independent of spec_l3)
            decision == DEC_ALLOW ==> (forall|j: int| 0 <= j < k as int ==> classes@[j] == CLASS_READ),
            // I4 loop invariant (independent of spec_l3)
            forall|j: int| 0 <= j < k as int ==> classes@[j] != CLASS_SECRET,
            // L3 loop invariant (separable — removed in L4 independence check)
            crate::spec_l3::spec_aggregate_base(cmd@, raw_secret_hit, classes@)
                == crate::spec_l3::spec_agg_loop(classes@, k as int, decision, tier, deny_kind, decisive),
        decreases n - k,
    {
        let c = classes[k];
        if c == CLASS_SECRET {
            proof { crate::spec_l3::lemma_first_secret_index_at(classes@, k as int); }
            return AggExecResult::Ok(AggVerdict {
                decision: DEC_DENY,
                tier: TIER_UNKNOWN,
                deny_kind: DENY_KIND_SECRET_PATH,
                cause: CAUSE_AGGREGATED,
                lex_code: 0u8,
                decisive: k as u16,
            });
        } else if c == CLASS_FORBIDDEN || c == CLASS_UNKNOWN {
            if decision != DEC_DENY {
                decision = DEC_DENY;
                tier = TIER_UNKNOWN;
                deny_kind = DENY_KIND_CLASSIFICATION;
                decisive = k as u16;
            }
        } else if c == CLASS_WRITE_REVERSIBLE || c == CLASS_WRITE_IRREVERSIBLE {
            if decision != DEC_DENY {
                let mut t = if c == CLASS_WRITE_REVERSIBLE {
                    TIER_WRITE_REVERSIBLE
                } else {
                    TIER_WRITE_IRREVERSIBLE
                };
                if tier == TIER_WRITE_IRREVERSIBLE {
                    t = TIER_WRITE_IRREVERSIBLE;
                }
                decision = DEC_REQUIRES_APPROVAL;
                tier = t;
                deny_kind = DENY_KIND_NONE;
                decisive = k as u16;
            }
        } else {
            // CLASS_READ: no change
        }
        k = k + 1;
    }

    // Step 6: return aggregated verdict (D4 final rawSecretHit rule)
    proof { crate::spec_l3::lemma_first_secret_index_none(classes@); }
    if raw_secret_hit == 1u8 {
        AggExecResult::Ok(AggVerdict {
            decision: DEC_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: DENY_KIND_SECRET_PATH,
            cause: CAUSE_AGGREGATED,
            lex_code: 0u8,
            decisive: DECISIVE_NONE,
        })
    } else {
        AggExecResult::Ok(AggVerdict {
            decision,
            tier,
            deny_kind,
            cause: CAUSE_AGGREGATED,
            lex_code: 0u8,
            decisive,
        })
    }
}

} // verus!
