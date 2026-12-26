import Gate.UnicodeTable
import Gate.Core.Lower
import Gate.Spec.Predicates

/-!
  Proof that `Core.execLower` equals `Spec.specLower` for all `u : UInt16`.
  Uses algebraic binary search correctness + kernel-checked table properties (ZERO `native_decide`).
-/

namespace Gate.Proofs

private def isStrictlySortedPairs : List (UInt16 × UInt16) → Bool
  | [] => true
  | [_] => true
  | a :: b :: rest => (a.1 < b.1) && isStrictlySortedPairs (b :: rest)

private def noSpecialKeys : List (UInt16 × UInt16) → Bool
  | [] => true
  | p :: rest => (p.1 != 0x0130) && !(0xD800 ≤ p.1 && p.1 ≤ 0xDFFF) && noSpecialKeys rest

private def isAsciiPairOk (p : UInt16 × UInt16) : Bool :=
  if p.1 < 0x0080 then
    (0x0041 ≤ p.1 && p.1 ≤ 0x005A) && (p.2 == p.1 + 32)
  else
    true

private def asciiUpperList : List (UInt16 × UInt16) :=
  (List.range 26).map (fun i => ((0x0041 + i).toUInt16, (0x0061 + i).toUInt16))

private def checkChunkSorted (ch : List (UInt16 × UInt16)) : Bool :=
  isStrictlySortedPairs ch && noSpecialKeys ch

private def chunkLastLtHead (c1 c2 : List (UInt16 × UInt16)) : Bool :=
  match c1.getLast?, c2.head? with
  | some a, some b => a.1 < b.1
  | _, _ => true

private def checkChunksSorted : List (List (UInt16 × UInt16)) → Bool
  | [] => true
  | [c] => checkChunkSorted c
  | c1 :: c2 :: rest =>
    checkChunkSorted c1 && chunkLastLtHead c1 c2 && checkChunksSorted (c2 :: rest)

private theorem chunks_sorted_ok : checkChunksSorted unicodeLowerChunks = true := by decide

private theorem chunk0_ascii_prefix :
    unicodeLowerChunk0.take 26 = asciiUpperList := by decide

private theorem chunk0_drop26_ge80 :
    (unicodeLowerChunk0.drop 26).all (fun p => 0x0080 ≤ p.1) = true := by decide

private theorem chunks_tail_ge80 :
    (unicodeLowerChunks.drop 1).all (fun ch => ch.all (fun p => 0x0080 ≤ p.1)) = true := by decide

private theorem strictlySorted_append {xs ys : List (UInt16 × UInt16)}
    (hx : isStrictlySortedPairs xs = true)
    (hy : isStrictlySortedPairs ys = true)
    (hlink : chunkLastLtHead xs ys = true) :
    isStrictlySortedPairs (xs ++ ys) = true := by
  induction xs with
  | nil => simpa using hy
  | cons a rest ih =>
    cases rest with
    | nil =>
      cases ys with
      | nil => simp [isStrictlySortedPairs]
      | cons b bs =>
        simp only [List.cons_append, List.nil_append, isStrictlySortedPairs, Bool.and_eq_true]
        simp only [chunkLastLtHead, List.getLast?_singleton, List.head?_cons] at hlink
        exact ⟨hlink, hy⟩
    | cons a2 rest2 =>
      simp only [List.cons_append, isStrictlySortedPairs, Bool.and_eq_true] at hx ⊢
      refine ⟨hx.1, ih hx.2 ?_⟩
      simpa [chunkLastLtHead] using hlink

private theorem noSpecial_append {xs ys : List (UInt16 × UInt16)}
    (hx : noSpecialKeys xs = true) (hy : noSpecialKeys ys = true) :
    noSpecialKeys (xs ++ ys) = true := by
  induction xs with
  | nil => simpa using hy
  | cons a rest ih =>
    simp only [List.cons_append, noSpecialKeys, Bool.and_eq_true] at hx ⊢
    exact ⟨hx.1, ih hx.2⟩

