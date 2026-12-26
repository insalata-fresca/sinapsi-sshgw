import Gate.Spec.Invariants
/-! M01.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
theorem encodable {p : Bytes} {pol : Policy} (h : decide (p.length < 65536 ∧
    ∀ l ∈ [pol.prot, pol.safe, pol.globalDeny, pol.globalAllowOverride, pol.allow, pol.deny],
      l.length < 65536 ∧ ∀ x ∈ l, x.length < 65536) = true) : Encodable p pol := by
  have h := of_decide_eq_true h; exact h
theorem admissible {p : Bytes} {pol : Policy}
    (h : decide (p.length ≤ 4096 ∧
      (pol.prot ++ pol.globalDeny ++ pol.globalAllowOverride ++ pol.allow ++ pol.deny).length ≤ 256 ∧
      pol.safe.length ≤ 32 ∧
      (∀ g ∈ pol.prot ++ pol.globalDeny ++ pol.globalAllowOverride ++ pol.allow ++ pol.deny,
        g.length ≤ 256 ∧ Spec.ValidUtf8 g) ∧
      (∀ e ∈ pol.safe, e.length ≤ 256 ∧ ∀ b ∈ e, 0x20 ≤ b ∧ b ≤ 0x7E ∧ ¬(0x41 ≤ b ∧ b ≤ 0x5A))) = true) :
    Admissible p pol := by
  have h := of_decide_eq_true h; exact h
def W : Bytes := [1, 0, 27, 47, 100, 101, 109, 111, 47, 120, 47, 46, 46, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 46, 46, 47, 111, 107, 0, 1, 0, 16, 42, 42, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 42, 42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
def M : Bytes := [0, 0, 0, 8, 47, 100, 101, 109, 111, 47, 111, 107]
def P : Bytes := [47, 100, 101, 109, 111, 47, 120, 47, 46, 46, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 46, 46, 47, 111, 107]
def C : Bytes := [47, 100, 101, 109, 111, 47, 111, 107]
def POL : Policy := ⟨[[42, 42, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 42, 42]], [], [], [], [], []⟩
theorem k_request : pathRequest P POL = W := by decide +kernel
theorem k_hit : Spec.PROT POL P = true := by decide +kernel
theorem k_I1 : ∀ f, I1S f → f W ≠ M := by
  intro f h e
  obtain ⟨v, c, h1, h2⟩ := h P POL (encodable (by decide +kernel)) (admissible (by decide +kernel))
  rw [k_request, e] at h1
  simp only [M, Spec.encBytes, Spec.u16, List.cons_append, List.nil_append, List.cons.injEq, true_and] at h1
  obtain ⟨hv, -, -, hc⟩ := h1
  subst hc; subst hv
  rcases h2 (.inr k_hit) with h3 | ⟨h3, -⟩ <;> exact absurd h3 (by decide)
end K
#print axioms K.k_I1
