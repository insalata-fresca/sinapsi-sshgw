//! Independent validation of the formal specification against every printed
//! example in Sections 3, 4, 5.3, 6.2, and 6.4 of `rattle-stage1-spec.md`
//! (Section 3.2 point 3 and Gate G11).

use vstd::prelude::*;
use crate::unicode_table::{lower_u16, lower_chunk_3};
use crate::spec_primitives::*;
use crate::spec_l3::*;
use crate::aggregate::{AggExecResult, AggVerdict};

verus! {

// ---- Concrete byte-sequence constants for printed specification examples ----

pub open spec fn c_abc() -> Seq<u8> { seq![b'a', b' ', b'|', b' ', b'b', b' ', b'|', b' ', b'c'] }
pub open spec fn g_allow_demo() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'*', b'*'] }
pub open spec fn g_demo_dstar() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'*', b'*'] }
pub open spec fn g_demo_q() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'?'] }
pub open spec fn g_demo_qq() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'?', b'?'] }
pub open spec fn g_demo_star() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'*'] }
pub open spec fn g_demo_upper() -> Seq<u8> { seq![b'/', b'D', b'E', b'M', b'O', b'/', b'A'] }
pub open spec fn g_dev() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b'*', b'*'] }
pub open spec fn g_dstar_key() -> Seq<u8> { seq![b'*', b'*', b'/', b'*', b'.', b'k', b'e', b'y'] }
pub open spec fn g_dstar_x() -> Seq<u8> { seq![b'*', b'*', b'/', b'x'] }
pub open spec fn g_keys() -> Seq<u8> { seq![b'*', b'*', b'/', b'.', b'd', b'e', b'm', b'o', b'-', b'k', b'e', b'y', b's', b'/', b'*', b'*'] }
pub open spec fn g_override() -> Seq<u8> { seq![b'*', b'*', b'/', b'a', b'p', b'p', b'/', b'*', b'*', b'/', b'*', b'.', b'c', b'o', b'n', b'f'] }
pub open spec fn g_private() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'p', b'r', b'i', b'v', b'a', b't', b'e', b'/', b'*', b'*'] }
pub open spec fn g_safe_null() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn g_secrets() -> Seq<u8> { seq![b'*', b'*', b'/', b's', b'e', b'c', b'r', b'e', b't', b's', b'/', b'*', b'*'] }
pub open spec fn g_slash_i() -> Seq<u8> { seq![b'/', b'i'] }
pub open spec fn l_1gt2() -> Seq<u8> { seq![b'a', b' ', b'1', b'>', b'2'] }
pub open spec fn l_amp_fd() -> Seq<u8> { seq![b'a', b' ', b'&', b'>', b'&', b'1'] }
pub open spec fn l_amp_redir() -> Seq<u8> { seq![b'a', b' ', b'&', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn l_append_pipe() -> Seq<u8> { seq![b'a', b' ', b'>', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l', b'|', b'b'] }
pub open spec fn l_bs_dollar() -> Seq<u8> { seq![b'a', b'"', 0x5Cu8, b'$', b'"'] }
pub open spec fn l_bs_dq() -> Seq<u8> { seq![b'a', b' ', b'"', 0x5Cu8, 0x5Cu8, b'"', b' ', b'b'] }
pub open spec fn l_bs_q() -> Seq<u8> { seq![b'a', b'"', 0x5Cu8, b'q', b'"'] }
pub open spec fn l_comment() -> Seq<u8> { seq![b'#', b'a'] }
pub open spec fn l_concat() -> Seq<u8> { seq![b'a', b'"', b'b', b'"', b'c', b' ', 0x27u8, 0x27u8, b' ', b'd'] }
pub open spec fn l_empty_hash() -> Seq<u8> { seq![b'"', b'"', b'#'] }
pub open spec fn l_eq_tilde() -> Seq<u8> { seq![b'a', b'=', b'~'] }
pub open spec fn l_fd_dup() -> Seq<u8> { seq![b'a', b' ', b'>', b'&', b'2'] }
pub open spec fn l_lead_pipe() -> Seq<u8> { seq![b'|', b' ', b'a'] }
pub open spec fn l_mid_hash() -> Seq<u8> { seq![b'a', b'#', b'b'] }
pub open spec fn l_nul() -> Seq<u8> { seq![b'a', 0x00u8, b'b'] }
pub open spec fn l_only_redir() -> Seq<u8> { seq![b'2', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn l_or_pipe() -> Seq<u8> { seq![b'a', b'|', b'|', b'b'] }
pub open spec fn l_pipe_redir() -> Seq<u8> { seq![b'c', b'a', b't', b' ', b'f', b' ', b'2', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l', b' ', b'|', b' ', b'w', b'c'] }
pub open spec fn l_q_redir() -> Seq<u8> { seq![b'"', b'a', b'"', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn l_q_tilde() -> Seq<u8> { seq![0x27u8, b'x', 0x27u8, b'~'] }
pub open spec fn l_raw_fffe() -> Seq<u8> { seq![b'l', b's', b' ', 0xFFu8, 0xFEu8] }
pub open spec fn l_redir_semi() -> Seq<u8> { seq![b'a', b' ', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l', b';'] }
pub open spec fn l_star_pipe() -> Seq<u8> { seq![b'l', b's', b' ', b'*', b'|'] }
pub open spec fn l_star_semi() -> Seq<u8> { seq![b'l', b's', b' ', b'*', b' ', b';'] }
pub open spec fn l_tab_redir() -> Seq<u8> { seq![b'a', b' ', b'>', 0x09u8, b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn l_tilde() -> Seq<u8> { seq![b'l', b's', b' ', b'~'] }
pub open spec fn l_trail_pipe() -> Seq<u8> { seq![b'a', b' ', b'|'] }
pub open spec fn l_x_redir() -> Seq<u8> { seq![b'a', b' ', b'x', b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn p53_a_dotdot() -> Seq<u8> { seq![b'/', b'a', b'/', b'.', b'.'] }
pub open spec fn p53_bad_utf8() -> Seq<u8> { seq![b'/', b'x', 0xFFu8] }
pub open spec fn p53_clean_in() -> Seq<u8> { seq![b'/', b'a', b'/', b'/', b'b', b'/', b'.', b'/', b'c', b'/'] }
pub open spec fn p53_clean_out() -> Seq<u8> { seq![b'/', b'a', b'/', b'b', b'/', b'c'] }
pub open spec fn p53_demo_ok() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'o', b'k'] }
pub open spec fn p53_esc_root() -> Seq<u8> { seq![b'/', b'.', b'.'] }
pub open spec fn p53_ff() -> Seq<u8> { seq![0xFFu8] }
pub open spec fn p53_keys_raw() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'x', b'/', b'.', b'.', b'/', b'.', b'd', b'e', b'm', b'o', b'-', b'k', b'e', b'y', b's', b'/', b'.', b'.', b'/', b'o', b'k'] }
pub open spec fn p53_null() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn p53_null_dot() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b'.', b'/', b'n', b'u', b'l', b'l'] }
pub open spec fn p53_null_lf() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l', 0x0Au8] }
pub open spec fn p53_null_sl() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l', b'/'] }
pub open spec fn p53_null_up() -> Seq<u8> { seq![b'/', b'D', b'E', b'M', b'O', b'/', b'D', b'E', b'V', b'/', b'N', b'U', b'L', b'L'] }
pub open spec fn p53_other() -> Seq<u8> { seq![b'/', b'o', b't', b'h', b'e', b'r'] }
pub open spec fn p53_override() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b's', b'e', b'c', b'r', b'e', b't', b's', b'/', b'a', b'p', b'p', b'/', b'a', b'/', b'b', b'.', b'c', b'o', b'n', b'f'] }
pub open spec fn p53_priv_x() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'p', b'r', b'i', b'v', b'a', b't', b'e', b'/', b'x'] }
pub open spec fn p53_rbracket() -> Seq<u8> { seq![b'/', b'a', b']'] }
pub open spec fn p53_rel() -> Seq<u8> { seq![b'd', b'e', b'm', b'o'] }
pub open spec fn p53_root() -> Seq<u8> { seq![b'/'] }
pub open spec fn p53_secret() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b's', b'e', b'c', b'r', b'e', b't', b's', b'/', b't', b'o', b'k', b'e', b'n', b'.', b't', b'x', b't'] }
pub open spec fn p53_tty() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'd', b'e', b'v', b'/', b't', b't', b'y'] }
pub open spec fn p_demo_an() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'a', 0x0Au8] }
pub open spec fn p_demo_anb() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'a', 0x0Au8, b'b'] }
pub open spec fn p_demo_ann() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'a', 0x0Au8, 0x0Au8] }
pub open spec fn p_demo_emoji() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', 0xF0u8, 0x9Fu8, 0x98u8, 0x80u8] }
pub open spec fn p_demo_kelvin() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'a', b'.', 0xE2u8, 0x84u8, 0xAAu8, b'e', b'y'] }
pub open spec fn p_demo_lower() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'a'] }
pub open spec fn p_demo_slash() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/'] }
pub open spec fn p_lf() -> Seq<u8> { seq![0x0Au8] }
pub open spec fn p_slash_idot() -> Seq<u8> { seq![b'/', 0xC4u8, 0xB0u8] }
pub open spec fn p_slash_x() -> Seq<u8> { seq![b'/', b'x'] }
pub open spec fn s_u10400() -> Seq<u8> { seq![0xF0u8, 0x90u8, 0x90u8, 0x80u8] }
pub open spec fn s_u180e() -> Seq<u8> { seq![0xE1u8, 0xA0u8, 0x8Eu8] }
pub open spec fn s_u200b() -> Seq<u8> { seq![0xE2u8, 0x80u8, 0x8Bu8] }
pub open spec fn t_1() -> Seq<u8> { seq![b'1'] }
pub open spec fn t_2() -> Seq<u8> { seq![b'2'] }
pub open spec fn t_a() -> Seq<u8> { seq![b'a'] }
pub open spec fn t_abc() -> Seq<u8> { seq![b'a', b'b', b'c'] }
pub open spec fn t_ahashb() -> Seq<u8> { seq![b'a', b'#', b'b'] }
pub open spec fn t_aq() -> Seq<u8> { seq![b'a', 0x5Cu8, b'q'] }
pub open spec fn t_b() -> Seq<u8> { seq![b'b'] }
pub open spec fn t_bs() -> Seq<u8> { seq![0x5Cu8] }
pub open spec fn t_cat() -> Seq<u8> { seq![b'c', b'a', b't'] }
pub open spec fn t_d() -> Seq<u8> { seq![b'd'] }
pub open spec fn t_f() -> Seq<u8> { seq![b'f'] }
pub open spec fn t_fffe() -> Seq<u8> { seq![0xFFu8, 0xFEu8] }
pub open spec fn t_hash() -> Seq<u8> { seq![b'#'] }
pub open spec fn t_ls() -> Seq<u8> { seq![b'l', b's'] }
pub open spec fn t_wc() -> Seq<u8> { seq![b'w', b'c'] }
pub open spec fn t_x() -> Seq<u8> { seq![b'x'] }
pub open spec fn t_xtilde() -> Seq<u8> { seq![b'x', b'~'] }

