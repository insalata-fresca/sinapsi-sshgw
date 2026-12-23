import Gate.Bridge

namespace Security
open Fast Proof

theorem enums (xs cmd cs : Bytes) (raw : B)
    (h : pipeGrammar xs = some (.pipeline cmd raw cs)) : ∀ c ∈ cs, c ≤ 5 := by
  unfold pipeGrammar at h
  cases hx : field xs with
  | none => simp_all
  | some a =>
    obtain ⟨s,r⟩ := a
    cases r with
    | nil => simp_all
    | cons b rest =>
      cases hr : field rest with
      | none => simp_all
      | some pair =>
        obtain ⟨classes,z⟩ := pair
        simp [hx,hr,guard, List.all_eq_true] at h
        split at h <;> simp_all [failure]

theorem readEnum (c : UInt8) (le : c ≤ 5) (ns : c ≠ 5) (nd : c ≠ 3 ∧ c ≠ 4)
    (nw : c ≠ 1 ∧ c ≠ 2) : c = 0 := by
  simp only [UInt8.le_iff_toNat_le, Ne, ← UInt8.toNat_inj] at *
  simp at *
  omega

theorem onlyRead (cs : Bytes) (i : Nat) (v : Vote) (cap : ∀ c ∈ cs, c ≤ 5)
    (h : (countVotes cs i v).decision = 2) :
    v.decision = 2 ∧ ∀ c ∈ cs, c = 0 := by
  induction cs generalizing i v with
  | nil => exact ⟨h,by simp⟩
  | cons c cs ih =>
    rw [countVotes] at h
    split at h
    · simp at h
    rename_i ns
    have hc := cap c (by simp)
    obtain ⟨hv,all⟩ := ih (i+1) _ (fun b hb => cap b (by simp [hb])) h
    split at hv
    · simp_all
    split at hv
    · simp at hv
    split at hv
    · simp at hv
    refine ⟨hv,?_⟩
    simp only [beq_iff_eq, Bool.or_eq_true, not_or] at *
    have hz : c = 0 := by apply readEnum <;> assumption
    simpa [hz] using all

def Closed (cmd cs out : Bytes) : Prop :=
  out = [3] ∨ out = [5] ∨
    ∃ d t k cause code hi lo : B, out = [0,d,t,k,cause,code,hi,lo] ∧
      (d = 2 → valid cmd = true ∧ blank cmd = false ∧
        (∃ a as, lex cmd = .ok (a::as) ∧ fits (a::as) = true ∧ cs.length = as.length+1) ∧
        ∀ c ∈ cs, c = 0)

theorem denied (cmd cs : Bytes) (cause kind code : B) :
    Closed cmd cs (reject cause kind code) :=
  .inr (.inr ⟨0,3,kind,cause,code,(65535/256 : Nat).toUInt8,(65535 : Nat).toUInt8,rfl,by intro h; contradiction⟩)

theorem I3 (xs cmd cs : Bytes) (raw : B)
    (h : pipeGrammar xs = some (.pipeline cmd raw cs)) : Closed cmd cs (core (3::xs)) := by
  rw [core,h,execute]
  split
  · rw [pipeline, lexSpec]
    cases hv : valid cmd with
    | false => exact denied _ _ _ _ _
    | true =>
      cases hb : blank cmd with
      | true => exact denied _ _ _ _ _
      | false =>
        cases hl : lex cmd with
        | err e d => exact denied _ _ _ _ _
        | ok ss =>
          cases ss with
          | nil => exact denied _ _ _ _ _
          | cons a as =>
            simp only [Bool.false_eq_true, ite_false, ite_true]
            split
            · rename_i hf
              split
              · rename_i hn
                let v := countVotes cs 0 {}
                refine .inr (.inr ⟨v.decision,v.tier,v.kind,0,0,
                  (v.index/256).toUInt8,v.index.toUInt8,rfl,?_⟩)
                intro allow
                exact ⟨hv,hb,⟨a,as,hl,hf,eq_of_beq hn⟩,(onlyRead cs 0 {} (enums _ _ _ _ h) allow).2⟩
              · exact .inr (.inl rfl)
            · exact .inl rfl
  · exact .inl rfl

theorem secret (cs : Bytes) (i : Nat) (v : Vote) (h : 5 ∈ cs) :
    ∃ j, j < cs.length ∧ cs[j]? = some 5 ∧ countVotes cs i v = ⟨0,3,1,i+j⟩ := by
  induction cs generalizing i v with
  | nil => contradiction
  | cons c cs ih =>
    by_cases he : c = 5
    · subst c; exact ⟨0,by simp,rfl,by simp [countVotes]⟩
    have ht : 5 ∈ cs := (List.mem_cons.mp h).resolve_left (Ne.symm he)
    simp only [countVotes,beq_iff_eq,he,ite_false]
    generalize (if v.decision = 0 then _ else _) = w
    obtain ⟨j,hj,atj,hv⟩ := ih (i+1) w ht
    exact ⟨j+1,by simpa using hj,atj,by rw [hv, show i+1+j = i+(j+1) by omega]⟩

theorem I4 (xs cmd cs : Bytes) (raw : B) (a : Rules) (as : Segs)
    (h : pipeGrammar xs = some (.pipeline cmd raw cs))
    (cap : cmd.length ≤ 24576) (cc : cs.length ≤ 64)
    (hv : valid cmd = true) (hb : blank cmd = false)
    (hl : lex cmd = .ok (a::as)) (hf : fits (a::as) = true)
    (hn : cs.length = as.length + 1) (hs : 5 ∈ cs) :
    ∃ j, j < cs.length ∧ cs[j]? = some 5 ∧
      core (3::xs) = [0,0,3,1,0,0,(j/256).toUInt8,j.toUInt8] := by
  obtain ⟨j,hj,atj,hvote⟩ := secret cs 0 {} hs
  refine ⟨j,hj,atj,?_⟩
  rw [core,h,execute]
  simp only [cap,cc,decide_true,Bool.and_self,ite_true]
  simp only [ite_true,pipeline,hv,hb,Bool.false_eq_true,
    ite_false,lexSpec,hl,hf,beq_iff_eq,hn,hvote,Nat.zero_add]
  rfl

end Security
