import Gate.Table
import Gate.Types
/-!
# Formal specification, part 1: the named predicates

UTF-8, `UNITS`, `LOWER`, `KEY`, blank (section 3), `MATCH`, `ANY` (section 4 as changed by step D1), `PROT` (section 5.2)
`LEX` (section 6.1) and the wire encodings (section 7.1).
Nothing here refers to the executable core (`Gate.Core`).
-/
namespace Gate.Spec

/-- ASCII text as bytes (used for literals and examples only). -/
def ascii (s : String) : Bytes := s.toList.map fun c => UInt8.ofNat c.toNat

/-! ## Section 3: UTF-8, units, lower, key, blank -/

/-- `10xxxxxx` -/
def isCont (b : UInt8) : Bool := b.toNat / 64 == 2
/-- the six payload bits of a continuation byte -/
def low6 (b : UInt8) : Nat := b.toNat % 64

/-- Decode RFC 3629 UTF-8 to scalar values. `none` when the string is not well formed: wrong bit
pattern, not the shortest form, a surrogate, or above U+10FFFF. -/
def scalars : Bytes → Option (List Nat)
  | [] => some []
  | a :: r =>
    let x := a.toNat
    if x < 0x80 then (scalars r).map (x :: ·)                               -- 0xxxxxxx
    else match r with
    | [] => none
    | b :: r =>
      if x / 32 = 6 then                                                    -- 110xxxxx 10xxxxxx
        let v := (x % 32) * 64 + low6 b
        if isCont b ∧ 0x80 ≤ v then (scalars r).map (v :: ·) else none
      else match r with
      | [] => none
      | c :: r =>
        if x / 16 = 14 then                                                 -- 1110xxxx + 2
          let v := (x % 16) * 4096 + low6 b * 64 + low6 c
          if isCont b ∧ isCont c ∧ 0x800 ≤ v ∧ ¬(0xD800 ≤ v ∧ v ≤ 0xDFFF) then
            (scalars r).map (v :: ·) else none
        else match r with
        | [] => none
        | d :: r =>
          if x / 8 = 30 then                                                -- 11110xxx + 3
            let v := (x % 8) * 262144 + low6 b * 4096 + low6 c * 64 + low6 d
            if isCont b ∧ isCont c ∧ isCont d ∧ 0x10000 ≤ v ∧ v ≤ 0x10FFFF then
              (scalars r).map (v :: ·) else none
          else none

def ValidUtf8 (s : Bytes) : Prop := (scalars s).isSome
instance (s : Bytes) : Decidable (ValidUtf8 s) := inferInstanceAs (Decidable (_ = true))

/-- UTF-16 encoding of one scalar. -/
def units1 (c : Nat) : List Nat :=
  if c ≤ 0xFFFF then [c]
  else [0xD800 + (c - 0x10000) / 1024, 0xDC00 + (c - 0x10000) % 1024]

/-- `LOWER(u)`, the four bullets of section 3 in order. -/
def lower (u : Nat) : Nat :=
  if u = 0x0130 then u
  else if 0xD800 ≤ u ∧ u ≤ 0xDFFF then u
  else match lowerTable.find? (fun row => row.1 == u) with
    | some row => row.2
    | none => u

/-- `KEY(s)`. Only used on valid UTF-8 (`[]` otherwise). -/
def key (s : Bytes) : List Nat := (((scalars s).getD []).flatMap units1).map lower

def isBlankScalar (c : Nat) : Bool :=
  (0x9 ≤ c && c ≤ 0xD) || c == 0x20 || c == 0x85 || c == 0xA0 || c == 0x1680 ||
  (0x2000 ≤ c && c ≤ 0x200A) || c == 0x2028 || c == 0x2029 || c == 0x202F || c == 0x205F ||
  c == 0x3000

def Blank (s : Bytes) : Prop := ((scalars s).getD []).all isBlankScalar = true
instance (s : Bytes) : Decidable (Blank s) := inferInstanceAs (Decidable (_ = true))

/-! ## Section 4: glob matching -/

inductive Tok where
  | dstar | star | qmark | lit (u : Nat)
deriving DecidableEq, Repr

/-- Tokenize a key: `*` is 0x2A, `?` is 0x3F. -/
def tokenize : List Nat → List Tok
  | [] => []
  | [u] => [if u = 0x2A then .star else if u = 0x3F then .qmark else .lit u]
  | u :: v :: r =>
    if u = 0x2A then
      if v = 0x2A then .dstar :: tokenize r else .star :: tokenize (v :: r)
    else if u = 0x3F then .qmark :: tokenize (v :: r)
    else .lit u :: tokenize (v :: r)

