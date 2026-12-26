// M11.l3: K-level probe, see gen_kprobes.py. NOT part of the build.
use vstd::prelude::*;
use crate::spec_primitives::*;
use crate::path_policy::*;
use crate::l4_invariants::*;
use crate::unicode_table::*;
use crate::spec_l3::*;
use crate::aggregate::*;
use crate::wire::*;
verus! {
spec fn k_w() -> Seq<u8> { seq![4u8, 0u8, 5u8, 99u8, 97u8, 116u8, 32u8, 97u8, 0u8, 0u8, 1u8, 0u8] }
spec fn k_b() -> Seq<u8> { seq![2u8] }
spec fn k_m() -> Seq<u8> { seq![0u8, 2u8, 0u8, 0u8, 0u8, 0u8, 255u8, 255u8] }
proof fn k_l3()
{
    assert(spec_handle_frame(k_w()) =~= k_b()) by (compute_only);
    assert(!(k_b() =~= k_m())) by (compute_only);
    assert(spec_handle_frame(k_w()) != k_m());
}
} // verus!