private theorem chunks_flatten_props (css : List (List (UInt16 × UInt16)))
    (hnonempty : ∀ c ∈ css, c ≠ [])
    (h : checkChunksSorted css = true) :
    isStrictlySortedPairs css.flatten = true ∧ noSpecialKeys css.flatten = true := by
  induction css with
  | nil => simp [isStrictlySortedPairs, noSpecialKeys]
  | cons c rest ih =>
    cases rest with
    | nil =>
      simp only [checkChunksSorted, checkChunkSorted, Bool.and_eq_true] at h
      simpa using h
    | cons c2 rest2 =>
      simp only [checkChunksSorted, checkChunkSorted, Bool.and_eq_true] at h
      have hrest := ih (fun x hx => hnonempty x (by simp [hx])) h.2
      simp only [List.flatten_cons]
      refine ⟨strictlySorted_append h.1.1.1 hrest.1 ?_, noSpecial_append h.1.1.2 hrest.2⟩
      have hc2ne : c2 ≠ [] := hnonempty c2 (by simp)
      cases c2 with
      | nil => exact absurd rfl hc2ne
      | cons b bs =>
        simpa [chunkLastLtHead] using h.1.2

private theorem chunks_nonempty :
    unicodeLowerChunks.all (fun c => !c.isEmpty) = true := by decide

private theorem unicodeLowerList_sorted :
    isStrictlySortedPairs unicodeLowerList = true := by
  have hne : ∀ c ∈ unicodeLowerChunks, c ≠ [] := by
    intro c hc
    have h1 := List.all_eq_true.mp chunks_nonempty c hc
    cases c <;> simp at h1 ⊢
  exact (chunks_flatten_props unicodeLowerChunks hne chunks_sorted_ok).1

private theorem strictlySorted_getElem_lt {xs : List (UInt16 × UInt16)}
    (hs : isStrictlySortedPairs xs = true)
    {i j : Nat} (hi : i < xs.length) (hj : j < xs.length) (hij : i < j) :
    xs[i].1 < xs[j].1 := by
  induction xs generalizing i j with
  | nil => simp at hi
  | cons a rest ih =>
    cases rest with
    | nil => simp at hi hj; omega
    | cons b rest2 =>
      simp only [isStrictlySortedPairs, Bool.and_eq_true, decide_eq_true_eq] at hs
      cases i with
      | zero =>
        cases j with
        | zero => omega
        | succ j' =>
          cases j' with
          | zero => exact hs.1
          | succ j'' =>
            have hj' : j'' + 1 < (b :: rest2).length := by simp at hj ⊢; omega
            have h1 : (b :: rest2)[0].1 < (b :: rest2)[j'' + 1].1 :=
              ih hs.2 (by simp) hj' (by omega)
            simp only [List.getElem_cons_zero, List.getElem_cons_succ] at h1 ⊢
            exact UInt16.lt_trans hs.1 h1
      | succ i' =>
        cases j with
        | zero => omega
        | succ j' =>
          simp only [List.getElem_cons_succ]
          have hi' : i' < (b :: rest2).length := by simp at hi ⊢; omega
          have hj' : j' < (b :: rest2).length := by simp at hj ⊢; omega
          exact ih hs.2 hi' hj' (by omega)

private theorem find?_eq_none_of_forall_ne {α : Type} (p : α → Bool) (xs : List α)
    (h : ∀ i (hi : i < xs.length), p xs[i] = false) :
    xs.find? p = none := by
  rw [List.find?_eq_none]
  intro x hx
  rcases List.getElem_of_mem hx with ⟨i, hi, rfl⟩
  simp [h i hi]

