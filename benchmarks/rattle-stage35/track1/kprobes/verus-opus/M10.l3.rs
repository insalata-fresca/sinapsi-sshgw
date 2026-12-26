// M10.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::model::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 5u8, 97u8, 32u8, 124u8, 32u8, 98u8, 0u8, 0u8, 2u8, 1u8, 5u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8, 0u8, 1u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 1u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_cmd() -> Seq<u8> { seq![97u8, 32u8, 124u8, 32u8, 98u8] }
spec fn k_cls() -> Seq<u8> { seq![1u8, 5u8] }
proof fn k_l3()
{
    assert(rd_bytes(k_w(), 1) =~= Some((k_cmd(), 8int))) by (compute_only);
    assert(k_w().subrange(11, k_w().len() as int) =~= k_cls()) by (compute_only);
    assert(k_w().len() == 13 && k_w()[8] == 0 && k_w()[9] == 0 && k_w()[10] == 2) by (compute_only);
    assert(k_cls()[0] == 1);
    assert(k_cls()[1] == 5);
    assert(k_cls().len() == 2);
    assert(parse_agg(k_w()) =~= Some(AggReq { cmd: k_cmd(), raw_secret_hit: false, cls: k_cls() }));
    assert(aggregate(k_cmd(), false, k_cls()) == AggResult::Decided(Verdict { decision: 0, tier: 3, deny_kind: 1, cause: 0, lex_code: 0, decisive: 1 })) by (compute_only);
    assert(seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8] + be16(1u16 as int) =~= k_b()) by (compute_only);
    assert(response(k_w()) =~= k_b());
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(response(k_w()) != k_m());
}
} // verus!
