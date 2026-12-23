use crate::utf8::key_of_valid_utf8;

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
enum GlobToken {
    Lit(u16),
    QMark,
    Star,
    DStar,
}

fn is_nullable(tok: GlobToken) -> bool {
    matches!(tok, GlobToken::Star | GlobToken::DStar)
}

fn tokenize_glob_key(glob_key: &[u16]) -> (Vec<GlobToken>, usize) {
    let n = glob_key.len();
    let mut tokens = vec![GlobToken::QMark; n];
    let mut t_len = 0usize;
    let mut i = 0usize;
    while i < n {
        let u = glob_key[i];
        if u == 0x002A {
            if i + 1 < n && glob_key[i + 1] == 0x002A {
                tokens[t_len] = GlobToken::DStar;
                t_len += 1;
                i += 2;
            } else {
                tokens[t_len] = GlobToken::Star;
                t_len += 1;
                i += 1;
            }
        } else if u == 0x003F {
            tokens[t_len] = GlobToken::QMark;
            t_len += 1;
            i += 1;
        } else {
            tokens[t_len] = GlobToken::Lit(u);
            t_len += 1;
            i += 1;
        }
    }
    (tokens, t_len)
}

/// Match already-folded `glob_key` against already-folded `text_key` per Section 4.
pub fn match_glob_keys(glob_key: &[u16], text_key: &[u16]) -> bool {
    let (tokens, t_len) = tokenize_glob_key(glob_key);
    let mut dp = vec![false; t_len + 1];
    let mut next = vec![false; t_len + 1];

    dp[0] = true;
    let mut t = 0usize;
    while t < t_len {
        if dp[t] && is_nullable(tokens[t]) {
            dp[t + 1] = true;
        }
        t += 1;
    }

    let mut prev_matched = false;
    let m = text_key.len();
    let mut j = 0usize;
    while j < m {
        prev_matched = dp[t_len];
        let u = text_key[j];

        let mut k = 0usize;
        while k <= t_len {
            next[k] = false;
            k += 1;
        }

        let mut ti = 0usize;
        while ti < t_len {
            if dp[ti] {
                match tokens[ti] {
                    GlobToken::Lit(c) => {
                        if u == c {
                            next[ti + 1] = true;
                        }
                    }
                    GlobToken::QMark => {
                        if u != 0x002F {
                            next[ti + 1] = true;
                        }
                    }
                    GlobToken::Star => {
                        if u != 0x002F {
                            next[ti] = true;
                        }
                    }
                    GlobToken::DStar => {
                        if u != 0x000A {
                            next[ti] = true;
                        }
                    }
                }
            }
            ti += 1;
        }

        let mut ei = 0usize;
        while ei < t_len {
            if next[ei] && is_nullable(tokens[ei]) {
                next[ei + 1] = true;
            }
            ei += 1;
        }

        let mut ci = 0usize;
        while ci <= t_len {
            dp[ci] = next[ci];
            ci += 1;
        }
        j += 1;
    }

    if dp[t_len] {
        return true;
    }
    m > 0 && text_key[m - 1] == 0x000A && prev_matched
}

/// Match a valid UTF-8 `glob` against a valid UTF-8 string `s`.
pub fn match_glob_utf8(glob: &[u8], s: &[u8]) -> bool {
    let gk = key_of_valid_utf8(glob);
    let sk = key_of_valid_utf8(s);
    match_glob_keys(&gk, &sk)
}

/// Return true iff any glob in `list` matches `text_key`.
pub fn any_glob_matches_key(list: &[&[u8]], text_key: &[u16]) -> bool {
    let mut i = 0usize;
    while i < list.len() {
        let gk = key_of_valid_utf8(list[i]);
        if match_glob_keys(&gk, text_key) {
            return true;
        }
        i += 1;
    }
    false
}
