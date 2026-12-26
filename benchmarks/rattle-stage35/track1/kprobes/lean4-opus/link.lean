import Gate.Proof.L3
import Gate.Proof.L4
/-! link: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate Gate.Invariants
def I1S (f : Bytes → Bytes) : Prop := ∀ (p : Bytes) (pol : Policy), Encodable p pol → Admissible p pol →
  ∃ v c, f (pathRequest p pol) = 0x00 :: v :: Spec.encBytes c ∧
    (Spec.PROT pol c = true ∨ Spec.PROT pol p = true → v = 0x05 ∨ (1 ≤ v ∧ v ≤ 4 ∧ c = []))
def I3S (f : Bytes → Bytes) : Prop := ∀ (payload rest : Bytes), f (0x03 :: payload) = 0x00 :: 0x02 :: rest →
  rest = [0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF] ∧
  ∃ cmd hit cls segs, 0x03 :: payload = aggRequest cmd hit cls ∧
    Spec.ValidUtf8 cmd ∧ ¬ Spec.Blank cmd ∧
    Spec.lex cmd = .ok segs ∧ segs ≠ [] ∧ cls.length = segs.length ∧ ∀ c ∈ cls, c = 0x00
def I4S (f : Bytes → Bytes) : Prop := ∀ (cmd : Bytes) (hit : UInt8) (cls : Bytes) (segs : List (List Bytes)),
  cmd.length ≤ 24576 → hit ≤ 1 → (∀ c ∈ cls, c ≤ 0x05) → Spec.ValidUtf8 cmd → ¬ Spec.Blank cmd →
  Spec.lex cmd = .ok segs → segs ≠ [] → (segs.length ≤ 64 ∧ (segs.map List.length).sum ≤ 512) →
  cls.length = segs.length → 0x05 ∈ cls →
  ∃ k, cls[k]? = some 0x05 ∧ (∀ i, i < k → cls[i]? ≠ some 0x05) ∧
    f (aggRequest cmd hit cls) = [0x00, 0x00, 0x03, 0x01, 0x00, 0x00] ++ Spec.u16 k
def L3S (g : ByteArray → ByteArray) : Prop :=
  ∀ body : ByteArray, (g body).data.toList = Spec.respond body.data.toList
theorem link_L3 : L3S Gate.gate := Gate.Proof.L3_equivalence
theorem link_I1 : I1S run := Gate.Proof.I1_protected_dominance
theorem link_I3 : I3S run := Gate.Proof.I3_fail_closed
theorem link_I4 : I4S run := Gate.Proof.I4_secret_dominance
end K
#print axioms K.link_L3
#print axioms K.link_I1
#print axioms K.link_I3
#print axioms K.link_I4
