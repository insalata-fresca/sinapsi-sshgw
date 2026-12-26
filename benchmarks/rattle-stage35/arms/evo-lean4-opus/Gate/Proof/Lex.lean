import Gate.Core
import Gate.Spec.Base
/-! The executable lexer computes `LEX` of section 6.1. -/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate

/-! ### Redirections -/

theorem drop_skip (p : UInt8 → Bool) (l : Bytes) :
    l.drop (l.takeWhile p).length = l.dropWhile p := by
  induction l with
  | nil => rfl
  | cons a l ih =>
    by_cases h : p a <;> simp [List.takeWhile_cons, List.dropWhile_cons, h, ih]

theorem drop_spec_skip (c : Bytes) (p : UInt8 → Bool) (j : Nat) :
    c.drop (Spec.skip c p j) = (c.drop j).dropWhile p := by
  rw [Spec.skip, ← List.drop_drop, drop_skip]

theorem bound_eq_spec (c : Bytes) (j : Nat) :
    Core.bound (c.drop j) = if Spec.bound c j then some (c.drop j) else none := by
  unfold Spec.bound
  rw [show c[j]? = (c.drop j)[0]? by simp]
  cases h : c.drop j with
  | nil => simp [Core.bound]
  | cons b r => simp [Core.bound, Core.isSpTab, Spec.isSpTab]

theorem redirFile_eq (c : Bytes) (i : Nat) :
    Core.redirFile (c.drop i) =
      (let i := Spec.skip c Spec.isSpTab i
       if (c.drop i).take 9 = [0x2F, 0x64, 0x65, 0x76, 0x2F, 0x6E, 0x75, 0x6C, 0x6C] ∧
          Spec.bound c (i + 9) then some (i + 9) else none).map (c.drop ·) := by
  have h1 : (c.drop i).dropWhile Core.isSpTab = c.drop (Spec.skip c Spec.isSpTab i) :=
    (drop_spec_skip c Spec.isSpTab i).symm
  simp only [Core.redirFile, h1, Core.devNull]
  rw [List.drop_drop, bound_eq_spec]
  by_cases h2 : (c.drop (Spec.skip c Spec.isSpTab i)).take 9 =
      [0x2F, 0x64, 0x65, 0x76, 0x2F, 0x6E, 0x75, 0x6C, 0x6C]
  · simp only [h2, true_and, ite_true]; split <;> simp
  · simp [h2]

theorem redir_eq (c : Bytes) (s : Nat) (a : Bool) :
    Core.redir a (c.drop (s + 1)) = (Spec.redir c s a).map (c.drop ·) := by
  unfold Spec.redir
  have h0 : c[s + 1]? = (c.drop (s + 1))[0]? := by simp
  have hd : ∀ b r, c.drop (s + 1) = b :: r → r = c.drop (s + 1 + 1) := by
    intro b r h; rw [← List.drop_drop, h]; rfl
  simp only [h0]
  cases h : c.drop (s + 1) with
  | nil =>
    have hr := redirFile_eq c (s + 1)
    rw [h] at hr
    simp only [List.getElem?_nil, reduceCtorEq, ite_false]
    rw [← hr]
    simp [Core.redir, Core.redirFile, Core.devNull]
  | cons b r =>
    have hr := hd b r h
    simp only [List.getElem?_cons_zero, Option.some.injEq, Core.redir]
    by_cases h1 : b = 0x26
    · simp only [h1, ite_true]
      cases a with
      | false => simp
      | true =>
        simp only [ite_true]
        rw [hr]
        have h2 : (c.drop (s + 1 + 1)).dropWhile Core.isDigit =
            c.drop (Spec.skip c Spec.isDigit (s + 1 + 1)) :=
          (drop_spec_skip c Spec.isDigit _).symm
        cases h3 : c.drop (s + 1 + 1) with
        | nil => simp [Spec.skip, h3]
        | cons d r' =>
          by_cases h4 : Core.isDigit d = true
          · have h5 : Spec.skip c Spec.isDigit (s + 1 + 1) > s + 1 + 1 := by
              have : Spec.isDigit d = true := h4
              simp [Spec.skip, h3, List.takeWhile_cons, this]
            have h6 : r'.dropWhile Core.isDigit =
                c.drop (Spec.skip c Spec.isDigit (s + 1 + 1)) := by
              rw [← h2, h3, List.dropWhile_cons, h4]; rfl
            simp only [h4, ite_true, h6, bound_eq_spec, h5, true_and]
            split <;> simp
          · have h5 : ¬ Spec.skip c Spec.isDigit (s + 1 + 1) > s + 1 + 1 := by
              have : ¬ Spec.isDigit d = true := h4
              simp [Spec.skip, h3, List.takeWhile_cons, this]
            simp [h4, h5]
    · simp only [h1, ite_false]
      by_cases h2 : b = 0x3E
      · simp only [h2, ite_true, hr, redirFile_eq]
      · simp only [h2, ite_false, ← h, redirFile_eq]

