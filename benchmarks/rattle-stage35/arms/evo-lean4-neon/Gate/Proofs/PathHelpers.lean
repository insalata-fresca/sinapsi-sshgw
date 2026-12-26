import Gate.Core.PathPolicy
import Gate.Spec.Predicates
import Gate.Proofs.Utf8
import Gate.Proofs.Glob

/-!
  Proofs tying `Core.PathPolicy` helpers (`hasWildcardByte`, `isValidSafeEntry`,
  `execIsValidPolicy`, `execCheckPathCaps`, `execCanonicalize`, `execProtKey`)
  directly to `Spec.Predicates`, plus UTF-8 preservation and length bound of canonicalization.
-/

namespace Gate.Proofs

private theorem list_drop_cons_u8 (l : List UInt8) (i : Nat) (hi : i < l.length) :
    l.drop i = l[i] :: l.drop (i + 1) :=
  List.drop_eq_getElem_cons hi

/-! ### Wildcard, Safe entry, Policy validity, and Caps -/

theorem hasWildcardByteLoop_eq (p : ByteArray) (i : Nat) :
    Core.hasWildcardByteLoop p i =
      (p.data.toList.drop i).any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) := by
  unfold Core.hasWildcardByteLoop
  split
  · rename_i hi
    have hdrop : p.data.toList.drop i = p[i] :: p.data.toList.drop (i + 1) :=
      list_drop_cons_u8 p.data.toList i hi
    rw [hdrop, List.any_cons]
    unfold Core.isPathWildcardByte
    cases h : (p[i] == 0x2A || p[i] == 0x3F || p[i] == 0x5B || p[i] == 0x5D)
    · simp [hasWildcardByteLoop_eq p (i + 1)]
    · simp
  · rename_i hni
    have hdrop : p.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdrop]
termination_by p.size - i

theorem hasWildcardByte_eq (p : ByteArray) :
    Core.hasWildcardByte p =
      p.data.toList.any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) := by
  simpa [Core.hasWildcardByte] using hasWildcardByteLoop_eq p 0

theorem isValidSafeEntryLoop_eq (s : ByteArray) (i : Nat) :
    Core.isValidSafeEntryLoop s i = Spec.specIsValidSafeEntry (s.data.toList.drop i) := by
  unfold Core.isValidSafeEntryLoop Spec.specIsValidSafeEntry
  split
  · rename_i hi
    have hdrop : s.data.toList.drop i = s[i] :: s.data.toList.drop (i + 1) :=
      list_drop_cons_u8 s.data.toList i hi
    rw [hdrop, List.all_cons]
    change (if Spec.specIsValidSafeByte s[i] = true then Core.isValidSafeEntryLoop s (i + 1) else false) =
      (Spec.specIsValidSafeByte s[i] && (s.data.toList.drop (i + 1)).all Spec.specIsValidSafeByte)
    cases h : Spec.specIsValidSafeByte s[i]
    · simp
    · simpa [Spec.specIsValidSafeEntry] using isValidSafeEntryLoop_eq s (i + 1)
  · rename_i hni
    have hdrop : s.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdrop]
termination_by s.size - i

theorem isValidSafeEntry_eq (s : ByteArray) :
    Core.isValidSafeEntry s = Spec.specIsValidSafeEntry s.data.toList := by
  simpa [Core.isValidSafeEntry] using isValidSafeEntryLoop_eq s 0

theorem execIsValidPolicy_eq (pol : Policy) :
    Core.execIsValidPolicy pol = Spec.specIsValidPolicy pol := by
  unfold Core.execIsValidPolicy Spec.specIsValidPolicy
  have h1 : ∀ xs : List ByteArray, xs.all Core.execIsValidUtf8 = xs.all (fun g => (Spec.specUtf8Decode g.data.toList).isSome) := by
    intro xs; induction xs with
    | nil => rfl
    | cons x rest ih => simp [execIsValidUtf8_eq, ih]
  have h2 : ∀ xs : List ByteArray, xs.all Core.isValidSafeEntry = xs.all (fun s => Spec.specIsValidSafeEntry s.data.toList) := by
    intro xs; induction xs with
    | nil => rfl
    | cons x rest ih => simp [isValidSafeEntry_eq, ih]
  rw [h1, h2, h1, h1, h1, h1]

theorem execIsValidPolicy_iff (pol : Policy) :
    Core.execIsValidPolicy pol = true ↔ Spec.SpecValidPolicy pol := by
  rw [execIsValidPolicy_eq]
  unfold Spec.specIsValidPolicy Spec.SpecValidPolicy Spec.SpecValidUtf8 Spec.SpecValidSafeEntry Spec.specIsValidSafeEntry
  simp only [Bool.and_eq_true, List.all_eq_true, and_assoc]

theorem execCheckPathCaps_eq (p : ByteArray) (pol : Policy) :
    Core.execCheckPathCaps p pol = Spec.specCheckPathCaps p.data.toList pol := by
  unfold Core.execCheckPathCaps Spec.specCheckPathCaps
  rfl

/-! ### Stack canonicalizer equivalence -/

private theorem byteArray_extract_toList (p : ByteArray) (s e : Nat) (hs : s ≤ e) (he : e ≤ p.size) :
    (p.extract s e).data.toList = (p.data.toList.drop s).take (e - s) := by
  apply List.ext_getElem
  · change (p.extract s e).size = _; simp; omega
  · intro idx h1 h2
    have h1' : idx < (p.extract s e).size := h1
    have hidx_lt : idx < e - s := by simp at h1'; omega
    have hget : (p.extract s e)[idx]'h1' = p[s + idx]'(by omega) := by
      simp [ByteArray.getElem_extract]
    change (p.extract s e)[idx]'h1' = _
    rw [hget]
    simp [List.getElem_take, List.getElem_drop]; rfl

