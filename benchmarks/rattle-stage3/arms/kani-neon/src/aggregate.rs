use crate::lexer::{lex_command_counts, LexCountsOutcome, LEX_PATH_EXPANSION};
use crate::utf8::{is_blank_valid_utf8, is_valid_utf8};

pub const CLASS_READ: u8 = 0x00;
pub const CLASS_WRITE_REVERSIBLE: u8 = 0x01;
pub const CLASS_WRITE_IRREVERSIBLE: u8 = 0x02;
pub const CLASS_FORBIDDEN: u8 = 0x03;
pub const CLASS_UNKNOWN: u8 = 0x04;
pub const CLASS_SECRET: u8 = 0x05;

pub const DECISION_DENY: u8 = 0x00;
pub const DECISION_REQUIRES_APPROVAL: u8 = 0x01;
pub const DECISION_ALLOW: u8 = 0x02;

pub const TIER_READ: u8 = 0x00;
pub const TIER_WRITE_REVERSIBLE: u8 = 0x01;
pub const TIER_WRITE_IRREVERSIBLE: u8 = 0x02;
pub const TIER_UNKNOWN: u8 = 0x03;

pub const DENY_KIND_NONE: u8 = 0x00;
pub const DENY_KIND_SECRET_PATH: u8 = 0x01;
pub const DENY_KIND_CLASSIFICATION: u8 = 0x02;

pub const CAUSE_AGGREGATED: u8 = 0x00;
pub const CAUSE_INVALID_UTF8: u8 = 0x01;
pub const CAUSE_BLANK: u8 = 0x02;
pub const CAUSE_LEX_ERROR: u8 = 0x03;
pub const CAUSE_NO_SEGMENTS: u8 = 0x04;

pub const DECISIVE_NONE: u16 = 0xFFFF;

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub struct PipelineVerdict {
    pub decision: u8,
    pub tier: u8,
    pub deny_kind: u8,
    pub cause: u8,
    pub lex_code: u8,
    pub decisive: u16,
}

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum AggregateResult {
    Ok(PipelineVerdict),
    LimitExceeded,
    ClassCountMismatch,
}

/// Evaluate `AggregatePipelineVerdict` per Section 6.4.
/// Caller must ensure `classes` bytes are all in `0x00..=0x05` and within input caps.
pub fn aggregate_pipeline_verdict(
    cmd: &[u8],
    raw_secret_hit: bool,
    classes: &[u8],
) -> AggregateResult {
    // Step 1
    if !is_valid_utf8(cmd) {
        return AggregateResult::Ok(PipelineVerdict {
            decision: DECISION_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: DENY_KIND_CLASSIFICATION,
            cause: CAUSE_INVALID_UTF8,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        });
    }
    // Step 2
    if is_blank_valid_utf8(cmd) {
        return AggregateResult::Ok(PipelineVerdict {
            decision: DECISION_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: DENY_KIND_CLASSIFICATION,
            cause: CAUSE_BLANK,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        });
    }
    // Step 3
    let (seg_count, limit_exceeded) = match lex_command_counts(cmd) {
        LexCountsOutcome::Error { code, .. } => {
            let deny_kind = if code == LEX_PATH_EXPANSION || raw_secret_hit {
                DENY_KIND_SECRET_PATH
            } else {
                DENY_KIND_CLASSIFICATION
            };
            return AggregateResult::Ok(PipelineVerdict {
                decision: DECISION_DENY,
                tier: TIER_UNKNOWN,
                deny_kind,
                cause: CAUSE_LEX_ERROR,
                lex_code: code,
                decisive: DECISIVE_NONE,
            });
        }
        LexCountsOutcome::Lexed {
            seg_count,
            limit_exceeded,
            ..
        } => (seg_count, limit_exceeded),
    };
    // Step 4
    if seg_count == 0 {
        return AggregateResult::Ok(PipelineVerdict {
            decision: DECISION_DENY,
            tier: TIER_UNKNOWN,
            deny_kind: DENY_KIND_CLASSIFICATION,
            cause: CAUSE_NO_SEGMENTS,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        });
    }
    if limit_exceeded {
        return AggregateResult::LimitExceeded;
    }
    if classes.len() != seg_count {
        return AggregateResult::ClassCountMismatch;
    }
    // Step 5
    let mut decision = DECISION_ALLOW;
    let mut tier = TIER_READ;
    let mut deny_kind = DENY_KIND_NONE;
    let mut decisive = DECISIVE_NONE;

    let mut k = 0usize;
    while k < seg_count {
        match classes[k] {
            CLASS_SECRET => {
                return AggregateResult::Ok(PipelineVerdict {
                    decision: DECISION_DENY,
                    tier: TIER_UNKNOWN,
                    deny_kind: DENY_KIND_SECRET_PATH,
                    cause: CAUSE_AGGREGATED,
                    lex_code: 0,
                    decisive: k as u16,
                });
            }
            CLASS_FORBIDDEN | CLASS_UNKNOWN => {
                if decision != DECISION_DENY {
                    decision = DECISION_DENY;
                    tier = TIER_UNKNOWN;
                    deny_kind = DENY_KIND_CLASSIFICATION;
                    decisive = k as u16;
                }
            }
            CLASS_WRITE_REVERSIBLE | CLASS_WRITE_IRREVERSIBLE => {
                if decision != DECISION_DENY {
                    let mut t = if classes[k] == CLASS_WRITE_REVERSIBLE {
                        TIER_WRITE_REVERSIBLE
                    } else {
                        TIER_WRITE_IRREVERSIBLE
                    };
                    if tier == TIER_WRITE_IRREVERSIBLE {
                        t = TIER_WRITE_IRREVERSIBLE;
                    }
                    decision = DECISION_REQUIRES_APPROVAL;
                    tier = t;
                    deny_kind = DENY_KIND_NONE;
                    decisive = k as u16;
                }
            }
            CLASS_READ => {}
            _ => {}
        }
        k += 1;
    }
    // Step 6
    AggregateResult::Ok(PipelineVerdict {
        decision,
        tier,
        deny_kind,
        cause: CAUSE_AGGREGATED,
        lex_code: 0,
        decisive,
    })
}
