// M05.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
verus! {
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 42u8, 0u8, 1u8, 0u8, 7u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 42u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 8u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 9u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 97u8, 47u8, 98u8] }
proof fn k_ALLOW_char()
{
    assert(s_b(k_w(),0) == 1 && endpoint(k_w()) <= s_n(k_w())) by (compute_only);
    assert(!policy_safe(k_w(),payload(k_w()),endpoint(k_w()),k_m())) by (compute_only);
    assert(!security(k_w(), k_m()));
}
} // verus!