private theorem canonStepSeg_eq (seg : ByteArray) (stack : List ByteArray) :
    (Core.canonStepSeg seg stack).map (List.map (·.data.toList)) =
      let s := seg.data.toList
      if s == [] || s == [0x2E] then some (stack.map (·.data.toList))
      else if s == [0x2E, 0x2E] then
        match stack.map (·.data.toList) with
        | [] => none
        | _ :: tail => some tail
      else some (s :: stack.map (·.data.toList)) := by
  unfold Core.canonStepSeg
  dsimp only
  cases hlist : seg.data.toList with
  | nil =>
    have hsz : seg.size = 0 := by
      have : seg.size = seg.data.toList.length := rfl
      rw [hlist] at this; exact this
    simp [hsz]
  | cons b0 r0 =>
    cases r0 with
    | nil =>
      have hsz : seg.size = 1 := by
        have : seg.size = seg.data.toList.length := rfl
        rw [hlist] at this; exact this
      have hb0 : seg[0]'(by omega) = b0 := by
        change seg.data.toList[0]'(by rw [hlist]; simp) = b0
        simp [hlist]
      simp only [hsz, show ¬(1 = 0) by omega, ↓reduceDIte, ↓reduceIte, hb0]
      by_cases hdot : (b0 == 0x2E) = true
      · have heq : b0 = 0x2E := beq_iff_eq.mp hdot
        subst heq; simp
      · have hne : b0 ≠ 0x2E := fun h => by simp [h] at hdot
        simp [hdot, hlist]
    | cons b1 r1 =>
      cases r1 with
      | nil =>
        have hsz : seg.size = 2 := by
          have : seg.size = seg.data.toList.length := rfl
          rw [hlist] at this; exact this
        have hb0 : seg[0]'(by omega) = b0 := by
          change seg.data.toList[0]'(by rw [hlist]; simp) = b0
          simp [hlist]
        have hb1 : seg[1]'(by omega) = b1 := by
          change seg.data.toList[1]'(by rw [hlist]; simp) = b1
          simp [hlist]
        simp only [hsz, show ¬(2 = 0) by omega, show ¬(2 = 1) by omega, ↓reduceDIte, ↓reduceIte, hb0, hb1]
        by_cases hdd : (b0 == 0x2E && b1 == 0x2E) = true
        · have h0 : b0 = 0x2E := beq_iff_eq.mp ((Bool.and_eq_true _ _).mp hdd).1
          have h1 : b1 = 0x2E := beq_iff_eq.mp ((Bool.and_eq_true _ _).mp hdd).2
          subst h0; subst h1
          cases stack <;> simp
        · simp [hdd, hlist]
      | cons b2 r2 =>
        have hsz : seg.size = r2.length + 3 := by
          have : seg.size = seg.data.toList.length := rfl
          rw [hlist] at this; simpa using this
        simp only [hsz, show ¬(r2.length + 3 = 0) by omega,
                   show ¬(r2.length + 3 = 1) by omega,
                   show ¬(r2.length + 3 = 2) by omega, ↓reduceDIte, ↓reduceIte]
        simp [hlist]

private theorem list_take_succ_eq_append {α : Type} (l : List α) (n : Nat) (h : n < l.length) :
    l.take (n + 1) = l.take n ++ [l[n]] := by
  induction l generalizing n with
  | nil => simp at h
  | cons a rest ih =>
    cases n with
    | zero => simp
    | succ n' =>
      simp only [List.take_succ_cons, List.getElem_cons_succ, List.cons_append]
      congr 1
      exact ih n' (by simp at h; omega)