theorem skip_ge (c : Bytes) (p : UInt8 → Bool) (j : Nat) : j ≤ Spec.skip c p j := by
  simp [Spec.skip]

theorem redir_gt {c : Bytes} {s j : Nat} {a : Bool} (h : Spec.redir c s a = some j) : s < j := by
  unfold Spec.redir at h
  simp only at h
  have h1 := skip_ge c Spec.isDigit (s + 1 + 1)
  have h2 := skip_ge c Spec.isSpTab (s + 1 + 1)
  have h3 := skip_ge c Spec.isSpTab (s + 1)
  split at h
  · split at h
    · split at h
      · simp at h; omega
      · simp at h
    · simp at h
  · split at h
    · split at h <;> simp at h <;> omega
    · split at h <;> simp at h <;> omega

/-! ### Simulation -/

/-- The error or value as the core reports it. -/
def wire : Except Spec.LexErr (List (List Bytes)) → Core.LexResult
  | .error e => .error e.wire
  | .ok s => .ok s

/-- The core registers for a specification state (all lists reversed). -/
structure Rel (s : Spec.LexState) (t : Core.St) : Prop where
  segs : t.segs = s.segs.reverse
  seg : t.seg = s.seg.reverse
  tok : t.tok = s.tok.reverse
  inTok : t.inTok = s.inTok
  quoted : t.quoted = s.quoted
  expand : t.expand = s.expand

theorem Rel.fin {s t} (h : Rel s t) : Rel s.fin t.fin := by
  obtain ⟨h1, h2, h3, h4, h5, h6⟩ := h
  unfold Spec.LexState.fin Core.St.fin
  rw [h4]
  split <;> constructor <;> simp_all

