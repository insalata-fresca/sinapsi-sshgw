import Gate.Lexer
import Gate.Matcher

namespace Proof
open Fast

theorem lookupSpec (n : Nat) (xs : List (Nat × Nat)) :
    lookupUnit n xs = (xs.lookup n).getD n := by
  induction xs with
  | nil => rfl
  | cons a xs ih =>
    obtain ⟨x,y⟩ := a
    by_cases h : x = n
    · subst x; simp [lookupUnit, List.lookup]
    · simp [lookupUnit, List.lookup, ih, h, show (n == x) = false by simp [Ne.symm h]]

theorem lowerSpec : foldUnit = lower := by
  funext n
  exact lookupSpec n _

theorem keySpec : makeKey = key := by
  funext s
  simp [makeKey, key, lowerSpec, List.map_flatMap]

theorem hitSpec (rs : Rules) (k : Key) : hit rs k = anyRule rs k := by
  apply Bool.eq_iff_iff.mpr
  cases rs <;> simp [hit, anyRule, List.any_eq_true, testGlob, keySpec, acceptsSpec]

theorem protSpec (p : Policy) (s : Bytes) : protectedKey p (makeKey s) = prot p s := by
  rw [protectedKey, keySpec, hitSpec, prot]

theorem resolveSpec (segs stack : Rules) :
    resolve segs stack = (segs.foldlM pushSeg stack).map
      (fun acc => 47 :: List.intercalate [47] acc.reverse) := by
  induction segs generalizing stack with
  | nil => rfl
  | cons x xs ih =>
    rw [Fast.resolve.eq_def, List.foldlM_cons]
    simp only [pushSeg]
    split
    · exact ih _
    split
    · cases stack with
      | nil => rfl
      | cons y ys => exact ih ys
    exact ih _

theorem normalizeSpec (s : Bytes) : normalize s = canonical s := by
  rw [normalize, resolveSpec, canonical]
  cases List.foldlM pushSeg [] (s.splitOn 47) <;> rfl

theorem scanStepSpec (s : Cursor) (b : B) (xs : Bytes) :
    scanStep s b xs = step s b xs := by
  have eq : ((b < 32 && b != 9 && b != 10 && b != 13) || b == 127) = lexControl b := by
    apply Bool.eq_iff_iff.mpr
    simp only [lexControl, Bool.or_eq_true, Bool.and_eq_true, decide_eq_true_eq,
      bne_iff_ne, beq_iff_eq, UInt8.lt_iff_toNat_lt, UInt8.le_iff_toNat_le, Ne, ← UInt8.toNat_inj]
    simp
    omega
  rw [scanStep, eq, step]

theorem scanSpec (n : Nat) (st : Scan) (h : remaining st ≤ n) :
    scan n st = lexFrom st := by
  induction n generalizing st with
  | zero =>
    rw [scan,lexFrom.eq_def]
    cases st with
    | error e => rfl
    | ok a =>
      obtain ⟨s,xs⟩ := a
      cases xs with
      | nil => rfl
      | cons b bs => simp [remaining] at h
  | succ n ih =>
    rw [lexFrom.eq_def]
    cases st with
    | error e => rfl
    | ok a =>
      obtain ⟨s,xs⟩ := a
      cases xs with
      | nil => rfl
      | cons b bs =>
        rw [scan, scanStepSpec]
        exact ih _ (Nat.le_trans (stepBound s b bs) (Nat.le_of_succ_le_succ h))

-- The visited byte decides immediately, regardless of quotes, pending errors or suffix.
theorem controlFirst (s : Cursor) (b : B) (xs : Bytes) (n : Nat)
    (hb : lexControl b = true) :
    scan (n+1) (.ok (s,b::xs)) = .err 12 b := by
  rw [scan, scanStepSpec, step, ite_eq_left hb]
  cases n <;> rfl

theorem lexSpec (cmd : Bytes) : tokenizeCmd cmd = lex cmd :=
  scanSpec cmd.length (.ok ({},cmd)) (Nat.le_refl _)

theorem collectSpec (n : Nat) (xs : Bytes) (acc : Rules) :
    collect n xs acc = (fields n xs).map (fun (ys,zs) => (acc.reverse ++ ys,zs)) := by
  induction n generalizing xs acc with
  | zero => simp [collect, fields]
  | succ n ih =>
    simp only [collect, fields]
    cases h : field xs with
    | none => rfl
    | some a =>
      obtain ⟨item,ys⟩ := a
      simp only [ih]
      cases hf : fields n ys <;> simp [List.reverse_cons, hf]

theorem decodeSpec : decode = fields := by
  funext n xs
  simp [decode, collectSpec]

end Proof