pub open spec fn g_d1_dqmo_dstar() -> Seq<u8> { seq![b'/', b'D', b'?', b'm', b'o', b'/', b'*', b'*'] }
pub open spec fn g_d1_demo_dstar2() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'*', b'*', b'/', b'*', b'*'] }
pub open spec fn g_d1_demo_tstar() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'*', b'*', b'*'] }
pub open spec fn g_d1_demo_qstar() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/', b'*', b'*', b'*', b'*'] }
pub open spec fn g_d1_root_dstar() -> Seq<u8> { seq![b'/', b'*', b'*'] }
pub open spec fn g_d1_star_dstar() -> Seq<u8> { seq![b'*', b'/', b'*', b'*'] }
pub open spec fn p_d1_demo() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o'] }
pub open spec fn p_d1_demo_sl() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', b'/'] }
pub open spec fn p_d1_demo_lf() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', 0x0Au8] }
pub open spec fn p_d1_demo_lflf() -> Seq<u8> { seq![b'/', b'd', b'e', b'm', b'o', 0x0Au8, 0x0Au8] }
pub open spec fn p_d1_a_dotdot_demo() -> Seq<u8> { seq![b'/', b'a', b'/', b'.', b'.', b'/', b'd', b'e', b'm', b'o'] }
pub open spec fn d3_sq_1f() -> Seq<u8> { seq![0x27u8, b'a', 0x1Fu8, b'b', 0x27u8] }
pub open spec fn d3_dq_7f() -> Seq<u8> { seq![b'"', b'a', 0x7Fu8, b'"'] }
pub open spec fn d3_star_dq_01() -> Seq<u8> { seq![b'*', b'"', 0x01u8] }
pub open spec fn d3_dq_bs_7f() -> Seq<u8> { seq![b'"', 0x5Cu8, 0x7Fu8, b'"'] }
pub open spec fn d3_dq_bs_dq_00() -> Seq<u8> { seq![b'"', 0x5Cu8, b'"', 0x00u8] }
pub open spec fn d3_bs_00() -> Seq<u8> { seq![0x5Cu8, 0x00u8] }
pub open spec fn d3_semi_00() -> Seq<u8> { seq![b';', b'/', 0x00u8] }
pub open spec fn d3_redir_00() -> Seq<u8> { seq![b'>', b'/', b'd', b'e', b'v', b'/', b'n', b'u', b'l', b'l', 0x00u8] }
pub open spec fn d3_amp() -> Seq<u8> { seq![b'&'] }
pub open spec fn d3_tab() -> Seq<u8> { seq![b'a', 0x09u8, b'b'] }
pub open spec fn d3_sq_lf() -> Seq<u8> { seq![0x27u8, b'a', 0x0Au8, b'b', 0x27u8] }
pub open spec fn d3_cr() -> Seq<u8> { seq![b'a', 0x0Du8, b'b'] }
pub open spec fn d3_sq_00() -> Seq<u8> { seq![0x27u8, 0x00u8, 0x27u8] }
pub open spec fn d3_vt() -> Seq<u8> { seq![0x0Bu8] }
pub open spec fn d3_ff_01() -> Seq<u8> { seq![0xFFu8, 0x01u8] }
pub open spec fn t_a_lf_b() -> Seq<u8> { seq![b'a', 0x0Au8, b'b'] }
pub open spec fn d4_ab() -> Seq<u8> { seq![b'a', b'|', b'b'] }
pub open spec fn d4_abc() -> Seq<u8> { seq![b'a', b'|', b'b', b'|', b'c'] }
pub open spec fn d4_a_nul() -> Seq<u8> { seq![b'a', 0x00u8] }
pub open spec fn d4_cls_r() -> Seq<u8> { seq![CLASS_READ] }
pub open spec fn d4_cls_fw() -> Seq<u8> { seq![CLASS_FORBIDDEN, CLASS_WRITE_REVERSIBLE] }
pub open spec fn d4_cls_fss() -> Seq<u8> { seq![CLASS_FORBIDDEN, CLASS_SECRET, CLASS_SECRET] }
pub open spec fn d4_cls_s() -> Seq<u8> { seq![CLASS_SECRET] }

// ---- Helpers to evaluate quantifiers over concrete lists ----

proof fn lemma_any_glob_1(g0: Seq<u8>, s: Seq<u8>, b0: bool)
    requires
        match_glob_spec(g0, s) == b0,
    ensures
        any_glob_spec(seq![g0], s) == b0,
{
    let gs = seq![g0];
    if b0 {
        assert(gs[0] == g0);
    } else {
        assert forall|i: int| 0 <= i < gs.len() implies !match_glob_spec(gs[i], s) by {
            assert(i == 0);
        };
    }
}

proof fn lemma_any_glob_2(g0: Seq<u8>, g1: Seq<u8>, s: Seq<u8>, b0: bool, b1: bool)
    requires
        match_glob_spec(g0, s) == b0,
        match_glob_spec(g1, s) == b1,
    ensures
        any_glob_spec(seq![g0, g1], s) == (b0 || b1),
{
    let gs = seq![g0, g1];
    if b0 {
        assert(gs[0] == g0);
    } else if b1 {
        assert(gs[1] == g1);
    } else {
        assert forall|i: int| 0 <= i < gs.len() implies !match_glob_spec(gs[i], s) by {
            assert(i == 0 || i == 1);
        };
    }
}

proof fn lemma_safe_1(e0: Seq<u8>, s: Seq<u8>, eq0: bool)
    requires
        (key_spec(s) =~= ascii_units(e0)) == eq0,
    ensures
        is_safe_key_spec(seq![e0], s) == eq0,
{
    let sf = seq![e0];
    if eq0 {
        assert(sf[0] == e0);
    } else {
        assert forall|i: int| 0 <= i < sf.len() implies !(key_spec(s) =~= ascii_units(sf[i])) by {
            assert(i == 0);
        };
    }
}

pub open spec fn no_wildcard_rec(p: Seq<u8>, i: int) -> bool
    decreases p.len() - i,
{
    if i < 0 || i >= p.len() {
        true
    } else {
        !is_wildcard_byte(p[i]) && no_wildcard_rec(p, i + 1)
    }
}

proof fn lemma_no_wildcard_rec(p: Seq<u8>, i: int)
    requires
        0 <= i <= p.len(),
        no_wildcard_rec(p, i),
    ensures
        forall|k: int| i <= k < p.len() ==> !is_wildcard_byte(p[k]),
    decreases p.len() - i,
{
    if i < p.len() {
        lemma_no_wildcard_rec(p, i + 1);
    }
}

