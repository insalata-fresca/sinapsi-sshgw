use vstd::prelude::*;
use crate::spec_primitives::*;

verus! {

pub enum LexExecResult {
    Ok(Vec<Vec<Vec<u8>>>),
    Err(u8, u8),
}

pub open spec fn seg_view(seg: Seq<Vec<u8>>) -> Seq<Seq<u8>> {
    seg.map_values(|t: Vec<u8>| t@)
}

pub open spec fn segs_view(segs: Seq<Vec<Vec<u8>>>) -> Seq<Seq<Seq<u8>>> {
    segs.map_values(|s: Vec<Vec<u8>>| seg_view(s@))
}

pub open spec fn lex_exec_view(r: LexExecResult) -> LexResultSpec {
    match r {
        LexExecResult::Ok(segs) => LexResultSpec::Ok(segs_view(segs@)),
        LexExecResult::Err(code, detail) => LexResultSpec::Err(code, detail),
    }
}

pub open spec fn seg_bytes_len(seg: Seq<Seq<u8>>) -> nat
    decreases seg.len(),
{
    if seg.len() == 0 {
        0
    } else {
        seg[0].len() + seg_bytes_len(seg.skip(1))
    }
}

pub open spec fn segs_bytes_len(segs: Seq<Seq<Seq<u8>>>) -> nat
    decreases segs.len(),
{
    if segs.len() == 0 {
        0
    } else {
        seg_bytes_len(segs[0]) + segs_bytes_len(segs.skip(1))
    }
}

proof fn lemma_seg_bytes_push(seg: Seq<Seq<u8>>, tok: Seq<u8>)
    ensures
        seg_bytes_len(seg.push(tok)) == seg_bytes_len(seg) + tok.len(),
    decreases seg.len(),
{
    let s2 = seg.push(tok);
    if seg.len() == 0 {
        assert(s2 =~= seq![tok]);
        assert(s2.skip(1) =~= Seq::empty());
        assert(seg_bytes_len(s2) == s2[0].len() + seg_bytes_len(s2.skip(1)));
    } else {
        assert(s2[0] == seg[0]);
        assert(s2.skip(1) =~= seg.skip(1).push(tok));
        lemma_seg_bytes_push(seg.skip(1), tok);
    }
}

proof fn lemma_segs_bytes_push(segs: Seq<Seq<Seq<u8>>>, seg: Seq<Seq<u8>>)
    ensures
        segs_bytes_len(segs.push(seg)) == segs_bytes_len(segs) + seg_bytes_len(seg),
    decreases segs.len(),
{
    let s2 = segs.push(seg);
    if segs.len() == 0 {
        assert(s2 =~= seq![seg]);
        assert(s2.skip(1) =~= Seq::empty());
        assert(segs_bytes_len(s2) == seg_bytes_len(s2[0]) + segs_bytes_len(s2.skip(1)));
    } else {
        assert(s2[0] == segs[0]);
        assert(s2.skip(1) =~= segs.skip(1).push(seg));
        lemma_segs_bytes_push(segs.skip(1), seg);
    }
}

pub proof fn lemma_seg_bytes_bound(seg: Seq<Seq<u8>>, idx: int)
    requires
        0 <= idx < seg.len(),
    ensures
        seg[idx].len() <= seg_bytes_len(seg),
    decreases seg.len(),
{
    if idx == 0 {
    } else {
        lemma_seg_bytes_bound(seg.skip(1), idx - 1);
    }
}

pub proof fn lemma_segs_bytes_bound(segs: Seq<Seq<Seq<u8>>>, si: int)
    requires
        0 <= si < segs.len(),
    ensures
        seg_bytes_len(segs[si]) <= segs_bytes_len(segs),
    decreases segs.len(),
{
    if si == 0 {
    } else {
        lemma_segs_bytes_bound(segs.skip(1), si - 1);
    }
}

fn bound_exec(c: &[u8], j: usize) -> (ok: bool)
    requires
        j <= c@.len(),
    ensures
        ok == bound_spec(c@, j as int),
{
    if j == c.len() {
        true
    } else {
        let b = c[j];
        b == 0x20u8 || b == 0x09u8 || b == b'|'
    }
}

fn redir_exec(c: &[u8], s: usize, allow_fd: bool) -> (res: Option<usize>)
    requires
        s < c@.len(),
    ensures
        match (res, redir_spec(c@, s as int, allow_fd)) {
            (Some(j1), Some(j2)) => j1 as int == j2 && s < j1 && j1 <= c@.len(),
            (None, None) => true,
            _ => false,
        },
{
    let n = c.len();
    let mut i: usize = s + 1;
    if i < n && c[i] == b'&' {
        if !allow_fd {
            return None;
        }
        let mut j: usize = i + 1;
        while j < n && b'0' <= c[j] && c[j] <= b'9'
            invariant
                i + 1 <= j <= n,
                n == c@.len(),
                skip_digits_spec(c@, (i + 1) as int) == skip_digits_spec(c@, j as int),
            decreases n - j,
        {
            j = j + 1;
        }
        proof {
            assert(skip_digits_spec(c@, j as int) == j as int);
        }
        if j > i + 1 && bound_exec(c, j) {
            return Some(j);
        } else {
            return None;
        }
    }
    if i < n && c[i] == b'>' {
        i = i + 1;
    }
    let ghost i1 = i as int;
    while i < n && (c[i] == 0x20u8 || c[i] == 0x09u8)
        invariant
            i1 <= i <= n,
            n == c@.len(),
            skip_sp_tab_spec(c@, i1) == skip_sp_tab_spec(c@, i as int),
        decreases n - i,
    {
        i = i + 1;
    }
    proof {
        assert(skip_sp_tab_spec(c@, i as int) == i as int);
    }
    if n - i < 9 {
        return None;
    }
    if c[i] == b'/' && c[i + 1] == b'd' && c[i + 2] == b'e'
        && c[i + 3] == b'v' && c[i + 4] == b'/' && c[i + 5] == b'n'
        && c[i + 6] == b'u' && c[i + 7] == b'l' && c[i + 8] == b'l'
    {
        let end = i + 9;
        if bound_exec(c, end) {
            Some(end)
        } else {
            None
        }
    } else {
        None
    }
}

fn all_digits_exec(tok: &Vec<u8>) -> (ok: bool)
    ensures
        ok == all_digits_spec(tok@),
{
    let n = tok.len();
    let mut k: usize = 0;
    while k < n
        invariant
            k <= n,
            n == tok@.len(),
            forall|m: int| 0 <= m < k as int ==> is_ascii_digit(tok@[m]),
        decreases n - k,
    {
        let b = tok[k];
        if b < b'0' || b > b'9' {
            return false;
        }
        k = k + 1;
    }
    true
}

fn is_control_byte_exec(b: u8) -> (ok: bool)
    ensures
        ok == is_control_byte(b),
{
    b == b'<' || b == b'(' || b == b')' || b == b'{' || b == b'}'
        || b == b'`' || b == b'$' || b == b'\\' || b == 0x0Au8 || b == 0x0Du8
}

fn is_embedded_control_char_exec(b: u8) -> (ok: bool)
    ensures
        ok == is_embedded_control_char(b),
{
    b <= 0x08u8
        || (0x0Bu8 <= b && b <= 0x0Cu8)
        || (0x0Eu8 <= b && b <= 0x1Fu8)
        || b == 0x7Fu8
}

pub fn lex_command_exec(c: &[u8]) -> (res: LexExecResult)
    ensures
        lex_exec_view(res) == lex_spec(c@),
        match res {
            LexExecResult::Ok(segs) => segs_bytes_len(segs_view(segs@)) <= c@.len(),
            LexExecResult::Err(_, _) => true,
        },
{
    let n = c.len();
    let mut segs: Vec<Vec<Vec<u8>>> = Vec::new();
    let mut seg: Vec<Vec<u8>> = Vec::new();
    let mut tok: Vec<u8> = Vec::new();
    let mut in_tok: bool = false;
    let mut quoted: bool = false;
    let mut q: u8 = 0;
    let mut expand: bool = false;
    let mut i: usize = 0;

    proof {
        assert(segs_view(segs@) =~= Seq::empty());
        assert(seg_view(seg@) =~= Seq::empty());
    }

    while i < n
        invariant
            i <= n,
            n == c@.len(),
            in_tok ==> i > 0,
            !in_tok ==> (tok@.len() == 0 && !quoted),
            segs_bytes_len(segs_view(segs@)) + seg_bytes_len(seg_view(seg@)) + tok@.len() <= i,
            lex_spec(c@) == lex_step_spec(c@, LexStateSpec {
                segs: segs_view(segs@),
                seg: seg_view(seg@),
                tok: tok@,
                in_tok,
                quoted,
                q,
                expand,
                i: i as int,
            }),
        decreases n - i,
    {
        let b = c[i];
        if is_embedded_control_char_exec(b) {
            return LexExecResult::Err(LEX_CONTROL_CHAR, b);
        }
        if q != 0 {
            if q == b'"' && b == b'\\' && i + 1 < n {
                if c[i + 1] == b'"' {
                    return LexExecResult::Err(LEX_ESCAPED_DQUOTE, 0);
                }
                if c[i + 1] == b'\\' {
                    tok.push(b);
                    in_tok = true;
                    i = i + 2;
                    continue;
                }
                tok.push(b);
                in_tok = true;
                i = i + 1;
                continue;
            }
            if b == q {
                q = 0;
                i = i + 1;
                continue;
            }
            if q == b'"' && (b == b'$' || b == b'`') {
                return LexExecResult::Err(LEX_DQUOTE_EXPANSION, b);
            }
            tok.push(b);
            in_tok = true;
            i = i + 1;
            continue;
        }

        if b == b'\'' || b == b'"' {
            q = b;
            in_tok = true;
            quoted = true;
            i = i + 1;
        } else if b == 0x20u8 || b == 0x09u8 {
            if in_tok {
                let ghost old_seg_v = seg_view(seg@);
                let ghost tok_v = tok@;
                seg.push(tok);
                tok = Vec::new();
                in_tok = false;
                quoted = false;
                proof {
                    assert(seg_view(seg@) =~= old_seg_v.push(tok_v));
                    lemma_seg_bytes_push(old_seg_v, tok_v);
                }
            } else {
                proof {
                    assert(tok@ =~= Seq::empty());
                }
            }
            i = i + 1;
        } else if b == b'&' {
            if i + 1 < n && c[i + 1] == b'>' {
                match redir_exec(c, i + 1, false) {
                    Some(j) => {
                        if in_tok {
                            let ghost old_seg_v = seg_view(seg@);
                            let ghost tok_v = tok@;
                            seg.push(tok);
                            tok = Vec::new();
                            in_tok = false;
                            quoted = false;
                            proof {
                                assert(seg_view(seg@) =~= old_seg_v.push(tok_v));
                                lemma_seg_bytes_push(old_seg_v, tok_v);
                            }
                        } else {
                            proof {
                                assert(tok@ =~= Seq::empty());
                            }
                        }
                        i = j;
                        continue;
                    }
                    None => {
                        return LexExecResult::Err(LEX_AMPERSAND, 0);
                    }
                }
            }
            return LexExecResult::Err(LEX_AMPERSAND, 0);
        } else if b == b';' {
            return LexExecResult::Err(LEX_SEMICOLON, 0);
        } else if b == b'|' {
            let ghost orig_seg_v = seg_view(seg@);
            let ghost orig_tok_v = tok@;
            let ghost orig_in_tok = in_tok;
            if in_tok {
                seg.push(tok);
                tok = Vec::new();
                in_tok = false;
                quoted = false;
                proof {
                    assert(seg_view(seg@) =~= orig_seg_v.push(orig_tok_v));
                    lemma_seg_bytes_push(orig_seg_v, orig_tok_v);
                }
            } else {
                proof {
                    assert(tok@ =~= Seq::empty());
                }
            }
            proof {
                assert(seg_view(seg@) =~= end_tok_seg(orig_seg_v, orig_tok_v, orig_in_tok));
            }
            if seg.len() == 0 {
                return LexExecResult::Err(LEX_EMPTY_STAGE, 0);
            }
            let ghost old_segs_v = segs_view(segs@);
            let ghost seg_v = seg_view(seg@);
            segs.push(seg);
            seg = Vec::new();
            proof {
                assert(segs_view(segs@) =~= old_segs_v.push(seg_v));
                assert(seg_view(seg@) =~= Seq::empty());
                lemma_segs_bytes_push(old_segs_v, seg_v);
            }
            i = i + 1;
        } else if b == b'>' {
            if quoted || !all_digits_exec(&tok) {
                return LexExecResult::Err(LEX_REDIRECT, 0);
            }
            match redir_exec(c, i, true) {
                Some(j) => {
                    tok = Vec::new();
                    in_tok = false;
                    i = j;
                    proof {
                        assert(tok@ =~= Seq::empty());
                    }
                    continue;
                }
                None => {
                    return LexExecResult::Err(LEX_REDIRECT, 0);
                }
            }
        } else if b == b'#' {
            if !in_tok {
                return LexExecResult::Err(LEX_COMMENT, 0);
            }
            tok.push(b);
            i = i + 1;
        } else if is_control_byte_exec(b) {
            return LexExecResult::Err(LEX_CONTROL, b);
        } else {
            if b == b'*' || b == b'?' || b == b'[' || (b == b'~' && (!in_tok || c[i - 1] == b'=')) {
                expand = true;
            }
            tok.push(b);
            in_tok = true;
            i = i + 1;
        }
    }

    if q != 0 {
        return LexExecResult::Err(LEX_UNTERMINATED_QUOTE, 0);
    }
    if in_tok {
        let ghost old_seg_v = seg_view(seg@);
        let ghost tok_v = tok@;
        seg.push(tok);
        proof {
            assert(seg_view(seg@) =~= old_seg_v.push(tok_v));
            lemma_seg_bytes_push(old_seg_v, tok_v);
        }
    }
    if seg.len() > 0 {
        let ghost old_segs_v = segs_view(segs@);
        let ghost seg_v = seg_view(seg@);
        segs.push(seg);
        proof {
            assert(segs_view(segs@) =~= old_segs_v.push(seg_v));
            lemma_segs_bytes_push(old_segs_v, seg_v);
        }
    } else if segs.len() > 0 {
        return LexExecResult::Err(LEX_EMPTY_FINAL_STAGE, 0);
    }
    if expand {
        return LexExecResult::Err(LEX_PATH_EXPANSION, 0);
    }
    LexExecResult::Ok(segs)
}

pub fn check_lex_limits_exec(segs: &Vec<Vec<Vec<u8>>>) -> (ok: bool)
    ensures
        ok == lex_within_limits_spec(segs_view(segs@)),
{
    if segs.len() > MAX_SEGS {
        return false;
    }
    let n = segs.len();
    let mut sum: usize = 0;
    let mut i: usize = 0;
    proof {
        assert(segs_view(segs@).skip(0) =~= segs_view(segs@));
    }
    while i < n
        invariant
            i <= n,
            n == segs@.len(),
            n <= MAX_SEGS,
            sum <= MAX_TOKENS,
            total_tokens_spec(segs_view(segs@)) == sum as nat + total_tokens_spec(segs_view(segs@).skip(i as int)),
        decreases n - i,
    {
        let slen = segs[i].len();
        proof {
            let sv = segs_view(segs@).skip(i as int);
            assert(sv.len() > 0);
            assert(sv[0].len() == slen);
            assert(sv.skip(1) =~= segs_view(segs@).skip((i + 1) as int));
        }
        if slen > MAX_TOKENS - sum {
            return false;
        }
        sum = sum + slen;
        i = i + 1;
    }
    proof {
        assert(segs_view(segs@).skip(n as int) =~= Seq::empty());
    }
    true
}

} // verus!
