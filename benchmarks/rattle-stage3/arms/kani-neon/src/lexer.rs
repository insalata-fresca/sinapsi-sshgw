pub const LEX_OK: u8 = 0x00;
pub const LEX_ESCAPED_DQUOTE: u8 = 0x01;
pub const LEX_DQUOTE_EXPANSION: u8 = 0x02;
pub const LEX_AMPERSAND: u8 = 0x03;
pub const LEX_SEMICOLON: u8 = 0x04;
pub const LEX_EMPTY_STAGE: u8 = 0x05;
pub const LEX_REDIRECT: u8 = 0x06;
pub const LEX_COMMENT: u8 = 0x07;
pub const LEX_CONTROL: u8 = 0x08;
pub const LEX_UNTERMINATED_QUOTE: u8 = 0x09;
pub const LEX_EMPTY_FINAL_STAGE: u8 = 0x0A;
pub const LEX_PATH_EXPANSION: u8 = 0x0B;

pub const MAX_SEGS: usize = 64;
pub const MAX_TOKS: usize = 512;

pub struct LexedOutput {
    pub seg_count: usize,
    pub total_tok_count: usize,
    pub limit_exceeded: bool,
    pub seg_tok_counts: Vec<usize>,
    pub tok_spans: Vec<(usize, usize)>,
    pub tok_buf: Vec<u8>,
}

pub enum LexOutcome {
    Lexed(LexedOutput),
    Error { code: u8, detail: u8 },
}

pub enum LexCountsOutcome {
    Lexed {
        seg_count: usize,
        total_tok_count: usize,
        limit_exceeded: bool,
    },
    Error {
        code: u8,
        detail: u8,
    },
}

// Flat u8 redirect FSM states:
// 0 = None
// 1 = AfterAmp
// 2 = AfterGt (from `>`)
// 3 = AfterAmpGt (from `&>`)
// 4 = FdNeedDigit
// 5 = FdDigits
// 6 = SkipWs (from `>`)
// 7 = AmpSkipWs (from `&>`)
// 11..=18 = DevNull(matched = state - 10) from `>`
// 19 = DevNullBound from `>`
// 21..=28 = DevNull(matched = state - 20) from `&>`
// 29 = DevNullBound from `&>`
const R_NONE: u8 = 0;
const R_AFTER_AMP: u8 = 1;
const R_AFTER_GT: u8 = 2;
const R_AFTER_AMP_GT: u8 = 3;
const R_FD_NEED: u8 = 4;
const R_FD_DIGITS: u8 = 5;
const R_SKIP_WS: u8 = 6;
const R_AMP_SKIP_WS: u8 = 7;
const R_DEVNULL_BASE: u8 = 10;
const R_DEVNULL_BOUND: u8 = 19;
const R_AMP_DEVNULL_BASE: u8 = 20;
const R_AMP_DEVNULL_BOUND: u8 = 29;

fn dev_null_byte(idx: u8) -> u8 {
    match idx {
        1 => b'd',
        2 => b'e',
        3 => b'v',
        4 => b'/',
        5 => b'n',
        6 => b'u',
        7 => b'l',
        _ => b'l',
    }
}

fn is_control_byte(b: u8) -> bool {
    matches!(
        b,
        b'<' | b'(' | b')' | b'{' | b'}' | b'`' | b'$' | b'\\' | b'\n' | b'\r'
    )
}

