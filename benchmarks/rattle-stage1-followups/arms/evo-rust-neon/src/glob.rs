use crate::unicode::key_of_str;

const UNIT_STAR: u16 = b'*' as u16;
const UNIT_QMARK: u16 = b'?' as u16;
const UNIT_SLASH: u16 = b'/' as u16;
const UNIT_LF: u16 = b'\n' as u16;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Token {
    Lit(u16),
    Qmark,
    Star,
    Dstar,
}

/// Section 4: Tokenize `KEY(glob)` left to right.
pub fn tokenize(glob_key: &[u16]) -> Vec<Token> {
    let mut tokens = Vec::with_capacity(glob_key.len());
    let mut i = 0;
    while i < glob_key.len() {
        let u = glob_key[i];
        if u == UNIT_STAR {
            if i + 1 < glob_key.len() && glob_key[i + 1] == UNIT_STAR {
                tokens.push(Token::Dstar);
                i += 2;
            } else {
                tokens.push(Token::Star);
                i += 1;
            }
        } else if u == UNIT_QMARK {
            tokens.push(Token::Qmark);
            i += 1;
        } else {
            tokens.push(Token::Lit(u));
            i += 1;
        }
    }
    tokens
}

#[inline]
fn apply_epsilon(tokens: &[Token], state: &mut [bool], lo: usize, hi: &mut usize) {
    let m = tokens.len();
    let mut i = lo;
    while i <= *hi && i < m {
        if state[i] && matches!(tokens[i], Token::Star | Token::Dstar) {
            state[i + 1] = true;
            if i + 1 > *hi {
                *hi = i + 1;
            }
        }
        i += 1;
    }
}

#[inline]
fn step_unit(
    tokens: &[Token],
    dp: &[bool],
    next: &mut [bool],
    lo: usize,
    hi: usize,
    u: u16,
) -> Option<(usize, usize)> {
    let m = tokens.len();
    next[..=m].fill(false);

    let end = if hi + 1 < m { hi + 1 } else { m };
    let mut new_lo = m + 1;
    let mut new_hi = 0;
    let mut any = false;

    for i in lo..end {
        if !dp[i] {
            continue;
        }
        let target = match tokens[i] {
            Token::Lit(c) if u == c => Some(i + 1),
            Token::Qmark if u != UNIT_SLASH => Some(i + 1),
            Token::Star if u != UNIT_SLASH => Some(i),
            Token::Dstar if u != UNIT_LF => Some(i),
            _ => None,
        };
        if let Some(idx) = target {
            next[idx] = true;
            if idx < new_lo {
                new_lo = idx;
            }
            if idx > new_hi {
                new_hi = idx;
            }
            any = true;
        }
    }

    if !any {
        return None;
    }
    apply_epsilon(tokens, next, new_lo, &mut new_hi);
    Some((new_lo, new_hi))
}

/// D1: true iff `T = U ++ [LIT(0x002F), DSTAR]` with at least one token in `U`.
#[inline]
pub fn has_subtree_root_suffix(tokens: &[Token]) -> bool {
    let m = tokens.len();
    m >= 3 && tokens[m - 2] == Token::Lit(UNIT_SLASH) && tokens[m - 1] == Token::Dstar
}

fn match_tokens_with_bufs(
    tokens: &[Token],
    key: &[u16],
    dp: &mut [bool],
    next: &mut [bool],
) -> bool {
    let m = tokens.len();
    let eligible = has_subtree_root_suffix(tokens);
    dp[..=m].fill(false);
    dp[0] = true;
    let mut lo = 0usize;
    let mut hi = 0usize;
    apply_epsilon(tokens, dp, lo, &mut hi);

    let has_trailing_lf = key.last() == Some(&UNIT_LF);
    let main_len = if has_trailing_lf {
        key.len() - 1
    } else {
        key.len()
    };

    for &u in &key[..main_len] {
        match step_unit(tokens, dp, next, lo, hi, u) {
            Some((nlo, nhi)) => {
                dp[..=m].copy_from_slice(&next[..=m]);
                lo = nlo;
                hi = nhi;
            }
            None => return false,
        }
    }

    // D1: accept row `m` or (only when eligible) row `m - 2`.
    // Matches `x ++ [LF]` when `has_trailing_lf`, else exact `KEY(s) in A(T)`.
    if dp[m] || (eligible && dp[m - 2]) {
        return true;
    }
    if !has_trailing_lf {
        return false;
    }

    // Exact `KEY(s) in A(T)` with the final LF consumed by the token languages.
    match step_unit(tokens, dp, next, lo, hi, UNIT_LF) {
        Some(_) => next[m] || (eligible && next[m - 2]),
        None => false,
    }
}

/// Iterative, O(M * N) worst-case, zero-recursion glob matcher on pre-folded keys.
pub fn match_tokens_key(tokens: &[Token], key: &[u16]) -> bool {
    let m = tokens.len();
    if m <= 256 {
        let mut dp = [false; 257];
        let mut next = [false; 257];
        match_tokens_with_bufs(tokens, key, &mut dp, &mut next)
    } else {
        let mut dp = vec![false; m + 1];
        let mut next = vec![false; m + 1];
        match_tokens_with_bufs(tokens, key, &mut dp, &mut next)
    }
}

/// Evaluate `MATCH(glob, s)` when `KEY(s)` is already computed.
pub fn glob_matches_key(glob: &str, key: &[u16]) -> bool {
    let glob_key = key_of_str(glob);
    let tokens = tokenize(&glob_key);
    match_tokens_key(&tokens, key)
}

/// Evaluate `MATCH(glob, s)` directly on valid UTF-8 strings.
pub fn glob_matches(glob: &str, s: &str) -> bool {
    let key = key_of_str(s);
    glob_matches_key(glob, &key)
}

/// Evaluate `ANY(globs, s)` when `KEY(s)` is already computed.
pub fn any_glob_matches_key(globs: &[&str], key: &[u16]) -> bool {
    globs.iter().any(|&g| glob_matches_key(g, key))
}
