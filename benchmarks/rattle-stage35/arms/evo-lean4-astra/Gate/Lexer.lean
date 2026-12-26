import Gate.Language

def remaining : Scan → Nat
  | .error _ => 0
  | .ok (_,xs) => xs.length

theorem redirBound (xs rest : Bytes) (fd : Bool) (h : redir xs fd = some rest) :
    rest.length ≤ xs.length := by
  unfold redir at h
  split at h
  · dsimp only at h
    split at h
    · obtain rfl := Option.some.inj h
      exact Nat.le_trans (List.dropWhile_sublist digit).length_le (by simp)
    · contradiction
  · dsimp only at h
    split at h <;> split at h <;> try contradiction
    all_goals
      obtain rfl := Option.some.inj h
      rw [List.length_drop]
      apply Nat.le_trans (Nat.sub_le ..)
      apply Nat.le_trans (List.dropWhile_sublist space).length_le
      simp

set_option maxHeartbeats 800000 in
theorem stepBound (s : Cursor) (b : B) (xs : Bytes) :
    remaining (step s b xs) ≤ xs.length := by
  unfold step
  split
  · exact Nat.zero_le _
  unfold syntaxStep
  dsimp only
  repeat' split
  all_goals simp only [remaining, Nat.zero_le, Nat.le_refl, List.length_tail, Nat.sub_le]
  all_goals
    rename_i h
    split at h
    all_goals first | exact redirBound xs _ true (by assumption)
                    | exact Nat.le_trans (redirBound xs.tail _ false (by assumption)) (by simp)
                    | contradiction

-- Iterate to a genuine terminal state, with the unconsumed suffix as measure.
def lexFrom (st : Scan) : LexResult :=
  match st with
  | .error e => .err e.1 e.2
  | .ok (s,[]) => finish s
  | .ok (s,b::xs) => lexFrom (step s b xs)
termination_by remaining st
decreasing_by exact Nat.lt_succ_of_le (stepBound s b xs)

def lex (cmd : Bytes) := lexFrom (.ok ({},cmd))

-- The redirection scan leaves every forbidden byte in the unconsumed suffix.
theorem dropControls (xs : Bytes) (p : B → Bool)
    (ok : ∀ b, p b = true → lexControl b = false) :
    (xs.dropWhile p).filter lexControl = xs.filter lexControl := by
  induction xs with
  | nil => rfl
  | cons b xs ih =>
    cases hb : p b with
    | false => simp [hb]
    | true => simp [hb, ih, ok b hb]

theorem tailControls (xs : Bytes) (b : B) (h : (xs.head? == some b) = true)
    (ok : lexControl b = false) :
    xs.tail.filter lexControl = xs.filter lexControl := by
  cases xs with
  | nil => contradiction
  | cons a as =>
    simp at h
    subst a
    simp [ok]

theorem redirControls (xs rest : Bytes) (fd : Bool) (h : redir xs fd = some rest) :
    rest.filter lexControl = xs.filter lexControl := by
  unfold redir at h
  split at h
  · rename_i ha
    dsimp only at h
    split at h
    · obtain rfl := Option.some.inj h
      refine (dropControls _ digit ?_).trans (tailControls _ _ ha (by decide))
      intro b hb
      simp [digit, lexControl, UInt8.le_iff_toNat_le, ← UInt8.toNat_inj] at hb ⊢
      omega
    · contradiction
  · let zs := if xs.head? == some 62 then xs.tail else xs
    have hz : zs.filter lexControl = xs.filter lexControl := by
      unfold zs
      split
      · exact tailControls _ 62 (by assumption) (by decide)
      · rfl
    have hs : ∀ b, space b = true → lexControl b = false := by
      intro b hb
      simp [space] at hb
      rcases hb with rfl|rfl <;> decide
    let ys := zs.dropWhile space
    have hy := (dropControls zs space hs).trans hz
    change (if ys.take 9 == [47,100,101,118,47,110,117,108,108] && boundary (ys.drop 9)
            then some (ys.drop 9) else none) = some rest at h
    split at h
    · rename_i ht
      obtain rfl := Option.some.inj h
      apply Eq.trans _ hy
      simp only [Bool.and_eq_true, beq_iff_eq] at ht
      have he := ht.1
      have hf := congrArg (List.filter lexControl) (List.take_append_drop 9 ys)
      rw [List.filter_append, he] at hf
      exact hf
    · contradiction
