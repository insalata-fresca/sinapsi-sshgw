//! Path policy (section 5, as amended by D2 and D5).

use crate::glob::any;
use crate::units::key;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum Verdict {
    Allow = 0x00,
    RefusedRelative = 0x01,
    RefusedInvalidUtf8 = 0x02,
    RefusedWildcard = 0x03,
    RefusedEscapesRoot = 0x04,
    DenyProtected = 0x05,
    DenyNotAllowlisted = 0x06,
    DenyRule = 0x07,
    DenyDenylist = 0x08,
}

/// The six rule lists. `safe` entries are lowercase printable ASCII.
#[derive(Clone, Debug, Default)]
pub struct Policy<'a> {
    pub protected: Vec<&'a str>,
    pub safe: Vec<&'a str>,
    pub global_deny: Vec<&'a str>,
    pub global_allow_override: Vec<&'a str>,
    pub allow: Vec<&'a str>,
    pub deny: Vec<&'a str>,
}

/// Section 5.1: only bytes `0x20..=0x7E`, without `A..Z`.
pub fn is_valid_safe_entry(entry: &[u8]) -> bool {
    entry.iter().all(|b| matches!(b, 0x20..=0x7E) && !b.is_ascii_uppercase())
}

/// `EVAL(p, policy)`: the verdict and the canonical path (empty on refusal).
pub fn evaluate(p: &[u8], policy: &Policy) -> (Verdict, String) {
    let refuse = |v| (v, String::new());
    if p.first() != Some(&b'/') {
        return refuse(Verdict::RefusedRelative);
    }
    let Ok(raw) = std::str::from_utf8(p) else {
        return refuse(Verdict::RefusedInvalidUtf8);
    };
    if raw.contains(['*', '?', '[', ']']) {
        return refuse(Verdict::RefusedWildcard);
    }
    let Some(canonical) = canonicalize(raw) else {
        return refuse(Verdict::RefusedEscapesRoot);
    };
    (decide(raw, &canonical, policy), canonical)
}

/// Steps 4 and 5. `None` when `..` climbs above the root.
fn canonicalize(raw: &str) -> Option<String> {
    let mut stack = Vec::new();
    for seg in raw.split('/') {
        match seg {
            "" | "." => {}
            ".." => {
                stack.pop()?;
            }
            _ => stack.push(seg),
        }
    }
    Some(format!("/{}", stack.join("/")))
}

/// Steps 6 to 9. A server `deny` match is final in both modes; the override
/// exempts from `global_deny` only.
fn decide(raw: &str, canonical: &str, policy: &Policy) -> Verdict {
    let k = key(canonical);
    if is_protected(&k, policy) || (raw != canonical && is_protected(&key(raw), policy)) {
        return Verdict::DenyProtected;
    }
    let allowlist_mode = !policy.allow.is_empty();
    if any(&policy.deny, &k) {
        return if allowlist_mode { Verdict::DenyRule } else { Verdict::DenyDenylist };
    }
    if any(&policy.global_deny, &k) && !any(&policy.global_allow_override, &k) {
        return Verdict::DenyDenylist;
    }
    if allowlist_mode && !any(&policy.allow, &k) {
        return Verdict::DenyNotAllowlisted;
    }
    Verdict::Allow
}

/// `PROT(s)` where `k = KEY(s)`.
fn is_protected(k: &[u16], policy: &Policy) -> bool {
    let is_safe = policy.safe.iter().any(|entry| entry.encode_utf16().eq(k.iter().copied()));
    !is_safe && any(&policy.protected, k)
}
