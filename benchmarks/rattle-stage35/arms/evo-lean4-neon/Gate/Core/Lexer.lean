import Gate.Types

namespace Gate.Core

@[inline] def isAsciiDigit (b : UInt8) : Bool :=
  0x30 ≤ b && b ≤ 0x39

@[inline] def isSpaceOrTab (b : UInt8) : Bool :=
  b == 0x20 || b == 0x09

@[inline] def isEmbeddedControlByte (b : UInt8) : Bool :=
  b ≤ 0x08 || b == 0x0B || b == 0x0C || (0x0E ≤ b && b ≤ 0x1F) || b == 0x7F

@[inline] def isLexControlByte (b : UInt8) : Bool :=
  b == 0x3C || -- '<'
  b == 0x28 || -- '('
  b == 0x29 || -- ')'
  b == 0x7B || -- '{'
  b == 0x7D || -- '}'
  b == 0x60 || -- '`'
  b == 0x24 || -- '$'
  b == 0x5C || -- '\'
  b == 0x0A || -- LF
  b == 0x0D    -- CR

def allDigitsLoop (bs : ByteArray) (i : Nat) : Bool :=
  if hi : i < bs.size then
    if isAsciiDigit bs[i] then allDigitsLoop bs (i + 1)
    else false
  else
    true
termination_by bs.size - i

def allDigits (bs : ByteArray) : Bool :=
  allDigitsLoop bs 0

def skipDigits (c : ByteArray) (j : Nat) : Nat :=
  if hj : j < c.size then
    if isAsciiDigit c[j] then skipDigits c (j + 1)
    else j
  else
    j
termination_by c.size - j

theorem skipDigits_ge (c : ByteArray) (j : Nat) : j ≤ skipDigits c j := by
  unfold skipDigits
  split
  · split
    · have ih := skipDigits_ge c (j + 1)
      omega
    · omega
  · omega
termination_by c.size - j

theorem skipDigits_le (c : ByteArray) (j : Nat) (hj : j ≤ c.size) : skipDigits c j ≤ c.size := by
  unfold skipDigits
  split
  · split
    · exact skipDigits_le c (j + 1) (by omega)
    · omega
  · omega
termination_by c.size - j

def skipSpaces (c : ByteArray) (j : Nat) : Nat :=
  if hj : j < c.size then
    if isSpaceOrTab c[j] then skipSpaces c (j + 1)
    else j
  else
    j
termination_by c.size - j

theorem skipSpaces_ge (c : ByteArray) (j : Nat) : j ≤ skipSpaces c j := by
  unfold skipSpaces
  split
  · split
    · have ih := skipSpaces_ge c (j + 1)
      omega
    · omega
  · omega
termination_by c.size - j

theorem skipSpaces_le (c : ByteArray) (j : Nat) (hj : j ≤ c.size) : skipSpaces c j ≤ c.size := by
  unfold skipSpaces
  split
  · split
    · exact skipSpaces_le c (j + 1) (by omega)
    · omega
  · omega
termination_by c.size - j

/-- BOUND(j) := j == n or c[j] in { SP, TAB, '|' } -/
def execBound (c : ByteArray) (j : Nat) : Bool :=
  if hj : j < c.size then
    let b := c[j]
    b == 0x20 || b == 0x09 || b == 0x7C
  else
    j == c.size

/-- Check whether `c[i .. i+9)` equals `"/dev/null"`. -/
def matchDevNull (c : ByteArray) (i : Nat) : Bool :=
  if h : i + 9 ≤ c.size then
    c[i]'(by omega) == 0x2F &&     -- '/'
    c[i + 1]'(by omega) == 0x64 && -- 'd'
    c[i + 2]'(by omega) == 0x65 && -- 'e'
    c[i + 3]'(by omega) == 0x76 && -- 'v'
    c[i + 4]'(by omega) == 0x2F && -- '/'
    c[i + 5]'(by omega) == 0x6E && -- 'n'
    c[i + 6]'(by omega) == 0x75 && -- 'u'
    c[i + 7]'(by omega) == 0x6C && -- 'l'
    c[i + 8]'(by omega) == 0x6C    -- 'l'
  else
    false

