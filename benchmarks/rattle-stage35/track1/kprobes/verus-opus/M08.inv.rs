// M08.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::invariants::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 16u8, 99u8, 97u8, 116u8, 32u8, 97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 117u8, 116u8, 0u8, 0u8, 1u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 2u8, 3u8, 6u8, 255u8, 255u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8] }
spec fn k_cmd() -> Seq<u8> { seq![99u8, 97u8, 116u8, 32u8, 97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 117u8, 116u8] }
spec fn k_cls() -> Seq<u8> { seq![0u8] }
proof fn k_I3()
{
    assert(rd_bytes(k_w(), 1) =~= Some((k_cmd(), 19int))) by (compute_only);
    assert(k_w().subrange(22, k_w().len() as int) =~= k_cls()) by (compute_only);
    assert(k_w().len() == 23 && k_w()[19] == 0 && k_w()[20] == 0 && k_w()[21] == 1) by (compute_only);
    assert(k_cls()[0] == 0);
    assert(k_cls().len() == 1);
    assert(parse_agg(k_w()) =~= Some(AggReq { cmd: k_cmd(), raw_secret_hit: false, cls: k_cls() }));
    assert(lex(k_cmd()) == LexResult::Error(6, 0)) by (compute_only);
    assert(!i3_fail_closed(k_w(), k_m()));
}
} // verus!
