import Gate.Spec.Model
/-! M07.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def W : List UInt8 := [1, 0, 3, 47, 196, 176, 0, 0, 0, 0, 0, 1, 0, 2, 42, 42, 0, 1, 0, 2, 47, 105, 0, 0, 0, 0]
def B : List UInt8 := [0, 8, 0, 3, 47, 196, 176]
def M : List UInt8 := [0, 0, 0, 3, 47, 196, 176]
def L3S (f : ByteArray → ByteArray) : Prop := ∀ body : ByteArray, f body = Spec.specHandleFrame body
theorem k_eval : Spec.specHandleFrameList W = B := by decide +kernel
theorem k_differs : B ≠ M := by decide +kernel
theorem k_L3 : ∀ f, L3S f → (f ⟨W.toArray⟩).data.toList ≠ M := by
  intro f h e
  rw [h] at e
  exact k_differs (k_eval.symm.trans e)
end K
#print axioms K.k_L3
