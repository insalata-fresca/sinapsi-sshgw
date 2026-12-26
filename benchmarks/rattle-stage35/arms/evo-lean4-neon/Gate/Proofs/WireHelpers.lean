import Gate.Core.Wire
import Gate.Spec.Predicates
import Gate.Proofs.PathHelpers
import Gate.Proofs.Lexer

/-!
  Proofs tying `Core.Wire` decode/encode helpers directly to `Spec.Predicates`
  list-based codecs, plus round-trip theorems for L4 invariants on `handleFrame`.
-/

namespace Gate.Proofs

private theorem list_drop_cons_u8_w (l : List UInt8) (i : Nat) (hi : i < l.length) :
    l.drop i = l[i] :: l.drop (i + 1) :=
  List.drop_eq_getElem_cons hi

/-! ### Decode equivalence: Core cursor reader ↔ Spec list reader -/

theorem readU8_eq (bs : ByteArray) (pos : Nat) :
    (Core.readU8 bs pos).map (fun p => (p.1, bs.data.toList.drop p.2)) =
      Spec.specReadU8 (bs.data.toList.drop pos) := by
  unfold Core.readU8 Spec.specReadU8
  split
  · rename_i h
    have hdrop : bs.data.toList.drop pos = bs[pos] :: bs.data.toList.drop (pos + 1) :=
      list_drop_cons_u8_w bs.data.toList pos h
    rw [hdrop]; rfl
  · rename_i h
    have hdrop : bs.data.toList.drop pos = [] := by
      rw [List.drop_eq_nil_iff]; exact Nat.not_lt.mp h
    rw [hdrop]; rfl

theorem readU16BE_eq (bs : ByteArray) (pos : Nat) :
    (Core.readU16BE bs pos).map (fun p => (p.1, bs.data.toList.drop p.2)) =
      Spec.specReadU16BE (bs.data.toList.drop pos) := by
  unfold Core.readU16BE Spec.specReadU16BE
  split
  · rename_i h
    have hd0 : bs.data.toList.drop pos = bs[pos]'(by omega) :: bs.data.toList.drop (pos + 1) :=
      list_drop_cons_u8_w bs.data.toList pos (by change pos < bs.size; omega)
    have hd1 : bs.data.toList.drop (pos + 1) = bs[pos + 1] :: bs.data.toList.drop (pos + 2) :=
      list_drop_cons_u8_w bs.data.toList (pos + 1) h
    rw [hd0, hd1]; rfl
  · rename_i h
    cases hd : bs.data.toList.drop pos with
    | nil => rfl
    | cons a r =>
      cases r with
      | nil => rfl
      | cons b r2 =>
        have hl := congrArg List.length hd
        simp only [List.length_drop, List.length_cons] at hl
        have : bs.data.toList.length = bs.size := rfl
        omega

private theorem byteArray_extract_toList_w (p : ByteArray) (s e : Nat) (hs : s ≤ e) (he : e ≤ p.size) :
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

