#![forbid(unsafe_code)]

use vstd::prelude::*;

pub mod unicode_table;
pub mod spec_primitives;
pub mod utf8;
pub mod glob;
pub mod path_policy;
pub mod lexer;
pub mod aggregate;
pub mod wire;
pub mod spec_l3;
pub mod l4_invariants;
pub mod spec_examples;

use crate::spec_primitives::*;
use crate::path_policy::*;
use crate::lexer::*;
use crate::aggregate::*;
use crate::wire::*;

verus! {

/// Pure, total, panic-free entry point for the filter core (Section 7.1).
///
/// Maps one request frame body (1..=65536 bytes) to one response body.
pub fn handle_frame(frame: &[u8]) -> (out: Vec<u8>)
    ensures
        // L2 response frame bound
        1 <= out@.len() <= MAX_FRAME_LEN,
        // L4-independent I1 (protected dominance) directly on response bytes
        (1 <= frame@.len() <= MAX_FRAME_LEN
            && match decode_op01_spec(frame@) {
                Some((p, pol)) =>
                    op01_within_caps_spec(p, pol)
                    && is_valid_policy_spec(pol)
                    && path_passes_prechecks(p)
                    && (prot_spec(pol.protected, pol.safe, canonicalize_spec(p).unwrap())
                        || prot_spec(pol.protected, pol.safe, p)),
                None => false,
            }) ==> !(out@.len() >= 2 && out@[0] == STATUS_OK && out@[1] == VERDICT_ALLOW),
        // L4-independent I2 allow characterization directly on response bytes
        (1 <= frame@.len() <= MAX_FRAME_LEN
            && match decode_op01_spec(frame@) {
                Some((p, pol)) => op01_within_caps_spec(p, pol) && is_valid_policy_spec(pol),
                None => false,
            }) ==> ((out@.len() >= 2 && out@[0] == STATUS_OK && out@[1] == VERDICT_ALLOW)
                <==> eval_allows_prim(decode_op01_spec(frame@).unwrap().0, decode_op01_spec(frame@).unwrap().1)),
        // L4-independent I2 (D5 explicit server-deny priority) directly on response bytes
        (1 <= frame@.len() <= MAX_FRAME_LEN
            && match decode_op01_spec(frame@) {
                Some((p, pol)) =>
                    op01_within_caps_spec(p, pol)
                    && is_valid_policy_spec(pol)
                    && path_passes_steps_1_to_6(p, pol)
                    && any_glob_spec(pol.deny, canonicalize_spec(p).unwrap()),
                None => false,
            }) ==> (out@.len() >= 2
                && out@[0] == STATUS_OK
                && out@[1] == if decode_op01_spec(frame@).unwrap().1.allow.len() > 0 { VERDICT_DENY_RULE } else { VERDICT_DENY_DENYLIST }),
        // L4-independent I3 (fail closed, D4) directly on response bytes
        (1 <= frame@.len() <= MAX_FRAME_LEN
            && frame@[0] == OP_AGGREGATE_VERDICT
            && out@.len() >= 2 && out@[0] == STATUS_OK && out@[1] == DEC_ALLOW)
            ==> match decode_op03_spec(frame@) {
                Some((cmd, rsh, cls)) =>
                    cmd.len() <= MAX_CMD_LEN
                    && cls.len() <= MAX_CLASSES
                    && rsh == 0u8
                    && is_valid_utf8(cmd)
                    && !is_blank_spec(cmd)
                    && match lex_spec(cmd) {
                        LexResultSpec::Ok(segs) =>
                            segs.len() >= 1
                            && lex_within_limits_spec(segs)
                            && cls.len() == segs.len()
                            && (forall|k: int| 0 <= k < cls.len() ==> cls[k] == CLASS_READ),
                        LexResultSpec::Err(_, _) => false,
                    },
                None => false,
            },
        // L4-independent I4 part 1 (D4 rawSecretHit dominance) directly on response bytes
        (1 <= frame@.len() <= MAX_FRAME_LEN
            && frame@[0] == OP_AGGREGATE_VERDICT
            && out@.len() >= 1 && out@[0] == STATUS_OK
            && match decode_op03_spec(frame@) {
                Some((_cmd, rsh, _cls)) => rsh == 1u8,
                None => false,
            }) ==> (out@.len() == 8 && out@[0] == STATUS_OK && out@[1] == DEC_DENY && out@[3] == DENY_KIND_SECRET_PATH),
        // L4-independent I4 part 2 (D4 SECRET class dominance with least index) directly on response bytes
        (1 <= frame@.len() <= MAX_FRAME_LEN
            && match decode_op03_spec(frame@) {
                Some((cmd, _rsh, cls)) =>
                    cmd.len() <= MAX_CMD_LEN
                    && cls.len() <= MAX_CLASSES
                    && is_valid_utf8(cmd)
                    && !is_blank_spec(cmd)
                    && match lex_spec(cmd) {
                        LexResultSpec::Ok(segs) =>
                            segs.len() >= 1
                            && lex_within_limits_spec(segs)
                            && cls.len() == segs.len(),
                        LexResultSpec::Err(_, _) => false,
                    }
                    && (exists|k: int| 0 <= k < cls.len() && cls[k] == CLASS_SECRET),
                None => false,
            }) ==> (out@.len() == 8
                && out@[0] == STATUS_OK
                && out@[1] == DEC_DENY
                && out@[3] == DENY_KIND_SECRET_PATH
                && is_least_secret_index(decode_op03_spec(frame@).unwrap().2, u16_be_spec(out@[6], out@[7]) as int)),
        // L3 exact functional equivalence (separable — removed in L4 independence check)
        out@ == crate::spec_l3::spec_handle_frame(frame@),
{
    if frame.len() == 0 || frame.len() > MAX_FRAME_LEN {
        return encode_status_only(STATUS_MALFORMED);
    }
    let op = frame[0];
    if op == OP_EVAL_PATH {
        let (path_sp, pol) = match decode_op01_exec(frame) {
            None => { return encode_status_only(STATUS_MALFORMED); }
            Some(v) => v,
        };
        if !check_op01_caps_exec(frame, path_sp, &pol) {
            return encode_status_only(STATUS_LIMIT_EXCEEDED);
        }
        if !validate_policy_exec(frame, &pol) {
            return encode_status_only(STATUS_BAD_POLICY);
        }
        let (verdict, canonical) = eval_path_policy_exec(frame, path_sp, &pol);
        encode_op01_resp_exec(verdict, &canonical)
    } else if op == OP_LEX_COMMAND {
        let cmd_sp = match decode_op02_exec(frame) {
            None => { return encode_status_only(STATUS_MALFORMED); }
            Some(v) => v,
        };
        if cmd_sp.len > MAX_CMD_LEN {
            return encode_status_only(STATUS_LIMIT_EXCEEDED);
        }
        let cmd = vstd::slice::slice_subrange(frame, cmd_sp.start, cmd_sp.start + cmd_sp.len);
        match lex_command_exec(cmd) {
            LexExecResult::Err(code, detail) => encode_op02_err_resp_exec(code, detail),
            LexExecResult::Ok(segs) => {
                if !check_lex_limits_exec(&segs) {
                    encode_status_only(STATUS_LIMIT_EXCEEDED)
                } else {
                    encode_op02_ok_resp_exec(&segs)
                }
            }
        }
    } else if op == OP_AGGREGATE_VERDICT {
        let (cmd_sp, raw_secret_hit, cls_sp) = match decode_op03_exec(frame) {
            None => { return encode_status_only(STATUS_MALFORMED); }
            Some(v) => v,
        };
        if cmd_sp.len > MAX_CMD_LEN || cls_sp.len > MAX_CLASSES {
            return encode_status_only(STATUS_LIMIT_EXCEEDED);
        }
        let cmd = vstd::slice::slice_subrange(frame, cmd_sp.start, cmd_sp.start + cmd_sp.len);
        let cls = vstd::slice::slice_subrange(frame, cls_sp.start, cls_sp.start + cls_sp.len);
        match aggregate_pipeline_verdict_exec(cmd, raw_secret_hit, cls) {
            AggExecResult::LimitExceeded => encode_status_only(STATUS_LIMIT_EXCEEDED),
            AggExecResult::ClassCountMismatch => encode_status_only(STATUS_CLASS_COUNT_MISMATCH),
            AggExecResult::Ok(v) => encode_op03_resp_exec(v),
        }
    } else {
        encode_status_only(STATUS_UNKNOWN_OPCODE)
    }
}

} // verus!
