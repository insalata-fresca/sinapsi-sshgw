use std::collections::HashMap;
use std::fs;
use gate_core::unicode_table::lower_u16_exec;
use gate_core::utf8::{is_valid_utf8_exec, key_exec, is_blank_exec};
use gate_core::glob::match_glob_key_exec;

fn match_glob(g: &[u8], s: &[u8]) -> bool {
    assert!(is_valid_utf8_exec(g));
    assert!(is_valid_utf8_exec(s));
    let k = key_exec(s);
    match_glob_key_exec(g, &k)
}

fn main() {
    // 1. Exhaustive check of all 65,536 u16 values against rattle-stage1-unicode15-lower.tsv
    let tsv = fs::read_to_string("rattle-stage1-unicode15-lower.tsv").expect("read tsv");
    let mut table: HashMap<u16, u16> = HashMap::new();
    for line in tsv.lines() {
        let parts: Vec<&str> = line.split('\t').collect();
        assert_eq!(parts.len(), 2);
        let k = u16::from_str_radix(parts[0], 16).unwrap();
        let v = u16::from_str_radix(parts[1], 16).unwrap();
        assert!(table.insert(k, v).is_none());
    }
    assert_eq!(table.len(), 1172);
    for u in 0u16..=u16::MAX {
        let expected = if u == 0x0130 || (0xD800..=0xDFFF).contains(&u) {
            u
        } else {
            *table.get(&u).unwrap_or(&u)
        };
        let got = lower_u16_exec(u);
        assert_eq!(got, expected, "lower_u16 mismatch at U+{:04X}: got {:04X}, expected {:04X}", u, got, expected);
    }
    println!("[PASS] lower_u16_exec: all 65,536 u16 values match TSV exactly");

    // 2. Exhaustive UTF-8 check against std::str::from_utf8
    // All 1-byte and 2-byte sequences
    for b0 in 0u8..=255 {
        let s = [b0];
        assert_eq!(is_valid_utf8_exec(&s), std::str::from_utf8(&s).is_ok(), "1-byte {:02X}", b0);
        for b1 in 0u8..=255 {
            let s2 = [b0, b1];
            assert_eq!(is_valid_utf8_exec(&s2), std::str::from_utf8(&s2).is_ok(), "2-byte {:02X} {:02X}", b0, b1);
        }
    }
    // Tricky 3-byte and 4-byte boundary sequences
    let tricky_utf8: &[&[u8]] = &[
        b"",
        b"\x00",
        b"\x7F",
        b"\x80",
        b"\xC0\x80",             // overlong NUL
        b"\xC1\xBF",             // overlong 0x7F
        b"\xC2\x80",             // valid U+0080
        b"\xDF\xBF",             // valid U+07FF
        b"\xE0\x80\x80",         // overlong 3-byte
        b"\xE0\x9F\xBF",         // overlong U+07FF
        b"\xE0\xA0\x80",         // valid U+0800
        b"\xED\x9F\xBF",         // valid U+D7FF
        b"\xED\xA0\x80",         // surrogate U+D800
        b"\xED\xBF\xBF",         // surrogate U+DFFF
        b"\xEE\x80\x80",         // valid U+E000
        b"\xEF\xBF\xBF",         // valid U+FFFF
        b"\xF0\x80\x80\x80",     // overlong 4-byte
        b"\xF0\x8F\xBF\xBF",     // overlong U+FFFF
        b"\xF0\x90\x80\x80",     // valid U+10000
        b"\xF4\x8F\xBF\xBF",     // valid U+10FFFF
        b"\xF4\x90\x80\x80",     // > U+10FFFF
        b"\xF5\x80\x80\x80",     // > U+10FFFF
        b"\xF0\x9F\x98",         // truncated 4-byte
        b"\xE2\x84",             // truncated 3-byte
        b"\xC2",                 // truncated 2-byte
    ];
    for case in tricky_utf8 {
        assert_eq!(is_valid_utf8_exec(case), std::str::from_utf8(case).is_ok(), "utf8 case {:?}", case);
    }
    // Check ALL valid Unicode scalars roundtrip UTF-8 -> UTF-16 -> lower
    let blank_set: [u32; 25] = [
        0x0009, 0x000A, 0x000B, 0x000C, 0x000D,
        0x0020, 0x0085, 0x00A0, 0x1680,
        0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A,
        0x2028, 0x2029, 0x202F, 0x205F, 0x3000,
    ];
    let mut buf = [0u8; 4];
    let mut blank_count = 0usize;
    for cp in 0u32..=0x10FFFFu32 {
        if let Some(ch) = char::from_u32(cp) {
            let s = ch.encode_utf8(&mut buf).as_bytes();
            assert!(is_valid_utf8_exec(s), "valid scalar U+{:X}", cp);
            // Verify key_exec matches UTF-16 + lower
            let mut u16_buf = [0u16; 2];
            let units: Vec<u16> = ch.encode_utf16(&mut u16_buf).iter().map(|&u| lower_u16_exec(u)).collect();
            assert_eq!(key_exec(s), units, "key_exec mismatch at U+{:X}", cp);
            // Verify is_blank_exec matches exact 25 scalars
            let exp_blank = blank_set.contains(&cp);
            let got_blank = is_blank_exec(s);
            assert_eq!(got_blank, exp_blank, "blank mismatch at U+{:X}", cp);
            if got_blank { blank_count += 1; }
        }
    }
    assert_eq!(blank_count, 25);
    assert!(is_blank_exec(b""));
    assert!(!is_blank_exec("\u{180E}".as_bytes()));
    assert!(!is_blank_exec("\u{200B}".as_bytes()));
    println!("[PASS] UTF-8, UTF-16 key_exec, and is_blank_exec: all 1,112,064 Unicode scalars verified");

    // 3. All 12 printed examples from Section 4
    assert!(!match_glob(b"/demo/**", b"/demo/a\nb"));
    assert!( match_glob(b"/demo/*",  b"/demo/a\nb"));
    assert!( match_glob(b"/demo/**", b"/demo/a\n"));
    assert!(!match_glob(b"/demo/**", b"/demo/a\n\n"));
    assert!( match_glob(b"/demo/*",  b"/demo/"));
    assert!( match_glob(b"**/x",     b"/x"));
    assert!(!match_glob(b"/demo/?",  b"/demo/\xF0\x9F\x98\x80"));
    assert!( match_glob(b"/demo/??", b"/demo/\xF0\x9F\x98\x80"));
    assert!( match_glob(b"**/*.key", b"/demo/a.\xE2\x84\xAAey"));
    assert!(!match_glob(b"/i",       b"/\xC4\xB0"));
    assert!( match_glob(b"/DEMO/A",  b"/demo/a"));
    assert!( match_glob(b"",         b""));
    assert!( match_glob(b"",         b"\n"));
    assert!(!match_glob(b"",         b"\n\n"));
    // Extra glob tokenization edge cases: ***, ****, [, ], \, surrogate + ?
    assert!( match_glob(b"***",      b"a/b\nc"));      // DSTAR STAR: DSTAR matches "a/b", STAR matches "\nc"
    assert!(!match_glob(b"***",      b"a\nb/c"));      // DSTAR can't cross \n, STAR can't cross /
    assert!( match_glob(b"****",     b"a/b/c"));       // DSTAR DSTAR
    assert!(!match_glob(b"****",     b"a\nb"));        // neither DSTAR crosses \n
    assert!( match_glob(b"[a]\\?",   b"[a]\\x"));      // [, ], \ are literals
    assert!(!match_glob(b"[a]\\?",   b"a\\x"));
    assert!( match_glob(b"?",        b"\n"));          // QMARK matches LF
    assert!(!match_glob(b"?",        b"/"));           // QMARK does not match /
    assert!( match_glob(b"\xF0\x90\x90\x80", b"\xF0\x90\x90\x80")); // U+10400 unchanged
    assert!(!match_glob(b"\xF0\x90\x90\x80", b"\xF0\x90\x90\xA8")); // U+10400 != U+10428 (supplementary not folded)
    println!("[PASS] Section 4 glob matching: all 12 printed examples + edge cases verified");

    // 4. D1 subtree root matching edge cases
    assert!( match_glob(b"/demo/**",    b"/demo"));
    assert!( match_glob(b"/demo/**",    b"/demo/"));
    assert!( match_glob(b"/D?mo/**",    b"/demo\n"));
    assert!(!match_glob(b"/demo/**",    b"/demo\n\n"));
    assert!(!match_glob(b"/demo/**",    b"/demo/a\nb"));
    assert!(!match_glob(b"/demo/**/**", b"/demo"));
    assert!( match_glob(b"/demo/**/**", b"/demo/"));
    assert!( match_glob(b"/demo/**/**", b"/demo/\n"));
    assert!(!match_glob(b"/demo/***",   b"/demo"));
    assert!(!match_glob(b"/demo/****",  b"/demo"));
    assert!(!match_glob(b"/**",         b""));
    assert!( match_glob(b"/**",         b"/"));
    assert!( match_glob(b"//**",        b"/"));
    assert!( match_glob(b"*/**",        b""));
    assert!( match_glob(b"*/**",        b"abc"));
    assert!( match_glob(b"*/**",        b"\n\n"));     // STAR matches LF + free final LF
    assert!( match_glob(b"**/**",       b""));
    assert!( match_glob(b"**/**",       b"/a/b"));
    assert!( match_glob(b"a/**",        b"a"));
    assert!( match_glob(b"a/**",        b"a\n"));
    assert!(!match_glob(b"a/**",        b"a\n\n"));
    println!("[PASS] D1 subtree root glob matching verified");
}