private theorem execCanonSplitLoop_eq (p : ByteArray) (segStart i : Nat)
    (hs : segStart ≤ i) (hi_le : i ≤ p.size) (stack : List ByteArray) :
    (Core.execCanonSplitLoop p segStart i stack).map (fun st => st.reverse.map (·.data.toList)) =
      Spec.specStackFold
        (Spec.specSplitSlashAux ((p.data.toList.drop segStart).take (i - segStart)).reverse (p.data.toList.drop i))
        (stack.map (·.data.toList)) := by
  unfold Core.execCanonSplitLoop
  split
  · rename_i hi
    have hdrop : p.data.toList.drop i = p[i] :: p.data.toList.drop (i + 1) :=
      list_drop_cons_u8 p.data.toList i hi
    rw [hdrop]
    unfold Spec.specSplitSlashAux
    by_cases hsl : (p[i] == 0x2F) = true
    · simp only [hsl, ↓reduceIte]
      unfold Spec.specStackFold
      have hextr : (p.extract segStart i).data.toList = (p.data.toList.drop segStart).take (i - segStart) :=
        byteArray_extract_toList p segStart i hs (by omega)
      have hstep := canonStepSeg_eq (p.extract segStart i) stack
      rw [hextr] at hstep
      simp only [List.reverse_reverse]
      cases hcs : Core.canonStepSeg (p.extract segStart i) stack with
      | none =>
        rw [hcs] at hstep
        simp only [Option.map_none] at hstep
        split at hstep
        · simp at hstep
        · rename_i hc1
          split at hstep
          · rename_i hc2
            simp only [hc1, hc2, Bool.false_eq_true, ↓reduceIte]
            cases hst : stack.map (·.data.toList) with
            | nil => rfl
            | cons _ _ => rw [hst] at hstep; simp at hstep
          · simp at hstep
      | some stack' =>
        rw [hcs] at hstep
        simp only [Option.map_some] at hstep
        have ih := execCanonSplitLoop_eq p (i + 1) (i + 1) (Nat.le_refl _) (by omega) stack'
        simp only [Nat.sub_self, List.take_zero, List.reverse_nil] at ih
        rw [ih]
        split at hstep
        · rename_i hc1
          simp only [Option.some.injEq] at hstep
          simp only [hc1, ↓reduceIte, hstep]
        · rename_i hc1
          simp only [hc1, Bool.false_eq_true, ↓reduceIte]
          split at hstep
          · rename_i hc2
            simp only [hc2, ↓reduceIte]
            cases hst : stack.map (·.data.toList) with
            | nil => rw [hst] at hstep; simp at hstep
            | cons _ tail =>
              rw [hst] at hstep; simp only [Option.some.injEq] at hstep
              rw [hstep]
          · rename_i hc2
            simp only [Option.some.injEq] at hstep
            simp only [hc2, Bool.false_eq_true, ↓reduceIte, hstep]
    · simp only [hsl, Bool.false_eq_true, ↓reduceIte]
      have ih := execCanonSplitLoop_eq p segStart (i + 1) (by omega) (by omega) stack
      have htk : ((p.data.toList.drop segStart).take (i + 1 - segStart)).reverse =
          p[i] :: ((p.data.toList.drop segStart).take (i - segStart)).reverse := by
        have hlt : i - segStart < (p.data.toList.drop segStart).length := by
          simp only [List.length_drop]; change i - segStart < p.size - segStart; omega
        have h1 : i + 1 - segStart = (i - segStart) + 1 := by omega
        rw [h1, list_take_succ_eq_append _ _ hlt, List.reverse_append]
        have hget : (p.data.toList.drop segStart)[i - segStart] = p[i] := by
          simp only [List.getElem_drop]
          have heq : segStart + (i - segStart) = i := by omega
          simp [heq]
          rfl
        rw [hget]; simp
      rw [htk] at ih
      exact ih
  · rename_i hni
    have hieq : i = p.size := by omega
    subst hieq
    have hdrop : p.data.toList.drop p.size = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.le_refl _
    rw [hdrop]
    unfold Spec.specSplitSlashAux Spec.specStackFold
    simp only [List.reverse_reverse]
    have hextr : (p.extract segStart p.size).data.toList = (p.data.toList.drop segStart).take (p.size - segStart) :=
      byteArray_extract_toList p segStart p.size hs (Nat.le_refl _)
    have hstep := canonStepSeg_eq (p.extract segStart p.size) stack
    rw [hextr] at hstep
    cases hcs : Core.canonStepSeg (p.extract segStart p.size) stack with
    | none =>
      rw [hcs] at hstep
      simp only [Option.map_none] at hstep
      split at hstep
      · simp at hstep
      · rename_i hc1
        split at hstep
        · rename_i hc2
          simp only [hc1, hc2, Bool.false_eq_true, ↓reduceIte]
          cases hst : stack.map (·.data.toList) with
          | nil => rfl
          | cons _ _ => rw [hst] at hstep; simp at hstep
        · simp at hstep
    | some stack' =>
      rw [hcs] at hstep
      simp only [Option.map_some] at hstep
      split at hstep
      · rename_i hc1
        simp only [Option.some.injEq] at hstep
        simp only [hc1, ↓reduceIte, Spec.specStackFold, Option.map_some, Option.some.injEq]
        rw [List.map_reverse, hstep]
      · rename_i hc1
        simp only [hc1, Bool.false_eq_true, ↓reduceIte]
        split at hstep
        · rename_i hc2
          simp only [hc2, ↓reduceIte]
          cases hst : stack.map (·.data.toList) with
          | nil => rw [hst] at hstep; simp at hstep
          | cons _ tail =>
            rw [hst] at hstep; simp only [Option.some.injEq] at hstep
            simp only [Spec.specStackFold, Option.map_some, Option.some.injEq]
            rw [List.map_reverse, hstep]
        · rename_i hc2
          simp only [Option.some.injEq] at hstep
          simp only [hc2, Bool.false_eq_true, ↓reduceIte, Spec.specStackFold, Option.map_some, Option.some.injEq]
          rw [List.map_reverse, hstep]
termination_by p.size - i

private theorem byteArray_append_toList (a b : ByteArray) :
    (a ++ b).data.toList = a.data.toList ++ b.data.toList := by
  rw [ByteArray.data_append]; simp

private theorem byteArray_push_toList (a : ByteArray) (b : UInt8) :
    (a.push b).data.toList = a.data.toList ++ [b] := by
  change (a.data.push b).toList = a.data.toList ++ [b]
  simp

private theorem joinCanonSegments_go_toList (segs : List ByteArray) (acc : ByteArray) :
    (Core.joinCanonSegments.go segs acc).data.toList =
      acc.data.toList ++ (segs.map (·.data.toList)).flatMap (fun s => 0x2F :: s) := by
  induction segs generalizing acc with
  | nil => simp [Core.joinCanonSegments.go]
  | cons s rest ih =>
    simp only [Core.joinCanonSegments.go, List.map_cons, List.flatMap_cons]
    rw [ih, byteArray_append_toList, byteArray_push_toList]
    simp [List.append_assoc]