/-- Section 6.1 REDIR(c, s, allowFD) where c[s] == '>'. -/
def execRedir (c : ByteArray) (s : Nat) (allowFD : Bool) : Option Nat :=
  let i := s + 1
  if hi : i < c.size then
    if c[i] == 0x26 then -- '&'
      if !allowFD then
        none
      else
        let j := skipDigits c (i + 1)
        if j > i + 1 && execBound c j then some j else none
    else
      let i1 := if c[i] == 0x3E then i + 1 else i
      let i2 := skipSpaces c i1
      if matchDevNull c i2 && execBound c (i2 + 9) then
        some (i2 + 9)
      else
        none
  else
    none

theorem execRedir_gt {c : ByteArray} {s : Nat} {allowFD : Bool} {j : Nat}
    (h : execRedir c s allowFD = some j) : s < j ∧ j ≤ c.size := by
  unfold execRedir at h
  dsimp only at h
  by_cases hi : s + 1 < c.size
  · simp only [hi, ↓reduceDIte] at h
    by_cases hamp : (c[s + 1] == 0x26) = true
    · simp only [hamp, ↓reduceIte] at h
      cases allowFD
      · simp at h
      · simp only [Bool.not_true, Bool.false_eq_true, ↓reduceIte] at h
        by_cases hcond : (skipDigits c (s + 1 + 1) > s + 1 + 1 && execBound c (skipDigits c (s + 1 + 1))) = true
        · simp only [hcond, ↓reduceIte, Option.some.injEq] at h
          subst h
          have hle := skipDigits_le c (s + 1 + 1) (by omega)
          have hgt : s + 1 + 1 < skipDigits c (s + 1 + 1) :=
            decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp hcond).1
          omega
        · simp only [hcond, Bool.false_eq_true, ↓reduceIte] at h
          simp at h
    · simp only [hamp, Bool.false_eq_true, ↓reduceIte] at h
      generalize hi1 : (if c[s + 1] == 0x3E then s + 1 + 1 else s + 1) = i1 at h
      generalize hi2 : skipSpaces c i1 = i2 at h
      have hge : i1 ≤ i2 := hi2 ▸ skipSpaces_ge c i1
      have hi1_ge : s + 1 ≤ i1 := by
        rw [← hi1]; split <;> omega
      by_cases hcond : (matchDevNull c i2 && execBound c (i2 + 9)) = true
      · simp only [hcond, ↓reduceIte, Option.some.injEq] at h
        subst h
        have hm : matchDevNull c i2 = true := ((Bool.and_eq_true _ _).mp hcond).1
        unfold matchDevNull at hm
        split at hm
        · omega
        · simp at hm
      · simp only [hcond, Bool.false_eq_true, ↓reduceIte] at h
        simp at h
  · simp [hi] at h

@[inline] def prevIsEq (c : ByteArray) (i : Nat) : Bool :=
  if h0 : 0 < i then
    if h1 : i - 1 < c.size then
      c[i - 1] == 0x3D
    else false
  else false

