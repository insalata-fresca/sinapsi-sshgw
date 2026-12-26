import Gate.Lexer
import Gate.Wire
/-! M01.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
def XS : Bytes := [0, 27, 47, 100, 101, 109, 111, 47, 120, 47, 46, 46, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 46, 46, 47, 111, 107, 0, 1, 0, 16, 42, 42, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 42, 42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
def M : Bytes := [0, 0, 0, 8, 47, 100, 101, 109, 111, 47, 111, 107]
def S : Bytes := [47, 100, 101, 109, 111, 47, 120, 47, 46, 46, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 46, 46, 47, 111, 107]
def C : Bytes := [47, 100, 101, 109, 111, 47, 111, 107]
def POL : Policy := ⟨[[42, 42, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 42, 42]], [], [], [], [], []⟩
theorem k_request : Req XS S POL := ⟨by rfl, by decide +kernel, by decide +kernel⟩
theorem k_hit : prot POL S = true := by decide +kernel
theorem k_I1 : ∀ f, I1S f → f (1::XS) ≠ M := by
  intro f h e
  obtain ⟨v, c, h1, h2, -⟩ := h XS S POL k_request
  rw [e] at h1
  simp only [M, be16, List.cons_append, List.nil_append, List.cons.injEq, true_and] at h1
  obtain ⟨hv, -, -, hc⟩ := h1
  subst hc
  exact h2 (.inr k_hit) hv.symm
end K
#print axioms K.k_I1