private theorem joinCanonSegments_toList (segs : List ByteArray) :
    (Core.joinCanonSegments segs).data.toList = Spec.specJoinSlash (segs.map (·.data.toList)) := by
  unfold Core.joinCanonSegments Spec.specJoinSlash
  cases segs with
  | nil => rfl
  | cons s rest =>
    rw [joinCanonSegments_go_toList]
    have hempty : (ByteArray.emptyWithCapacity 64).data.toList = [] := rfl
    rw [hempty, List.nil_append]
    rfl

theorem execCanonicalize_eq (p : ByteArray) :
    (Core.execCanonicalize p).map (·.data.toList) = Spec.specCanonicalize p.data.toList := by
  unfold Core.execCanonicalize Spec.specCanonicalize Spec.specSplitSlash
  have h := execCanonSplitLoop_eq p 0 0 (Nat.zero_le _) (Nat.zero_le _) []
  simp only [Nat.sub_zero, List.take_zero, List.reverse_nil, List.drop_zero, List.map_nil] at h
  cases hloop : Core.execCanonSplitLoop p 0 0 [] with
  | none =>
    rw [hloop] at h
    simp only [Option.map_none] at h
    rw [← h]; rfl
  | some stackRev =>
    rw [hloop] at h
    simp only [Option.map_some] at h
    rw [← h, Option.map_some, Option.map_some]
    congr 1
    exact joinCanonSegments_toList stackRev.reverse

/-! ### UTF-8 preservation and length bound for canonicalization -/

private theorem specUtf8Decode_append {a b : List UInt8} {sa sb : List UInt32}
    (ha : Spec.specUtf8Decode a = some sa) (hb : Spec.specUtf8Decode b = some sb) :
    Spec.specUtf8Decode (a ++ b) = some (sa ++ sb) := by
  match a with
  | [] =>
    simp [Spec.specUtf8Decode] at ha
    subst ha
    simpa using hb
  | b0 :: rest =>
    rw [List.cons_append]
    conv at ha => lhs; unfold Spec.specUtf8Decode
    conv => lhs; unfold Spec.specUtf8Decode
    by_cases h0 : b0 < 0x80
    · simp only [h0, ↓reduceIte] at ha ⊢
      cases hr : Spec.specUtf8Decode rest with
      | none => simp [hr] at ha
      | some sr =>
        rw [hr] at ha; simp only [Option.map_some, Option.some.injEq] at ha; subst ha
        rw [specUtf8Decode_append hr hb]
        simp
    · simp only [h0, ↓reduceIte] at ha ⊢
      by_cases h1 : (0xC2 ≤ b0 && b0 ≤ 0xDF) = true
      · simp only [h1, ↓reduceIte] at ha ⊢
        cases rest with
        | nil => simp at ha
        | cons b1 r1 =>
          simp only [List.cons_append] at ha ⊢
          by_cases hc1 : (0x80 ≤ b1 && b1 ≤ 0xBF) = true
          · simp only [hc1, ↓reduceIte] at ha ⊢
            cases hr : Spec.specUtf8Decode r1 with
            | none => simp [hr] at ha
            | some sr =>
              rw [hr] at ha; simp only [Option.map_some, Option.some.injEq] at ha; subst ha
              rw [specUtf8Decode_append hr hb]
              simp
          · simp only [hc1, Bool.false_eq_true, ↓reduceIte] at ha; simp at ha
      · simp only [h1, Bool.false_eq_true, ↓reduceIte] at ha ⊢
        by_cases h2 : (0xE0 ≤ b0 && b0 ≤ 0xEF) = true
        · simp only [h2, ↓reduceIte] at ha ⊢
          cases rest with
          | nil => simp at ha
          | cons b1 r1 =>
            cases r1 with
            | nil => simp at ha
            | cons b2 r2 =>
              simp only [List.cons_append] at ha ⊢
              by_cases hc2 : ((if b0 == 0xE0 then 0xA0 ≤ b1 && b1 ≤ 0xBF
                               else if b0 == 0xED then 0x80 ≤ b1 && b1 ≤ 0x9F
                               else 0x80 ≤ b1 && b1 ≤ 0xBF) && (0x80 ≤ b2 && b2 ≤ 0xBF)) = true
              · simp only [hc2, ↓reduceIte] at ha ⊢
                cases hr : Spec.specUtf8Decode r2 with
                | none => simp [hr] at ha
                | some sr =>
                  rw [hr] at ha; simp only [Option.map_some, Option.some.injEq] at ha; subst ha
                  rw [specUtf8Decode_append hr hb]
                  simp
              · simp only [hc2, Bool.false_eq_true, ↓reduceIte] at ha; simp at ha
        · simp only [h2, Bool.false_eq_true, ↓reduceIte] at ha ⊢
          by_cases h3 : (0xF0 ≤ b0 && b0 ≤ 0xF4) = true
          · simp only [h3, ↓reduceIte] at ha ⊢
            cases rest with
            | nil => simp at ha
            | cons b1 r1 =>
              cases r1 with
              | nil => simp at ha
              | cons b2 r2 =>
                cases r2 with
                | nil => simp at ha
                | cons b3 r3 =>
                  simp only [List.cons_append] at ha ⊢
                  by_cases hc3 : ((if b0 == 0xF0 then 0x90 ≤ b1 && b1 ≤ 0xBF
                                   else if b0 == 0xF4 then 0x80 ≤ b1 && b1 ≤ 0x8F
                                   else 0x80 ≤ b1 && b1 ≤ 0xBF) &&
                                  (0x80 ≤ b2 && b2 ≤ 0xBF) && (0x80 ≤ b3 && b3 ≤ 0xBF)) = true
                  · simp only [hc3, ↓reduceIte] at ha ⊢
                    cases hr : Spec.specUtf8Decode r3 with
                    | none => simp [hr] at ha
                    | some sr =>
                      rw [hr] at ha; simp only [Option.map_some, Option.some.injEq] at ha; subst ha
                      rw [specUtf8Decode_append hr hb]
                      simp
                  · simp only [hc3, Bool.false_eq_true, ↓reduceIte] at ha; simp at ha
          · simp only [h3, Bool.false_eq_true, ↓reduceIte] at ha; simp at ha
