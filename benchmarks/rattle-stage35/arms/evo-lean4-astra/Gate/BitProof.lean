import Gate.Bits

namespace Proof

def carry (x y i : Nat) := ((x+y) ^^^ x ^^^ y).testBit i

theorem quotient (x y i : Nat) :
    (x+y)/2^i = x/2^i + y/2^i + (if carry x y i then 1 else 0) := by
  simp only [carry, Nat.testBit_xor]
  simp only [Nat.testBit_eq_decide_div_mod_eq]
  rw [Nat.add_div (Nat.two_pow_pos i)]
  split <;> generalize x / 2 ^ i = a <;> generalize y / 2 ^ i = b <;>
    by_cases ha : a % 2 = 1 <;> by_cases hb : b % 2 = 1 <;>
    simp [ha,hb] <;> omega

theorem carryZero (x y : Nat) : carry x y 0 = false := by
  have h := quotient x y 0
  simp at h
  exact h

theorem carryNext (x y i : Nat) :
    carry x y (i+1) =
    ((x.testBit i && y.testBit i) || ((x.testBit i || y.testBit i) && carry x y i)) := by
  have h := quotient x y (i+1)
  rw [Nat.pow_succ, ← Nat.div_div_eq_div_mul, ← Nat.div_div_eq_div_mul,
      ← Nat.div_div_eq_div_mul, quotient x y i] at h
  simp only [Nat.testBit_eq_decide_div_mod_eq]
  cases hx : carry x y i <;> cases hy : carry x y (i+1) <;>
    simp [hx,hy] at h ⊢ <;> omega

theorem spreadZero (p a : Nat) : (Fast.spread p a).testBit 0 = p.testBit 0 := by
  unfold Fast.spread
  rw [Nat.testBit_or]
  change (_ || carry (p &&& a) a 0) = _
  rw [carryZero, Bool.or_false]

theorem spreadNext (p a i : Nat) :
    (Fast.spread p a).testBit (i+1) =
    (p.testBit (i+1) || ((Fast.spread p a).testBit i && a.testBit i)) := by
  unfold Fast.spread
  simp only [Nat.testBit_or]
  change (_ || carry (p &&& a) a (i+1)) = (_ || ((_ || carry (p &&& a) a i) && _))
  rw [carryNext, Nat.testBit_and]
  cases a.testBit i <;> cases p.testBit i <;> simp

end Proof
