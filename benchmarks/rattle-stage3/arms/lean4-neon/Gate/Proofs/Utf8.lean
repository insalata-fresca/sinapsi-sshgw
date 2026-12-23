import Gate.Core.Utf8
import Gate.Spec.Predicates
import Gate.Proofs.Lower

/-!
  Proofs tying `Core.Utf8` (`execIsValidUtf8`, `execKey`, `execIsBlank`)
  directly to `Spec.Predicates` (`specUtf8Decode`, `SpecValidUtf8`, `specKey`, `SpecBlank`).
  Zero `bv_decide` or native evaluator axioms: all arithmetic bounds proved purely via `omega`.
-/

namespace Gate.Proofs

theorem byteArray_toList_length (bs : ByteArray) : bs.data.toList.length = bs.size := rfl

private theorem list_drop_cons_of_lt {α : Type} (l : List α) (i : Nat) (hi : i < l.length) :
    l.drop i = l[i] :: l.drop (i + 1) :=
  List.drop_eq_getElem_cons hi

private theorem nat_or_le_add (a b : Nat) : (a ||| b) ≤ a + b := by
  if h : a = 0 ∧ b = 0 then
    rcases h with ⟨rfl, rfl⟩; decide
  else
    have hdiv : (a ||| b) / 2 ≤ a / 2 + b / 2 := by
      have h1 : (a ||| b) / 2 = (a / 2) ||| (b / 2) := by
        simpa [Nat.shiftRight_eq_div_pow] using (Nat.shiftRight_or_distrib (a := a) (b := b) (i := 1))
      rw [h1]
      exact nat_or_le_add (a / 2) (b / 2)
    have hmod : (a ||| b) % 2 ≤ a % 2 + b % 2 := by
      have hm : (a ||| b) % 2 = (a % 2) ||| (b % 2) := by
        simpa [Nat.and_one_is_mod] using Nat.and_or_distrib_right (x := a) (y := b) (z := 1)
      rw [hm]
      have ha : a % 2 = 0 ∨ a % 2 = 1 := by omega
      have hb : b % 2 = 0 ∨ b % 2 = 1 := by omega
      rcases ha with ha | ha <;> rcases hb with hb | hb <;> rw [ha, hb] <;> decide
    omega
termination_by a + b
decreasing_by omega

private theorem ui8_and_le (b m : UInt8) : (b &&& m).toNat ≤ m.toNat := by
  change (b.toNat &&& m.toNat) ≤ m.toNat
  exact Nat.and_le_right

private theorem ui32_or_toNat_le (x y : UInt32) : (x ||| y).toNat ≤ x.toNat + y.toNat := by
  change (x.toNat ||| y.toNat) ≤ x.toNat + y.toNat
  exact nat_or_le_add x.toNat y.toNat

private theorem ui32_shl6_31 (b : UInt8) : ((b &&& 0x1F).toUInt32 <<< 6).toNat ≤ 31 * 64 := by
  have hle : (b &&& 0x1F).toNat ≤ 31 := ui8_and_le b 0x1F
  have h : ((b &&& 0x1F).toUInt32 <<< 6).toNat = ((b &&& 0x1F).toNat <<< 6) % 2 ^ 32 := by
    simp [UInt32.toNat_shiftLeft, UInt8.toNat_toUInt32]
  rw [h, Nat.shiftLeft_eq]
  omega

private theorem ui32_shl6_63 (b : UInt8) : ((b &&& 0x3F).toUInt32 <<< 6).toNat ≤ 63 * 64 := by
  have hle : (b &&& 0x3F).toNat ≤ 63 := ui8_and_le b 0x3F
  have h : ((b &&& 0x3F).toUInt32 <<< 6).toNat = ((b &&& 0x3F).toNat <<< 6) % 2 ^ 32 := by
    simp [UInt32.toNat_shiftLeft, UInt8.toNat_toUInt32]
  rw [h, Nat.shiftLeft_eq]
  omega

private theorem ui32_shl12_15 (b : UInt8) : ((b &&& 0x0F).toUInt32 <<< 12).toNat ≤ 15 * 4096 := by
  have hle : (b &&& 0x0F).toNat ≤ 15 := ui8_and_le b 0x0F
  have h : ((b &&& 0x0F).toUInt32 <<< 12).toNat = ((b &&& 0x0F).toNat <<< 12) % 2 ^ 32 := by
    simp [UInt32.toNat_shiftLeft, UInt8.toNat_toUInt32]
  rw [h, Nat.shiftLeft_eq]
  omega