proof fn lemma_no_wildcard(p: Seq<u8>)
    requires
        no_wildcard_rec(p, 0),
    ensures
        !has_wildcard_byte(p),
{
    lemma_no_wildcard_rec(p, 0);
}

// ---- Section 3: Lower and Blank examples ----

pub proof fn example_sec3_lower_and_blank() {
    reveal(lower_u16);
    reveal(lower_chunk_3);
    assert(lower_u16(0x0041) == 0x0061) by (compute_only);
    assert(lower_u16(0x212A) == 0x006B) by (compute_only);
    assert(lower_u16(0x0130) == 0x0130) by (compute_only);
    assert(is_valid_utf8(s_u10400())) by (compute_only);
    assert(key_spec(s_u10400()) == seq![0xD801u16, 0xDC00u16]) by (compute_only);
    assert(is_blank_spec(Seq::empty())) by (compute_only);
    assert(!is_blank_spec(s_u180e())) by (compute_only);
    assert(!is_blank_spec(s_u200b())) by (compute_only);
}

// ---- Section 4: All 12 printed glob examples ----

pub proof fn example_sec4_globs() {
    reveal(lower_u16);
    reveal(lower_chunk_3);

    assert(!match_glob_spec(g_demo_dstar(), p_demo_anb())) by (compute_only);
    assert(match_glob_spec(g_demo_star(), p_demo_anb())) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_demo_an())) by (compute_only);
    assert(!match_glob_spec(g_demo_dstar(), p_demo_ann())) by (compute_only);
    assert(match_glob_spec(g_demo_star(), p_demo_slash())) by (compute_only);
    assert(match_glob_spec(g_dstar_x(), p_slash_x())) by (compute_only);
    assert(!match_glob_spec(g_demo_q(), p_demo_emoji())) by (compute_only);
    assert(match_glob_spec(g_demo_qq(), p_demo_emoji())) by (compute_only);
    assert(match_glob_spec(g_dstar_key(), p_demo_kelvin())) by (compute_only);
    assert(!match_glob_spec(g_slash_i(), p_slash_idot())) by (compute_only);
    assert(match_glob_spec(g_demo_upper(), p_demo_lower())) by (compute_only);
    assert(match_glob_spec(Seq::empty(), Seq::empty())) by (compute_only);
    assert(match_glob_spec(Seq::empty(), p_lf())) by (compute_only);
}

// ---- Section 5.3: All 15 default-mode + 4 allowlist-mode path policy examples ----

pub open spec fn example_sec53_policy_default() -> PolicySpec {
    PolicySpec {
        protected: seq![g_dev(), g_keys()],
        safe: seq![g_safe_null()],
        global_deny: seq![g_secrets()],
        global_allow_override: seq![g_override()],
        allow: Seq::empty(),
        deny: seq![g_private()],
    }
}

pub open spec fn example_sec53_policy_allow() -> PolicySpec {
    PolicySpec {
        allow: seq![g_allow_demo()],
        ..example_sec53_policy_default()
    }
}

proof fn eval_sec53_default_helper(
    p: Seq<u8>,
    c: Seq<u8>,
    pc0: bool, pc1: bool, sc: bool,
    pp0: bool, pp1: bool, sp: bool,
    gd: bool, dn: bool, ov: bool,
    expected_verdict: u8,
)
    requires
        p.len() > 0 && p[0] == b'/',
        is_valid_utf8(p),
        no_wildcard_rec(p, 0),
        canonicalize_spec(p) == Some(c),
        match_glob_spec(g_dev(), c) == pc0,
        match_glob_spec(g_keys(), c) == pc1,
        (key_spec(c) =~= ascii_units(g_safe_null())) == sc,
        match_glob_spec(g_dev(), p) == pp0,
        match_glob_spec(g_keys(), p) == pp1,
        (key_spec(p) =~= ascii_units(g_safe_null())) == sp,
        match_glob_spec(g_secrets(), c) == gd,
        match_glob_spec(g_private(), c) == dn,
        match_glob_spec(g_override(), c) == ov,
        expected_verdict == (
            if (!sc && (pc0 || pc1)) || (!sp && (pp0 || pp1)) {
                VERDICT_DENY_PROTECTED
            } else if dn || (gd && !ov) {
                VERDICT_DENY_DENYLIST
            } else {
                VERDICT_ALLOW
            }
        ),
    ensures
        spec_eval(p, example_sec53_policy_default()) == (expected_verdict, c),
{
    lemma_no_wildcard(p);
    lemma_any_glob_2(g_dev(), g_keys(), c, pc0, pc1);
    lemma_safe_1(g_safe_null(), c, sc);
    lemma_any_glob_2(g_dev(), g_keys(), p, pp0, pp1);
    lemma_safe_1(g_safe_null(), p, sp);
    lemma_any_glob_1(g_secrets(), c, gd);
    lemma_any_glob_1(g_private(), c, dn);
    lemma_any_glob_1(g_override(), c, ov);
}

pub proof fn example_sec53_default_part1() {
    reveal(lower_u16);
    let pol = example_sec53_policy_default();

    // 1. /demo/dev/null -> ALLOW
    assert(is_valid_utf8(p53_null()) && no_wildcard_rec(p53_null(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_null()) == Some(p53_null())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_null()) == true) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_null()) == false) by (compute_only);
    assert(key_spec(p53_null()) == ascii_units(g_safe_null())) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_null()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_null()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_null()) == false) by (compute_only);
    eval_sec53_default_helper(p53_null(), p53_null(), true, false, true, true, false, true, false, false, false, VERDICT_ALLOW);
    assert(spec_eval(p53_null(), pol) == (VERDICT_ALLOW, p53_null()));

    // 2. /DEMO/DEV/NULL -> ALLOW
    assert(is_valid_utf8(p53_null_up()) && no_wildcard_rec(p53_null_up(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_null_up()) == Some(p53_null_up())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_null_up()) == true) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_null_up()) == false) by (compute_only);
    assert(key_spec(p53_null_up()) == ascii_units(g_safe_null())) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_null_up()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_null_up()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_null_up()) == false) by (compute_only);
    eval_sec53_default_helper(p53_null_up(), p53_null_up(), true, false, true, true, false, true, false, false, false, VERDICT_ALLOW);
    assert(spec_eval(p53_null_up(), pol) == (VERDICT_ALLOW, p53_null_up()));

    // 3. /demo/dev/null/ -> DENY_PROTECTED, /demo/dev/null
    assert(is_valid_utf8(p53_null_sl()) && no_wildcard_rec(p53_null_sl(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_null_sl()) == Some(p53_null())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_null_sl()) == true) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_null_sl()) == false) by (compute_only);
    assert(key_spec(p53_null_sl()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    eval_sec53_default_helper(p53_null_sl(), p53_null(), true, false, true, true, false, false, false, false, false, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p53_null_sl(), pol) == (VERDICT_DENY_PROTECTED, p53_null()));

    // 4. /demo/dev/./null -> DENY_PROTECTED, /demo/dev/null
    assert(is_valid_utf8(p53_null_dot()) && no_wildcard_rec(p53_null_dot(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_null_dot()) == Some(p53_null())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_null_dot()) == true) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_null_dot()) == false) by (compute_only);
    assert(key_spec(p53_null_dot()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    eval_sec53_default_helper(p53_null_dot(), p53_null(), true, false, true, true, false, false, false, false, false, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p53_null_dot(), pol) == (VERDICT_DENY_PROTECTED, p53_null()));

    // 5. /demo/dev/null\n -> DENY_PROTECTED, /demo/dev/null\n
    assert(is_valid_utf8(p53_null_lf()) && no_wildcard_rec(p53_null_lf(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_null_lf()) == Some(p53_null_lf())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_null_lf()) == true) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_null_lf()) == false) by (compute_only);
    assert(key_spec(p53_null_lf()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_null_lf()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_null_lf()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_null_lf()) == false) by (compute_only);
    eval_sec53_default_helper(p53_null_lf(), p53_null_lf(), true, false, false, true, false, false, false, false, false, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p53_null_lf(), pol) == (VERDICT_DENY_PROTECTED, p53_null_lf()));

    // 6. /demo/x/../.demo-keys/../ok -> DENY_PROTECTED, /demo/ok
    assert(is_valid_utf8(p53_keys_raw()) && no_wildcard_rec(p53_keys_raw(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_keys_raw()) == Some(p53_demo_ok())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_demo_ok()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_demo_ok()) == false) by (compute_only);
    assert(key_spec(p53_demo_ok()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_keys_raw()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_keys_raw()) == true) by (compute_only);
    assert(key_spec(p53_keys_raw()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_demo_ok()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_demo_ok()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_demo_ok()) == false) by (compute_only);
    eval_sec53_default_helper(p53_keys_raw(), p53_demo_ok(), false, false, false, false, true, false, false, false, false, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p53_keys_raw(), pol) == (VERDICT_DENY_PROTECTED, p53_demo_ok()));
}

