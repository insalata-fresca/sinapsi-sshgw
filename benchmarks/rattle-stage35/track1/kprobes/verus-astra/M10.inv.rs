// M10.inv: K-level probe, see gen_kprobes.py. NOT part of the build.
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 5u8, 97u8, 32u8, 124u8, 32u8, 98u8, 0u8, 0u8, 2u8, 1u8, 5u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 1u8, 0u8, 0u8, 0u8, 1u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 1u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
proof fn k_I4()
{
    assert(valid_pipeline_frame(k_w())) by (compute_only);
    assert(ready(payload(k_w()),class_bytes(k_w()))) by (compute_only);
    assert(class_bytes(k_w()) =~= seq![1u8, 5u8]) by (compute_only);
    assert(k_m()[1] == 1) by (compute_only);
    assert(class_bytes(k_w())[1] == 5);
    if security(k_w(), k_m()) { i4_secret_dominance(k_w(), k_m()); assert(false); }
    assert(!security(k_w(), k_m()));
}
} // verus!
