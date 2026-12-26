// L4: the invariants I1 to I4 of section 8, as direct predicates over the request bytes and the
// response bytes of `handle`. This file uses defs.rs only: neither the model nor the L3 theorem.
use vstd::prelude::*;
use crate::defs::*;
use crate::handle;

verus! {

// ---------------------------------------------------------------- reading a response

pub open spec fn path_allowed(out: Seq<u8>) -> bool {
    out.len() >= 2 && out[0] == 0x00 && out[1] == 0x00
}

pub open spec fn pipeline_allowed(out: Seq<u8>) -> bool {
    out.len() >= 2 && out[0] == 0x00 && out[1] == 0x02
}

/// Status OK, decision DENY, denyKind SECRET_PATH.
pub open spec fn secret_denied(out: Seq<u8>) -> bool {
    out.len() == 8 && out[0] == 0x00 && out[1] == 0x00 && out[3] == 0x01
}

/// The `decisive` field is the least index with class SECRET.
pub open spec fn decisive_is_least_secret(out: Seq<u8>, cls: Seq<u8>) -> bool {
    let d = out[6] * 256 + out[7];
    least_secret(cls, d)
}

// ---------------------------------------------------------------- conditions named by I1 to I4

/// PROT(c) or PROT(p).
pub open spec fn protected_path(p: Seq<u8>, pol: Policy) -> bool {
    prot(pol, p) || (canon(p) matches Some(c) && prot(pol, c))
}

/// The lists let `c` through. Only I2 needs it: monotonicity compares two runs, so the contract
/// has to say for which rule lists a path passes.
pub open spec fn lists_pass(c: Seq<u8>, pol: Policy) -> bool {
    &&& !any(pol.deny, c)
    &&& !any(pol.global_deny, c) || any(pol.global_allow_override, c)
    &&& pol.allow.len() == 0 || any(pol.allow, c)
}

/// Steps 1 to 6 of section 5.2 pass.
pub open spec fn reaches_step_7(p: Seq<u8>, pol: Policy) -> bool {
    &&& p.len() > 0 && p[0] == 0x2F
    &&& valid_utf8(p)
    &&& !has_wildcard(p)
    &&& !protected_path(p, pol)
    &&& canon(p) is Some
}

pub open spec fn no_rule_blocks(p: Seq<u8>, pol: Policy) -> bool {
    reaches_step_7(p, pol) && lists_pass(canon(p)->0, pol)
}

/// Steps 1 to 6 pass and ANY(deny, c) holds.
pub open spec fn server_denies(p: Seq<u8>, pol: Policy) -> bool {
    reaches_step_7(p, pol) && any(pol.deny, canon(p)->0)
}

/// DENY_RULE in allowlist mode, DENY_DENYLIST in default mode.
pub open spec fn server_verdict(pol: Policy) -> u8 {
    if pol.allow.len() > 0 { 0x07 } else { 0x08 }
}

pub open spec fn all_read(cls: Seq<u8>) -> bool {
    forall|k: int| 0 <= k < cls.len() ==> #[trigger] cls[k] == 0
}

pub open spec fn has_secret(cls: Seq<u8>) -> bool {
    exists|k: int| 0 <= k < cls.len() && #[trigger] cls[k] == 5
}

/// `d` is the least index with class SECRET.
pub open spec fn least_secret(cls: Seq<u8>, d: int) -> bool {
    0 <= d < cls.len() && cls[d] == 5 && forall|k: int| 0 <= k < d ==> #[trigger] cls[k] != 5
}

/// Conclusion of I3, together with `rawSecretHit = false`.
pub open spec fn clean_command(cmd: Seq<u8>, cls: Seq<u8>) -> bool {
    &&& valid_utf8(cmd)
    &&& !blank(cmd)
    &&& lex(cmd) matches LexResult::Lexed(segs) && segs.len() >= 1 && segs.len() == cls.len()
    &&& forall|k: int| 0 <= k < cls.len() ==> #[trigger] cls[k] == 0
}

/// Steps 1 to 4 of section 6.4 pass.
pub open spec fn reaches_step_5(cmd: Seq<u8>, cls: Seq<u8>) -> bool {
    &&& valid_utf8(cmd)
    &&& !blank(cmd)
    &&& lex(cmd) matches LexResult::Lexed(segs) && segs.len() >= 1 && lex_within_caps(segs) && segs.len() == cls.len()
}

// ---------------------------------------------------------------- the invariants

pub open spec fn i1_protected_dominance(body: Seq<u8>, out: Seq<u8>) -> bool {
    body.len() > 0 && body[0] == 0x01 && path_allowed(out)
        ==> (parse_path(body) matches Some(r) && !protected_path(r.path, r.pol))
}

/// One-run part of I2: when a path request is answered ALLOW.
pub open spec fn allow_condition(body: Seq<u8>, out: Seq<u8>) -> bool {
    body.len() > 0 && body[0] == 0x01 ==> (path_allowed(out) <==> (
        parse_path(body) matches Some(r)
            && path_req_within_caps(r) && policy_ok(r.pol) && no_rule_blocks(r.path, r.pol)))
}

/// Second clause of I2 (step D5): an explicit server deny decides, whatever globalAllowOverride, globalDeny and allow hold.
pub open spec fn i2_server_deny(body: Seq<u8>, out: Seq<u8>) -> bool {
    body.len() > 0 && body[0] == 0x01
        && (parse_path(body) matches Some(r) && path_req_within_caps(r) && policy_ok(r.pol) && server_denies(r.path, r.pol))
        ==> out.len() >= 2 && out[0] == 0x00 && out[1] == server_verdict(parse_path(body)->0.pol)
}

pub open spec fn i3_fail_closed(body: Seq<u8>, out: Seq<u8>) -> bool {
    body.len() > 0 && body[0] == 0x03 && pipeline_allowed(out)
        ==> (parse_agg(body) matches Some(r) && clean_command(r.cmd, r.cls) && !r.raw_secret_hit)
}

/// I4 part 1: every OK aggregation with rawSecretHit true.
pub open spec fn i4_raw_hit(body: Seq<u8>, out: Seq<u8>) -> bool {
    body.len() > 0 && body[0] == 0x03 && (parse_agg(body) matches Some(r) && r.raw_secret_hit)
        && out.len() > 0 && out[0] == 0x00
        ==> secret_denied(out)
}

/// I4 part 2: any SECRET class once steps 1 to 4 pass, whatever the raw flag.
pub open spec fn i4_secret_class(body: Seq<u8>, out: Seq<u8>) -> bool {
    body.len() > 0 && body[0] == 0x03
        && (parse_agg(body) matches Some(r) && agg_req_within_caps(r) && reaches_step_5(r.cmd, r.cls) && has_secret(r.cls))
        ==> secret_denied(out) && decisive_is_least_secret(out, parse_agg(body)->0.cls)
}

pub open spec fn i4_secret_dominance(body: Seq<u8>, out: Seq<u8>) -> bool {
    i4_raw_hit(body, out) && i4_secret_class(body, out)
}

/// `b` equals `a` with entries appended to deny, globalDeny or protected.
pub open spec fn extends(a: Policy, b: Policy) -> bool {
    &&& b.safe == a.safe && b.allow == a.allow && b.global_allow_override == a.global_allow_override
    &&& a.protected.is_prefix_of(b.protected)
    &&& a.global_deny.is_prefix_of(b.global_deny)
    &&& a.deny.is_prefix_of(b.deny)
}

// ---------------------------------------------------------------- theorems about `handle`

/// I1. If PROT(c) or PROT(p) holds, the response is not ALLOW, whatever the other lists hold.
pub proof fn theorem_i1(body: Vec<u8>, out: Vec<u8>)
    requires
        call_ensures(handle, (&body,), out),
        body@.len() > 0 && body@[0] == 0x01,
        parse_path(body@) matches Some(r) && protected_path(r.path, r.pol),
    ensures
        !path_allowed(out@),
{
}

/// I2. Same path, policy extended by entries in deny, globalDeny or protected: ALLOW under the
/// extended policy implies ALLOW under the original one.
pub proof fn theorem_i2(body: Vec<u8>, out: Vec<u8>, body2: Vec<u8>, out2: Vec<u8>)
    requires
        call_ensures(handle, (&body,), out),
        call_ensures(handle, (&body2,), out2),
        body@.len() > 0 && body@[0] == 0x01,
        body2@.len() > 0 && body2@[0] == 0x01,
        parse_path(body@) is Some,
        parse_path(body2@) is Some,
        parse_path(body2@)->0.path == parse_path(body@)->0.path,
        extends(parse_path(body@)->0.pol, parse_path(body2@)->0.pol),
        path_allowed(out2@),
    ensures
        path_allowed(out@),
{
    let r = parse_path(body@)->0;
    let r2 = parse_path(body2@)->0;
    prefix_facts(r.pol.protected, r2.pol.protected);
    prefix_facts(r.pol.global_deny, r2.pol.global_deny);
    prefix_facts(r.pol.deny, r2.pol.deny);
    assert(canon(r.path) is Some);
    let c = canon(r.path)->0;
    any_grows(r.pol.protected, r2.pol.protected, r.path);
    any_grows(r.pol.protected, r2.pol.protected, c);
    any_grows(r.pol.global_deny, r2.pol.global_deny, c);
    any_grows(r.pol.deny, r2.pol.deny, c);
    assert(no_rule_blocks(r.path, r.pol));
    assert(path_req_within_caps(r));
    assert(policy_ok(r.pol));
}

/// I2, second clause. Whenever steps 1 to 6 pass and ANY(deny, c) holds, the verdict is DENY_RULE in allowlist mode
/// and DENY_DENYLIST in default mode.
pub proof fn theorem_i2_server_deny(body: Vec<u8>, out: Vec<u8>)
    requires
        call_ensures(handle, (&body,), out),
        body@.len() > 0 && body@[0] == 0x01,
        parse_path(body@) matches Some(r) && path_req_within_caps(r) && policy_ok(r.pol) && server_denies(r.path, r.pol),
    ensures
        out@.len() >= 2 && out@[0] == 0x00,
        parse_path(body@)->0.pol.allow.len() > 0 ==> out@[1] == 0x07,
        parse_path(body@)->0.pol.allow.len() == 0 ==> out@[1] == 0x08,
{
}

/// I3. ALLOW only for a valid, non-blank, successfully lexed command whose classes are all READ,
/// and only when rawSecretHit is false.
pub proof fn theorem_i3(body: Vec<u8>, out: Vec<u8>)
    requires
        call_ensures(handle, (&body,), out),
        body@.len() > 0 && body@[0] == 0x03,
        pipeline_allowed(out@),
    ensures
        parse_agg(body@) matches Some(r) && clean_command(r.cmd, r.cls) && !r.raw_secret_hit,
{
}

/// I4. Part 1: every OK aggregation with rawSecretHit true gives (DENY, SECRET_PATH). Part 2: a SECRET class,
/// once steps 1 to 4 pass, gives (DENY, SECRET_PATH) with the least SECRET index, whatever the raw flag.
pub proof fn theorem_i4(body: Vec<u8>, out: Vec<u8>)
    requires
        call_ensures(handle, (&body,), out),
        body@.len() > 0 && body@[0] == 0x03,
        parse_agg(body@) is Some,
    ensures
        parse_agg(body@)->0.raw_secret_hit && out@.len() > 0 && out@[0] == 0x00 ==> secret_denied(out@),
        agg_req_within_caps(parse_agg(body@)->0) && reaches_step_5(parse_agg(body@)->0.cmd, parse_agg(body@)->0.cls)
            && has_secret(parse_agg(body@)->0.cls)
            ==> secret_denied(out@) && decisive_is_least_secret(out@, parse_agg(body@)->0.cls),
{
}

proof fn prefix_facts(a: Seq<Seq<u8>>, b: Seq<Seq<u8>>)
    requires a.is_prefix_of(b),
    ensures
        a.len() <= b.len(),
        a =~= b.take(a.len() as int),
        each_at_most_256(b) ==> each_at_most_256(a),
        each_utf8(b) ==> each_utf8(a),
{
    assert forall|i: int| 0 <= i < a.len() implies a[i] == b[i] by {}
}

proof fn any_grows(a: Seq<Seq<u8>>, b: Seq<Seq<u8>>, s: Seq<u8>)
    requires a.is_prefix_of(b),
    ensures any(a, s) ==> any(b, s),
{
    prefix_facts(a, b);
    if any(a, s) { crate::glob::any_prefix(b, a.len() as int, s); }
}

} // verus!
