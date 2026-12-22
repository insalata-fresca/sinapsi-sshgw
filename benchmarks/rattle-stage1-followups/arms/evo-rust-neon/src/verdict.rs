use crate::lexer::{lex_command, total_tokens, LexCode};
use crate::protocol::{MAX_SEGMENTS, MAX_TOKENS};
use crate::unicode::is_blank;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum SegmentClass {
    Read = 0x00,
    WriteReversible = 0x01,
    WriteIrreversible = 0x02,
    Forbidden = 0x03,
    Unknown = 0x04,
    Secret = 0x05,
}

impl SegmentClass {
    pub fn from_u8(b: u8) -> Option<Self> {
        match b {
            0x00 => Some(Self::Read),
            0x01 => Some(Self::WriteReversible),
            0x02 => Some(Self::WriteIrreversible),
            0x03 => Some(Self::Forbidden),
            0x04 => Some(Self::Unknown),
            0x05 => Some(Self::Secret),
            _ => None,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum Decision {
    Deny = 0x00,
    RequiresApproval = 0x01,
    Allow = 0x02,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum Tier {
    Read = 0x00,
    WriteReversible = 0x01,
    WriteIrreversible = 0x02,
    Unknown = 0x03,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum DenyKind {
    None = 0x00,
    SecretPath = 0x01,
    Classification = 0x02,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum Cause {
    Aggregated = 0x00,
    InvalidUtf8 = 0x01,
    Blank = 0x02,
    LexError = 0x03,
    NoSegments = 0x04,
}

pub const DECISIVE_NONE: u16 = 0xFFFF;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct PipelineVerdict {
    pub decision: Decision,
    pub tier: Tier,
    pub deny_kind: DenyKind,
    pub cause: Cause,
    pub lex_code: u8,
    pub decisive: u16,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AggregateOutcome {
    Verdict(PipelineVerdict),
    LimitExceeded,
    ClassCountMismatch,
}

/// Section 6.4 (amended by D3 and D4): `AggregatePipelineVerdict`.
pub fn aggregate_pipeline_verdict(
    cmd: &[u8],
    raw_secret_hit: bool,
    classes: &[SegmentClass],
) -> AggregateOutcome {
    let base = aggregate_pipeline_verdict_base(cmd, raw_secret_hit, classes);
    if !raw_secret_hit {
        return base;
    }
    match base {
        AggregateOutcome::LimitExceeded => AggregateOutcome::LimitExceeded,
        AggregateOutcome::ClassCountMismatch => AggregateOutcome::ClassCountMismatch,
        AggregateOutcome::Verdict(r) => {
            let decisive = if r.cause == Cause::Aggregated {
                classes
                    .iter()
                    .position(|&c| c == SegmentClass::Secret)
                    .map(|k| k as u16)
                    .unwrap_or(DECISIVE_NONE)
            } else {
                DECISIVE_NONE
            };
            AggregateOutcome::Verdict(PipelineVerdict {
                decision: Decision::Deny,
                tier: Tier::Unknown,
                deny_kind: DenyKind::SecretPath,
                cause: r.cause,
                lex_code: r.lex_code,
                decisive,
            })
        }
    }
}

fn aggregate_pipeline_verdict_base(
    cmd: &[u8],
    raw_secret_hit: bool,
    classes: &[SegmentClass],
) -> AggregateOutcome {
    // Step 1: valid UTF-8.
    let cmd_str = match std::str::from_utf8(cmd) {
        Ok(s) => s,
        Err(_) => {
            return AggregateOutcome::Verdict(PipelineVerdict {
                decision: Decision::Deny,
                tier: Tier::Unknown,
                deny_kind: DenyKind::Classification,
                cause: Cause::InvalidUtf8,
                lex_code: 0,
                decisive: DECISIVE_NONE,
            });
        }
    };

    // Step 2: blank check.
    if is_blank(cmd_str) {
        return AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::Blank,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        });
    }

    // Step 3: lex command.
    let segs = match lex_command(cmd) {
        Ok(segs) => segs,
        Err(err) => {
            let deny_kind = if err.code == LexCode::PathExpansion || raw_secret_hit {
                DenyKind::SecretPath
            } else {
                DenyKind::Classification
            };
            return AggregateOutcome::Verdict(PipelineVerdict {
                decision: Decision::Deny,
                tier: Tier::Unknown,
                deny_kind,
                cause: Cause::LexError,
                lex_code: err.code as u8,
                decisive: DECISIVE_NONE,
            });
        }
    };

    // Step 4: non-empty segments, output limits, class count match.
    if segs.is_empty() {
        return AggregateOutcome::Verdict(PipelineVerdict {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind: DenyKind::Classification,
            cause: Cause::NoSegments,
            lex_code: 0,
            decisive: DECISIVE_NONE,
        });
    }
    if segs.len() > MAX_SEGMENTS || total_tokens(&segs) > MAX_TOKENS {
        return AggregateOutcome::LimitExceeded;
    }
    if classes.len() != segs.len() {
        return AggregateOutcome::ClassCountMismatch;
    }

    // Step 5: aggregate classes.
    let mut decision = Decision::Allow;
    let mut tier = Tier::Read;
    let mut deny_kind = DenyKind::None;
    let mut decisive = DECISIVE_NONE;

    for (k, &cls) in classes.iter().enumerate() {
        match cls {
            SegmentClass::Secret => {
                return AggregateOutcome::Verdict(PipelineVerdict {
                    decision: Decision::Deny,
                    tier: Tier::Unknown,
                    deny_kind: DenyKind::SecretPath,
                    cause: Cause::Aggregated,
                    lex_code: 0,
                    decisive: k as u16,
                });
            }
            SegmentClass::Forbidden | SegmentClass::Unknown => {
                if decision != Decision::Deny {
                    decision = Decision::Deny;
                    tier = Tier::Unknown;
                    deny_kind = DenyKind::Classification;
                    decisive = k as u16;
                }
            }
            SegmentClass::WriteReversible | SegmentClass::WriteIrreversible => {
                if decision != Decision::Deny {
                    let mut t = if cls == SegmentClass::WriteIrreversible {
                        Tier::WriteIrreversible
                    } else {
                        Tier::WriteReversible
                    };
                    if tier == Tier::WriteIrreversible {
                        t = Tier::WriteIrreversible;
                    }
                    decision = Decision::RequiresApproval;
                    tier = t;
                    deny_kind = DenyKind::None;
                    decisive = k as u16;
                }
            }
            SegmentClass::Read => {}
        }
    }

    // Step 6: return aggregated verdict.
    AggregateOutcome::Verdict(PipelineVerdict {
        decision,
        tier,
        deny_kind,
        cause: Cause::Aggregated,
        lex_code: 0,
        decisive,
    })
}
