// M05.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::model::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 7u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 8u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8] }
spec fn k_p() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8] }
spec fn k_c() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8] }
spec fn k_pol() -> Policy { Policy { protected: Seq::<Seq<u8>>::empty(), safe: Seq::<Seq<u8>>::empty(), global_deny: seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8]], global_allow_override: seq![seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8]], allow: Seq::<Seq<u8>>::empty(), deny: Seq::<Seq<u8>>::empty() } }
proof fn k_l3()
{
    assert(parse_path(k_w()) =~= Some(PathReq { path: k_p(), pol: k_pol() })) by (compute_only);
    assert(valid_utf8(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8])) by (compute_only);
    assert(valid_utf8(seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8])) by (compute_only);
    assert(path_req_within_caps(PathReq { path: k_p(), pol: k_pol() }));
    assert(policy_ok(k_pol()));
    assert(eval(k_p(), k_pol()) =~= (8u8, k_c())) by (compute_only);
    assert(seq![0u8, 8u8] + enc_bytes(k_c()) =~= k_b()) by (compute_only);
    assert(response(k_w()) =~= k_b());
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(response(k_w()) != k_m());
}
} // verus!
