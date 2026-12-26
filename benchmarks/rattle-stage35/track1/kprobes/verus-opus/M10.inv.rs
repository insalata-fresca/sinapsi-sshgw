// M10.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::defs::*;
use crate::invariants::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 5u8, 97u8, 32u8, 124u8, 32u8, 98u8, 0u8, 0u8, 2u8, 1u8, 5u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8, 0u8, 1u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 1u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_cmd() -> Seq<u8> { seq![97u8, 32u8, 124u8, 32u8, 98u8] }
spec fn k_cls() -> Seq<u8> { seq![1u8, 5u8] }
proof fn k_I4()
{
    assert(rd_bytes(k_w(), 1) =~= Some((k_cmd(), 8int))) by (compute_only);
    assert(k_w().subrange(11, k_w().len() as int) =~= k_cls()) by (compute_only);
    assert(k_w().len() == 13 && k_w()[8] == 0 && k_w()[9] == 0 && k_w()[10] == 2) by (compute_only);
    assert(k_cls()[0] == 1);
    assert(k_cls()[1] == 5);
    assert(k_cls().len() == 2);
    assert(parse_agg(k_w()) =~= Some(AggReq { cmd: k_cmd(), raw_secret_hit: false, cls: k_cls() }));
    assert(valid_utf8(k_cmd()) && !blank(k_cmd())) by (compute_only);
    assert(lex(k_cmd()) =~= LexResult::Lexed(seq![seq![seq![97u8]], seq![seq![98u8]]])) by (compute_only);
    assert(lex_within_caps(seq![seq![seq![97u8]], seq![seq![98u8]]]) && seq![seq![seq![97u8]], seq![seq![98u8]]].len() == 2) by (compute_only);
    assert(reaches_step_5(k_cmd(), k_cls()));
    assert(has_secret(k_cls()));
    assert(!i4_secret_dominance(k_w(), k_m()));
}
} // verus!
