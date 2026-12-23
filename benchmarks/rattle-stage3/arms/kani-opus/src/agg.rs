//! Pipeline verdict aggregation (section 6.4, steps 5 and 6).

pub const NONE: u16 = 0xFFFF;

pub const DENY: u8 = 0x00;
pub const REQUIRES_APPROVAL: u8 = 0x01;
pub const ALLOW: u8 = 0x02;

pub const TIER_READ: u8 = 0x00;
pub const TIER_UNKNOWN: u8 = 0x03;

pub const KIND_NONE: u8 = 0x00;
pub const KIND_SECRET_PATH: u8 = 0x01;
pub const KIND_CLASSIFICATION: u8 = 0x02;

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub struct Verdict {
    pub decision: u8,
    pub tier: u8,
    pub kind: u8,
    pub decisive: u16,
}

/// Combines the class bytes, one for each segment.
pub fn aggregate(classes: &[u8]) -> Verdict {
    let mut v = Verdict { decision: ALLOW, tier: TIER_READ, kind: KIND_NONE, decisive: NONE };
    let mut k = 0;
    while k < classes.len() {
        let decisive = k as u16;
        match classes[k] {
            0x00 => {}
            t @ (0x01 | 0x02) if v.decision != DENY => {
                let tier = if v.tier > t { v.tier } else { t };
                v = Verdict { decision: REQUIRES_APPROVAL, tier, kind: KIND_NONE, decisive };
            }
            0x01 | 0x02 => {}
            0x05 => {
                return Verdict { decision: DENY, tier: TIER_UNKNOWN, kind: KIND_SECRET_PATH, decisive }
            }
            _ if v.decision != DENY => {
                v = Verdict { decision: DENY, tier: TIER_UNKNOWN, kind: KIND_CLASSIFICATION, decisive };
            }
            _ => {}
        }
        k += 1;
    }
    v
}
