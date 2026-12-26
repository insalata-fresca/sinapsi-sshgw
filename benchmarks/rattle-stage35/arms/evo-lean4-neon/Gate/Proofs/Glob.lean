import Gate.Core.Glob
import Gate.Spec.Predicates
import Gate.Proofs.Utf8

/-!
  Proofs tying `Core.Glob` (in-place right-to-left DP) directly to
  `Spec.Predicates` (`specTokenize`, inductive `SpecMatchesTokens`, `SpecMatchKey`, `SpecMatch`, `SpecAny`).
-/

namespace Gate.Proofs

private theorem list_drop_cons_u16 (l : List UInt16) (i : Nat) (hi : i < l.length) :
    l.drop i = l[i] :: l.drop (i + 1) :=
  List.drop_eq_getElem_cons hi

private theorem specTokenize_star_of_ne (u : UInt16) (hu : u ≠ 0x002A) (rest : List UInt16) :
    Spec.specTokenize (0x002A :: u :: rest) = .star :: Spec.specTokenize (u :: rest) := by
  conv => lhs; unfold Spec.specTokenize
  split
  · contradiction
  · rename_i hEq; injection hEq with _ hEq2; injection hEq2 with hEq3 _; exact absurd hEq3 hu
  · rename_i hEq; injection hEq with _ hEq2; rw [hEq2]
  · rename_i hEq; injection hEq with hEq1 _; exact absurd hEq1 (by decide)
  · rename_i u' _ _ hne42 _ hEq; injection hEq with hEq1 _; exact absurd hEq1.symm hne42

private theorem specTokenize_lit_of_ne (u : UInt16) (h1 : u ≠ 0x002A) (h2 : u ≠ 0x003F) (rest : List UInt16) :
    Spec.specTokenize (u :: rest) = .lit u :: Spec.specTokenize rest := by
  conv => lhs; unfold Spec.specTokenize
  split
  · contradiction
  · rename_i hEq; injection hEq with hEq1 _; exact absurd hEq1 h1
  · rename_i hEq; injection hEq with hEq1 _; exact absurd hEq1 h1
  · rename_i hEq; injection hEq with hEq1 _; exact absurd hEq1 h2
  · rename_i hEq; injection hEq with hEq1 hEq2; rw [hEq1, hEq2]

theorem execTokenizeLoop_eq (units : Array UInt16) (i : Nat) (acc : Array GlobToken) :
    (Core.execTokenizeLoop units i acc).toList =
      acc.toList ++ Spec.specTokenize (units.toList.drop i) := by
  unfold Core.execTokenizeLoop
  split
  · rename_i hi
    have hlen : i < units.toList.length := by simpa using hi
    rw [list_drop_cons_u16 units.toList i hlen]
    have hu : units.toList[i] = units[i] := rfl
    rw [hu]
    by_cases hstar : (units[i] == 0x002A) = true
    · simp only [hstar, ↓reduceIte]
      have hu_eq : units[i] = 0x002A := beq_iff_eq.mp hstar
      rw [hu_eq]
      by_cases h2 : i + 1 < units.size
      · simp only [h2, ↓reduceDIte]
        have hlen2 : i + 1 < units.toList.length := by simpa using h2
        rw [list_drop_cons_u16 units.toList (i + 1) hlen2]
        have hu2 : units.toList[i + 1] = units[i + 1] := rfl
        rw [hu2]
        by_cases hstar2 : (units[i + 1] == 0x002A) = true
        · simp only [hstar2, ↓reduceIte]
          have hu2_eq : units[i + 1] = 0x002A := beq_iff_eq.mp hstar2
          rw [hu2_eq, execTokenizeLoop_eq]
          simp [Spec.specTokenize, List.append_assoc]
        · simp only [hstar2, Bool.false_eq_true, ↓reduceIte]
          have hu2_ne : units[i + 1] ≠ 0x002A := fun h => by simp [h] at hstar2
          rw [execTokenizeLoop_eq, specTokenize_star_of_ne units[i + 1] hu2_ne]
          have hback : units[i + 1] :: units.toList.drop (i + 2) = units.toList.drop (i + 1) := by
            rw [← hu2]; exact (list_drop_cons_u16 units.toList (i + 1) hlen2).symm
          rw [hback]
          simp [List.append_assoc]
      · simp only [h2, ↓reduceDIte]
        have hdrop : units.toList.drop (i + 1) = [] := by
          rw [List.drop_eq_nil_iff]; simpa using Nat.not_lt.mp h2
        rw [hdrop, execTokenizeLoop_eq]
        simp [Spec.specTokenize, hdrop]
    · simp only [hstar, Bool.false_eq_true, ↓reduceIte]
      have hu_ne_star : units[i] ≠ 0x002A := fun h => by simp [h] at hstar
      by_cases hq : (units[i] == 0x003F) = true
      · simp only [hq, ↓reduceIte]
        have hu_eq : units[i] = 0x003F := beq_iff_eq.mp hq
        rw [hu_eq, execTokenizeLoop_eq]
        simp [Spec.specTokenize, List.append_assoc]
      · simp only [hq, Bool.false_eq_true, ↓reduceIte]
        have hu_ne_q : units[i] ≠ 0x003F := fun h => by simp [h] at hq
        rw [execTokenizeLoop_eq, specTokenize_lit_of_ne units[i] hu_ne_star hu_ne_q]
        simp [List.append_assoc]
  · rename_i hni
    have hdrop : units.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; simpa using Nat.not_lt.mp hni
    simp [hdrop, Spec.specTokenize]