/-- `k` is in the language of the token (`/` is 0x2F, `LF` is 0x0A). -/
def inLang : Tok → List Nat → Bool
  | .lit u, k => k == [u]
  | .qmark, k => k.length == 1 && k.all (· != 0x2F)
  | .star, k => k.all (· != 0x2F)
  | .dstar, k => k.all (· != 0x0A)

/-- `L(T)`: `k` is a concatenation of one sequence from each token's language, in order: some
first piece `k.take i` is in the first language and the rest `k.drop i` matches the rest. -/
def matchToks : List Tok → List Nat → Bool
  | [], k => k.isEmpty
  | t :: ts, k => (List.range (k.length + 1)).any fun i =>
      inLang t (k.take i) && matchToks ts (k.drop i)

/-- Step D1: `U` when `T = U ++ [LIT(0x2F), DSTAR]` with at least one token in `U`. -/
def subtreePrefix (ts : List Tok) : Option (List Tok) :=
  if 2 < ts.length ∧ ts.drop (ts.length - 2) = [.lit 0x2F, .dstar] then some (ts.take (ts.length - 2))
  else none

/-- `k` belongs to `A(T)` of step D1: `L(T)`, together with `L(U)` for an eligible suffix. -/
def accepts (ts : List Tok) (k : List Nat) : Bool :=
  matchToks ts k || match subtreePrefix ts with
    | some u => matchToks u k
    | none => false

/-- `MATCH(glob, s)`: `KEY(s)` is in `A(T)`, or is so without one final `LF`. -/
def glob (g s : Bytes) : Bool :=
  let ts := tokenize (key g)
  let k := key s
  accepts ts k || (k.getLast? == some 0x0A && accepts ts k.dropLast)

/-- `ANY(list, s)` -/
def any (l : List Bytes) (s : Bytes) : Bool := l.any (glob · s)

/-! ## Section 5.2: `PROT` -/

def PROT (pol : Policy) (s : Bytes) : Bool :=
  !(pol.safe.any fun e => key s == e.map UInt8.toNat) && any pol.prot s

/-! ## Section 6.1: the lexer, a transcription of the pseudo-code (with step D3) -/

inductive LexErr where
  | escapedDquote | dquoteExpansion (b : UInt8) | ampersand | semicolon | emptyStage | redirect
  | comment | control (b : UInt8) | unterminatedQuote | emptyFinalStage | pathExpansion
  | lexControlChar (b : UInt8)
deriving DecidableEq, Repr

/-- wire byte and detail byte -/
def LexErr.wire : LexErr → UInt8 × UInt8
  | escapedDquote => (0x01, 0) | dquoteExpansion b => (0x02, b) | ampersand => (0x03, 0)
  | semicolon => (0x04, 0) | emptyStage => (0x05, 0) | redirect => (0x06, 0)
  | comment => (0x07, 0) | control b => (0x08, b) | unterminatedQuote => (0x09, 0)
  | emptyFinalStage => (0x0A, 0) | pathExpansion => (0x0B, 0)
  | lexControlChar b => (0x0C, b)

def isDigit (b : UInt8) : Bool := 0x30 ≤ b && b ≤ 0x39
def isSpTab (b : UInt8) : Bool := b == 0x20 || b == 0x09

/-- Step D3: `00..08`, `0B..0C`, `0E..1F` or `7F`. -/
def isLexControlChar (b : UInt8) : Bool :=
  b ≤ 0x08 || (0x0B ≤ b && b ≤ 0x0C) || (0x0E ≤ b && b ≤ 0x1F) || b == 0x7F

/-- `while j < n and p(c[j]): j := j+1`, returning `j` -/
def skip (c : Bytes) (p : UInt8 → Bool) (j : Nat) : Nat := j + ((c.drop j).takeWhile p).length

/-- `BOUND(j)` -/
def bound (c : Bytes) (j : Nat) : Bool :=
  match c[j]? with
  | none => true
  | some b => isSpTab b || b == 0x7C

/-- `REDIR(c, s, allowFD)`; `c[s]` is `>` -/
def redir (c : Bytes) (s : Nat) (allowFD : Bool) : Option Nat :=
  let i := s + 1
  if c[i]? = some 0x26 then
    if allowFD then
      let j := skip c isDigit (i + 1)
      if j > i + 1 ∧ bound c j then some j else none
    else none
  else
    let i := if c[i]? = some 0x3E then i + 1 else i
    let i := skip c isSpTab i
    if (c.drop i).take 9 = [0x2F, 0x64, 0x65, 0x76, 0x2F, 0x6E, 0x75, 0x6C, 0x6C] ∧ bound c (i + 9)
    then some (i + 9) else none

