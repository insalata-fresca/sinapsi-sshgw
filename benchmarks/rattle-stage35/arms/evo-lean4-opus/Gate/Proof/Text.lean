import Gate.Core
import Gate.Spec.Base
/-! Core text helpers agree with section 3: UTF-8, `LOWER`, `KEY`, blank. -/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate

theorem toNat_lt (b : UInt8) : b.toNat < 256 := b.toNat_lt

theorem isTail_iff (b : UInt8) : Core.isTail b = true ↔ 0x80 ≤ b.toNat ∧ b.toNat < 0xC0 := by
  simp only [Core.isTail, UInt8.le_iff_toNat_le, Bool.and_eq_true, decide_eq_true_eq]
  simp; omega

theorem isCont_iff (b : UInt8) : Spec.isCont b = true ↔ 0x80 ≤ b.toNat ∧ b.toNat < 0xC0 := by
  have := toNat_lt b
  simp only [Spec.isCont, beq_iff_eq]; omega

theorem ne_iff (a b : UInt8) : (a != b) = true ↔ a.toNat ≠ b.toNat := by
  simp [UInt8.toNat_inj]

theorem map_cons_go (acc : List Nat) (v : Nat) (o : Option (List Nat)) :
    o.map ((v :: acc).reverse ++ ·) = (o.map (v :: ·)).map (acc.reverse ++ ·) := by
  cases o <;> simp

theorem go_step {r : Bytes} {v w : Nat} {acc : List Nat}
    (ih : ∀ acc, Core.decodeGo acc r = (Spec.scalars r).map (acc.reverse ++ ·)) (h : v = w) :
    Core.decodeGo (v :: acc) r =
      ((Spec.scalars r).map (w :: ·)).map (acc.reverse ++ ·) := by
  rw [ih, h, map_cons_go]

