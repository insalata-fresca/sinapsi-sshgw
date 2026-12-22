//! Pipeline verdict aggregation (sections 6.3 and 6.4).

use crate::lex::{lex, LexError, Segment};
use crate::units::is_blank;

pub const MAX_SEGMENTS: usize = 64;
pub const MAX_TOKENS: usize = 512;

/// Caller-supplied class of one segment.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Class {
    Read,
    WriteReversible,
    WriteIrreversible,
    Forbidden,
    Unknown,
    Secret,
}

impl Class {
    pub fn from_byte(b: u8) -> Option<Class> {
        Some(match b {
            0x00 => Class::Read,
            0x01 => Class::WriteReversible,
            0x02 => Class::WriteIrreversible,
            0x03 => Class::Forbidden,
            0x04 => Class::Unknown,
            0x05 => Class::Secret,
            _ => return None,
        })
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum Decision {
    Deny = 0x00,
    RequiresApproval = 0x01,
    Allow = 0x02,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum Tier {
    Read = 0x00,
    WriteReversible = 0x01,
    WriteIrreversible = 0x02,
    Unknown = 0x03,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum DenyKind {
    None = 0x00,
    SecretPath = 0x01,
    Classification = 0x02,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum Cause {
    Aggregated = 0x00,
    InvalidUtf8 = 0x01,
    Blank = 0x02,
    LexError = 0x03,
    NoSegments = 0x04,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Outcome {
    pub decision: Decision,
    pub tier: Tier,
    pub deny_kind: DenyKind,
    pub cause: Cause,
    pub lex_code: u8,
    /// Index of the segment that determined the verdict; none if a raw secret
    /// hit alone did.
    pub decisive: Option<u16>,
}

impl Outcome {
    fn deny(deny_kind: DenyKind, cause: Cause) -> Outcome {
        Outcome {
            decision: Decision::Deny,
            tier: Tier::Unknown,
            deny_kind,
            cause,
            lex_code: 0,
            decisive: None,
        }
    }
}

/// Inputs for which section 6.4 defines a status instead of a verdict.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Rejection {
    LimitExceeded,
    ClassCountMismatch,
}

/// `LIMITS(segs)`: the output caps of section 7.3.
pub fn within_limits(segs: &[Segment]) -> bool {
    segs.len() <= MAX_SEGMENTS && segs.iter().map(Vec::len).sum::<usize>() <= MAX_TOKENS
}

/// A raw secret hit turns every verdict, early ones included, into a secret
/// deny. Statuses, the cause and the lexer code are those of the command itself.
pub fn aggregate(
    cmd: &[u8],
    raw_secret_hit: bool,
    classes: &[Class],
) -> Result<Outcome, Rejection> {
    let r = aggregate_classes(cmd, classes)?;
    if !raw_secret_hit {
        return Ok(r);
    }
    // Only a `SECRET` segment is decisive here, and only if classes were read.
    let decisive = match r.cause {
        Cause::Aggregated => (0u16..).zip(classes).find(|(_, c)| **c == Class::Secret),
        _ => None,
    };
    Ok(Outcome {
        lex_code: r.lex_code,
        decisive: decisive.map(|(k, _)| k),
        ..Outcome::deny(DenyKind::SecretPath, r.cause)
    })
}

/// Steps 1 to 6, without the raw flag.
fn aggregate_classes(cmd: &[u8], classes: &[Class]) -> Result<Outcome, Rejection> {
    let Ok(text) = std::str::from_utf8(cmd) else {
        return Ok(Outcome::deny(DenyKind::Classification, Cause::InvalidUtf8));
    };
    if is_blank(text) {
        return Ok(Outcome::deny(DenyKind::Classification, Cause::Blank));
    }
    let segs = match lex(cmd) {
        Ok(segs) => segs,
        Err(e) => {
            let kind = match e {
                LexError::PathExpansion => DenyKind::SecretPath,
                _ => DenyKind::Classification,
            };
            return Ok(Outcome { lex_code: e.code(), ..Outcome::deny(kind, Cause::LexError) });
        }
    };
    if segs.is_empty() {
        return Ok(Outcome::deny(DenyKind::Classification, Cause::NoSegments));
    }
    if !within_limits(&segs) {
        return Err(Rejection::LimitExceeded);
    }
    if classes.len() != segs.len() {
        return Err(Rejection::ClassCountMismatch);
    }
    Ok(fold(classes))
}

/// Step 5: folds the per-segment classes, left to right.
fn fold(classes: &[Class]) -> Outcome {
    let mut v = Outcome {
        decision: Decision::Allow,
        tier: Tier::Read,
        deny_kind: DenyKind::None,
        cause: Cause::Aggregated,
        lex_code: 0,
        decisive: None,
    };
    for (k, class) in (0u16..).zip(classes) {
        let denied = v.decision == Decision::Deny;
        match class {
            Class::Secret => {
                let deny = Outcome::deny(DenyKind::SecretPath, Cause::Aggregated);
                return Outcome { decisive: Some(k), ..deny };
            }
            Class::Forbidden | Class::Unknown if !denied => {
                v = Outcome::deny(DenyKind::Classification, Cause::Aggregated);
                v.decisive = Some(k);
            }
            Class::WriteReversible | Class::WriteIrreversible if !denied => {
                let irreversible =
                    *class == Class::WriteIrreversible || v.tier == Tier::WriteIrreversible;
                v.decision = Decision::RequiresApproval;
                v.tier = if irreversible { Tier::WriteIrreversible } else { Tier::WriteReversible };
                v.decisive = Some(k);
            }
            _ => {}
        }
    }
    v
}