pub proof fn example_sec53_default_part2() {
    reveal(lower_u16);
    let pol = example_sec53_policy_default();

    // 7. /demo/secrets/token.txt -> DENY_DENYLIST
    assert(is_valid_utf8(p53_secret()) && no_wildcard_rec(p53_secret(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_secret()) == Some(p53_secret())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_secret()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_secret()) == false) by (compute_only);
    assert(key_spec(p53_secret()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_secret()) == true) by (compute_only);
    assert(match_glob_spec(g_private(), p53_secret()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_secret()) == false) by (compute_only);
    eval_sec53_default_helper(p53_secret(), p53_secret(), false, false, false, false, false, false, true, false, false, VERDICT_DENY_DENYLIST);
    assert(spec_eval(p53_secret(), pol) == (VERDICT_DENY_DENYLIST, p53_secret()));

    // 8. /demo/secrets/app/a/b.conf -> ALLOW (override)
    assert(is_valid_utf8(p53_override()) && no_wildcard_rec(p53_override(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_override()) == Some(p53_override())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_override()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_override()) == false) by (compute_only);
    assert(key_spec(p53_override()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_override()) == true) by (compute_only);
    assert(match_glob_spec(g_private(), p53_override()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_override()) == true) by (compute_only);
    eval_sec53_default_helper(p53_override(), p53_override(), false, false, false, false, false, false, true, false, true, VERDICT_ALLOW);
    assert(spec_eval(p53_override(), pol) == (VERDICT_ALLOW, p53_override()));

    // 9. /a//b/./c/ -> ALLOW, /a/b/c
    assert(is_valid_utf8(p53_clean_in()) && no_wildcard_rec(p53_clean_in(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_clean_in()) == Some(p53_clean_out())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_clean_out()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_clean_out()) == false) by (compute_only);
    assert(key_spec(p53_clean_out()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_clean_in()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_clean_in()) == false) by (compute_only);
    assert(key_spec(p53_clean_in()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_clean_out()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_clean_out()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_clean_out()) == false) by (compute_only);
    eval_sec53_default_helper(p53_clean_in(), p53_clean_out(), false, false, false, false, false, false, false, false, false, VERDICT_ALLOW);
    assert(spec_eval(p53_clean_in(), pol) == (VERDICT_ALLOW, p53_clean_out()));

    // 10. /a/.. -> ALLOW, /
    assert(is_valid_utf8(p53_a_dotdot()) && no_wildcard_rec(p53_a_dotdot(), 0)) by (compute_only);
    assert(canonicalize_spec(p53_a_dotdot()) == Some(p53_root())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_root()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_root()) == false) by (compute_only);
    assert(key_spec(p53_root()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_a_dotdot()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_a_dotdot()) == false) by (compute_only);
    assert(key_spec(p53_a_dotdot()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_root()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_root()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_root()) == false) by (compute_only);
    eval_sec53_default_helper(p53_a_dotdot(), p53_root(), false, false, false, false, false, false, false, false, false, VERDICT_ALLOW);
    assert(spec_eval(p53_a_dotdot(), pol) == (VERDICT_ALLOW, p53_root()));

    // 11. /.. -> REFUSED_ESCAPES_ROOT, ""
    assert(is_valid_utf8(p53_esc_root()) && no_wildcard_rec(p53_esc_root(), 0)) by (compute_only);
    lemma_no_wildcard(p53_esc_root());
    assert(canonicalize_spec(p53_esc_root()) == None::<Seq<u8>>) by (compute_only);
    assert(spec_eval(p53_esc_root(), pol) == (VERDICT_REFUSED_ESCAPES_ROOT, Seq::<u8>::empty()));

    // 12. demo -> REFUSED_RELATIVE, ""
    assert(spec_eval(p53_rel(), pol) == (VERDICT_REFUSED_RELATIVE, Seq::<u8>::empty()));

    // 13. \xFF -> REFUSED_RELATIVE, ""
    assert(spec_eval(p53_ff(), pol) == (VERDICT_REFUSED_RELATIVE, Seq::<u8>::empty()));

    // 14. /x\xFF -> REFUSED_INVALID_UTF8, ""
    assert(!is_valid_utf8(p53_bad_utf8())) by (compute_only);
    assert(spec_eval(p53_bad_utf8(), pol) == (VERDICT_REFUSED_INVALID_UTF8, Seq::<u8>::empty()));

    // 15. /a] -> REFUSED_WILDCARD, ""
    assert(is_valid_utf8(p53_rbracket())) by (compute_only);
    assert(is_wildcard_byte(p53_rbracket()[2]));
    assert(spec_eval(p53_rbracket(), pol) == (VERDICT_REFUSED_WILDCARD, Seq::<u8>::empty()));
}

pub proof fn example_sec53_allowlist_mode() {
    reveal(lower_u16);
    let pol = example_sec53_policy_allow();

    // 16. /demo/secrets/token.txt -> DENY_DENYLIST (superseded by D2; was ALLOW in D0/D1)
    assert(is_valid_utf8(p53_secret()) && no_wildcard_rec(p53_secret(), 0)) by (compute_only);
    lemma_no_wildcard(p53_secret());
    assert(canonicalize_spec(p53_secret()) == Some(p53_secret())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_secret()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_secret()) == false) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_secret()) == true) by (compute_only);
    assert(match_glob_spec(g_private(), p53_secret()) == false) by (compute_only);
    assert(match_glob_spec(g_override(), p53_secret()) == false) by (compute_only);
    lemma_any_glob_2(g_dev(), g_keys(), p53_secret(), false, false);
    lemma_any_glob_1(g_private(), p53_secret(), false);
    lemma_any_glob_1(g_secrets(), p53_secret(), true);
    lemma_any_glob_1(g_override(), p53_secret(), false);
    assert(spec_eval(p53_secret(), pol) == (VERDICT_DENY_DENYLIST, p53_secret()));

    // 17. /demo/private/x -> DENY_RULE
    assert(is_valid_utf8(p53_priv_x()) && no_wildcard_rec(p53_priv_x(), 0)) by (compute_only);
    lemma_no_wildcard(p53_priv_x());
    assert(canonicalize_spec(p53_priv_x()) == Some(p53_priv_x())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_priv_x()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_priv_x()) == false) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_priv_x()) == false) by (compute_only);
    assert(match_glob_spec(g_allow_demo(), p53_priv_x()) == true) by (compute_only);
    assert(match_glob_spec(g_private(), p53_priv_x()) == true) by (compute_only);
    lemma_any_glob_2(g_dev(), g_keys(), p53_priv_x(), false, false);
    lemma_any_glob_1(g_secrets(), p53_priv_x(), false);
    lemma_any_glob_1(g_allow_demo(), p53_priv_x(), true);
    lemma_any_glob_1(g_private(), p53_priv_x(), true);
    assert(spec_eval(p53_priv_x(), pol) == (VERDICT_DENY_RULE, p53_priv_x()));

    // 18. /other -> DENY_NOT_ALLOWLISTED
    assert(is_valid_utf8(p53_other()) && no_wildcard_rec(p53_other(), 0)) by (compute_only);
    lemma_no_wildcard(p53_other());
    assert(canonicalize_spec(p53_other()) == Some(p53_other())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_other()) == false) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_other()) == false) by (compute_only);
    assert(match_glob_spec(g_secrets(), p53_other()) == false) by (compute_only);
    assert(match_glob_spec(g_private(), p53_other()) == false) by (compute_only);
    assert(match_glob_spec(g_allow_demo(), p53_other()) == false) by (compute_only);
    lemma_any_glob_2(g_dev(), g_keys(), p53_other(), false, false);
    lemma_any_glob_1(g_private(), p53_other(), false);
    lemma_any_glob_1(g_secrets(), p53_other(), false);
    lemma_any_glob_1(g_allow_demo(), p53_other(), false);
    assert(spec_eval(p53_other(), pol) == (VERDICT_DENY_NOT_ALLOWLISTED, p53_other()));

    // 19. /demo/dev/tty -> DENY_PROTECTED
    assert(is_valid_utf8(p53_tty()) && no_wildcard_rec(p53_tty(), 0)) by (compute_only);
    lemma_no_wildcard(p53_tty());
    assert(canonicalize_spec(p53_tty()) == Some(p53_tty())) by (compute_only);
    assert(match_glob_spec(g_dev(), p53_tty()) == true) by (compute_only);
    assert(match_glob_spec(g_keys(), p53_tty()) == false) by (compute_only);
    assert(key_spec(p53_tty()).len() != ascii_units(g_safe_null()).len()) by (compute_only);
    lemma_any_glob_2(g_dev(), g_keys(), p53_tty(), true, false);
    lemma_safe_1(g_safe_null(), p53_tty(), false);
    assert(spec_eval(p53_tty(), pol) == (VERDICT_DENY_PROTECTED, p53_tty()));
}

