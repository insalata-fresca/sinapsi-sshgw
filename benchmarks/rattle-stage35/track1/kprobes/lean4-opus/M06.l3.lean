import Gate.Spec.Model
/-! M06.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def W : Bytes := [1, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 49, 0, 1, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 63, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
def B : Bytes := [0, 5, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 49]
def M : Bytes := [0, 0, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 49]
def L3S (g : ByteArray → ByteArray) : Prop :=
  ∀ body : ByteArray, (g body).data.toList = Spec.respond body.data.toList
theorem k_eval : Spec.respond W = B := by decide +kernel
theorem k_differs : B ≠ M := by decide +kernel
theorem k_L3 : ∀ g, L3S g → (g ⟨W.toArray⟩).data.toList ≠ M := by
  intro g h e
  have h1 := h ⟨W.toArray⟩
  rw [e] at h1
  exact k_differs (k_eval.symm.trans h1.symm)
end K
#print axioms K.k_L3