private theorem utf8_4byte_le_max (b0 b1 b2 b3 : UInt8)
    (h0lo : 0xF0 ≤ b0) (h0hi : b0 ≤ 0xF4)
    (hb1 : (if b0 == 0xF0 then 0x90 ≤ b1 && b1 ≤ 0xBF
            else if b0 == 0xF4 then 0x80 ≤ b1 && b1 ≤ 0x8F
            else 0x80 ≤ b1 && b1 ≤ 0xBF) = true) :
    (((b0 &&& 0x07).toUInt32 <<< 18) |||
     ((b1 &&& 0x3F).toUInt32 <<< 12) |||
     ((b2 &&& 0x3F).toUInt32 <<< 6) |||
     (b3 &&& 0x3F).toUInt32) ≤ 0x10FFFF := by
  have h_or1 := ui32_or_toNat_le (((b0 &&& 0x07).toUInt32 <<< 18) ||| ((b1 &&& 0x3F).toUInt32 <<< 12) ||| ((b2 &&& 0x3F).toUInt32 <<< 6)) ((b3 &&& 0x3F).toUInt32)
  have h_or2 := ui32_or_toNat_le (((b0 &&& 0x07).toUInt32 <<< 18) ||| ((b1 &&& 0x3F).toUInt32 <<< 12)) ((b2 &&& 0x3F).toUInt32 <<< 6)
  have h_or3 := ui32_or_toNat_le ((b0 &&& 0x07).toUInt32 <<< 18) ((b1 &&& 0x3F).toUInt32 <<< 12)
  have h2 := ui32_shl6_63 b2
  have h3 : ((b3 &&& 0x3F).toUInt32).toNat ≤ 63 := by
    simpa [UInt8.toNat_toUInt32] using ui8_and_le b3 0x3F
  have hsh0 : ((b0 &&& 0x07).toUInt32 <<< 18).toNat = ((b0 &&& 0x07).toNat <<< 18) % 2 ^ 32 := by
    simp [UInt32.toNat_shiftLeft, UInt8.toNat_toUInt32]
  have hsh1 : ((b1 &&& 0x3F).toUInt32 <<< 12).toNat = ((b1 &&& 0x3F).toNat <<< 12) % 2 ^ 32 := by
    simp [UInt32.toNat_shiftLeft, UInt8.toNat_toUInt32]
  rw [Nat.shiftLeft_eq] at hsh0 hsh1
  change ((((b0 &&& 0x07).toUInt32 <<< 18) |||
           ((b1 &&& 0x3F).toUInt32 <<< 12) |||
           ((b2 &&& 0x3F).toUInt32 <<< 6) |||
           (b3 &&& 0x3F).toUInt32)).toNat ≤ 0x10FFFF
  have h0_cases : b0 = 0xF0 ∨ b0 = 0xF1 ∨ b0 = 0xF2 ∨ b0 = 0xF3 ∨ b0 = 0xF4 := by
    have ha : 0xF0 ≤ b0.toNat := h0lo
    have hb : b0.toNat ≤ 0xF4 := h0hi
    have hc : b0.toNat = 0xF0 ∨ b0.toNat = 0xF1 ∨ b0.toNat = 0xF2 ∨ b0.toNat = 0xF3 ∨ b0.toNat = 0xF4 := by omega
    rcases hc with h | h | h | h | h
    · exact Or.inl (UInt8.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h))
    · exact Or.inr (Or.inl (UInt8.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)))
    · exact Or.inr (Or.inr (Or.inl (UInt8.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h))))
    · exact Or.inr (Or.inr (Or.inr (Or.inl (UInt8.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)))))
    · exact Or.inr (Or.inr (Or.inr (Or.inr (UInt8.eq_of_toBitVec_eq (BitVec.eq_of_toNat_eq h)))))
  have h63 : (0x3F : UInt8).toNat = 63 := rfl
  rcases h0_cases with rfl | rfl | rfl | rfl | rfl
  · have h1 := ui8_and_le b1 0x3F
    have h0v : (0xF0 &&& 0x07 : UInt8).toNat = 0 := by decide
    omega
  · have h1 := ui8_and_le b1 0x3F
    have h0v : (0xF1 &&& 0x07 : UInt8).toNat = 1 := by decide
    omega
  · have h1 := ui8_and_le b1 0x3F
    have h0v : (0xF2 &&& 0x07 : UInt8).toNat = 2 := by decide
    omega
  · have h1 := ui8_and_le b1 0x3F
    have h0v : (0xF3 &&& 0x07 : UInt8).toNat = 3 := by decide
    omega
  · have hf0 : ((0xF4 : UInt8) == 0xF0) = false := by decide
    have hf4 : ((0xF4 : UInt8) == 0xF4) = true := by decide
    rw [hf0, hf4] at hb1
    simp only [Bool.false_eq_true, ↓reduceIte, Bool.and_eq_true, decide_eq_true_eq] at hb1
    have hb1lo : 0x80 ≤ b1.toNat := hb1.1
    have hb1hi : b1.toNat ≤ 0x8F := hb1.2
    have hb1m : (b1 &&& 0x3F).toNat ≤ 15 := by
      have hmask : b1.toNat &&& 63 = b1.toNat % 64 := by
        simpa using Nat.and_two_pow_sub_one_eq_mod b1.toNat 6
      change b1.toNat &&& 63 ≤ 15
      omega
    have h0v : (0xF4 &&& 0x07 : UInt8).toNat = 4 := by decide
    omega