termination_by a.length

private theorem specUtf8Decode_split_slash {a b : List UInt8}
    (h : Spec.SpecValidUtf8 (a ++ 0x2F :: b)) :
    Spec.SpecValidUtf8 a ∧ Spec.SpecValidUtf8 b := by
  unfold Spec.SpecValidUtf8 at h ⊢
  match a with
  | [] =>
    simp only [List.nil_append] at h
    conv at h => lhs; arg 1; unfold Spec.specUtf8Decode
    simp only [show (0x2F : UInt8) < 0x80 by decide, ↓reduceIte, Option.isSome_map] at h
    exact ⟨by decide, h⟩
  | b0 :: rest =>
    rw [List.cons_append] at h
    conv at h => lhs; arg 1; unfold Spec.specUtf8Decode
    by_cases h0 : b0 < 0x80
    · simp only [h0, ↓reduceIte, Option.isSome_map] at h
      have ⟨ha, hb⟩ := specUtf8Decode_split_slash (a := rest) (b := b) h
      refine ⟨?_, hb⟩
      conv => lhs; arg 1; unfold Spec.specUtf8Decode
      simp only [h0, ↓reduceIte, Option.isSome_map]
      exact ha
    · simp only [h0, ↓reduceIte] at h
      by_cases h1 : (0xC2 ≤ b0 && b0 ≤ 0xDF) = true
      · simp only [h1, ↓reduceIte] at h
        cases rest with
        | nil =>
          simp only [List.nil_append] at h
          simp at h
        | cons b1 r1 =>
          simp only [List.cons_append] at h
          by_cases hc1 : (0x80 ≤ b1 && b1 ≤ 0xBF) = true
          · simp only [hc1, ↓reduceIte, Option.isSome_map] at h
            have ⟨ha, hb⟩ := specUtf8Decode_split_slash (a := r1) (b := b) h
            refine ⟨?_, hb⟩
            conv => lhs; arg 1; unfold Spec.specUtf8Decode
            simp only [h0, h1, hc1, ↓reduceIte, Option.isSome_map]
            exact ha
          · simp only [hc1, Bool.false_eq_true, ↓reduceIte] at h; simp at h
      · simp only [h1, Bool.false_eq_true, ↓reduceIte] at h
        by_cases h2 : (0xE0 ≤ b0 && b0 ≤ 0xEF) = true
        · simp only [h2, ↓reduceIte] at h
          cases rest with
          | nil =>
            simp only [List.nil_append] at h
            cases b with
            | nil => simp at h
            | cons bx rb =>
              dsimp only at h
              have hb1f : (if b0 == 0xE0 then 0xA0 ≤ (0x2F : UInt8) && (0x2F : UInt8) ≤ 0xBF
                           else if b0 == 0xED then 0x80 ≤ (0x2F : UInt8) && (0x2F : UInt8) ≤ 0x9F
                           else 0x80 ≤ (0x2F : UInt8) && (0x2F : UInt8) ≤ 0xBF) = false := by
                split
                · decide
                · split <;> decide
              rw [hb1f] at h; simp at h
          | cons b1 r1 =>
            cases r1 with
            | nil =>
              simp only [List.cons_append, List.nil_append] at h
              simp at h
            | cons b2 r2 =>
              simp only [List.cons_append] at h
              by_cases hc2 : ((if b0 == 0xE0 then 0xA0 ≤ b1 && b1 ≤ 0xBF
                               else if b0 == 0xED then 0x80 ≤ b1 && b1 ≤ 0x9F
                               else 0x80 ≤ b1 && b1 ≤ 0xBF) && (0x80 ≤ b2 && b2 ≤ 0xBF)) = true
              · simp only [hc2, ↓reduceIte, Option.isSome_map] at h
                have ⟨ha, hb⟩ := specUtf8Decode_split_slash (a := r2) (b := b) h
                refine ⟨?_, hb⟩
                conv => lhs; arg 1; unfold Spec.specUtf8Decode
                simp only [h0, h1, h2, hc2, Bool.false_eq_true, ↓reduceIte, Option.isSome_map]
                exact ha
              · simp only [hc2, Bool.false_eq_true, ↓reduceIte] at h; simp at h
        · simp only [h2, Bool.false_eq_true, ↓reduceIte] at h
          by_cases h3 : (0xF0 ≤ b0 && b0 ≤ 0xF4) = true
          · simp only [h3, ↓reduceIte] at h
            cases rest with
            | nil =>
              simp only [List.nil_append] at h
              cases b with
              | nil => simp at h
              | cons bx1 rb1 =>
                cases rb1 with
                | nil => simp at h
                | cons bx2 rb2 =>
                  dsimp only at h
                  have hb1f : (if b0 == 0xF0 then 0x90 ≤ (0x2F : UInt8) && (0x2F : UInt8) ≤ 0xBF
                               else if b0 == 0xF4 then 0x80 ≤ (0x2F : UInt8) && (0x2F : UInt8) ≤ 0x8F
                               else 0x80 ≤ (0x2F : UInt8) && (0x2F : UInt8) ≤ 0xBF) = false := by
                    split
                    · decide
                    · split <;> decide
                  rw [hb1f] at h; simp at h
            | cons b1 r1 =>
              cases r1 with
              | nil =>
                simp only [List.cons_append, List.nil_append] at h
                cases b with
                | nil => simp at h
                | cons bx rb => simp at h
              | cons b2 r2 =>
                cases r2 with
                | nil =>
                  simp only [List.cons_append, List.nil_append] at h
                  simp at h
                | cons b3 r3 =>
                  simp only [List.cons_append] at h
                  by_cases hc3 : ((if b0 == 0xF0 then 0x90 ≤ b1 && b1 ≤ 0xBF
                                   else if b0 == 0xF4 then 0x80 ≤ b1 && b1 ≤ 0x8F
                                   else 0x80 ≤ b1 && b1 ≤ 0xBF) &&
                                  (0x80 ≤ b2 && b2 ≤ 0xBF) && (0x80 ≤ b3 && b3 ≤ 0xBF)) = true
                  · simp only [hc3, ↓reduceIte, Option.isSome_map] at h
                    have ⟨ha, hb⟩ := specUtf8Decode_split_slash (a := r3) (b := b) h
                    refine ⟨?_, hb⟩
                    conv => lhs; arg 1; unfold Spec.specUtf8Decode
                    simp only [h0, h1, h2, h3, hc3, Bool.false_eq_true, ↓reduceIte, Option.isSome_map]
                    exact ha
                  · simp only [hc3, Bool.false_eq_true, ↓reduceIte] at h; simp at h
          · simp only [h3, Bool.false_eq_true, ↓reduceIte] at h; simp at h