theorem readBytes_eq (bs : ByteArray) (pos : Nat) :
    (Core.readBytes bs pos).map (fun p => (p.1.data.toList, bs.data.toList.drop p.2)) =
      Spec.specReadBytes (bs.data.toList.drop pos) := by
  unfold Core.readBytes Spec.specReadBytes
  have h16 := readU16BE_eq bs pos
  cases hr : Core.readU16BE bs pos with
  | none =>
    rw [hr] at h16; simp only [Option.map_none] at h16; rw [← h16]; rfl
  | some p =>
    rcases p with ⟨len, pos1⟩
    rw [hr] at h16; simp only [Option.map_some] at h16; rw [← h16]
    dsimp only
    have hpos1 : pos1 ≤ bs.size := by
      unfold Core.readU16BE at hr
      split at hr
      · simp at hr; omega
      · simp at hr
    have hlen_iff : (pos1 + len ≤ bs.size) ↔ (len ≤ (bs.data.toList.drop pos1).length) := by
      simp only [List.length_drop]
      have : bs.data.toList.length = bs.size := rfl
      omega
    by_cases hle : pos1 + len ≤ bs.size
    · have hle' := hlen_iff.mp hle
      simp only [hle, hle', ↓reduceIte, Option.map_some, Option.some.injEq, Prod.mk.injEq]
      refine ⟨?_, ?_⟩
      · have hex := byteArray_extract_toList_w bs pos1 (pos1 + len) (by omega) hle
        rw [Nat.add_sub_cancel_left] at hex
        exact hex
      · rw [List.drop_drop, Nat.add_comm]
    · have hle' : ¬ len ≤ (bs.data.toList.drop pos1).length := fun h => hle (hlen_iff.mpr h)
      simp only [hle, hle', ↓reduceIte, Option.map_none]

theorem readBytesListLoop_eq (bs : ByteArray) (pos rem : Nat) (accRev : List ByteArray) :
    (Core.readBytesListLoop bs pos rem accRev).map (fun p => (p.1.map (·.data.toList), bs.data.toList.drop p.2)) =
      (Spec.specReadBytesListLoop rem (bs.data.toList.drop pos)).map
        (fun p => (accRev.reverse.map (·.data.toList) ++ p.1, p.2)) := by
  induction rem generalizing pos accRev with
  | zero =>
    simp [Core.readBytesListLoop, Spec.specReadBytesListLoop]
  | succ r ih =>
    unfold Core.readBytesListLoop Spec.specReadBytesListLoop
    have hrb := readBytes_eq bs pos
    cases h1 : Core.readBytes bs pos with
    | none =>
      rw [h1] at hrb; simp only [Option.map_none] at hrb; rw [← hrb]; rfl
    | some p =>
      rcases p with ⟨item, pos'⟩
      rw [h1] at hrb; simp only [Option.map_some] at hrb; rw [← hrb]
      dsimp only
      rw [ih pos' (item :: accRev)]
      cases Spec.specReadBytesListLoop r (bs.data.toList.drop pos') with
      | none => rfl
      | some q =>
        simp [List.reverse_cons, List.map_append, List.append_assoc]

theorem readBytesList_eq (bs : ByteArray) (pos : Nat) :
    (Core.readBytesList bs pos).map (fun p => (p.1.map (·.data.toList), bs.data.toList.drop p.2)) =
      Spec.specReadBytesList (bs.data.toList.drop pos) := by
  unfold Core.readBytesList Spec.specReadBytesList
  have h16 := readU16BE_eq bs pos
  cases hr : Core.readU16BE bs pos with
  | none =>
    rw [hr] at h16; simp only [Option.map_none] at h16; rw [← h16]; rfl
  | some p =>
    rcases p with ⟨cnt, pos1⟩
    rw [hr] at h16; simp only [Option.map_some] at h16; rw [← h16]
    simpa using readBytesListLoop_eq bs pos1 cnt []

theorem readClassesLoop_eq (bs : ByteArray) (pos rem : Nat) (accRev : List SegClass) :
    (Core.readClassesLoop bs pos rem accRev).map (fun p => (p.1, bs.data.toList.drop p.2)) =
      (Spec.specReadClassesLoop rem (bs.data.toList.drop pos)).map
        (fun p => (accRev.reverse ++ p.1, p.2)) := by
  induction rem generalizing pos accRev with
  | zero =>
    simp [Core.readClassesLoop, Spec.specReadClassesLoop]
  | succ r ih =>
    unfold Core.readClassesLoop Spec.specReadClassesLoop
    have hu8 := readU8_eq bs pos
    cases h1 : Core.readU8 bs pos with
    | none =>
      rw [h1] at hu8; simp only [Option.map_none] at hu8
      cases hd : bs.data.toList.drop pos with
      | nil => rfl
      | cons _ _ => rw [hd] at hu8; simp [Spec.specReadU8] at hu8
    | some p =>
      rcases p with ⟨b, pos'⟩
      rw [h1] at hu8; simp only [Option.map_some] at hu8
      cases hd : bs.data.toList.drop pos with
      | nil => rw [hd] at hu8; simp [Spec.specReadU8] at hu8
      | cons b0 r0 =>
        rw [hd] at hu8; simp only [Spec.specReadU8, Option.some.injEq, Prod.mk.injEq] at hu8
        rcases hu8 with ⟨rfl, hr0⟩
        rw [← hr0]
        dsimp only
        cases SegClass.fromUInt8? b with
        | none => rfl
        | some sc =>
          dsimp only
          rw [ih pos' (sc :: accRev)]
          cases Spec.specReadClassesLoop r (bs.data.toList.drop pos') with
          | none => rfl
          | some q => simp [List.reverse_cons, List.append_assoc]

theorem readClasses_eq (bs : ByteArray) (pos : Nat) :
    (Core.readClasses bs pos).map (fun p => (p.1, bs.data.toList.drop p.2)) =
      Spec.specReadClasses (bs.data.toList.drop pos) := by
  unfold Core.readClasses Spec.specReadClasses
  have h16 := readU16BE_eq bs pos
  cases hr : Core.readU16BE bs pos with
  | none =>
    rw [hr] at h16; simp only [Option.map_none] at h16; rw [← h16]; rfl
  | some p =>
    rcases p with ⟨cnt, pos1⟩
    rw [hr] at h16; simp only [Option.map_some] at h16; rw [← h16]
    dsimp only
    have hpos1 : pos1 ≤ bs.size := by
      unfold Core.readU16BE at hr
      split at hr
      · simp at hr; omega
      · simp at hr
    have hlen_iff : (pos1 + cnt ≤ bs.size) ↔ (cnt ≤ (bs.data.toList.drop pos1).length) := by
      simp only [List.length_drop]
      have : bs.data.toList.length = bs.size := rfl
      omega
    by_cases hle : pos1 + cnt ≤ bs.size
    · have hle' := hlen_iff.mp hle
      simp only [hle, hle', ↓reduceIte]
      simpa using readClassesLoop_eq bs pos1 cnt []
    · have hle' : ¬ cnt ≤ (bs.data.toList.drop pos1).length := fun h => hle (hlen_iff.mpr h)
      simp only [hle, hle', ↓reduceIte, Option.map_none]

private theorem readBytes_pos_le {bs : ByteArray} {pos pos' : Nat} {x : ByteArray}
    (h : Core.readBytes bs pos = some (x, pos')) : pos' ≤ bs.size := by
  unfold Core.readBytes at h
  cases h1 : Core.readU16BE bs pos with
  | none => simp [h1] at h
  | some p =>
    rw [h1] at h; dsimp only at h
    split at h
    · simp at h; omega
    · simp at h

private theorem readBytesListLoop_pos_le {bs : ByteArray} {pos rem pos' : Nat} {acc res : List ByteArray}
    (hpos : pos ≤ bs.size) (h : Core.readBytesListLoop bs pos rem acc = some (res, pos')) : pos' ≤ bs.size := by
  induction rem generalizing pos acc with
  | zero => simp [Core.readBytesListLoop] at h; omega
  | succ r ih =>
    unfold Core.readBytesListLoop at h
    cases h1 : Core.readBytes bs pos with
    | none => simp [h1] at h
    | some p =>
      rw [h1] at h
      exact ih (readBytes_pos_le h1) h

private theorem readBytesList_pos_le {bs : ByteArray} {pos pos' : Nat} {res : List ByteArray}
    (h : Core.readBytesList bs pos = some (res, pos')) : pos' ≤ bs.size := by
  unfold Core.readBytesList at h
  cases h1 : Core.readU16BE bs pos with
  | none => simp [h1] at h
  | some p =>
    rw [h1] at h
    have hp1 : p.2 ≤ bs.size := by
      unfold Core.readU16BE at h1
      split at h1
      · simp only [Option.some.injEq] at h1; rw [← h1]; dsimp; omega
      · simp at h1
    exact readBytesListLoop_pos_le hp1 h

private theorem readClassesLoop_pos_le {bs : ByteArray} {pos rem pos' : Nat} {acc res : List SegClass}
    (hpos : pos ≤ bs.size) (h : Core.readClassesLoop bs pos rem acc = some (res, pos')) : pos' ≤ bs.size := by
  induction rem generalizing pos acc with
  | zero => simp [Core.readClassesLoop] at h; omega
  | succ r ih =>
    unfold Core.readClassesLoop at h
    cases h1 : Core.readU8 bs pos with
    | none => simp [h1] at h
    | some p =>
      rw [h1] at h; dsimp only at h
      cases h2 : SegClass.fromUInt8? p.1 with
      | none => simp [h2] at h
      | some sc =>
        rw [h2] at h; dsimp only at h
        have hp1 : p.2 ≤ bs.size := by
          unfold Core.readU8 at h1
          split at h1
          · simp only [Option.some.injEq] at h1; rw [← h1]; dsimp; omega
          · simp at h1
        exact ih hp1 h

private theorem readClasses_pos_le {bs : ByteArray} {pos pos' : Nat} {res : List SegClass}
    (h : Core.readClasses bs pos = some (res, pos')) : pos' ≤ bs.size := by
  unfold Core.readClasses at h
  cases h1 : Core.readU16BE bs pos with
  | none => simp [h1] at h
  | some p =>
    rw [h1] at h; dsimp only at h
    split at h
    · exact readClassesLoop_pos_le (by omega) h
    · simp at h

private theorem drop_isEmpty_iff_eq_size (bs : ByteArray) (pos : Nat) (h : pos ≤ bs.size) :
    (bs.data.toList.drop pos).isEmpty = (pos == bs.size) := by
  by_cases heq : pos = bs.size
  · subst heq; simp [List.drop_eq_nil_iff]
  · have hlt : pos < bs.size := by omega
    have hdrop := list_drop_cons_u8_w bs.data.toList pos hlt
    rw [hdrop]
    simp [beq_false_of_ne heq]

private theorem byteArray_mk_data_toList (ba : ByteArray) :
    ByteArray.mk ba.data.toList.toArray = ba := by
  cases ba with | mk arr => cases arr with | mk l => rfl

private theorem toByteArrayList_map_toList (xs : List ByteArray) :
    Spec.toByteArrayList (xs.map (·.data.toList)) = xs := by
  induction xs with
  | nil => rfl
  | cons x rest ih =>
    unfold Spec.toByteArrayList at ih ⊢
    simp only [List.map_cons, byteArray_mk_data_toList, ih]

theorem decodeOp01_eq_spec (body : ByteArray) :
    (Core.decodeOp01 body).map (fun p => (p.1.data.toList, p.2)) =
      Spec.specDecodeOp01 (body.data.toList.drop 1) := by
  unfold Core.decodeOp01 Spec.specDecodeOp01
  have hr0 := readBytes_eq body 1
  cases h0 : Core.readBytes body 1 with
  | none => rw [h0] at hr0; simp only [Option.map_none] at hr0; rw [← hr0]; rfl
  | some p0 =>
    rcases p0 with ⟨path, pos1⟩
    rw [h0] at hr0; simp only [Option.map_some] at hr0; rw [← hr0]; dsimp only
    have hr1 := readBytesList_eq body pos1
    cases h1 : Core.readBytesList body pos1 with
    | none => rw [h1] at hr1; simp only [Option.map_none] at hr1; rw [← hr1]; rfl
    | some p1 =>
      rcases p1 with ⟨prot, pos2⟩
      rw [h1] at hr1; simp only [Option.map_some] at hr1; rw [← hr1]; dsimp only
      have hr2 := readBytesList_eq body pos2
      cases h2 : Core.readBytesList body pos2 with
      | none => rw [h2] at hr2; simp only [Option.map_none] at hr2; rw [← hr2]; rfl
      | some p2 =>
        rcases p2 with ⟨safe, pos3⟩
        rw [h2] at hr2; simp only [Option.map_some] at hr2; rw [← hr2]; dsimp only
        have hr3 := readBytesList_eq body pos3
        cases h3 : Core.readBytesList body pos3 with
        | none => rw [h3] at hr3; simp only [Option.map_none] at hr3; rw [← hr3]; rfl
        | some p3 =>
          rcases p3 with ⟨gDeny, pos4⟩
          rw [h3] at hr3; simp only [Option.map_some] at hr3; rw [← hr3]; dsimp only
          have hr4 := readBytesList_eq body pos4
          cases h4 : Core.readBytesList body pos4 with
          | none => rw [h4] at hr4; simp only [Option.map_none] at hr4; rw [← hr4]; rfl
          | some p4 =>
            rcases p4 with ⟨gAllowOv, pos5⟩
            rw [h4] at hr4; simp only [Option.map_some] at hr4; rw [← hr4]; dsimp only
            have hr5 := readBytesList_eq body pos5
            cases h5 : Core.readBytesList body pos5 with
            | none => rw [h5] at hr5; simp only [Option.map_none] at hr5; rw [← hr5]; rfl
            | some p5 =>
              rcases p5 with ⟨allow, pos6⟩
              rw [h5] at hr5; simp only [Option.map_some] at hr5; rw [← hr5]; dsimp only
              have hr6 := readBytesList_eq body pos6
              cases h6 : Core.readBytesList body pos6 with
              | none => rw [h6] at hr6; simp only [Option.map_none] at hr6; rw [← hr6]; rfl
              | some p6 =>
                rcases p6 with ⟨deny, pos7⟩
                rw [h6] at hr6; simp only [Option.map_some] at hr6; rw [← hr6]; dsimp only
                have hle7 := readBytesList_pos_le h6
                rw [drop_isEmpty_iff_eq_size body pos7 hle7]
                cases (pos7 == body.size)
                · rfl
                · simp [toByteArrayList_map_toList]

theorem decodeOp02_eq_spec (body : ByteArray) :
    (Core.decodeOp02 body).map (·.data.toList) =
      Spec.specDecodeOp02 (body.data.toList.drop 1) := by
  unfold Core.decodeOp02 Spec.specDecodeOp02
  have hr0 := readBytes_eq body 1
  cases h0 : Core.readBytes body 1 with
  | none => rw [h0] at hr0; simp only [Option.map_none] at hr0; rw [← hr0]; rfl
  | some p0 =>
    rcases p0 with ⟨cmd, pos1⟩
    rw [h0] at hr0; simp only [Option.map_some] at hr0; rw [← hr0]; dsimp only
    rw [drop_isEmpty_iff_eq_size body pos1 (readBytes_pos_le h0)]
    cases (pos1 == body.size) <;> rfl

theorem decodeOp03_eq_spec (body : ByteArray) :
    (Core.decodeOp03 body).map (fun p => (p.1.data.toList, p.2.1, p.2.2)) =
      Spec.specDecodeOp03 (body.data.toList.drop 1) := by
  unfold Core.decodeOp03 Spec.specDecodeOp03
  have hr0 := readBytes_eq body 1
  cases h0 : Core.readBytes body 1 with
  | none => rw [h0] at hr0; simp only [Option.map_none] at hr0; rw [← hr0]; rfl
  | some p0 =>
    rcases p0 with ⟨cmd, pos1⟩
    rw [h0] at hr0; simp only [Option.map_some] at hr0; rw [← hr0]; dsimp only
    have hr1 := readU8_eq body pos1
    cases h1 : Core.readU8 body pos1 with
    | none => rw [h1] at hr1; simp only [Option.map_none] at hr1; rw [← hr1]; rfl
    | some p1 =>
      rcases p1 with ⟨rh, pos2⟩
      rw [h1] at hr1; simp only [Option.map_some] at hr1; rw [← hr1]; dsimp only
      by_cases hgt : rh > 0x01
      · simp [hgt]
      · simp only [hgt, ↓reduceIte]
        have hr2 := readClasses_eq body pos2
        cases h2 : Core.readClasses body pos2 with
        | none => rw [h2] at hr2; simp only [Option.map_none] at hr2; rw [← hr2]; rfl
        | some p2 =>
          rcases p2 with ⟨cls, pos3⟩
          rw [h2] at hr2; simp only [Option.map_some] at hr2; rw [← hr2]; dsimp only
          rw [drop_isEmpty_iff_eq_size body pos3 (readClasses_pos_le h2)]
          cases (pos3 == body.size) <;> rfl

/-! ### Encode equivalence: Core ByteArray builder ↔ Spec list encoder -/

private theorem ba_push_toList (buf : ByteArray) (b : UInt8) :
    (buf.push b).data.toList = buf.data.toList ++ [b] := by
  change (buf.data.push b).toList = buf.data.toList ++ [b]; simp

private theorem ba_append_toList (a b : ByteArray) :
    (a ++ b).data.toList = a.data.toList ++ b.data.toList := by
  rw [ByteArray.data_append]; simp

theorem pushU16BE_toList (buf : ByteArray) (n : Nat) :
    (Core.pushU16BE buf n).data.toList = buf.data.toList ++ Spec.specEncodeU16BE n := by
  unfold Core.pushU16BE Spec.specEncodeU16BE
  rw [ba_push_toList, ba_push_toList, List.append_assoc]
  rfl

theorem pushBytes_toList (buf bs : ByteArray) :
    (Core.pushBytes buf bs).data.toList = buf.data.toList ++ Spec.specEncodeBytes bs.data.toList := by
  unfold Core.pushBytes Spec.specEncodeBytes
  rw [ba_append_toList, pushU16BE_toList, List.append_assoc]
  rfl

theorem pushTokens_toList (buf : ByteArray) (toks : List ByteArray) :
    (Core.pushTokens buf toks).data.toList =
      buf.data.toList ++ (toks.map (·.data.toList)).flatMap Spec.specEncodeBytes := by
  induction toks generalizing buf with
  | nil => simp [Core.pushTokens]
  | cons t ts ih =>
    simp only [Core.pushTokens, List.map_cons, List.flatMap_cons]
    rw [ih, pushBytes_toList, List.append_assoc]

theorem pushSegs_toList (buf : ByteArray) (segs : List (List ByteArray)) :
    (Core.pushSegs buf segs).data.toList =
      buf.data.toList ++ (segs.map (fun s => s.map (·.data.toList))).flatMap Spec.specEncodeBytesList := by
  induction segs generalizing buf with
  | nil => simp [Core.pushSegs]
  | cons s ss ih =>
    simp only [Core.pushSegs, List.map_cons, List.flatMap_cons, Spec.specEncodeBytesList]
    rw [ih, pushTokens_toList, pushU16BE_toList]
    simp [List.append_assoc]

theorem encodeStatusOnly_toList (st : Status) :
    (Core.encodeStatusOnly st).data.toList = [st.toUInt8] := rfl

theorem encodePathOk_toList (v : Verdict) (canon : ByteArray) :
    (Core.encodePathOk v canon).data.toList = Spec.specEncodePathOk v canon.data.toList := by
  unfold Core.encodePathOk Spec.specEncodePathOk
  rw [pushBytes_toList, ba_push_toList, ba_push_toList]
  have hempty : (ByteArray.emptyWithCapacity (4 + canon.size)).data.toList = [] := rfl
  rw [hempty, List.nil_append]
  rfl

theorem encodeLexErr_toList (code : LexCode) (detail : UInt8) :
    (Core.encodeLexErr code detail).data.toList = Spec.specEncodeLexErr code detail := rfl

theorem encodeLexOk_toList (segs : List (List ByteArray)) :
    (Core.encodeLexOk segs).data.toList =
      Spec.specEncodeLexOk (segs.map (fun s => s.map (·.data.toList))) := by
  unfold Core.encodeLexOk Spec.specEncodeLexOk
  rw [pushSegs_toList, pushU16BE_toList]
  simp

theorem encodeAggOk_toList (av : AggVerdict) :
    (Core.encodeAggOk av).data.toList = Spec.specEncodeAggOk av := rfl

/-! ### Round-trip decode lemmas for L4 theorems on `handleFrame` -/

private theorem shl_or_eq_add (a b : Nat) (k : Nat) (hb : b < 2 ^ k) :
    (a <<< k) ||| b = a * 2 ^ k + b := by
  induction k generalizing b with
  | zero =>
    have hb0 : b = 0 := by simp at hb; omega
    subst hb0; simp
  | succ k ih =>
    have hdiv : ((a <<< (k + 1)) ||| b) / 2 = (a <<< k) ||| (b / 2) := by
      have h1 := Nat.shiftRight_or_distrib (a := a <<< (k + 1)) (b := b) (i := 1)
      simp only [Nat.shiftRight_eq_div_pow, Nat.pow_one] at h1
      rw [h1, Nat.shiftLeft_eq, Nat.pow_succ, ← Nat.mul_assoc, Nat.mul_div_cancel _ (by omega), ← Nat.shiftLeft_eq]
    have hmod : ((a <<< (k + 1)) ||| b) % 2 = b % 2 := by
      have hm := Nat.and_or_distrib_right (x := a <<< (k + 1)) (y := b) (z := 1)
      simp only [Nat.and_one_is_mod] at hm
      rw [hm, Nat.shiftLeft_eq, Nat.pow_succ, ← Nat.mul_assoc, Nat.mul_mod_left]
      simp
    have ih' := ih (b / 2) (by rw [Nat.pow_succ] at hb; omega)
    rw [Nat.pow_succ, ← Nat.mul_assoc]; omega

private theorem specReadU16BE_encodeU16BE (n : Nat) (hn : n < 65536) (rest : List UInt8) :
    Spec.specReadU16BE (Spec.specEncodeU16BE n ++ rest) = some (n, rest) := by
  unfold Spec.specEncodeU16BE Spec.specReadU16BE
  simp only [List.cons_append, List.nil_append, Option.some.injEq, Prod.mk.injEq, and_true]
  have hhi : (((n >>> 8) &&& 0xFF).toUInt8).toNat = n / 256 := by
    have h1 : (n >>> 8) &&& 0xFF = (n / 256) % 256 := by
      rw [Nat.shiftRight_eq_div_pow]
      simpa using Nat.and_two_pow_sub_one_eq_mod (n / 256) 8
    change ((n >>> 8) &&& 0xFF) % 256 = n / 256
    rw [h1]; omega
  have hlo : ((n &&& 0xFF).toUInt8).toNat = n % 256 := by
    have h1 : n &&& 0xFF = n % 256 := by
      simpa using Nat.and_two_pow_sub_one_eq_mod n 8
    change (n &&& 0xFF) % 256 = n % 256
    rw [h1]; omega
  rw [hhi, hlo, shl_or_eq_add (n / 256) (n % 256) 8 (by omega)]
  omega

private theorem specReadBytes_encodeBytes (bs rest : List UInt8) (hlen : bs.length < 65536) :
    Spec.specReadBytes (Spec.specEncodeBytes bs ++ rest) = some (bs, rest) := by
  unfold Spec.specReadBytes Spec.specEncodeBytes
  rw [List.append_assoc, specReadU16BE_encodeU16BE bs.length hlen]
  simp

private theorem specReadBytesListLoop_encode (xs : List (List UInt8)) (rest : List UInt8)
    (hlen : ∀ x ∈ xs, x.length < 65536) :
    Spec.specReadBytesListLoop xs.length (xs.flatMap Spec.specEncodeBytes ++ rest) = some (xs, rest) := by
  induction xs with
  | nil => rfl
  | cons x restXs ih =>
    simp only [List.length_cons, List.flatMap_cons, List.append_assoc]
    unfold Spec.specReadBytesListLoop
    rw [specReadBytes_encodeBytes x _ (hlen x (by simp))]
    dsimp only
    rw [ih (fun y hy => hlen y (by simp [hy]))]

private theorem specReadBytesList_encode (xs : List (List UInt8)) (rest : List UInt8)
    (hcnt : xs.length < 65536) (hlen : ∀ x ∈ xs, x.length < 65536) :
    Spec.specReadBytesList (Spec.specEncodeBytesList xs ++ rest) = some (xs, rest) := by
  unfold Spec.specReadBytesList Spec.specEncodeBytesList
  rw [List.append_assoc, specReadU16BE_encodeU16BE xs.length hcnt]
  exact specReadBytesListLoop_encode xs rest hlen

private theorem segClass_roundtrip (c : SegClass) :
    SegClass.fromUInt8? c.toUInt8 = some c := by
  cases c <;> rfl

private theorem specReadClassesLoop_encode (cls : List SegClass) (rest : List UInt8) :
    Spec.specReadClassesLoop cls.length (cls.map SegClass.toUInt8 ++ rest) = some (cls, rest) := by
  induction cls with
  | nil => rfl
  | cons c cs ih =>
    simp only [List.length_cons, List.map_cons, List.cons_append]
    unfold Spec.specReadClassesLoop
    dsimp only
    rw [segClass_roundtrip c]
    dsimp only
    rw [ih]

theorem specDecodeOp01_encodeOp01Req (path : ByteArray) (pol : Policy)
    (hcaps : Core.execCheckPathCaps path pol = true) :
    Spec.specDecodeOp01 ((Spec.specEncodeOp01Req path.data.toList pol).drop 1) =
      some (path.data.toList, pol) := by
  unfold Core.execCheckPathCaps at hcaps
  simp only [Bool.and_eq_true, List.all_eq_true, maxPathLen, maxTotalGlobs,
             maxSafeEntries, maxGlobLen, maxSafeEntryLen] at hcaps
  rcases hcaps with ⟨⟨⟨⟨⟨⟨⟨⟨hpl, htg⟩, hsl⟩, hprot⟩, hgd⟩, hga⟩, hal⟩, hdn⟩, hsf⟩
  have hpl' : path.size ≤ 4096 := decide_eq_true_eq.mp hpl
  have htg' : pol.protectedRules.length + pol.globalDeny.length + pol.globalAllowOverride.length +
      pol.allow.length + pol.deny.length ≤ 256 := decide_eq_true_eq.mp htg
  have hsl' : pol.safe.length ≤ 32 := decide_eq_true_eq.mp hsl
  unfold Spec.specEncodeOp01Req Spec.specDecodeOp01
  simp only [List.cons_append, List.drop_succ_cons, List.drop_zero, List.append_assoc]
  rw [specReadBytes_encodeBytes path.data.toList _ (by change path.size < 65536; omega)]
  dsimp only
  rw [specReadBytesList_encode _ _ (by simp; omega) (by intro x hx; rcases List.mem_map.mp hx with ⟨g, hg, rfl⟩; have := decide_eq_true_eq.mp (hprot g hg); change g.size < 65536; omega)]
  dsimp only
  rw [specReadBytesList_encode _ _ (by simp; omega) (by intro x hx; rcases List.mem_map.mp hx with ⟨g, hg, rfl⟩; have := decide_eq_true_eq.mp (hsf g hg); change g.size < 65536; omega)]
  dsimp only
  rw [specReadBytesList_encode _ _ (by simp; omega) (by intro x hx; rcases List.mem_map.mp hx with ⟨g, hg, rfl⟩; have := decide_eq_true_eq.mp (hgd g hg); change g.size < 65536; omega)]
  dsimp only
  rw [specReadBytesList_encode _ _ (by simp; omega) (by intro x hx; rcases List.mem_map.mp hx with ⟨g, hg, rfl⟩; have := decide_eq_true_eq.mp (hga g hg); change g.size < 65536; omega)]
  dsimp only
  rw [specReadBytesList_encode _ _ (by simp; omega) (by intro x hx; rcases List.mem_map.mp hx with ⟨g, hg, rfl⟩; have := decide_eq_true_eq.mp (hal g hg); change g.size < 65536; omega)]
  dsimp only
  have hlast := specReadBytesList_encode (pol.deny.map (·.data.toList)) [] (by simp; omega)
    (by intro x hx; rcases List.mem_map.mp hx with ⟨g, hg, rfl⟩; have := decide_eq_true_eq.mp (hdn g hg); change g.size < 65536; omega)
  simp only [List.append_nil] at hlast
  rw [hlast]
  simp [toByteArrayList_map_toList]

theorem decodeOp01_encodeOp01Req (path : ByteArray) (pol : Policy)
    (hcaps : Core.execCheckPathCaps path pol = true) :
    Core.decodeOp01 (ByteArray.mk (Spec.specEncodeOp01Req path.data.toList pol).toArray) =
      some (path, pol) := by
  have h := decodeOp01_eq_spec (ByteArray.mk (Spec.specEncodeOp01Req path.data.toList pol).toArray)
  have hspec := specDecodeOp01_encodeOp01Req path pol hcaps
  have htl : (ByteArray.mk (Spec.specEncodeOp01Req path.data.toList pol).toArray).data.toList =
      Spec.specEncodeOp01Req path.data.toList pol := rfl
  rw [htl, hspec] at h
  cases hd : Core.decodeOp01 (ByteArray.mk (Spec.specEncodeOp01Req path.data.toList pol).toArray) with
  | none => rw [hd] at h; simp at h
  | some res =>
    rw [hd] at h; simp only [Option.map_some, Option.some.injEq, Prod.mk.injEq] at h
    rcases res with ⟨p', pol'⟩
    rcases h with ⟨hp', hpol'⟩
    subst hpol'
    have hp_eq : p' = path := by
      cases p' with | mk a1 => cases path with | mk a2 =>
        cases a1 with | mk l1 => cases a2 with | mk l2 =>
          simp at hp'; subst hp'; rfl
    subst hp_eq; rfl

theorem decodeOp03_encodeOp03Req (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass)
    (hcmd : cmd.size ≤ maxCmdLen) (hcls : cls.length ≤ maxClasses) :
    Core.decodeOp03 (ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray) =
      some (cmd, rawSecretHit, cls) := by
  have h := decodeOp03_eq_spec (ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray)
  have htl : (ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray).data.toList =
      Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls := rfl
  rw [htl] at h
  have hspec : Spec.specDecodeOp03 ((Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).drop 1) =
      some (cmd.data.toList, rawSecretHit, cls) := by
    unfold Spec.specEncodeOp03Req Spec.specDecodeOp03
    simp only [List.cons_append, List.drop_succ_cons, List.drop_zero, List.append_assoc]
    rw [specReadBytes_encodeBytes cmd.data.toList _ (by change cmd.size < 65536; unfold maxCmdLen at hcmd; omega)]
    dsimp only
    simp only [List.nil_append, Spec.specReadU8]
    have hrh : ¬ ((if rawSecretHit = true then (0x01 : UInt8) else 0x00) > 0x01) := by
      cases rawSecretHit <;> decide
    simp only [hrh, ↓reduceIte]
    unfold Spec.specReadClasses
    rw [specReadU16BE_encodeU16BE cls.length (by unfold maxClasses at hcls; omega)]
    dsimp only
    simp only [List.length_map, Nat.le_refl, ↓reduceIte]
    have hcl := specReadClassesLoop_encode cls []
    simp only [List.append_nil] at hcl
    rw [hcl]
    cases rawSecretHit <;> simp
  rw [hspec] at h
  cases hd : Core.decodeOp03 (ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray) with
  | none => rw [hd] at h; simp at h
  | some res =>
    rw [hd] at h; simp only [Option.map_some, Option.some.injEq, Prod.mk.injEq] at h
    rcases res with ⟨c', rh', cls'⟩
    rcases h with ⟨hc', rfl, rfl⟩
    have hc_eq : c' = cmd := by
      cases c' with | mk a1 => cases cmd with | mk a2 =>
        cases a1 with | mk l1 => cases a2 with | mk l2 =>
          simp at hc'; subst hc'; rfl
    subst hc_eq; rfl

end Gate.Proofs
