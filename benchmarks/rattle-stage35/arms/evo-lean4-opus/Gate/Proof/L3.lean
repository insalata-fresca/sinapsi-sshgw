import Gate.Spec.Model
import Gate.Proof.Glob
import Gate.Proof.Lex
import Gate.Proof.Wire
/-! # Functional equivalence of the core and the specification model (`L3`) -/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate

/-! ### Canonical path -/

theorem split_ne_nil : ∀ p : Bytes, Spec.split p ≠ []
  | [] => by simp [Spec.split]
  | b :: r => by
    rw [Spec.split]; split
    · simp
    · split <;> simp

/-- Put `seg` in front of the first field. -/
def extend (seg : Bytes) : List Bytes → List Bytes
  | [] => [seg]
  | f :: fs => (seg ++ f) :: fs

/-- The specification stack (bottom first, segments forward) as the core holds it. -/
def coreStack (st : List Bytes) : List Bytes := (st.map List.reverse).reverse

theorem pushSeg_eq (seg : Bytes) (st rest : List Bytes) :
    Spec.resolve st (seg.reverse :: rest) =
      (match Core.pushSeg seg (coreStack st) with
       | none => none
       | some st' => Spec.resolve (coreStack st') rest) := by
  have hcs : ∀ st, coreStack (coreStack st) = st := by
    intro st; simp [coreStack, List.map_reverse, Function.comp_def]
  rw [Spec.resolve]
  by_cases h1 : seg = []
  · subst h1; simp [Core.pushSeg, hcs]
  by_cases h2 : seg = [0x2E]
  · subst h2; simp [Core.pushSeg, hcs]
  by_cases h3 : seg = [0x2E, 0x2E]
  · subst h3
    rcases List.eq_nil_or_concat st with rfl | ⟨st', x, rfl⟩
    · simp [Core.pushSeg, coreStack]
    · have : coreStack (st'.concat x) = x.reverse :: coreStack st' := by simp [coreStack]
      rw [this]
      simp [Core.pushSeg, hcs]
  · have hp : Core.pushSeg seg (coreStack st) = some (seg :: coreStack st) := by
      unfold Core.pushSeg
      split <;> simp_all
    have r1 : seg.reverse ≠ [] := by simpa using h1
    have r2 : seg.reverse ≠ [0x2E] := by
      intro h; apply h2; rw [← List.reverse_reverse seg, h]; rfl
    have r3 : seg.reverse ≠ [0x2E, 0x2E] := by
      intro h; apply h3; rw [← List.reverse_reverse seg, h]; rfl
    have : coreStack (seg :: coreStack st) = st ++ [seg.reverse] := by
      have := hcs st
      simp only [coreStack, List.map_cons, List.reverse_cons] at this ⊢
      rw [this]
    simp only [r1, r2, r3, or_self, ite_false, hp, this]

theorem canonGo_eq (bs : Bytes) : ∀ (seg : Bytes) (st : List Bytes),
    Core.canonGo seg (coreStack st) bs =
      (Spec.resolve st (extend seg.reverse (Spec.split bs))).map coreStack := by
  have hcs : ∀ st, coreStack (coreStack st) = st := by
    intro st; simp [coreStack, List.map_reverse, Function.comp_def]
  induction bs with
  | nil =>
    intro seg st
    simp only [Core.canonGo, Spec.split, extend, List.append_nil, pushSeg_eq]
    cases Core.pushSeg seg (coreStack st) <;> simp [Spec.resolve, hcs]
  | cons b r ih =>
    intro seg st
    by_cases hb : b = 0x2F
    · simp only [Core.canonGo, Spec.split, hb, ite_true, extend, List.append_nil, pushSeg_eq]
      cases Core.pushSeg seg (coreStack st) with
      | none => rfl
      | some st' =>
        have := ih [] (coreStack st')
        rw [hcs] at this
        simp only [this]
        cases hs : Spec.split r with
        | nil => exact absurd hs (split_ne_nil r)
        | cons f fs => rfl
    · simp only [Core.canonGo, Spec.split, hb, ite_false]
      rw [ih]
      cases hs : Spec.split r with
      | nil => exact absurd hs (split_ne_nil r)
      | cons f fs => simp [extend]

theorem render_eq : ∀ (st : List Bytes) (acc : Bytes),
    Core.render acc st = (coreStack st).flatMap (fun s => 0x2F :: s) ++ acc
  | [], acc => by simp [Core.render, coreStack]
  | s :: st, acc => by
    rw [Core.render, render_eq st]
    simp [coreStack, List.reverseAux_eq]

theorem joinPath_eq : ∀ st : List Bytes, st ≠ [] →
    Spec.joinPath st = st.flatMap (fun s => 0x2F :: s)
  | [], h => absurd rfl h
  | [s], _ => by simp [Spec.joinPath, List.intercalate]
  | s :: t :: st, _ => by
    have := joinPath_eq (t :: st) (by simp)
    simp only [Spec.joinPath] at this ⊢
    rw [List.flatMap_cons, ← this]
    simp [List.intercalate]

theorem canon_eq (p : Bytes) :
    Core.canon p = (Spec.resolve [] (Spec.split p)).map Spec.joinPath := by
  have h := canonGo_eq p [] []
  have he : extend [].reverse (Spec.split p) = Spec.split p := by
    cases hs : Spec.split p with
    | nil => exact absurd hs (split_ne_nil p)
    | cons f fs => rfl
  rw [he] at h
  unfold Core.canon
  rw [show coreStack [] = [] from rfl] at h
  rw [h]
  cases Spec.resolve [] (Spec.split p) with
  | none => rfl
  | some st =>
    have hcs : coreStack (coreStack st) = st := by
      simp [coreStack, List.map_reverse, Function.comp_def]
    simp only [Option.map_some]
    by_cases hst : st = []
    · subst hst; rfl
    · have : coreStack st ≠ [] := by simpa [coreStack] using hst
      split
      · rename_i heq; simp at heq
      · rename_i heq; simp at heq; exact absurd heq this
      · rename_i heq
        simp only [Option.some.injEq] at heq
        rw [← heq, render_eq, hcs, joinPath_eq st hst, List.append_nil]

/-! ### `EVAL` -/

theorem isWild_any (p : Bytes) :
    p.any Core.isWild = p.any (fun b => b ∈ [0x2A, 0x3F, 0x5B, 0x5D]) := by
  congr 1; funext b
  rw [Bool.eq_iff_iff]; simp [Core.isWild, or_assoc]

theorem evalPath_eq (p : Bytes) (pol : Policy) (h : ∀ g ∈ Spec.globs pol, Spec.ValidUtf8 g) :
    Core.evalPath p pol = Spec.eval p pol := by
  have v1 : ∀ g ∈ pol.prot, Spec.ValidUtf8 g := fun g hg => h g (by simp [Spec.globs, hg])
  have v2 : ∀ g ∈ pol.globalDeny, Spec.ValidUtf8 g := fun g hg => h g (by simp [Spec.globs, hg])
  have v3 : ∀ g ∈ pol.globalAllowOverride, Spec.ValidUtf8 g := fun g hg =>
    h g (by simp [Spec.globs, hg])
  have v4 : ∀ g ∈ pol.allow, Spec.ValidUtf8 g := fun g hg => h g (by simp [Spec.globs, hg])
  have v5 : ∀ g ∈ pol.deny, Spec.ValidUtf8 g := fun g hg => h g (by simp [Spec.globs, hg])
  cases p with
  | nil => rfl
  | cons b r =>
    by_cases hb : b = 0x2F
    · subst hb
      unfold Core.evalPath Spec.eval
      by_cases hv : Spec.ValidUtf8 (0x2F :: r)
      · by_cases hw : (0x2F :: r).any (fun b => b ∈ [0x2A, 0x3F, 0x5B, 0x5D]) = true
        · simp only [keyOf_eq, hv, isWild_any, hw]; simp
        · simp only [keyOf_eq (0x2F :: r), hv, isWild_any, hw, canon_eq, List.head?_cons, ne_eq,
            not_true_eq_false, ite_false, ite_true, bne_self_eq_false, Bool.false_eq_true]
          cases Spec.resolve [] (Spec.split (0x2F :: r)) with
          | none => rfl
          | some st =>
            simp only [Option.map_some, keyOf_getD, isProtected_eq pol v1, Core.decide,
              anyMatch_eq _ v2, anyMatch_eq _ v3, anyMatch_eq _ v4, anyMatch_eq _ v5,
              Bool.or_eq_true]
            generalize Spec.joinPath st = c
            by_cases hp : Spec.PROT pol c = true ∨ Spec.PROT pol (0x2F :: r) = true
            · simp only [hp, ite_true]
            · simp only [hp, ite_false]
              cases ha : pol.allow with
              | nil =>
                simp only [List.isEmpty_nil, ite_true, ne_eq, not_true_eq_false, ite_false,
                  false_and, Bool.not_true, Bool.false_and, Bool.false_eq_true]
                cases Spec.any pol.globalDeny c <;> cases Spec.any pol.deny c <;>
                  cases Spec.any pol.globalAllowOverride c <;> rfl
              | cons a as =>
                simp only [List.isEmpty_cons, Bool.false_eq_true, ne_eq, reduceCtorEq,
                  not_false_eq_true, ite_true, ite_false]
                cases Spec.any pol.globalDeny c <;> cases Spec.any pol.globalAllowOverride c <;>
                  cases Spec.any (a :: as) c <;> cases Spec.any pol.deny c <;> rfl
      · simp only [keyOf_eq, hv]; simp
    · unfold Core.evalPath Spec.eval
      simp [hb]

/-! ### Wire decoding -/

theorem getBytes_eq (s : Bytes) : Core.getBytes s = Spec.pBytes s := by
  unfold Core.getBytes Spec.pBytes Spec.pU16
  split <;> simp_all [splitAt_eq]

theorem getMany_eq (n : Nat) : ∀ (acc : List Bytes) (s : Bytes),
    Core.getMany n acc s =
      (Spec.pMany Spec.pBytes n s).map (fun x => (acc.reverse ++ x.1, x.2)) := by
  induction n with
  | zero => intro acc s; simp [Core.getMany, Spec.pMany]
  | succ n ih =>
    intro acc s
    rw [Core.getMany, Spec.pMany, getBytes_eq]
    cases Spec.pBytes s with
    | none => rfl
    | some x =>
      simp only [ih, Option.bind_eq_bind, Option.bind_some]
      cases Spec.pMany Spec.pBytes n x.2 <;> simp

theorem getList_eq (s : Bytes) : Core.getList s = Spec.pList Spec.pBytes s := by
  unfold Core.getList Spec.pList Spec.pU16
  split <;> simp_all [getMany_eq]

theorem decodePath_eq (s : Bytes) : Core.decodePath s = Spec.parsePath s := by
  unfold Core.decodePath Spec.parsePath
  simp only [getBytes_eq, getList_eq, Option.bind_eq_bind]
  cases Spec.pBytes s with
  | none => rfl
  | some x0 =>
  simp only [Option.bind_some]
  cases Spec.pList Spec.pBytes x0.2 with
  | none => rfl
  | some x1 =>
  simp only [Option.bind_some]
  cases Spec.pList Spec.pBytes x1.2 with
  | none => rfl
  | some x2 =>
  simp only [Option.bind_some]
  cases Spec.pList Spec.pBytes x2.2 with
  | none => rfl
  | some x3 =>
  simp only [Option.bind_some]
  cases Spec.pList Spec.pBytes x3.2 with
  | none => rfl
  | some x4 =>
  simp only [Option.bind_some]
  cases Spec.pList Spec.pBytes x4.2 with
  | none => rfl
  | some x5 =>
  simp only [Option.bind_some]
  cases Spec.pList Spec.pBytes x5.2 with
  | none => rfl
  | some x6 =>
  obtain ⟨d, t⟩ := x6
  cases t <;> simp

theorem pMany_u8 : ∀ (n : Nat) (s : Bytes), Spec.pMany Spec.pU8 n s =
    if n ≤ s.length then some (s.take n, s.drop n) else none
  | 0, s => by simp [Spec.pMany]
  | n + 1, [] => by simp [Spec.pMany, Spec.pU8]
  | n + 1, b :: s => by
    simp only [Spec.pMany, Spec.pU8, Option.bind_eq_bind, Option.bind_some, pMany_u8 n s]
    by_cases h : n ≤ s.length <;> simp [h]

theorem decodeAgg_eq (s : Bytes) : Core.decodeAgg s =
    (Spec.parseAgg s).map (fun x => (x.1, x.2.1 == 1, x.2.2)) := by
  unfold Core.decodeAgg Spec.parseAgg
  simp only [getBytes_eq, Option.bind_eq_bind]
  cases Spec.pBytes s with
  | none => rfl
  | some x =>
    obtain ⟨cmd, t⟩ := x
    simp only [Option.bind_some]
    match t with
    | [] => rfl
    | [h] => rfl
    | [h, a] => rfl
    | h :: a :: b :: cls =>
      simp only [Spec.pU8, Option.bind_some, Spec.pList, Spec.pU16, Option.bind_eq_bind, pMany_u8]
      generalize a.toNat * 256 + b.toNat = n
      by_cases h1 : cls.length = n
      · subst h1
        by_cases h2 : h ≤ 1 <;> by_cases h3 : ∀ c ∈ cls, c ≤ 5 <;> simp [h2, h3]
      · by_cases h2 : n ≤ cls.length
        · have : ¬ cls.length ≤ n := by omega
          simp [h1, h2, this]
        · simp [h1, h2]

/-! ### Limits and validity -/

theorem pathLimits_iff (p pol) : Core.pathLimits p pol = true ↔ Spec.PathLimits p pol := by
  simp only [Core.pathLimits, Spec.PathLimits, Spec.globs, Core.globsWithin, Bool.and_eq_true,
    decide_eq_true_eq, List.all_eq_true, List.length_append, List.mem_append, or_imp,
    forall_and, and_assoc]
  constructor
  · rintro ⟨h1, h2, h3, a1, a2, a3, a4, a5, a6⟩
    exact ⟨h1, h2, a1, a3, a4, a5, a6, h3, a2⟩
  · rintro ⟨h1, h2, a1, a3, a4, a5, a6, h3, a2⟩
    exact ⟨h1, h2, h3, a1, a2, a3, a4, a5, a6⟩

theorem policyValid_iff (pol) : Core.policyValid pol = true ↔ Spec.PolicyValid pol := by
  have hg : ∀ l : List Bytes, Core.globsValid l = true ↔ ∀ g ∈ l, Spec.ValidUtf8 g := by
    intro l; simp [Core.globsValid, decode_eq, Spec.ValidUtf8]
  have hs : ∀ b : UInt8,
      Core.safeByte b = true ↔ 0x20 ≤ b ∧ b ≤ 0x7E ∧ ¬(0x41 ≤ b ∧ b ≤ 0x5A) := by
    intro b
    simp only [Core.safeByte, Bool.and_eq_true, Bool.or_eq_true, decide_eq_true_eq,
      UInt8.le_iff_toNat_le, UInt8.lt_iff_toNat_lt]
    omega
  simp only [Core.policyValid, Spec.PolicyValid, Spec.globs, hg, hs, Bool.and_eq_true,
    List.all_eq_true, List.mem_append, or_imp, forall_and, and_assoc]

theorem lexLimits_eq (segs : List (List Bytes)) :
    Core.lexLimits segs = true ↔ Spec.LexLimits segs := by
  have : ∀ (l : List (List Bytes)) (n : Nat),
      l.foldl (fun n s => n + s.length) n = n + (l.map List.length).sum := by
    intro l
    induction l with
    | nil => simp
    | cons a l ih => intro n; simp [ih, Nat.add_assoc]
  simp [Core.lexLimits, Spec.LexLimits, this]

/-! ### Aggregation -/

theorem lastWrite_or : ∀ (cls : Bytes) (k : Nat) (b : Option Nat),
    Core.lastWrite k b cls = (Core.lastWrite k none cls).or b
  | [], _, _ => by simp [Core.lastWrite]
  | c :: cs, k, b => by
    rw [Core.lastWrite, Core.lastWrite, 
      lastWrite_or cs (k + 1) (if (c == 1 || c == 2) = true then some k else b),
      lastWrite_or cs (k + 1) (if (c == 1 || c == 2) = true then some k else none)]
    split <;> cases Core.lastWrite (k + 1) none cs <;> simp

/-- Once a class has fixed a deny, only `SECRET` changes the result. -/
theorem aggLoop_denied (t kd : UInt8) (d : Option Nat) : ∀ (cls : Bytes) (k : Nat),
    Spec.aggLoop 0 t kd d k cls = match cls.findIdx? (· == 5) with
      | some i => Spec.verdict 0 3 1 0 0 (some (k + i))
      | none => Spec.verdict 0 t kd 0 0 d
  | [], k => by simp [Spec.aggLoop]
  | c :: cs, k => by
    rw [Spec.aggLoop, List.findIdx?_cons]
    by_cases h5 : c = 5
    · simp [h5]
    · simp only [h5, ite_false, beq_iff_eq, ne_eq, not_true_eq_false, ite_self,
        aggLoop_denied t kd d cs (k + 1)]
      cases cs.findIdx? (· == 5) <;> simp [Nat.add_assoc, Nat.add_comm 1]

theorem aggLoop_open : ∀ (cls : Bytes) (dec t kd : UInt8) (d : Option Nat) (k : Nat), dec ≠ 0 →
    Spec.aggLoop dec t kd d k cls = match cls.findIdx? (· == 5) with
      | some i => Spec.verdict 0 3 1 0 0 (some (k + i))
      | none => match cls.findIdx? (fun c => c == 3 || c == 4) with
        | some i => Spec.verdict 0 3 2 0 0 (some (k + i))
        | none => match Core.lastWrite k none cls with
          | some j => Spec.verdict 1 (if t = 2 ∨ cls.any (· == 2) = true then 2 else 1) 0 0 0 (some j)
          | none => Spec.verdict dec t kd 0 0 d
  | [], dec, t, kd, d, k, hd => by simp [Spec.aggLoop, Core.lastWrite]
  | c :: cs, dec, t, kd, d, k, hd => by
    rw [Spec.aggLoop, List.findIdx?_cons, List.findIdx?_cons, Core.lastWrite]
    by_cases h5 : c = 5
    · simp [h5]
    by_cases h34 : c = 3 ∨ c = 4
    · have h34' : (c == 3 || c == 4) = true := by simpa using h34
      simp only [h5, ite_false, beq_iff_eq, h34, h34', ite_true, hd, ne_eq, not_false_eq_true,
        aggLoop_denied]
      cases cs.findIdx? (· == 5) <;> simp [Nat.add_assoc, Nat.add_comm 1]
    have h34' : (c == 3 || c == 4) = false := by simpa using h34
    by_cases h12 : c = 1 ∨ c = 2
    · have h12' : (c == 1 || c == 2) = true := by simpa using h12
      have h1 : (1 : UInt8) ≠ 0 := by decide
      simp only [h5, ite_false, beq_iff_eq, h34, h34', h12, h12', ite_true, hd, ne_eq,
        not_false_eq_true, Bool.false_eq_true, aggLoop_open cs 1 _ 0 (some k) (k + 1) h1]
      cases cs.findIdx? (· == 5) with
      | some i => simp [Nat.add_assoc, Nat.add_comm 1]
      | none =>
        cases cs.findIdx? (fun c => c == 3 || c == 4) with
        | some i => simp [Nat.add_assoc, Nat.add_comm 1]
        | none =>
          rw [lastWrite_or cs (k + 1) (some k)]
          simp only [Option.map_none]
          cases hw : Core.lastWrite (k + 1) none cs with
          | some j =>
            simp only [Option.some_or, List.any_cons]
            rcases h12 with rfl | rfl <;> by_cases ht : t = 2 <;> simp [ht]
          | none =>
            have h2 : cs.any (· == 2) = false := by
              rw [List.any_eq_false]
              intro x hx h
              exact (lastWrite_none cs _ _ hw).2 x hx (.inr (by simpa using h))
            simp only [Option.none_or, List.any_cons, h2]
            rcases h12 with rfl | rfl <;> by_cases ht : t = 2 <;> simp [ht]
    · have h12' : (c == 1 || c == 2) = false := by simpa using h12
      have hc2 : (c == 2) = false := by
        cases h : c == 2
        · rfl
        · exact absurd (.inr (by simpa using h)) h12
      have hc1 : ¬ c = 1 := fun h => h12 (.inl h)
      simp only [h5, ite_false, beq_iff_eq, h34, h34', h12, h12', hd, ne_eq,
        not_false_eq_true, Bool.false_eq_true, aggLoop_open cs dec t kd d (k + 1) hd,
        List.any_cons, hc2, Bool.false_or]
      cases cs.findIdx? (· == 5) with
      | some i => simp [Nat.add_assoc, Nat.add_comm 1]
      | none =>
        cases cs.findIdx? (fun c => c == 3 || c == 4) with
        | some i => simp [Nat.add_assoc, Nat.add_comm 1]
        | none => simp [hc1]

theorem judge_eq (cls : Bytes) :
    Core.judge false cls = Spec.OK :: Spec.aggLoop 2 0 0 none 0 cls := by
  rw [aggLoop_open cls 2 0 0 none 0 (by decide)]
  unfold Core.judge
  cases cls.findIdx? (· == 5) with
  | some i => simp [Spec.verdict, Spec.u16, Core.hi, Core.lo]
  | none =>
    cases cls.findIdx? (fun c => c == 3 || c == 4) with
    | some i => simp [Spec.verdict, Spec.u16, Core.hi, Core.lo]
    | none =>
      cases Core.lastWrite 0 none cls with
      | some j => simp [Spec.verdict, Spec.u16, Core.hi, Core.lo]
      | none => rfl

/-- With a raw hit, the loop result under the final rule of step D4. -/
theorem judge_raw (cls : Bytes) :
    Core.judge true cls = Spec.rawHitRule 1 cls (Spec.OK :: Spec.aggLoop 2 0 0 none 0 cls) := by
  have h1 : ¬ (1 : UInt8) = 0 := by decide
  rw [aggLoop_open cls 2 0 0 none 0 (by decide)]
  unfold Core.judge
  cases h : cls.findIdx? (· == 5) with
  | some i => simp [Spec.rawHitRule, h1, h, Spec.verdict, Spec.u16, Core.hi, Core.lo]
  | none =>
    cases cls.findIdx? (fun c => c == 3 || c == 4) with
    | some i => simp [Spec.rawHitRule, h1, h, Spec.verdict, Spec.u16]
    | none =>
      cases Core.lastWrite 0 none cls <;> simp [Spec.rawHitRule, h1, h, Spec.verdict, Spec.u16]

theorem rawHitRule_zero (cls r : Bytes) : Spec.rawHitRule 0 cls r = r := by
  simp [Spec.rawHitRule]

/-- The final rule on a deny that no segment decided. -/
theorem rawHitRule_denied (cls : Bytes) (kd cause code : UInt8) (h : cause ≠ 0) :
    Spec.rawHitRule 1 cls (Spec.OK :: Spec.verdict 0 3 kd cause code none) =
      Spec.OK :: Spec.verdict 0 3 1 cause code none := by
  have h1 : ¬ (1 : UInt8) = 0 := by decide
  simp [Spec.rawHitRule, h1, Spec.verdict, Spec.u16, h]

theorem rawHitRule_status (hit st : UInt8) (cls : Bytes) :
    Spec.rawHitRule hit cls [st] = [st] := by
  unfold Spec.rawHitRule; split <;> simp

theorem denied_eq (kd cause code : UInt8) :
    Core.denied kd cause code = Spec.OK :: Spec.verdict 0 3 kd cause code none := rfl

theorem aggregate_eq (cmd : Bytes) (hit : UInt8) (cls : Bytes) (hle : hit ≤ 1) :
    Core.aggregate cmd (hit == 1) cls = Spec.aggregate cmd hit cls := by
  have hh : hit = 0 ∨ hit = 1 := by
    simp only [UInt8.le_iff_toNat_le, ← UInt8.toNat_inj] at *
    simp at *; omega
  unfold Core.aggregate Spec.aggregate Spec.aggregateBase
  rw [decode_eq]
  cases hs : Spec.scalars cmd with
  | none =>
    have hv : ¬ Spec.ValidUtf8 cmd := by simp [Spec.ValidUtf8, hs]
    simp only [hv, not_false_eq_true, ite_true, denied_eq]
    rcases hh with rfl | rfl
    · simp [rawHitRule_zero]
    · simp [rawHitRule_denied]
  | some cs =>
    have hv : Spec.ValidUtf8 cmd := by simp [Spec.ValidUtf8, hs]
    have hb : (Core.isBlank cs = true) ↔ Spec.Blank cmd := by
      simp [Spec.Blank, hs, isBlank_eq]
    simp only [hv, not_true_eq_false, ite_false, hb]
    by_cases hbl : Spec.Blank cmd
    · simp only [hbl, ite_true, denied_eq]
      rcases hh with rfl | rfl
      · simp [rawHitRule_zero]
      · simp [rawHitRule_denied]
    · simp only [hbl, ite_false, lex_eq]
      cases hl : Spec.lex cmd with
      | error e =>
        simp only [wire]
        rcases hh with rfl | rfl <;> cases e <;>
          simp [Spec.LexErr.wire, denied_eq, rawHitRule_zero, rawHitRule_denied]
      | ok segs =>
        simp only [wire]
        cases segs with
        | nil =>
          rcases hh with rfl | rfl
          · simp [rawHitRule_zero, denied_eq]
          · simp [rawHitRule_denied, denied_eq]
        | cons seg segs =>
          by_cases h1 : Spec.LexLimits (seg :: segs)
          · by_cases h2 : cls.length = (seg :: segs).length
            · rcases hh with rfl | rfl
              · simp [(lexLimits_eq _).2 h1, h1, h2, judge_eq, rawHitRule_zero]
              · simp [(lexLimits_eq _).2 h1, h1, h2, judge_raw]
            · have h2' : ¬ cls.length = segs.length + 1 := by simpa using h2
              simp [(lexLimits_eq _).2 h1, h1, h2', rawHitRule_status]
          · have : Core.lexLimits (seg :: segs) = false := by
              rw [← Bool.not_eq_true, lexLimits_eq]; exact h1
            simp [this, h1, rawHitRule_status]

theorem parseAgg_hit {s cmd cls : Bytes} {hit : UInt8} (h : Spec.parseAgg s = some (cmd, hit, cls)) :
    hit ≤ 1 := by
  unfold Spec.parseAgg at h
  simp only [Option.bind_eq_bind, Option.bind_eq_some_iff] at h
  obtain ⟨x, _, y, _, z, _, h⟩ := h
  split at h
  · rename_i hc
    simp only [Option.some.injEq, Prod.mk.injEq] at h
    exact h.2.1 ▸ hc.2.1
  · simp at h

/-! ### Responses -/

theorem respondPath_eq (s : Bytes) : Core.respondPath s = Spec.respondPath s := by
  unfold Core.respondPath Spec.respondPath
  rw [decodePath_eq]
  cases Spec.parsePath s with
  | none => rfl
  | some x =>
    obtain ⟨p, pol⟩ := x
    simp only
    by_cases h1 : Spec.PathLimits p pol
    · by_cases h2 : Spec.PolicyValid pol
      · simp only [(pathLimits_iff p pol).2 h1, h1, (policyValid_iff pol).2 h2, h2,
          evalPath_eq p pol h2.1]
        rfl
      · have : Core.policyValid pol = false := by
          rw [← Bool.not_eq_true, policyValid_iff]; exact h2
        simp [(pathLimits_iff p pol).2 h1, h1, this, h2]
    · have : Core.pathLimits p pol = false := by
        rw [← Bool.not_eq_true, pathLimits_iff]; exact h1
      simp [this, h1]

theorem respondLex_eq (s : Bytes) : Core.respondLex s = Spec.respondLex s := by
  unfold Core.respondLex Spec.respondLex
  rw [getBytes_eq]
  generalize Spec.pBytes s = o
  match o with
  | none => rfl
  | some (cmd, _ :: _) => rfl
  | some (cmd, []) =>
    simp only [lex_eq]
    split
    · rfl
    · cases Spec.lex cmd with
      | error e => rfl
      | ok segs =>
        simp only [wire]
        by_cases h1 : Spec.LexLimits segs
        · simp only [(lexLimits_eq _).2 h1, h1]; rfl
        · have : Core.lexLimits segs = false := by
            rw [← Bool.not_eq_true, lexLimits_eq]; exact h1
          simp [this, h1]

theorem respondAgg_eq (s : Bytes) : Core.respondAgg s = Spec.respondAgg s := by
  unfold Core.respondAgg Spec.respondAgg
  rw [decodeAgg_eq]
  cases hp : Spec.parseAgg s with
  | none => rfl
  | some x =>
    obtain ⟨cmd, hit, cls⟩ := x
    simp only [Option.map_some, aggregate_eq cmd hit cls (parseAgg_hit hp), Bool.or_eq_true,
      decide_eq_true_eq]

theorem respond_eq (body : Bytes) : Core.respond body = Spec.respond body := by
  unfold Core.respond Spec.respond
  split
  · rfl
  · simp only [respondPath_eq, respondLex_eq, respondAgg_eq]

/-- **L3, functional equivalence.** For every frame body, of any length and content, the complete
response bytes of the executable core are the complete response bytes of the specification. -/
theorem L3_equivalence (body : ByteArray) :
    (Gate.gate body).data.toList = Spec.respond body.data.toList := by
  simp [Gate.gate, respond_eq]

end Gate.Proof
