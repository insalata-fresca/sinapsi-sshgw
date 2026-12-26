import Gate.Spec.Model
/-! M07.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def W : Bytes := [1, 0, 3, 47, 196, 176, 0, 0, 0, 0, 0, 1, 0, 2, 42, 42, 0, 1, 0, 2, 47, 105, 0, 0, 0, 0]
def B : Bytes := [0, 8, 0, 3, 47, 196, 176]
def M : Bytes := [0, 0, 0, 3, 47, 196, 176]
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
