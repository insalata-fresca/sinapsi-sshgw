//! Command lexer (section 6.1) as a one-pass automaton that writes the
//! encoded segment list while it reads.

pub const ESCAPED_DQUOTE: u8 = 0x01;
pub const DQUOTE_EXPANSION: u8 = 0x02;
pub const AMPERSAND: u8 = 0x03;
pub const SEMICOLON: u8 = 0x04;
pub const EMPTY_STAGE: u8 = 0x05;
pub const REDIRECT: u8 = 0x06;
pub const COMMENT: u8 = 0x07;
pub const CONTROL: u8 = 0x08;
pub const UNTERMINATED_QUOTE: u8 = 0x09;
pub const EMPTY_FINAL_STAGE: u8 = 0x0A;
pub const PATH_EXPANSION: u8 = 0x0B;

const NULL_DEVICE: [u8; 9] = *b"/dev/null";

/// Counters and positions are `u16`: a command has at most 24,576 bytes, so
/// the encoding ends below 65,536.
pub struct Lexed {
    pub code: u8,
    pub detail: u8,
    pub segments: u16,
    pub tokens: u16,
    /// End of the encoded segments in the output buffer.
    pub end: u16,
}

#[derive(Clone, Copy, PartialEq)]
enum State {
    Plain,
    Single,
    Double,
    /// Second byte of `\\` inside double quotes, already emitted.
    Escaped,
    /// Right after `>`.
    Angle,
    /// Between the operator and the device path.
    Gap,
    /// Inside `/dev/null`.
    Device,
    /// After `>&`, before any digit.
    Descriptor,
    /// After `>&` and at least one digit.
    Digits,
    /// After a whole `/dev/null`.
    Boundary,
}

/// Encoder for `list(list(bytes))` without the outer count.
struct Writer<'a> {
    out: &'a mut [u8],
    /// Header of the open segment.
    seg: u16,
    /// Header of the open (or next) token; its bytes start two bytes later.
    tok: u16,
    /// Bytes in the open token.
    len: u16,
    in_seg: u16,
    segments: u16,
    tokens: u16,
}

impl Writer<'_> {
    fn put16(&mut self, at: u16, v: u16) {
        self.out[at as usize] = (v >> 8) as u8;
        self.out[at as usize + 1] = v as u8;
    }

    fn byte(&mut self, b: u8) {
        self.out[(self.tok + 2 + self.len) as usize] = b;
        self.len += 1;
    }

    fn end_token(&mut self) {
        self.put16(self.tok, self.len);
        self.tok += 2 + self.len;
        self.len = 0;
        self.in_seg += 1;
        self.tokens += 1;
    }

    fn end_segment(&mut self) {
        self.put16(self.seg, self.in_seg);
        self.seg = self.tok;
        self.tok += 2;
        self.in_seg = 0;
        self.segments += 1;
    }
}

