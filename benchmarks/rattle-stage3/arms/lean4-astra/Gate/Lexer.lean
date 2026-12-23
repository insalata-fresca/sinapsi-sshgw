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
