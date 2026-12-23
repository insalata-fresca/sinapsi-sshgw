use crate::glob::any_glob_matches_key;
use crate::utf8::{is_valid_utf8, key_of_valid_utf8};

pub const VERDICT_ALLOW: u8 = 0x00;
pub const VERDICT_REFUSED_RELATIVE: u8 = 0x01;
pub const VERDICT_REFUSED_INVALID_UTF8: u8 = 0x02;
pub const VERDICT_REFUSED_WILDCARD: u8 = 0x03;
pub const VERDICT_REFUSED_ESCAPES_ROOT: u8 = 0x04;
pub const VERDICT_DENY_PROTECTED: u8 = 0x05;
pub const VERDICT_DENY_NOT_ALLOWLISTED: u8 = 0x06;
pub const VERDICT_DENY_RULE: u8 = 0x07;
pub const VERDICT_DENY_DENYLIST: u8 = 0x08;

pub struct Policy<'a> {
    pub protected: &'a [&'a [u8]],
    pub safe: &'a [&'a [u8]],
    pub global_deny: &'a [&'a [u8]],
    pub global_allow_override: &'a [&'a [u8]],
    pub allow: &'a [&'a [u8]],
    pub deny: &'a [&'a [u8]],
}

/// Validate a `safe` entry per Section 5.1: bytes in `0x20..=0x7E`, no `A..=Z`.
pub fn is_valid_safe_entry(s: &[u8]) -> bool {
    let mut i = 0usize;
    while i < s.len() {
        let b = s[i];
        if !(0x20..=0x7E).contains(&b) || (b'A'..=b'Z').contains(&b) {
            return false;
        }
        i += 1;
    }
    true
}

fn key_equals_ascii(key: &[u16], ascii: &[u8]) -> bool {
    if key.len() != ascii.len() {
        return false;
    }
    let mut i = 0usize;
    while i < key.len() {
        if key[i] != ascii[i] as u16 {
            return false;
        }
        i += 1;
    }
    true
}

fn is_safe_key(key: &[u16], safe: &[&[u8]]) -> bool {
    let mut i = 0usize;
    while i < safe.len() {
        if key_equals_ascii(key, safe[i]) {
            return true;
        }
        i += 1;
    }
    false
}

fn is_protected_key(key: &[u16], policy: &Policy<'_>) -> bool {
    if is_safe_key(key, policy.safe) {
        return false;
    }
    any_glob_matches_key(policy.protected, key)
}

/// Evaluate path `p` against `policy` per Section 5.2.
/// Caller must ensure `policy` satisfies Section 5.1 (valid UTF-8 globs, valid safe entries).
pub fn eval_path_policy(p: &[u8], policy: &Policy<'_>) -> (u8, Vec<u8>) {
    let n = p.len();
    // Step 1
    if n == 0 || p[0] != b'/' {
        return (VERDICT_REFUSED_RELATIVE, Vec::new());
    }
    // Step 2
    if !is_valid_utf8(p) {
        return (VERDICT_REFUSED_INVALID_UTF8, Vec::new());
    }
    // Step 3
    let mut wi = 0usize;
    while wi < n {
        let b = p[wi];
        if b == b'*' || b == b'?' || b == b'[' || b == b']' {
            return (VERDICT_REFUSED_WILDCARD, Vec::new());
        }
        wi += 1;
    }
    // Step 4: single-pass stack canonicalizer (zero nested loops)
    let mut stack = vec![(0usize, 0usize); n / 2 + 1];
    let mut top = 0usize;
    let mut seg_start = 0usize;
    let mut pos = 0usize;
    while pos <= n {
        if pos == n || p[pos] == b'/' {
            let seg_len = pos - seg_start;
            if seg_len == 0 || (seg_len == 1 && p[seg_start] == b'.') {
                // skip
            } else if seg_len == 2 && p[seg_start] == b'.' && p[seg_start + 1] == b'.' {
                if top == 0 {
                    return (VERDICT_REFUSED_ESCAPES_ROOT, Vec::new());
                }
                top -= 1;
            } else {
                stack[top] = (seg_start, pos);
                top += 1;
            }
            seg_start = pos + 1;
        }
        pos += 1;
    }
    // Step 5: c := "/" ++ JOIN(stack, "/")
    let c = if top == 0 {
        vec![b'/']
    } else {
        let mut total_len = 0usize;
        let mut si = 0usize;
        while si < top {
            let (s, e) = stack[si];
            total_len += 1 + (e - s);
            si += 1;
        }
        let mut out = vec![0u8; total_len];
        let mut out_pos = 0usize;
        let mut sj = 0usize;
        let mut bi = 0usize;
        let mut need_slash = true;
        while sj < top {
            let (s, e) = stack[sj];
            if need_slash {
                out[out_pos] = b'/';
                out_pos += 1;
                need_slash = false;
                bi = 0;
            } else {
                out[out_pos] = p[s + bi];
                out_pos += 1;
                bi += 1;
                if s + bi == e {
                    sj += 1;
                    need_slash = true;
                }
            }
        }
        out
    };

    // Step 6: PROT(c) or PROT(p)
    let c_key = key_of_valid_utf8(&c);
    if is_protected_key(&c_key, policy) {
        return (VERDICT_DENY_PROTECTED, c);
    }
    let mut same = p.len() == c.len();
    if same {
        let mut eq_i = 0usize;
        while eq_i < p.len() {
            if p[eq_i] != c[eq_i] {
                same = false;
                break;
            }
            eq_i += 1;
        }
    }
    if !same {
        let p_key = key_of_valid_utf8(p);
        if is_protected_key(&p_key, policy) {
            return (VERDICT_DENY_PROTECTED, c);
        }
    }
    // Step 7: allowlist mode
    if !policy.allow.is_empty() {
        if !any_glob_matches_key(policy.allow, &c_key) {
            return (VERDICT_DENY_NOT_ALLOWLISTED, c);
        }
        if any_glob_matches_key(policy.deny, &c_key) {
            return (VERDICT_DENY_RULE, c);
        }
        return (VERDICT_ALLOW, c);
    }
    // Step 8: default denylist mode
    if (any_glob_matches_key(policy.global_deny, &c_key)
        || any_glob_matches_key(policy.deny, &c_key))
        && !any_glob_matches_key(policy.global_allow_override, &c_key)
    {
        return (VERDICT_DENY_DENYLIST, c);
    }
    // Step 9
    (VERDICT_ALLOW, c)
}
