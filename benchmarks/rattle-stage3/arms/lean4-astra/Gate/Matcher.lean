import Gate.BitProof
import Gate.Core

namespace Proof
open Fast

theorem indexSpec (xs : Key) (i : Nat) (m : Index) (x j : Nat) :
    (mask (indexText xs i m) x).testBit j =
    ((mask m x).testBit j || (decide (i ≤ j) && xs[j-i]? == some x)) := by
  induction xs generalizing i m with
  | nil => simp [indexText]
  | cons y ys ih =>
    rw [indexText, ih]
    simp only [mask, Std.HashMap.getElem?_insert]
    have one : (1 : Nat).testBit (j-i) = decide (0 = j-i) := by
      simpa using (Nat.testBit_two_pow (n := 0) (m := j-i))
    by_cases h : y = x
    · subst y
      simp only [beq_self_eq_true, ite_true, Option.getD_some, Nat.testBit_or,
        Nat.testBit_shiftLeft, one]
      rcases Nat.lt_trichotomy j i with a|a|a
      · simp [show ¬i ≤ j by omega, show ¬i+1 ≤ j by omega]
      · subst j; simp
      · rw [show j-i = j-(i+1)+1 by omega]
        simp [show i ≤ j by omega, show i+1 ≤ j by omega]
    · simp only [beq_iff_eq, h, ite_false]
      rcases Nat.lt_trichotomy j i with a|a|a
      · simp [show ¬i ≤ j by omega, show ¬i+1 ≤ j by omega]
      · subst j; simp [show ¬i+1 ≤ i by omega, show (y == x) = false by simp [h]]
      · rw [show j-i = j-(i+1)+1 by omega]
        simp [show i ≤ j by omega, show i+1 ≤ j by omega]

theorem maskSpec (k : Key) (x i : Nat) :
    (mask (prepare k).m x).testBit i = (k[i]? == some x) := by
  simp only [prepare, indexSpec]
  simp [mask]

theorem allowedSpec (k : Key) (x i : Nat) :
    (allowed (prepare k).m (prepare k).full x).testBit i = k[i]?.any (· != x) := by
  rw [allowed,Nat.testBit_xor,maskSpec]
  change (((1 <<< k.length) - 1 : Nat).testBit i ^^ _) = _
  rw [Nat.shiftLeft_eq, Nat.one_mul, Nat.testBit_two_pow_sub_one]
  by_cases h : i < k.length
  · simp [h, bne]
  · simp [h]

theorem moveSpec (k : Key) (p : Nat) (a : Atom) (i : Nat) :
    (move (prepare k).m (prepare k).full p a).testBit i = extend k p.testBit a i := by
  cases a with
  | lit x => cases i <;> simp [move, extend, Nat.testBit_shiftLeft, Nat.testBit_and, maskSpec]
  | one => cases i <;> simp [move, extend, Nat.testBit_shiftLeft, Nat.testBit_and, allowedSpec]
  | many x =>
    simp only [move, extend]
    induction i with
    | zero => rw [spreadZero, repeatEnd]
    | succ i ih => rw [spreadNext, ih, allowedSpec, repeatEnd]

theorem foldSpec (k : Key) (as : List Atom) (p : Nat) :
    (as.foldl (move (prepare k).m (prepare k).full) p).testBit =
    as.foldl (extend k) p.testBit := by
  induction as generalizing p with
  | nil => rfl
  | cons a as ih =>
    rw [List.foldl_cons, List.foldl_cons, ih, funext (moveSpec k p a)]

theorem acceptsSpec (g k : Key) : accepts (prepare k) (tokenize g) = matchKey g k := by
  have one : (1 : Nat).testBit = (fun i => i == 0) := by
    funext i
    rw [← show 2^0 = (1 : Nat) by rfl, Nat.testBit_two_pow]
    cases i <;> simp
  simp only [accepts, foldSpec, one, matchKey]
  rfl

end Proof
