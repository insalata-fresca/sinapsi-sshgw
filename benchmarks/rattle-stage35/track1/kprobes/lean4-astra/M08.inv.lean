import Gate.Lexer
import Gate.Wire
/-! M08.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
def XS : Bytes := [0, 16, 99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116, 0, 0, 1, 0]
def M : Bytes := [0, 2, 0, 0, 0, 0, 255, 255]
def CMD : Bytes := [99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116]
def CLS : Bytes := [0]
theorem k_request : pipeGrammar XS = some (.pipeline CMD 0 CLS) := by rfl
deriving instance DecidableEq for LexResult
theorem k_lex : lex CMD = .err 6 0 := by decide +kernel
theorem k_I3 : ∀ f, I3S f → f (3::XS) ≠ M := by
  intro f h e
  have h0 := h XS CMD CLS 0 k_request
  rw [e] at h0
  rcases h0 with h1 | h1 | ⟨d, t, k, cause, code, hi, lo, h2, h1⟩
  · exact absurd h1 (by decide)
  · exact absurd h1 (by decide)
  · simp only [M, List.cons.injEq, true_and] at h2
    obtain ⟨hd, -⟩ := h2
    subst hd
    obtain ⟨-, -, ⟨a, as, hl, -⟩, -⟩ := h1 rfl
    rw [k_lex] at hl
    exact absurd hl (by simp)
end K
#print axioms K.k_I3
