import Gate.Lexer
import Gate.Wire
/-! M10.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
def Req (xs s : Bytes) (p : Policy) : Prop :=
  pathGrammar (groupOf fields) xs = some (.path s p) ∧ inputOK s p = true ∧ wellFormed p = true
def I1S (f : Bytes → Bytes) : Prop := ∀ (xs s : Bytes) (p : Policy), Req xs s p →
  ∃ (v : B) (c : Bytes), f (1::xs) = 0::v::be16 c.length ++ c ∧
    ((prot p c = true ∨ prot p s = true) → v ≠ 0) ∧
    (s.head? = some 47 → valid s = true → wild s = false →
      ∀ z, canonical s = some z → (prot p z = true ∨ prot p s = true) → c = z ∧ v = 5)
def Closed (cmd cs out : Bytes) : Prop :=
  out = [3] ∨ out = [5] ∨
    ∃ d t k cause code hi lo : B, out = [0,d,t,k,cause,code,hi,lo] ∧
      (d = 2 → valid cmd = true ∧ blank cmd = false ∧
        (∃ a as, lex cmd = .ok (a::as) ∧ fits (a::as) = true ∧ cs.length = as.length+1) ∧
        ∀ c ∈ cs, c = 0)
def I3S (f : Bytes → Bytes) : Prop := ∀ (xs cmd cs : Bytes) (raw : B),
  pipeGrammar xs = some (.pipeline cmd raw cs) → Closed cmd cs (f (3::xs))
def I4S (f : Bytes → Bytes) : Prop := ∀ (xs cmd cs : Bytes) (raw : B) (a : Rules) (as : Segs),
  pipeGrammar xs = some (.pipeline cmd raw cs) → cmd.length ≤ 24576 → cs.length ≤ 64 →
  valid cmd = true → blank cmd = false → lex cmd = .ok (a::as) → fits (a::as) = true →
  cs.length = as.length + 1 → 5 ∈ cs →
  ∃ j, j < cs.length ∧ cs[j]? = some 5 ∧ f (3::xs) = [0,0,3,1,0,0,(j/256).toUInt8,j.toUInt8]
def XS : Bytes := [0, 5, 97, 32, 124, 32, 98, 0, 0, 2, 1, 5]
def M : Bytes := [0, 1, 1, 0, 0, 0, 0, 0]
def CMD : Bytes := [97, 32, 124, 32, 98]
def CLS : Bytes := [1, 5]
def SEG : Rules := [[97]]
def SEGS : Segs := [[[98]]]
deriving instance DecidableEq for LexResult
theorem k_request : pipeGrammar XS = some (.pipeline CMD 0 CLS) := by rfl
theorem k_lex : lex CMD = .ok (SEG::SEGS) := by decide +kernel
theorem k_I4 : ∀ f, I4S f → f (3::XS) ≠ M := by
  intro f h e
  obtain ⟨j, -, -, h1⟩ := h XS CMD CLS 0 SEG SEGS k_request (by decide +kernel) (by decide +kernel) (by decide +kernel)
    (by decide +kernel) k_lex (by decide +kernel) (by decide +kernel) (by decide +kernel)
  rw [e] at h1
  simp [M] at h1
end K
#print axioms K.k_I4
