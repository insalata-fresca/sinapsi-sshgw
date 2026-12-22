#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[repr(u8)]
pub enum LexCode {
    Lexed = 0x00,
    EscapedDquote = 0x01,
    DquoteExpansion = 0x02,
    Ampersand = 0x03,
    Semicolon = 0x04,
    EmptyStage = 0x05,
    Redirect = 0x06,
    Comment = 0x07,
    Control = 0x08,
    UnterminatedQuote = 0x09,
    EmptyFinalStage = 0x0A,
    PathExpansion = 0x0B,
    LexControlChar = 0x0C,
}

/// D3: Forbidden embedded control bytes (`0x00..=0x08`, `0x0B..=0x0C`, `0x0E..=0x1F`, `0x7F`).
#[inline]
pub fn is_forbidden_control_byte(b: u8) -> bool {
    matches!(b, 0x00..=0x08 | 0x0B..=0x0C | 0x0E..=0x1F | 0x7F)
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct LexError {
    pub code: LexCode,
    pub detail: u8,
}

#[inline]
fn is_bound(c: &[u8], j: usize) -> bool {
    j == c.len() || matches!(c[j], b' ' | b'\t' | b'|')
}

/// Section 6.1 `REDIR(c, s, allowFD)` where `c[s] == b'>'`.
fn parse_redir(c: &[u8], s: usize, allow_fd: bool) -> Option<usize> {
    let n = c.len();
    let mut i = s + 1;
    if i < n && c[i] == b'&' {
        if !allow_fd {
            return None;
        }
        let mut j = i + 1;
        while j < n && c[j].is_ascii_digit() {
            j += 1;
        }
        if j > i + 1 && is_bound(c, j) {
            return Some(j);
        } else {
            return None;
        }
    }
    if i < n && c[i] == b'>' {
        i += 1;
    }
    while i < n && (c[i] == b' ' || c[i] == b'\t') {
        i += 1;
    }
    if n - i < 9 || &c[i..i + 9] != b"/dev/null" {
        return None;
    }
    if is_bound(c, i + 9) {
        Some(i + 9)
    } else {
        None
    }
}

/// Section 6.1 `LEX(c[0..n))`.
pub fn lex_command(c: &[u8]) -> Result<Vec<Vec<Vec<u8>>>, LexError> {
    let n = c.len();
    let mut segs: Vec<Vec<Vec<u8>>> = Vec::new();
    let mut seg: Vec<Vec<u8>> = Vec::new();
    let mut tok: Vec<u8> = Vec::new();
    let mut in_tok = false;
    let mut quoted = false;
    let mut q: Option<u8> = None;
    let mut expand = false;
    let mut i = 0usize;

    let end_tok =
        |seg: &mut Vec<Vec<u8>>, tok: &mut Vec<u8>, in_tok: &mut bool, quoted: &mut bool| {
            if *in_tok {
                seg.push(std::mem::take(tok));
                *in_tok = false;
                *quoted = false;
            }
        };

    while i < n {
        let b = c[i];
        if is_forbidden_control_byte(b) {
            return Err(LexError {
                code: LexCode::LexControlChar,
                detail: b,
            });
        }
        if let Some(qb) = q {
            if qb == b'"' && b == b'\\' && i + 1 < n {
                if c[i + 1] == b'"' {
                    return Err(LexError {
                        code: LexCode::EscapedDquote,
                        detail: 0,
                    });
                }
                if c[i + 1] == b'\\' {
                    i += 1;
                }
            }
            if b == qb {
                q = None;
                i += 1;
                continue;
            }
            if qb == b'"' && (b == b'$' || b == b'`') {
                return Err(LexError {
                    code: LexCode::DquoteExpansion,
                    detail: b,
                });
            }
            tok.push(b);
            in_tok = true;
            i += 1;
            continue;
        }

        if b == b'\'' || b == b'"' {
            q = Some(b);
            in_tok = true;
            quoted = true;
        } else if b == b' ' || b == b'\t' {
            end_tok(&mut seg, &mut tok, &mut in_tok, &mut quoted);
        } else if b == b'&' {
            if i + 1 < n && c[i + 1] == b'>' {
                if let Some(j) = parse_redir(c, i + 1, false) {
                    end_tok(&mut seg, &mut tok, &mut in_tok, &mut quoted);
                    i = j;
                    continue;
                }
            }
            return Err(LexError {
                code: LexCode::Ampersand,
                detail: 0,
            });
        } else if b == b';' {
            return Err(LexError {
                code: LexCode::Semicolon,
                detail: 0,
            });
        } else if b == b'|' {
            end_tok(&mut seg, &mut tok, &mut in_tok, &mut quoted);
            if seg.is_empty() {
                return Err(LexError {
                    code: LexCode::EmptyStage,
                    detail: 0,
                });
            }
            segs.push(std::mem::take(&mut seg));
        } else if b == b'>' {
            if quoted || tok.iter().any(|&tb| !tb.is_ascii_digit()) {
                return Err(LexError {
                    code: LexCode::Redirect,
                    detail: 0,
                });
            }
            let Some(j) = parse_redir(c, i, true) else {
                return Err(LexError {
                    code: LexCode::Redirect,
                    detail: 0,
                });
            };
            tok.clear();
            in_tok = false;
            i = j;
            continue;
        } else if b == b'#' {
            if !in_tok {
                return Err(LexError {
                    code: LexCode::Comment,
                    detail: 0,
                });
            }
            tok.push(b);
        } else if matches!(
            b,
            b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r'
        ) {
            return Err(LexError {
                code: LexCode::Control,
                detail: b,
            });
        } else {
            if matches!(b, b'*' | b'?' | b'[')
                || (b == b'~' && (!in_tok || (i > 0 && c[i - 1] == b'=')))
            {
                expand = true;
            }
            tok.push(b);
            in_tok = true;
        }
        i += 1;
    }

    if q.is_some() {
        return Err(LexError {
            code: LexCode::UnterminatedQuote,
            detail: 0,
        });
    }
    end_tok(&mut seg, &mut tok, &mut in_tok, &mut quoted);
    if !seg.is_empty() {
        segs.push(seg);
    } else if !segs.is_empty() {
        return Err(LexError {
            code: LexCode::EmptyFinalStage,
            detail: 0,
        });
    }
    if expand {
        return Err(LexError {
            code: LexCode::PathExpansion,
            detail: 0,
        });
    }
    Ok(segs)
}

/// Helper to count total tokens across all segments.
pub fn total_tokens(segs: &[Vec<Vec<u8>>]) -> usize {
    segs.iter().map(|s| s.len()).sum()
}
