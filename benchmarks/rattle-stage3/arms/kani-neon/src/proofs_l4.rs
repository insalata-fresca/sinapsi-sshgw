//! L4 Kani harnesses: INDEPENDENT proofs of security invariants I3 and I4 directly on
//! `gate_core::handle_frame`.
//!
//! Independence guarantee (Section 3.2 rule 2): this module NEVER imports `spec_model` or
//! `proofs_l3`. It uses only `gate_core::handle_frame` and the primitive predicates named in
//! the text of I3..I4 (`spec_predicates`).

use crate::aggregate::{
    CAUSE_AGGREGATED, CAUSE_BLANK, CAUSE_INVALID_UTF8, CAUSE_LEX_ERROR, CAUSE_NO_SEGMENTS,
    CLASS_READ, CLASS_SECRET, DECISION_ALLOW, DECISION_DENY, DECISION_REQUIRES_APPROVAL,
    DENY_KIND_CLASSIFICATION, DENY_KIND_SECRET_PATH,
};
use crate::spec_predicates::{
    spec_is_blank, spec_is_valid_utf8, spec_lex_counts, SpecLexCounts,
};
use crate::wire::{
    handle_frame, OPCODE_AGGREGATE, STATUS_CLASS_COUNT_MISMATCH, STATUS_MALFORMED, STATUS_OK,
};

fn parse_u16_at(buf: &[u8], pos: &mut usize) -> Option<u16> {
    if buf.len() - *pos < 2 {
        return None;
    }
    let v = u16::from_be_bytes([buf[*pos], buf[*pos + 1]]);
    *pos += 2;
    Some(v)
}

fn parse_bytes_at<'a>(buf: &'a [u8], pos: &mut usize) -> Option<&'a [u8]> {
    let n = parse_u16_at(buf, pos)? as usize;
    if buf.len() - *pos < n {
        return None;
    }
    let s = &buf[*pos..*pos + n];
    *pos += n;
    Some(s)
}

/// I3 Fail closed (independent, raw symbolic 0x03 frame up to `N_BODY = 9`, `N_CMD <= 3`, `N_CLS <= 3`):
/// If opcode 0x03 returns `ALLOW`, then `cmd` is valid UTF-8 and not blank, `LEX(cmd)` is `LEXED`
/// with at least one segment, and every class is `READ`.
#[kani::proof]
#[kani::unwind(4)]
fn verify_l4_i3_fail_closed() {
    const N_BODY: usize = 9;
    let mut body: [u8; N_BODY] = kani::any();
    let len: usize = kani::any();
    kani::assume(len >= 1 && len <= N_BODY);
    body[0] = OPCODE_AGGREGATE;
    kani::cover!(true, "i3_domain_reachable");

    let slice = &body[..len];
    let resp = handle_frame(slice);
    let is_allow = resp.len() == 8 && resp[0] == STATUS_OK && resp[1] == DECISION_ALLOW;

    if is_allow {
        let payload = &slice[1..];
        let mut pos = 0usize;
        let cmd = parse_bytes_at(payload, &mut pos).unwrap();
        let raw_secret = payload[pos];
        pos += 1;
        assert!(raw_secret <= 1);
        let cls_count = parse_u16_at(payload, &mut pos).unwrap() as usize;
        assert_eq!(payload.len() - pos, cls_count);
        let classes = &payload[pos..];

        assert!(spec_is_valid_utf8(cmd));
        assert!(!spec_is_blank(cmd));
        match spec_lex_counts(cmd) {
            SpecLexCounts::Ok { seg_count, .. } => {
                assert!(seg_count > 0);
                assert_eq!(seg_count, cls_count);
            }
            SpecLexCounts::Err(_, _) => {
                assert!(false);
            }
        }
        let mut ci = 0usize;
        while ci < cls_count {
            assert_eq!(classes[ci], CLASS_READ);
            ci += 1;
        }
    }

    kani::cover!(is_allow, "i3_allow");
    kani::cover!(resp[0] == STATUS_MALFORMED, "i3_malformed");
    kani::cover!(resp[0] == STATUS_CLASS_COUNT_MISMATCH, "i3_class_mismatch");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_INVALID_UTF8, "i3_deny_utf8");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_BLANK, "i3_deny_blank");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_LEX_ERROR, "i3_deny_lex");
    kani::cover!(resp[0] == STATUS_OK && resp[4] == CAUSE_NO_SEGMENTS, "i3_deny_no_segs");
    kani::cover!(resp[0] == STATUS_OK && resp[1] == DECISION_REQUIRES_APPROVAL, "i3_approval");
    kani::cover!(
        resp[0] == STATUS_OK && resp[1] == DECISION_DENY && resp[4] == CAUSE_AGGREGATED,
        "i3_deny_aggregated"
    );
}

