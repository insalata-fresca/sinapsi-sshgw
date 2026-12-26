import Gate.Bridge

namespace Security
open Fast Proof

def PathRequest (xs s : Bytes) (p : Policy) : Prop :=
  pathGrammar (groupOf fields) xs = some (.path s p) ∧
  inputOK s p = true ∧ wellFormed p = true

theorem pathWire (xs s : Bytes) (p : Policy) (h : PathRequest xs s p) :
    core (1::xs) = path s p := by
  obtain ⟨parse,cap,ok⟩ := h
  rw [core,decodeSpec,parse,execute,ite_eq_left cap,ite_eq_left ok]

theorem I1 (xs s : Bytes) (p : Policy) (h : PathRequest xs s p) :
    ∃ (v : B) (c : Bytes), core (1::xs) = 0::v::be16 c.length ++ c ∧
      ((prot p c = true ∨ prot p s = true) → v ≠ 0) ∧
      (s.head? = some 47 → valid s = true → wild s = false →
        ∀ z, canonical s = some z → (prot p z = true ∨ prot p s = true) →
        c = z ∧ v = 5) := by
  rw [pathWire _ _ _ h]
  simp only [path, normalizeSpec, bne_iff_ne, Bool.not_eq_true']
  split
  · exact ⟨1,[],rfl,fun _ => by decide,fun hh => absurd hh (by assumption)⟩
  split
  · refine ⟨2,[],rfl,fun _ => by decide,?_⟩
    intro _ hv; simp_all
  split
  · refine ⟨3,[],rfl,fun _ => by decide,?_⟩
    intro _ _ hw; simp_all
  cases hc : canonical s with
  | none => exact ⟨4,[],rfl,fun _ => by decide,by simp⟩
  | some c =>
    refine ⟨decideKey p s c,c,rfl,?_,?_⟩
    · intro hp
      simp only [decideKey, protSpec, Bool.or_eq_true, hp, ite_true]
      decide
    · intro _ _ _ z hz hp
      obtain rfl := Option.some.inj hz
      simp only [decideKey, protSpec, Bool.or_eq_true, hp, ite_true, and_self]

def strengthen (p : Policy) (a b d : Rules) : Policy :=
  {p with protect := p.protect ++ a, globalDeny := p.globalDeny ++ b, deny := p.deny ++ d}

theorem moreHit (rs more : Rules) (k : Key) (h : hit rs k = true) :
    hit (rs ++ more) k = true := by
  simp only [hitSpec,anyRule,List.any_append] at *
  simp [h]

theorem moreProt (p : Policy) (a b d : Rules) (k : Key) (h : protectedKey p k = true) :
    protectedKey (strengthen p a b d) k = true := by
  simp only [protectedKey, Bool.and_eq_true] at *
  exact ⟨h.1, moreHit _ _ _ h.2⟩

theorem keyMono (p : Policy) (a b d : Rules) (s c : Bytes)
    (h : decideKey (strengthen p a b d) s c = 0) : decideKey p s c = 0 := by
  have pc := moreProt p a b d (makeKey c)
  have ps := moreProt p a b d (makeKey s)
  have gd := moreHit p.globalDeny b (makeKey c)
  have dn := moreHit p.deny d (makeKey c)
  simp only [decideKey, Bool.or_eq_true, Bool.and_eq_true, Bool.not_eq_true'] at h ⊢
  split at h
  · contradiction
  rename_i hp
  rw [ite_eq_right (fun e => hp (e.imp pc ps))]
  split at h
  · split at h <;> contradiction
  rename_i nd
  rw [ite_eq_right (fun e => nd (dn e))]
  split at h
  · contradiction
  rename_i ng
  rw [ite_eq_right (fun e => ng ⟨gd e.1,e.2⟩)]
  exact h

-- The implication concerns the actual response bytes after steps 1–6.
def ServerPriority (xs s : Bytes) (p : Policy) : Prop :=
  s.head? = some 47 → valid s = true → wild s = false →
    ∀ c, canonical s = some c → prot p c = false → prot p s = false →
      anyRule p.deny (key c) = true →
      core (1::xs) = 0 :: (if p.allow.isEmpty then 8 else 7) :: be16 c.length ++ c

theorem serverPriority (xs s : Bytes) (p : Policy) (h : PathRequest xs s p) :
    ServerPriority xs s p := by
  intro abs hv hw c hc pc ps dn
  rw [pathWire _ _ _ h]
  simp only [path, normalizeSpec, abs, hv, hw, hc, bne_self_eq_false,
    Bool.not_true, Bool.false_eq_true, ite_false]
  simp only [decideKey, protSpec, pc, ps, Bool.or_self, Bool.false_eq_true, ite_false]
  simp only [keySpec, hitSpec, dn, ite_true]
  rfl

theorem I2 (xs ys s : Bytes) (p : Policy) (a b d : Rules)
    (old : PathRequest xs s p) (new : PathRequest ys s (strengthen p a b d)) :
    (∃ (v w : B) (c : Bytes),
      core (1::xs) = 0::v::be16 c.length ++ c ∧
      core (1::ys) = 0::w::be16 c.length ++ c ∧ (w = 0 → v = 0)) ∧
    ServerPriority xs s p ∧ ServerPriority ys s (strengthen p a b d) := by
  refine ⟨?_,serverPriority _ _ _ old,serverPriority _ _ _ new⟩
  rw [pathWire _ _ _ old, pathWire _ _ _ new]
  unfold path
  split
  · exact ⟨1,1,[],rfl,rfl,id⟩
  split
  · exact ⟨2,2,[],rfl,rfl,id⟩
  split
  · exact ⟨3,3,[],rfl,rfl,id⟩
  cases normalize s with
  | none => exact ⟨4,4,[],rfl,rfl,id⟩
  | some c => exact ⟨_,_,c,rfl,rfl,keyMono p a b d s c⟩

end Security
