import Gate.Proof.Text
/-! The bit-set matcher decides `MATCH`; `anyMatch` decides `ANY`; `isProtected` decides `PROT`. -/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate

/-! ### Flood fill by addition -/

/-- Carry into bit `j` of `(r &&& m) + m`. -/
def carryBit (r m : Nat) : Nat → Bool
  | 0 => false
  | j + 1 => m.testBit j && (r.testBit j || carryBit r m j)

theorem carry_eq (r m w : Nat) : ∀ j, j < w →
    BitVec.carry j (BitVec.ofNat w (r &&& m)) (BitVec.ofNat w m) false = carryBit r m j
  | 0, _ => by simp [carryBit]
  | j + 1, h => by
    rw [BitVec.carry_succ, carry_eq r m w j (by omega)]
    have : j < w := by omega
    simp only [BitVec.getLsbD_ofNat, this, decide_true, Bool.true_and, Nat.testBit_and, carryBit]
    cases r.testBit j <;> cases m.testBit j <;> cases carryBit r m j <;> rfl

theorem flood_testBit (r m j : Nat) :
    (Core.flood r m).testBit j = (r.testBit j || carryBit r m j) := by
  have h : ((r &&& m) + m).testBit j =
      ((r &&& m).testBit j ^^ (m.testBit j ^^ carryBit r m j)) := by
    have h1 := BitVec.getLsbD_add (w := j + 1) (i := j) (by omega)
      (BitVec.ofNat (j + 1) (r &&& m)) (BitVec.ofNat (j + 1) m)
    rw [carry_eq r m (j + 1) j (by omega), ← BitVec.ofNat_add] at h1
    simpa only [BitVec.getLsbD_ofNat, Nat.lt_succ_self, decide_true, Bool.true_and] using h1
  simp only [Core.flood, Nat.testBit_or, Nat.testBit_xor, h, Nat.testBit_and]
  cases r.testBit j <;> cases m.testBit j <;> cases carryBit r m j <;> rfl

theorem flood_iff (r m : Nat) : ∀ j, (Core.flood r m).testBit j = true ↔
    ∃ i, i ≤ j ∧ r.testBit i = true ∧ ∀ p, i ≤ p → p < j → m.testBit p = true := by
  intro j
  rw [flood_testBit]
  induction j with
  | zero =>
    simp only [carryBit, Bool.or_false]
    constructor
    · intro h; exact ⟨0, by omega, h, by omega⟩
    · rintro ⟨i, h, hr, _⟩
      have : i = 0 := by omega
      exact this ▸ hr
  | succ j ih =>
    simp only [carryBit, Bool.or_eq_true, Bool.and_eq_true] at ih ⊢
    constructor
    · rintro (h | ⟨hm, h⟩)
      · exact ⟨j + 1, by omega, h, by omega⟩
      · obtain ⟨i, h1, h2, h3⟩ := ih.1 h
        refine ⟨i, by omega, h2, fun p hp hq => ?_⟩
        by_cases hpj : p = j
        · exact hpj ▸ hm
        · exact h3 p hp (by omega)
    · rintro ⟨i, h1, h2, h3⟩
      by_cases hi : i = j + 1
      · exact .inl (hi ▸ h2)
      · exact .inr ⟨h3 j (by omega) (by omega),
          ih.2 ⟨i, by omega, h2, fun p hp hq => h3 p hp (by omega)⟩⟩

/-! ### Position masks -/

