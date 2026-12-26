import Gate.Core.Lexer
import Gate.Spec.Predicates

/-!
  Proofs tying `Core.Lexer` (`execLexCommand`, `execCheckSegLimits`) directly to
  `Spec.Predicates` (`specLex`, `specCheckSegLimits`, `SpecSegLimits`),
  plus total token byte-length bound (`≤ cmd.size`) for L2 response framing.
-/

namespace Gate.Proofs

private theorem list_drop_cons_u8 (l : List UInt8) (i : Nat) (hi : i < l.length) :
    l.drop i = l[i] :: l.drop (i + 1) :=
  List.drop_eq_getElem_cons hi

/-! ### Fuel independence of `Spec.specLexLoop` -/

theorem specLexLoop_fuel_indep : ∀ (rest : List UInt8) (f1 f2 : Nat)
    (_hf1 : rest.length < f1) (_hf2 : rest.length < f2)
    (prev : Option UInt8) (segsRev : List (List (List UInt8)))
    (segRev : List (List UInt8)) (tokRev : List UInt8)
    (inTok quoted : Bool) (q : UInt8) (expand : Bool),
    Spec.specLexLoop f1 rest prev segsRev segRev tokRev inTok quoted q expand =
      Spec.specLexLoop f2 rest prev segsRev segRev tokRev inTok quoted q expand
  | _, 0, _, hf1, _, _, _, _, _, _, _, _, _ => by omega
  | _, _, 0, _, hf2, _, _, _, _, _, _, _, _ => by omega
  | [], _ + 1, _ + 1, _, _, _, _, _, _, _, _, _, _ => rfl
  | b :: tail, f1' + 1, f2' + 1, hf1, hf2, prev, segsRev, segRev, tokRev, inTok, quoted, q, expand => by
        simp only [List.length_cons] at hf1 hf2
        conv => lhs; unfold Spec.specLexLoop
        conv => rhs; unfold Spec.specLexLoop
        dsimp only
        by_cases hemb : Spec.specIsEmbeddedControl b = true
        · simp [hemb]
        simp only [hemb, Bool.false_eq_true, ↓reduceIte]
        by_cases hq : (q != 0) = true
        · simp only [hq, ↓reduceIte]
          by_cases hbs : (q == 0x22 && b == 0x5C) = true
          · simp only [hbs, ↓reduceIte]
            cases htail : tail with
            | nil =>
              exact specLexLoop_fuel_indep [] f1' f2' (by simp; omega) (by simp; omega) _ _ _ _ _ _ _ _
            | cons nb tail2 =>
              have hlen_t : tail.length = tail2.length + 1 := by simp [htail]
              by_cases hq2 : (nb == 0x22) = true
              · simp [hq2]
              · simp only [hq2, Bool.false_eq_true, ↓reduceIte]
                by_cases hbs2 : (nb == 0x5C) = true
                · simp only [hbs2, ↓reduceIte]
                  exact specLexLoop_fuel_indep tail2 f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
                · simp only [hbs2, Bool.false_eq_true, ↓reduceIte]
                  exact specLexLoop_fuel_indep (nb :: tail2) f1' f2' (by simp; omega) (by simp; omega) _ _ _ _ _ _ _ _
          · simp only [hbs, Bool.false_eq_true, ↓reduceIte]
            by_cases hcl : (b == q) = true
            · simp only [hcl, ↓reduceIte]
              exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
            · simp only [hcl, Bool.false_eq_true, ↓reduceIte]
              by_cases hdq : (q == 0x22 && (b == 0x24 || b == 0x60)) = true
              · simp [hdq]
              · simp only [hdq, Bool.false_eq_true, ↓reduceIte]
                exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
        · simp only [hq, Bool.false_eq_true, ↓reduceIte]
          by_cases hqo : (b == 0x27 || b == 0x22) = true
          · simp only [hqo, ↓reduceIte]
            exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
          · simp only [hqo, Bool.false_eq_true, ↓reduceIte]
            by_cases hsp : Spec.specIsSpace b = true
            · simp only [hsp, ↓reduceIte]
              exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
            · simp only [hsp, Bool.false_eq_true, ↓reduceIte]
              by_cases hamp : (b == 0x26) = true
              · simp only [hamp, ↓reduceIte]
                cases htail : tail with
                | nil => rfl
                | cons nb tail2 =>
                  have hlen_t : tail.length = tail2.length + 1 := by simp [htail]
                  by_cases hgt : (nb == 0x3E) = true
                  · simp only [hgt, ↓reduceIte]
                    cases hr : Spec.specRedir tail2 false with
                    | none => rfl
                    | some r' =>
                      have hlt := Spec.specRedir_length_lt hr
                      exact specLexLoop_fuel_indep r' f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
                  · simp [hgt]
              · simp only [hamp, Bool.false_eq_true, ↓reduceIte]
                by_cases hsemi : (b == 0x3B) = true
                · simp [hsemi]
                · simp only [hsemi, Bool.false_eq_true, ↓reduceIte]
                  by_cases hpipe : (b == 0x7C) = true
                  · simp only [hpipe, ↓reduceIte]
                    by_cases hse : (if inTok = true then tokRev.reverse :: segRev else segRev).isEmpty = true
                    · simp [hse]
                    · simp only [hse, Bool.false_eq_true, ↓reduceIte]
                      exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
                  · simp only [hpipe, Bool.false_eq_true, ↓reduceIte]
                    by_cases hgt : (b == 0x3E) = true
                    · simp only [hgt, ↓reduceIte]
                      by_cases hbad : (quoted || !tokRev.all Spec.specIsDigit) = true
                      · simp [hbad]
                      · simp only [hbad, Bool.false_eq_true, ↓reduceIte]
                        cases hr : Spec.specRedir tail true with
                        | none => rfl
                        | some r' =>
                          have hlt := Spec.specRedir_length_lt hr
                          exact specLexLoop_fuel_indep r' f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
                    · simp only [hgt, Bool.false_eq_true, ↓reduceIte]
                      by_cases hhash : (b == 0x23) = true
                      · simp only [hhash, ↓reduceIte]
                        by_cases hnt : (!inTok) = true
                        · simp [hnt]
                        · simp only [hnt, Bool.false_eq_true, ↓reduceIte]
                          exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
                      · simp only [hhash, Bool.false_eq_true, ↓reduceIte]
                        by_cases hctl : Spec.specIsControl b = true
                        · simp [hctl]
                        · simp only [hctl, Bool.false_eq_true, ↓reduceIte]
                          exact specLexLoop_fuel_indep tail f1' f2' (by omega) (by omega) _ _ _ _ _ _ _ _
