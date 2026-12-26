// M03.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::path_policy::*;
use crate::l4_invariants::*;
use crate::unicode_table::*;
use crate::spec_l3::*;
use crate::aggregate::*;
use crate::wire::*;
verus! {
spec fn k_plain(p: Seq<u8>, i: int) -> bool
    decreases p.len() - i,
{
    if i < 0 || i >= p.len() { true } else { !is_wildcard_byte(p[i]) && k_plain(p, i + 1) }
}
proof fn k_plain_all(p: Seq<u8>, i: int)
    requires 0 <= i <= p.len(), k_plain(p, i),
    ensures forall|k: int| i <= k < p.len() ==> !is_wildcard_byte(p[k]),
    decreases p.len() - i,
{
    if i < p.len() { k_plain_all(p, i + 1); }
}
spec fn k_safe_bytes(p: Seq<u8>, i: int) -> bool
    decreases p.len() - i,
{
    if i < 0 || i >= p.len() { true } else { 0x20u8 <= p[i] && p[i] <= 0x7Eu8 && !(0x41u8 <= p[i] && p[i] <= 0x5Au8) && k_safe_bytes(p, i + 1) }
}
proof fn k_safe_all(p: Seq<u8>, i: int)
    requires 0 <= i <= p.len(), k_safe_bytes(p, i),
    ensures forall|k: int| i <= k < p.len() ==> (0x20u8 <= p[k] && p[k] <= 0x7Eu8 && !(0x41u8 <= p[k] && p[k] <= 0x5Au8)),
    decreases p.len() - i,
{
    if i < p.len() { k_safe_all(p, i + 1); }
}
proof fn k_any1(g: Seq<u8>, s: Seq<u8>, r: bool)
    requires match_glob_spec(g, s) == r,
    ensures any_glob_spec(seq![g], s) == r,
{
    let l = seq![g];
    assert(l[0] == g);
    if !r { assert forall|i: int| 0 <= i < l.len() implies !match_glob_spec(l[i], s) by { assert(i == 0); } }
}
proof fn k_safe1(e: Seq<u8>, s: Seq<u8>, r: bool)
    requires (key_spec(s) =~= ascii_units(e)) == r,
    ensures is_safe_key_spec(seq![e], s) == r,
{
    let l = seq![e];
    assert(l[0] == e);
    if !r { assert forall|i: int| 0 <= i < l.len() implies !(key_spec(s) =~= ascii_units(l[i])) by { assert(i == 0); } }
}
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 16u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 7u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 15u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8] }
spec fn k_p() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8] }
spec fn k_c() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 120u8] }
spec fn k_pol() -> PolicySpec { PolicySpec { protected: Seq::<Seq<u8>>::empty(), safe: Seq::<Seq<u8>>::empty(), global_deny: Seq::<Seq<u8>>::empty(), global_allow_override: Seq::<Seq<u8>>::empty(), allow: seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8]], deny: seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8]] } }
proof fn k_l3()
{
    reveal(lower_u16);
    reveal(lower_chunk_0);
    assert(decode_op01_spec(k_w()) =~= Some((k_p(), k_pol()))) by (compute_only);
    assert(k_w().len() == 58 && k_w()[0] == 1 && k_p().len() == 15 && k_p()[0] == 47) by (compute_only);
    assert(is_valid_utf8(k_p())) by (compute_only);
    assert(k_plain(k_p(), 0)) by (compute_only);
    k_plain_all(k_p(), 0);
    assert(is_valid_utf8(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8])) by (compute_only);
    assert(is_valid_utf8(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8])) by (compute_only);
    assert(op01_within_caps_spec(k_p(), k_pol()));
    assert(is_valid_policy_spec(k_pol()));
    assert(canonicalize_spec(k_p()) =~= Some(k_c())) by (compute_only);
    assert(match_glob_spec(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8], k_c()) == true) by (compute_only);
    k_any1(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8], k_c(), true);
    assert(match_glob_spec(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8], k_c()) == true) by (compute_only);
    k_any1(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 112u8, 114u8, 105u8, 118u8, 97u8, 116u8, 101u8, 47u8, 42u8, 42u8], k_c(), true);
    assert(spec_eval(k_p(), k_pol()) == (7u8, k_c()));
    assert(seq![0u8, 7u8] + encode_u16_be_prim(k_c().len()) + k_c() =~= k_b()) by (compute_only);
    assert(spec_handle_frame(k_w()) =~= k_b());
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(spec_handle_frame(k_w()) != k_m());
}
} // verus!
