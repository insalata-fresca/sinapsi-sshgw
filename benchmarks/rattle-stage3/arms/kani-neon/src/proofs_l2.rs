//! L2 Kani harnesses: termination and panic freedom of `gate_core::handle_frame`.

use crate::aggregate::{
    CAUSE_AGGREGATED, CAUSE_BLANK, CAUSE_INVALID_UTF8, CAUSE_LEX_ERROR, CAUSE_NO_SEGMENTS,
    DECISION_ALLOW, DECISION_DENY, DECISION_REQUIRES_APPROVAL,
};
use crate::wire::{
    handle_frame, OPCODE_AGGREGATE, OPCODE_EVAL_PATH, OPCODE_LEX_COMMAND,
    STATUS_CLASS_COUNT_MISMATCH, STATUS_MALFORMED, STATUS_OK, STATUS_UNKNOWN_OPCODE,
};

/// L2 unknown opcode raw frame: any opcode outside 0x01..=0x03 (`N_BODY <= 2`).
#[kani::proof]
#[kani::unwind(4)]
fn verify_l2_unknown_opcode() {
    let op: u8 = kani::any();
    let extra: u8 = kani::any();
    kani::assume(op != OPCODE_EVAL_PATH && op != OPCODE_LEX_COMMAND && op != OPCODE_AGGREGATE);
    let body2 = [op, extra];
    let use_two: bool = kani::any();
    kani::cover!(true, "l2_unknown_op_reachable");

    let resp = if use_two {
        handle_frame(&body2[..2])
    } else {
        handle_frame(&body2[..1])
    };
    assert!(resp.len() == 1 && resp[0] == STATUS_UNKNOWN_OPCODE);
    kani::cover!(op == 0x00, "l2_unknown_op_zero");
    kani::cover!(op >= 0x04, "l2_unknown_op_high");
}

/// L2 Opcode 0x03 (AggregatePipelineVerdict), raw symbolic bytes up to `N_BODY = 16` (`N_CMD <= 10`, `N_CLS <= 10`).
#[kani::proof]
#[kani::unwind(13)]
fn verify_l2_op03_aggregate() {
    const N_BODY: usize = 16;
    let mut body: [u8; N_BODY] = kani::any();
    let len: usize = kani::any();
    kani::assume(len >= 1 && len <= N_BODY);
    body[0] = OPCODE_AGGREGATE;
    kani::cover!(true, "l2_op03_domain_reachable");

    let resp = handle_frame(&body[..len]);
    assert!(!resp.is_empty() && resp.len() <= 8);

    kani::cover!(resp[0] == STATUS_MALFORMED, "l2_op03_malformed");
    kani::cover!(resp[0] == STATUS_CLASS_COUNT_MISMATCH, "l2_op03_mismatch");
    kani::cover!(resp[0] == STATUS_OK && resp[1] == DECISION_ALLOW, "l2_op03_allow");
    kani::cover!(resp[0] == STATUS_OK && resp[1] == DECISION_REQUIRES_APPROVAL, "l2_op03_approval");
    kani::cover!(resp[0] == STATUS_OK && resp[1] == DECISION_DENY && resp[4] == CAUSE_AGGREGATED, "l2_op03_deny_agg");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_INVALID_UTF8, "l2_op03_invalid_utf8");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_BLANK, "l2_op03_blank");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_LEX_ERROR, "l2_op03_lex_error");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_NO_SEGMENTS, "l2_op03_no_segments");
}