termination_by rest _ _ _ _ _ _ _ _ _ _ _ _ => rest.length
decreasing_by
  all_goals
    simp only [List.length_cons, List.length_nil] at *
    omega

/-! ### Helper equivalences for digits, spaces, bound, redir -/

private theorem allDigitsLoop_eq (bs : ByteArray) (i : Nat) :
    Core.allDigitsLoop bs i = (bs.data.toList.drop i).all Spec.specIsDigit := by
  unfold Core.allDigitsLoop
  split
  · rename_i hi
    have hdrop : bs.data.toList.drop i = bs[i] :: bs.data.toList.drop (i + 1) :=
      list_drop_cons_u8 bs.data.toList i hi
    rw [hdrop, List.all_cons]
    change (if Spec.specIsDigit bs[i] = true then Core.allDigitsLoop bs (i + 1) else false) =
      (Spec.specIsDigit bs[i] && (bs.data.toList.drop (i + 1)).all Spec.specIsDigit)
    cases h : Spec.specIsDigit bs[i]
    · simp
    · simpa using allDigitsLoop_eq bs (i + 1)
  · rename_i hni
    have hdrop : bs.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdrop]
termination_by bs.size - i

private theorem allDigits_eq_rev (bs : ByteArray) :
    Core.allDigits bs = bs.data.toList.reverse.all Spec.specIsDigit := by
  have h1 : Core.allDigits bs = bs.data.toList.all Spec.specIsDigit := by
    simpa [Core.allDigits] using allDigitsLoop_eq bs 0
  rw [h1]
  simp [List.all_reverse]