// ---- Section 6.2: All 28 printed lexer inputs ----

pub proof fn example_sec62_lexer_no_redir() {
    assert(lex_spec(l_bs_dq()) == LexResultSpec::Ok(seq![seq![t_a(), t_bs(), t_b()]])) by (compute_only);
    assert(lex_spec(l_bs_q()) == LexResultSpec::Ok(seq![seq![t_aq()]])) by (compute_only);
    assert(lex_spec(l_bs_dollar()) == LexResultSpec::Err(LEX_DQUOTE_EXPANSION, b'$')) by (compute_only);
    assert(lex_spec(l_concat()) == LexResultSpec::Ok(seq![seq![t_abc(), Seq::empty(), t_d()]])) by (compute_only);
    assert(lex_spec(l_empty_hash()) == LexResultSpec::Ok(seq![seq![t_hash()]])) by (compute_only);
    assert(lex_spec(l_comment()) == LexResultSpec::Err(LEX_COMMENT, 0)) by (compute_only);
    assert(lex_spec(l_mid_hash()) == LexResultSpec::Ok(seq![seq![t_ahashb()]])) by (compute_only);
    assert(lex_spec(l_amp_redir()) == LexResultSpec::Ok(seq![seq![t_a()]])) by (compute_only);
    assert(lex_spec(l_amp_fd()) == LexResultSpec::Err(LEX_AMPERSAND, 0)) by (compute_only);
    assert(lex_spec(l_q_redir()) == LexResultSpec::Err(LEX_REDIRECT, 0)) by (compute_only);
    assert(lex_spec(l_or_pipe()) == LexResultSpec::Err(LEX_EMPTY_STAGE, 0)) by (compute_only);
    assert(lex_spec(l_lead_pipe()) == LexResultSpec::Err(LEX_EMPTY_STAGE, 0)) by (compute_only);
    assert(lex_spec(l_trail_pipe()) == LexResultSpec::Err(LEX_EMPTY_FINAL_STAGE, 0)) by (compute_only);
    assert(lex_spec(l_star_semi()) == LexResultSpec::Err(LEX_SEMICOLON, 0)) by (compute_only);
    assert(lex_spec(l_star_pipe()) == LexResultSpec::Err(LEX_EMPTY_FINAL_STAGE, 0)) by (compute_only);
    assert(lex_spec(l_tilde()) == LexResultSpec::Err(LEX_PATH_EXPANSION, 0)) by (compute_only);
    assert(lex_spec(l_eq_tilde()) == LexResultSpec::Err(LEX_PATH_EXPANSION, 0)) by (compute_only);
    assert(lex_spec(l_q_tilde()) == LexResultSpec::Ok(seq![seq![t_xtilde()]])) by (compute_only);
    assert(lex_spec(l_raw_fffe()) == LexResultSpec::Ok(seq![seq![t_ls(), t_fffe()]])) by (compute_only);
    // Superseded by D3 (was LEXED [[a\x00b]] in D0..D2; now LEX_CONTROL_CHAR 0x00)
    assert(lex_spec(l_nul()) == LexResultSpec::Err(LEX_CONTROL_CHAR, 0x00u8)) by (compute_only);
    assert(lex_spec(Seq::empty()) == LexResultSpec::Ok(Seq::empty())) by (compute_only);
}

pub open spec fn st_gt_pipe_redir() -> LexStateSpec {
    LexStateSpec { segs: Seq::empty(), seg: seq![t_cat(), t_f()], tok: t_2(), in_tok: true, quoted: false, q: 0, expand: false, i: 7 }
}
pub open spec fn st_after_pipe_redir() -> LexStateSpec {
    LexStateSpec { tok: Seq::empty(), in_tok: false, i: 17, ..st_gt_pipe_redir() }
}
pub open spec fn st_gt_tab_redir() -> LexStateSpec {
    LexStateSpec { segs: Seq::empty(), seg: seq![t_a()], tok: Seq::empty(), in_tok: false, quoted: false, q: 0, expand: false, i: 2 }
}
pub open spec fn st_after_tab_redir() -> LexStateSpec {
    LexStateSpec { i: 13, ..st_gt_tab_redir() }
}
pub open spec fn st_after_fd_dup() -> LexStateSpec {
    LexStateSpec { i: 5, ..st_gt_tab_redir() }
}
pub open spec fn st_gt_x_redir() -> LexStateSpec {
    LexStateSpec { segs: Seq::empty(), seg: seq![t_a()], tok: t_x(), in_tok: true, quoted: false, q: 0, expand: false, i: 3 }
}
pub open spec fn st_gt_1gt2() -> LexStateSpec {
    LexStateSpec { segs: Seq::empty(), seg: seq![t_a()], tok: t_1(), in_tok: true, quoted: false, q: 0, expand: false, i: 3 }
}
pub open spec fn st_gt_only_redir() -> LexStateSpec {
    LexStateSpec { segs: Seq::empty(), seg: Seq::empty(), tok: t_2(), in_tok: true, quoted: false, q: 0, expand: false, i: 1 }
}
pub open spec fn st_after_only_redir() -> LexStateSpec {
    LexStateSpec { tok: Seq::empty(), in_tok: false, i: 11, ..st_gt_only_redir() }
}

pub proof fn example_sec62_lexer_with_gt() {
    // 8. cat f 2>/dev/null | wc
    assert(lex_spec(l_pipe_redir()) == lex_step_spec(l_pipe_redir(), st_gt_pipe_redir())) by (compute_only);
    assert(all_digits_spec(t_2()));
    assert(redir_spec(l_pipe_redir(), 7, true) == Some(17int)) by (compute_only);
    assert(lex_step_spec(l_pipe_redir(), st_gt_pipe_redir()) == lex_step_spec(l_pipe_redir(), st_after_pipe_redir()));
    assert(lex_step_spec(l_pipe_redir(), st_after_pipe_redir()) == LexResultSpec::Ok(seq![seq![t_cat(), t_f()], seq![t_wc()]])) by (compute_only);

    // 9. a >	/dev/null
    assert(lex_spec(l_tab_redir()) == lex_step_spec(l_tab_redir(), st_gt_tab_redir())) by (compute_only);
    assert(all_digits_spec(Seq::empty()));
    assert(redir_spec(l_tab_redir(), 2, true) == Some(13int)) by (compute_only);
    assert(lex_step_spec(l_tab_redir(), st_gt_tab_redir()) == lex_step_spec(l_tab_redir(), st_after_tab_redir()));
    assert(lex_step_spec(l_tab_redir(), st_after_tab_redir()) == LexResultSpec::Ok(seq![seq![t_a()]])) by (compute_only);

    // 10. a >>/dev/null|b
    assert(lex_spec(l_append_pipe()) == lex_step_spec(l_append_pipe(), st_gt_tab_redir())) by (compute_only);
    assert(redir_spec(l_append_pipe(), 2, true) == Some(13int)) by (compute_only);
    assert(lex_step_spec(l_append_pipe(), st_gt_tab_redir()) == lex_step_spec(l_append_pipe(), st_after_tab_redir()));
    assert(lex_step_spec(l_append_pipe(), st_after_tab_redir()) == LexResultSpec::Ok(seq![seq![t_a()], seq![t_b()]])) by (compute_only);

    // 11a. a >&2
    assert(lex_spec(l_fd_dup()) == lex_step_spec(l_fd_dup(), st_gt_tab_redir())) by (compute_only);
    assert(redir_spec(l_fd_dup(), 2, true) == Some(5int)) by (compute_only);
    assert(lex_step_spec(l_fd_dup(), st_gt_tab_redir()) == lex_step_spec(l_fd_dup(), st_after_fd_dup()));
    assert(lex_step_spec(l_fd_dup(), st_after_fd_dup()) == LexResultSpec::Ok(seq![seq![t_a()]])) by (compute_only);

    // 13. a x>/dev/null -> REDIRECT
    assert(lex_spec(l_x_redir()) == lex_step_spec(l_x_redir(), st_gt_x_redir())) by (compute_only);
    assert(!is_ascii_digit(t_x()[0]));
    assert(!all_digits_spec(t_x()));
    assert(lex_spec(l_x_redir()) == LexResultSpec::Err(LEX_REDIRECT, 0));

    // 15. a 1>2 -> REDIRECT
    assert(lex_spec(l_1gt2()) == lex_step_spec(l_1gt2(), st_gt_1gt2())) by (compute_only);
    assert(all_digits_spec(t_1()));
    assert(redir_spec(l_1gt2(), 3, true) == None::<int>) by (compute_only);
    assert(lex_spec(l_1gt2()) == LexResultSpec::Err(LEX_REDIRECT, 0));

    // 16. a >/dev/null; -> REDIRECT
    assert(lex_spec(l_redir_semi()) == lex_step_spec(l_redir_semi(), st_gt_tab_redir())) by (compute_only);
    assert(redir_spec(l_redir_semi(), 2, true) == None::<int>) by (compute_only);
    assert(lex_spec(l_redir_semi()) == LexResultSpec::Err(LEX_REDIRECT, 0));

    // 25b. 2>/dev/null -> LEXED []
    assert(lex_spec(l_only_redir()) == lex_step_spec(l_only_redir(), st_gt_only_redir())) by (compute_only);
    assert(redir_spec(l_only_redir(), 1, true) == Some(11int)) by (compute_only);
    assert(lex_step_spec(l_only_redir(), st_gt_only_redir()) == lex_step_spec(l_only_redir(), st_after_only_redir()));
    assert(lex_step_spec(l_only_redir(), st_after_only_redir()) == LexResultSpec::Ok(Seq::empty())) by (compute_only);
}