/// Lexes `c`. On success the encoded segments are in `out[start..end]`. At
/// most `5 * c.len() / 2 + 4` bytes behind `start` are written. The first error
/// stops all further work but not the loop: a loop with one exit is far cheaper
/// to verify.
pub fn lex(c: &[u8], out: &mut [u8], start: u16) -> Lexed {
    let mut w = Writer { out, seg: start, tok: start + 2, len: 0, in_seg: 0, segments: 0, tokens: 0 };
    let mut code = 0u8;
    let mut detail = 0u8;
    let mut state = State::Plain;
    let mut open = false; // inside a token
    let mut digits = true; // the open token is unquoted and all digits
    let mut expand = false;
    let mut refusal = REDIRECT; // code if the pending redirection is refused
    let mut matched = 0; // bytes of NULL_DEVICE read
    let mut before = 0u8; // previous byte
    let mut i = 0;
    while i < c.len() {
        let b = c[i];
        let next = if i + 1 < c.len() { c[i + 1] } else { 0 }; // 0 has no meaning in the syntax
        let mut plain = false; // read `b` outside quotes and redirections
        let mut emit = false; // append `b` to the token
        let mut end = false; // `b` ends the token
        if code == 0 {
            match state {
                State::Plain => plain = true,
                State::Single => {
                    if b == b'\'' {
                        state = State::Plain;
                    } else {
                        emit = true;
                    }
                }
                State::Double => {
                    if b == b'"' {
                        state = State::Plain;
                    } else if b == b'$' || b == b'`' {
                        code = DQUOTE_EXPANSION;
                        detail = b;
                    } else if b == b'\\' && next == b'"' {
                        code = ESCAPED_DQUOTE;
                    } else {
                        emit = true;
                        if b == b'\\' && next == b'\\' {
                            state = State::Escaped;
                        }
                    }
                }
                State::Escaped => state = State::Double,
                State::Angle | State::Gap => {
                    if b == b' ' || b == b'\t' || (b == b'>' && state == State::Angle) {
                        state = State::Gap;
                    } else if b == b'/' {
                        state = State::Device;
                        matched = 1;
                    } else if b == b'&' && state == State::Angle && refusal == REDIRECT {
                        state = State::Descriptor;
                    } else {
                        code = refusal;
                    }
                }
                State::Device => {
                    if matched < NULL_DEVICE.len() && b == NULL_DEVICE[matched] {
                        matched += 1;
                        if matched == NULL_DEVICE.len() {
                            state = State::Boundary;
                        }
                    } else {
                        code = refusal;
                    }
                }
                State::Descriptor | State::Digits | State::Boundary => {
                    if b >= b'0' && b <= b'9' && state != State::Boundary {
                        state = State::Digits;
                    } else if state != State::Descriptor && (b == b' ' || b == b'\t' || b == b'|') {
                        state = State::Plain;
                        plain = true;
                    } else {
                        code = refusal;
                    }
                }
            }
        }
        if plain {
            match b {
                b' ' | b'\t' | b'|' => end = true,
                b'&' => {
                    if next == b'>' {
                        end = true;
                        refusal = AMPERSAND;
                    } else {
                        code = AMPERSAND;
                    }
                }
                b'\'' | b'"' => {
                    state = if b == b'"' { State::Double } else { State::Single };
                    open = true;
                    digits = false;
                }
                b'>' => {
                    if digits {
                        if before != b'&' {
                            refusal = REDIRECT;
                        }
                        w.len = 0; // descriptor digits are dropped
                        open = false;
                        state = State::Angle;
                    } else {
                        code = REDIRECT;
                    }
                }
                b';' => code = SEMICOLON,
                b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r' => {
                    code = CONTROL;
                    detail = b;
                }
                _ => {
                    if b == b'#' && !open {
                        code = COMMENT;
                    } else {
                        emit = true;
                        expand = expand || matches!(b, b'*' | b'?' | b'[') || (b == b'~' && (!open || before == b'='));
                    }
                }
            }
        }
        if end {
            if open {
                w.end_token();
            }
            open = false;
            digits = true;
            if b == b'|' {
                if w.in_seg == 0 {
                    code = EMPTY_STAGE;
                } else {
                    w.end_segment();
                }
            }
        }
        if emit {
            w.byte(b);
            open = true;
            digits = digits && b >= b'0' && b <= b'9';
        }
        before = b;
        i += 1;
    }
    if code == 0 {
        code = match state {
            State::Plain | State::Digits | State::Boundary => 0,
            State::Single | State::Double | State::Escaped => UNTERMINATED_QUOTE,
            _ => refusal,
        };
    }
    if code == 0 {
        if open {
            w.end_token();
        }
        if w.in_seg > 0 {
            w.end_segment();
        } else if w.segments > 0 {
            code = EMPTY_FINAL_STAGE;
        }
        if code == 0 && expand {
            code = PATH_EXPANSION;
        }
    }
    if code == 0 {
        Lexed { code, detail, segments: w.segments, tokens: w.tokens, end: w.seg }
    } else {
        Lexed { code, detail, segments: 0, tokens: 0, end: 0 }
    }
}