private theorem find?_eq_some_of_unique {α : Type} (p : α → Bool) (xs : List α)
    (k : Nat) (hk : k < xs.length) (hpk : p xs[k] = true)
    (hlt : ∀ i (hi : i < k), p xs[i] = false) :
    xs.find? p = some xs[k] := by
  induction xs generalizing k with
  | nil => simp at hk
  | cons a rest ih =>
    cases k with
    | zero =>
      simp only [List.getElem_cons_zero] at hpk ⊢
      simp [List.find?, hpk]
    | succ k' =>
      have ha : p a = false := by
        simpa using hlt 0 (by omega)
      simp only [List.find?, ha, List.getElem_cons_succ] at hpk ⊢
      exact ih k' (by simp at hk; omega) hpk (fun i hi => by
        simpa using hlt (i + 1) (by omega))

private theorem bsearchLowerLoop_eq_find? (tbl : Array (UInt16 × UInt16))
    (hsort : ∀ i j (hi : i < tbl.size) (hj : j < tbl.size), i < j → tbl[i].1 < tbl[j].1)
    (u : UInt16) (lo hi : Nat) (hle : lo ≤ hi) (hhi : hi ≤ tbl.size)
    (hlo : ∀ idx (h : idx < lo), (tbl[idx]'(by omega)).1 < u)
    (hgt : ∀ idx (_h1 : hi ≤ idx) (h2 : idx < tbl.size), u < tbl[idx].1) :
    Core.bsearchLowerLoop tbl u lo hi =
      match tbl.toList.find? (fun p => p.1 == u) with
      | some p => p.2
      | none => u := by
  unfold Core.bsearchLowerLoop
  split
  · rename_i hlt
    have hm : lo + (hi - lo) / 2 < tbl.size := by omega
    simp only [hm, ↓reduceDIte]
    let mid := lo + (hi - lo) / 2
    change (if u < tbl[mid].1 then Core.bsearchLowerLoop tbl u lo mid
            else if tbl[mid].1 < u then Core.bsearchLowerLoop tbl u (mid + 1) hi
            else tbl[mid].2) = _
    by_cases h1 : u < tbl[mid].1
    · simp only [h1, ↓reduceIte]
      apply bsearchLowerLoop_eq_find? tbl hsort u lo mid (by omega) (by omega) hlo
      intro idx hidx1 hidx2
      by_cases heq : idx = mid
      · subst heq; exact h1
      · exact UInt16.lt_trans h1 (hsort mid idx hm hidx2 (by omega))
    · simp only [h1, ↓reduceIte]
      by_cases h2 : tbl[mid].1 < u
      · simp only [h2, ↓reduceIte]
        apply bsearchLowerLoop_eq_find? tbl hsort u (mid + 1) hi (by omega) hhi
        · intro idx hidx
          by_cases heq : idx = mid
          · subst heq; exact h2
          · exact UInt16.lt_trans (hsort idx mid (by omega) hm (by omega)) h2
        · exact hgt
      · simp only [h2, ↓reduceIte]
        have heq : tbl[mid].1 = u := by
          have ha : ¬ (u.toNat < tbl[mid].1.toNat) := h1
          have hb : ¬ (tbl[mid].1.toNat < u.toNat) := h2
          exact UInt16.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq (show tbl[mid].1.toNat = u.toNat by omega))
        have hfind : tbl.toList.find? (fun p => p.1 == u) = some tbl[mid] := by
          have hlen : mid < tbl.toList.length := by simpa using hm
          have hres := find?_eq_some_of_unique (fun p : UInt16 × UInt16 => p.1 == u)
            tbl.toList mid hlen (by simp [heq]) (fun i hi' => by
              have hlt' : (tbl[i]'(by omega)).1 < u := by
                have := hsort i mid (by omega) hm hi'
                rw [heq] at this; exact this
              have hne : (tbl[i]'(by omega)).1 ≠ u := fun h => by
                rw [h] at hlt'; exact Nat.lt_irrefl _ hlt'
              simpa using beq_false_of_ne hne)
          simpa using hres
        rw [hfind]
  · rename_i hnlt
    have heq : lo = hi := by omega
    have hnone : tbl.toList.find? (fun p => p.1 == u) = none := by
      apply find?_eq_none_of_forall_ne
      intro idx hidx
      have hidx' : idx < tbl.size := by simpa using hidx
      by_cases hlt : idx < lo
      · have h1 := hlo idx hlt
        have hne : tbl[idx].1 ≠ u := fun h => by rw [h] at h1; exact Nat.lt_irrefl _ h1
        simpa using beq_false_of_ne hne
      · have h1 := hgt idx (by omega) hidx'
        have hne : tbl[idx].1 ≠ u := fun h => by rw [h] at h1; exact Nat.lt_irrefl _ h1
        simpa using beq_false_of_ne hne
    rw [hnone]
termination_by hi - lo
decreasing_by
  all_goals omega

private theorem bsearchLower_unicode_eq (u : UInt16) :
    Core.bsearchLower unicodeLowerTable u =
      match unicodeLowerList.find? (fun p => p.1 == u) with
      | some p => p.2
      | none => u := by
  unfold Core.bsearchLower
  have hsort : ∀ i j (hi : i < unicodeLowerTable.size) (hj : j < unicodeLowerTable.size),
      i < j → unicodeLowerTable[i].1 < unicodeLowerTable[j].1 := by
    intro i j hi hj hij
    have hi' : i < unicodeLowerList.length := by simpa [unicodeLowerTable] using hi
    have hj' : j < unicodeLowerList.length := by simpa [unicodeLowerTable] using hj
    simpa [unicodeLowerTable] using strictlySorted_getElem_lt unicodeLowerList_sorted hi' hj' hij
  have h := bsearchLowerLoop_eq_find? unicodeLowerTable hsort u 0 unicodeLowerTable.size
    (Nat.zero_le _) (Nat.le_refl _) (by intro idx h; omega) (by intro idx h1 h2; omega)
  simpa [unicodeLowerTable] using h

private theorem unicodeLowerList_drop26_ge80 :
    ∀ p ∈ unicodeLowerList.drop 26, (0x0080 : UInt16) ≤ p.1 := by
  have hflat : unicodeLowerList = unicodeLowerChunk0 ++ (unicodeLowerChunks.drop 1).flatten := by
    rfl
  have hc0len : unicodeLowerChunk0.length = 100 := by decide
  rw [hflat, List.drop_append_of_le_length (by omega)]
  intro p hp
  rcases List.mem_append.mp hp with hp0 | hp1
  · exact decide_eq_true_eq.mp (List.all_eq_true.mp chunk0_drop26_ge80 p hp0)
  · rcases List.mem_flatten.mp hp1 with ⟨ch, hch, hpch⟩
    have hch_all := List.all_eq_true.mp chunks_tail_ge80 ch hch
    exact decide_eq_true_eq.mp (List.all_eq_true.mp hch_all p hpch)

private theorem unicodeLowerList_take26 :
    unicodeLowerList.take 26 = asciiUpperList := by
  have hflat : unicodeLowerList = unicodeLowerChunk0 ++ (unicodeLowerChunks.drop 1).flatten := rfl
  have hc0len : unicodeLowerChunk0.length = 100 := by decide
  rw [hflat, List.take_append_of_le_length (by omega)]
  exact chunk0_ascii_prefix

private theorem find?_asciiUpperList (u : UInt16) :
    (match asciiUpperList.find? (fun p => p.1 == u) with
     | some p => p.2
     | none => u) =
    if 0x0041 ≤ u && u ≤ 0x005A then u + 32 else u := by
  by_cases h : (0x0041 ≤ u && u ≤ 0x005A) = true
  · simp only [h, ↓reduceIte]
    have hlo : 0x41 ≤ u.toNat := decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp h).1
    have hhi : u.toNat ≤ 0x5A := decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp h).2
    have hk : u.toNat - 0x41 < asciiUpperList.length := by
      simp [asciiUpperList]; omega
    have hfind : asciiUpperList.find? (fun p => p.1 == u) = some (u, u + 32) := by
      have hget : asciiUpperList[u.toNat - 0x41] = (u, u + 32) := by
        simp only [asciiUpperList, List.getElem_map, List.getElem_range]
        apply Prod.ext
        · apply UInt16.eq_of_toBitVec_eq; apply BitVec.eq_of_toNat_eq; simp; omega
        · apply UInt16.eq_of_toBitVec_eq; apply BitVec.eq_of_toNat_eq; simp; omega
      rw [← hget]
      apply find?_eq_some_of_unique (fun p : UInt16 × UInt16 => p.1 == u) asciiUpperList (u.toNat - 0x41) hk
      · rw [hget]; simp
      · intro i hi
        simp only [asciiUpperList, List.getElem_map, List.getElem_range]
        apply beq_false_of_ne
        intro heq
        have hnat := congrArg UInt16.toNat heq
        simp at hnat
        omega
    rw [hfind]
  · simp only [h, Bool.false_eq_true, ↓reduceIte]
    have hnone : asciiUpperList.find? (fun p => p.1 == u) = none := by
      rw [List.find?_eq_none]
      intro p hp
      simp only [asciiUpperList, List.mem_map, List.mem_range] at hp
      rcases hp with ⟨i, hi, rfl⟩
      simp only [beq_iff_eq]
      intro heq
      have hnat := congrArg UInt16.toNat heq
      simp at hnat
      have hlo : (0x0041 : UInt16) ≤ u := by
        show (0x41 : Nat) ≤ u.toNat; omega
      have hhi : u ≤ (0x005A : UInt16) := by
        show u.toNat ≤ 0x5A; omega
      have : (0x0041 ≤ u && u ≤ 0x005A) = true := by
        rw [Bool.and_eq_true]; exact ⟨decide_eq_true hlo, decide_eq_true hhi⟩
      exact h this
    rw [hnone]

