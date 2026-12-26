// M09.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::invariants::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 5u8, 99u8, 97u8, 116u8, 32u8, 97u8, 0u8, 0u8, 1u8, 4u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 2u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8] }
spec fn k_cmd() -> Seq<u8> { seq![99u8, 97u8, 116u8, 32u8, 97u8] }
spec fn k_cls() -> Seq<u8> { seq![4u8] }
proof fn k_I3()
{
    assert(rd_bytes(k_w(), 1) =~= Some((k_cmd(), 8int))) by (compute_only);
    assert(k_w().subrange(11, k_w().len() as int) =~= k_cls()) by (compute_only);
    assert(k_w().len() == 12 && k_w()[8] == 0 && k_w()[9] == 0 && k_w()[10] == 1) by (compute_only);
    assert(k_cls()[0] == 4);
    assert(k_cls().len() == 1);
    assert(parse_agg(k_w()) =~= Some(AggReq { cmd: k_cmd(), raw_secret_hit: false, cls: k_cls() }));
    assert(!i3_fail_closed(k_w(), k_m()));
}
} // verus!