theorem finish_eq {s t} (h : Rel s t) (hq : s.q = none) :
    Core.finish t = wire (Spec.lexEnd s) := by
  have hf := h.fin
  obtain ⟨h1, h2, h3, h4, h5, h6⟩ := hf
  unfold Core.finish Spec.lexEnd
  simp only [hq, ne_eq, not_true_eq_false, ite_false]
  rw [h1, h2, h6]
  generalize s.fin = u
  rcases hs : u.seg.reverse with _ | ⟨x, xs⟩
  · have hs' : u.seg = [] := by simpa using hs
    rcases hg : u.segs.reverse with _ | ⟨y, ys⟩
    · have hg' : u.segs = [] := by simpa using hg
      cases he : u.expand <;> simp [hs', hg', wire, Spec.LexErr.wire]
    · have hg' : u.segs ≠ [] := by intro h; simp [h] at hg
      simp [hs', hg', wire, Spec.LexErr.wire]
  · have hs' : u.seg ≠ [] := by intro h; simp [h] at hs
    have hx : (x :: xs).reverse = u.seg := by rw [← hs, List.reverse_reverse]
    cases he : u.expand
    · simp only [hs', false_and, ite_false, wire]
      simp only [List.isEmpty_cons, Bool.false_eq_true, ite_false, hx, List.reverse_cons,
        List.reverse_reverse]
    · simp [hs', wire, Spec.LexErr.wire]

/-- What the core computes from a state, by quoting mode. -/
def coreRun (q : Option UInt8) (t : Core.St) (r : Bytes) : Core.LexResult :=
  match q with
  | none => Core.lexPlain t r
  | some q => if q = 0x27 then Core.lexSingle t r else Core.lexDouble t r

/-- The state invariant of the simulation. -/
structure Inv (c : Bytes) (s : Spec.LexState) (t : Core.St) : Prop where
  rel : Rel s t
  mode : s.q = none ∨ s.q = some 0x27 ∨ s.q = some 0x22
  inQuote : s.q ≠ none → s.inTok = true
  prev : s.q = none → s.inTok = true → c[s.i - 1]? = some t.prev

theorem coreRun_nil {c s t} (h : Inv c s t) :
    coreRun s.q t [] = wire (Spec.lexEnd s) := by
  rcases h.mode with hq | hq | hq
  · rw [← finish_eq h.rel hq]
    simp only [coreRun, hq]; rw [Core.lexPlain]
  · simp only [coreRun, hq, Spec.lexEnd]; rw [Core.lexSingle]; simp [wire, Spec.LexErr.wire]
  · simp only [coreRun, hq, Spec.lexEnd]; rw [Core.lexDouble]; simp [wire, Spec.LexErr.wire]

theorem isForbidden_eq (b : UInt8) : Core.isForbidden b = Spec.isLexControlChar b := by
  rw [Bool.eq_iff_iff]
  unfold Core.isForbidden Spec.isLexControlChar
  split <;> rename_i h <;>
    simp only [UInt8.lt_iff_toNat_lt, UInt8.le_iff_toNat_le, Bool.or_eq_true, Bool.and_eq_true,
      Bool.not_eq_true', Bool.or_eq_false_iff, beq_eq_false_iff_ne, beq_iff_eq, decide_eq_true_eq,
      ne_eq, ← UInt8.toNat_inj, UInt8.toNat_ofNat, Nat.reduceMod, Nat.reducePow] at h ⊢ <;>
    omega

/-- The core after one step, expressed through the specification's step. -/
def StepOk (c : Bytes) (s : Spec.LexState) (t : Core.St) (b : UInt8) (r : Bytes) : Prop :=
  match Spec.lexStep c s b with
  | .error e => coreRun s.q t (b :: r) = .error e.wire
  | .ok s' => s.i < s'.i ∧ ∃ t', Inv c s' t' ∧
      coreRun s.q t (b :: r) = coreRun s'.q t' (c.drop s'.i)

theorem step_single {c s t b r} (h : Inv c s t) (hq : s.q = some 0x27)
    (hc : c.drop s.i = b :: r) (h0 : ¬ Spec.isLexControlChar b = true) : StepOk c s t b r := by
  have h0' : ¬ Core.isForbidden b = true := by rwa [isForbidden_eq]
  have hb : c[s.i]? = some b := by
    rw [show c[s.i]? = (c.drop s.i)[0]? by simp, hc]; rfl
  have hr : r = c.drop (s.i + 1) := by rw [← List.drop_drop, hc]; rfl
  obtain ⟨⟨h1, h2, h3, h4, h5, h6⟩, _, hin, _⟩ := h
  have hin := hin (by simp [hq])
  unfold StepOk Spec.lexStep
  simp only [hq, coreRun, h0]
  rw [Core.lexSingle]
  simp only [h0', ite_false, Bool.false_eq_true]
  by_cases hbq : b = 0x27
  · simp only [hbq]
    refine ⟨by simp, { t with prev := 0x27 }, ⟨⟨h1, h2, h3, h4, h5, h6⟩, .inl rfl, by simp, ?_⟩, ?_⟩
    · intro _ _; simpa [hbq] using hb
    · simp [hr]
  · simp only [hbq]
    refine ⟨by simp, { t with tok := b :: t.tok },
      ⟨⟨h1, h2, by simp [h3], by simp [h4, hin], h5, h6⟩, by simp [hq], by simp, by simp [hq]⟩, ?_⟩
    simp [hr, hq]

theorem step_double {c s t b r} (h : Inv c s t) (hq : s.q = some 0x22)
    (hc : c.drop s.i = b :: r) (h0 : ¬ Spec.isLexControlChar b = true) : StepOk c s t b r := by
  have h0' : ¬ Core.isForbidden b = true := by rwa [isForbidden_eq]
  have hb : c[s.i]? = some b := by
    rw [show c[s.i]? = (c.drop s.i)[0]? by simp, hc]; rfl
  have hr : r = c.drop (s.i + 1) := by rw [← List.drop_drop, hc]; rfl
  have hn : c[s.i + 1]? = r[0]? := by rw [hr]; simp
  obtain ⟨⟨h1, h2, h3, h4, h5, h6⟩, _, hin, _⟩ := h
  have hin := hin (by simp [hq])
  have push : ∀ i, Inv c { s with tok := s.tok ++ [b], inTok := true, q := some 0x22, i := i }
      { t with tok := b :: t.tok } := fun i =>
    ⟨⟨h1, h2, by simp [h3], by simp [h4, hin], h5, h6⟩, by simp, by simp, by simp⟩
  unfold StepOk Spec.lexStep
  simp only [hq, coreRun, hn]
  rw [Core.lexDouble.eq_def]
  simp only [h0, h0', ite_false, Bool.false_eq_true]
  by_cases hbq : b = 0x22
  · subst hbq
    refine ⟨by simp, { t with prev := 0x22 }, ⟨⟨h1, h2, h3, h4, h5, h6⟩, .inl rfl, by simp, ?_⟩, ?_⟩
    · intro _ _; simpa using hb
    · simp [hr]
  · by_cases hbs : b = 0x5C
    · subst hbs
      cases r with
      | nil =>
        refine ⟨by simp, _, push _, ?_⟩
        simp [← hr, hq]
      | cons e r' =>
        have hr' : r' = c.drop (s.i + 1 + 1) := by rw [← List.drop_drop, ← hr]; rfl
        by_cases he : e = 0x22
        · subst he; simp [Spec.LexErr.wire]
        · by_cases he2 : e = 0x5C
          · subst he2
            refine ⟨by simp; omega, _, push _, ?_⟩
            simp [← hr', hq]
          · simp only [he, he2, List.getElem?_cons_zero, Option.some.injEq, and_false, ite_false]
            refine ⟨by simp, _, push _, ?_⟩
            simp [← hr, hq, he, he2]
    · by_cases hx : b = 0x24 ∨ b = 0x60
      · rcases hx with rfl | rfl <;> simp [Spec.LexErr.wire]
      · have hx' : ¬ ((b = 0x24 || b = 0x60) = true) := by simpa using hx
        simp only [hbq, hbs, hx, hx', and_false, false_and, ite_false]
        refine ⟨by simp, _, push _, ?_⟩
        simp [← hr, hq]

theorem step_plain {c s t b r} (h : Inv c s t) (hq : s.q = none)
    (hc : c.drop s.i = b :: r) (h0 : ¬ Spec.isLexControlChar b = true) : StepOk c s t b r := by
  have h0' : ¬ Core.isForbidden b = true := by rwa [isForbidden_eq]
  have hb : c[s.i]? = some b := by
    rw [show c[s.i]? = (c.drop s.i)[0]? by simp, hc]; rfl
  have hr : r = c.drop (s.i + 1) := by rw [← List.drop_drop, hc]; rfl
  have hn : c[s.i + 1]? = r[0]? := by rw [hr]; simp
  have hrel := h.rel
  have hf := h.rel.fin
  obtain ⟨⟨h1, h2, h3, h4, h5, h6⟩, _, _, hprev⟩ := h
  have hprev := hprev hq
  have hfq : s.fin.q = none := by unfold Spec.LexState.fin; split <;> simp [hq]
  have hfi : s.fin.inTok = false := by unfold Spec.LexState.fin; split <;> simp_all
  have hfx : s.fin.i = s.i := by unfold Spec.LexState.fin; split <;> rfl
  unfold StepOk Spec.lexStep
  simp only [hq, coreRun, hn]
  rw [Core.lexPlain.eq_def]
  simp only [h0, h0', ite_false, Bool.false_eq_true]
  by_cases b1 : b = 0x27
  · subst b1
    refine ⟨by simp, { t with inTok := true, quoted := true },
      ⟨⟨h1, h2, h3, rfl, rfl, h6⟩, by simp, by simp, by simp⟩, ?_⟩
    simp [hr]
  by_cases b2 : b = 0x22
  · subst b2
    refine ⟨by simp, { t with inTok := true, quoted := true },
      ⟨⟨h1, h2, h3, rfl, rfl, h6⟩, by simp, by simp, by simp⟩, ?_⟩
    simp [hr]
  simp only [b1, b2, or_self, ite_false]
  by_cases b3 : Spec.isSpTab b = true
  · have b3' : Core.isSpTab b = true := b3
    simp only [b3, b3', ite_true]
    refine ⟨by simp, { t.fin with prev := b },
      ⟨⟨hf.1, hf.2, hf.3, hf.4, hf.5, hf.6⟩, .inl hfq, by simp [hfq], by simp [hfi]⟩, ?_⟩
    simp [hr, hfq]
  have b3' : ¬ Core.isSpTab b = true := b3
  simp only [b3, b3', ite_false, Bool.false_eq_true]
  by_cases b4 : b = 0x26
  · subst b4
    simp only [ite_true]
    cases r with
    | nil => simp [Spec.LexErr.wire]
    | cons g r' =>
      have hr' : r' = c.drop (s.i + 1 + 1) := by rw [← List.drop_drop, ← hr]; rfl
      by_cases hg : g = 0x3E
      · subst hg
        have he := redir_eq c (s.i + 1) false
        rw [← hr'] at he
        simp only [List.getElem?_cons_zero, ite_true, Bool.false_eq_true, ite_false]
        cases hs : Spec.redir c (s.i + 1) false with
        | none =>
          rw [hs] at he
          simp only [Option.map_none] at he
          dsimp only
          split
          · rename_i heq; rw [he] at heq; simp at heq
          · rfl
        | some j =>
          rw [hs] at he
          simp only [Option.map_some] at he
          have := redir_gt hs
          refine ⟨by simp; omega, t.fin,
            ⟨⟨hf.1, hf.2, hf.3, hf.4, hf.5, hf.6⟩, .inl hfq, by simp [hfq], by simp [hfi]⟩, ?_⟩
          simp only [hfq]
          split
          · rename_i heq; rw [he] at heq; simp at heq; rw [heq]
          · rename_i heq; rw [he] at heq; simp at heq
      · simp [hg, Spec.LexErr.wire]
  simp only [b4, ite_false]
  by_cases b5 : b = 0x3B
  · subst b5; simp [Spec.LexErr.wire]
  simp only [b5, ite_false]
  by_cases b6 : b = 0x7C
  · subst b6
    simp only [ite_true]
    by_cases he : s.fin.seg = []
    · have : t.fin.seg.isEmpty = true := by rw [hf.2, he]; rfl
      simp [he, this, Spec.LexErr.wire]
    · have : ¬ t.fin.seg.isEmpty = true := by rw [hf.2]; simpa using he
      simp only [he, this, ite_false]
      refine ⟨by simp [hfx], { t.fin with segs := t.fin.seg.reverse :: t.fin.segs, seg := [], prev := 0x7C },
        ⟨⟨by simp [hf.1, hf.2], rfl, hf.3, hf.4, hf.5, hf.6⟩, .inl hfq, by simp [hfq],
          by simp [hfi]⟩, ?_⟩
      simp [hr, hfq, hfx]
  simp only [b6, ite_false]
  by_cases b7 : b = 0x3E
  · subst b7
    simp only [ite_true]
    have hg : (t.quoted || !t.tok.all Core.isDigit) = true ↔
        (s.quoted = true ∨ s.tok.any (fun d => !Spec.isDigit d) = true) := by
      rw [h5, h3, List.all_reverse, List.all_eq_not_any_not, Bool.not_not, Bool.or_eq_true]
      exact Iff.rfl
    by_cases hq2 : s.quoted = true ∨ s.tok.any (fun d => !Spec.isDigit d) = true
    · simp only [hq2, hg.2 hq2, ite_true, Spec.LexErr.wire]
    · have hq3 : ¬ (t.quoted || !t.tok.all Core.isDigit) = true := fun h => hq2 (hg.1 h)
      simp only [hq2, hq3, ite_false, Bool.false_eq_true]
      have he := redir_eq c s.i true
      rw [← hr] at he
      cases hs : Spec.redir c s.i true with
      | none =>
        rw [hs] at he
        simp only [Option.map_none] at he
        dsimp only
        split
        · rename_i heq; rw [he] at heq; simp at heq
        · rfl
      | some j =>
        rw [hs] at he
        simp only [Option.map_some] at he
        have := redir_gt hs
        refine ⟨by simp; omega, { t with tok := [], inTok := false },
          ⟨⟨h1, h2, rfl, rfl, h5, h6⟩, .inl rfl, by simp, by simp⟩, ?_⟩
        simp only [hq]
        split
        · rename_i heq; rw [he] at heq; simp at heq; rw [heq]
        · rename_i heq; rw [he] at heq; simp at heq
  simp only [b7, ite_false]
  by_cases b8 : b = 0x23
  · subst b8
    simp only [ite_true, h4]
    cases hi : s.inTok with
    | false => simp [Spec.LexErr.wire]
    | true =>
      simp only [Bool.not_true, Bool.false_eq_true, ite_false, ite_true]
      refine ⟨by simp, { t with tok := 0x23 :: t.tok, prev := 0x23 },
        ⟨⟨h1, h2, by simp [h3], h4.trans hi, h5, h6⟩, .inl rfl, by simp, by simp [hb]⟩, ?_⟩
      simp [hr, hq, h4, hi]
  simp only [b8, ite_false]
  have hctl : Core.isControl b = true ↔
      b ∈ ([0x3C, 0x28, 0x29, 0x7B, 0x7D, 0x60, 0x24, 0x5C, 0x0A, 0x0D] : List UInt8) := by
    simp [Core.isControl, or_assoc]
  by_cases b9 : Core.isControl b = true
  · simp only [b9, hctl.1 b9, ite_true, Spec.LexErr.wire]
  have b9' : ¬ b ∈ ([0x3C, 0x28, 0x29, 0x7B, 0x7D, 0x60, 0x24, 0x5C, 0x0A, 0x0D] : List UInt8) :=
    fun h => b9 (hctl.2 h)
  simp only [b9, b9', ite_false, Bool.false_eq_true]
  refine ⟨by simp, { t with
      expand := t.expand || (b == 0x2A || b == 0x3F || b == 0x5B ||
        (b == 0x7E && (!t.inTok || t.prev == 0x3D))),
      tok := b :: t.tok, inTok := true, prev := b },
    ⟨⟨h1, h2, by simp [h3], rfl, h5, ?_⟩, .inl rfl, by simp, by simp [hb]⟩, ?_⟩
  · simp only [h6, h4]
    congr 1
    rw [Bool.eq_iff_iff]
    cases hi : s.inTok with
    | false => simp [or_assoc]
    | true => simp [hprev hi, or_assoc]
  · simp [hr, hq]

/-- A forbidden control byte stops both lexers in every quoting mode. -/
theorem step_forbidden {c s t b r} (h : Inv c s t) (h0 : Spec.isLexControlChar b = true) :
    StepOk c s t b r := by
  have h0' : Core.isForbidden b = true := by rwa [isForbidden_eq]
  unfold StepOk Spec.lexStep
  simp only [h0, ite_true]
  rcases h.mode with hq | hq | hq
  · simp only [coreRun, hq]; rw [Core.lexPlain.eq_def]; simp [h0', Spec.LexErr.wire]
  · simp only [coreRun, hq]; rw [Core.lexSingle.eq_def]; simp [h0', Spec.LexErr.wire]
  · simp only [coreRun, hq]; rw [Core.lexDouble.eq_def]; simp [h0', Spec.LexErr.wire]

theorem step_ok {c s t b r} (h : Inv c s t) (hc : c.drop s.i = b :: r) : StepOk c s t b r := by
  by_cases h0 : Spec.isLexControlChar b = true
  · exact step_forbidden h h0
  rcases h.mode with hq | hq | hq
  · exact step_plain h hq hc h0
  · exact step_single h hq hc h0
  · exact step_double h hq hc h0

theorem lex_sim (c : Bytes) : ∀ (fuel : Nat) (s : Spec.LexState) (t : Core.St), Inv c s t →
    c.length ≤ s.i + fuel →
    coreRun s.q t (c.drop s.i) = wire ((Spec.lexLoop c fuel s).bind Spec.lexEnd) := by
  intro fuel
  induction fuel with
  | zero =>
    intro s t h hl
    rw [List.drop_eq_nil_of_le (by omega)]
    exact coreRun_nil h
  | succ fuel ih =>
    intro s t h hl
    cases hc : c.drop s.i with
    | nil =>
      have : c[s.i]? = none := by
        rw [show c[s.i]? = (c.drop s.i)[0]? by simp, hc]; rfl
      simp only [Spec.lexLoop, this]
      exact coreRun_nil h
    | cons b r =>
      have hb : c[s.i]? = some b := by
        rw [show c[s.i]? = (c.drop s.i)[0]? by simp, hc]; rfl
      have hs := step_ok h hc
      unfold StepOk at hs
      simp only [Spec.lexLoop, hb]
      cases he : Spec.lexStep c s b with
      | error e => rw [he] at hs; exact hs
      | ok s' =>
        rw [he] at hs
        obtain ⟨hi, t', ht, hrun⟩ := hs
        rw [hrun, ih s' t' ht (by omega)]
        rfl

/-- The core lexer returns the wire form of `LEX(c)`. -/
theorem lex_eq (c : Bytes) : Core.lex c = wire (Spec.lex c) := by
  have := lex_sim c c.length {} ⟨[], [], [], false, false, false, 0⟩
    ⟨⟨rfl, rfl, rfl, rfl, rfl, rfl⟩, .inl rfl, by simp, by simp⟩ (by simp)
  exact this

end Gate.Proof
