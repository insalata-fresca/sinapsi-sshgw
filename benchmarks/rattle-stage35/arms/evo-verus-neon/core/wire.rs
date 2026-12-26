use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::utf8::is_valid_utf8_exec;
use crate::path_policy::*;
use crate::lexer::*;
use crate::aggregate::AggVerdict;

verus! {

pub fn read_u16_exec(buf: &[u8], pos: usize) -> (res: Option<(usize, usize)>)
    requires
        pos <= buf@.len(),
        buf@.len() <= MAX_FRAME_LEN,
    ensures
        match (res, read_u16_spec(buf@, pos as int)) {
            (Some((v, p1)), Some((sv, sp1))) => v as nat == sv && p1 as int == sp1 && p1 <= buf@.len(),
            (None, None) => true,
            _ => false,
        },
{
    if buf.len() - pos < 2 {
        return None;
    }
    let b0 = buf[pos] as usize;
    let b1 = buf[pos + 1] as usize;
    Some((b0 * 256 + b1, pos + 2))
}

pub fn read_bytes_span_exec(buf: &[u8], pos: usize) -> (res: Option<(Span, usize)>)
    requires
        pos <= buf@.len(),
        buf@.len() <= MAX_FRAME_LEN,
    ensures
        match (res, read_bytes_spec(buf@, pos as int)) {
            (Some((sp, p1)), Some((seq_v, sp1))) =>
                span_valid(buf@, sp)
                && span_view(buf@, sp) =~= seq_v
                && p1 as int == sp1
                && p1 <= buf@.len(),
            (None, None) => true,
            _ => false,
        },
{
    match read_u16_exec(buf, pos) {
        None => None,
        Some((len, p1)) => {
            if buf.len() - p1 < len {
                None
            } else {
                let sp = Span { start: p1, len };
                Some((sp, p1 + len))
            }
        }
    }
}

pub fn read_list_spans_exec(buf: &[u8], pos: usize) -> (res: Option<(Vec<Span>, usize)>)
    requires
        pos <= buf@.len(),
        buf@.len() <= MAX_FRAME_LEN,
    ensures
        match (res, read_list_bytes_spec(buf@, pos as int)) {
            (Some((sps, p1)), Some((seqs, sp1))) =>
                spans_valid(buf@, sps@)
                && spans_view(buf@, sps@) =~= seqs
                && p1 as int == sp1
                && p1 <= buf@.len(),
            (None, None) => true,
            _ => false,
        },
{
    let (count, mut p) = match read_u16_exec(buf, pos) {
        None => { return None; }
        Some(v) => v,
    };
    let mut out: Vec<Span> = Vec::new();
    let mut i: usize = 0;
    let ghost orig_p = p as int;

    while i < count
        invariant
            i <= count,
            p <= buf@.len(),
            buf@.len() <= MAX_FRAME_LEN,
            spans_valid(buf@, out@),
            out@.len() == i,
            read_list_bytes_spec(buf@, pos as int) == read_list_bytes_n_spec(buf@, orig_p, count as nat),
            match read_list_bytes_n_spec(buf@, orig_p, count as nat) {
                None => read_list_bytes_n_spec(buf@, p as int, (count - i) as nat).is_none(),
                Some((all_seqs, end_p)) =>
                    match read_list_bytes_n_spec(buf@, p as int, (count - i) as nat) {
                        None => false,
                        Some((rem_seqs, rem_end)) =>
                            rem_end == end_p && all_seqs =~= spans_view(buf@, out@) + rem_seqs,
                    },
            },
        decreases count - i,
    {
        let ghost prev_out = spans_view(buf@, out@);
        match read_bytes_span_exec(buf, p) {
            None => {
                return None;
            }
            Some((sp, p1)) => {
                out.push(sp);
                proof {
                    assert(spans_view(buf@, out@) =~= prev_out.push(span_view(buf@, sp)));
                    let next_opt = read_list_bytes_n_spec(buf@, p1 as int, (count - i - 1) as nat);
                    match next_opt {
                        None => {}
                        Some((rem, _)) => {
                            assert(prev_out + (seq![span_view(buf@, sp)] + rem)
                                =~= prev_out.push(span_view(buf@, sp)) + rem);
                        }
                    }
                }
                p = p1;
            }
        }
        i = i + 1;
    }

    proof {
        assert(read_list_bytes_n_spec(buf@, p as int, 0) == Some((Seq::<Seq<u8>>::empty(), p as int)));
        assert(spans_view(buf@, out@) + Seq::<Seq<u8>>::empty() =~= spans_view(buf@, out@));
    }
    Some((out, p))
}

pub fn decode_op01_exec(frame: &[u8]) -> (res: Option<(Span, PolicySpans)>)
    requires
        frame@.len() >= 1,
        frame@[0] == OP_EVAL_PATH,
        frame@.len() <= MAX_FRAME_LEN,
    ensures
        match (res, decode_op01_spec(frame@)) {
            (Some((path_sp, pol)), Some((path_s, pol_s))) =>
                span_valid(frame@, path_sp)
                && policy_spans_valid(frame@, pol)
                && span_view(frame@, path_sp) =~= path_s
                && policy_spans_view(frame@, pol) == pol_s,
            (None, None) => true,
            _ => false,
        },
{
    let (path, p1) = match read_bytes_span_exec(frame, 1) { Some(v) => v, None => { return None; } };
    let (protected, p2) = match read_list_spans_exec(frame, p1) { Some(v) => v, None => { return None; } };
    let (safe, p3) = match read_list_spans_exec(frame, p2) { Some(v) => v, None => { return None; } };
    let (global_deny, p4) = match read_list_spans_exec(frame, p3) { Some(v) => v, None => { return None; } };
    let (global_allow_override, p5) = match read_list_spans_exec(frame, p4) { Some(v) => v, None => { return None; } };
    let (allow, p6) = match read_list_spans_exec(frame, p5) { Some(v) => v, None => { return None; } };
    let (deny, p7) = match read_list_spans_exec(frame, p6) { Some(v) => v, None => { return None; } };
    if p7 != frame.len() {
        return None;
    }
    let pol = PolicySpans {
        protected,
        safe,
        global_deny,
        global_allow_override,
        allow,
        deny,
    };
    proof {
        match decode_op01_spec(frame@) {
            Some((_, pol_s)) => {
                let pv = policy_spans_view(frame@, pol);
                assert(pv.protected =~= pol_s.protected);
                assert(pv.safe =~= pol_s.safe);
                assert(pv.global_deny =~= pol_s.global_deny);
                assert(pv.global_allow_override =~= pol_s.global_allow_override);
                assert(pv.allow =~= pol_s.allow);
                assert(pv.deny =~= pol_s.deny);
            }
            None => { assert(false); }
        }
    }
    Some((path, pol))
}

pub fn decode_op02_exec(frame: &[u8]) -> (res: Option<Span>)
    requires
        frame@.len() >= 1,
        frame@[0] == OP_LEX_COMMAND,
        frame@.len() <= MAX_FRAME_LEN,
    ensures
        match (res, decode_op02_spec(frame@)) {
            (Some(sp), Some(cmd_s)) =>
                span_valid(frame@, sp) && span_view(frame@, sp) =~= cmd_s,
            (None, None) => true,
            _ => false,
        },
{
    let (cmd, p1) = match read_bytes_span_exec(frame, 1) { Some(v) => v, None => { return None; } };
    if p1 != frame.len() {
        return None;
    }
    Some(cmd)
}

pub fn decode_op03_exec(frame: &[u8]) -> (res: Option<(Span, u8, Span)>)
    requires
        frame@.len() >= 1,
        frame@[0] == OP_AGGREGATE_VERDICT,
        frame@.len() <= MAX_FRAME_LEN,
    ensures
        match (res, decode_op03_spec(frame@)) {
            (Some((cmd_sp, rsh, cls_sp)), Some((cmd_s, rsh_s, cls_s))) =>
                span_valid(frame@, cmd_sp)
                && span_valid(frame@, cls_sp)
                && span_view(frame@, cmd_sp) =~= cmd_s
                && rsh == rsh_s
                && rsh <= 1u8
                && span_view(frame@, cls_sp) =~= cls_s
                && all_valid_classes(span_view(frame@, cls_sp)),
            (None, None) => true,
            _ => false,
        },
{
    let (cmd, p1) = match read_bytes_span_exec(frame, 1) { Some(v) => v, None => { return None; } };
    if frame.len() - p1 < 1 {
        return None;
    }
    let raw_secret_hit = frame[p1];
    if raw_secret_hit > 1u8 {
        return None;
    }
    let (count, p2) = match read_u16_exec(frame, p1 + 1) { Some(v) => v, None => { return None; } };
    if frame.len() - p2 != count {
        return None;
    }
    let flen = frame.len();
    let mut i: usize = 0;
    while i < count
        invariant
            i <= count,
            flen == frame@.len(),
            p2 + count == flen,
            decode_op03_spec(frame@) == (
                if all_valid_classes(frame@.subrange(p2 as int, (p2 + count) as int)) {
                    Some((span_view(frame@, cmd), raw_secret_hit, frame@.subrange(p2 as int, (p2 + count) as int)))
                } else {
                    None
                }
            ),
            forall|k: int| 0 <= k < i as int ==> #[trigger] frame@[p2 as int + k] <= CLASS_SECRET,
        decreases count - i,
    {
        if frame[p2 + i] > CLASS_SECRET {
            proof {
                let cls = frame@.subrange(p2 as int, (p2 + count) as int);
                assert(cls[i as int] == frame@[p2 as int + i as int]);
                assert(!all_valid_classes(cls));
            }
            return None;
        }
        i = i + 1;
    }
    let cls_sp = Span { start: p2, len: count };
    proof {
        let cls = span_view(frame@, cls_sp);
        assert forall|k: int| 0 <= k < cls.len() implies cls[k] <= CLASS_SECRET by {
            assert(cls[k] == frame@[p2 as int + k]);
        };
    }
    Some((cmd, raw_secret_hit, cls_sp))
}

fn all_spans_len_at_most_exec(frame: &[u8], sps: &Vec<Span>, cap: usize) -> (ok: bool)
    requires
        spans_valid(frame@, sps@),
    ensures
        ok == all_len_at_most(spans_view(frame@, sps@), cap as int),
{
    let n = sps.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == sps@.len(),
            spans_valid(frame@, sps@),
            forall|k: int| 0 <= k < i as int ==> spans_view(frame@, sps@)[k].len() <= cap as int,
        decreases n - i,
    {
        if sps[i].len > cap {
            proof {
                assert(spans_view(frame@, sps@)[i as int].len() == sps@[i as int].len);
            }
            return false;
        }
        i = i + 1;
    }
    true
}

pub fn check_op01_caps_exec(frame: &[u8], path_sp: Span, pol: &PolicySpans) -> (ok: bool)
    requires
        span_valid(frame@, path_sp),
        policy_spans_valid(frame@, *pol),
    ensures
        ok == op01_within_caps_spec(span_view(frame@, path_sp), policy_spans_view(frame@, *pol)),
{
    if path_sp.len > MAX_PATH_LEN {
        return false;
    }
    if pol.safe.len() > MAX_SAFE_COUNT {
        return false;
    }
    let n1 = pol.protected.len();
    if n1 > MAX_GLOB_COUNT { return false; }
    let n2 = pol.global_deny.len();
    if n2 > MAX_GLOB_COUNT - n1 { return false; }
    let s2 = n1 + n2;
    let n3 = pol.global_allow_override.len();
    if n3 > MAX_GLOB_COUNT - s2 { return false; }
    let s3 = s2 + n3;
    let n4 = pol.allow.len();
    if n4 > MAX_GLOB_COUNT - s3 { return false; }
    let s4 = s3 + n4;
    let n5 = pol.deny.len();
    if n5 > MAX_GLOB_COUNT - s4 { return false; }

    all_spans_len_at_most_exec(frame, &pol.protected, MAX_GLOB_LEN)
        && all_spans_len_at_most_exec(frame, &pol.safe, MAX_GLOB_LEN)
        && all_spans_len_at_most_exec(frame, &pol.global_deny, MAX_GLOB_LEN)
        && all_spans_len_at_most_exec(frame, &pol.global_allow_override, MAX_GLOB_LEN)
        && all_spans_len_at_most_exec(frame, &pol.allow, MAX_GLOB_LEN)
        && all_spans_len_at_most_exec(frame, &pol.deny, MAX_GLOB_LEN)
}

fn all_spans_valid_utf8_exec(frame: &[u8], sps: &Vec<Span>) -> (ok: bool)
    requires
        spans_valid(frame@, sps@),
    ensures
        ok == all_valid_utf8(spans_view(frame@, sps@)),
{
    let flen = frame.len();
    let n = sps.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == sps@.len(),
            flen == frame@.len(),
            spans_valid(frame@, sps@),
            forall|k: int| 0 <= k < i as int ==> is_valid_utf8(spans_view(frame@, sps@)[k]),
        decreases n - i,
    {
        let sp = sps[i];
        let sl = vstd::slice::slice_subrange(frame, sp.start, sp.start + sp.len);
        proof {
            assert(sl@ =~= spans_view(frame@, sps@)[i as int]);
        }
        if !is_valid_utf8_exec(sl) {
            return false;
        }
        i = i + 1;
    }
    true
}

fn all_spans_valid_safe_exec(frame: &[u8], sps: &Vec<Span>) -> (ok: bool)
    requires
        spans_valid(frame@, sps@),
    ensures
        ok == all_valid_safe(spans_view(frame@, sps@)),
{
    let flen = frame.len();
    let n = sps.len();
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == sps@.len(),
            flen == frame@.len(),
            spans_valid(frame@, sps@),
            forall|k: int| 0 <= k < i as int ==> is_valid_safe_entry(spans_view(frame@, sps@)[k]),
        decreases n - i,
    {
        let sp = sps[i];
        let sl = vstd::slice::slice_subrange(frame, sp.start, sp.start + sp.len);
        proof {
            assert(sl@ =~= spans_view(frame@, sps@)[i as int]);
        }
        if !is_valid_safe_entry_exec(sl) {
            return false;
        }
        i = i + 1;
    }
    true
}

pub fn validate_policy_exec(frame: &[u8], pol: &PolicySpans) -> (ok: bool)
    requires
        policy_spans_valid(frame@, *pol),
    ensures
        ok == is_valid_policy_spec(policy_spans_view(frame@, *pol)),
{
    all_spans_valid_utf8_exec(frame, &pol.protected)
        && all_spans_valid_safe_exec(frame, &pol.safe)
        && all_spans_valid_utf8_exec(frame, &pol.global_deny)
        && all_spans_valid_utf8_exec(frame, &pol.global_allow_override)
        && all_spans_valid_utf8_exec(frame, &pol.allow)
        && all_spans_valid_utf8_exec(frame, &pol.deny)
}

// ---- Response encoding helpers ----

pub open spec fn encode_u16_be_prim(v: nat) -> Seq<u8> {
    seq![(v / 256) as u8, (v % 256) as u8]
}

pub fn push_u16_be(out: &mut Vec<u8>, v: usize)
    requires
        v <= 65535,
    ensures
        final(out)@ =~= old(out)@ + encode_u16_be_prim(v as nat),
{
    out.push((v / 256) as u8);
    out.push((v % 256) as u8);
}

pub fn push_bytes_slice(out: &mut Vec<u8>, data: &[u8])
    requires
        data@.len() <= 65535,
    ensures
        final(out)@ =~= old(out)@ + encode_u16_be_prim(data@.len()) + data@,
{
    let n = data.len();
    push_u16_be(out, n);
    let ghost base = out@;
    let mut i: usize = 0;
    while i < n
        invariant
            i <= n,
            n == data@.len(),
            out@ =~= base + data@.subrange(0, i as int),
        decreases n - i,
    {
        out.push(data[i]);
        i = i + 1;
    }
    proof {
        assert(data@.subrange(0, n as int) =~= data@);
    }
}

pub fn encode_status_only(status: u8) -> (out: Vec<u8>)
    ensures
        out@ =~= seq![status],
        out@.len() == 1,
{
    let mut out: Vec<u8> = Vec::new();
    out.push(status);
    out
}

pub fn encode_op01_resp_exec(verdict: u8, canonical: &Vec<u8>) -> (out: Vec<u8>)
    requires
        canonical@.len() <= MAX_PATH_LEN,
    ensures
        out@.len() == 4 + canonical@.len(),
        out@.len() <= MAX_FRAME_LEN,
        out@[0] == STATUS_OK,
        out@[1] == verdict,
        out@ =~= seq![STATUS_OK, verdict] + encode_u16_be_prim(canonical@.len()) + canonical@,
{
    let mut out: Vec<u8> = Vec::new();
    out.push(STATUS_OK);
    out.push(verdict);
    push_bytes_slice(&mut out, canonical.as_slice());
    out
}

pub fn encode_op02_err_resp_exec(code: u8, detail: u8) -> (out: Vec<u8>)
    ensures
        out@ =~= seq![STATUS_OK, code, detail],
        out@.len() == 3,
{
    let mut out: Vec<u8> = Vec::new();
    out.push(STATUS_OK);
    out.push(code);
    out.push(detail);
    out
}

pub open spec fn encode_seg_prim(seg: Seq<Seq<u8>>) -> Seq<u8>
    decreases seg.len(),
{
    if seg.len() == 0 {
        Seq::empty()
    } else {
        encode_u16_be_prim(seg[0].len()) + seg[0] + encode_seg_prim(seg.skip(1))
    }
}

pub open spec fn encode_segs_prim(segs: Seq<Seq<Seq<u8>>>) -> Seq<u8>
    decreases segs.len(),
{
    if segs.len() == 0 {
        Seq::empty()
    } else {
        encode_u16_be_prim(segs[0].len()) + encode_seg_prim(segs[0]) + encode_segs_prim(segs.skip(1))
    }
}

proof fn lemma_encode_seg_len(seg: Seq<Seq<u8>>)
    ensures
        encode_seg_prim(seg).len() == 2 * seg.len() + seg_bytes_len(seg),
    decreases seg.len(),
{
    if seg.len() > 0 {
        lemma_encode_seg_len(seg.skip(1));
    }
}

proof fn lemma_encode_segs_len(segs: Seq<Seq<Seq<u8>>>)
    ensures
        encode_segs_prim(segs).len()
            == 2 * segs.len() + 2 * total_tokens_spec(segs) + segs_bytes_len(segs),
    decreases segs.len(),
{
    if segs.len() > 0 {
        lemma_encode_seg_len(segs[0]);
        lemma_encode_segs_len(segs.skip(1));
    }
}

proof fn lemma_seg_len_le_total_tokens(segs: Seq<Seq<Seq<u8>>>, idx: int)
    requires
        0 <= idx < segs.len(),
    ensures
        segs[idx].len() <= total_tokens_spec(segs),
    decreases segs.len(),
{
    if idx == 0 {
    } else {
        lemma_seg_len_le_total_tokens(segs.skip(1), idx - 1);
    }
}

pub fn encode_op02_ok_resp_exec(segs: &Vec<Vec<Vec<u8>>>) -> (out: Vec<u8>)
    requires
        lex_within_limits_spec(segs_view(segs@)),
        segs_bytes_len(segs_view(segs@)) <= MAX_CMD_LEN,
    ensures
        out@ =~= seq![STATUS_OK, LEX_LEXED, 0u8]
            + encode_u16_be_prim(segs@.len())
            + encode_segs_prim(segs_view(segs@)),
        out@.len() <= MAX_FRAME_LEN,
{
    let ghost sv = segs_view(segs@);
    proof {
        lemma_encode_segs_len(sv);
    }
    let mut out: Vec<u8> = Vec::new();
    out.push(STATUS_OK);
    out.push(LEX_LEXED);
    out.push(0u8);
    let n = segs.len();
    push_u16_be(&mut out, n);

    let ghost header = out@;
    let mut si: usize = 0;
    proof {
        assert(sv.skip(0) =~= sv);
    }
    while si < n
        invariant
            si <= n,
            n == segs@.len(),
            sv == segs_view(segs@),
            lex_within_limits_spec(sv),
            segs_bytes_len(sv) <= MAX_CMD_LEN,
            header + encode_segs_prim(sv) =~= out@ + encode_segs_prim(sv.skip(si as int)),
        decreases n - si,
    {
        let seg = &segs[si];
        let slen = seg.len();
        proof {
            lemma_seg_len_le_total_tokens(sv, si as int);
            lemma_segs_bytes_bound(sv, si as int);
            assert(sv.skip(si as int).len() > 0);
            assert(sv.skip(si as int)[0] =~= seg_view(seg@));
            assert(sv.skip(si as int).skip(1) =~= sv.skip((si + 1) as int));
        }
        push_u16_be(&mut out, slen);
        let ghost seg_v = seg_view(seg@);
        let ghost after_slen = out@;
        proof {
            assert(seg_v.skip(0) =~= seg_v);
        }
        let mut ti: usize = 0;
        while ti < slen
            invariant
                ti <= slen,
                slen == seg@.len(),
                seg_v == seg_view(seg@),
                seg_bytes_len(seg_v) <= MAX_CMD_LEN,
                after_slen + encode_seg_prim(seg_v) =~= out@ + encode_seg_prim(seg_v.skip(ti as int)),
            decreases slen - ti,
        {
            let tok = &seg[ti];
            proof {
                lemma_seg_bytes_bound(seg_v, ti as int);
                assert(seg_v.skip(ti as int).len() > 0);
                assert(seg_v.skip(ti as int)[0] =~= tok@);
                assert(seg_v.skip(ti as int).skip(1) =~= seg_v.skip((ti + 1) as int));
            }
            push_bytes_slice(&mut out, tok.as_slice());
            ti = ti + 1;
        }
        proof {
            assert(seg_v.skip(slen as int) =~= Seq::empty());
            assert(encode_seg_prim(Seq::empty()) =~= Seq::empty());
            assert(out@ =~= after_slen + encode_seg_prim(seg_v));
        }
        si = si + 1;
    }
    proof {
        assert(sv.skip(n as int) =~= Seq::empty());
        assert(encode_segs_prim(Seq::empty()) =~= Seq::empty());
        assert(out@ =~= header + encode_segs_prim(sv));
    }
    out
}

pub fn encode_op03_resp_exec(v: AggVerdict) -> (out: Vec<u8>)
    ensures
        out@.len() == 8,
        out@[0] == STATUS_OK,
        out@[1] == v.decision,
        out@[2] == v.tier,
        out@[3] == v.deny_kind,
        out@[4] == v.cause,
        out@[5] == v.lex_code,
        u16_be_spec(out@[6], out@[7]) == v.decisive as nat,
        out@ =~= seq![STATUS_OK, v.decision, v.tier, v.deny_kind, v.cause, v.lex_code]
            + encode_u16_be_prim(v.decisive as nat),
{
    let mut out: Vec<u8> = Vec::new();
    out.push(STATUS_OK);
    out.push(v.decision);
    out.push(v.tier);
    out.push(v.deny_kind);
    out.push(v.cause);
    out.push(v.lex_code);
    push_u16_be(&mut out, v.decisive as usize);
    out
}

} // verus!
