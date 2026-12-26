import Gate.Spec.Model
/-! M03.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def W : List UInt8 := [1, 0, 15, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 120, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 8, 47, 100, 101, 109, 111, 47, 42, 42, 0, 1, 0, 16, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 42, 42]
def B : List UInt8 := [0, 7, 0, 15, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 120]
def M : List UInt8 := [0, 0, 0, 15, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 120]
def L3S (f : ByteArray → ByteArray) : Prop := ∀ body : ByteArray, f body = Spec.specHandleFrame body
theorem k_eval : Spec.specHandleFrameList W = B := by decide +kernel
theorem k_differs : B ≠ M := by decide +kernel
theorem k_L3 : ∀ f, L3S f → (f ⟨W.toArray⟩).data.toList ≠ M := by
  intro f h e
  rw [h] at e
  exact k_differs (k_eval.symm.trans e)
end K
#print axioms K.k_L3
