//! Read-surface command lexer (section 6.1). Works on bytes throughout.

pub type Token = Vec<u8>;
/// One pipeline stage; never empty in a successful result.
pub type Segment = Vec<Token>;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum LexError {
    EscapedDquote,
    /// Carries `$` or a backquote.
    DquoteExpansion(u8),
    Ampersand,
    Semicolon,
    EmptyStage,
    Redirect,
    Comment,
    /// Carries the offending byte.
    Control(u8),
    UnterminatedQuote,
    EmptyFinalStage,
    PathExpansion,
    /// A control byte that no quoting admits. Carries the byte.
    ControlChar(u8),
}

impl LexError {
    pub fn code(self) -> u8 {
        match self {
            LexError::EscapedDquote => 0x01,
            LexError::DquoteExpansion(_) => 0x02,
            LexError::Ampersand => 0x03,
            LexError::Semicolon => 0x04,
            LexError::EmptyStage => 0x05,
            LexError::Redirect => 0x06,
            LexError::Comment => 0x07,
            LexError::Control(_) => 0x08,
            LexError::UnterminatedQuote => 0x09,
            LexError::EmptyFinalStage => 0x0A,
            LexError::PathExpansion => 0x0B,
            LexError::ControlChar(_) => 0x0C,
        }
    }

    pub fn detail(self) -> u8 {
        match self {
            LexError::DquoteExpansion(b) | LexError::Control(b) | LexError::ControlChar(b) => b,
            _ => 0x00,
        }
    }
}

/// The segment being built and its current token.
#[derive(Default)]
struct Stage {
    seg: Segment,
    tok: Token,
    /// A token has started; it may still be empty, as in `''`.
    in_tok: bool,
    /// Some part of the current token was quoted.
    quoted: bool,
}

impl Stage {
    fn push(&mut self, b: u8) {
        self.tok.push(b);
        self.in_tok = true;
    }

    fn end_token(&mut self) {
        if self.in_tok {
            self.seg.push(std::mem::take(&mut self.tok));
        }
        self.in_tok = false;
        self.quoted = false;
    }
}

/// `LEX(c)`: the pipeline segments, or the first error in precedence order.
pub fn lex(c: &[u8]) -> Result<Vec<Segment>, LexError> {
    let mut segs = Vec::new();
    let mut st = Stage::default();
    let mut quote = None;
    let mut expand = false;
    let mut i = 0;

    while let Some(&b) = c.get(i) {
        if is_forbidden(b) {
            return Err(LexError::ControlChar(b));
        }
        let next = c.get(i + 1).copied();

        if let Some(q) = quote {
            if b == q {
                quote = None;
            } else if q == b'"' && b == b'\\' && next == Some(b'"') {
                return Err(LexError::EscapedDquote);
            } else if q == b'"' && (b == b'$' || b == b'`') {
                return Err(LexError::DquoteExpansion(b));
            } else {
                st.push(b);
                if q == b'"' && b == b'\\' && next == Some(b'\\') {
                    i += 1; // the pair yields one backslash
                }
            }
            i += 1;
            continue;
        }

        match b {
            b'\'' | b'"' => {
                quote = Some(b);
                st.in_tok = true;
                st.quoted = true;
            }
            b' ' | b'\t' => st.end_token(),
            b'&' => {
                if next != Some(b'>') {
                    return Err(LexError::Ampersand);
                }
                i = redirect(c, i + 1, false).ok_or(LexError::Ampersand)?;
                st.end_token();
                continue;
            }
            b';' => return Err(LexError::Semicolon),
            b'|' => {
                st.end_token();
                if st.seg.is_empty() {
                    return Err(LexError::EmptyStage);
                }
                segs.push(std::mem::take(&mut st.seg));
            }
            b'>' => {
                if st.quoted || !st.tok.iter().all(u8::is_ascii_digit) {
                    return Err(LexError::Redirect);
                }
                i = redirect(c, i, true).ok_or(LexError::Redirect)?;
                // The descriptor digits are dropped, not tokenized.
                st.tok.clear();
                st.in_tok = false;
                continue;
            }
            b'#' if !st.in_tok => return Err(LexError::Comment),
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r' => {
                return Err(LexError::Control(b));
            }
            _ => {
                let after_equals = i > 0 && c[i - 1] == b'=';
                expand |= matches!(b, b'*' | b'?' | b'[')
                    || (b == b'~' && (!st.in_tok || after_equals));
                st.push(b);
            }
        }
        i += 1;
    }

    if quote.is_some() {
        return Err(LexError::UnterminatedQuote);
    }
    st.end_token();
    if !st.seg.is_empty() {
        segs.push(st.seg);
    } else if !segs.is_empty() {
        return Err(LexError::EmptyFinalStage);
    }
    if expand {
        return Err(LexError::PathExpansion);
    }
    Ok(segs)
}

/// Control bytes rejected in every quote mode. TAB, LF and CR are not among
/// them: they keep their own meaning outside quotes and are data inside.
fn is_forbidden(b: u8) -> bool {
    matches!(b, 0x00..=0x08 | 0x0B..=0x0C | 0x0E..=0x1F | 0x7F)
}

/// `REDIR(c, s, allowFD)` with `c[s] == '>'`: the index just past an accepted
/// redirect to a descriptor or to `/dev/null`, or `None`.
fn redirect(c: &[u8], s: usize, allow_fd: bool) -> Option<usize> {
    let mut i = s + 1;
    if c.get(i) == Some(&b'&') {
        let digits = count_while(c, i + 1, |b| b.is_ascii_digit());
        let end = i + 1 + digits;
        return (allow_fd && digits > 0 && is_boundary(c, end)).then_some(end);
    }
    if c.get(i) == Some(&b'>') {
        i += 1;
    }
    i += count_while(c, i, |b| b == b' ' || b == b'\t');
    const NULL: &[u8] = b"/dev/null";
    let end = i + NULL.len();
    (c.get(i..end) == Some(NULL) && is_boundary(c, end)).then_some(end)
}

fn count_while(c: &[u8], from: usize, ok: impl Fn(u8) -> bool) -> usize {
    c.iter().skip(from).take_while(|&&b| ok(b)).count()
}

fn is_boundary(c: &[u8], j: usize) -> bool {
    matches!(c.get(j), None | Some(b' ' | b'\t' | b'|'))
}