theorem decodeGo_eq (s : Bytes) (acc : List Nat) :
    Core.decodeGo acc s = (Spec.scalars s).map (acc.reverse ++ ·) := by
  fun_induction Spec.scalars s generalizing acc
  all_goals
    try simp +zetaDelta only [isCont_iff, Spec.low6, Nat.not_lt] at *
    unfold Core.decodeGo
    try simp only [UInt8.lt_iff_toNat_lt, UInt8.le_iff_toNat_le, isTail_iff, ne_iff,
      Bool.and_eq_true, Bool.or_eq_true, decide_eq_true_eq, UInt8.toNat_ofNat, Nat.reduceMod,
      Nat.reducePow]
  all_goals first
    | rfl
    | skip
  all_goals (repeat' split)
  all_goals first
    | rfl
    | (exfalso; omega)
    | skip
  all_goals first
    | exact go_step (by assumption) (by omega)
    | (simp; done)

theorem decode_eq (s : Bytes) : Core.decode s = Spec.scalars s := by
  rw [Core.decode, decodeGo_eq]; simp

/-! ### `LOWER` -/

/-- Linear check that the first column is strictly ascending, above `lo`. -/
def ascending (lo : Nat) : List (Nat × Nat) → Bool
  | [] => true
  | r :: rs => Nat.blt lo r.1 && ascending r.1 rs

theorem ascending_pairwise : ∀ (l : List (Nat × Nat)) (lo : Nat), ascending lo l = true →
    (∀ r ∈ l, lo < r.1) ∧ l.Pairwise (fun a b => a.1 < b.1)
  | [], _, _ => by simp
  | r :: rs, lo, h => by
    simp only [ascending, Bool.and_eq_true, Nat.blt_eq] at h
    obtain ⟨h1, h2⟩ := ascending_pairwise rs r.1 h.2
    refine ⟨?_, List.pairwise_cons.2 ⟨h1, h2⟩⟩
    intro x hx
    rcases List.mem_cons.1 hx with rfl | hx
    · exact h.1
    · exact Nat.lt_trans h.1 (h1 x hx)

theorem table_sorted : lowerTable.Pairwise (fun a b => a.1 < b.1) :=
  (ascending_pairwise lowerTable 0 (by decide +kernel)).2

theorem table_excludes :
    ∀ row ∈ lowerTable, row.1 ≠ 0x130 ∧ ¬(0xD800 ≤ row.1 ∧ row.1 ≤ 0xDFFF) := by
  decide +kernel

theorem lower_eq (u : Nat) : Core.lower u = Spec.lower u := by
  have hd : lowerTable.Pairwise (fun a b => (a.1 == b.1) = false) :=
    table_sorted.imp (by intro a b h; simp; omega)
  unfold Core.lower Core.lowerMap Spec.lower
  cases hf : lowerTable.find? (fun row => row.1 == u) with
  | none =>
    have : (lowerTable.map Prod.fst).contains u = false := by
      simp only [List.find?_eq_none] at hf
      simp only [List.contains_eq_mem, decide_eq_false_iff_not, List.mem_map, not_exists, not_and]
      intro r hr he; exact hf r hr (by simp [he])
    rw [Std.HashMap.getD_ofList_of_contains_eq_false this]
    simp
  | some row =>
    have hm := List.mem_of_find?_eq_some hf
    have hk := List.find?_some hf
    have := table_excludes row hm
    simp only [beq_iff_eq] at hk
    rw [Std.HashMap.getD_ofList_of_mem (k := row.1) (v := row.2) (by simp [hk]) hd hm]
    subst hk
    simp [this]

theorem lower_surrogate {u : Nat} (h : 0xD800 ≤ u ∧ u ≤ 0xDFFF) : Spec.lower u = u := by
  unfold Spec.lower; simp [h]

/-! ### `KEY` -/

theorem scalars_bound (s : Bytes) : ∀ cs, Spec.scalars s = some cs → ∀ c ∈ cs, c ≤ 0x10FFFF := by
  fun_induction Spec.scalars s
  all_goals first
    | (simp; done)
    | skip
  all_goals
    rename_i ih
    intro cs h c hc
    simp only [Option.map_eq_some_iff] at h
    obtain ⟨cs', h1, rfl⟩ := h
    rcases List.mem_cons.1 hc with rfl | h2
    · simp +zetaDelta only [isCont_iff, Spec.low6] at *; omega
    · exact ih _ h1 _ h2

theorem foldUnits_eq (cs acc : List Nat) (h : ∀ c ∈ cs, c ≤ 0x10FFFF) :
    Core.foldUnits acc cs = ((cs.flatMap Spec.units1).map Spec.lower).reverse ++ acc := by
  induction cs generalizing acc with
  | nil => simp [Core.foldUnits]
  | cons c cs ih =>
    have hc := h c (by simp)
    have ih := fun acc => ih acc (fun c hc => h c (by simp [hc]))
    unfold Core.foldUnits
    split
    · have : c ≤ 0xFFFF := by omega
      simp [ih, Spec.units1, this, lower_eq]
    · have : ¬ c ≤ 0xFFFF := by omega
      simp only [ih, Spec.units1, this, ite_false, List.flatMap_cons, List.map_append, List.map_cons,
        List.map_nil, List.reverse_append, List.reverse_cons, List.reverse_nil, List.nil_append,
        List.append_assoc, List.cons_append]
      rw [lower_surrogate (by omega), lower_surrogate (by omega)]
      have e1 : 0xDC00 + (c - 0x10000) % 1024 = 0xDC00 + c % 1024 := by omega
      have e2 : 0xD800 + (c - 0x10000) / 1024 = 0xD7C0 + c / 1024 := by omega
      rw [e1, e2]

/-- The executable key is `some KEY(s)` exactly on valid UTF-8. -/
theorem keyOf_eq (s : Bytes) :
    Core.keyOf s = if Spec.ValidUtf8 s then some (Spec.key s) else none := by
  unfold Core.keyOf
  rw [decode_eq]
  cases h : Spec.scalars s with
  | none => simp [Spec.ValidUtf8, h]
  | some cs => simp [Spec.ValidUtf8, Spec.key, h, foldUnits_eq cs [] (scalars_bound s cs h)]

theorem keyOf_getD (s : Bytes) : (Core.keyOf s).getD [] = Spec.key s := by
  rw [keyOf_eq]; split
  · rfl
  · rename_i h
    simp only [Spec.ValidUtf8, Option.not_isSome_iff_eq_none] at h
    simp [Spec.key, h]

theorem isBlank_eq (cs : List Nat) : Core.isBlank cs = cs.all Spec.isBlankScalar := by
  unfold Core.isBlank
  congr 1; funext c
  rw [Bool.eq_iff_iff]
  simp only [Spec.isBlankScalar]
  split
  · simp; omega
  · simp; omega

end Gate.Proof
