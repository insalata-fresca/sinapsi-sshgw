// RFC 3629 byte grammar. The special second-byte ranges exclude overlong,
// surrogate and out-of-plane encodings. White space is compared in UTF-8.
pub const fn text(s: &[u8]) -> (bool, bool) {
    let mut only = true;
    let mut i = 0;
    while i < s.len() {
        let x = s[i];
        let (n, lo, hi) = match x {
            0..=127 => (1, 0, 0),
            0xc2..=0xdf => (2, 128, 191),
            0xe0 => (3, 160, 191),
            0xed => (3, 128, 159),
            0xe1..=0xef => (3, 128, 191),
            0xf0 => (4, 144, 191),
            0xf1..=0xf3 => (4, 128, 191),
            0xf4 => (4, 128, 143),
            _ => return (false, false),
        };
        if i + n > s.len() {
            return (false, false);
        }
        let y = if n >= 2 { s[i + 1] } else { 0 };
        let z = if n >= 3 { s[i + 2] } else { 0 };
        if y < lo || y > hi || (n >= 3 && z >> 6 != 2) || (n == 4 && s[i + 3] >> 6 != 2) {
            return (false, false);
        }
        only &= matches!(
            (x, y, z),
            (9..=13 | 32, 0, 0)
                | (194, 133 | 160, 0)
                | (225, 154, 128)
                | (226, 128, 128..=138 | 168 | 169 | 175)
                | (226, 129, 159)
                | (227, 128, 128)
        );
        i += n;
    }
    (true, only)
}

const fn boundary(c: &[u8], k: usize) -> bool {
    k == c.len() || matches!(c[k], 9 | 32 | 124)
}
const fn redirection<const N: usize>(c: &[u8], pos: usize, fd: bool) -> Option<usize> {
    let mut j = pos + 1;
    if j < c.len() && c[j] == 38 {
        if !fd {
            return None;
        }
        j += 1;
        let first = j;
        while j < c.len() && matches!(c[j], 48..=57) {
            j += 1
        }
        if j == first {
            return None;
        }
    } else {
        if N <= 10 || j + 9 > c.len() {
            return None;
        }
        if c[j] == 62 {
            j += 1
        }
        while j < c.len() && matches!(c[j], 9 | 32) {
            j += 1
        }
        if j + 9 > c.len() {
            return None;
        }
        let mut a = 0;
        while a < 9 {
            if c[j + a] != b"/dev/null"[a] {
                return None;
            }
            a += 1;
        }
        j += 9;
    }
    if boundary(c, j) {
        Some(j)
    } else {
        None
    }
}
// Token k is data[end[k]..end[k+1]]. cut[k] marks the last word of a stage.
pub struct Lex<const N: usize> {
    pub code: u8,
    pub detail: u8,
    pub segments: usize,
    pub tokens: usize,
    pub data: [u8; N],
    pub end: [usize; N],
    pub cut: [bool; N],
}
pub const fn lexer<const N: usize>(c: &[u8]) -> Lex<N> {
    let mut r = Lex {
        code: 0,
        detail: 0,
        segments: 0,
        tokens: 0,
        data: [0; N],
        end: [0; N],
        cut: [false; N],
    };
    let mut write = 0;
    let mut in_token = false;
    let mut quoted = false;
    let mut non_digit = false;
    let mut q = 0;
    let mut expand = false;
    let mut i = 0;
    let mut previous = 0;
    macro_rules! err {
        ($e:expr,$d:expr) => {{
            r.code = $e;
            r.detail = $d;
            return r;
        }};
    }
    macro_rules! finish {
        () => {
            if in_token {
                r.tokens += 1;
                r.end[r.tokens] = write;
                in_token = false;
                quoted = false;
                non_digit = false;
            }
        };
    }
    while i < c.len() {
        let b = c[i];
        i += 1;
        if q != 0 {
            if q == 34 && b == 92 && i < c.len() {
                match c[i] {
                    34 => err!(1, 0),
                    92 => i += 1,
                    _ => {}
                }
            }
            if b == q {
                q = 0;
                continue;
            }
            if q == 34 && (b == 36 || b == 96) {
                err!(2, b)
            }
        } else if b == 34 || b == 39 {
            q = b;
            in_token = true;
            quoted = true;
            continue;
        } else if b == 9 || b == 32 {
            finish!();
            continue;
        } else if b == 38 {
            if i < c.len() && c[i] == 62 {
                if let Some(j) = redirection::<N>(c, i, false) {
                    finish!();
                    i = j;
                    continue;
                }
            }
            err!(3, 0)
        } else if b == 59 {
            err!(4, 0)
        } else if b == 124 {
            finish!();
            if r.tokens == previous {
                err!(5, 0)
            }
            previous = r.tokens;
            r.cut[previous - 1] = true;
            r.segments += 1;
            continue;
        } else if b == 62 {
            if quoted || non_digit {
                err!(6, 0)
            }
            let Some(j) = redirection::<N>(c, i - 1, true) else {
                err!(6, 0)
            };
            i = j;
            write = r.end[r.tokens];
            in_token = false;
            continue;
        } else if b == 35 {
            if !in_token {
                err!(7, 0)
            }
        } else if matches!(
            b,
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | 10 | 13
        ) {
            err!(8, b)
        } else if matches!(b, b'*' | b'?' | b'[') || (b == 126 && (!in_token || c[i - 2] == 61)) {
            expand = true
        }
        r.data[write] = b;
        write += 1;
        in_token = true;
        non_digit |= !matches!(b, 48..=57);
    }
    if q != 0 {
        err!(9, 0)
    }
    if in_token {
        r.tokens += 1;
        r.end[r.tokens] = write
    }
    if r.tokens > previous {
        r.cut[r.tokens - 1] = true;
        r.segments += 1
    } else if r.segments > 0 {
        err!(10, 0)
    }
    if expand {
        err!(11, 0)
    }
    r
}
