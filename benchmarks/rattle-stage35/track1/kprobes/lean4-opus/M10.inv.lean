import Gate.Spec.Invariants
/-! M10.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
def W : Bytes := [3, 0, 5, 97, 32, 124, 32, 98, 0, 0, 2, 1, 5]
def M : Bytes := [0, 1, 1, 0, 0, 0, 0, 0]
def CMD : Bytes := [97, 32, 124, 32, 98]
def CLS : Bytes := [1, 5]
def SEGS : List (List Bytes) := [[[97]], [[98]]]
theorem k_request : aggRequest CMD 0 CLS = W := by decide +kernel
theorem k_lex : Spec.lex CMD = .ok SEGS := by rfl
theorem k_I4 : ∀ f, I4S f → f W ≠ M := by
  intro f h e
  obtain ⟨k, -, -, h1⟩ := h CMD 0 CLS SEGS (by decide +kernel) (by decide) (by decide +kernel) (by decide +kernel)
    (by decide +kernel) k_lex (by decide +kernel) (by decide +kernel) (by decide +kernel) (by decide +kernel)
  rw [k_request, e] at h1
  simp [M] at h1
end K
#print axioms K.k_I4