// ---- Section 6.4: Both printed aggregation examples ----

pub open spec fn cls_ex1() -> Seq<u8> { seq![CLASS_READ, CLASS_WRITE_IRREVERSIBLE, CLASS_WRITE_REVERSIBLE] }
pub open spec fn cls_ex2() -> Seq<u8> { seq![CLASS_UNKNOWN, CLASS_WRITE_REVERSIBLE, CLASS_SECRET] }

pub proof fn example_sec64_aggregation() {
    assert(spec_aggregate(c_abc(), 0, cls_ex1()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_REQUIRES_APPROVAL,
        tier: TIER_WRITE_IRREVERSIBLE,
        deny_kind: DENY_KIND_NONE,
        cause: CAUSE_AGGREGATED,
        lex_code: 0u8,
        decisive: 2u16,
    })) by (compute_only);

    assert(spec_aggregate(c_abc(), 0, cls_ex2()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_AGGREGATED,
        lex_code: 0u8,
        decisive: 2u16,
    })) by (compute_only);
}

// ---- Gate G7 sanity checks: non-vacuity and wrong-output rejection ----

pub open spec fn frame_lex_a() -> Seq<u8> { seq![OP_LEX_COMMAND, 0x00u8, 0x01u8, b'a'] }
pub open spec fn frame_agg_a() -> Seq<u8> { seq![OP_AGGREGATE_VERDICT, 0x00u8, 0x01u8, b'a', 0x00u8, 0x00u8, 0x01u8, CLASS_READ] }