private theorem decodeUtf8Step_eq_spec_aux (bs : ByteArray) (i : Nat) (hi : i < bs.size) :
    match Core.decodeUtf8Step bs i hi with
    | none => Spec.specUtf8Decode (bs.data.toList.drop i) = none
    | some (c, j) =>
      i < j ∧ j ≤ bs.size ∧ c ≤ 0x10FFFF ∧
      Spec.specUtf8Decode (bs.data.toList.drop i) =
        (Spec.specUtf8Decode (bs.data.toList.drop j)).map (c :: ·) := by
  have hlen : i < bs.data.toList.length := hi
  have hdrop0 : bs.data.toList.drop i = bs[i] :: bs.data.toList.drop (i + 1) :=
    list_drop_cons_of_lt bs.data.toList i hlen
  unfold Core.decodeUtf8Step
  dsimp only
  by_cases h0 : bs[i] < 0x80
  · simp only [h0, ↓reduceIte]
    refine ⟨by omega, by omega, ?_, ?_⟩
    · show bs[i].toNat ≤ 0x10FFFF
      have := bs[i].toNat_lt
      omega
    · rw [hdrop0]; conv => lhs; unfold Spec.specUtf8Decode
      simp [h0]
  · simp only [h0, ↓reduceIte]
    by_cases h1 : (0xC2 ≤ bs[i] && bs[i] ≤ 0xDF) = true
    · simp only [h1, ↓reduceIte]
      by_cases hi1 : i + 1 < bs.size
      · simp only [hi1, ↓reduceDIte]
        have hdrop1 : bs.data.toList.drop (i + 1) = bs[i + 1] :: bs.data.toList.drop (i + 2) :=
          list_drop_cons_of_lt bs.data.toList (i + 1) hi1
        unfold Core.isContByte
        by_cases hc1 : (0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF) = true
        · simp only [hc1, ↓reduceIte]
          refine ⟨by omega, by omega, ?_, ?_⟩
          · change (((bs[i] &&& 0x1F).toUInt32 <<< 6) ||| (bs[i + 1] &&& 0x3F).toUInt32).toNat ≤ 0x10FFFF
            have hor := ui32_or_toNat_le ((bs[i] &&& 0x1F).toUInt32 <<< 6) ((bs[i + 1] &&& 0x3F).toUInt32)
            have h1a := ui32_shl6_31 bs[i]
            have h2a : ((bs[i + 1] &&& 0x3F).toUInt32).toNat ≤ 63 := by
              simpa [UInt8.toNat_toUInt32] using ui8_and_le bs[i + 1] 0x3F
            omega
          · rw [hdrop0, hdrop1]; simp only [Spec.specUtf8Decode, h0, h1, hc1, ↓reduceIte]
        · simp only [hc1, Bool.false_eq_true, ↓reduceIte]
          rw [hdrop0, hdrop1]; simp only [Spec.specUtf8Decode, h0, h1, hc1, Bool.false_eq_true, ↓reduceIte]
      · simp only [hi1, ↓reduceDIte]
        have hdrop1 : bs.data.toList.drop (i + 1) = [] := by
          rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hi1
        rw [hdrop0, hdrop1]; simp only [Spec.specUtf8Decode, h0, h1, ↓reduceIte]
    · simp only [h1, Bool.false_eq_true, ↓reduceIte]
      by_cases h2 : (0xE0 ≤ bs[i] && bs[i] ≤ 0xEF) = true
      · simp only [h2, ↓reduceIte]
        by_cases hi2 : i + 2 < bs.size
        · simp only [hi2, ↓reduceDIte]
          have hdrop1 : bs.data.toList.drop (i + 1) = bs[i + 1] :: bs.data.toList.drop (i + 2) :=
            list_drop_cons_of_lt bs.data.toList (i + 1) (by change i + 1 < bs.size; omega)
          have hdrop2 : bs.data.toList.drop (i + 2) = bs[i + 2] :: bs.data.toList.drop (i + 3) :=
            list_drop_cons_of_lt bs.data.toList (i + 2) hi2
          unfold Core.isContByte
          by_cases hcond : ((if bs[i] == 0xE0 then 0xA0 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF
                             else if bs[i] == 0xED then 0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0x9F
                             else 0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF) &&
                            (0x80 ≤ bs[i + 2] && bs[i + 2] ≤ 0xBF)) = true
          · simp only [hcond, ↓reduceIte]
            refine ⟨by omega, by omega, ?_, ?_⟩
            · change (((bs[i] &&& 0x0F).toUInt32 <<< 12) |||
                      ((bs[i + 1] &&& 0x3F).toUInt32 <<< 6) |||
                      (bs[i + 2] &&& 0x3F).toUInt32).toNat ≤ 0x10FFFF
              have hor1 := ui32_or_toNat_le (((bs[i] &&& 0x0F).toUInt32 <<< 12) ||| ((bs[i + 1] &&& 0x3F).toUInt32 <<< 6)) ((bs[i + 2] &&& 0x3F).toUInt32)
              have hor2 := ui32_or_toNat_le ((bs[i] &&& 0x0F).toUInt32 <<< 12) ((bs[i + 1] &&& 0x3F).toUInt32 <<< 6)
              have h0a := ui32_shl12_15 bs[i]
              have h1a := ui32_shl6_63 bs[i + 1]
              have h2a : ((bs[i + 2] &&& 0x3F).toUInt32).toNat ≤ 63 := by
                simpa [UInt8.toNat_toUInt32] using ui8_and_le bs[i + 2] 0x3F
              omega
            · rw [hdrop0, hdrop1, hdrop2]
              simp only [Spec.specUtf8Decode, h0, h1, h2, hcond, Bool.false_eq_true, ↓reduceIte]
          · simp only [hcond, Bool.false_eq_true, ↓reduceIte]
            rw [hdrop0, hdrop1, hdrop2]
            simp only [Spec.specUtf8Decode, h0, h1, h2, hcond, Bool.false_eq_true, ↓reduceIte]
        · simp only [hi2, ↓reduceDIte]
          rw [hdrop0]; conv => lhs; unfold Spec.specUtf8Decode
          simp only [h0, h1, h2, Bool.false_eq_true, ↓reduceIte]
          cases hd : bs.data.toList.drop (i + 1) with
          | nil => rfl
          | cons x rest =>
            cases rest with
            | nil => rfl
            | cons y rest2 =>
              have hl := congrArg List.length hd
              simp only [List.length_drop, List.length_cons] at hl
              have : bs.data.toList.length = bs.size := rfl
              omega
      · simp only [h2, Bool.false_eq_true, ↓reduceIte]
        by_cases h3 : (0xF0 ≤ bs[i] && bs[i] ≤ 0xF4) = true
        · simp only [h3, ↓reduceIte]
          by_cases hi3 : i + 3 < bs.size
          · simp only [hi3, ↓reduceDIte]
            have hdrop1 : bs.data.toList.drop (i + 1) = bs[i + 1] :: bs.data.toList.drop (i + 2) :=
              list_drop_cons_of_lt bs.data.toList (i + 1) (by change i + 1 < bs.size; omega)
            have hdrop2 : bs.data.toList.drop (i + 2) = bs[i + 2] :: bs.data.toList.drop (i + 3) :=
              list_drop_cons_of_lt bs.data.toList (i + 2) (by change i + 2 < bs.size; omega)
            have hdrop3 : bs.data.toList.drop (i + 3) = bs[i + 3] :: bs.data.toList.drop (i + 4) :=
              list_drop_cons_of_lt bs.data.toList (i + 3) hi3
            unfold Core.isContByte
            by_cases hcond : ((if bs[i] == 0xF0 then 0x90 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF
                               else if bs[i] == 0xF4 then 0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0x8F
                               else 0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF) &&
                              (0x80 ≤ bs[i + 2] && bs[i + 2] ≤ 0xBF) &&
                              (0x80 ≤ bs[i + 3] && bs[i + 3] ≤ 0xBF)) = true
            · simp only [hcond, ↓reduceIte]
              refine ⟨by omega, by omega, ?_, ?_⟩
              · have hb0_le : bs[i] ≤ 0xF4 := decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp h3).2
                have hb0_ge : 0xF0 ≤ bs[i] := decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp h3).1
                have hb1_ok : (if bs[i] == 0xF0 then 0x90 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF
                               else if bs[i] == 0xF4 then 0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0x8F
                               else 0x80 ≤ bs[i + 1] && bs[i + 1] ≤ 0xBF) = true :=
                  ((Bool.and_eq_true _ _).mp ((Bool.and_eq_true _ _).mp hcond).1).1
                exact utf8_4byte_le_max bs[i] bs[i + 1] bs[i + 2] bs[i + 3] hb0_ge hb0_le hb1_ok
              · rw [hdrop0, hdrop1, hdrop2, hdrop3]
                simp only [Spec.specUtf8Decode, h0, h1, h2, h3, hcond, Bool.false_eq_true, ↓reduceIte]
            · simp only [hcond, Bool.false_eq_true, ↓reduceIte]
              rw [hdrop0, hdrop1, hdrop2, hdrop3]
              simp only [Spec.specUtf8Decode, h0, h1, h2, h3, hcond, Bool.false_eq_true, ↓reduceIte]
          · simp only [hi3, ↓reduceDIte]
            rw [hdrop0]; conv => lhs; unfold Spec.specUtf8Decode
            simp only [h0, h1, h2, h3, Bool.false_eq_true, ↓reduceIte]
            cases hd : bs.data.toList.drop (i + 1) with
            | nil => rfl
            | cons x1 r1 =>
              cases r1 with
              | nil => rfl
              | cons x2 r2 =>
                cases r2 with
                | nil => rfl
                | cons x3 r3 =>
                  have hl := congrArg List.length hd
                  simp only [List.length_drop, List.length_cons] at hl
                  have : bs.data.toList.length = bs.size := rfl
                  omega
        · simp only [h3, Bool.false_eq_true, ↓reduceIte]
          rw [hdrop0]; conv => lhs; unfold Spec.specUtf8Decode
          simp only [h0, h1, h2, h3, Bool.false_eq_true, ↓reduceIte]