theorem buildMasks_testBit (us : List Nat) : ∀ (i : Nat) (m : Std.HashMap Nat Nat) (u j : Nat),
    ((Core.buildMasks i m us).getD u 0).testBit j =
      ((m.getD u 0).testBit j || (decide (i ≤ j) && us[j - i]? == some u)) := by
  induction us with
  | nil => intro i m u j; simp [Core.buildMasks]
  | cons v vs ih =>
    intro i m u j
    rw [Core.buildMasks, ih, Std.HashMap.getD_insert]
    by_cases hij : j = i
    · subst hij
      by_cases huv : v = u
      · subst huv; simp [Nat.testBit_shiftLeft]
      · have : ¬ j + 1 ≤ j := by omega
        simp [huv, this]
    · by_cases hlt : i < j
      · obtain ⟨d, rfl⟩ : ∃ d, j = i + 1 + d := ⟨j - (i + 1), by omega⟩
        have e1 : i + 1 + d - i = d + 1 := by omega
        have e2 : i + 1 + d - (i + 1) = d := by omega
        have e3 : i ≤ i + 1 + d := by omega
        rw [e1, e2]
        by_cases huv : v = u
        · subst huv
          have : Nat.testBit 1 (1 + d) = false := by
            rw [Nat.add_comm, Nat.testBit_add_one]; simp
          simp [Nat.testBit_shiftLeft, Nat.add_assoc, e3, this]
        · simp [huv, Nat.add_assoc]
      · have h1 : ¬ i ≤ j := by omega
        have h2 : ¬ i + 1 ≤ j := by omega
        by_cases huv : v = u
        · subst huv; simp [Nat.testBit_shiftLeft, h1, h2]
        · simp [huv, h1, h2]

/-- `s` is the prepared form of the key `k`. -/
theorem mask_testBit (k : List Nat) (u j : Nat) :
    ((Core.Subject.ofKey k).masks.getD u 0).testBit j = (k[j]? == some u) := by
  simp [Core.Subject.ofKey, buildMasks_testBit]

theorem notUnit_testBit (k : List Nat) (u j : Nat) :
    ((2 ^ k.length - 1) ^^^ (Core.buildMasks 0 ∅ k).getD u 0).testBit j =
      (k[j]?).any (· != u) := by
  rw [Nat.testBit_xor, Nat.testBit_two_pow_sub_one, buildMasks_testBit]
  by_cases h : j < k.length
  · cases hb : k[j] == u <;> simp [h, hb, bne]
  · simp [h, List.getElem?_eq_none (Nat.le_of_not_lt h)]

/-! ### Slices -/

/-- Units `i` to `j - 1`. -/
def slice (k : List Nat) (i j : Nat) : List Nat := (k.drop i).take (j - i)

theorem slice_length {k : List Nat} {i j : Nat} (h2 : j ≤ k.length) :
    (slice k i j).length = j - i := by
  simp [slice]; omega

theorem slice_all {k : List Nat} {i j : Nat} (P : Nat → Bool) (h2 : j ≤ k.length) :
    (slice k i j).all P = true ↔ ∀ p, i ≤ p → p < j → (k[p]?).any P = true := by
  rw [List.all_eq_true]
  constructor
  · intro h p hp hq
    have hl : p < k.length := by omega
    rw [List.getElem?_eq_getElem hl]
    apply h
    rw [slice, List.mem_iff_getElem?]
    refine ⟨p - i, ?_⟩
    rw [List.getElem?_take_of_lt (by omega), List.getElem?_drop,
      show i + (p - i) = p by omega, List.getElem?_eq_getElem hl]
  · intro h x hx
    rw [slice, List.mem_iff_getElem?] at hx
    obtain ⟨q, hq⟩ := hx
    have hlt : q < j - i := by
      have := (List.getElem?_eq_some_iff.1 hq).1
      simp at this; omega
    rw [List.getElem?_take_of_lt hlt, List.getElem?_drop] at hq
    have := h (i + q) (by omega) (by omega)
    simpa [hq] using this

theorem slice_split (k : List Nat) (i j a : Nat) (ha : a ≤ j - i) :
    (slice k i j).take a = slice k i (i + a) ∧ (slice k i j).drop a = slice k (i + a) j := by
  constructor
  · simp only [slice, List.take_take]; congr 1; omega
  · simp only [slice, List.drop_take, List.drop_drop]; congr 1; omega

theorem matchToks_cons {k : List Nat} {i j : Nat} (h : i ≤ j) (hj : j ≤ k.length) (t ts) :
    Spec.matchToks (t :: ts) (slice k i j) = true ↔
      ∃ m, i ≤ m ∧ m ≤ j ∧ Spec.inLang t (slice k i m) = true ∧
        Spec.matchToks ts (slice k m j) = true := by
  simp only [Spec.matchToks, List.any_eq_true, List.mem_range, Bool.and_eq_true, slice_length hj]
  constructor
  · rintro ⟨a, ha, h1, h2⟩
    have := slice_split k i j a (by omega)
    exact ⟨i + a, by omega, by omega, this.1 ▸ h1, this.2 ▸ h2⟩
  · rintro ⟨m, hm1, hm2, h1, h2⟩
    have := slice_split k i j (m - i) (by omega)
    rw [show i + (m - i) = m by omega] at this
    exact ⟨m - i, by omega, this.1 ▸ h1, this.2 ▸ h2⟩