/// I4 Secret dominance (independent, raw symbolic 0x03 frame up to `N_BODY = 8`, `N_CMD <= 2`, `N_CLS <= 2`):
/// If any class is `SECRET` and steps 1 to 4 of Section 6.4 pass, the result is `(DENY, SECRET_PATH)`.
#[kani::proof]
#[kani::unwind(3)]
fn verify_l4_i4_secret_dominance() {
    const N_BODY: usize = 8;
    let mut body: [u8; N_BODY] = kani::any();
    let len: usize = kani::any();
    kani::assume(len >= 1 && len <= N_BODY);
    body[0] = OPCODE_AGGREGATE;
    kani::cover!(true, "i4_domain_reachable");

    let slice = &body[..len];
    let resp = handle_frame(slice);

    let payload = &slice[1..];
    let mut pos = 0usize;
    let mut steps_1_to_4_pass = false;
    let mut has_secret = false;

    if let Some(cmd) = parse_bytes_at(payload, &mut pos) {
        if pos < payload.len() {
            let raw_secret = payload[pos];
            pos += 1;
            if let Some(cls_count_u16) = parse_u16_at(payload, &mut pos) {
                let cls_count = cls_count_u16 as usize;
                if payload.len() - pos == cls_count && raw_secret <= 1 {
                    let classes = &payload[pos..];
                    let mut all_valid_cls = true;
                    let mut ci = 0usize;
                    while ci < cls_count {
                        let c = classes[ci];
                        if c > CLASS_SECRET {
                            all_valid_cls = false;
                        }
                        if c == CLASS_SECRET {
                            has_secret = true;
                        }
                        ci += 1;
                    }
                    if all_valid_cls && spec_is_valid_utf8(cmd) && !spec_is_blank(cmd) {
                        if let SpecLexCounts::Ok {
                            seg_count,
                            total_toks,
                        } = spec_lex_counts(cmd)
                        {
                            if seg_count > 0
                                && seg_count <= 64
                                && total_toks <= 512
                                && seg_count == cls_count
                            {
                                steps_1_to_4_pass = true;
                            }
                        }
                    }
                }
            }
        }
    }

    if steps_1_to_4_pass && has_secret {
        assert_eq!(resp.len(), 8);
        assert_eq!(resp[0], STATUS_OK);
        assert_eq!(resp[1], DECISION_DENY);
        assert_eq!(resp[3], DENY_KIND_SECRET_PATH);
    }

    kani::cover!(steps_1_to_4_pass && has_secret, "i4_secret_dominates");
    kani::cover!(
        steps_1_to_4_pass && !has_secret && resp[0] == STATUS_OK && resp[1] == DECISION_ALLOW,
        "i4_no_secret_allow"
    );
    kani::cover!(
        steps_1_to_4_pass && !has_secret && resp[0] == STATUS_OK && resp[3] == DENY_KIND_CLASSIFICATION,
        "i4_no_secret_class_deny"
    );
    kani::cover!(
        steps_1_to_4_pass && !has_secret && resp[0] == STATUS_OK && resp[1] == DECISION_REQUIRES_APPROVAL,
        "i4_no_secret_approval"
    );
    kani::cover!(!steps_1_to_4_pass && has_secret, "i4_steps_fail_with_secret");
}
