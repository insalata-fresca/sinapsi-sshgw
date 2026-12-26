// M09.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 5u8, 99u8, 97u8, 116u8, 32u8, 97u8, 0u8, 0u8, 1u8, 4u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 2u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8] }
proof fn k_I3()
{
    assert(s_b(k_w(),0) == 3 && reads(k_m())) by (compute_only);
    assert(class_bytes(k_w()) =~= seq![4u8]) by (compute_only);
    if security(k_w(), k_m()) { i3_fail_closed(k_w(), k_m()); assert(class_bytes(k_w())[0] == 4); assert(false); }
    assert(!security(k_w(), k_m()));
}
} // verus!