termination_by units.size - i

theorem execTokenize_eq_specTokenize (units : Array UInt16) :
    (Core.execTokenize units).toList = Spec.specTokenize units.toList := by
  simpa [Core.execTokenize] using execTokenizeLoop_eq units 0 (Array.mkEmpty units.size)

private theorem dpStepSingle_getElem (k : Array UInt16) (pred : UInt16 → Bool) (i : Nat)
    (hi_le : i ≤ k.size)
    (dp : Array Bool) (hdp : dp.size = k.size + 1) (j : Nat) (hj : j ≤ k.size) :
    (Core.dpStepSingle k pred i dp hdp).val[j]'(by have := (Core.dpStepSingle k pred i dp hdp).property; omega) =
      if j < i then dp[j]'(by omega)
      else if hjk : j < k.size then pred k[j] && dp[j + 1]'(by omega)
      else false := by
  unfold Core.dpStepSingle
  split
  · rename_i hi
    let v := pred k[i] && dp[i + 1]'(by omega)
    let dp' := dp.set i v (by omega)
    have hdp' : dp'.size = k.size + 1 := by simp [dp', hdp]
    have ih := dpStepSingle_getElem k pred (i + 1) (by omega) dp' hdp' j hj
    rw [ih]
    by_cases hlt : j < i
    · have hlt1 : j < i + 1 := by omega
      simp only [hlt, hlt1, ↓reduceIte]
      have hne : i ≠ j := by omega
      exact Array.getElem_set_ne (by omega) (by omega) hne
    · by_cases heq : j = i
      · subst heq
        have hlt1 : j < j + 1 := by omega
        simp only [Nat.lt_irrefl, ↓reduceIte, hlt1, hi, ↓reduceDIte]
        simp [dp', v]
      · have hgt : ¬ j < i + 1 := by omega
        simp only [hlt, hgt, ↓reduceIte]
        by_cases hjk : j < k.size
        · simp only [hjk, ↓reduceDIte]
          have hne : i ≠ j + 1 := by omega
          rw [Array.getElem_set_ne (by omega) (by omega) hne]
        · simp [hjk]
  · rename_i hni
    by_cases hlt : j < i
    · have hne : k.size ≠ j := by omega
      simp only [hlt, ↓reduceIte]
      exact Array.getElem_set_ne (by omega) (by omega) hne
    · have heq : j = k.size := by omega
      subst heq
      simp [hlt, Nat.lt_irrefl]
termination_by k.size - i

private theorem dpStepMany_spec (k : Array UInt16) (ban : UInt16) (tok : GlobToken)
    (htok : (tok = .star ∧ ban = 0x002F) ∨ (tok = .dstar ∧ ban = 0x000A))
    (ts : List GlobToken)
    (rem : Nat) (hrem : rem ≤ k.size)
    (dp : Array Bool) (hdp : dp.size = k.size + 1)
    (hlo : ∀ j (hj : j < rem), dp[j]'(by omega) = true ↔ Spec.SpecMatchesTokens ts (k.toList.drop j))
    (hhi : ∀ j (_hj1 : rem ≤ j) (hj2 : j ≤ k.size),
      dp[j]'(by omega) = true ↔ Spec.SpecMatchesTokens (tok :: ts) (k.toList.drop j)) :
    ∀ j (hj : j ≤ k.size),
      (Core.dpStepMany k ban rem hrem dp hdp).val[j]'(by have := (Core.dpStepMany k ban rem hrem dp hdp).property; omega) = true ↔
        Spec.SpecMatchesTokens (tok :: ts) (k.toList.drop j) := by
  induction rem generalizing dp with
  | zero =>
    intro j hj
    exact hhi j (Nat.zero_le _) hj
  | succ idx ih =>
    unfold Core.dpStepMany
    let v := dp[idx]'(by omega) || (k[idx]'(by omega) != ban && dp[idx + 1]'(by omega))
    let dp' := dp.set idx v (by omega)
    have hdp' : dp'.size = k.size + 1 := by simp [dp', hdp]
    apply ih (by omega) dp' hdp'
    · intro j hj
      have hne : idx ≠ j := by omega
      rw [Array.getElem_set_ne (by omega) (by omega) hne]
      exact hlo j (by omega)
    · intro j hj1 hj2
      by_cases heq : j = idx
      · subst heq
        simp only [dp', Array.getElem_set_self, v, Bool.or_eq_true, Bool.and_eq_true, bne_iff_ne, ne_eq]
        rw [hlo j (by omega), hhi (j + 1) (by omega) (by omega)]
        have hlen : j < k.toList.length := by simpa using (show j < k.size by omega)
        have hdrop : k.toList.drop j = k[j] :: k.toList.drop (j + 1) :=
          list_drop_cons_u16 k.toList j hlen
        rcases htok with ⟨rfl, rfl⟩ | ⟨rfl, rfl⟩
        · constructor
          · rintro (h | ⟨hne, h⟩)
            · have := Spec.SpecMatchesTokens.star (pre := []) (suf := k.toList.drop j) (by simp) h
              simpa using this
            · generalize hl : k.toList.drop (j + 1) = l at h
              cases h with
              | star hpre hsuf =>
                rename_i pre suf
                rw [hdrop, hl]
                have hpre' : ∀ u ∈ k[j] :: pre, u ≠ 0x002F := by
                  intro u hu
                  rcases List.mem_cons.mp hu with rfl | hu'
                  · exact hne
                  · exact hpre u hu'
                exact Spec.SpecMatchesTokens.star (pre := k[j] :: pre) (suf := suf) hpre' hsuf
          · intro h
            rw [hdrop] at h
            generalize hl : (k[j] :: k.toList.drop (j + 1)) = l at h
            cases h with
            | star hpre hsuf =>
              rename_i pre suf
              cases pre with
              | nil =>
                simp at hl; rw [← hdrop] at hl; subst hl
                exact Or.inl hsuf
              | cons p ps =>
                simp at hl
                rcases hl with ⟨rfl, htail⟩
                right
                refine ⟨hpre k[j] (by simp), ?_⟩
                rw [htail]
                exact Spec.SpecMatchesTokens.star (fun u hu => hpre u (by simp [hu])) hsuf
        · constructor
          · rintro (h | ⟨hne, h⟩)
            · have := Spec.SpecMatchesTokens.dstar (pre := []) (suf := k.toList.drop j) (by simp) h
              simpa using this
            · generalize hl : k.toList.drop (j + 1) = l at h
              cases h with
              | dstar hpre hsuf =>
                rename_i pre suf
                rw [hdrop, hl]
                have hpre' : ∀ u ∈ k[j] :: pre, u ≠ 0x000A := by
                  intro u hu
                  rcases List.mem_cons.mp hu with rfl | hu'
                  · exact hne
                  · exact hpre u hu'
                exact Spec.SpecMatchesTokens.dstar (pre := k[j] :: pre) (suf := suf) hpre' hsuf
          · intro h
            rw [hdrop] at h
            generalize hl : (k[j] :: k.toList.drop (j + 1)) = l at h
            cases h with
            | dstar hpre hsuf =>
              rename_i pre suf
              cases pre with
              | nil =>
                simp at hl; rw [← hdrop] at hl; subst hl
                exact Or.inl hsuf
              | cons p ps =>
                simp at hl
                rcases hl with ⟨rfl, htail⟩
                right
                refine ⟨hpre k[j] (by simp), ?_⟩
                rw [htail]
                exact Spec.SpecMatchesTokens.dstar (fun u hu => hpre u (by simp [hu])) hsuf
      · have hne : idx ≠ j := by omega
        rw [Array.getElem_set_ne (by omega) (by omega) hne]
        exact hhi j (by omega) hj2

private theorem dpStepOne_spec (t : GlobToken) (ts : List GlobToken) (k : Array UInt16)
    (dp : Array Bool) (hdp : dp.size = k.size + 1) :
    (∀ j (hj : j ≤ k.size), dp[j]'(by omega) = true ↔ Spec.SpecMatchesTokens ts (k.toList.drop j)) →
    ∀ j (hj : j ≤ k.size),
      (match t with
       | .lit u => Core.dpStepSingle k (· == u) 0 dp hdp
       | .qmark => Core.dpStepSingle k (· != 0x002F) 0 dp hdp
       | .star  => Core.dpStepMany k 0x002F k.size (Nat.le_refl _) dp hdp
       | .dstar => Core.dpStepMany k 0x000A k.size (Nat.le_refl _) dp hdp).val[j]'(by
         have hsz := (match t with
           | .lit u => Core.dpStepSingle k (· == u) 0 dp hdp
           | .qmark => Core.dpStepSingle k (· != 0x002F) 0 dp hdp
           | .star  => Core.dpStepMany k 0x002F k.size (Nat.le_refl _) dp hdp
           | .dstar => Core.dpStepMany k 0x000A k.size (Nat.le_refl _) dp hdp).property
         omega) = true ↔
        Spec.SpecMatchesTokens (t :: ts) (k.toList.drop j) := by
  cases t with
  | lit u =>
    intro hinv j hj
    rw [dpStepSingle_getElem k (· == u) 0 (Nat.zero_le _) dp hdp j hj]
    simp only [Nat.not_lt_zero, ↓reduceIte]
    by_cases hjk : j < k.size
    · simp only [hjk, ↓reduceDIte, Bool.and_eq_true, beq_iff_eq, hinv (j + 1) (by omega)]
      have hdrop_k : k.toList.drop j = k[j] :: k.toList.drop (j + 1) :=
        list_drop_cons_u16 k.toList j (by simpa using hjk)
      rw [hdrop_k]
      constructor
      · rintro ⟨rfl, h⟩; exact Spec.SpecMatchesTokens.lit h
      · intro h; cases h with | lit h' => exact ⟨rfl, h'⟩
    · simp only [hjk, ↓reduceDIte]
      have hdrop_k : k.toList.drop j = [] := by
        rw [List.drop_eq_nil_iff]; simpa using Nat.not_lt.mp hjk
      rw [hdrop_k]
      simp only [Bool.false_eq_true, false_iff]
      intro h; cases h
  | qmark =>
    intro hinv j hj
    rw [dpStepSingle_getElem k (· != 0x002F) 0 (Nat.zero_le _) dp hdp j hj]
    simp only [Nat.not_lt_zero, ↓reduceIte]
    by_cases hjk : j < k.size
    · simp only [hjk, ↓reduceDIte, Bool.and_eq_true, bne_iff_ne, ne_eq, hinv (j + 1) (by omega)]
      have hdrop_k : k.toList.drop j = k[j] :: k.toList.drop (j + 1) :=
        list_drop_cons_u16 k.toList j (by simpa using hjk)
      rw [hdrop_k]
      constructor
      · rintro ⟨hne, h⟩; exact Spec.SpecMatchesTokens.qmark hne h
      · intro h; cases h with | qmark hne h' => exact ⟨hne, h'⟩
    · simp only [hjk, ↓reduceDIte]
      have hdrop_k : k.toList.drop j = [] := by
        rw [List.drop_eq_nil_iff]; simpa using Nat.not_lt.mp hjk
      rw [hdrop_k]
      simp only [Bool.false_eq_true, false_iff]
      intro h; cases h
  | star =>
    intro hinv j hj
    apply dpStepMany_spec k 0x002F .star (Or.inl ⟨rfl, rfl⟩) ts
      k.size (Nat.le_refl _) dp hdp (fun m hm => hinv m (by omega))
    · intro m hm1 hm2
      have hmeq : m = k.size := by omega
      subst hmeq
      have hdrop_k : k.toList.drop k.size = [] := by
        rw [List.drop_eq_nil_iff]; simp
      rw [hinv k.size (Nat.le_refl _), hdrop_k]
      constructor
      · intro h
        have := Spec.SpecMatchesTokens.star (pre := []) (suf := []) (by simp) h
        simpa using this
      · intro h
        generalize hl : ([] : List UInt16) = l at h
        cases h with
        | star _ hsuf =>
          rename_i pre suf
          cases pre with
          | nil => simp at hl; subst hl; exact hsuf
          | cons _ _ => simp at hl
    · exact hj
  | dstar =>
    intro hinv j hj
    apply dpStepMany_spec k 0x000A .dstar (Or.inr ⟨rfl, rfl⟩) ts
      k.size (Nat.le_refl _) dp hdp (fun m hm => hinv m (by omega))
    · intro m hm1 hm2
      have hmeq : m = k.size := by omega
      subst hmeq
      have hdrop_k : k.toList.drop k.size = [] := by
        rw [List.drop_eq_nil_iff]; simp
      rw [hinv k.size (Nat.le_refl _), hdrop_k]
      constructor
      · intro h
        have := Spec.SpecMatchesTokens.dstar (pre := []) (suf := []) (by simp) h
        simpa using this
      · intro h
        generalize hl : ([] : List UInt16) = l at h
        cases h with
        | dstar _ hsuf =>
          rename_i pre suf
          cases pre with
          | nil => simp at hl; subst hl; exact hsuf
          | cons _ _ => simp at hl
    · exact hj

private theorem dpRunTokens_spec (toks : Array GlobToken) (k : Array UInt16)
    (rem : Nat) (hrem : rem ≤ toks.size)
    (dp : Array Bool) (hdp : dp.size = k.size + 1)
    (hinv : ∀ j (hj : j ≤ k.size),
      dp[j]'(by omega) = true ↔ Spec.SpecMatchesTokens (toks.toList.drop rem) (k.toList.drop j)) :
    ∀ j (hj : j ≤ k.size),
      (Core.dpRunTokens toks k rem hrem dp hdp).val[j]'(by have := (Core.dpRunTokens toks k rem hrem dp hdp).property; omega) = true ↔
        Spec.SpecMatchesTokens toks.toList (k.toList.drop j) := by
  induction rem generalizing dp with
  | zero =>
    intro j hj
    simpa [Core.dpRunTokens] using hinv j hj
  | succ ti ih =>
    unfold Core.dpRunTokens
    have hti : ti < toks.size := by omega
    have hti_list : ti < toks.toList.length := by simpa using hti
    have hdrop_tok : toks.toList.drop ti = toks[ti] :: toks.toList.drop (ti + 1) :=
      List.drop_eq_getElem_cons hti_list
    apply ih (by omega)
    intro j hj
    rw [hdrop_tok]
    exact dpStepOne_spec toks[ti] (toks.toList.drop (ti + 1)) k dp hdp hinv j hj

/-- Main DP correctness theorem: `execMatchTokensExact` iff declarative `SpecMatchesTokens`. -/
theorem execMatchTokensExact_iff (toks : Array GlobToken) (k : Array UInt16) :
    Core.execMatchTokensExact toks k = true ↔ Spec.SpecMatchesTokens toks.toList k.toList := by
  unfold Core.execMatchTokensExact
  dsimp only
  have hinit : ∀ j (hj : j ≤ k.size),
      ((Array.replicate (k.size + 1) false).set k.size true (by simp))[j]'(by simp; omega) = true ↔
        Spec.SpecMatchesTokens (toks.toList.drop toks.size) (k.toList.drop j) := by
    intro j hj
    have hdrop_t : toks.toList.drop toks.size = [] := by rw [List.drop_eq_nil_iff]; simp
    rw [hdrop_t]
    by_cases heq : j = k.size
    · subst heq
      have hdrop_k : k.toList.drop k.size = [] := by rw [List.drop_eq_nil_iff]; simp
      rw [hdrop_k]
      simp [Spec.SpecMatchesTokens.nil]
    · have hne : k.size ≠ j := by omega
      rw [Array.getElem_set_ne (by simp) (by simp; omega) hne]
      simp only [Array.getElem_replicate, Bool.false_eq_true, false_iff]
      have hdrop_k : k.toList.drop j = k[j]'(by omega) :: k.toList.drop (j + 1) :=
        list_drop_cons_u16 k.toList j (by simpa using (show j < k.size by omega))
      rw [hdrop_k]
      intro h; cases h
  have hres := dpRunTokens_spec toks k toks.size (Nat.le_refl _) _ (by simp) hinit 0 (Nat.zero_le _)
  simpa using hres

private theorem list_dropLast_append_last {α : Type} (l : List α) (h : 0 < l.length) :
    l = l.dropLast ++ [l[l.length - 1]] := by
  induction l with
  | nil => simp at h
  | cons a rest ih =>
    cases rest with
    | nil => simp
    | cons b bs =>
      have ih' := ih (by simp)
      simp only [List.dropLast_cons_of_ne_nil (by simp : b :: bs ≠ []), List.cons_append,
                 List.length_cons, Nat.add_sub_cancel]
      conv => lhs; rw [ih']
      simp

private theorem array_pop_append_last_gen {α : Type} (k : Array α) (h : 0 < k.size) :
    k.toList = k.pop.toList ++ [k[k.size - 1]] := by
  have hpop : k.pop.toList = k.toList.dropLast := by simp
  rw [hpop]
  exact list_dropLast_append_last k.toList (by simpa using h)

private theorem array_pop_append_last (k : Array UInt16) (h : 0 < k.size) :
    k.toList = k.pop.toList ++ [k[k.size - 1]] :=
  array_pop_append_last_gen k h

private theorem array_pop_pop_append_last2 {α : Type} (a : Array α) (h : 3 ≤ a.size) :
    a.toList = a.pop.pop.toList ++ [a[a.size - 2]'(by omega), a[a.size - 1]'(by omega)] := by
  have h1 := array_pop_append_last_gen a (by omega)
  have hpop_sz : a.pop.size = a.size - 1 := by simp
  have h2 := array_pop_append_last_gen a.pop (by omega)
  have hidx : a.pop[a.pop.size - 1]'(by omega) = a[a.size - 2]'(by omega) := by
    rw [Array.getElem_pop]
    congr 1
    omega
  rw [hidx] at h2
  rw [h1, h2, List.append_assoc]
  rfl

private theorem globToken_beq_iff (a b : GlobToken) : (a == b) = true ↔ a = b := by
  cases a <;> cases b <;> simp [BEq.beq, instBEqGlobToken.beq]

/-- D1 suffix predicate correctness: `execHasSubtreeRootSuffix toks = true` iff
    `toks = U ++ [LIT('/'), DSTAR]` with `U = toks.pop.pop` nonempty. -/
theorem execHasSubtreeRootSuffix_iff (toks : Array GlobToken) :
    Core.execHasSubtreeRootSuffix toks = true ↔
      ∃ u, u ≠ [] ∧ toks.toList = u ++ [.lit 0x002F, .dstar] ∧ toks.pop.pop.toList = u := by
  unfold Core.execHasSubtreeRootSuffix
  constructor
  · intro h
    by_cases h3 : 3 ≤ toks.size
    · simp only [h3, ↓reduceDIte, Bool.and_eq_true, globToken_beq_iff] at h
      rcases h with ⟨h2, h1⟩
      have happ := array_pop_pop_append_last2 toks h3
      rw [h2, h1] at happ
      have hne : toks.pop.pop.toList ≠ [] := by
        intro hemp
        have hl := congrArg List.length hemp
        simp at hl
        omega
      exact ⟨toks.pop.pop.toList, hne, happ, rfl⟩
    · simp [h3] at h
  · rintro ⟨u, hne, htok, _⟩
    have hulen : 0 < u.length := by
      cases u with
      | nil => exact absurd rfl hne
      | cons _ _ => simp
    have hsz : toks.size = u.length + 2 := by
      have hl := congrArg List.length htok
      simpa using hl
    have h3 : 3 ≤ toks.size := by omega
    simp only [h3, ↓reduceDIte, Bool.and_eq_true, globToken_beq_iff]
    have happ := array_pop_pop_append_last2 toks h3
    have heq := happ.symm.trans htok
    have hlen_pp : toks.pop.pop.toList.length = u.length := by
      simp; omega
    have hpair : [toks[toks.size - 2]'(by omega), toks[toks.size - 1]'(by omega)] = [.lit 0x002F, .dstar] :=
      List.append_inj_right heq hlen_pp
    injection hpair with h2 htail
    injection htail with h1 _
    exact ⟨h2, h1⟩

/-- D1 token match theorem: `execMatchTokens` iff `SpecMatchesA` (both DP acceptance rows). -/
theorem execMatchTokens_iff (toks : Array GlobToken) (k : Array UInt16) :
    Core.execMatchTokens toks k = true ↔ Spec.SpecMatchesA toks.toList k.toList := by
  unfold Core.execMatchTokens Spec.SpecMatchesA
  simp only [Bool.or_eq_true, Bool.and_eq_true, execMatchTokensExact_iff, execHasSubtreeRootSuffix_iff]
  constructor
  · rintro (h | ⟨⟨u, hne, htok, hpp⟩, hm⟩)
    · exact Or.inl h
    · rw [hpp] at hm
      exact Or.inr ⟨u, hne, htok, hm⟩
  · rintro (h | ⟨u, hne, htok, hm⟩)
    · exact Or.inl h
    · right
      have hsz : toks.size = u.length + 2 := by
        have hl := congrArg List.length htok; simpa using hl
      have hulen : 0 < u.length := by cases u <;> simp at hne ⊢
      have h3 : 3 ≤ toks.size := by omega
      have happ := array_pop_pop_append_last2 toks h3
      have hlen_pp : toks.pop.pop.toList.length = u.length := by simp; omega
      have hpp : toks.pop.pop.toList = u := List.append_inj_left (happ.symm.trans htok) hlen_pp
      refine ⟨⟨u, hne, htok, hpp⟩, ?_⟩
      rwa [hpp]

/-- Main glob key match theorem (D1): `execMatchKey` iff `SpecMatchKey`. -/
theorem execMatchKey_iff (gk sk : Array UInt16) :
    Core.execMatchKey gk sk = true ↔ Spec.SpecMatchKey gk.toList sk.toList := by
  unfold Core.execMatchKey Spec.SpecMatchKey
  rw [← execTokenize_eq_specTokenize gk]
  by_cases h1 : Core.execMatchTokens (Core.execTokenize gk) sk = true
  · simp only [h1, ↓reduceIte, true_iff]
    exact Or.inl ((execMatchTokens_iff _ _).mp h1)
  · simp only [h1, Bool.false_eq_true, ↓reduceIte]
    have h1' : ¬ Spec.SpecMatchesA (Core.execTokenize gk).toList sk.toList := by
      intro hm; exact h1 ((execMatchTokens_iff _ _).mpr hm)
    by_cases hpos : 0 < sk.size
    · simp only [hpos, ↓reduceDIte]
      by_cases hlf : (sk[sk.size - 1] == 0x000A) = true
      · simp only [hlf, ↓reduceIte]
        have hlfEq : sk[sk.size - 1] = 0x000A := beq_iff_eq.mp hlf
        rw [execMatchTokens_iff]
        constructor
        · intro hm
          right
          refine ⟨sk.pop.toList, ?_, hm⟩
          rw [← hlfEq]
          exact array_pop_append_last sk hpos
        · rintro (hm | ⟨sk', hsk, hm⟩)
          · exact absurd hm h1'
          · have hcat : sk.toList = sk.pop.toList ++ [0x000A] := by
              rw [← hlfEq]; exact array_pop_append_last sk hpos
            have heq : sk.pop.toList = sk' := by
              have h2 := hcat.symm.trans hsk
              exact (List.append_inj_left' h2 rfl)
            rwa [heq]
      · simp only [hlf, Bool.false_eq_true, ↓reduceIte, false_iff]
        rintro (hm | ⟨sk', hsk, _⟩)
        · exact h1' hm
        · have hcat := array_pop_append_last sk hpos
          have h2 := hcat.symm.trans hsk
          have hlast := List.append_inj_right' h2 rfl
          simp only [List.cons.injEq, and_true] at hlast
          simp [hlast] at hlf
    · simp only [hpos, ↓reduceDIte, Bool.false_eq_true, false_iff]
      rintro (hm | ⟨sk', hsk, _⟩)
      · exact h1' hm
      · have hlen := congrArg List.length hsk
        simp at hlen
        omega

theorem execMatchKey_eq_specMatchKeyBool (gk sk : Array UInt16) :
    Core.execMatchKey gk sk = Spec.specMatchKeyBool gk.toList sk.toList := by
  apply Bool.eq_iff_iff.mpr
  rw [execMatchKey_iff, Spec.specMatchKeyBool_iff]

theorem execAnyGlobKey_iff (globs : List ByteArray) (s : List UInt8) (sk : Array UInt16)
    (hsk : Spec.specKey s = some sk.toList) :
    Core.execAnyGlobKey globs sk = true ↔ Spec.SpecAny (globs.map (·.data.toList)) s := by
  induction globs with
  | nil =>
    simp [Core.execAnyGlobKey, Spec.SpecAny]
  | cons g gs ih =>
    unfold Core.execAnyGlobKey
    have hgk := execKey_eq_specKey g
    cases hg : Core.execKey g with
    | none =>
      rw [hg] at hgk
      simp only [Option.map_none] at hgk
      simp only [Bool.false_eq_true, ↓reduceIte, ih, Spec.SpecAny, List.map_cons, List.mem_cons]
      constructor
      · rintro ⟨x, hx, hm⟩; exact ⟨x, Or.inr hx, hm⟩
      · rintro ⟨x, rfl | hx, hm⟩
        · rcases hm with ⟨gk', _, hkg, _, _⟩
          rw [← hgk] at hkg; simp at hkg
        · exact ⟨x, hx, hm⟩
    | some gk =>
      rw [hg] at hgk
      simp only [Option.map_some] at hgk
      by_cases hm : Core.execMatchKey gk sk = true
      · simp only [hm, ↓reduceIte, true_iff]
        refine ⟨g.data.toList, by simp, gk.toList, sk.toList, hgk.symm, hsk, (execMatchKey_iff gk sk).mp hm⟩
      · simp only [hm, Bool.false_eq_true, ↓reduceIte, ih, Spec.SpecAny, List.map_cons, List.mem_cons]
        constructor
        · rintro ⟨x, hx, hmx⟩; exact ⟨x, Or.inr hx, hmx⟩
        · rintro ⟨x, rfl | hx, hmx⟩
          · rcases hmx with ⟨gk', sk', hkg, hks, hmk⟩
            rw [← hgk] at hkg; injection hkg with h1; subst h1
            rw [hsk] at hks; injection hks with h2; subst h2
            exact absurd ((execMatchKey_iff gk sk).mpr hmk) hm
          · exact ⟨x, hx, hmx⟩

theorem execAnyGlobKey_eq_specAnyBool (globs : List ByteArray) (s : List UInt8) (sk : Array UInt16)
    (hsk : Spec.specKey s = some sk.toList) :
    Core.execAnyGlobKey globs sk = Spec.specAnyBool (globs.map (·.data.toList)) s := by
  apply Bool.eq_iff_iff.mpr
  rw [execAnyGlobKey_iff globs s sk hsk, Spec.specAnyBool_iff]

end Gate.Proofs
