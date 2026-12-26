import Gate.Spec.Invariants
/-! M08.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
/-- A concrete request below 256 bytes determines its command and its classes. -/
theorem aggInj {W cmd cls : Bytes} {hit : UInt8} (h : W = aggRequest cmd hit cls) (hs : W.length < 256) :
    cmd = (W.drop 3).take (W.getD 2 0).toNat ∧ cls = W.drop (cmd.length + 6) := by
  have hl : W.length = cmd.length + cls.length + 6 := by
    rw [h]; simp [aggRequest, Spec.encBytes, Spec.u16]; omega
  have hn : (W.getD 2 0).toNat = cmd.length := by
    rw [h]; simp [aggRequest, Spec.encBytes, Spec.u16]; omega
  constructor
  · rw [hn, h]; simp [aggRequest, Spec.encBytes, Spec.u16]
  · rw [h]; simp [aggRequest, Spec.encBytes, Spec.u16, List.drop_append]
def T : Bytes := [0, 16, 99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116, 0, 0, 1, 0]
def W : Bytes := 0x03 :: T
def R : Bytes := [0, 0, 0, 0, 255, 255]
def M : Bytes := 0x00 :: 0x02 :: R
theorem k_bytes : W = [3, 0, 16, 99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116, 0, 0, 1, 0] ∧ M = [0, 2, 0, 0, 0, 0, 255, 255] := by decide +kernel
def CMD : Bytes := [99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116]
def CLS : Bytes := [0]
theorem k_I3 : ∀ f, I3S f → f W ≠ M := by
  intro f h e
  obtain ⟨-, cmd, hit, cls, segs, hq, -, -, hlex, -, -, hr⟩ := h T R e
  obtain ⟨h1, h2⟩ := aggInj (W := W) hq (by decide +kernel)
  have h1 : cmd = CMD := h1.trans (by decide +kernel)
  subst h1
  have h2 : cls = CLS := h2.trans (by decide +kernel)
  subst h2
  exact absurd hlex (by rw [show Spec.lex CMD = .error .redirect from by rfl]; simp)
end K
#print axioms K.k_I3
