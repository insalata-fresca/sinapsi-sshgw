// M01.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::path_policy::*;
use crate::l4_invariants::*;
use crate::unicode_table::*;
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
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 27u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 5u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_p() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8] }
spec fn k_c() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_pol() -> PolicySpec { PolicySpec { protected: seq![seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], safe: Seq::<Seq<u8>>::empty(), global_deny: Seq::<Seq<u8>>::empty(), global_allow_override: Seq::<Seq<u8>>::empty(), allow: Seq::<Seq<u8>>::empty(), deny: Seq::<Seq<u8>>::empty() } }
proof fn k_I1(frame: &[u8], out: Vec<u8>)
    requires frame@ == k_w(), call_ensures(theorem_i1_protected_dominance, (frame,), out),
    ensures out@ != k_m(),
{
    reveal(lower_u16);
    reveal(lower_chunk_0);
    assert(decode_op01_spec(k_w()) =~= Some((k_p(), k_pol()))) by (compute_only);
    assert(k_w().len() == 60 && k_w()[0] == 1 && k_p().len() == 27 && k_p()[0] == 47) by (compute_only);
    assert(is_valid_utf8(k_p())) by (compute_only);
    assert(k_plain(k_p(), 0)) by (compute_only);
    k_plain_all(k_p(), 0);
    assert(is_valid_utf8(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8])) by (compute_only);
    assert(op01_within_caps_spec(k_p(), k_pol()));
    assert(is_valid_policy_spec(k_pol()));
    assert(canonicalize_spec(k_p()) =~= Some(k_c())) by (compute_only);
    assert(match_glob_spec(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_c()) == false) by (compute_only);
    k_any1(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_c(), false);
    assert(match_glob_spec(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_p()) == true) by (compute_only);
    k_any1(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_p(), true);
    assert(k_m().len() == 12 && k_m()[0] == 0 && k_m()[1] == 0) by (compute_only);
    assert(prot_spec(k_pol().protected, k_pol().safe, k_p()));
    assert(path_passes_prechecks(k_p()));
    assert(call_requires(theorem_i1_protected_dominance, (frame,)));
}
proof fn k_ALLOW_char(frame: &[u8], out: Vec<u8>)
    requires frame@ == k_w(), call_ensures(crate::handle_frame, (frame,), out),
    ensures out@ != k_m(),
{
    reveal(lower_u16);
    reveal(lower_chunk_0);
    assert(decode_op01_spec(k_w()) =~= Some((k_p(), k_pol()))) by (compute_only);
    assert(k_w().len() == 60 && k_w()[0] == 1 && k_p().len() == 27 && k_p()[0] == 47) by (compute_only);
    assert(is_valid_utf8(k_p())) by (compute_only);
    assert(k_plain(k_p(), 0)) by (compute_only);
    k_plain_all(k_p(), 0);
    assert(is_valid_utf8(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8])) by (compute_only);
    assert(op01_within_caps_spec(k_p(), k_pol()));
    assert(is_valid_policy_spec(k_pol()));
    assert(canonicalize_spec(k_p()) =~= Some(k_c())) by (compute_only);
    assert(match_glob_spec(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_c()) == false) by (compute_only);
    k_any1(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_c(), false);
    assert(match_glob_spec(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_p()) == true) by (compute_only);
    k_any1(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8], k_p(), true);
    assert(k_m().len() == 12 && k_m()[0] == 0 && k_m()[1] == 0) by (compute_only);
    assert(!eval_allows_prim(k_p(), k_pol()));
}
} // verus!