/// Core single-pass, constant-stride (+1) lexer state machine per Section 6.1.
/// Zero nested loops and zero early returns inside the loop.
fn lex_core<const COLLECT: bool>(c: &[u8]) -> LexOutcome {
    let n = c.len();
    let max_segs_alloc = if COLLECT { (n / 2 + 1).min(MAX_SEGS) } else { 0 };
    let max_toks_alloc = if COLLECT { (n / 2 + 1).min(MAX_TOKS) } else { 0 };

    let mut seg_tok_counts = if COLLECT {
        vec![0usize; max_segs_alloc]
    } else {
        Vec::new()
    };
    let mut tok_spans = if COLLECT {
        vec![(0usize, 0usize); max_toks_alloc]
    } else {
        Vec::new()
    };
    let mut tok_buf = if COLLECT { vec![0u8; n] } else { Vec::new() };
    let mut tok_buf_len = 0usize;
    let mut cur_tok_start = 0usize;

    let mut seg_count = 0usize;
    let mut cur_seg_tok_count = 0usize;
    let mut total_tok_count = 0usize;
    let mut limit_exceeded = false;

    let mut in_tok = false;
    let mut quoted = false;
    let mut cur_tok_has_non_digit = false;
    let mut q: u8 = 0;
    let mut dquote_bs = false;
    let mut expand = false;
    let mut prev_was_eq = false;
    let mut redir: u8 = R_NONE;

    let mut err_code: u8 = 0;
    let mut err_detail: u8 = 0;

    let mut i = 0usize;
    while i < n {
        let b = c[i];
        let this_is_eq = b == b'=';

        let mut do_end_tok = false;
        let mut do_end_seg = false;
        let mut emit_bs = false;
        let mut emit_b = false;
        let mut emitted_byte = b;

        if redir != R_NONE {
            if redir == R_AFTER_AMP {
                if b == b'>' {
                    redir = R_AFTER_AMP_GT;
                } else {
                    err_code = LEX_AMPERSAND;
                    break;
                }
            } else if redir == R_AFTER_GT || redir == R_AFTER_AMP_GT {
                let from_amp = redir == R_AFTER_AMP_GT;
                if b == b'&' {
                    if from_amp {
                        err_code = LEX_AMPERSAND;
                        break;
                    }
                    redir = R_FD_NEED;
                } else if b == b'>' || b == b' ' || b == b'\t' {
                    redir = if from_amp { R_AMP_SKIP_WS } else { R_SKIP_WS };
                } else if b == b'/' {
                    redir = if from_amp {
                        R_AMP_DEVNULL_BASE + 1
                    } else {
                        R_DEVNULL_BASE + 1
                    };
                } else {
                    err_code = if from_amp { LEX_AMPERSAND } else { LEX_REDIRECT };
                    break;
                }
            } else if redir == R_FD_NEED {
                if b.is_ascii_digit() {
                    redir = R_FD_DIGITS;
                } else {
                    err_code = LEX_REDIRECT;
                    break;
                }
            } else if redir == R_FD_DIGITS {
                if b.is_ascii_digit() {
                    // continue digits
                } else if b == b' ' || b == b'\t' {
                    redir = R_NONE;
                } else if b == b'|' {
                    redir = R_NONE;
                    do_end_seg = true;
                } else {
                    err_code = LEX_REDIRECT;
                    break;
                }
            } else if redir == R_SKIP_WS || redir == R_AMP_SKIP_WS {
                let from_amp = redir == R_AMP_SKIP_WS;
                if b == b' ' || b == b'\t' {
                    // skip ws
                } else if b == b'/' {
                    redir = if from_amp {
                        R_AMP_DEVNULL_BASE + 1
                    } else {
                        R_DEVNULL_BASE + 1
                    };
                } else {
                    err_code = if from_amp { LEX_AMPERSAND } else { LEX_REDIRECT };
                    break;
                }
            } else if redir == R_DEVNULL_BOUND || redir == R_AMP_DEVNULL_BOUND {
                let from_amp = redir == R_AMP_DEVNULL_BOUND;
                if b == b' ' || b == b'\t' {
                    redir = R_NONE;
                } else if b == b'|' {
                    redir = R_NONE;
                    do_end_seg = true;
                } else {
                    err_code = if from_amp { LEX_AMPERSAND } else { LEX_REDIRECT };
                    break;
                }
            } else {
                // DevNull matching (11..=18 or 21..=28)
                let from_amp = redir >= R_AMP_DEVNULL_BASE;
                let matched = if from_amp {
                    redir - R_AMP_DEVNULL_BASE
                } else {
                    redir - R_DEVNULL_BASE
                };
                if b == dev_null_byte(matched) {
                    redir += 1;
                } else {
                    err_code = if from_amp { LEX_AMPERSAND } else { LEX_REDIRECT };
                    break;
                }
            }
        } else if q != 0 {
            let mut handled = false;
            if q == b'"' && dquote_bs {
                dquote_bs = false;
                if b == b'"' {
                    err_code = LEX_ESCAPED_DQUOTE;
                    break;
                }
                if b == b'\\' {
                    emit_b = true;
                    emitted_byte = b'\\';
                    cur_tok_has_non_digit = true;
                    in_tok = true;
                    handled = true;
                } else {
                    emit_bs = true;
                    cur_tok_has_non_digit = true;
                    in_tok = true;
                }
            }
            if !handled {
                if q == b'"' && b == b'\\' {
                    dquote_bs = true;
                } else if b == q {
                    q = 0;
                } else if q == b'"' && (b == b'$' || b == b'`') {
                    err_code = LEX_DQUOTE_EXPANSION;
                    err_detail = b;
                    break;
                } else {
                    emit_b = true;
                    if !b.is_ascii_digit() {
                        cur_tok_has_non_digit = true;
                    }
                    in_tok = true;
                }
            }
        } else if b == b'\'' || b == b'"' {
            q = b;
            in_tok = true;
            quoted = true;
        } else if b == b' ' || b == b'\t' {
            do_end_tok = true;
        } else if b == b'&' {
            do_end_tok = true;
            redir = R_AFTER_AMP;
        } else if b == b';' {
            err_code = LEX_SEMICOLON;
            break;
        } else if b == b'|' {
            do_end_tok = true;
            do_end_seg = true;
        } else if b == b'>' {
            if quoted || cur_tok_has_non_digit {
                err_code = LEX_REDIRECT;
                break;
            }
            tok_buf_len = cur_tok_start;
            cur_tok_has_non_digit = false;
            in_tok = false;
            redir = R_AFTER_GT;
        } else if b == b'#' {
            if !in_tok {
                err_code = LEX_COMMENT;
                break;
            }
            emit_b = true;
            cur_tok_has_non_digit = true;
        } else if is_control_byte(b) {
            err_code = LEX_CONTROL;
            err_detail = b;
            break;
        } else {
            if b == b'*'
                || b == b'?'
                || b == b'['
                || (b == b'~' && (!in_tok || prev_was_eq))
            {
                expand = true;
            }
            emit_b = true;
            if !b.is_ascii_digit() {
                cur_tok_has_non_digit = true;
            }
            in_tok = true;
        }

        if COLLECT {
            if emit_bs && !limit_exceeded && tok_buf_len < n {
                tok_buf[tok_buf_len] = b'\\';
                tok_buf_len += 1;
            }
            if emit_b && !limit_exceeded && tok_buf_len < n {
                tok_buf[tok_buf_len] = emitted_byte;
                tok_buf_len += 1;
            }
        }
        if do_end_tok && in_tok {
            if COLLECT {
                if !limit_exceeded && total_tok_count < max_toks_alloc && seg_count < max_segs_alloc {
                    tok_spans[total_tok_count] = (cur_tok_start, tok_buf_len);
                } else {
                    limit_exceeded = true;
                }
            } else if total_tok_count >= MAX_TOKS || seg_count >= MAX_SEGS {
                limit_exceeded = true;
            }
            total_tok_count += 1;
            cur_seg_tok_count += 1;
            cur_tok_start = tok_buf_len;
            cur_tok_has_non_digit = false;
            in_tok = false;
            quoted = false;
        }
        if do_end_seg {
            if cur_seg_tok_count == 0 {
                err_code = LEX_EMPTY_STAGE;
                break;
            }
            if COLLECT {
                if !limit_exceeded && seg_count < max_segs_alloc {
                    seg_tok_counts[seg_count] = cur_seg_tok_count;
                } else {
                    limit_exceeded = true;
                }
            } else if seg_count >= MAX_SEGS {
                limit_exceeded = true;
            }
            seg_count += 1;
            cur_seg_tok_count = 0;
        }

        prev_was_eq = this_is_eq;
        i += 1;
    }

    if err_code != 0 {
        return LexOutcome::Error {
            code: err_code,
            detail: err_detail,
        };
    }

    if redir != R_NONE && redir != R_FD_DIGITS && redir != R_DEVNULL_BOUND && redir != R_AMP_DEVNULL_BOUND {
        let code = if redir == R_AFTER_AMP
            || redir == R_AFTER_AMP_GT
            || redir == R_AMP_SKIP_WS
            || redir >= R_AMP_DEVNULL_BASE
        {
            LEX_AMPERSAND
        } else {
            LEX_REDIRECT
        };
        return LexOutcome::Error { code, detail: 0 };
    }

    if q != 0 {
        return LexOutcome::Error {
            code: LEX_UNTERMINATED_QUOTE,
            detail: 0,
        };
    }
    if in_tok {
        if COLLECT {
            if !limit_exceeded && total_tok_count < max_toks_alloc && seg_count < max_segs_alloc {
                tok_spans[total_tok_count] = (cur_tok_start, tok_buf_len);
            } else {
                limit_exceeded = true;
            }
        } else if total_tok_count >= MAX_TOKS || seg_count >= MAX_SEGS {
            limit_exceeded = true;
        }
        total_tok_count += 1;
        cur_seg_tok_count += 1;
    }
    if cur_seg_tok_count > 0 {
        if COLLECT {
            if !limit_exceeded && seg_count < max_segs_alloc {
                seg_tok_counts[seg_count] = cur_seg_tok_count;
            } else {
                limit_exceeded = true;
            }
        } else if seg_count >= MAX_SEGS {
            limit_exceeded = true;
        }
        seg_count += 1;
    } else if seg_count > 0 {
        return LexOutcome::Error {
            code: LEX_EMPTY_FINAL_STAGE,
            detail: 0,
        };
    }
    if expand {
        return LexOutcome::Error {
            code: LEX_PATH_EXPANSION,
            detail: 0,
        };
    }
    if seg_count > MAX_SEGS || total_tok_count > MAX_TOKS {
        limit_exceeded = true;
    }
    LexOutcome::Lexed(LexedOutput {
        seg_count,
        total_tok_count,
        limit_exceeded,
        seg_tok_counts,
        tok_spans,
        tok_buf,
    })
}

/// Full lexing with token capture (Opcode 0x02).
pub fn lex_command(c: &[u8]) -> LexOutcome {
    lex_core::<true>(c)
}

/// Lexing counts and errors only, without token buffer materialization (Opcode 0x03).
pub fn lex_command_counts(c: &[u8]) -> LexCountsOutcome {
    match lex_core::<false>(c) {
        LexOutcome::Error { code, detail } => LexCountsOutcome::Error { code, detail },
        LexOutcome::Lexed(o) => LexCountsOutcome::Lexed {
            seg_count: o.seg_count,
            total_tok_count: o.total_tok_count,
            limit_exceeded: o.limit_exceeded,
        },
    }
}
