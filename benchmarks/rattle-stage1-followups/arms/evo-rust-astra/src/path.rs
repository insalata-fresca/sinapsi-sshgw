use super::{put, Response, BAD_POLICY};

fn key(s: &str) -> Vec<u16> {
    static LOWER: &[u8; 131072] = include_bytes!(concat!(env!("OUT_DIR"), "/lower.bin"));
    s.encode_utf16()
        .map(|u| {
            let i = usize::from(u) * 2;
            u16::from_le_bytes([LOWER[i], LOWER[i + 1]])
        })
        .collect()
}

const STAR: u16 = b'*' as u16;
const QUESTION: u16 = b'?' as u16;
const SLASH: u16 = b'/' as u16;
const LF: u16 = b'\n' as u16;

fn matches(glob: &[u16], s: &[u16]) -> bool {
    // reachable[j] means the glob prefix accepts exactly s[..j].
    // A star extends the current row forward. A single unit reads the
    // previous row, so update it backward. No recursion or backtracking.
    let mut reachable = vec![false; s.len() + 1];
    reachable[0] = true;
    let accepts = |row: &[bool]| row[s.len()] || (s.last() == Some(&LF) && row[s.len() - 1]);
    let mut units = glob;
    let mut min = 0;
    let mut max = 0;
    while let Some((&u, rest)) = units.split_first() {
        // Only the final slash + DSTAR can be omitted, after at least one
        // token. Test the ordinary prefix row without changing the full row.
        if units.len() < glob.len() && units == [SLASH, STAR, STAR] && accepts(&reachable) {
            return true;
        }
        units = rest;
        if u == STAR {
            let stop = if let Some(tail) = units.strip_prefix(&[STAR]) {
                units = tail;
                LF
            } else {
                SLASH
            };
            for j in min..s.len() {
                if j > max && !reachable[j] {
                    break;
                }
                if reachable[j] && s[j] != stop {
                    reachable[j + 1] = true;
                    max = max.max(j + 1);
                }
            }
        } else {
            if min == s.len() {
                return false;
            }
            max = (max + 1).min(s.len());
            for j in (min + 1..=max).rev() {
                reachable[j] = reachable[j - 1]
                    && if u == QUESTION {
                        s[j - 1] != SLASH
                    } else {
                        u == s[j - 1]
                    };
            }
            reachable[min] = false;
            min += 1;
            while min <= max && !reachable[min] {
                min += 1;
            }
            if min > max {
                return false;
            }
        }
    }
    accepts(&reachable)
}

fn canonical(raw: &[u8]) -> Result<(&str, String), u8> {
    if raw.first() != Some(&b'/') {
        return Err(1);
    }
    let path = std::str::from_utf8(raw).map_err(|_| 2)?;
    if raw.iter().any(|b| b"*?[]".contains(b)) {
        return Err(3);
    }
    let mut parts = Vec::new();
    for part in path.split('/') {
        match part {
            "" | "." => (),
            ".." => {
                parts.pop().ok_or(4)?;
            }
            _ => parts.push(part),
        }
    }
    Ok((path, format!("/{}", parts.join("/"))))
}

pub(super) fn evaluate(raw: &[u8], rules: [Vec<&[u8]>; 6]) -> Response {
    let mut lists: [Vec<Vec<u16>>; 6] = Default::default();
    for (i, list) in rules.into_iter().enumerate() {
        for item in list {
            if i == 1
                && item
                    .iter()
                    .any(|b| !(0x20..=0x7e).contains(b) || b.is_ascii_uppercase())
            {
                return Err(BAD_POLICY);
            }
            lists[i].push(key(std::str::from_utf8(item).map_err(|_| BAD_POLICY)?));
        }
    }
    let (path, clean) = match canonical(raw) {
        Ok(pair) => pair,
        Err(code) => return Ok(vec![0, code, 0, 0]),
    };
    let [protected, safe, global, exceptions, allow, deny] = lists;
    let c = key(&clean);
    let prot = |k: &[u16]| !safe.iter().any(|v| v == k) && protected.iter().any(|g| matches(g, k));
    let any = |list: &[Vec<u16>]| list.iter().any(|g| matches(g, &c));
    let verdict = if prot(&c) || (path != clean && prot(&key(path))) {
        5
    } else if any(&deny) {
        // Only the mode determines the code for an explicit server denial.
        if allow.is_empty() {
            8
        } else {
            7
        }
    } else if any(&global) && !any(&exceptions) {
        8
    } else if !allow.is_empty() && !any(&allow) {
        6
    } else {
        0
    };
    let mut out = vec![0, verdict];
    put(&mut out, clean.as_bytes());
    Ok(out)
}

#[cfg(test)]
#[path = "../tests/support/glob.rs"]
mod tests;
