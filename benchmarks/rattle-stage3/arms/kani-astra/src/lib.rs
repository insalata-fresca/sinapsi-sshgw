#![forbid(unsafe_code)]
mod lex;
mod path;
use lex::scan;

fn word(s: &[u8], i: usize) -> usize {
    (s[i] as usize) * 256 + s[i + 1] as usize
}
fn set(s: &mut [u8], i: usize, n: usize) {
    s[i] = (n >> 8) as u8;
    s[i + 1] = n as u8;
}
fn blank(c: &[u8]) -> Option<bool> {
    let mut empty = true;
    let mut i = 0;
    while i < c.len() {
        let first = c[i];
        i += 1;
        if first < 128 {
            empty &= matches!(first, 9..=13 | 32);
            continue;
        }
        let (mut point, extra, min) = match first {
            194..=223 => ((first & 31) as u32, 1, 128),
            224..=239 => ((first & 15) as u32, 2, 2048),
            240..=244 => ((first & 7) as u32, 3, 65536),
            _ => return None,
        };
        if i + extra > c.len() {
            return None;
        }
        for offset in 0..3 {
            if offset == extra {
                break;
            }
            let next = c[i];
            i += 1;
            if next & 192 != 128 {
                return None;
            }
            point = point * 64 + u32::from(next & 63);
        }
        if point < min || point > 0x10ffff || (0xd800..=0xdfff).contains(&point) {
            return None;
        }
        empty &= matches!(
            point,
            0x85 | 0xa0 | 0x1680 | 0x2000..=0x200a | 0x2028 | 0x2029 | 0x202f | 0x205f | 0x3000
        );
    }
    Some(empty)
}

fn emit<const N: usize>(out: &mut [u8], data: [u8; N]) -> &[u8] {
    out[..N].copy_from_slice(&data);
    &out[..N]
}
fn aggregate<'a>(classes: &[u8], out: &'a mut [u8]) -> &'a [u8] {
    out[..8].copy_from_slice(&[0, 2, 0, 0, 0, 0, 255, 255]);
    for (k, &class) in classes.iter().enumerate() {
        if class == 5 {
            return emit(out, [0, 0, 3, 1, 0, 0, 0, k as u8]);
        }
        if class != 0 && out[1] != 0 {
            out[7] = k as u8;
            out[6] = 0;
            if class >= 3 {
                out[1] = 0;
                out[2] = 3;
                out[3] = 2;
            } else {
                out[1] = 1;
                out[2] = out[2].max(class);
            }
        }
    }
    &out[..8]
}

/// One nonempty frame in buffer[..len]. The caller supplies zeroed scratch
/// large enough for the response and intermediate tokens (7+3*command length,
/// 4+path length, or 8 for aggregation). Only the result slice is sent.
pub fn respond<'a>(buffer: &[u8], len: usize, out: &'a mut [u8]) -> &'a [u8] {
    let body = &buffer[..len];
    let op = body[0];
    if op == 1 {
        if buffer.len() < 15 || body.len() < 15 {
            return emit(out, [1]);
        }
        let Some(n) = path::evaluate(body, out) else {
            return emit(out, [1]);
        };
        return &out[..n];
    }
    if op != 2 && op != 3 {
        return emit(out, [2]);
    }
    if body.len() < 3 {
        return emit(out, [1]);
    }
    let n = word(body, 1);
    let end = 3 + n;
    if op == 2 {
        if end != body.len() {
            return emit(out, [1]);
        }
        if n > 24576 {
            return emit(out, [3]);
        }
        let (n, _) = scan(&body[3..], true, out);
        return &out[..n];
    }
    if end + 3 > body.len() || body[end] > 1 {
        return emit(out, [1]);
    }
    let count = word(body, end + 1);
    if end + 3 + count != body.len() {
        return emit(out, [1]);
    }
    let classes = &body[end + 3..];
    for &b in classes {
        if b > 5 {
            return emit(out, [1]);
        }
    }
    if count > 64 || n > 24576 {
        return emit(out, [3]);
    }
    let cmd = &body[3..end];
    match blank(cmd) {
        None => return emit(out, [0, 0, 3, 2, 1, 0, 255, 255]),
        Some(true) => return emit(out, [0, 0, 3, 2, 2, 0, 255, 255]),
        _ => {}
    }
    let (length, segs) = scan(cmd, false, out);
    if out[0] != 0 {
        return &out[..length];
    }
    if out[1] != 0 {
        let kind = if out[1] == 11 || body[end] == 1 { 1 } else { 2 };
        return emit(out, [0, 0, 3, kind, 3, out[1], 255, 255]);
    }
    if segs == 0 {
        return emit(out, [0, 0, 3, 2, 4, 0, 255, 255]);
    }
    if count != segs {
        return emit(out, [5]);
    }
    aggregate(classes, out)
}

#[cfg(test)]
mod differential;
#[cfg(any(test, kani))]
mod examples;
#[cfg(any(test, kani))]
mod model;
#[cfg(any(test, kani))]
mod policy_spec;
#[cfg(any(test, kani))]
mod predicates;
#[cfg(kani)]
mod proofs;
#[cfg(any(test, kani))]
mod validation;
