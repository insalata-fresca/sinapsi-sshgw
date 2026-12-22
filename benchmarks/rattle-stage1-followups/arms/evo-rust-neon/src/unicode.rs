include!(concat!(env!("OUT_DIR"), "/lower_table.rs"));

/// Apply `LOWER(u)` per Section 3 of the Stage 1 specification.
#[inline]
pub fn lower_u16(u: u16) -> u16 {
    if u < 0x0080 {
        if (0x0041..=0x005A).contains(&u) {
            u + 32
        } else {
            u
        }
    } else if u == 0x0130 || (0xD800..=0xDFFF).contains(&u) {
        u
    } else {
        match LOWER_TABLE.binary_search_by_key(&u, |&(src, _)| src) {
            Ok(idx) => LOWER_TABLE[idx].1,
            Err(_) => u,
        }
    }
}

/// Compute `KEY(s)`: UTF-16 code units of `s` with `LOWER` applied to every unit.
pub fn key_of_str(s: &str) -> Vec<u16> {
    let mut out = Vec::with_capacity(s.len());
    for u in s.encode_utf16() {
        out.push(lower_u16(u));
    }
    out
}

/// Section 3: exact set of Unicode whitespace scalars defining `Blank`.
/// U+180E and U+200B are explicitly NOT whitespace.
#[inline]
pub fn is_blank_char(c: char) -> bool {
    matches!(
        c,
        '\u{0009}'..='\u{000D}'
            | '\u{0020}'
            | '\u{0085}'
            | '\u{00A0}'
            | '\u{1680}'
            | '\u{2000}'..='\u{200A}'
            | '\u{2028}'
            | '\u{2029}'
            | '\u{202F}'
            | '\u{205F}'
            | '\u{3000}'
    )
}

/// Returns true when every scalar in `s` is in the Section 3 blank set (including empty string).
pub fn is_blank(s: &str) -> bool {
    s.chars().all(is_blank_char)
}