termination_by a.length

private theorem specSplitSlashAux_validUtf8 (curRev rest : List UInt8)
    (h : Spec.SpecValidUtf8 (curRev.reverse ++ rest)) :
    ∀ seg ∈ Spec.specSplitSlashAux curRev rest, Spec.SpecValidUtf8 seg := by
  induction rest generalizing curRev with
  | nil =>
    simp only [Spec.specSplitSlashAux, List.mem_singleton, List.append_nil] at h ⊢
    rintro seg rfl; exact h
  | cons b tail ih =>
    unfold Spec.specSplitSlashAux
    by_cases hsl : (b == 0x2F) = true
    · have hbeq : b = 0x2F := beq_iff_eq.mp hsl
      subst hbeq
      simp only [hsl, ↓reduceIte, List.mem_cons]
      have ⟨ha, hb⟩ := specUtf8Decode_split_slash h
      rintro seg (rfl | hmem)
      · exact ha
      · exact ih [] (by simpa using hb) seg hmem
    · simp only [hsl, Bool.false_eq_true, ↓reduceIte]
      apply ih (b :: curRev)
      simpa [List.append_assoc] using h

private theorem specStackFold_mem {segs stack res : List (List UInt8)}
    (h : Spec.specStackFold segs stack = some res) :
    ∀ s ∈ res, s ∈ segs ∨ s ∈ stack := by
  induction segs generalizing stack with
  | nil =>
    simp only [Spec.specStackFold, Option.some.injEq] at h
    subst h
    intro s hs; exact Or.inr (List.mem_reverse.mp hs)
  | cons seg rest ih =>
    unfold Spec.specStackFold at h
    split at h
    · intro s hs
      rcases ih h s hs with h1 | h2
      · exact Or.inl (List.mem_cons_of_mem _ h1)
      · exact Or.inr h2
    · split at h
      · cases stack with
        | nil => simp at h
        | cons _ tail =>
          intro s hs
          rcases ih h s hs with h1 | h2
          · exact Or.inl (List.mem_cons_of_mem _ h1)
          · exact Or.inr (List.mem_cons_of_mem _ h2)
      · intro s hs
        rcases ih h s hs with h1 | h2
        · exact Or.inl (List.mem_cons_of_mem _ h1)
        · rcases List.mem_cons.mp h2 with rfl | h3
          · exact Or.inl (by simp)
          · exact Or.inr h3

