import Gate.Core
import Gate.Spec.Base
/-! Core wire decoding inverts the encodings of section 7.1. -/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate

theorem splitAt_eq (n : Nat) (acc s : Bytes) :
    Core.splitAt n acc s =
      if n ≤ s.length then some (acc.reverse ++ s.take n, s.drop n) else none := by
  fun_induction Core.splitAt n acc s
  · simp
  · simp
  · rename_i ih; rw [ih]; simp

theorem u16_value {n : Nat} (h : n < 65536) :
    (UInt8.ofNat (n / 256)).toNat * 256 + (UInt8.ofNat (n % 256)).toNat = n := by
  simp only [UInt8.toNat_ofNat']; omega

theorem u16_bytes (a b : UInt8) : Spec.u16 (a.toNat * 256 + b.toNat) = [a, b] := by
  have ha := a.toNat_lt
  have hb := b.toNat_lt
  have h1 : (a.toNat * 256 + b.toNat) / 256 = a.toNat := by omega
  have h2 : (a.toNat * 256 + b.toNat) % 256 = b.toNat := by omega
  simp [Spec.u16, h1, h2]

/-! ### Encode, then decode -/

theorem getBytes_enc {x : Bytes} (h : x.length < 65536) (r : Bytes) :
    Core.getBytes (Spec.encBytes x ++ r) = some (x, r) := by
  simp only [Spec.encBytes, Spec.u16, List.cons_append, List.nil_append, Core.getBytes,
    u16_value h, splitAt_eq]
  simp

theorem getMany_enc : ∀ (l : List Bytes) (acc : List Bytes) (r : Bytes),
    (∀ x ∈ l, x.length < 65536) →
    Core.getMany l.length acc (l.flatMap Spec.encBytes ++ r) = some (acc.reverse ++ l, r)
  | [], acc, r, _ => by simp [Core.getMany]
  | x :: l, acc, r, h => by
    have hx := h x (by simp)
    simp only [List.length_cons, List.flatMap_cons, List.append_assoc, Core.getMany,
      getBytes_enc hx]
    rw [getMany_enc l (x :: acc) r fun y hy => h y (by simp [hy])]
    simp

theorem getList_enc {l : List Bytes} (hl : l.length < 65536) (h : ∀ x ∈ l, x.length < 65536)
    (r : Bytes) : Core.getList (Spec.encList Spec.encBytes l ++ r) = some (l, r) := by
  simp only [Spec.encList, Spec.u16, List.cons_append, List.nil_append, Core.getList, u16_value hl]
  simpa using getMany_enc l [] r h

/-! ### Decode, then encode -/

theorem getBytes_inv {s x r : Bytes} (h : Core.getBytes s = some (x, r)) :
    s = Spec.encBytes x ++ r ∧ x.length < 65536 := by
  unfold Core.getBytes at h
  split at h
  · rename_i a b t
    rw [splitAt_eq] at h
    split at h
    · rename_i hl
      simp only [Option.some.injEq, Prod.mk.injEq, List.reverse_nil, List.nil_append] at h
      obtain ⟨rfl, rfl⟩ := h
      have ha := a.toNat_lt
      have hb := b.toNat_lt
      have hlen : (t.take (a.toNat * 256 + b.toNat)).length = a.toNat * 256 + b.toNat := by
        rw [List.length_take]; omega
      refine ⟨?_, by omega⟩
      rw [Spec.encBytes, hlen, u16_bytes]
      simp
    · simp at h
  · simp at h

/-! ### Class list -/

/-- No write class was found: there is none. -/
theorem lastWrite_none : ∀ (cls : Bytes) (k : Nat) (b : Option Nat),
    Core.lastWrite k b cls = none → b = none ∧ ∀ c ∈ cls, ¬(c = 1 ∨ c = 2)
  | [], _, _, h => by simpa [Core.lastWrite] using h
  | c :: cs, k, b, h => by
    rw [Core.lastWrite] at h
    obtain ⟨h1, h2⟩ := lastWrite_none cs _ _ h
    split at h1
    · simp at h1
    · rename_i hc
      refine ⟨h1, ?_⟩
      intro x hx
      rcases List.mem_cons.1 hx with rfl | hx
      · simpa using hc
      · exact h2 x hx

end Gate.Proof
