import Gate.Spec.Model
/-! M06.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def W : List UInt8 := [1, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 49, 0, 1, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 63, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
def B : List UInt8 := [0, 5, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 49]
def M : List UInt8 := [0, 0, 0, 10, 47, 100, 101, 109, 111, 47, 107, 101, 121, 49]
def L3S (f : ByteArray → ByteArray) : Prop := ∀ body : ByteArray, f body = Spec.specHandleFrame body
theorem k_eval : Spec.specHandleFrameList W = B := by decide +kernel
theorem k_differs : B ≠ M := by decide +kernel
theorem k_L3 : ∀ f, L3S f → (f ⟨W.toArray⟩).data.toList ≠ M := by
  intro f h e
  rw [h] at e
  exact k_differs (k_eval.symm.trans e)
end K
#print axioms K.k_L3
