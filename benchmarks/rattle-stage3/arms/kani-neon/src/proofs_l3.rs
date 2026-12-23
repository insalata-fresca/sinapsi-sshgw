//! L3 Kani harnesses: exact byte-for-byte functional equivalence between `gate_core::handle_frame`
//! and `spec_model::spec_handle_frame`, plus independent spec validation on printed examples.

use crate::aggregate::{
    CAUSE_AGGREGATED, CAUSE_BLANK, CAUSE_INVALID_UTF8, CAUSE_LEX_ERROR, DECISION_ALLOW,
    DECISION_DENY, DECISION_REQUIRES_APPROVAL, DENY_KIND_CLASSIFICATION, DENY_KIND_NONE,
    DENY_KIND_SECRET_PATH, TIER_READ, TIER_UNKNOWN, TIER_WRITE_IRREVERSIBLE, TIER_WRITE_REVERSIBLE,
};
use crate::lexer::{LEX_AMPERSAND, LEX_EMPTY_FINAL_STAGE, LEX_EMPTY_STAGE, LEX_REDIRECT};
use crate::spec_model::{spec_handle_frame, spec_handle_op02, spec_handle_op03};
use crate::spec_predicates::{spec_glob_match, spec_lower};
use crate::utf8::lower_unit;
use crate::wire::{
    handle_frame, OPCODE_AGGREGATE, OPCODE_EVAL_PATH, OPCODE_LEX_COMMAND,
    STATUS_CLASS_COUNT_MISMATCH, STATUS_MALFORMED, STATUS_OK, STATUS_UNKNOWN_OPCODE,
};

struct FrameBuf<const CAP: usize> {
    buf: [u8; CAP],
    len: usize,
}

impl<const CAP: usize> FrameBuf<CAP> {
    fn new() -> Self {
        Self {
            buf: [0u8; CAP],
            len: 0,
        }
    }
    fn push(&mut self, b: u8) {
        self.buf[self.len] = b;
        self.len += 1;
    }
    fn push_u16(&mut self, v: u16) {
        let be = v.to_be_bytes();
        self.buf[self.len] = be[0];
        self.buf[self.len + 1] = be[1];
        self.len += 2;
    }
    fn push_slice(&mut self, s: &[u8]) {
        let mut i = 0usize;
        while i < s.len() {
            self.buf[self.len + i] = s[i];
            i += 1;
        }
        self.len += s.len();
    }
    fn push_bytes(&mut self, s: &[u8]) {
        self.push_u16(s.len() as u16);
        self.push_slice(s);
    }
    fn as_slice(&self) -> &[u8] {
        &self.buf[..self.len]
    }
}

fn slices_eq(a: &[u8], b: &[u8]) -> bool {
    if a.len() != b.len() {
        return false;
    }
    let mut i = 0usize;
    while i < a.len() {
        if a[i] != b[i] {
            return false;
        }
        i += 1;
    }
    true
}

// =========================================================================
// Independent formal specification validation on printed examples (Gate G11)
// =========================================================================

#[kani::proof]
#[kani::unwind(15)]
fn verify_spec_examples_sec4_a() {
    assert!(!spec_glob_match(b"/demo/**", b"/demo/a\nb"));
    assert!(spec_glob_match(b"/demo/*", b"/demo/a\nb"));
    assert!(spec_glob_match(b"/demo/**", b"/demo/a\n"));
    assert!(!spec_glob_match(b"/demo/**", b"/demo/a\n\n"));
    assert!(spec_glob_match(b"/demo/*", b"/demo/"));
    assert!(spec_glob_match(b"**/x", b"/x"));
    kani::cover!(true, "spec_sec4_a_ok");
}

#[kani::proof]
#[kani::unwind(16)]
fn verify_spec_examples_sec4_b() {
    assert!(!spec_glob_match(b"/demo/?", b"/demo/\xF0\x9F\x98\x80"));
    assert!(spec_glob_match(b"/demo/??", b"/demo/\xF0\x9F\x98\x80"));
    assert!(spec_glob_match(b"**/*.key", b"/demo/a.\xE2\x84\xAAey"));
    assert!(!spec_glob_match(b"/i", b"/\xC4\xB0"));
    assert!(spec_glob_match(b"/DEMO/A", b"/demo/a"));
    assert!(spec_glob_match(b"", b""));
    assert!(spec_glob_match(b"", b"\n"));
    kani::cover!(true, "spec_sec4_b_ok");
}

