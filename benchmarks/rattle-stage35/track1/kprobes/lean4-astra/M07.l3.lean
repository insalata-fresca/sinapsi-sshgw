import Gate.Model
/-! M07.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
def W : Bytes := [1, 0, 3, 47, 196, 176, 0, 0, 0, 0, 0, 1, 0, 2, 42, 42, 0, 1, 0, 2, 47, 105, 0, 0, 0, 0]
def BASE : Bytes := [0, 8, 0, 3, 47, 196, 176]
def M : Bytes := [0, 0, 0, 3, 47, 196, 176]
def L3S (f : Bytes → Bytes) : Prop := ∀ body : Bytes, f body = Model.response body
theorem k_eval : Model.response W = BASE := by decide +kernel
theorem k_differs : BASE ≠ M := by decide +kernel
theorem k_L3 : ∀ f, L3S f → f W ≠ M := by
  intro f h e
  exact k_differs (k_eval.symm.trans ((h W).symm.trans e))
end K
#print axioms K.k_L3