private theorem skipDigits_drop (c : ByteArray) (j : Nat) (_hj : j ≤ c.size) :
    c.data.toList.drop (Core.skipDigits c j) = (c.data.toList.drop j).dropWhile Spec.specIsDigit := by
  rw [Core.skipDigits]
  split
  · rename_i hlt
    have hdrop : c.data.toList.drop j = c[j] :: c.data.toList.drop (j + 1) :=
      list_drop_cons_u8 c.data.toList j hlt
    rw [hdrop, List.dropWhile_cons]
    by_cases h : Core.isAsciiDigit c[j] = true
    · have h' : Spec.specIsDigit c[j] = true := h
      simp only [h, h', ↓reduceIte]
      exact skipDigits_drop c (j + 1) (by omega)
    · have h' : Spec.specIsDigit c[j] = false := Bool.eq_false_iff.mpr h
      simp only [h, h', Bool.false_eq_true, ↓reduceIte, hdrop]
  · rename_i hnlt
    have hdrop : c.data.toList.drop j = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hnlt
    simp [hdrop]
termination_by c.size - j

private theorem skipSpaces_drop (c : ByteArray) (j : Nat) (_hj : j ≤ c.size) :
    c.data.toList.drop (Core.skipSpaces c j) = (c.data.toList.drop j).dropWhile Spec.specIsSpace := by
  rw [Core.skipSpaces]
  split
  · rename_i hlt
    have hdrop : c.data.toList.drop j = c[j] :: c.data.toList.drop (j + 1) :=
      list_drop_cons_u8 c.data.toList j hlt
    rw [hdrop, List.dropWhile_cons]
    by_cases h : Core.isSpaceOrTab c[j] = true
    · have h' : Spec.specIsSpace c[j] = true := h
      simp only [h, h', ↓reduceIte]
      exact skipSpaces_drop c (j + 1) (by omega)
    · have h' : Spec.specIsSpace c[j] = false := Bool.eq_false_iff.mpr h
      simp only [h, h', Bool.false_eq_true, ↓reduceIte, hdrop]
  · rename_i hnlt
    have hdrop : c.data.toList.drop j = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hnlt
    simp [hdrop]
termination_by c.size - j

private theorem execBound_eq (c : ByteArray) (j : Nat) (hj : j ≤ c.size) :
    Core.execBound c j = Spec.specBound (c.data.toList.drop j) := by
  unfold Core.execBound
  split
  · rename_i hlt
    have hdrop : c.data.toList.drop j = c[j] :: c.data.toList.drop (j + 1) :=
      list_drop_cons_u8 c.data.toList j hlt
    rw [hdrop]; rfl
  · rename_i hnlt
    have heq : j = c.size := by omega
    subst heq
    have hdrop : c.data.toList.drop c.size = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.le_refl _
    rw [hdrop]; simp [Spec.specBound]

private theorem matchDevNull_eq (c : ByteArray) (i : Nat) :
    Core.matchDevNull c i = ((c.data.toList.drop i).take 9 == Spec.devNullBytes) := by
  unfold Core.matchDevNull Spec.devNullBytes
  by_cases h : i + 9 ≤ c.size
  · simp only [h, ↓reduceDIte]
    have hd0 : c.data.toList.drop i = c[i] :: c.data.toList.drop (i + 1) := list_drop_cons_u8 _ _ (by change i < c.size; omega)
    have hd1 : c.data.toList.drop (i + 1) = c[i + 1] :: c.data.toList.drop (i + 2) := list_drop_cons_u8 _ _ (by change i + 1 < c.size; omega)
    have hd2 : c.data.toList.drop (i + 2) = c[i + 2] :: c.data.toList.drop (i + 3) := list_drop_cons_u8 _ _ (by change i + 2 < c.size; omega)
    have hd3 : c.data.toList.drop (i + 3) = c[i + 3] :: c.data.toList.drop (i + 4) := list_drop_cons_u8 _ _ (by change i + 3 < c.size; omega)
    have hd4 : c.data.toList.drop (i + 4) = c[i + 4] :: c.data.toList.drop (i + 5) := list_drop_cons_u8 _ _ (by change i + 4 < c.size; omega)
    have hd5 : c.data.toList.drop (i + 5) = c[i + 5] :: c.data.toList.drop (i + 6) := list_drop_cons_u8 _ _ (by change i + 5 < c.size; omega)
    have hd6 : c.data.toList.drop (i + 6) = c[i + 6] :: c.data.toList.drop (i + 7) := list_drop_cons_u8 _ _ (by change i + 6 < c.size; omega)
    have hd7 : c.data.toList.drop (i + 7) = c[i + 7] :: c.data.toList.drop (i + 8) := list_drop_cons_u8 _ _ (by change i + 7 < c.size; omega)
    have hd8 : c.data.toList.drop (i + 8) = c[i + 8] :: c.data.toList.drop (i + 9) := list_drop_cons_u8 _ _ (by change i + 8 < c.size; omega)
    rw [hd0, hd1, hd2, hd3, hd4, hd5, hd6, hd7, hd8]
    simp [Bool.and_assoc]
  · simp only [h, ↓reduceDIte]
    symm
    apply beq_false_of_ne
    intro heq
    have hl := congrArg List.length heq
    simp only [List.length_take, List.length_drop, List.length_cons, List.length_nil] at hl
    have : c.data.toList.length = c.size := rfl
    omega

private theorem execRedir_eq_specRedir (c : ByteArray) (s : Nat) (allowFD : Bool) :
    (Core.execRedir c s allowFD).map (fun j => c.data.toList.drop j) =
      Spec.specRedir (c.data.toList.drop (s + 1)) allowFD := by
  unfold Core.execRedir Spec.specRedir
  dsimp only
  by_cases hi : s + 1 < c.size
  · simp only [hi, ↓reduceDIte]
    have hdrop1 : c.data.toList.drop (s + 1) = c[s + 1] :: c.data.toList.drop (s + 2) :=
      list_drop_cons_u8 c.data.toList (s + 1) hi
    rw [hdrop1]
    dsimp only
    by_cases hamp : (c[s + 1] == 0x26) = true
    · simp only [hamp, ↓reduceIte]
      cases allowFD
      · simp
      · simp only [Bool.not_true, Bool.false_eq_true, ↓reduceIte]
        have hsd := skipDigits_drop c (s + 2) (by omega)
        have hle := Core.skipDigits_le c (s + 2) (by omega)
        have hge := Core.skipDigits_ge c (s + 2)
        have hbnd := execBound_eq c (Core.skipDigits c (s + 2)) hle
        rw [hsd] at hbnd
        have hlen_iff : (Core.skipDigits c (s + 2) > s + 2) ↔
            ((c.data.toList.drop (s + 2)).dropWhile Spec.specIsDigit).length < (c.data.toList.drop (s + 2)).length := by
          rw [← hsd]
          simp only [List.length_drop]
          have : c.data.toList.length = c.size := rfl
          omega
        by_cases hgt : Core.skipDigits c (s + 2) > s + 2
        · have hgt' : ((c.data.toList.drop (s + 2)).dropWhile Spec.specIsDigit).length < (c.data.toList.drop (s + 2)).length :=
            hlen_iff.mp hgt
          simp only [hgt, hgt', decide_true, Bool.true_and, hbnd]
          cases Spec.specBound ((c.data.toList.drop (s + 2)).dropWhile Spec.specIsDigit)
          · simp
          · simp [hsd]
        · have hgt' : ¬ (((c.data.toList.drop (s + 2)).dropWhile Spec.specIsDigit).length < (c.data.toList.drop (s + 2)).length) :=
            fun h => hgt (hlen_iff.mpr h)
          have h1 : decide (Core.skipDigits c (s + 2) > s + 2) = false := decide_eq_false hgt
          have h2 : decide (((c.data.toList.drop (s + 2)).dropWhile Spec.specIsDigit).length < (c.data.toList.drop (s + 2)).length) = false := decide_eq_false hgt'
          simp only [h1, h2, Bool.false_and, Bool.false_eq_true, ↓reduceIte, Option.map_none]
    · simp only [hamp, Bool.false_eq_true, ↓reduceIte]
      let i1 := if c[s + 1] == 0x3E then s + 1 + 1 else s + 1
      have hi1_le : i1 ≤ c.size := by dsimp [i1]; split <;> omega
      have hdrop_i1 : c.data.toList.drop i1 =
          if c[s + 1] == 0x3E then c.data.toList.drop (s + 2) else c[s + 1] :: c.data.toList.drop (s + 2) := by
        dsimp [i1]; split
        · rfl
        · exact hdrop1
      have hss := skipSpaces_drop c i1 hi1_le
      have hle := Core.skipSpaces_le c i1 hi1_le
      rw [hdrop_i1] at hss
      have hmd := matchDevNull_eq c (Core.skipSpaces c i1)
      rw [hss] at hmd
      change (if Core.matchDevNull c (Core.skipSpaces c i1) && Core.execBound c (Core.skipSpaces c i1 + 9) then
                some (Core.skipSpaces c i1 + 9) else none).map (fun j => c.data.toList.drop j) = _
      rw [hmd]
      by_cases hdn : (((if c[s + 1] == 0x3E then c.data.toList.drop (s + 2) else c[s + 1] :: c.data.toList.drop (s + 2)).dropWhile Spec.specIsSpace).take 9 == Spec.devNullBytes) = true
      · simp only [hdn, Bool.true_and]
        have h9le : Core.skipSpaces c i1 + 9 ≤ c.size := by
          have h1 := beq_iff_eq.mp hdn
          have hl := congrArg List.length h1
          rw [← hss] at hl
          simp only [List.length_take, List.length_drop, Spec.devNullBytes, List.length_cons, List.length_nil] at hl
          have : c.data.toList.length = c.size := rfl
          omega
        have hdrop9 : c.data.toList.drop (Core.skipSpaces c i1 + 9) =
            ((if c[s + 1] == 0x3E then c.data.toList.drop (s + 2) else c[s + 1] :: c.data.toList.drop (s + 2)).dropWhile Spec.specIsSpace).drop 9 := by
          rw [← hss, List.drop_drop, Nat.add_comm]
        have hbnd := execBound_eq c (Core.skipSpaces c i1 + 9) h9le
        rw [hdrop9] at hbnd
        rw [hbnd]
        cases Spec.specBound (((if c[s + 1] == 0x3E then c.data.toList.drop (s + 2) else c[s + 1] :: c.data.toList.drop (s + 2)).dropWhile Spec.specIsSpace).drop 9)
        · simp
        · simp [hdrop9]
      · have hdn' : (((if c[s + 1] == 0x3E then c.data.toList.drop (s + 2) else c[s + 1] :: c.data.toList.drop (s + 2)).dropWhile Spec.specIsSpace).take 9 == Spec.devNullBytes) = false :=
          Bool.eq_false_iff.mpr hdn
        simp only [hdn', Bool.false_and, Bool.false_eq_true, ↓reduceIte, Option.map_none]
  · simp only [hi, ↓reduceDIte]
    have hdrop1 : c.data.toList.drop (s + 1) = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hi
    rw [hdrop1]; rfl

/-! ### Main lexer equivalence: `Core.execLexCommand` ↔ `Spec.specLex` -/

def lexResultToSpec : LexResult → Except (LexCode × UInt8) (List (List (List UInt8)))
  | .ok segs => .ok (segs.map (fun s => s.map (·.data.toList)))
  | .err code detail => .error (code, detail)

private theorem prevIsEq_eq (c : ByteArray) (i : Nat) (prev : Option UInt8)
    (hi : i < c.size)
    (hprev : ∀ (_ : i > 0), prev = some (c[i - 1]'(by omega)))
    (hprev0 : i = 0 → prev = none) :
    Core.prevIsEq c i = (prev == some 0x3D) := by
  unfold Core.prevIsEq
  by_cases h0 : 0 < i
  · simp only [h0, ↓reduceDIte, show i - 1 < c.size by omega]
    rw [hprev h0]
    simp
  · have hieq : i = 0 := by omega
    simp only [h0, ↓reduceDIte, hprev0 hieq]
    rfl

private theorem execLexLoop_eq_spec (c : ByteArray) (i : Nat) (hi_le : i ≤ c.size)
    (prev : Option UInt8)
    (segsRev : List (List ByteArray)) (segRev : List ByteArray)
    (tok : ByteArray) (inTok quoted : Bool) (q : UInt8) (expand : Bool)
    (hprev : inTok = true → ∃ hp : 0 < i, prev = some (c[i - 1]'(by omega)))
    (htok : inTok = false → tok.data.toList = []) :
    lexResultToSpec (Core.execLexLoop c i segsRev segRev tok inTok quoted q expand) =
      Spec.specLexLoop (c.size - i + 1) (c.data.toList.drop i) prev
        (segsRev.map (fun s => s.map (·.data.toList)))
        (segRev.map (·.data.toList))
        tok.data.toList.reverse inTok quoted q expand := by
  rw [Core.execLexLoop]
  by_cases hi : i < c.size
  · simp only [hi, ↓reduceDIte]
    have hdrop : c.data.toList.drop i = c[i] :: c.data.toList.drop (i + 1) :=
      list_drop_cons_u8 c.data.toList i hi
    have hfuel : c.size - i + 1 = (c.size - (i + 1) + 1) + 1 := by omega
    rw [hfuel, hdrop]
    conv => rhs; unfold Spec.specLexLoop
    dsimp only
    have hpush : ∀ b : UInt8, (tok.push b).data.toList.reverse = b :: tok.data.toList.reverse := by
      intro b
      change (tok.data.push b).toList.reverse = _
      simp
    have hempty : ByteArray.empty.data.toList = [] := rfl
    by_cases hemb : Core.isEmbeddedControlByte c[i] = true
    · have hemb' : Spec.specIsEmbeddedControl c[i] = true := hemb
      simp [hemb, hemb', lexResultToSpec]
    have hemb' : Spec.specIsEmbeddedControl c[i] = false := Bool.eq_false_iff.mpr hemb
    simp only [hemb, hemb', Bool.false_eq_true, ↓reduceIte]
    by_cases hq : (q != 0) = true
    · simp only [hq, ↓reduceIte]
      by_cases hbs : (q == 0x22 && c[i] == 0x5C) = true
      · simp only [hbs, ↓reduceIte]
        by_cases h1 : i + 1 < c.size
        · simp only [h1, ↓reduceDIte]
          have hdrop1 : c.data.toList.drop (i + 1) = c[i + 1] :: c.data.toList.drop (i + 2) :=
            list_drop_cons_u8 c.data.toList (i + 1) h1
          rw [hdrop1]
          by_cases hnb1 : (c[i + 1] == 0x22) = true
          · simp [hnb1, lexResultToSpec]
          · simp only [hnb1, Bool.false_eq_true, ↓reduceIte]
            by_cases hnb2 : (c[i + 1] == 0x5C) = true
            · have heq : c[i + 1] = 0x5C := beq_iff_eq.mp hnb2
              simp only [hnb2, ↓reduceIte]
              have ih := execLexLoop_eq_spec c (i + 2) (by omega) (some 0x5C)
                segsRev segRev (tok.push 0x5C) true quoted q expand
                (fun _ => ⟨by omega, by simp [heq]⟩) (fun h => by simp at h)
              rw [ih, hpush]
              exact specLexLoop_fuel_indep _ _ _ (by simp) (by simp; change c.size - (i + 2) < _; omega) _ _ _ _ _ _ _ _
            · simp only [hnb2, Bool.false_eq_true, ↓reduceIte]
              rw [← hdrop1]
              have hc : c[i] = 0x5C := beq_iff_eq.mp ((Bool.and_eq_true _ _).mp hbs).2
              have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some 0x5C)
                segsRev segRev (tok.push 0x5C) true quoted q expand
                (fun _ => ⟨by omega, by simp [hc]⟩) (fun h => by simp at h)
              rw [ih, hpush]
        · simp only [h1, ↓reduceDIte]
          have hdrop1 : c.data.toList.drop (i + 1) = [] := by
            rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp h1
          rw [hdrop1]
          have hc : c[i] = 0x5C := beq_iff_eq.mp ((Bool.and_eq_true _ _).mp hbs).2
          have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some 0x5C)
            segsRev segRev (tok.push 0x5C) true quoted q expand
            (fun _ => ⟨by omega, by simp [hc]⟩) (fun h => by simp at h)
          rw [ih, hpush, hdrop1]
      · simp only [hbs, Bool.false_eq_true, ↓reduceIte]
        by_cases hclose : (c[i] == q) = true
        · simp only [hclose, ↓reduceIte]
          exact execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
            segsRev segRev tok inTok quoted 0 expand
            (fun _ => ⟨by omega, by simp⟩) htok
        · simp only [hclose, Bool.false_eq_true, ↓reduceIte]
          by_cases hdq : (q == 0x22 && (c[i] == 0x24 || c[i] == 0x60)) = true
          · simp [hdq, lexResultToSpec]
          · simp only [hdq, Bool.false_eq_true, ↓reduceIte]
            have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
              segsRev segRev (tok.push c[i]) true quoted q expand
              (fun _ => ⟨by omega, by simp⟩) (fun h => by simp at h)
            rw [ih, hpush]
    · simp only [hq, Bool.false_eq_true, ↓reduceIte]
      by_cases hqo : (c[i] == 0x27 || c[i] == 0x22) = true
      · simp only [hqo, ↓reduceIte]
        exact execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
          segsRev segRev tok true true c[i] expand
          (fun _ => ⟨by omega, by simp⟩) (fun h => by simp at h)
      · simp only [hqo, Bool.false_eq_true, ↓reduceIte]
        by_cases hsp : Core.isSpaceOrTab c[i] = true
        · have hsp' : Spec.specIsSpace c[i] = true := hsp
          simp only [hsp, hsp', ↓reduceIte]
          cases inTok
          · have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
              segsRev segRev tok false false 0 expand
              (fun h => by simp at h) htok
            have hte : tok.data.toList = [] := htok rfl
            simpa [hte] using ih
          · have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
              segsRev (tok :: segRev) ByteArray.empty false false 0 expand
              (fun h => by simp at h) (fun _ => rfl)
            simpa [hempty] using ih
        · have hsp' : Spec.specIsSpace c[i] = false := Bool.eq_false_iff.mpr hsp
          simp only [hsp, hsp', Bool.false_eq_true, ↓reduceIte]
          by_cases hamp : (c[i] == 0x26) = true
          · simp only [hamp, ↓reduceIte]
            by_cases h1 : i + 1 < c.size
            · simp only [h1, ↓reduceDIte]
              have hdrop1 : c.data.toList.drop (i + 1) = c[i + 1] :: c.data.toList.drop (i + 2) :=
                list_drop_cons_u8 c.data.toList (i + 1) h1
              rw [hdrop1]
              by_cases hgt : (c[i + 1] == 0x3E) = true
              · simp only [hgt, ↓reduceIte]
                have hred := execRedir_eq_specRedir c (i + 1) false
                cases hr : Core.execRedir c (i + 1) false with
                | none =>
                  rw [hr] at hred; simp only [Option.map_none] at hred
                  simp [← hred, lexResultToSpec]
                | some j =>
                  rw [hr] at hred; simp only [Option.map_some] at hred
                  have hbounds := Core.execRedir_gt hr
                  simp only [← hred]
                  let segRev' := if inTok then tok :: segRev else segRev
                  have ih := execLexLoop_eq_spec c j hbounds.2 none
                    segsRev segRev' ByteArray.empty false false 0 expand
                    (fun h => by simp at h) (fun _ => rfl)
                  rw [ih]
                  have hseg : segRev'.map (·.data.toList) =
                      (if inTok = true then tok.data.toList.reverse.reverse :: segRev.map (·.data.toList)
                       else segRev.map (·.data.toList)) := by
                    dsimp [segRev']; cases inTok <;> simp
                  rw [hseg, hempty]
                  exact specLexLoop_fuel_indep _ _ _
                    (by simp only [List.length_drop]; change c.size - j < _; omega)
                    (by simp only [List.length_drop]; change c.size - j < _; omega) _ _ _ _ _ _ _ _
              · simp [hgt, lexResultToSpec]
            · simp only [h1, ↓reduceDIte]
              have hdrop1 : c.data.toList.drop (i + 1) = [] := by
                rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp h1
              rw [hdrop1]; rfl
          · simp only [hamp, Bool.false_eq_true, ↓reduceIte]
            by_cases hsemi : (c[i] == 0x3B) = true
            · simp [hsemi, lexResultToSpec]
            · simp only [hsemi, Bool.false_eq_true, ↓reduceIte]
              by_cases hpipe : (c[i] == 0x7C) = true
              · simp only [hpipe, ↓reduceIte]
                let segRev' := if inTok then tok :: segRev else segRev
                have hseg : segRev'.map (·.data.toList) =
                    (if inTok = true then tok.data.toList.reverse.reverse :: segRev.map (·.data.toList)
                     else segRev.map (·.data.toList)) := by
                  dsimp [segRev']; cases inTok <;> simp
                have hempty_iff : segRev'.isEmpty = (segRev'.map (·.data.toList)).isEmpty := by
                  cases segRev' <;> rfl
                rw [← hseg, ← hempty_iff]
                by_cases hse : segRev'.isEmpty = true
                · change lexResultToSpec (if segRev'.isEmpty = true then _ else _) = _
                  simp only [hse, ↓reduceIte]; rfl
                · change lexResultToSpec (if segRev'.isEmpty = true then _ else _) = _
                  simp only [hse, Bool.false_eq_true, ↓reduceIte]
                  have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
                    (segRev'.reverse :: segsRev) [] ByteArray.empty false false 0 expand
                    (fun h => by simp at h) (fun _ => rfl)
                  simpa [hempty, List.map_reverse] using ih
              · simp only [hpipe, Bool.false_eq_true, ↓reduceIte]
                by_cases hgt : (c[i] == 0x3E) = true
                · simp only [hgt, ↓reduceIte]
                  rw [allDigits_eq_rev tok]
                  by_cases hbad : (quoted || !(tok.data.toList.reverse.all Spec.specIsDigit)) = true
                  · simp only [hbad, ↓reduceIte]; rfl
                  · simp only [hbad, Bool.false_eq_true, ↓reduceIte]
                    have hred := execRedir_eq_specRedir c i true
                    cases hr : Core.execRedir c i true with
                    | none =>
                      rw [hr] at hred; simp only [Option.map_none] at hred
                      simp [← hred, lexResultToSpec]
                    | some j =>
                      rw [hr] at hred; simp only [Option.map_some] at hred
                      have hbounds := Core.execRedir_gt hr
                      simp only [← hred]
                      have ih := execLexLoop_eq_spec c j hbounds.2 none
                        segsRev segRev ByteArray.empty false false 0 expand
                        (fun h => by simp at h) (fun _ => rfl)
                      rw [ih, hempty]
                      exact specLexLoop_fuel_indep _ _ _
                        (by simp only [List.length_drop]; change c.size - j < _; omega)
                        (by simp only [List.length_drop]; change c.size - j < _; omega) _ _ _ _ _ _ _ _
                · simp only [hgt, Bool.false_eq_true, ↓reduceIte]
                  by_cases hhash : (c[i] == 0x23) = true
                  · simp only [hhash, ↓reduceIte]
                    cases inTok
                    · rfl
                    · simp only [Bool.not_true, Bool.false_eq_true, ↓reduceIte]
                      have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
                        segsRev segRev (tok.push c[i]) true quoted 0 expand
                        (fun _ => ⟨by omega, by simp⟩) (fun h => by simp at h)
                      rw [ih, hpush]
                  · simp only [hhash, Bool.false_eq_true, ↓reduceIte]
                    by_cases hctl : Core.isLexControlByte c[i] = true
                    · have hctl' : Spec.specIsControl c[i] = true := hctl
                      simp [hctl, hctl', lexResultToSpec]
                    · have hctl' : Spec.specIsControl c[i] = false := Bool.eq_false_iff.mpr hctl
                      simp only [hctl, hctl', Bool.false_eq_true, ↓reduceIte]
                      have htilde : (!inTok || Core.prevIsEq c i) = (!inTok || prev == some 0x3D) := by
                        cases inTok with
                        | false => simp
                        | true =>
                          simp only [Bool.not_true, Bool.false_or]
                          rcases hprev rfl with ⟨hpos, hpeq⟩
                          unfold Core.prevIsEq
                          simp only [hpos, show i - 1 < c.size by omega, ↓reduceDIte, hpeq]
                          rfl
                      rw [htilde]
                      let exp' := expand || c[i] == 0x2A || c[i] == 0x3F || c[i] == 0x5B ||
                        (c[i] == 0x7E && (!inTok || prev == some 0x3D))
                      have ih := execLexLoop_eq_spec c (i + 1) (by omega) (some c[i])
                        segsRev segRev (tok.push c[i]) true quoted 0 exp'
                        (fun _ => ⟨by omega, by simp⟩) (fun h => by simp at h)
                      rw [ih, hpush]
  · simp only [hi, ↓reduceDIte]
    have hieq : i = c.size := by omega
    subst hieq
    have hdrop : c.data.toList.drop c.size = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.le_refl _
    simp only [Nat.sub_self, hdrop, Spec.specLexLoop]
    by_cases hq : (q != 0) = true
    · simp [hq, lexResultToSpec]
    · simp only [hq, Bool.false_eq_true, ↓reduceIte]
      cases inTok <;> cases segRev <;> cases segsRev <;> cases expand <;>
        simp [lexResultToSpec, List.map_reverse]
termination_by c.size - i

theorem execLexCommand_eq_specLex (c : ByteArray) :
    lexResultToSpec (Core.execLexCommand c) = Spec.specLex c.data.toList := by
  unfold Core.execLexCommand Spec.specLex
  have h := execLexLoop_eq_spec c 0 (Nat.zero_le _) none
    [] [] ByteArray.empty false false 0 false (fun (h : false = true) => by simp at h) (fun _ => rfl)
  have hlen : c.data.toList.length = c.size := rfl
  have hempty : ByteArray.empty.data.toList = [] := rfl
  rw [hlen]
  rw [Nat.sub_zero, List.drop_zero, hempty, List.reverse_nil, List.map_nil, List.map_nil] at h
  exact h

theorem countTotalTokens_eq (segs : List (List ByteArray)) :
    Core.countTotalTokens segs =
      Spec.specTotalTokens (segs.map (fun s => s.map (·.data.toList))) := by
  unfold Core.countTotalTokens Spec.specTotalTokens
  have hgen : ∀ (xs : List (List ByteArray)) (init : Nat),
      xs.foldl (fun acc seg => acc + seg.length) init =
        (xs.map (fun s => s.map (·.data.toList))).foldl (fun acc seg => acc + seg.length) init := by
    intro xs; induction xs with
    | nil => intro _; rfl
    | cons s rest ih =>
      intro init
      simp only [List.map_cons, List.foldl_cons, List.length_map]
      exact ih (init + s.length)
  exact hgen segs 0

theorem execCheckSegLimits_eq (segs : List (List ByteArray)) :
    Core.execCheckSegLimits segs =
      Spec.specCheckSegLimits (segs.map (fun s => s.map (·.data.toList))) := by
  unfold Core.execCheckSegLimits Spec.specCheckSegLimits
  simp [countTotalTokens_eq]

theorem execCheckSegLimits_iff (segs : List (List ByteArray)) :
    Core.execCheckSegLimits segs = true ↔
      Spec.SpecSegLimits (segs.map (fun s => s.map (·.data.toList))) := by
  rw [execCheckSegLimits_eq]
  unfold Spec.specCheckSegLimits Spec.SpecSegLimits
  simp

/-! ### Total token byte bound for L2 response framing -/

def segBytesSum (seg : List ByteArray) : Nat :=
  seg.foldl (fun acc t => acc + t.size) 0

def segsBytesSum (segs : List (List ByteArray)) : Nat :=
  segs.foldl (fun acc s => acc + segBytesSum s) 0

theorem segBytesSum_cons (t : ByteArray) (seg : List ByteArray) :
    segBytesSum (t :: seg) = t.size + segBytesSum seg := by
  unfold segBytesSum
  have hgen : ∀ (l : List ByteArray) (init : Nat),
      l.foldl (fun acc x => acc + x.size) init = init + l.foldl (fun acc x => acc + x.size) 0 := by
    intro l; induction l with
    | nil => intro _; simp
    | cons x rest ih =>
      intro init; simp only [List.foldl_cons]; rw [ih (init + x.size), ih (0 + x.size)]; omega
  simpa using hgen seg (0 + t.size)

private theorem segBytesSum_reverse (seg : List ByteArray) :
    segBytesSum seg.reverse = segBytesSum seg := by
  induction seg with
  | nil => rfl
  | cons t rest ih =>
    have hgen : ∀ (l : List ByteArray) (x : ByteArray), segBytesSum (l ++ [x]) = segBytesSum l + x.size := by
      intro l x; induction l with
      | nil => simp [segBytesSum]
      | cons a as ih2 => rw [List.cons_append, segBytesSum_cons, segBytesSum_cons, ih2]; omega
    rw [List.reverse_cons, hgen, ih, segBytesSum_cons]; omega

theorem segsBytesSum_cons (s : List ByteArray) (segs : List (List ByteArray)) :
    segsBytesSum (s :: segs) = segBytesSum s + segsBytesSum segs := by
  unfold segsBytesSum
  have hgen : ∀ (l : List (List ByteArray)) (init : Nat),
      l.foldl (fun acc x => acc + segBytesSum x) init = init + l.foldl (fun acc x => acc + segBytesSum x) 0 := by
    intro l; induction l with
    | nil => intro _; simp
    | cons x rest ih =>
      intro init; simp only [List.foldl_cons]; rw [ih (init + segBytesSum x), ih (0 + segBytesSum x)]; omega
  simpa using hgen segs (0 + segBytesSum s)

private theorem segsBytesSum_reverse (segs : List (List ByteArray)) :
    segsBytesSum segs.reverse = segsBytesSum segs := by
  induction segs with
  | nil => rfl
  | cons s rest ih =>
    have hgen : ∀ (l : List (List ByteArray)) (x : List ByteArray), segsBytesSum (l ++ [x]) = segsBytesSum l + segBytesSum x := by
      intro l x; induction l with
      | nil => simp [segsBytesSum]
      | cons a as ih2 => rw [List.cons_append, segsBytesSum_cons, segsBytesSum_cons, ih2]; omega
    rw [List.reverse_cons, hgen, ih, segsBytesSum_cons]; omega

private theorem execLexLoop_bytes_le (c : ByteArray) (i : Nat) (_hi_le : i ≤ c.size)
    (segsRev : List (List ByteArray)) (segRev : List ByteArray)
    (tok : ByteArray) (inTok quoted : Bool) (q : UInt8) (expand : Bool)
    (segs : List (List ByteArray))
    (h : Core.execLexLoop c i segsRev segRev tok inTok quoted q expand = .ok segs) :
    segsBytesSum segs ≤ segsBytesSum segsRev + segBytesSum segRev + tok.size + (c.size - i) := by
  rw [Core.execLexLoop] at h
  by_cases hi : i < c.size
  · simp only [hi, ↓reduceDIte] at h
    have hpush_sz : ∀ b : UInt8, (tok.push b).size = tok.size + 1 := fun b => ByteArray.size_push
    by_cases hemb : Core.isEmbeddedControlByte c[i] = true
    · simp only [hemb, ↓reduceIte] at h; cases h
    simp only [hemb, Bool.false_eq_true, ↓reduceIte] at h
    split at h
    · split at h
      · split at h
        · split at h
          · simp at h
          · split at h
            · have ih := execLexLoop_bytes_le c (i + 2) (by omega) _ _ _ _ _ _ _ _ h
              rw [hpush_sz] at ih; omega
            · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
              rw [hpush_sz] at ih; omega
        · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
          rw [hpush_sz] at ih; omega
      · split at h
        · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
          omega
        · split at h
          · simp at h
          · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
            rw [hpush_sz] at ih; omega
    · split at h
      · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
        omega
      · split at h
        · split at h
          · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
            rw [segBytesSum_cons] at ih; simp [ByteArray.size_empty] at ih; omega
          · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
            omega
        · split at h
          · split at h
            · split at h
              · split at h
                · rename_i j hr
                  have hb := Core.execRedir_gt hr
                  have ih := execLexLoop_bytes_le c j hb.2 _ _ _ _ _ _ _ _ h
                  cases inTok <;> simp [segBytesSum_cons, ByteArray.size_empty] at ih <;> omega
                · simp at h
              · simp at h
            · simp at h
          · split at h
            · simp at h
            · split at h
              · split at h
                · rename_i hin
                  simp only [List.isEmpty_cons, Bool.false_eq_true, ↓reduceIte] at h
                  have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
                  have he : ByteArray.empty.size = 0 := rfl
                  have hnil : segBytesSum [] = 0 := rfl
                  rw [segsBytesSum_cons, segBytesSum_reverse, segBytesSum_cons, he, hnil] at ih
                  omega
                · split at h
                  · simp at h
                  · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
                    have he : ByteArray.empty.size = 0 := rfl
                    have hnil : segBytesSum [] = 0 := rfl
                    rw [segsBytesSum_cons, segBytesSum_reverse, he, hnil] at ih
                    omega
              · split at h
                · split at h
                  · simp at h
                  · split at h
                    · simp at h
                    · rename_i j hr
                      have hb := Core.execRedir_gt hr
                      have ih := execLexLoop_bytes_le c j hb.2 _ _ _ _ _ _ _ _ h
                      simp [ByteArray.size_empty] at ih; omega
                · split at h
                  · split at h
                    · simp at h
                    · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
                      rw [hpush_sz] at ih; omega
                  · split at h
                    · simp at h
                    · have ih := execLexLoop_bytes_le c (i + 1) (by omega) _ _ _ _ _ _ _ _ h
                      rw [hpush_sz] at ih; omega
  · simp only [hi, ↓reduceDIte] at h
    split at h
    · simp at h
    · split at h
      · split at h
        · split at h
          · simp at h
          · simp only [LexResult.ok.injEq] at h; subst h
            rw [segsBytesSum_reverse, segsBytesSum_cons, segBytesSum_reverse, segBytesSum_cons]; omega
        · rename_i hne; simp at hne
      · split at h
        · split at h
          · simp at h
          · simp only [LexResult.ok.injEq] at h; subst h
            rw [segsBytesSum_reverse, segsBytesSum_cons, segBytesSum_reverse]; omega
        · split at h
          · simp at h
          · split at h
            · simp at h
            · simp only [LexResult.ok.injEq] at h; subst h
              simp [segsBytesSum]
termination_by c.size - i

theorem execLexCommand_bytes_le {c : ByteArray} {segs : List (List ByteArray)}
    (h : Core.execLexCommand c = .ok segs) :
    segsBytesSum segs ≤ c.size := by
  have h1 := execLexLoop_bytes_le c 0 (Nat.zero_le _) [] [] ByteArray.empty false false 0 false segs h
  simp [segsBytesSum, segBytesSum, ByteArray.size_empty] at h1
  exact h1

end Gate.Proofs