theorem execIsValidUtf8Loop_eq (bs : ByteArray) (i : Nat) :
    Core.execIsValidUtf8Loop bs i = (Spec.specUtf8Decode (bs.data.toList.drop i)).isSome := by
  unfold Core.execIsValidUtf8Loop
  split
  · rename_i hi
    have hstep := decodeUtf8Step_eq_spec_aux bs i hi
    split
    · rename_i hd
      rw [hd] at hstep
      simp [hstep]
    · rename_i c j hd
      rw [hd] at hstep
      rcases hstep with ⟨hgt, _, _, hspec⟩
      simp only [hspec, Option.isSome_map]
      exact execIsValidUtf8Loop_eq bs j
  · rename_i hni
    have hdrop : bs.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdrop, Spec.specUtf8Decode]
termination_by bs.size - i

theorem execIsValidUtf8_eq (bs : ByteArray) :
    Core.execIsValidUtf8 bs = (Spec.specUtf8Decode bs.data.toList).isSome := by
  simpa [Core.execIsValidUtf8] using execIsValidUtf8Loop_eq bs 0

theorem execIsValidUtf8_iff (bs : ByteArray) :
    Core.execIsValidUtf8 bs = true ↔ Spec.SpecValidUtf8 bs.data.toList := by
  rw [execIsValidUtf8_eq]; rfl