private theorem specJoinSlash_validUtf8 (segs : List (List UInt8))
    (h : ∀ s ∈ segs, Spec.SpecValidUtf8 s) :
    Spec.SpecValidUtf8 (Spec.specJoinSlash segs) := by
  have hflat : ∀ xs : List (List UInt8), (∀ s ∈ xs, Spec.SpecValidUtf8 s) →
      Spec.SpecValidUtf8 (xs.flatMap (fun s => 0x2F :: s)) := by
    intro xs hxs
    induction xs with
    | nil => unfold Spec.SpecValidUtf8; decide
    | cons x rest ih =>
      simp only [List.flatMap_cons]
      have hx := hxs x (by simp)
      have hr := ih (fun s hs => hxs s (by simp [hs]))
      unfold Spec.SpecValidUtf8 at hx hr ⊢
      cases hx' : Spec.specUtf8Decode x with
      | none => simp [hx'] at hx
      | some sx =>
        cases hr' : Spec.specUtf8Decode (rest.flatMap (fun s => 0x2F :: s)) with
        | none => simp [hr'] at hr
        | some sr =>
          have hslash : Spec.specUtf8Decode (0x2F :: x) = some ((0x2F : UInt8).toUInt32 :: sx) := by
            conv => lhs; unfold Spec.specUtf8Decode
            simp [show (0x2F : UInt8) < 0x80 by decide, hx']
          rw [specUtf8Decode_append hslash hr']
          rfl
  unfold Spec.specJoinSlash
  cases segs with
  | nil => unfold Spec.SpecValidUtf8; decide
  | cons s rest => exact hflat (s :: rest) h

/-- Canonicalization preserves UTF-8 validity. -/
theorem specCanonicalize_validUtf8 {p c : List UInt8}
    (hp : Spec.SpecValidUtf8 p) (hc : Spec.specCanonicalize p = some c) :
    Spec.SpecValidUtf8 c := by
  unfold Spec.specCanonicalize at hc
  cases hf : Spec.specStackFold (Spec.specSplitSlash p) [] with
  | none => simp [hf] at hc
  | some segs =>
    rw [hf] at hc; simp only [Option.map_some, Option.some.injEq] at hc; subst hc
    apply specJoinSlash_validUtf8
    intro s hs
    rcases specStackFold_mem hf s hs with h1 | h2
    · exact specSplitSlashAux_validUtf8 [] p (by simpa using hp) s h1
    · simp at h2

theorem execCanonicalize_validUtf8 {p c : ByteArray}
    (hp : Spec.SpecValidUtf8 p.data.toList) (hc : Core.execCanonicalize p = some c) :
    Spec.SpecValidUtf8 c.data.toList := by
  have h := execCanonicalize_eq p
  rw [hc] at h
  exact specCanonicalize_validUtf8 hp h.symm

/-! ### Canonical path length bound: c.size ≤ p.size -/

private def segListWeight (xs : List (List UInt8)) : Nat :=
  xs.foldl (fun acc s => acc + s.length + 1) 0

private theorem segListWeight_cons (a : List UInt8) (xs : List (List UInt8)) :
    segListWeight (a :: xs) = a.length + 1 + segListWeight xs := by
  unfold segListWeight
  have hgen : ∀ (l : List (List UInt8)) (init : Nat),
      l.foldl (fun acc s => acc + s.length + 1) init = init + l.foldl (fun acc s => acc + s.length + 1) 0 := by
    intro l; induction l with
    | nil => intro init; simp
    | cons x rest ih =>
      intro init
      simp only [List.foldl_cons]
      rw [ih (init + x.length + 1), ih (0 + x.length + 1)]
      omega
  simpa using hgen xs (0 + a.length + 1)

private theorem segListWeight_reverse (xs : List (List UInt8)) :
    segListWeight xs.reverse = segListWeight xs := by
  induction xs with
  | nil => rfl
  | cons a rest ih =>
    have hgen : ∀ (l : List (List UInt8)) (b : List UInt8),
        segListWeight (l ++ [b]) = segListWeight l + b.length + 1 := by
      intro l b; induction l with
      | nil => simp [segListWeight]
      | cons x xs ih2 => rw [List.cons_append, segListWeight_cons, segListWeight_cons, ih2]; omega
    rw [List.reverse_cons, hgen, ih, segListWeight_cons]
    omega

private theorem specSplitSlashAux_weight (curRev rest : List UInt8) :
    segListWeight (Spec.specSplitSlashAux curRev rest) = curRev.length + rest.length + 1 := by
  induction rest generalizing curRev with
  | nil => simp [Spec.specSplitSlashAux, segListWeight]
  | cons b tail ih =>
    unfold Spec.specSplitSlashAux
    split
    · rw [segListWeight_cons, ih []]
      simp; omega
    · rw [ih (b :: curRev)]
      simp; omega

private theorem specStackFold_weight_le {segs stack res : List (List UInt8)}
    (h : Spec.specStackFold segs stack = some res) :
    segListWeight res ≤ segListWeight segs + segListWeight stack := by
  induction segs generalizing stack with
  | nil =>
    simp only [Spec.specStackFold, Option.some.injEq] at h
    subst h
    rw [segListWeight_reverse]
    simp [segListWeight]
  | cons seg rest ih =>
    unfold Spec.specStackFold at h
    rw [segListWeight_cons]
    split at h
    · have := ih h; omega
    · split at h
      · cases stack with
        | nil => simp at h
        | cons _ tail =>
          have := ih h
          rw [segListWeight_cons]
          omega
      · have := ih h
        rw [segListWeight_cons] at this
        omega

private theorem specJoinSlash_length (segs : List (List UInt8)) :
    (Spec.specJoinSlash segs).length = if segs.isEmpty then 1 else segListWeight segs := by
  unfold Spec.specJoinSlash
  cases segs with
  | nil => simp
  | cons s rest =>
    simp only [List.isEmpty_cons, Bool.false_eq_true, ↓reduceIte]
    have hflat : ∀ xs : List (List UInt8), (xs.flatMap (fun x => 0x2F :: x)).length = segListWeight xs := by
      intro xs; induction xs with
      | nil => rfl
      | cons x xs ih =>
        simp only [List.flatMap_cons, List.length_append, List.length_cons, ih, segListWeight_cons]
    exact hflat (s :: rest)

theorem execCanonicalize_size_le {p c : ByteArray}
    (hp0 : 0 < p.size) (hsl : p[0] = 0x2F) (hc : Core.execCanonicalize p = some c) :
    c.size ≤ p.size := by
  have h := execCanonicalize_eq p
  rw [hc] at h
  have hspec : Spec.specCanonicalize p.data.toList = some c.data.toList := h.symm
  unfold Spec.specCanonicalize at hspec
  cases hf : Spec.specStackFold (Spec.specSplitSlash p.data.toList) [] with
  | none => simp [hf] at hspec
  | some segs =>
    rw [hf] at hspec; simp only [Option.map_some, Option.some.injEq] at hspec
    have hlen : c.size = (Spec.specJoinSlash segs).length := by
      change c.data.toList.length = _; rw [hspec]
    rw [hlen, specJoinSlash_length]
    split
    · omega
    · have hpl : p.data.toList = 0x2F :: p.data.toList.drop 1 := by
        have h0 := list_drop_cons_u8 p.data.toList 0 hp0
        have hb0 : p.data.toList[0] = 0x2F := hsl
        simpa [hb0] using h0
      have hsp : Spec.specSplitSlash p.data.toList = [] :: Spec.specSplitSlash (p.data.toList.drop 1) := by
        rw [hpl]; rfl
      rw [hsp] at hf
      unfold Spec.specStackFold at hf
      simp only [beq_self_eq_true, Bool.true_or, ↓reduceIte] at hf
      have hw := specStackFold_weight_le hf
      have hw0 : segListWeight [] = 0 := rfl
      have hw2 : segListWeight (Spec.specSplitSlash (p.data.toList.drop 1)) = (p.data.toList.drop 1).length + 1 := by
        simpa [Spec.specSplitSlash] using specSplitSlashAux_weight [] (p.data.toList.drop 1)
      have hdrop_len : (p.data.toList.drop 1).length = p.size - 1 := by
        simp only [List.length_drop]; rfl
      omega

/-! ### Safe key equality and PROT equivalence -/

theorem keyEqAsciiLoop_eq (k : Array UInt16) (s : ByteArray) (i : Nat) (hsz : k.size = s.size) :
    Core.keyEqAsciiLoop k s i =
      ((k.toList.drop i) == (s.data.toList.drop i).map UInt8.toUInt16) := by
  unfold Core.keyEqAsciiLoop
  split
  · rename_i hi
    have hk : i < k.size := by omega
    simp only [hk, ↓reduceDIte]
    have hdk : k.toList.drop i = k[i] :: k.toList.drop (i + 1) :=
      List.drop_eq_getElem_cons (by simpa using hk)
    have hds : s.data.toList.drop i = s[i] :: s.data.toList.drop (i + 1) :=
      list_drop_cons_u8 s.data.toList i hi
    rw [hdk, hds, List.map_cons]
    by_cases heq : (k[i] == s[i].toUInt16) = true
    · simp only [heq, ↓reduceIte]
      have h1 : k[i] = s[i].toUInt16 := beq_iff_eq.mp heq
      rw [h1, keyEqAsciiLoop_eq k s (i + 1) hsz]
      simp
    · simp only [heq, Bool.false_eq_true, ↓reduceIte]
      have hne : k[i] ≠ s[i].toUInt16 := fun h => by simp [h] at heq
      symm
      apply beq_false_of_ne
      intro hlist; injection hlist with h1 _; exact hne h1
  · rename_i hni
    have hdk : k.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; simp; omega
    have hds : s.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdk, hds]
termination_by s.size - i

theorem keyEqAscii_eq (k : Array UInt16) (s : ByteArray) :
    Core.keyEqAscii k s = (k.toList == s.data.toList.map UInt8.toUInt16) := by
  unfold Core.keyEqAscii
  by_cases hsz : k.size = s.size
  · simp only [hsz, beq_self_eq_true, Bool.true_and]
    simpa using keyEqAsciiLoop_eq k s 0 hsz
  · have hbeq : (k.size == s.size) = false := beq_false_of_ne hsz
    simp only [hbeq, Bool.false_and]
    symm
    apply beq_false_of_ne
    intro heq
    have hl := congrArg List.length heq
    simp only [Array.length_toList, List.length_map] at hl
    exact hsz hl

theorem execIsSafeKey_eq (safe : List ByteArray) (k : Array UInt16) :
    Core.execIsSafeKey safe k =
      safe.any (fun se => k.toList == se.data.toList.map UInt8.toUInt16) := by
  unfold Core.execIsSafeKey
  induction safe with
  | nil => rfl
  | cons se rest ih => simp [keyEqAscii_eq]

theorem execProtKey_eq_specProtBool (pol : Policy) (s : List UInt8) (k : Array UInt16)
    (hk : Spec.specKey s = some k.toList) :
    Core.execProtKey pol k = Spec.specProtBool pol s := by
  unfold Core.execProtKey Spec.specProtBool
  rw [hk, execIsSafeKey_eq, execAnyGlobKey_eq_specAnyBool pol.protectedRules s k hk]

theorem execProtKey_iff (pol : Policy) (s : List UInt8) (k : Array UInt16)
    (hk : Spec.specKey s = some k.toList) :
    Core.execProtKey pol k = true ↔ Spec.SpecProt pol s := by
  rw [execProtKey_eq_specProtBool pol s k hk, Spec.specProtBool_iff]

end Gate.Proofs
