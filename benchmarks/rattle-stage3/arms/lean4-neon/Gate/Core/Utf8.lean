import Gate.Core.Lower

namespace Gate.Core

@[inline] def isContByte (b : UInt8) : Bool :=
  0x80 ≤ b && b ≤ 0xBF

/-- Decode one RFC 3629 UTF-8 scalar at index `i < bs.size`.
    Returns `some (scalar, nextIdx)` with `i < nextIdx ≤ bs.size`, or `none` if invalid. -/
def decodeUtf8Step (bs : ByteArray) (i : Nat) (hi : i < bs.size) : Option (UInt32 × Nat) :=
  let b0 := bs[i]
  if b0 < 0x80 then
    some (b0.toUInt32, i + 1)
  else if 0xC2 ≤ b0 && b0 ≤ 0xDF then
    if h1 : i + 1 < bs.size then
      let b1 := bs[i + 1]
      if isContByte b1 then
        let c := ((b0 &&& 0x1F).toUInt32 <<< 6) ||| (b1 &&& 0x3F).toUInt32
        some (c, i + 2)
      else none
    else none
  else if 0xE0 ≤ b0 && b0 ≤ 0xEF then
    if h2 : i + 2 < bs.size then
      let b1 := bs[i + 1]
      let b2 := bs[i + 2]
      let b1Ok :=
        if b0 == 0xE0 then 0xA0 ≤ b1 && b1 ≤ 0xBF
        else if b0 == 0xED then 0x80 ≤ b1 && b1 ≤ 0x9F
        else isContByte b1
      if b1Ok && isContByte b2 then
        let c := ((b0 &&& 0x0F).toUInt32 <<< 12) |||
                 ((b1 &&& 0x3F).toUInt32 <<< 6) |||
                 (b2 &&& 0x3F).toUInt32
        some (c, i + 3)
      else none
    else none
  else if 0xF0 ≤ b0 && b0 ≤ 0xF4 then
    if h3 : i + 3 < bs.size then
      let b1 := bs[i + 1]
      let b2 := bs[i + 2]
      let b3 := bs[i + 3]
      let b1Ok :=
        if b0 == 0xF0 then 0x90 ≤ b1 && b1 ≤ 0xBF
        else if b0 == 0xF4 then 0x80 ≤ b1 && b1 ≤ 0x8F
        else isContByte b1
      if b1Ok && isContByte b2 && isContByte b3 then
        let c := ((b0 &&& 0x07).toUInt32 <<< 18) |||
                 ((b1 &&& 0x3F).toUInt32 <<< 12) |||
                 ((b2 &&& 0x3F).toUInt32 <<< 6) |||
                 (b3 &&& 0x3F).toUInt32
        some (c, i + 4)
      else none
    else none
  else
    none

theorem decodeUtf8Step_gt {bs : ByteArray} {i : Nat} {hi : i < bs.size} {c : UInt32} {j : Nat}
    (h : decodeUtf8Step bs i hi = some (c, j)) : i < j ∧ j ≤ bs.size := by
  unfold decodeUtf8Step at h
  dsimp only at h
  by_cases h0 : bs[i] < 0x80
  · simp [h0] at h; omega
  · simp only [h0, ↓reduceIte] at h
    by_cases h1 : (0xC2 ≤ bs[i] && bs[i] ≤ 0xDF) = true
    · simp only [h1, ↓reduceIte] at h
      split at h
      · simp at h; omega
      · simp at h
    · simp only [h1, Bool.false_eq_true, ↓reduceIte] at h
      by_cases h2 : (0xE0 ≤ bs[i] && bs[i] ≤ 0xEF) = true
      · simp only [h2, ↓reduceIte] at h
        split at h
        · simp at h; omega
        · simp at h
      · simp only [h2, Bool.false_eq_true, ↓reduceIte] at h
        by_cases h3 : (0xF0 ≤ bs[i] && bs[i] ≤ 0xF4) = true
        · simp only [h3, ↓reduceIte] at h
          split at h
          · simp at h; omega
          · simp at h
        · simp only [h3, Bool.false_eq_true, ↓reduceIte] at h
          simp at h

/-- Tail-recursive RFC 3629 UTF-8 validator. -/
def execIsValidUtf8Loop (bs : ByteArray) (i : Nat) : Bool :=
  if hi : i < bs.size then
    match h : decodeUtf8Step bs i hi with
    | none => false
    | some (_, j) =>
      have : i < j := (decodeUtf8Step_gt h).1
      execIsValidUtf8Loop bs j
  else
    true
termination_by bs.size - i

def execIsValidUtf8 (bs : ByteArray) : Bool :=
  execIsValidUtf8Loop bs 0

/-- Append UTF-16 folded units for one decoded scalar. -/
@[inline] def pushFoldedScalar (acc : Array UInt16) (c : UInt32) : Array UInt16 :=
  if c ≤ 0xFFFF then
    acc.push (execLower c.toUInt16)
  else
    let cp : UInt32 := c - 0x10000
    let hi : UInt16 := ((0xD800 : UInt32) + (cp >>> 10)).toUInt16
    let lo : UInt16 := ((0xDC00 : UInt32) + (cp &&& 0x3FF)).toUInt16
    (acc.push hi).push lo

/-- Tail-recursive UTF-8 -> KEY(s) (folded UTF-16 code units). Returns `none` iff invalid UTF-8. -/
def execKeyLoop (bs : ByteArray) (i : Nat) (acc : Array UInt16) : Option (Array UInt16) :=
  if hi : i < bs.size then
    match h : decodeUtf8Step bs i hi with
    | none => none
    | some (c, j) =>
      have : i < j := (decodeUtf8Step_gt h).1
      execKeyLoop bs j (pushFoldedScalar acc c)
  else
    some acc
termination_by bs.size - i

def execKey (bs : ByteArray) : Option (Array UInt16) :=
  execKeyLoop bs 0 (Array.mkEmpty bs.size)

/-- Exact blank whitespace predicate from Section 3. -/
@[inline] def isBlankScalar (c : UInt32) : Bool :=
  (0x0009 ≤ c && c ≤ 0x000D) ||
  c == 0x0020 ||
  c == 0x0085 ||
  c == 0x00A0 ||
  c == 0x1680 ||
  (0x2000 ≤ c && c ≤ 0x200A) ||
  c == 0x2028 ||
  c == 0x2029 ||
  c == 0x202F ||
  c == 0x205F ||
  c == 0x3000

/-- Tail-recursive blank check (returns `false` on invalid UTF-8 or any non-blank scalar). -/
def execIsBlankLoop (bs : ByteArray) (i : Nat) : Bool :=
  if hi : i < bs.size then
    match h : decodeUtf8Step bs i hi with
    | none => false
    | some (c, j) =>
      if isBlankScalar c then
        have : i < j := (decodeUtf8Step_gt h).1
        execIsBlankLoop bs j
      else
        false
  else
    true
termination_by bs.size - i

def execIsBlank (bs : ByteArray) : Bool :=
  execIsBlankLoop bs 0

end Gate.Core