private theorem pushFoldedScalar_eq (acc : Array UInt16) (c : UInt32) (hc : c ≤ 0x10FFFF) :
    (Core.pushFoldedScalar acc c).toList = acc.toList ++ (Spec.specScalarUnits c).map Spec.specLower := by
  unfold Core.pushFoldedScalar Spec.specScalarUnits
  by_cases hbmp : c ≤ 0xFFFF
  · simp [hbmp, execLower_eq_specLower]
  · simp only [hbmp, ↓reduceIte, Array.toList_push, List.append_assoc, List.map_cons, List.map_nil]
    have hgt : 0xFFFF < c.toNat := by
      have : ¬ (c.toNat ≤ 0xFFFF) := hbmp
      omega
    have hle : c.toNat ≤ 0x10FFFF := hc
    have hcp_le : (c - 0x10000).toNat ≤ 0xFFFFF := by
      have hge : (0x10000 : UInt32) ≤ c := show 0x10000 ≤ c.toNat by omega
      have hsub : (c - 0x10000).toNat = c.toNat - (0x10000 : UInt32).toNat :=
        UInt32.toNat_sub_of_le c 0x10000 hge
      have h10 : (0x10000 : UInt32).toNat = 0x10000 := rfl
      omega
    have hd8 : (0xD800 : UInt16).toNat = 0xD800 := rfl
    have hdf : (0xDFFF : UInt16).toNat = 0xDFFF := rfl
    have hhi : (0xD800 : UInt16) ≤ ((0xD800 : UInt32) + ((c - 0x10000) >>> 10)).toUInt16 ∧
               ((0xD800 : UInt32) + ((c - 0x10000) >>> 10)).toUInt16 ≤ (0xDFFF : UInt16) := by
      have hshr : ((c - 0x10000) >>> 10).toNat = (c - 0x10000).toNat / 1024 := by
        simp [UInt32.toNat_shiftRight, Nat.shiftRight_eq_div_pow]
      have hadd : ((0xD800 : UInt32) + ((c - 0x10000) >>> 10)).toNat =
          0xD800 + ((c - 0x10000) >>> 10).toNat := by
        rw [UInt32.toNat_add]
        have : (0xD800 : UInt32).toNat = 0xD800 := rfl
        omega
      have hto16 : (((0xD800 : UInt32) + ((c - 0x10000) >>> 10)).toUInt16).toNat =
          ((0xD800 : UInt32) + ((c - 0x10000) >>> 10)).toNat % 65536 :=
        UInt32.toNat_toUInt16 _
      constructor
      · exact UInt16.le_iff_toNat_le.mpr (by omega)
      · exact UInt16.le_iff_toNat_le.mpr (by omega)
    have hlo : (0xD800 : UInt16) ≤ ((0xDC00 : UInt32) + ((c - 0x10000) &&& 0x3FF)).toUInt16 ∧
               ((0xDC00 : UInt32) + ((c - 0x10000) &&& 0x3FF)).toUInt16 ≤ (0xDFFF : UInt16) := by
      have hand : ((c - 0x10000) &&& 0x3FF).toNat ≤ 0x3FF := by
        change ((c - 0x10000).toNat &&& 0x3FF) ≤ 0x3FF
        exact Nat.and_le_right
      have hadd : ((0xDC00 : UInt32) + ((c - 0x10000) &&& 0x3FF)).toNat =
          0xDC00 + ((c - 0x10000) &&& 0x3FF).toNat := by
        rw [UInt32.toNat_add]
        have : (0xDC00 : UInt32).toNat = 0xDC00 := rfl
        omega
      have hto16 : (((0xDC00 : UInt32) + ((c - 0x10000) &&& 0x3FF)).toUInt16).toNat =
          ((0xDC00 : UInt32) + ((c - 0x10000) &&& 0x3FF)).toNat % 65536 :=
        UInt32.toNat_toUInt16 _
      constructor
      · exact UInt16.le_iff_toNat_le.mpr (by omega)
      · exact UInt16.le_iff_toNat_le.mpr (by omega)
    have hsur : ∀ u : UInt16, 0xD800 ≤ u → u ≤ 0xDFFF → Spec.specLower u = u := by
      intro u h1 h2
      unfold Spec.specLower
      have hne : (u == 0x0130) = false := by
        apply beq_false_of_ne; intro h; subst h; exact absurd h1 (by decide)
      have hboth : (0xD800 ≤ u && u ≤ 0xDFFF) = true := by
        rw [Bool.and_eq_true]; exact ⟨decide_eq_true h1, decide_eq_true h2⟩
      simp [hne, hboth]
    rw [hsur _ hhi.1 hhi.2, hsur _ hlo.1 hlo.2]
    simp

