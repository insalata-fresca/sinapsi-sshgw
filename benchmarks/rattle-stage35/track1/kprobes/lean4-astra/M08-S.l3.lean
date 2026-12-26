import Gate.Model
/-! M08-S.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
def W : Bytes := [3, 0, 16, 99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116, 0, 0, 1, 0]
def M : Bytes := [0, 2, 0, 0, 0, 0, 255, 255]
def L3S (f : Bytes → Bytes) : Prop := ∀ body : Bytes, f body = Model.response body
theorem k_eval : Model.response W = M := by decide +kernel
theorem k_L3 : ∀ f, L3S f → f W = M := fun f h => (h W).trans k_eval
end K
#print axioms K.k_L3