/-! ### One token -/

/-- `r'` holds the positions reached from `r` through one sequence of the token's language. -/
def Steps (k : List Nat) (t : Spec.Tok) (r r' : Nat) : Prop :=
  ∀ j, r'.testBit j = true ↔
    ∃ i, i ≤ j ∧ j ≤ k.length ∧ r.testBit i = true ∧ Spec.inLang t (slice k i j) = true

def Within (k : List Nat) (r : Nat) : Prop := ∀ i, r.testBit i = true → i ≤ k.length

theorem Steps.within {k t r r'} (h : Steps k t r r') : Within k r' := fun j hj =>
  let ⟨_, _, h2, _⟩ := (h j).1 hj; h2

theorem steps_flood {k : List Nat} {t : Spec.Tok} {u r m : Nat} (hr : Within k r)
    (ht : ∀ s, Spec.inLang t s = s.all (· != u))
    (hm : ∀ j, m.testBit j = (k[j]?).any (· != u)) : Steps k t r (Core.flood r m) := by
  intro j
  rw [flood_iff]
  constructor
  · rintro ⟨i, h1, h2, h3⟩
    have hj : j ≤ k.length := by
      by_cases hij : i = j
      · exact hij ▸ hr i h2
      · have := h3 (j - 1) (by omega) (by omega)
        rw [hm] at this
        by_cases hl : j - 1 < k.length
        · omega
        · simp [List.getElem?_eq_none (Nat.le_of_not_lt hl)] at this
    refine ⟨i, h1, hj, h2, ?_⟩
    rw [ht, slice_all _ hj]
    exact fun p hp hq => hm p ▸ h3 p hp hq
  · rintro ⟨i, h1, hj, h2, h3⟩
    rw [ht, slice_all _ hj] at h3
    exact ⟨i, h1, h2, fun p hp hq => (hm p).symm ▸ h3 p hp hq⟩

theorem steps_shift {k : List Nat} {t : Spec.Tok} {P : Nat → Bool} {r m : Nat}
    (ht : ∀ s, Spec.inLang t s = true ↔ s.length = 1 ∧ s.all P = true)
    (hm : ∀ j, m.testBit j = (k[j]?).any P) : Steps k t r ((r &&& m) <<< 1) := by
  intro j
  simp only [Nat.testBit_shiftLeft, Nat.testBit_and, Bool.and_eq_true, decide_eq_true_eq, hm]
  constructor
  · rintro ⟨h1, h2, h3⟩
    have hl : j - 1 < k.length := by
      by_cases hl : j - 1 < k.length
      · exact hl
      · simp [List.getElem?_eq_none (Nat.le_of_not_lt hl)] at h3
    refine ⟨j - 1, by omega, by omega, h2, (ht _).2 ⟨?_, ?_⟩⟩
    · rw [slice_length (by omega)]; omega
    · rw [slice_all _ (by omega)]
      intro p hp hq
      have : p = j - 1 := by omega
      exact this ▸ h3
  · rintro ⟨i, h1, hj, h2, h3⟩
    obtain ⟨h4, h5⟩ := (ht _).1 h3
    rw [slice_length hj] at h4
    have : i = j - 1 := by omega
    subst this
    rw [slice_all _ hj] at h5
    exact ⟨by omega, h2, h5 _ (by omega) (by omega)⟩

theorem lang_lit (u : Nat) (s : List Nat) :
    Spec.inLang (.lit u) s = true ↔ s.length = 1 ∧ s.all (· == u) = true := by
  match s with
  | [] => simp [Spec.inLang]
  | [x] => simp [Spec.inLang]
  | x :: y :: r => simp [Spec.inLang]

theorem lang_qmark (s : List Nat) :
    Spec.inLang .qmark s = true ↔ s.length = 1 ∧ s.all (· != 0x2F) = true := by
  simp [Spec.inLang]

/-! ### The whole glob -/

/-- `r'` holds the positions reached from `r` through the token list. -/
def Runs (k : List Nat) (ts : List Spec.Tok) (r r' : Nat) : Prop :=
  ∀ j, r'.testBit j = true ↔
    ∃ i, i ≤ j ∧ j ≤ k.length ∧ r.testBit i = true ∧ Spec.matchToks ts (slice k i j) = true

theorem runs_nil {k r} (h : Within k r) : Runs k [] r r := by
  intro j
  constructor
  · intro hj
    exact ⟨j, by omega, h j hj, hj, by simp [Spec.matchToks, slice]⟩
  · rintro ⟨i, h1, h2, h3, h4⟩
    have h5 := slice_length (i := i) h2
    simp only [Spec.matchToks, List.isEmpty_iff] at h4
    rw [h4] at h5
    simp at h5
    have : i = j := by omega
    exact this ▸ h3

theorem runs_cons {k t ts r r1 r2} (h1 : Steps k t r r1) (h2 : Runs k ts r1 r2) :
    Runs k (t :: ts) r r2 := by
  intro j
  rw [h2]
  constructor
  · rintro ⟨m, hm1, hm2, hm3, hm4⟩
    obtain ⟨i, hi1, _, hi3, hi4⟩ := (h1 m).1 hm3
    exact ⟨i, by omega, hm2, hi3, (matchToks_cons (by omega) hm2 _ _).2 ⟨m, hi1, hm1, hi4, hm4⟩⟩
  · rintro ⟨i, hi1, hi2, hi3, hi4⟩
    obtain ⟨m, hm1, hm2, hm3, hm4⟩ := (matchToks_cons hi1 hi2 _ _).1 hi4
    exact ⟨m, hm2, hi2, (h1 m).2 ⟨i, hm1, by omega, hi3, hm3⟩, hm4⟩

theorem runs_zero (k ts) : Runs k ts 0 0 := by intro j; simp

theorem steps_star {k r} (h : Within k r) :
    Steps k .star r (Core.flood r (Core.Subject.ofKey k).notSlash) :=
  steps_flood h (fun _ => rfl) (notUnit_testBit k 0x2F)

theorem steps_dstar {k r} (h : Within k r) :
    Steps k .dstar r (Core.flood r (Core.Subject.ofKey k).notLF) :=
  steps_flood h (fun _ => rfl) (notUnit_testBit k 0x0A)

theorem steps_qmark (k r) : Steps k .qmark r ((r &&& (Core.Subject.ofKey k).notSlash) <<< 1) :=
  steps_shift lang_qmark (notUnit_testBit k 0x2F)

theorem steps_lit (k r u) :
    Steps k (.lit u) r ((r &&& (Core.Subject.ofKey k).masks.getD u 0) <<< 1) :=
  steps_shift (lang_lit u) fun j => by
    rw [mask_testBit]; cases k[j]? <;> simp

theorem tokenize_qmark (us : List Nat) :
    Spec.tokenize (0x3F :: us) = .qmark :: Spec.tokenize us := by
  cases us <;> simp [Spec.tokenize]

theorem tokenize_lit {u : Nat} (h1 : ¬ u = 0x2A) (h2 : ¬ u = 0x3F) (us : List Nat) :
    Spec.tokenize (u :: us) = .lit u :: Spec.tokenize us := by
  cases us <;> simp [Spec.tokenize, h1, h2]

theorem runGlob_runs (k : List Nat) (g : List Nat) (r : Nat) (h : Within k r) :
    Runs k (Spec.tokenize g) r (Core.runGlob (Core.Subject.ofKey k) r g) := by
  fun_induction Core.runGlob (Core.Subject.ofKey k) r g
  · exact runs_nil h
  · exact runs_zero _ _
  · simp only [Spec.tokenize]
    exact runs_cons (steps_star h) (runs_nil (steps_star h).within)
  · rename_i ih
    simp only [Spec.tokenize, ite_true]
    exact runs_cons (steps_dstar h) (ih (steps_dstar h).within)
  · rename_i hv ih
    simp only [Spec.tokenize, ite_true, hv, ite_false]
    exact runs_cons (steps_star h) (ih (steps_star h).within)
  · rename_i ih
    rw [tokenize_qmark]
    exact runs_cons (steps_qmark k _) (ih (steps_qmark k _).within)
  · rename_i h1 h2 ih
    rw [tokenize_lit h1 h2]
    exact runs_cons (steps_lit k _ _) (ih (steps_lit k _ _).within)

theorem slice_zero (k : List Nat) (j : Nat) : slice k 0 j = k.take j := by simp [slice]

theorem runs_append {k ts us r r1 r2} (h1 : Runs k ts r r1) (h2 : Runs k us r1 r2) :
    Runs k (ts ++ us) r r2 := by
  have split : ∀ (ts : List Spec.Tok) (i j : Nat), i ≤ j → j ≤ k.length →
      (Spec.matchToks (ts ++ us) (slice k i j) = true ↔ ∃ m, i ≤ m ∧ m ≤ j ∧
        Spec.matchToks ts (slice k i m) = true ∧ Spec.matchToks us (slice k m j) = true) := by
    intro ts
    induction ts with
    | nil =>
      intro i j hi hj
      constructor
      · intro h; exact ⟨i, by omega, hi, by simp [Spec.matchToks, slice], h⟩
      · rintro ⟨m, hm1, hm2, h3, h4⟩
        have h5 := slice_length (i := i) (Nat.le_trans hm2 hj)
        simp only [Spec.matchToks, List.isEmpty_iff] at h3
        rw [h3] at h5
        simp at h5
        have : m = i := by omega
        exact this ▸ h4
    | cons t ts ih =>
      intro i j hi hj
      rw [List.cons_append, matchToks_cons hi hj]
      constructor
      · rintro ⟨m, hm1, hm2, h3, h4⟩
        obtain ⟨n, hn1, hn2, h5, h6⟩ := (ih m j hm2 hj).1 h4
        exact ⟨n, by omega, hn2,
          (matchToks_cons (by omega) (by omega) _ _).2 ⟨m, hm1, hn1, h3, h5⟩, h6⟩
      · rintro ⟨n, hn1, hn2, h3, h4⟩
        obtain ⟨m, hm1, hm2, h5, h6⟩ := (matchToks_cons hn1 (by omega) _ _).1 h3
        exact ⟨m, hm1, by omega, h5, (ih m j (by omega) hj).2 ⟨n, hm2, hn2, h6, h4⟩⟩
  intro j
  rw [h2]
  constructor
  · rintro ⟨m, hm1, hm2, hm3, hm4⟩
    obtain ⟨i, hi1, _, hi3, hi4⟩ := (h1 m).1 hm3
    exact ⟨i, by omega, hm2, hi3, (split ts i j (by omega) hm2).2 ⟨m, hi1, hm1, hi4, hm4⟩⟩
  · rintro ⟨i, hi1, hi2, hi3, hi4⟩
    obtain ⟨m, hm1, hm2, hm3, hm4⟩ := (split ts i j hi1 hi2).1 hi4
    exact ⟨m, hm2, hi2, (h1 m).2 ⟨i, hm1, by omega, hi3, hm3⟩, hm4⟩

theorem runs_start {k ts r} (h : Runs k ts 1 r) {j : Nat} (hj : j ≤ k.length) :
    r.testBit j = Spec.matchToks ts (k.take j) := by
  rw [Bool.eq_iff_iff, h j, ← slice_zero]
  constructor
  · rintro ⟨i, _, _, h3, h4⟩
    cases i with
    | zero => exact h4
    | succ i => simp [Nat.testBit_add_one] at h3
  · intro h; exact ⟨0, by omega, hj, by simp, h⟩

theorem run_from_start (k g : List Nat) (j : Nat) (hj : j ≤ k.length) :
    (Core.runGlob (Core.Subject.ofKey k) 1 g).testBit j =
      Spec.matchToks (Spec.tokenize g) (k.take j) := by
  have h1 : Within k 1 := by
    intro i hi
    cases i with
    | zero => omega
    | succ i => simp [Nat.testBit_add_one] at hi
  rw [Bool.eq_iff_iff, runGlob_runs k g 1 h1 j, ← slice_zero]
  constructor
  · rintro ⟨i, _, _, h3, h4⟩
    cases i with
    | zero => exact h4
    | succ i => simp [Nat.testBit_add_one] at h3
  · intro h; exact ⟨0, by omega, hj, by simp, h⟩

/-! ### The subtree root (step D1) -/

/-- The units of a token. -/
def untok : Spec.Tok → List Nat
  | .dstar => [0x2A, 0x2A] | .star => [0x2A] | .qmark => [0x3F] | .lit u => [u]

theorem untok_tokenize (g : List Nat) : (Spec.tokenize g).flatMap untok = g := by
  fun_induction Spec.tokenize g
  · rfl
  · rename_i u
    by_cases h1 : u = 0x2A
    · simp [h1, untok]
    · by_cases h2 : u = 0x3F <;> simp [h1, h2, untok]
  all_goals simp_all [untok]

theorem tokenize_slash (u r : List Nat) :
    Spec.tokenize (u ++ 0x2F :: r) = Spec.tokenize u ++ .lit 0x2F :: Spec.tokenize r := by
  have h0 : Spec.tokenize (0x2F :: r) = .lit 0x2F :: Spec.tokenize r :=
    tokenize_lit (by decide) (by decide) r
  fun_induction Spec.tokenize u
  · simpa [Spec.tokenize] using h0
  · rename_i u
    simp only [List.cons_append, List.nil_append]
    by_cases h1 : u = 0x2A
    · subst h1; simp [Spec.tokenize, h0]
    · by_cases h2 : u = 0x3F
      · subst h2; rw [tokenize_qmark, h0]; rfl
      · rw [tokenize_lit h1 h2, h0]; simp [h1, h2]
  all_goals simp_all [Spec.tokenize]

theorem subtreePrefix_iff (ts u : List Spec.Tok) : Spec.subtreePrefix ts = some u ↔
    u ≠ [] ∧ ts = u ++ [.lit 0x2F, .dstar] := by
  unfold Spec.subtreePrefix
  constructor
  · intro h
    split at h
    · rename_i hc
      simp only [Option.some.injEq] at h
      refine ⟨?_, ?_⟩
      · intro hu
        have := congrArg List.length (h.trans hu)
        simp at this; omega
      · rw [← h, ← hc.2, List.take_append_drop]
    · simp at h
  · rintro ⟨h1, rfl⟩
    have h2 : 0 < u.length := List.length_pos_iff.2 h1
    simp [h2]

theorem subtreeRoot_some {g u : List Nat} (h : Core.subtreeRoot g = some u) :
    u ≠ [] ∧ g = u ++ [0x2F, 0x2A, 0x2A] := by
  unfold Core.subtreeRoot at h
  split at h
  · rename_i x xs hg
    simp only [Option.some.injEq] at h
    subst h
    refine ⟨by simp, ?_⟩
    rw [← List.reverse_reverse g, hg]; simp
  · simp at h

theorem subtreeRoot_append {u : List Nat} (h : u ≠ []) :
    Core.subtreeRoot (u ++ [0x2F, 0x2A, 0x2A]) = some u := by
  unfold Core.subtreeRoot
  cases hr : u.reverse with
  | nil => exact absurd (by simpa using hr) h
  | cons x xs =>
    simp only [List.reverse_append, hr, List.reverse_cons, List.reverse_nil, List.nil_append,
      List.cons_append]
    rw [← List.reverse_cons, ← hr, List.reverse_reverse]

/-- The core finds the eligible suffix on the units, the specification on the tokens. -/
theorem subtree_eq (g : List Nat) :
    Spec.subtreePrefix (Spec.tokenize g) = (Core.subtreeRoot g).map Spec.tokenize := by
  cases h : Core.subtreeRoot g with
  | some u =>
    obtain ⟨h1, h2⟩ := subtreeRoot_some h
    refine (subtreePrefix_iff _ _).2 ⟨fun h3 => h1 ?_, ?_⟩
    · rw [← untok_tokenize u, h3]; rfl
    · rw [h2, tokenize_slash]; rfl
  | none =>
    cases hs : Spec.subtreePrefix (Spec.tokenize g) with
    | none => rfl
    | some t =>
      obtain ⟨h1, h2⟩ := (subtreePrefix_iff _ _).1 hs
      have h3 : g = t.flatMap untok ++ [0x2F, 0x2A, 0x2A] := by
        rw [← untok_tokenize g, h2]; simp [untok]
      have h4 : t.flatMap untok ≠ [] := by
        cases t with
        | nil => exact absurd rfl h1
        | cons a t => cases a <;> simp [untok]
      rw [h3, subtreeRoot_append h4] at h
      simp at h

theorem within_one (k : List Nat) : Within k 1 := by
  intro i hi
  cases i with
  | zero => omega
  | succ i => simp [Nat.testBit_add_one] at hi

/-- Both acceptance rows: the full token list, and the row in front of a final `/**`. -/
theorem reach_eq (k g : List Nat) (j : Nat) (hj : j ≤ k.length) :
    ((Core.Subject.ofKey k).reach g).testBit j = Spec.accepts (Spec.tokenize g) (k.take j) := by
  unfold Core.Subject.reach Spec.accepts
  rw [subtree_eq]
  cases h : Core.subtreeRoot g with
  | none => simp [run_from_start k g j hj]
  | some u =>
    obtain ⟨_, h2⟩ := subtreeRoot_some h
    have r1 := runGlob_runs k u 1 (within_one k)
    have w1 : Within k (Core.runGlob (Core.Subject.ofKey k) 1 u) := fun i hi =>
      let ⟨_, _, h3, _⟩ := (r1 i).1 hi; h3
    have r2 := runs_append r1 (runGlob_runs k [0x2F, 0x2A, 0x2A] _ w1)
    have ht : Spec.tokenize g = Spec.tokenize u ++ Spec.tokenize [0x2F, 0x2A, 0x2A] := by
      rw [h2, tokenize_slash]; rfl
    rw [← ht] at r2
    simp only [Option.map_some, Nat.testBit_or, run_from_start k u j hj,
      runs_start r2 hj]
    exact Bool.or_comm _ _

theorem endLF_eq (k : List Nat) :
    (Core.Subject.ofKey k).endLF = (k.getLast? == some 0x0A) := by
  simp only [Core.Subject.ofKey, buildMasks_testBit, List.getLast?_eq_getElem?]
  cases k <;> simp

theorem matches_eq (g s : Bytes) :
    (Core.Subject.ofKey (Spec.key s)).matches (Spec.key g) = Spec.glob g s := by
  have hl : (Core.Subject.ofKey (Spec.key s)).len = (Spec.key s).length := rfl
  simp only [Core.Subject.matches, Spec.glob, endLF_eq, hl]
  rw [reach_eq _ _ _ (Nat.le_refl _), reach_eq _ _ _ (Nat.sub_le _ _),
    List.take_length, List.dropLast_eq_take]

/-- `ANY`, for globs that are valid UTF-8. -/
theorem anyMatch_eq (l : List Bytes) (h : ∀ g ∈ l, Spec.ValidUtf8 g) (s : Bytes) :
    Core.anyMatch l (Core.Subject.ofKey (Spec.key s)) = Spec.any l s := by
  unfold Core.anyMatch Spec.any
  rw [Bool.eq_iff_iff, List.any_eq_true, List.any_eq_true]
  constructor
  · rintro ⟨g, hg, h1⟩
    rw [keyOf_eq, ite_eq_left (h g hg)] at h1
    exact ⟨g, hg, (matches_eq g s).symm.trans h1⟩
  · rintro ⟨g, hg, h1⟩
    refine ⟨g, hg, ?_⟩
    rw [keyOf_eq, ite_eq_left (h g hg)]
    exact (matches_eq g s).trans h1

/-- `PROT` -/
theorem isProtected_eq (pol : Policy) (h : ∀ g ∈ pol.prot, Spec.ValidUtf8 g) (s : Bytes) :
    Core.isProtected pol (Spec.key s) (Core.Subject.ofKey (Spec.key s)) = Spec.PROT pol s := by
  unfold Core.isProtected Spec.PROT
  rw [anyMatch_eq _ h, Bool.and_comm]
  congr 3; funext e
  rw [Bool.eq_iff_iff, beq_iff_eq, beq_iff_eq]; exact eq_comm

end Gate.Proof
