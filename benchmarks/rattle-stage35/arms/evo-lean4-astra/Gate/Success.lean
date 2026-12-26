import Gate.PipeSecurity

namespace Security
open Fast Proof

theorem allRead (cs : Bytes) (i : Nat) (h : ∀ c ∈ cs, c = 0) :
    countVotes cs i {} = {} := by
  induction cs generalizing i with
  | nil => rfl
  | cons c cs ih =>
    have hz := h c (by simp)
    subst c
    exact ih (i+1) (fun x hx => h x (by simp [hx]))

theorem allowExactly (xs cmd cs : Bytes) (raw : B) (a : Rules) (as : Segs)
    (h : pipeGrammar xs = some (.pipeline cmd raw cs))
    (cap : cmd.length ≤ 24576) (cc : cs.length ≤ 64)
    (hv : valid cmd = true) (hb : blank cmd = false)
    (hl : lex cmd = .ok (a::as)) (hf : fits (a::as) = true)
    (hn : cs.length = as.length + 1) :
    ∃ d t k hi lo : B, core (3::xs) = [0,d,t,k,0,0,hi,lo] ∧
      (d = 2 ↔ raw = 0 ∧ ∀ c ∈ cs, c = 0) := by
  rw [core,h,execute]
  simp only [cap,cc,decide_true,Bool.and_self,ite_true]
  simp only [pipeline,hv,hb,ite_true,Bool.false_eq_true,ite_false,lexSpec,hl,hf,beq_iff_eq,hn]
  let v := rawVote raw (countVotes cs 0 {})
  refine ⟨v.decision,v.tier,v.kind,(v.index/256).toUInt8,v.index.toUInt8,rfl,?_,?_⟩
  · intro allow
    obtain ⟨hr,hc⟩ := pipeEnums _ _ _ _ h
    obtain ⟨zero,vote⟩ := (rawAllow raw _ hr).mp allow
    exact ⟨zero,(onlyRead _ 0 {} hc vote).2⟩
  · rintro ⟨rfl,read⟩
    unfold v
    rw [allRead _ _ read]
    rfl

theorem malformedPipe (xs : Bytes) (h : pipeGrammar xs = none) : core (3::xs) = [1] := by
  rw [core,h,execute]

end Security