theorem execKeyLoop_eq (bs : ByteArray) (i : Nat) (acc : Array UInt16) :
    (Core.execKeyLoop bs i acc).map Array.toList =
      (Spec.specUtf8Decode (bs.data.toList.drop i)).map (fun scs => acc.toList ++ Spec.specKeyScalars scs) := by
  unfold Core.execKeyLoop
  split
  · rename_i hi
    have hstep := decodeUtf8Step_eq_spec_aux bs i hi
    split
    · rename_i hd
      rw [hd] at hstep
      simp [hstep]
    · rename_i c j hd
      rw [hd] at hstep
      rcases hstep with ⟨hgt, _, hcle, hspec⟩
      rw [hspec]
      have ih := execKeyLoop_eq bs j (Core.pushFoldedScalar acc c)
      rw [ih, pushFoldedScalar_eq acc c hcle]
      cases Spec.specUtf8Decode (bs.data.toList.drop j) with
      | none => rfl
      | some scs =>
        simp [Spec.specKeyScalars, Spec.specUnits, List.append_assoc]
  · rename_i hni
    have hdrop : bs.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdrop, Spec.specUtf8Decode, Spec.specKeyScalars, Spec.specUnits]
termination_by bs.size - i

theorem execKey_eq_specKey (bs : ByteArray) :
    (Core.execKey bs).map Array.toList = Spec.specKey bs.data.toList := by
  unfold Core.execKey Spec.specKey
  have h := execKeyLoop_eq bs 0 (Array.mkEmpty bs.size)
  simpa using h

