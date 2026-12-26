// M02.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
verus! {
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 18u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8, 0u8, 1u8, 0u8, 12u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 5u8, 0u8, 13u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 13u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 100u8, 101u8, 118u8, 47u8, 116u8, 116u8, 121u8] }
proof fn k_I1()
{
    assert(valid_path_frame(k_w())) by (compute_only);
    assert(s_prot(s_key(s_canon(payload(k_w()),1,s_empty()).1).3,lists(k_w()).0,lists(k_w()).1)) by (compute_only);
    assert(grants(k_m())) by (compute_only);
    if security(k_w(), k_m()) { i1_protected(k_w(), k_m()); assert(false); }
    assert(!security(k_w(), k_m()));
}
proof fn k_ALLOW_char()
{
    assert(s_b(k_w(),0) == 1 && endpoint(k_w()) <= s_n(k_w())) by (compute_only);
    assert(!policy_safe(k_w(),payload(k_w()),endpoint(k_w()),k_m())) by (compute_only);
    assert(!security(k_w(), k_m()));
}
} // verus!