fn check_sec6_2_case(cmd: &[u8], exp: &[u8]) {
    let mut payload: FrameBuf<32> = FrameBuf::new();
    payload.push_bytes(cmd);
    let got = spec_handle_op02(payload.as_slice());
    assert!(slices_eq(&got, exp));
}

#[kani::proof]
#[kani::unwind(26)]
fn verify_spec_examples_sec6_2_b() {
    check_sec6_2_case(b"a >&2", &[0, 0, 0, 0, 1, 0, 1, 0, 1, b'a']);
    check_sec6_2_case(b"a &>/dev/null", &[0, 0, 0, 0, 1, 0, 1, 0, 1, b'a']);
    check_sec6_2_case(b"a &>&1", &[0, LEX_AMPERSAND, 0]);
    check_sec6_2_case(b"a x>/dev/null", &[0, LEX_REDIRECT, 0]);
    check_sec6_2_case(b"\"a\">/dev/null", &[0, LEX_REDIRECT, 0]);
    check_sec6_2_case(b"a 1>2", &[0, LEX_REDIRECT, 0]);
    check_sec6_2_case(b"a >/dev/null;", &[0, LEX_REDIRECT, 0]);
    check_sec6_2_case(b"a||b", &[0, LEX_EMPTY_STAGE, 0]);
    check_sec6_2_case(b"| a", &[0, LEX_EMPTY_STAGE, 0]);
    check_sec6_2_case(b"a |", &[0, LEX_EMPTY_FINAL_STAGE, 0]);
    kani::cover!(true, "spec_sec6_2_b_ok");
}

#[kani::proof]
#[kani::unwind(10)]
fn verify_spec_examples_sec6_4() {
    let case: u8 = kani::any();
    kani::assume(case < 2);
    kani::cover!(true, "spec_sec6_4_reachable");

    let (classes, exp): (&[u8], &[u8]) = if case == 0 {
        (&[0x00, 0x02, 0x01], &[0, 0x01, 0x02, 0x00, 0x00, 0x00, 0x00, 0x02])
    } else {
        (&[0x04, 0x01, 0x05], &[0, 0x00, 0x03, 0x01, 0x00, 0x00, 0x00, 0x02])
    };
    let mut payload: FrameBuf<16> = FrameBuf::new();
    payload.push_bytes(b"a|b|c");
    payload.push(0);
    payload.push_u16(classes.len() as u16);
    payload.push_slice(classes);

    let got = spec_handle_op03(payload.as_slice());
    assert!(slices_eq(&got, exp));
    kani::cover!(got[1] == DECISION_REQUIRES_APPROVAL, "spec_sec6_4_approval");
    kani::cover!(got[1] == DECISION_DENY, "spec_sec6_4_deny");
}

// =========================================================================
// L3 Functional Equivalence Harnesses
// =========================================================================

/// L3 full-domain equivalence of `lower_unit(u)` over all 65,536 UTF-16 code units (`@cap`).
#[kani::proof]
#[kani::unwind(2)]
fn verify_l3_lower_unit_all_u16() {
    let u: u16 = kani::any();
    kani::cover!(true, "lower_u16_reachable");
    let got = lower_unit(u);
    let exp = spec_lower(u);
    assert_eq!(got, exp);
    kani::cover!(got != u, "lower_u16_folded");
    kani::cover!(got == u, "lower_u16_unchanged");
    kani::cover!(u == 0x0130 && got == 0x0130, "lower_u16_0130");
    kani::cover!(u == 0x212A && got == b'k' as u16, "lower_u16_kelvin");
    kani::cover!((0xD800..=0xDFFF).contains(&u) && got == u, "lower_u16_surrogate");
}

