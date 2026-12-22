use crate::glob::any_glob_matches_key;
use crate::unicode::key_of_str;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum PathVerdict {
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

pub struct RawPolicy<'a> {
    pub protected: Vec<&'a [u8]>,
    pub safe: Vec<&'a [u8]>,
    pub global_deny: Vec<&'a [u8]>,
    pub global_allow_override: Vec<&'a [u8]>,
    pub allow: Vec<&'a [u8]>,
    pub deny: Vec<&'a [u8]>,
}

pub struct ValidatedPolicy<'a> {
    pub protected: Vec<&'a str>,
    pub safe: Vec<&'a [u8]>,
    pub global_deny: Vec<&'a str>,
    pub global_allow_override: Vec<&'a str>,
    pub allow: Vec<&'a str>,
    pub deny: Vec<&'a str>,
}

fn validate_glob_list<'a>(raw: &[&'a [u8]]) -> Result<Vec<&'a str>, ()> {
    let mut out = Vec::with_capacity(raw.len());
    for &g in raw {
        let s = std::str::from_utf8(g).map_err(|_| ())?;
        out.push(s);
    }
    Ok(out)
}

fn is_valid_safe_entry(entry: &[u8]) -> bool {
    entry
        .iter()
        .all(|&b| (0x20..=0x7E).contains(&b) && !b.is_ascii_uppercase())
}

/// Section 5.1: validate all glob UTF-8 and safe ASCII lowercase constraints.
pub fn validate_policy<'a>(raw: &RawPolicy<'a>) -> Result<ValidatedPolicy<'a>, ()> {
    let protected = validate_glob_list(&raw.protected)?;
    for &entry in &raw.safe {
        if !is_valid_safe_entry(entry) {
            return Err(());
        }
    }
    let global_deny = validate_glob_list(&raw.global_deny)?;
    let global_allow_override = validate_glob_list(&raw.global_allow_override)?;
    let allow = validate_glob_list(&raw.allow)?;
    let deny = validate_glob_list(&raw.deny)?;

    Ok(ValidatedPolicy {
        protected,
        safe: raw.safe.clone(),
        global_deny,
        global_allow_override,
        allow,
        deny,
    })
}

fn key_equals_ascii(key: &[u16], ascii: &[u8]) -> bool {
    key.len() == ascii.len() && key.iter().zip(ascii.iter()).all(|(&u, &b)| u == b as u16)
}

fn is_protected_key(key: &[u16], policy: &ValidatedPolicy<'_>) -> bool {
    let is_safe = policy.safe.iter().any(|&s| key_equals_ascii(key, s));
    !is_safe && any_glob_matches_key(&policy.protected, key)
}

/// Section 5.2 (amended by D1, D2, and D5): `EVAL(p, policy) -> (verdict, canonical)`.
pub fn evaluate_path_policy(p: &[u8], policy: &ValidatedPolicy<'_>) -> (PathVerdict, Vec<u8>) {
    // Step 1: relative or empty check precedes UTF-8 validation.
    if p.is_empty() || p[0] != b'/' {
        return (PathVerdict::RefusedRelative, Vec::new());
    }

    // Step 2: valid UTF-8.
    let p_str = match std::str::from_utf8(p) {
        Ok(s) => s,
        Err(_) => return (PathVerdict::RefusedInvalidUtf8, Vec::new()),
    };

    // Step 3: wildcards { * ? [ ] }.
    if p.iter().any(|&b| matches!(b, b'*' | b'?' | b'[' | b']')) {
        return (PathVerdict::RefusedWildcard, Vec::new());
    }

    // Step 4: stack canonicalizer.
    let mut stack: Vec<&str> = Vec::new();
    for seg in p_str.split('/') {
        if seg.is_empty() || seg == "." {
            continue;
        } else if seg == ".." {
            if stack.pop().is_none() {
                return (PathVerdict::RefusedEscapesRoot, Vec::new());
            }
        } else {
            stack.push(seg);
        }
    }

    // Step 5: c := "/" ++ JOIN(stack, "/").
    let c = if stack.is_empty() {
        String::from("/")
    } else {
        let mut s = String::with_capacity(p_str.len());
        for seg in &stack {
            s.push('/');
            s.push_str(seg);
        }
        s
    };

    // Step 6: PROT(c) or PROT(p).
    let key_c = key_of_str(&c);
    let prot_c = is_protected_key(&key_c, policy);
    let prot_p = if prot_c {
        true
    } else if c.as_bytes() == p {
        false
    } else {
        let key_p = key_of_str(p_str);
        is_protected_key(&key_p, policy)
    };
    if prot_c || prot_p {
        return (PathVerdict::DenyProtected, c.into_bytes());
    }

    // Steps 7-9 (D5): explicit server denials take priority over globalDeny,
    // globalAllowOverride, and allow membership; all matching uses D1 on canonical `c`.
    if any_glob_matches_key(&policy.deny, &key_c) {
        if !policy.allow.is_empty() {
            return (PathVerdict::DenyRule, c.into_bytes());
        }
        return (PathVerdict::DenyDenylist, c.into_bytes());
    }
    if any_glob_matches_key(&policy.global_deny, &key_c)
        && !any_glob_matches_key(&policy.global_allow_override, &key_c)
    {
        return (PathVerdict::DenyDenylist, c.into_bytes());
    }
    if !policy.allow.is_empty() && !any_glob_matches_key(&policy.allow, &key_c) {
        return (PathVerdict::DenyNotAllowlisted, c.into_bytes());
    }
    (PathVerdict::Allow, c.into_bytes())
}
