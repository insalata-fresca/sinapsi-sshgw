// M08.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
verus! {
spec fn k_w() -> Seq<u8> { seq![3u8, 0u8, 16u8, 99u8, 97u8, 116u8, 32u8, 97u8, 32u8, 62u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 117u8, 116u8, 0u8, 0u8, 1u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 0u8, 3u8, 2u8, 3u8, 6u8, 255u8, 255u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8] }
proof fn k_l3()
{
    assert(s_gate(k_w()) =~= k_b()) by (compute_only);
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(s_gate(k_w()) != k_m());
}
} // verus!
