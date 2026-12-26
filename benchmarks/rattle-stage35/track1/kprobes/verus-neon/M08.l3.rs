// M08.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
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
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 16u8, 99u8, 97u8, 116u8, 32u8, 97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 117u8, 116u8, 0u8, 0u8, 1u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 2u8, 3u8, 6u8, 255u8, 255u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8] }
spec fn k_cmd() -> Seq<u8> { seq![99u8, 97u8, 116u8, 32u8, 97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 117u8, 116u8] }
spec fn k_cls() -> Seq<u8> { seq![0u8] }
proof fn k_l3()
{
    assert(read_bytes_spec(k_w(), 1) =~= Some((k_cmd(), 19int))) by (compute_only);
    assert(k_w().len() == 23 && k_w()[0] == 3 && k_w()[19] == 0 && k_cmd().len() == 16) by (compute_only);
    assert(read_u16_spec(k_w(), 20) =~= Some((1nat, 22int))) by (compute_only);
    assert(k_w().subrange(22, 23) =~= k_cls()) by (compute_only);
    assert(k_cls().len() == 1);
    assert(k_cls()[0] == 0);
    assert(all_valid_classes(k_cls()));
    assert(decode_op03_spec(k_w()) =~= Some((k_cmd(), 0u8, k_cls())));
    assert(is_valid_utf8(k_cmd()) && !is_blank_spec(k_cmd())) by (compute_only);
    assert(lex_spec(k_cmd()) == lex_step_spec(k_cmd(), LexStateSpec { segs: Seq::empty(), seg: seq![seq![99u8, 97u8, 116u8], seq![97u8]], tok: Seq::empty(), in_tok: false, quoted: false, q: 0, expand: false, i: 6 })) by (compute_only);
    assert(all_digits_spec(Seq::<u8>::empty()));
    assert(redir_spec(k_cmd(), 6, true) =~= None::<int>) by (compute_only);
    assert(k_cmd()[6] == 62) by (compute_only);
    assert(lex_step_spec(k_cmd(), LexStateSpec { segs: Seq::empty(), seg: seq![seq![99u8, 97u8, 116u8], seq![97u8]], tok: Seq::empty(), in_tok: false, quoted: false, q: 0, expand: false, i: 6 }) == LexResultSpec::Err(6u8, 0u8));
    assert(lex_spec(k_cmd()) == LexResultSpec::Err(6u8, 0u8));
    assert(spec_aggregate(k_cmd(), 0u8, k_cls()) == AggExecResult::Ok(AggVerdict { decision: 0, tier: 3, deny_kind: 2, cause: 3, lex_code: 6, decisive: 65535 }));
    assert(seq![0u8, 0u8, 3u8, 2u8, 3u8, 6u8] + encode_u16_be_prim(65535u16 as nat) =~= k_b()) by (compute_only);
    assert(spec_handle_frame(k_w()) =~= k_b());
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(spec_handle_frame(k_w()) != k_m());
}
} // verus!