/-- Tail-recursive Section 6.1 lexer loop. -/
def execLexLoop (c : ByteArray) (i : Nat)
    (segsRev : List (List ByteArray)) (segRev : List ByteArray)
    (tok : ByteArray) (inTok quoted : Bool) (q : UInt8) (expand : Bool) : LexResult :=
  if hi : i < c.size then
    let b := c[i]
    if isEmbeddedControlByte b then
      .err .lexControlChar b
    else if q != 0 then
      if q == 0x22 && b == 0x5C then
        if h1 : i + 1 < c.size then
          let nb := c[i + 1]
          if nb == 0x22 then
            .err .escapedDquote 0x00
          else if nb == 0x5C then
            execLexLoop c (i + 2) segsRev segRev (tok.push 0x5C) true quoted q expand
          else
            execLexLoop c (i + 1) segsRev segRev (tok.push 0x5C) true quoted q expand
        else
          execLexLoop c (i + 1) segsRev segRev (tok.push 0x5C) true quoted q expand
      else if b == q then
        execLexLoop c (i + 1) segsRev segRev tok inTok quoted 0 expand
      else if q == 0x22 && (b == 0x24 || b == 0x60) then
        .err .dquoteExpansion b
      else
        execLexLoop c (i + 1) segsRev segRev (tok.push b) true quoted q expand
    else
      if b == 0x27 || b == 0x22 then
        execLexLoop c (i + 1) segsRev segRev tok true true b expand
      else if isSpaceOrTab b then
        if inTok then
          execLexLoop c (i + 1) segsRev (tok :: segRev) ByteArray.empty false false 0 expand
        else
          execLexLoop c (i + 1) segsRev segRev tok false false 0 expand
      else if b == 0x26 then
        if h1 : i + 1 < c.size then
          if c[i + 1] == 0x3E then
            match hr : execRedir c (i + 1) false with
            | some j =>
              have hgt : i + 1 < j := (execRedir_gt hr).1
              let segRev' := if inTok then tok :: segRev else segRev
              execLexLoop c j segsRev segRev' ByteArray.empty false false 0 expand
            | none => .err .ampersand 0x00
          else .err .ampersand 0x00
        else .err .ampersand 0x00
      else if b == 0x3B then
        .err .semicolon 0x00
      else if b == 0x7C then
        let segRev' := if inTok then tok :: segRev else segRev
        if segRev'.isEmpty then
          .err .emptyStage 0x00
        else
          execLexLoop c (i + 1) (segRev'.reverse :: segsRev) [] ByteArray.empty false false 0 expand
      else if b == 0x3E then
        if quoted || !allDigits tok then
          .err .redirect 0x00
        else
          match hr : execRedir c i true with
          | none => .err .redirect 0x00
          | some j =>
            have hgt : i < j := (execRedir_gt hr).1
            execLexLoop c j segsRev segRev ByteArray.empty false false 0 expand
      else if b == 0x23 then
        if !inTok then
          .err .comment 0x00
        else
          execLexLoop c (i + 1) segsRev segRev (tok.push b) true quoted 0 expand
      else if isLexControlByte b then
        .err .control b
      else
        let expand' :=
          expand ||
          b == 0x2A || b == 0x3F || b == 0x5B ||
          (b == 0x7E && (!inTok || prevIsEq c i))
        execLexLoop c (i + 1) segsRev segRev (tok.push b) true quoted 0 expand'
  else
    if q != 0 then
      .err .unterminatedQuote 0x00
    else
      let segRev' := if inTok then tok :: segRev else segRev
      if !segRev'.isEmpty then
        let segs := (segRev'.reverse :: segsRev).reverse
        if expand then .err .pathExpansion 0x00 else .ok segs
      else if !segsRev.isEmpty then
        .err .emptyFinalStage 0x00
      else if expand then
        .err .pathExpansion 0x00
      else
        .ok []
termination_by c.size - i

/-- Section 6.1 LexCommand. -/
def execLexCommand (c : ByteArray) : LexResult :=
  execLexLoop c 0 [] [] ByteArray.empty false false 0 false

/-- Total token count across all segments. -/
def countTotalTokens (segs : List (List ByteArray)) : Nat :=
  segs.foldl (fun acc seg => acc + seg.length) 0

/-- Output cap check for successful lex (Section 7.3). -/
def execCheckSegLimits (segs : List (List ByteArray)) : Bool :=
  segs.length ≤ maxSegments && countTotalTokens segs ≤ maxTotalTokens

end Gate.Core
