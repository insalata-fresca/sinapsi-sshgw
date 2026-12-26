import Gate.Equivalence
import Gate.PathSecurity
import Gate.PipeSecurity
/-! link: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
def L3S (f : Bytes → Bytes) : Prop := ∀ body : Bytes, f body = Model.response body
theorem link_L3 : L3S core := Proof.L3
theorem link_I1 : I1S core := Security.I1
theorem link_I3 : I3S core := Security.I3
theorem link_I4 : I4S core := Security.I4
end K
#print axioms K.link_L3
#print axioms K.link_I1
#print axioms K.link_I3
#print axioms K.link_I4
