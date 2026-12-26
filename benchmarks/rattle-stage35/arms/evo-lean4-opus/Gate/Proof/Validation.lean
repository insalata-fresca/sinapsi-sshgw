import Gate.Spec.Model
import Gate.Proof.L3
/-!
# Sanity theorems about the specification itself

They tie computable definitions of the specification to declarative readings of the prose, so that
a reader need not trust the way the definitions compute. No claimed level depends on this file.
-/
set_option linter.unusedSimpArgs false
namespace Gate.Validation
open Gate Spec Proof

/-! ### `scalars` is the inverse of UTF-8 encoding as Lean's own library defines it -/

theorem scalars1 {a : UInt8} (r : Bytes) (h : a.toNat < 0x80) :
    scalars (a :: r) = (scalars r).map (a.toNat :: ·) := by
  rw [scalars.eq_def]; simp only [h, ite_true]

theorem scalars2 {a b : UInt8} (r : Bytes) (v : Nat) (ha : a.toNat / 32 = 6)
    (hb : 0x80 ≤ b.toNat ∧ b.toNat < 0xC0) (hv : v = a.toNat % 32 * 64 + b.toNat % 64)
    (h : 0x80 ≤ v) : scalars (a :: b :: r) = (scalars r).map (v :: ·) := by
  have h1 : ¬ a.toNat < 0x80 := by omega
  subst hv
  rw [scalars.eq_def]
  refine (ite_eq_right h1).trans ((ite_eq_left ha).trans ?_)
  exact ite_eq_left ⟨(isCont_iff b).2 hb, h⟩

theorem scalars3 {a b c : UInt8} (r : Bytes) (v : Nat) (ha : a.toNat / 16 = 14)
    (hb : 0x80 ≤ b.toNat ∧ b.toNat < 0xC0) (hc : 0x80 ≤ c.toNat ∧ c.toNat < 0xC0)
    (hv : v = a.toNat % 16 * 4096 + b.toNat % 64 * 64 + c.toNat % 64)
    (h : 0x800 ≤ v) (hs : ¬(0xD800 ≤ v ∧ v ≤ 0xDFFF)) :
    scalars (a :: b :: c :: r) = (scalars r).map (v :: ·) := by
  have h1 : ¬ a.toNat < 0x80 := by omega
  have h2 : ¬ a.toNat / 32 = 6 := by omega
  subst hv
  rw [scalars.eq_def]
  refine (ite_eq_right h1).trans ((ite_eq_right h2).trans ((ite_eq_left ha).trans ?_))
  exact ite_eq_left ⟨(isCont_iff b).2 hb, (isCont_iff c).2 hc, h, hs⟩

theorem scalars4 {a b c d : UInt8} (r : Bytes) (v : Nat) (ha : a.toNat / 8 = 30)
    (hb : 0x80 ≤ b.toNat ∧ b.toNat < 0xC0) (hc : 0x80 ≤ c.toNat ∧ c.toNat < 0xC0)
    (hd : 0x80 ≤ d.toNat ∧ d.toNat < 0xC0)
    (hv : v = a.toNat % 8 * 262144 + b.toNat % 64 * 4096 + c.toNat % 64 * 64 + d.toNat % 64)
    (h : 0x10000 ≤ v) (hs : v ≤ 0x10FFFF) :
    scalars (a :: b :: c :: d :: r) = (scalars r).map (v :: ·) := by
  have h1 : ¬ a.toNat < 0x80 := by omega
  have h2 : ¬ a.toNat / 32 = 6 := by omega
  have h3 : ¬ a.toNat / 16 = 14 := by omega
  subst hv
  rw [scalars.eq_def]
  refine (ite_eq_right h1).trans ((ite_eq_right h2).trans ((ite_eq_right h3).trans
    ((ite_eq_left ha).trans ?_)))
  exact ite_eq_left ⟨(isCont_iff b).2 hb, (isCont_iff c).2 hc, (isCont_iff d).2 hd, h, hs⟩

