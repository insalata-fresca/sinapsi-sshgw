// M10.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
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
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 5u8, 97u8, 32u8, 124u8, 32u8, 98u8, 0u8, 0u8, 2u8, 1u8, 5u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8, 0u8, 1u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 1u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_cmd() -> Seq<u8> { seq![97u8, 32u8, 124u8, 32u8, 98u8] }
spec fn k_cls() -> Seq<u8> { seq![1u8, 5u8] }
proof fn k_I4(frame: &[u8], out: Vec<u8>)
    requires frame@ == k_w(), call_ensures(theorem_i4_secret_dominance, (frame,), out),
    ensures out@ != k_m(),
{
    assert(read_bytes_spec(k_w(), 1) =~= Some((k_cmd(), 8int))) by (compute_only);
    assert(k_w().len() == 13 && k_w()[0] == 3 && k_w()[8] == 0 && k_cmd().len() == 5) by (compute_only);
    assert(read_u16_spec(k_w(), 9) =~= Some((2nat, 11int))) by (compute_only);
    assert(k_w().subrange(11, 13) =~= k_cls()) by (compute_only);
    assert(k_cls().len() == 2);
    assert(k_cls()[0] == 1);
    assert(k_cls()[1] == 5);
    assert(all_valid_classes(k_cls()));
    assert(decode_op03_spec(k_w()) =~= Some((k_cmd(), 0u8, k_cls())));
    assert(is_valid_utf8(k_cmd()) && !is_blank_spec(k_cmd())) by (compute_only);
    assert(lex_spec(k_cmd()) =~= LexResultSpec::Ok(seq![seq![seq![97u8]], seq![seq![98u8]]])) by (compute_only);
    assert(lex_within_limits_spec(seq![seq![seq![97u8]], seq![seq![98u8]]]) && seq![seq![seq![97u8]], seq![seq![98u8]]].len() == 2) by (compute_only);
    assert(k_m().len() == 8 && k_m()[0] == 0 && k_m()[1] == 1) by (compute_only);
    assert(call_requires(theorem_i4_secret_dominance, (frame,)));
}
} // verus!