/// L3 unknown opcode equivalence: any opcode outside 0x01..=0x03 (`N_BODY <= 2`).
#[kani::proof]
#[kani::unwind(4)]
fn verify_l3_unknown_opcode() {
    let op: u8 = kani::any();
    let extra: u8 = kani::any();
    kani::assume(op != OPCODE_EVAL_PATH && op != OPCODE_LEX_COMMAND && op != OPCODE_AGGREGATE);
    let body2 = [op, extra];
    let use_two: bool = kani::any();
    kani::cover!(true, "l3_unknown_op_reachable");

    let (got, exp) = if use_two {
        (handle_frame(&body2[..2]), spec_handle_frame(&body2[..2]))
    } else {
        (handle_frame(&body2[..1]), spec_handle_frame(&body2[..1]))
    };
    assert!(slices_eq(&got, &exp));
    assert!(got.len() == 1 && got[0] == STATUS_UNKNOWN_OPCODE);
    kani::cover!(op == 0x00, "l3_unknown_op_zero");
    kani::cover!(op >= 0x04, "l3_unknown_op_high");
}

/// L3 Opcode 0x03 equivalence: raw symbolic 0x03 frame up to `N_BODY = 8` (`N_CMD <= 2`, `N_CLS <= 2`).
#[kani::proof]
#[kani::unwind(3)]
fn verify_l3_op03_aggregate() {
    const N_BODY: usize = 8;
    let mut body: [u8; N_BODY] = kani::any();
    let len: usize = kani::any();
    kani::assume(len >= 1 && len <= N_BODY);
    body[0] = OPCODE_AGGREGATE;
    kani::cover!(true, "l3_op03_domain_reachable");

    let slice = &body[..len];
    let got = handle_frame(slice);
    let exp = spec_handle_frame(slice);
    assert_eq!(got.len(), exp.len());
    assert!(got.len() == 1 || got.len() == 8);
    assert_eq!(got[0], exp[0]);
    if got.len() == 8 {
        assert_eq!(got[1], exp[1]);
        assert_eq!(got[2], exp[2]);
        assert_eq!(got[3], exp[3]);
        assert_eq!(got[4], exp[4]);
        assert_eq!(got[5], exp[5]);
        assert_eq!(got[6], exp[6]);
        assert_eq!(got[7], exp[7]);
    }

    kani::cover!(got[0] == STATUS_MALFORMED, "l3_op03_malformed");
    kani::cover!(got[0] == STATUS_CLASS_COUNT_MISMATCH, "l3_op03_mismatch");
    kani::cover!(got[0] == STATUS_OK && got[1] == DECISION_ALLOW, "l3_op03_allow");
    kani::cover!(
        got[0] == STATUS_OK && got[1] == DECISION_REQUIRES_APPROVAL && got[2] == TIER_WRITE_REVERSIBLE,
        "l3_op03_approval_rev"
    );
    kani::cover!(
        got[0] == STATUS_OK && got[1] == DECISION_REQUIRES_APPROVAL && got[2] == TIER_WRITE_IRREVERSIBLE,
        "l3_op03_approval_irrev"
    );
    kani::cover!(
        got[0] == STATUS_OK && got[1] == DECISION_DENY && got[3] == DENY_KIND_SECRET_PATH && got[4] == CAUSE_AGGREGATED,
        "l3_op03_deny_secret_agg"
    );
    kani::cover!(
        got[0] == STATUS_OK && got[1] == DECISION_DENY && got[3] == DENY_KIND_CLASSIFICATION && got[4] == CAUSE_AGGREGATED,
        "l3_op03_deny_class_agg"
    );
    kani::cover!(got[0] == STATUS_OK && got[2] == TIER_READ && got[3] == DENY_KIND_NONE, "l3_op03_tier_read_none");
    kani::cover!(got[0] == STATUS_OK && got[2] == TIER_UNKNOWN, "l3_op03_tier_unknown");
    kani::cover!(got[0] == STATUS_OK && got[4] == CAUSE_INVALID_UTF8, "l3_op03_invalid_utf8");
    kani::cover!(got[0] == STATUS_OK && got[4] == CAUSE_BLANK, "l3_op03_blank");
    kani::cover!(got[0] == STATUS_OK && got[4] == CAUSE_LEX_ERROR, "l3_op03_lex_error");
}
