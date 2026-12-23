//! Every example printed in sections 3, 4, 5.3, 6.2 and 6.4 of the
//! specification, transcribed from the prose.

/// Section 4: glob, input, match.
pub const MATCH: [(&[u8], &[u8], bool); 13] = [
    (b"/demo/**", b"/demo/a\nb", false),
    (b"/demo/*", b"/demo/a\nb", true),
    (b"/demo/**", b"/demo/a\n", true),
    (b"/demo/**", b"/demo/a\n\n", false),
    (b"/demo/*", b"/demo/", true),
    (b"**/x", b"/x", true),
    (b"/demo/?", b"/demo/\xF0\x9F\x98\x80", false),
    (b"/demo/??", b"/demo/\xF0\x9F\x98\x80", true),
    (b"**/*.key", b"/demo/a.\xE2\x84\xAAey", true),
    (b"/i", b"/\xC4\xB0", false),
    (b"/DEMO/A", b"/demo/a", true),
    (b"", b"", true),
    (b"", b"\n", true),
];

/// Section 3: unit, LOWER(unit). U+10400 is the pair D801 DC00.
pub const LOWER: [(u16, u16); 6] =
    [(0x41, 0x61), (0x212A, 0x6B), (0x0130, 0x0130), (0xD801, 0xD801), (0xDC00, 0xDC00), (0x61, 0x61)];

pub type Lists = [&'static [&'static [u8]]; 6];

/// Section 5.3: the two policies. They differ in `allow`.
pub const DEFAULT: Lists = [
    &[b"/demo/dev/**", b"**/.demo-keys/**"],
    &[b"/demo/dev/null"],
    &[b"**/secrets/**"],
    &[b"**/app/**/*.conf"],
    &[],
    &[b"/demo/private/**"],
];
pub const ALLOWLIST: Lists = [DEFAULT[0], DEFAULT[1], DEFAULT[2], DEFAULT[3], &[b"/demo/**"], DEFAULT[5]];

/// Section 5.3: policy, path, verdict, canonical.
pub const EVAL: [(&Lists, &[u8], u8, &[u8]); 19] = [
    (&DEFAULT, b"/demo/dev/null", 0x00, b"/demo/dev/null"),
    (&DEFAULT, b"/DEMO/DEV/NULL", 0x00, b"/DEMO/DEV/NULL"),
    (&DEFAULT, b"/demo/dev/null/", 0x05, b"/demo/dev/null"),
    (&DEFAULT, b"/demo/dev/./null", 0x05, b"/demo/dev/null"),
    (&DEFAULT, b"/demo/dev/null\n", 0x05, b"/demo/dev/null\n"),
    (&DEFAULT, b"/demo/x/../.demo-keys/../ok", 0x05, b"/demo/ok"),
    (&DEFAULT, b"/demo/secrets/token.txt", 0x08, b"/demo/secrets/token.txt"),
    (&DEFAULT, b"/demo/secrets/app/a/b.conf", 0x00, b"/demo/secrets/app/a/b.conf"),
    (&DEFAULT, b"/a//b/./c/", 0x00, b"/a/b/c"),
    (&DEFAULT, b"/a/..", 0x00, b"/"),
    (&DEFAULT, b"/..", 0x04, b""),
    (&DEFAULT, b"demo", 0x01, b""),
    (&DEFAULT, b"\xFF", 0x01, b""),
    (&DEFAULT, b"/x\xFF", 0x02, b""),
    (&DEFAULT, b"/a]", 0x03, b""),
    (&ALLOWLIST, b"/demo/secrets/token.txt", 0x00, b"/demo/secrets/token.txt"),
    (&ALLOWLIST, b"/demo/private/x", 0x07, b"/demo/private/x"),
    (&ALLOWLIST, b"/other", 0x06, b"/other"),
    (&ALLOWLIST, b"/demo/dev/tty", 0x05, b"/demo/dev/tty"),
];

/// Section 6.2: opcode `0x02` body, response payload (code, detail, segments).
macro_rules! lex_examples {
    ($($len:literal $command:literal => $payload:literal;)*) => {
        pub static LEX: &[(&[u8], &[u8])] = &[$({
            const N: usize = $command.len() - 3;
            const _: () = {
                assert!(N == $len && $command[2] == $len);
            };
            ($command, $payload)
        }),*];
    };
}

