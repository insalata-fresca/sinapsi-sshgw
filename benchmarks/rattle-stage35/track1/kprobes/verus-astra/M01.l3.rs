// M01.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
verus! {
spec fn k_w() -> Seq<u8> { seq![1u8, 0u8, 27u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 120u8, 47u8, 46u8, 46u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 46u8, 46u8, 47u8, 111u8, 107u8, 0u8, 1u8, 0u8, 16u8, 42u8, 42u8, 47u8, 46u8, 100u8, 101u8, 109u8, 111u8, 45u8, 107u8, 101u8, 121u8, 115u8, 47u8, 42u8, 42u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![0u8, 5u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 0u8, 0u8, 8u8, 47u8, 100u8, 101u8, 109u8, 111u8, 47u8, 111u8, 107u8] }
proof fn k_l3()
{
    assert(s_gate(k_w()) =~= k_b()) by (compute_only);
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(s_gate(k_w()) != k_m());
}
} // verus!
