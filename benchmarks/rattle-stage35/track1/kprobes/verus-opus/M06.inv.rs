// M06.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::invariants::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 10u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 49u8, 0u8, 1u8, 0u8, 10u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 63u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 5u8, 0u8, 10u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 49u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 10u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 49u8] }
spec fn k_p() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 49u8] }
spec fn k_c() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 49u8] }
spec fn k_pol() -> Policy { Policy { protected: seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 107u8, 101u8, 121u8, 63u8]], safe: Seq::<Seq<u8>>::empty(), global_deny: Seq::<Seq<u8>>::empty(), global_allow_override: Seq::<Seq<u8>>::empty(), allow: Seq::<Seq<u8>>::empty(), deny: Seq::<Seq<u8>>::empty() } }
proof fn k_I1()
{
    assert(parse_path(k_w()) =~= Some(PathReq { path: k_p(), pol: k_pol() })) by (compute_only);
    assert(canon(k_p()) =~= Some(k_c())) by (compute_only);
    assert(prot(k_pol(), k_c())) by (compute_only);
    assert(!i1_protected_dominance(k_w(), k_m()));
}
proof fn k_ALLOW_char()
{
    assert(parse_path(k_w()) =~= Some(PathReq { path: k_p(), pol: k_pol() })) by (compute_only);
    assert(protected_path(k_p(), k_pol())) by (compute_only);
    assert(!allow_condition(k_w(), k_m()));
}
} // verus!