theorem execKey_isSome_iff (bs : ByteArray) :
    (Core.execKey bs).isSome = (Spec.specUtf8Decode bs.data.toList).isSome := by
  have h := congrArg Option.isSome (execKey_eq_specKey bs)
  simpa [Spec.specKey] using h

private theorem isBlankScalar_eq (c : UInt32) :
    Core.isBlankScalar c = Spec.specBlankScalar c := rfl

theorem execIsBlankLoop_eq (bs : ByteArray) (i : Nat) :
    Core.execIsBlankLoop bs i = Spec.specIsBlank (bs.data.toList.drop i) := by
  unfold Core.execIsBlankLoop
  split
  · rename_i hi
    have hstep := decodeUtf8Step_eq_spec_aux bs i hi
    split
    · rename_i hd
      rw [hd] at hstep
      simp [Spec.specIsBlank, hstep]
    · rename_i c j hd
      rw [hd] at hstep
      rcases hstep with ⟨hgt, _, _, hspec⟩
      unfold Spec.specIsBlank
      rw [hspec]
      by_cases hb : Core.isBlankScalar c = true
      · simp only [hb, ↓reduceIte]
        have hb' : Spec.specBlankScalar c = true := hb
        have ih := execIsBlankLoop_eq bs j
        rw [ih]
        unfold Spec.specIsBlank
        cases Spec.specUtf8Decode (bs.data.toList.drop j) with
        | none => rfl
        | some scs => simp [hb']
      · simp only [hb, Bool.false_eq_true, ↓reduceIte]
        have hb' : Spec.specBlankScalar c = false := Bool.eq_false_iff.mpr hb
        cases Spec.specUtf8Decode (bs.data.toList.drop j) with
        | none => rfl
        | some scs => simp [hb']
  · rename_i hni
    have hdrop : bs.data.toList.drop i = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp hni
    simp [hdrop, Spec.specIsBlank, Spec.specUtf8Decode]
termination_by bs.size - i

theorem execIsBlank_eq_specIsBlank (bs : ByteArray) :
    Core.execIsBlank bs = Spec.specIsBlank bs.data.toList := by
  simpa [Core.execIsBlank] using execIsBlankLoop_eq bs 0

theorem specIsBlank_iff (bs : List UInt8) :
    Spec.specIsBlank bs = true ↔ Spec.SpecBlank bs := by
  unfold Spec.specIsBlank Spec.SpecBlank
  cases h : Spec.specUtf8Decode bs with
  | none => simp
  | some scs =>
    simp only [List.all_eq_true]
    constructor
    · intro ha; exact ⟨scs, rfl, ha⟩
    · rintro ⟨scs', heq, ha⟩
      injection heq with hEq; subst hEq; exact ha

theorem execIsBlank_iff (bs : ByteArray) :
    Core.execIsBlank bs = true ↔ Spec.SpecBlank bs.data.toList := by
  rw [execIsBlank_eq_specIsBlank, specIsBlank_iff]

end Gate.Proofs
