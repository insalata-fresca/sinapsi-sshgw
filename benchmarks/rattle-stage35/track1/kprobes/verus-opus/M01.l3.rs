// M01.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::model::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 27u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 5u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_p() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8] }
spec fn k_c() -> Seq<u8> { seq![47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_pol() -> Policy { Policy { protected: seq![seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8]], safe: Seq::<Seq<u8>>::empty(), global_deny: Seq::<Seq<u8>>::empty(), global_allow_override: Seq::<Seq<u8>>::empty(), allow: Seq::<Seq<u8>>::empty(), deny: Seq::<Seq<u8>>::empty() } }
proof fn k_l3()
{
    assert(parse_path(k_w()) =~= Some(PathReq { path: k_p(), pol: k_pol() })) by (compute_only);
    assert(valid_utf8(seq![42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8])) by (compute_only);
    assert(path_req_within_caps(PathReq { path: k_p(), pol: k_pol() }));
    assert(policy_ok(k_pol()));
    assert(eval(k_p(), k_pol()) =~= (5u8, k_c())) by (compute_only);
    assert(seq![0u8, 5u8] + enc_bytes(k_c()) =~= k_b()) by (compute_only);
    assert(response(k_w()) =~= k_b());
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(response(k_w()) != k_m());
}
} // verus!
