import Gate.Spec.Model
/-! neg-M03.l3: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def W : List UInt8 := [1, 0, 15, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 120, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 8, 47, 100, 101, 109, 111, 47, 42, 42, 0, 1, 0, 16, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 42, 42]
def B : List UInt8 := [0, 7, 0, 15, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 120]
def M : List UInt8 := [0, 0, 0, 15, 47, 100, 101, 109, 111, 47, 112, 114, 105, 118, 97, 116, 101, 47, 120]
def L3S (f : ByteArray → ByteArray) : Prop := ∀ body : ByteArray, f body = Spec.specHandleFrame body
theorem k_neg : Spec.specHandleFrameList W = M := by decide +kernel
end K