theorem ofNat_toNat {n : Nat} (h : n < 256) : (UInt8.ofNat n).toNat = n := by
  simp only [UInt8.toNat_ofNat']; omega

theorem scalars_encode (c : Char) (r : Bytes) :
    scalars (String.utf8EncodeChar c ++ r) = (scalars r).map (c.val.toNat :: ·) := by
  have hv : c.val.toNat < 0xD800 ∨ (0xDFFF < c.val.toNat ∧ c.val.toNat < 0x110000) := c.valid
  unfold String.utf8EncodeChar
  generalize c.val.toNat = v at *
  simp only
  split
  · have h := ofNat_toNat (n := v) (by omega)
    rw [List.cons_append, List.nil_append, scalars1 _ (by omega), h]
  · split
    · apply scalars2 <;> repeat rw [ofNat_toNat (by omega)]
      all_goals omega
    · split
      · apply scalars3 <;> repeat rw [ofNat_toNat (by omega)]
        all_goals omega
      · apply scalars4 <;> repeat rw [ofNat_toNat (by omega)]
        all_goals omega

theorem char_of (v : Nat) (h : v.isValidChar) : ∃ c : Char, c.val.toNat = v :=
  ⟨Char.ofNatAux v h, rfl⟩

theorem byte_eq {n : Nat} {a : UInt8} (h : n = a.toNat) : UInt8.ofNat n = a := by subst h; simp

theorem scalars_decode (s : Bytes) : ∀ cs, scalars s = some cs →
    ∃ ms : List Char, cs = ms.map (·.val.toNat) ∧ s = ms.flatMap String.utf8EncodeChar := by
  fun_induction scalars s
  · intro cs h; simp at h; subst h; exact ⟨[], rfl, rfl⟩
  all_goals first
    | (intro cs h; simp at h; done)
    | skip
  all_goals
    rename_i ih
    intro cs h
    simp only [Option.map_eq_some_iff] at h
    obtain ⟨cs', h1, rfl⟩ := h
    obtain ⟨ms, h2, h3⟩ := ih cs' h1
    simp +zetaDelta only [isCont_iff, low6] at *
  · rename_i a r _ _
    have := toNat_lt a
    obtain ⟨c, hc⟩ := char_of a.toNat (by unfold Nat.isValidChar; omega)
    refine ⟨c :: ms, by simp only [List.map_cons, h2, hc], ?_⟩
    simp only [List.flatMap_cons, String.utf8EncodeChar, hc, ← h3]
    rw [ite_eq_left (by omega), byte_eq rfl]; rfl
  · rename_i a _ _ b r _ _ _
    obtain ⟨c, hc⟩ := char_of (a.toNat % 32 * 64 + b.toNat % 64) (by unfold Nat.isValidChar; omega)
    refine ⟨c :: ms, by simp only [List.map_cons, h2, hc], ?_⟩
    simp only [List.flatMap_cons, String.utf8EncodeChar, hc, ← h3]
    rw [ite_eq_right (by omega), ite_eq_left (by omega), byte_eq (a := a) (by omega),
      byte_eq (a := b) (by omega)]
    rfl
  · rename_i a _ _ b _ c' r _ _ _
    obtain ⟨c, hc⟩ := char_of (a.toNat % 16 * 4096 + b.toNat % 64 * 64 + c'.toNat % 64)
      (by unfold Nat.isValidChar; omega)
    refine ⟨c :: ms, by simp only [List.map_cons, h2, hc], ?_⟩
    simp only [List.flatMap_cons, String.utf8EncodeChar, hc, ← h3]
    rw [ite_eq_right (by omega), ite_eq_right (by omega), ite_eq_left (by omega),
      byte_eq (a := a) (by omega), byte_eq (a := b) (by omega), byte_eq (a := c') (by omega)]
    rfl
  · rename_i a _ _ b _ c' _ d r _ _ _
    obtain ⟨c, hc⟩ := char_of (a.toNat % 8 * 262144 + b.toNat % 64 * 4096 + c'.toNat % 64 * 64
      + d.toNat % 64) (by unfold Nat.isValidChar; omega)
    refine ⟨c :: ms, by simp only [List.map_cons, h2, hc], ?_⟩
    simp only [List.flatMap_cons, String.utf8EncodeChar, hc, ← h3]
    rw [ite_eq_right (by omega), ite_eq_right (by omega), ite_eq_right (by omega),
      byte_eq (a := a) (by omega), byte_eq (a := b) (by omega), byte_eq (a := c') (by omega),
      byte_eq (a := d) (by omega)]
    rfl

/-- `scalars s = some cs` holds exactly when `s` is the UTF-8 encoding of a list of Unicode scalar
values (Lean's `Char`) with the numbers `cs`. -/
theorem scalars_iff_encoding (s : Bytes) (cs : List Nat) : scalars s = some cs ↔
    ∃ ms : List Char, cs = ms.map (·.val.toNat) ∧ s = ms.flatMap String.utf8EncodeChar := by
  refine ⟨scalars_decode s cs, ?_⟩
  rintro ⟨ms, rfl, rfl⟩
  induction ms with
  | nil => rfl
  | cons c ms ih => rw [List.flatMap_cons, scalars_encode, ih]; rfl

/-! ### `matchToks` is concatenation of the token languages -/

inductive Concat : List Tok → List Nat → Prop
  | nil : Concat [] []
  | cons {t ts a b} : inLang t a = true → Concat ts b → Concat (t :: ts) (a ++ b)

theorem matchToks_iff_concat (ts : List Tok) : ∀ k, matchToks ts k = true ↔ Concat ts k := by
  induction ts with
  | nil =>
    intro k
    constructor
    · intro h
      have : k = [] := by simpa [matchToks] using h
      subst this; exact .nil
    · intro h; cases h; rfl
  | cons t ts ih =>
    intro k
    simp only [matchToks, List.any_eq_true, List.mem_range, Bool.and_eq_true]
    constructor
    · rintro ⟨i, _, h1, h2⟩
      have := Concat.cons h1 ((ih _).1 h2)
      rwa [List.take_append_drop] at this
    · intro h
      cases h with
      | @cons _ _ a b h1 h2 =>
        exact ⟨a.length, by simp; omega, by simpa using h1, by simpa using (ih b).2 h2⟩

/-- `MATCH` as step D1 states it: `KEY(s)` is some `x`, or `x` and one `LF`, where `x` is in `L(T)`
or `T = U ++ [LIT(0x2F), DSTAR]` with `U` not empty and `x` is in `L(U)`. -/
theorem glob_iff_concat (g s : Bytes) : glob g s = true ↔
    ∃ x, (key s = x ∨ key s = x ++ [0x0A]) ∧ (Concat (tokenize (key g)) x ∨
      ∃ u, u ≠ [] ∧ tokenize (key g) = u ++ [.lit 0x2F, .dstar] ∧ Concat u x) := by
  have ha : ∀ ts x, accepts ts x = true ↔
      Concat ts x ∨ ∃ u, u ≠ [] ∧ ts = u ++ [.lit 0x2F, .dstar] ∧ Concat u x := by
    intro ts x
    unfold accepts
    rw [Bool.or_eq_true, matchToks_iff_concat]
    refine or_congr Iff.rfl ?_
    constructor
    · intro h
      split at h
      · rename_i u hu
        obtain ⟨h1, h2⟩ := (subtreePrefix_iff _ _).1 hu
        exact ⟨u, h1, h2, (matchToks_iff_concat _ _).1 h⟩
      · simp at h
    · rintro ⟨u, h1, h2, h3⟩
      rw [(subtreePrefix_iff ts u).2 ⟨h1, h2⟩]
      exact (matchToks_iff_concat _ _).2 h3
  simp only [glob, Bool.or_eq_true, Bool.and_eq_true, beq_iff_eq, ha]
  constructor
  · rintro (h | ⟨h1, h⟩)
    · exact ⟨_, .inl rfl, h⟩
    · refine ⟨_, .inr ?_, h⟩
      obtain ⟨hne, hl⟩ := List.getLast?_eq_some_iff.1 h1
      rw [hl]; simp
  · rintro ⟨x, h1 | h1, h⟩
    · exact .inl (h1 ▸ h)
    · refine .inr ⟨by simp [h1], ?_⟩
      rw [h1]; simpa using h

/-! ### The lexer loop always has enough fuel -/

theorem lexStep_advances {c s b s'} (h : lexStep c s b = .ok s') : s.i < s'.i := by
  have hfi : s.fin.i = s.i := by unfold LexState.fin; split <;> rfl
  unfold lexStep at h
  simp only at h
  repeat' split at h
  all_goals first
    | (simp at h; done)
    | skip
  all_goals
    simp only [Except.ok.injEq] at h
    subst h
    first
      | (try simp only [hfi]
         omega)
      | (rename_i hr; have := redir_gt hr; simp only; omega)
      | (rename_i hr
         split at hr
         · have := redir_gt hr; simp only; omega
         · simp at hr)

/-- More iterations than the length of the command change nothing. -/
theorem lexLoop_fuel (c : Bytes) : ∀ (n m : Nat) (s : LexState), c.length ≤ s.i + n →
    lexLoop c (n + m) s = lexLoop c n s
  | 0, 0, _, _ => rfl
  | 0, m + 1, s, h => by
    have : c[s.i]? = none := List.getElem?_eq_none (by omega)
    simp only [Nat.zero_add, lexLoop, this]
  | n + 1, m, s, h => by
    rw [show n + 1 + m = (n + m) + 1 by omega, lexLoop, lexLoop]
    split
    · rfl
    · cases hs : lexStep c s _ with
      | error e => rfl
      | ok s' =>
        have := lexStep_advances hs
        exact lexLoop_fuel c n m s' (by omega)

/-! ### `KEY(c)` is only used on valid UTF-8 -/

theorem scalars_append (x : Bytes) : ∀ cs, scalars x = some cs → ∀ y,
    scalars (x ++ y) = (scalars y).map (cs ++ ·) := by
  intro cs h y
  obtain ⟨ms, rfl, rfl⟩ := (scalars_iff_encoding _ _).1 h
  clear h
  induction ms with
  | nil => simp
  | cons c ms ih =>
    rw [List.flatMap_cons, List.append_assoc, scalars_encode, ih]
    cases scalars y <;> simp

theorem valid_append {x y : Bytes} (hx : ValidUtf8 x) (hy : ValidUtf8 y) : ValidUtf8 (x ++ y) := by
  obtain ⟨cs, hc⟩ := Option.isSome_iff_exists.1 hx
  obtain ⟨ds, hd⟩ := Option.isSome_iff_exists.1 hy
  simp [ValidUtf8, scalars_append x cs hc, hd]

theorem split_cons_ne {b : UInt8} (hb : b ≠ 0x2F) (r : Bytes) :
    split (b :: r) = extend [b] (split r) := by
  rw [split, ite_eq_right hb]
  cases split r <;> rfl

theorem ne_slash {b : UInt8} (h : 0x80 ≤ b.toNat) : b ≠ 0x2F := by
  rintro rfl; exact absurd h (by decide)

theorem valid_extend {w : Bytes} (hw : ValidUtf8 w) {l : List Bytes}
    (h : ∀ f ∈ l, ValidUtf8 f) : ∀ f ∈ extend w l, ValidUtf8 f := by
  cases l with
  | nil => simpa [extend] using hw
  | cons g gs =>
    intro f hf
    simp only [extend, List.mem_cons] at hf
    rcases hf with rfl | hf
    · exact valid_append hw (h g (by simp))
    · exact h f (by simp [hf])

theorem split_valid (p : Bytes) : ValidUtf8 p → ∀ f ∈ split p, ValidUtf8 f := by
  unfold ValidUtf8
  fun_induction scalars p
  · intro _ f hf; simp [split] at hf; subst hf; rfl
  all_goals first
    | (intro h; simp at h; done)
    | skip
  all_goals
    rename_i ih
    intro h
    have ih := ih (by simpa using h)
    simp +zetaDelta only [isCont_iff, low6] at *
  · rename_i a r _ _ _
    by_cases ha : a = 0x2F
    · subst ha; intro f hf
      simp only [split, ite_true, List.mem_cons] at hf
      rcases hf with rfl | hf
      · rfl
      · exact ih f hf
    · rw [split_cons_ne ha]
      refine valid_extend (w := [a]) ?_ ih
      rw [ValidUtf8, scalars1 [] (by omega)]; rfl
  · rename_i a _ _ b r _ _ _ _
    rw [split_cons_ne (ne_slash (b := a) (by omega)), split_cons_ne (ne_slash (b := b) (by omega))]
    have : extend [a] (extend [b] (split r)) = extend [a, b] (split r) := by
      cases split r <;> rfl
    rw [this]
    refine valid_extend ?_ ih
    rw [ValidUtf8, scalars2 [] _ (by omega) (by omega) rfl (by omega)]; rfl
  · rename_i a _ _ b _ c r _ _ _ _
    rw [split_cons_ne (ne_slash (b := a) (by omega)), split_cons_ne (ne_slash (b := b) (by omega)),
      split_cons_ne (ne_slash (b := c) (by omega))]
    have : extend [a] (extend [b] (extend [c] (split r))) = extend [a, b, c] (split r) := by
      cases split r <;> rfl
    rw [this]
    refine valid_extend ?_ ih
    rw [ValidUtf8, scalars3 [] _ (by omega) (by omega) (by omega) rfl (by omega) (by omega)]; rfl
  · rename_i a _ _ b _ c _ d r _ _ _ _
    rw [split_cons_ne (ne_slash (b := a) (by omega)), split_cons_ne (ne_slash (b := b) (by omega)),
      split_cons_ne (ne_slash (b := c) (by omega)), split_cons_ne (ne_slash (b := d) (by omega))]
    have : extend [a] (extend [b] (extend [c] (extend [d] (split r)))) =
        extend [a, b, c, d] (split r) := by
      cases split r <;> rfl
    rw [this]
    refine valid_extend ?_ ih
    rw [ValidUtf8, scalars4 [] _ (by omega) (by omega) (by omega) (by omega) rfl (by omega)
      (by omega)]; rfl

theorem resolve_mem : ∀ (l st st' : List Bytes), resolve st l = some st' →
    ∀ f ∈ st', f ∈ st ∨ f ∈ l
  | [], st, st', h, f, hf => by simp [resolve] at h; subst h; exact .inl hf
  | s :: l, st, st', h, f, hf => by
    rw [resolve] at h
    split at h
    · rcases resolve_mem l _ _ h f hf with h | h <;> simp [h]
    · split at h
      · split at h
        · simp at h
        · rcases resolve_mem l _ _ h f hf with h | h
          · exact .inl ((List.dropLast_sublist _).subset h)
          · simp [h]
      · rcases resolve_mem l _ _ h f hf with h | h
        · simp only [List.mem_append, List.mem_singleton] at h
          rcases h with h | h <;> simp [h]
        · simp [h]

/-- The canonical path of a valid UTF-8 path is valid UTF-8, so `KEY(c)` in `PROT(c)` and in the
rule lists is always the real key. -/
theorem canonical_valid {p : Bytes} (hp : ValidUtf8 p) {st : List Bytes}
    (h : resolve [] (split p) = some st) : ValidUtf8 (joinPath st) := by
  have hv : ∀ f ∈ st, ValidUtf8 f := fun f hf =>
    split_valid p hp f (by simpa using resolve_mem _ _ _ h f hf)
  have hs : ValidUtf8 [0x2F] := by decide
  by_cases hst : st = []
  · subst hst; exact hs
  · rw [joinPath_eq st hst]
    clear h hst
    induction st with
    | nil => rfl
    | cons f st ih =>
      rw [List.flatMap_cons]
      exact valid_append (valid_append hs (hv f (by simp))) (ih fun g hg => hv g (by simp [hg]))

end Gate.Validation
