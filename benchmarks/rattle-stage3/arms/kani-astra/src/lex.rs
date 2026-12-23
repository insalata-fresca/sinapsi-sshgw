use super::set;
// Reserve length fields, fill them at token and stage boundaries.
pub(super) fn scan(c: &[u8], emit: bool, wire: &mut [u8]) -> (usize, usize) {
    wire[..3].copy_from_slice(&[0; 3]);
    let mut stage = 5;
    let mut token = 7;
    let mut used = 0;
    let mut stages = 0;
    let mut words = 0;
    let mut total = 0;
    let mut active = false;
    let mut descriptor = true;
    let mut quote = 0;
    // Destination states: 1 whitespace, 2..10 literal, 11 boundary, 12 fd digits.
    let mut dest = 0usize;
    let mut failure = 6;
    let mut expansion = false;
    let mut i = 0;
    macro_rules! fail {
        ($code:expr,$detail:expr) => {{
            wire[1] = $code;
            wire[2] = $detail;
            return (3, 0);
        }};
    }
    while i <= c.len() {
        let eof = i == c.len();
        let b = if eof { 32 } else { c[i] };
        if dest != 0 {
            if (dest == 1 && !eof && matches!(b, 32 | 9)) || (dest == 12 && b.is_ascii_digit()) {
                i += 1;
                continue;
            }
            if dest == 1 {
                dest = 2
            }
            if dest <= 10 {
                if b != b"/dev/null"[dest - 2] {
                    fail!(failure, 0)
                }
                i += 1;
                dest += 1;
                continue;
            }
            if !matches!(b, 32 | 9 | 124) {
                fail!(failure, 0)
            }
            dest = 0;
        }
        if eof && quote != 0 {
            fail!(9, 0)
        }
        if quote != 0 {
            if b == quote {
                quote = 0;
                i += 1;
                continue;
            }
            if quote == 34 {
                if b == 92 && i + 1 < c.len() {
                    if c[i + 1] == 34 {
                        fail!(1, 0)
                    }
                    if c[i + 1] == 92 {
                        i += 1
                    }
                }
                if b == 36 || b == 96 {
                    fail!(2, b)
                }
            }
        } else {
            match b {
                34 | 39 => {
                    active = true;
                    descriptor = false;
                    quote = b;
                    i += 1;
                    continue;
                }
                62 => {
                    if !descriptor {
                        fail!(6, 0)
                    }
                    active = false;
                    used = 0;
                    failure = 6;
                    i += 1;
                    if i < c.len() && c[i] == 38 {
                        i += 1;
                        if i >= c.len() || !c[i].is_ascii_digit() {
                            fail!(6, 0)
                        }
                        dest = 12;
                    } else {
                        if i < c.len() && c[i] == 62 {
                            i += 1
                        }
                        dest = 1;
                    }
                    continue;
                }
                38 | 9 | 32 | 124 => {
                    if b == 38 {
                        if i + 1 >= c.len() || c[i + 1] != 62 {
                            fail!(3, 0)
                        }
                        i += 2;
                        if i < c.len() && c[i] == 62 {
                            i += 1
                        }
                        failure = 3;
                        dest = 1;
                    } else {
                        i += 1
                    }
                    if active {
                        if emit {
                            set(wire, token, used);
                            token += 2 + used;
                        }
                        words += 1;
                        total += 1;
                        active = false;
                        used = 0;
                        descriptor = true;
                    }
                    if b == 124 || eof {
                        if words == 0 {
                            if !eof {
                                fail!(5, 0)
                            }
                            if stages != 0 {
                                fail!(10, 0)
                            }
                        } else {
                            if emit {
                                set(wire, stage, words);
                                stage = token;
                                token += 2;
                            }
                            stages += 1;
                            words = 0;
                        }
                    }
                    continue;
                }
                59 => fail!(4, 0),
                35 if !active => fail!(7, 0),
                60 | 40 | 41 | 123 | 125 | 96 | 36 | 92 | 10 | 13 => fail!(8, b),
                42 | 63 | 91 => expansion = true,
                126 if !active || c[i - 1] == 61 => expansion = true,
                _ => {}
            }
        }
        descriptor &= b.is_ascii_digit();
        active = true;
        if emit {
            wire[token + 2 + used] = b;
            used += 1
        }
        i += 1;
    }
    if expansion {
        fail!(11, 0)
    }
    if stages > 64 || total > 512 {
        wire[0] = 3;
        return (1, stages);
    }
    set(wire, 3, stages);
    (stage, stages)
}
