//! UTF-16 units, case folding and blankness (section 3).

include!(concat!(env!("OUT_DIR"), "/lower_table.rs"));

/// `LOWER(u)`. The table holds neither U+0130 nor surrogates, so both map to
/// themselves by falling through.
pub fn lower(u: u16) -> u16 {
    if u < 0x80 {
        return if (0x41..=0x5A).contains(&u) { u + 0x20 } else { u };
    }
    match LOWER_TABLE.binary_search_by_key(&u, |row| row.0) {
        Ok(i) => LOWER_TABLE[i].1,
        Err(_) => u,
    }
}

/// `KEY(s)`: the UTF-16 encoding of `s` with every unit folded.
pub fn key(s: &str) -> Vec<u16> {
    s.encode_utf16().map(lower).collect()
}

/// True when every scalar of `s` is whitespace in the sense of section 3.
pub fn is_blank(s: &str) -> bool {
    s.chars().all(|c| {
        matches!(c,
            '\u{0009}'..='\u{000D}' | '\u{0020}' | '\u{0085}' | '\u{00A0}' | '\u{1680}'
            | '\u{2000}'..='\u{200A}' | '\u{2028}' | '\u{2029}' | '\u{202F}' | '\u{205F}'
            | '\u{3000}')
    })
}