lex_examples! {
    8 b"\x02\x00\x08a \"\\\\\" b" => b"\0\0\0\x01\0\x03\0\x01a\0\x01\\\0\x01b";
    5 b"\x02\x00\x05a\"\\q\"" => b"\0\0\0\x01\0\x01\0\x03a\\q";
    5 b"\x02\x00\x05a\"\\$\"" => b"\x02$";
    10 b"\x02\x00\x0Aa\"b\"c '' d" => b"\0\0\0\x01\0\x03\0\x03abc\0\0\0\x01d";
    3 b"\x02\x00\x03\"\"#" => b"\0\0\0\x01\0\x01\0\x01#";
    2 b"\x02\x00\x02#a" => b"\x07\0";
    3 b"\x02\x00\x03a#b" => b"\0\0\0\x01\0\x01\0\x03a#b";
    22 b"\x02\x00\x16cat f 2>/dev/null | wc" => b"\0\0\0\x02\0\x02\0\x03cat\0\x01f\0\x01\0\x02wc";
    13 b"\x02\x00\x0Da >\t/dev/null" => b"\0\0\0\x01\0\x01\0\x01a";
    15 b"\x02\x00\x0Fa >>/dev/null|b" => b"\0\0\0\x02\0\x01\0\x01a\0\x01\0\x01b";
    5 b"\x02\x00\x05a >&2" => b"\0\0\0\x01\0\x01\0\x01a";
    13 b"\x02\x00\x0Da &>/dev/null" => b"\0\0\0\x01\0\x01\0\x01a";
    6 b"\x02\x00\x06a &>&1" => b"\x03\0";
    13 b"\x02\x00\x0Da x>/dev/null" => b"\x06\0";
    13 b"\x02\x00\x0D\"a\">/dev/null" => b"\x06\0";
    5 b"\x02\x00\x05a 1>2" => b"\x06\0";
    13 b"\x02\x00\x0Da >/dev/null;" => b"\x06\0";
    4 b"\x02\x00\x04a||b" => b"\x05\0";
    3 b"\x02\x00\x03| a" => b"\x05\0";
    3 b"\x02\x00\x03a |" => b"\x0A\0";
    6 b"\x02\x00\x06ls * ;" => b"\x04\0";
    5 b"\x02\x00\x05ls *|" => b"\x0A\0";
    4 b"\x02\x00\x04ls ~" => b"\x0B\0";
    3 b"\x02\x00\x03a=~" => b"\x0B\0";
    4 b"\x02\x00\x04'x'~" => b"\0\0\0\x01\0\x01\0\x02x~";
    5 b"\x02\x00\x05ls \xFF\xFE" => b"\0\0\0\x01\0\x02\0\x02ls\0\x02\xFF\xFE";
    3 b"\x02\x00\x03a\x00b" => b"\0\0\0\x01\0\x01\0\x03a\x00b";
    0 b"\x02\x00\x00" => b"\0\0\0\0";
    11 b"\x02\x00\x0B2>/dev/null" => b"\0\0\0\0";
}

/// Section 6.4: opcode `0x03` body, response payload.
pub static PIPELINE: &[(&[u8], &[u8])] = &[
    // classes [READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE]
    (b"\x03\x00\x05a|b|c\x00\x00\x03\x00\x02\x01", b"\x01\x02\x00\x00\x00\x00\x02"),
    // classes [UNKNOWN, WRITE_REVERSIBLE, SECRET]
    (b"\x03\x00\x05a|b|c\x00\x00\x03\x04\x01\x05", b"\x00\x03\x01\x00\x00\x00\x02"),
];

/// `got[..n]` is the status `OK` followed by `payload`.
pub fn is_ok(got: &[u8], n: usize, payload: &[u8]) -> bool {
    let mut same = n == 1 + payload.len() && got[0] == 0;
    let mut i = 0;
    while same && i < payload.len() {
        same = got[1 + i] == payload[i];
        i += 1;
    }
    same
}