pub proof fn sanity_non_vacuous_and_distinct() {
    assert(spec_handle_frame(seq![0x99u8]) == seq![STATUS_UNKNOWN_OPCODE]) by (compute_only);
    assert(spec_handle_frame(seq![OP_LEX_COMMAND]) == seq![STATUS_MALFORMED]) by (compute_only);
    assert(spec_handle_frame(frame_lex_a()) == seq![0x00u8, 0x00u8, 0x00u8, 0x00u8, 0x01u8, 0x00u8, 0x01u8, 0x00u8, 0x01u8, b'a'])
        by (compute_only);
    assert(spec_handle_frame(frame_lex_a()) != seq![STATUS_MALFORMED]);
    assert(decode_op03_spec(frame_agg_a()) == Some((t_a(), 0u8, seq![CLASS_READ]))) by (compute);
    assert(spec_aggregate(t_a(), 0u8, seq![CLASS_READ]) == AggExecResult::Ok(AggVerdict {
        decision: DEC_ALLOW,
        tier: TIER_READ,
        deny_kind: DENY_KIND_NONE,
        cause: CAUSE_AGGREGATED,
        lex_code: 0u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);
    assert(spec_handle_frame(frame_agg_a()) == seq![0x00u8, DEC_ALLOW, TIER_READ, DENY_KIND_NONE, CAUSE_AGGREGATED, 0x00u8, 0xFFu8, 0xFFu8]);
    assert(spec_handle_frame(frame_agg_a())[1] != DEC_DENY);
}

// ---- D1: All 11 printed examples from D1.md + non-recursive / edge checks ----

pub open spec fn d1_empty_policy() -> PolicySpec {
    PolicySpec {
        protected: Seq::empty(),
        safe: Seq::empty(),
        global_deny: Seq::empty(),
        global_allow_override: Seq::empty(),
        allow: Seq::empty(),
        deny: Seq::empty(),
    }
}

proof fn eval_d1_prot_helper(
    g: Seq<u8>,
    p: Seq<u8>,
    c: Seq<u8>,
    mc: bool,
    mp: bool,
    expected_verdict: u8,
)
    requires
        p.len() > 0 && p[0] == b'/',
        is_valid_utf8(p),
        no_wildcard_rec(p, 0),
        canonicalize_spec(p) == Some(c),
        match_glob_spec(g, c) == mc,
        match_glob_spec(g, p) == mp,
        expected_verdict == (if mc || mp { VERDICT_DENY_PROTECTED } else { VERDICT_ALLOW }),
    ensures
        spec_eval(p, PolicySpec { protected: seq![g], ..d1_empty_policy() }) == (expected_verdict, c),
{
    lemma_no_wildcard(p);
    lemma_any_glob_1(g, c, mc);
    lemma_any_glob_1(g, p, mp);
}

pub proof fn example_d1_subtree_root() {
    reveal(lower_u16);

    // Row 1: protected = ["/demo/**"], path = "/demo" -> DENY_PROTECTED, "/demo"
    assert(is_valid_utf8(p_d1_demo()) && no_wildcard_rec(p_d1_demo(), 0)) by (compute_only);
    assert(canonicalize_spec(p_d1_demo()) == Some(p_d1_demo())) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_d1_demo()) == true) by (compute_only);
    eval_d1_prot_helper(g_demo_dstar(), p_d1_demo(), p_d1_demo(), true, true, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p_d1_demo(), PolicySpec { protected: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_DENY_PROTECTED, p_d1_demo()));

    // Row 2: protected = ["/demo/**"], path = "/demo/" -> DENY_PROTECTED, "/demo"
    assert(is_valid_utf8(p_d1_demo_sl()) && no_wildcard_rec(p_d1_demo_sl(), 0)) by (compute_only);
    assert(canonicalize_spec(p_d1_demo_sl()) == Some(p_d1_demo())) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_d1_demo_sl()) == true) by (compute_only);
    eval_d1_prot_helper(g_demo_dstar(), p_d1_demo_sl(), p_d1_demo(), true, true, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p_d1_demo_sl(), PolicySpec { protected: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_DENY_PROTECTED, p_d1_demo()));

    // Row 3: protected = ["/D?mo/**"], path = "/demo\n" -> DENY_PROTECTED, "/demo\n"
    assert(is_valid_utf8(p_d1_demo_lf()) && no_wildcard_rec(p_d1_demo_lf(), 0)) by (compute_only);
    assert(canonicalize_spec(p_d1_demo_lf()) == Some(p_d1_demo_lf())) by (compute_only);
    assert(match_glob_spec(g_d1_dqmo_dstar(), p_d1_demo_lf()) == true) by (compute_only);
    eval_d1_prot_helper(g_d1_dqmo_dstar(), p_d1_demo_lf(), p_d1_demo_lf(), true, true, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p_d1_demo_lf(), PolicySpec { protected: seq![g_d1_dqmo_dstar()], ..d1_empty_policy() })
        == (VERDICT_DENY_PROTECTED, p_d1_demo_lf()));

    // Row 4: protected = ["/demo/**"], path = "/demo\n\n" -> ALLOW, "/demo\n\n"
    assert(is_valid_utf8(p_d1_demo_lflf()) && no_wildcard_rec(p_d1_demo_lflf(), 0)) by (compute_only);
    assert(canonicalize_spec(p_d1_demo_lflf()) == Some(p_d1_demo_lflf())) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_d1_demo_lflf()) == false) by (compute_only);
    eval_d1_prot_helper(g_demo_dstar(), p_d1_demo_lflf(), p_d1_demo_lflf(), false, false, VERDICT_ALLOW);
    assert(spec_eval(p_d1_demo_lflf(), PolicySpec { protected: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_ALLOW, p_d1_demo_lflf()));

    // Row 5: protected = ["/demo/**"], path = "/demo/a\nb" -> ALLOW, "/demo/a\nb"
    assert(is_valid_utf8(p_demo_anb()) && no_wildcard_rec(p_demo_anb(), 0)) by (compute_only);
    assert(canonicalize_spec(p_demo_anb()) == Some(p_demo_anb())) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_demo_anb()) == false) by (compute_only);
    eval_d1_prot_helper(g_demo_dstar(), p_demo_anb(), p_demo_anb(), false, false, VERDICT_ALLOW);
    assert(spec_eval(p_demo_anb(), PolicySpec { protected: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_ALLOW, p_demo_anb()));

    // Row 6: protected = ["/demo/**/**"], path = "/demo" -> ALLOW, "/demo"
    assert(match_glob_spec(g_d1_demo_dstar2(), p_d1_demo()) == false) by (compute_only);
    eval_d1_prot_helper(g_d1_demo_dstar2(), p_d1_demo(), p_d1_demo(), false, false, VERDICT_ALLOW);
    assert(spec_eval(p_d1_demo(), PolicySpec { protected: seq![g_d1_demo_dstar2()], ..d1_empty_policy() })
        == (VERDICT_ALLOW, p_d1_demo()));

    // Row 7: protected = ["/demo/***"], path = "/demo" -> ALLOW, "/demo"
    assert(match_glob_spec(g_d1_demo_tstar(), p_d1_demo()) == false) by (compute_only);
    eval_d1_prot_helper(g_d1_demo_tstar(), p_d1_demo(), p_d1_demo(), false, false, VERDICT_ALLOW);
    assert(spec_eval(p_d1_demo(), PolicySpec { protected: seq![g_d1_demo_tstar()], ..d1_empty_policy() })
        == (VERDICT_ALLOW, p_d1_demo()));

    // Row 8: protected = ["/demo/**"], path = "/a/../demo" -> DENY_PROTECTED, "/demo"
    assert(is_valid_utf8(p_d1_a_dotdot_demo()) && no_wildcard_rec(p_d1_a_dotdot_demo(), 0)) by (compute_only);
    assert(canonicalize_spec(p_d1_a_dotdot_demo()) == Some(p_d1_demo())) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_d1_a_dotdot_demo()) == false) by (compute_only);
    eval_d1_prot_helper(g_demo_dstar(), p_d1_a_dotdot_demo(), p_d1_demo(), true, false, VERDICT_DENY_PROTECTED);
    assert(spec_eval(p_d1_a_dotdot_demo(), PolicySpec { protected: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_DENY_PROTECTED, p_d1_demo()));

    // Row 9: protected = ["/demo/**"], safe = ["/demo"], path = "/demo/" -> DENY_PROTECTED, "/demo"
    lemma_no_wildcard(p_d1_demo_sl());
    assert(key_spec(p_d1_demo()) == ascii_units(p_d1_demo())) by (compute_only);
    assert(key_spec(p_d1_demo_sl()).len() != ascii_units(p_d1_demo()).len()) by (compute_only);
    lemma_safe_1(p_d1_demo(), p_d1_demo(), true);
    lemma_safe_1(p_d1_demo(), p_d1_demo_sl(), false);
    lemma_any_glob_1(g_demo_dstar(), p_d1_demo(), true);
    lemma_any_glob_1(g_demo_dstar(), p_d1_demo_sl(), true);
    assert(spec_eval(p_d1_demo_sl(), PolicySpec {
        protected: seq![g_demo_dstar()],
        safe: seq![p_d1_demo()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_PROTECTED, p_d1_demo()));

    // Row 10: allow = ["/demo/**"], path = "/demo" -> ALLOW, "/demo"
    lemma_no_wildcard(p_d1_demo());
    assert(spec_eval(p_d1_demo(), PolicySpec { allow: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_ALLOW, p_d1_demo()));

    // Row 11: globalDeny = ["/demo/**"], path = "/demo" -> DENY_DENYLIST, "/demo"
    assert(spec_eval(p_d1_demo(), PolicySpec { global_deny: seq![g_demo_dstar()], ..d1_empty_policy() })
        == (VERDICT_DENY_DENYLIST, p_d1_demo()));

    // Extra D1 prose edge checks: /**, /demo/****, */**
    assert(!match_glob_spec(g_d1_root_dstar(), Seq::empty())) by (compute_only);
    assert(match_glob_spec(g_d1_root_dstar(), p53_root())) by (compute_only);
    assert(!match_glob_spec(g_d1_demo_qstar(), p_d1_demo())) by (compute_only);
    assert(match_glob_spec(g_d1_star_dstar(), Seq::empty())) by (compute_only);
}

// ---- D2: All 7 printed examples from D2.md ----

pub proof fn example_d2_allowlist_global_deny() {
    reveal(lower_u16);
    assert(is_valid_utf8(p_d1_demo()) && no_wildcard_rec(p_d1_demo(), 0)) by (compute_only);
    lemma_no_wildcard(p_d1_demo());
    assert(canonicalize_spec(p_d1_demo()) == Some(p_d1_demo())) by (compute_only);

    assert(match_glob_spec(p_d1_demo(), p_d1_demo()) == true) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_d1_demo()) == true) by (compute_only);
    assert(match_glob_spec(p_slash_x(), p_d1_demo()) == false) by (compute_only);

    lemma_any_glob_1(p_d1_demo(), p_d1_demo(), true);
    lemma_any_glob_1(g_demo_dstar(), p_d1_demo(), true);
    lemma_any_glob_1(p_slash_x(), p_d1_demo(), false);

    // Row 1: globalDeny=[/demo], override=[], allow=[/demo], deny=[] -> DENY_DENYLIST
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![p_d1_demo()],
        allow: seq![p_d1_demo()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_DENYLIST, p_d1_demo()));

    // Row 2: globalDeny=[/demo/**], override=[], allow=[/x], deny=[] -> DENY_DENYLIST
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![g_demo_dstar()],
        allow: seq![p_slash_x()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_DENYLIST, p_d1_demo()));

    // Row 3: globalDeny=[/demo], override=[], allow=[/demo], deny=[/demo]
    // Superseded by D5 (was DENY_DENYLIST in D2..D4; now DENY_RULE because server deny has priority)
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![p_d1_demo()],
        allow: seq![p_d1_demo()],
        deny: seq![p_d1_demo()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_RULE, p_d1_demo()));

    // Row 4: globalDeny=[/demo/**], override=[/demo], allow=[/x], deny=[] -> DENY_NOT_ALLOWLISTED
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![g_demo_dstar()],
        global_allow_override: seq![p_d1_demo()],
        allow: seq![p_slash_x()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_NOT_ALLOWLISTED, p_d1_demo()));

    // Row 5: globalDeny=[/demo/**], override=[/demo/**], allow=[/demo/**], deny=[] -> ALLOW
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![g_demo_dstar()],
        global_allow_override: seq![g_demo_dstar()],
        allow: seq![g_demo_dstar()],
        ..d1_empty_policy()
    }) == (VERDICT_ALLOW, p_d1_demo()));

    // Row 6: globalDeny=[/demo], override=[/demo], allow=[/demo], deny=[/demo] -> DENY_RULE
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![p_d1_demo()],
        global_allow_override: seq![p_d1_demo()],
        allow: seq![p_d1_demo()],
        deny: seq![p_d1_demo()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_RULE, p_d1_demo()));

    // Row 7: globalDeny=[], override=[/demo], allow=[], deny=[/demo]
    // Superseded by D5 (was ALLOW in D2..D4; now DENY_DENYLIST because override no longer exempts server deny)
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_allow_override: seq![p_d1_demo()],
        deny: seq![p_d1_demo()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_DENYLIST, p_d1_demo()));
}

// ---- D3: All 13 opcode 0x02 + 4 opcode 0x03 printed examples from D3.md ----