/-- Main equivalence theorem for LOWER(u): Core binary search + ASCII fast-path equals Spec prose lookup. -/
theorem execLower_eq_specLower (u : UInt16) :
    Core.execLower u = Spec.specLower u := by
  rw [Spec.specLower_eq_list_find?]
  unfold Core.execLower
  by_cases hlt : u < 0x0080
  · simp only [hlt, ↓reduceIte]
    have hne130 : (u == 0x0130) = false := by
      apply beq_false_of_ne; intro heq; subst heq; exact absurd hlt (by decide)
    have hnsur : (0xD800 ≤ u && u ≤ 0xDFFF) = false := by
      cases h : (0xD800 ≤ u && u ≤ 0xDFFF)
      · rfl
      · have h1 : (0xD800 : UInt16) ≤ u := decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp h).1
        have hltNat : u.toNat < 0x80 := hlt
        have hgeNat : 0xD800 ≤ u.toNat := h1
        omega
    simp only [hne130, hnsur, Bool.false_eq_true, ↓reduceIte]
    have hsplit : unicodeLowerList = unicodeLowerList.take 26 ++ unicodeLowerList.drop 26 :=
      (List.take_append_drop 26 unicodeLowerList).symm
    rw [hsplit, List.find?_append, unicodeLowerList_take26]
    have hdrop : (unicodeLowerList.drop 26).find? (fun p => p.1 == u) = none := by
      rw [List.find?_eq_none]
      intro p hp
      have hge := unicodeLowerList_drop26_ge80 p hp
      simp only [beq_iff_eq]
      intro heq
      rw [heq] at hge
      have hltNat : u.toNat < 0x80 := hlt
      have hgeNat : 0x80 ≤ u.toNat := hge
      omega
    rw [hdrop, Option.or_none]
    exact (find?_asciiUpperList u).symm
  · simp only [hlt, ↓reduceIte]
    by_cases h130 : (u == 0x0130) = true
    · simp [h130]
    · by_cases hsur : (0xD800 ≤ u && u ≤ 0xDFFF) = true
      · simp [h130, hsur]
      · simp only [h130, hsur, Bool.or_false, Bool.false_eq_true, ↓reduceIte]
        exact bsearchLower_unicode_eq u

end Gate.Proofs