structure LexState where
  segs : List (List Bytes) := []
  seg : List Bytes := []
  tok : Bytes := []
  inTok : Bool := false
  quoted : Bool := false
  q : Option UInt8 := none
  expand : Bool := false
  i : Nat := 0

/-- `END()` -/
def LexState.fin (s : LexState) : LexState :=
  if s.inTok then { s with seg := s.seg ++ [s.tok], tok := [], inTok := false, quoted := false }
  else s

/-- One iteration of the `while` loop, `b = c[s.i]`; the test of step D3 comes before any branch. -/
def lexStep (c : Bytes) (s : LexState) (b : UInt8) : Except LexErr LexState :=
  let next := c[s.i + 1]?
  if isLexControlChar b then .error (.lexControlChar b)
  else match s.q with
  | some q =>
    if q = 0x22 ∧ b = 0x5C ∧ next = some 0x22 then .error .escapedDquote
    else
      let i := if q = 0x22 ∧ b = 0x5C ∧ next = some 0x5C then s.i + 1 else s.i
      if b = q then .ok { s with q := none, i := i + 1 }
      else if q = 0x22 ∧ (b = 0x24 ∨ b = 0x60) then .error (.dquoteExpansion b)
      else .ok { s with tok := s.tok ++ [b], inTok := true, i := i + 1 }
  | none =>
    if b = 0x27 ∨ b = 0x22 then
      .ok { s with q := some b, inTok := true, quoted := true, i := s.i + 1 }
    else if isSpTab b then .ok { s.fin with i := s.i + 1 }
    else if b = 0x26 then
      match (if next = some 0x3E then redir c (s.i + 1) false else none) with
      | some j => .ok { s.fin with i := j }
      | none => .error .ampersand
    else if b = 0x3B then .error .semicolon
    else if b = 0x7C then
      let s := s.fin
      if s.seg = [] then .error .emptyStage
      else .ok { s with segs := s.segs ++ [s.seg], seg := [], i := s.i + 1 }
    else if b = 0x3E then
      if s.quoted ∨ s.tok.any (fun d => !isDigit d) then .error .redirect
      else match redir c s.i true with
        | none => .error .redirect
        | some j => .ok { s with tok := [], inTok := false, i := j }
    else if b = 0x23 then
      if !s.inTok then .error .comment
      else .ok { s with tok := s.tok ++ [b], i := s.i + 1 }
    else if b ∈ [0x3C, 0x28, 0x29, 0x7B, 0x7D, 0x60, 0x24, 0x5C, 0x0A, 0x0D] then
      .error (.control b)
    else
      let exp := b ∈ [0x2A, 0x3F, 0x5B] ∨ (b = 0x7E ∧ (!s.inTok ∨ c[s.i - 1]? = some 0x3D))
      .ok { s with expand := s.expand || exp, tok := s.tok ++ [b], inTok := true, i := s.i + 1 }

/-- `while i < n`. Every iteration advances `i`, so `n` iterations are enough. -/
def lexLoop (c : Bytes) : Nat → LexState → Except LexErr LexState
  | 0, s => .ok s
  | fuel + 1, s =>
    match c[s.i]? with
    | none => .ok s
    | some b => (lexStep c s b).bind (lexLoop c fuel)

/-- The checks after the loop. -/
def lexEnd (s : LexState) : Except LexErr (List (List Bytes)) :=
  if s.q ≠ none then .error .unterminatedQuote
  else
    let s := s.fin
    if s.seg = [] ∧ s.segs ≠ [] then .error .emptyFinalStage
    else if s.expand then .error .pathExpansion
    else .ok (if s.seg = [] then s.segs else s.segs ++ [s.seg])

/-- `LEX(c)` -/
def lex (c : Bytes) : Except LexErr (List (List Bytes)) := (lexLoop c c.length {}).bind lexEnd

/-! ## Section 7.1: wire encodings (`u16` big-endian, `bytes`, `list(T)`) -/

def u16 (n : Nat) : Bytes := [UInt8.ofNat (n / 256), UInt8.ofNat (n % 256)]
def encBytes (s : Bytes) : Bytes := u16 s.length ++ s
def encList {α} (f : α → Bytes) (l : List α) : Bytes := u16 l.length ++ l.flatMap f

end Gate.Spec