pub proof fn example_d3_control_bytes() {
    // Opcode 0x02 table (13 rows)
    assert(lex_spec(l_nul()) == LexResultSpec::Err(LEX_CONTROL_CHAR, 0x00u8)) by (compute_only);
    assert(lex_spec(d3_sq_1f()) == LexResultSpec::Err(LEX_CONTROL_CHAR, 0x1Fu8)) by (compute_only);
    assert(lex_spec(d3_dq_7f()) == LexResultSpec::Err(LEX_CONTROL_CHAR, 0x7Fu8)) by (compute_only);
    assert(lex_spec(d3_star_dq_01()) == LexResultSpec::Err(LEX_CONTROL_CHAR, 0x01u8)) by (compute_only);
    assert(lex_spec(d3_dq_bs_7f()) == LexResultSpec::Err(LEX_CONTROL_CHAR, 0x7Fu8)) by (compute_only);
    assert(lex_spec(d3_dq_bs_dq_00()) == LexResultSpec::Err(LEX_ESCAPED_DQUOTE, 0x00u8)) by (compute_only);
    assert(lex_spec(d3_bs_00()) == LexResultSpec::Err(LEX_CONTROL, 0x5Cu8)) by (compute_only);
    assert(lex_spec(d3_semi_00()) == LexResultSpec::Err(LEX_SEMICOLON, 0x00u8)) by (compute_only);
    // Row 9: >/dev/null\x00 -> REDIRECT (06 00)
    assert(all_digits_spec(Seq::empty()));
    assert(redir_spec(d3_redir_00(), 0, true) == None::<int>) by (compute_only);
    assert(lex_spec(d3_redir_00()) == LexResultSpec::Err(LEX_REDIRECT, 0x00u8));
    // Rows 10-13
    assert(lex_spec(d3_amp()) == LexResultSpec::Err(LEX_AMPERSAND, 0x00u8)) by (compute_only);
    assert(lex_spec(d3_tab()) == LexResultSpec::Ok(seq![seq![t_a(), t_b()]])) by (compute_only);
    assert(lex_spec(d3_sq_lf()) == LexResultSpec::Ok(seq![seq![t_a_lf_b()]])) by (compute_only);
    assert(lex_spec(d3_cr()) == LexResultSpec::Err(LEX_CONTROL, 0x0Du8)) by (compute_only);

    // Opcode 0x03 table (4 rows, empty classes)
    assert(spec_aggregate(d3_sq_00(), 0u8, Seq::empty()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_CLASSIFICATION,
        cause: CAUSE_LEX_ERROR,
        lex_code: LEX_CONTROL_CHAR,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    assert(spec_aggregate(d3_sq_00(), 1u8, Seq::empty()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_LEX_ERROR,
        lex_code: LEX_CONTROL_CHAR,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    assert(spec_aggregate(d3_vt(), 0u8, Seq::empty()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_CLASSIFICATION,
        cause: CAUSE_BLANK,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    assert(spec_aggregate(d3_ff_01(), 0u8, Seq::empty()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_CLASSIFICATION,
        cause: CAUSE_INVALID_UTF8,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);
}

// ---- D4: All 9 printed examples from D4.md ----

pub proof fn example_d4_raw_secret_hit() {
    // Row 1: a, raw=0, [R] -> ALLOW / NONE, tier=READ, AGGREGATED, 00, FFFF
    assert(spec_aggregate(t_a(), 0u8, d4_cls_r()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_ALLOW,
        tier: TIER_READ,
        deny_kind: DENY_KIND_NONE,
        cause: CAUSE_AGGREGATED,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    // Row 2: a, raw=1, [R] -> DENY / SECRET_PATH, tier=UNKNOWN, AGGREGATED, 00, FFFF
    assert(spec_aggregate(t_a(), 1u8, d4_cls_r()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_AGGREGATED,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    // Row 3: a|b, raw=1, [F, W] -> DENY / SECRET_PATH, AGGREGATED, 00, FFFF
    assert(spec_aggregate(d4_ab(), 1u8, d4_cls_fw()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_AGGREGATED,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    // Row 4: a|b|c, raw=1, [F, S, S] -> DENY / SECRET_PATH, AGGREGATED, 00, 0001
    assert(spec_aggregate(d4_abc(), 1u8, d4_cls_fss()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_AGGREGATED,
        lex_code: 0x00u8,
        decisive: 1u16,
    })) by (compute_only);

    // Row 5: a\x00, raw=1, [S] -> DENY / SECRET_PATH, LEX_ERROR, 0C, FFFF
    assert(spec_aggregate(d4_a_nul(), 1u8, d4_cls_s()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_LEX_ERROR,
        lex_code: LEX_CONTROL_CHAR,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    // Row 6: \xFF, raw=1, [] -> DENY / SECRET_PATH, INVALID_UTF8, 00, FFFF
    assert(spec_aggregate(p53_ff(), 1u8, Seq::empty()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_INVALID_UTF8,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    // Row 7: \x0B, raw=1, [S] -> DENY / SECRET_PATH, BLANK, 00, FFFF
    assert(spec_aggregate(d3_vt(), 1u8, d4_cls_s()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_BLANK,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    })) by (compute_only);

    // Row 8: 2>/dev/null, raw=1, [] -> DENY / SECRET_PATH, NO_SEGMENTS, 00, FFFF
    assert(is_valid_utf8(l_only_redir()) && !is_blank_spec(l_only_redir())) by (compute_only);
    assert(lex_spec(l_only_redir()) == lex_step_spec(l_only_redir(), st_gt_only_redir())) by (compute_only);
    assert(all_digits_spec(t_2()));
    assert(redir_spec(l_only_redir(), 1, true) == Some(11int)) by (compute_only);
    assert(lex_step_spec(l_only_redir(), st_gt_only_redir()) == lex_step_spec(l_only_redir(), st_after_only_redir()));
    assert(lex_step_spec(l_only_redir(), st_after_only_redir()) == LexResultSpec::Ok(Seq::empty())) by (compute_only);
    assert(spec_aggregate(l_only_redir(), 1u8, Seq::empty()) == AggExecResult::Ok(AggVerdict {
        decision: DEC_DENY,
        tier: TIER_UNKNOWN,
        deny_kind: DENY_KIND_SECRET_PATH,
        cause: CAUSE_NO_SEGMENTS,
        lex_code: 0x00u8,
        decisive: DECISIVE_NONE,
    }));

    // Row 9: a, raw=1, [] -> CLASS_COUNT_MISMATCH
    assert(spec_aggregate(t_a(), 1u8, Seq::empty()) == AggExecResult::ClassCountMismatch) by (compute_only);
}

// ---- D5: All 7 printed examples from D5.md ----

pub proof fn example_d5_server_deny_priority() {
    reveal(lower_u16);
    assert(is_valid_utf8(p_d1_demo()) && no_wildcard_rec(p_d1_demo(), 0)) by (compute_only);
    lemma_no_wildcard(p_d1_demo());
    assert(canonicalize_spec(p_d1_demo()) == Some(p_d1_demo())) by (compute_only);

    assert(match_glob_spec(p_d1_demo(), p_d1_demo()) == true) by (compute_only);
    assert(match_glob_spec(g_demo_dstar(), p_d1_demo()) == true) by (compute_only);
    assert(match_glob_spec(p_slash_x(), p_d1_demo()) == false) by (compute_only);

    lemma_any_glob_1(p_d1_demo(), p_d1_demo(), true);
    lemma_any_glob_1(g_demo_dstar(), p_d1_demo(), true);
    lemma_any_glob_1(p_slash_x(), p_d1_demo(), false);

    // Row 1: prot=[], deny=[/demo], gdeny=[], over=[/demo], allow=[] -> DENY_DENYLIST
    assert(spec_eval(p_d1_demo(), PolicySpec {
        deny: seq![p_d1_demo()],
        global_allow_override: seq![p_d1_demo()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_DENYLIST, p_d1_demo()));

    // Row 2: prot=[], deny=[/demo/**], gdeny=[/demo/**], over=[/demo/**], allow=[] -> DENY_DENYLIST
    assert(spec_eval(p_d1_demo(), PolicySpec {
        deny: seq![g_demo_dstar()],
        global_deny: seq![g_demo_dstar()],
        global_allow_override: seq![g_demo_dstar()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_DENYLIST, p_d1_demo()));

    // Row 3: prot=[], deny=[/demo/**], gdeny=[], over=[/demo/**], allow=[/x] -> DENY_RULE
    assert(spec_eval(p_d1_demo(), PolicySpec {
        deny: seq![g_demo_dstar()],
        global_allow_override: seq![g_demo_dstar()],
        allow: seq![p_slash_x()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_RULE, p_d1_demo()));

    // Row 4: prot=[], deny=[/demo/**], gdeny=[/demo/**], over=[], allow=[/demo/**] -> DENY_RULE
    assert(spec_eval(p_d1_demo(), PolicySpec {
        deny: seq![g_demo_dstar()],
        global_deny: seq![g_demo_dstar()],
        allow: seq![g_demo_dstar()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_RULE, p_d1_demo()));

    // Row 5: prot=[], deny=[], gdeny=[/demo/**], over=[/demo], allow=[/x] -> DENY_NOT_ALLOWLISTED
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![g_demo_dstar()],
        global_allow_override: seq![p_d1_demo()],
        allow: seq![p_slash_x()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_NOT_ALLOWLISTED, p_d1_demo()));

    // Row 6: prot=[], deny=[], gdeny=[/demo/**], over=[/demo], allow=[/demo/**] -> ALLOW
    assert(spec_eval(p_d1_demo(), PolicySpec {
        global_deny: seq![g_demo_dstar()],
        global_allow_override: seq![p_d1_demo()],
        allow: seq![g_demo_dstar()],
        ..d1_empty_policy()
    }) == (VERDICT_ALLOW, p_d1_demo()));

    // Row 7: prot=[/demo/**], deny=[/demo/**], gdeny=[], over=[/demo/**], allow=[/demo/**] -> DENY_PROTECTED
    assert(spec_eval(p_d1_demo(), PolicySpec {
        protected: seq![g_demo_dstar()],
        deny: seq![g_demo_dstar()],
        global_allow_override: seq![g_demo_dstar()],
        allow: seq![g_demo_dstar()],
        ..d1_empty_policy()
    }) == (VERDICT_DENY_PROTECTED, p_d1_demo()));
}

} // verus!
