import Std.Data.HashMap
import Gate.Table
import Gate.Types
/-!
# The executable core

`Gate.gate : ByteArray → ByteArray` maps one frame body to one response body. Every definition is
total and every recursion over request data is a tail call.
-/
namespace Gate.Core

/-! ## Text: UTF-8, UTF-16 units, case folding -/

@[inline] def isTail (b : UInt8) : Bool := 0x80 ≤ b && b ≤ 0xBF

/-- UTF-8 decoder over the byte ranges of RFC 3629 section 4; `acc` holds the scalars in reverse. -/
def decodeGo (acc : List Nat) : Bytes → Option (List Nat)
  | [] => some acc.reverse
  | a :: r =>
    if a < 0x80 then decodeGo (a.toNat :: acc) r
    else if a < 0xC2 then none
    else match r with
    | [] => none
    | b :: r =>
      if a < 0xE0 then
        if isTail b then decodeGo (((a.toNat - 0xC0) * 64 + (b.toNat - 0x80)) :: acc) r else none
      else match r with
      | [] => none
      | c :: r =>
        if a < 0xF0 then
          if isTail b && isTail c && (a != 0xE0 || 0xA0 ≤ b) && (a != 0xED || b < 0xA0) then
            decodeGo ((((a.toNat - 0xE0) * 64 + (b.toNat - 0x80)) * 64 + (c.toNat - 0x80)) :: acc) r
          else none
        else match r with
        | [] => none
        | d :: r =>
          if a < 0xF5 && isTail b && isTail c && isTail d && (a != 0xF0 || 0x90 ≤ b)
              && (a != 0xF4 || b < 0x90) then
            decodeGo (((((a.toNat - 0xF0) * 64 + (b.toNat - 0x80)) * 64 + (c.toNat - 0x80)) * 64
              + (d.toNat - 0x80)) :: acc) r
          else none

def decode (s : Bytes) : Option (List Nat) := decodeGo [] s

/-- The case folding table as a hash map, built once at start-up. -/
def lowerMap : Std.HashMap Nat Nat := Std.HashMap.ofList lowerTable

@[inline] def lower (u : Nat) : Nat := lowerMap.getD u u

/-- Folded UTF-16 units of the scalars, in reverse. -/
def foldUnits (acc : List Nat) : List Nat → List Nat
  | [] => acc
  | c :: cs =>
    if c < 0x10000 then foldUnits (lower c :: acc) cs
    else foldUnits ((0xDC00 + c % 1024) :: (0xD7C0 + c / 1024) :: acc) cs

/-- The comparison key, `none` when the string is not valid UTF-8. -/
def keyOf (s : Bytes) : Option (List Nat) := (decode s).map fun cs => (foldUnits [] cs).reverse

def isBlank (cs : List Nat) : Bool :=
  cs.all fun c =>
    if c < 0x80 then c == 0x20 || (0x9 ≤ c && c ≤ 0xD)
    else c == 0x85 || c == 0xA0 || c == 0x1680 || (0x2000 ≤ c && c ≤ 0x200A) || c == 0x2028
      || c == 0x2029 || c == 0x202F || c == 0x205F || c == 0x3000

/-! ## Glob matching: a set of reachable positions as the bits of one number -/

/-- A subject string prepared for matching: bit `i` of `mask u` says that unit `i` is `u`. -/
structure Subject where
  len : Nat
  masks : Std.HashMap Nat Nat
  notSlash : Nat
  notLF : Nat
  /-- the last unit is `LF` -/
  endLF : Bool

def buildMasks (i : Nat) (m : Std.HashMap Nat Nat) : List Nat → Std.HashMap Nat Nat
  | [] => m
  | u :: us => buildMasks (i + 1) (m.insert u (m.getD u 0 ||| 1 <<< i)) us

def Subject.ofKey (k : List Nat) : Subject :=
  let n := k.length
  let m := buildMasks 0 ∅ k
  let all := 2 ^ n - 1
  let lf := m.getD 0x0A 0
  { len := n, masks := m, notSlash := all ^^^ m.getD 0x2F 0, notLF := all ^^^ lf,
    endLF := n != 0 && lf.testBit (n - 1) }

/-- Extend every position of `r` to the right through units in `mask`: one addition, the carries
run through the blocks of ones. -/
@[inline] def flood (r mask : Nat) : Nat :=
  let x := r &&& mask
  r ||| ((x + mask) ^^^ x ^^^ mask)

/-- Positions reachable from `r` by the glob units. -/
def runGlob (s : Subject) (r : Nat) : List Nat → Nat
  | [] => r
  | u :: us =>
    if r = 0 then 0
    else if u = 0x2A then
      match us with
      | [] => flood r s.notSlash
      | v :: vs =>
        if v = 0x2A then runGlob s (flood r s.notLF) vs
        else runGlob s (flood r s.notSlash) (v :: vs)
    else if u = 0x3F then runGlob s ((r &&& s.notSlash) <<< 1) us
    else runGlob s ((r &&& s.masks.getD u 0) <<< 1) us

/-- The part of a glob key in front of a final `/**`, when that part is not empty. -/
def subtreeRoot (k : List Nat) : Option (List Nat) :=
  match k.reverse with
  | 0x2A :: 0x2A :: 0x2F :: u :: us => some (u :: us).reverse
  | _ => none

/-- Prefixes of the subject that the glob accepts, a subtree root included. -/
def Subject.reach (s : Subject) (globKey : List Nat) : Nat :=
  match subtreeRoot globKey with
  | none => runGlob s 1 globKey
  | some u =>
    let r := runGlob s 1 u
    r ||| runGlob s r [0x2F, 0x2A, 0x2A]

def Subject.matches (s : Subject) (globKey : List Nat) : Bool :=
  let r := s.reach globKey
  r.testBit s.len || (s.endLF && r.testBit (s.len - 1))

def anyMatch (globs : List Bytes) (s : Subject) : Bool :=
  globs.any fun g => match keyOf g with
    | some k => s.matches k
    | none => false

def isProtected (pol : Policy) (k : List Nat) (s : Subject) : Bool :=
  anyMatch pol.prot s && !(pol.safe.any fun e => e.map UInt8.toNat == k)

/-! ## Path policy -/

/-- Close one path segment (`seg` reversed) against the stack (top first). -/
def pushSeg (seg : Bytes) (stack : List Bytes) : Option (List Bytes) :=
  match seg with
  | [] => some stack
  | [0x2E] => some stack
  | [0x2E, 0x2E] => match stack with
    | [] => none
    | _ :: st => some st
  | _ => some (seg :: stack)

def canonGo (seg : Bytes) (stack : List Bytes) : Bytes → Option (List Bytes)
  | [] => pushSeg seg stack
  | b :: r =>
    if b = 0x2F then match pushSeg seg stack with
      | none => none
      | some st => canonGo [] st r
    else canonGo (b :: seg) stack r

/-- Write the stack of reversed segments as a path. -/
def render (acc : Bytes) : List Bytes → Bytes
  | [] => acc
  | seg :: st => render (0x2F :: seg.reverseAux acc) st

def canon (p : Bytes) : Option Bytes :=
  match canonGo [] [] p with
  | none => none
  | some [] => some [0x2F]
  | some st => some (render [] st)

def isWild (b : UInt8) : Bool := b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D

/-- The rule decision for a canonical path, given its prepared key and the protected finding. -/
def decide (pol : Policy) (sc : Subject) (hit : Bool) : UInt8 :=
  if hit then 5
  else if anyMatch pol.deny sc then (if pol.allow.isEmpty then 8 else 7)
  else if anyMatch pol.globalDeny sc && !anyMatch pol.globalAllowOverride sc then 8
  else if !pol.allow.isEmpty && !anyMatch pol.allow sc then 6
  else 0

def evalPath (p : Bytes) (pol : Policy) : UInt8 × Bytes :=
  match p with
  | [] => (1, [])
  | b :: _ =>
    if b != 0x2F then (1, [])
    else match keyOf p with
    | none => (2, [])
    | some kp =>
      if p.any isWild then (3, [])
      else match canon p with
      | none => (4, [])
      | some c =>
        let kc := (keyOf c).getD []
        let sc := Subject.ofKey kc
        (decide pol sc (isProtected pol kc sc || isProtected pol kp (Subject.ofKey kp)), c)

/-! ## Command lexer -/

@[inline] def isDigit (b : UInt8) : Bool := 0x30 ≤ b && b ≤ 0x39
@[inline] def isSpTab (b : UInt8) : Bool := b == 0x20 || b == 0x09

/-- Accept when the input ends or a boundary byte follows. -/
def bound : Bytes → Option Bytes
  | [] => some []
  | b :: r => if isSpTab b || b == 0x7C then some (b :: r) else none

def devNull : Bytes := [0x2F, 0x64, 0x65, 0x76, 0x2F, 0x6E, 0x75, 0x6C, 0x6C]

/-- The redirection target after `>` and an optional second `>`. -/
def redirFile (r : Bytes) : Option Bytes :=
  let r := r.dropWhile isSpTab
  if r.take 9 = devNull then bound (r.drop 9) else none

/-- Reads a redirection after its first `>`; returns the input from the boundary on. -/
def redir (allowFD : Bool) : Bytes → Option Bytes
  | [] => none
  | b :: r =>
    if b = 0x26 then
      match allowFD, r with
      | true, d :: r => if isDigit d then bound (r.dropWhile isDigit) else none
      | _, _ => none
    else if b = 0x3E then redirFile r
    else redirFile (b :: r)

theorem bound_eq {r r' : Bytes} (h : bound r = some r') : r' = r := by
  unfold bound at h; split at h
  · simp_all
  · split at h <;> simp_all

theorem length_dropWhile_le (p : UInt8 → Bool) (l : Bytes) : (l.dropWhile p).length ≤ l.length :=
  (List.dropWhile_suffix p).length_le

theorem redirFile_length {r r' : Bytes} (h : redirFile r = some r') : r'.length ≤ r.length := by
  unfold redirFile at h
  simp only at h
  split at h
  · have := bound_eq h
    have h2 := length_dropWhile_le isSpTab r
    subst this; simp only [List.length_drop]; omega
  · simp at h

theorem redir_length {a : Bool} {r r' : Bytes} (h : redir a r = some r') : r'.length ≤ r.length := by
  unfold redir at h
  split at h
  · simp at h
  · split at h
    · split at h
      · split at h
        · have := bound_eq h
          subst this
          have h2 := length_dropWhile_le isDigit
          simp only [List.length_cons]
          exact Nat.le_trans (h2 _) (by omega)
        · simp at h
      · simp at h
    · split at h
      · have := redirFile_length h; simp only [List.length_cons]; omega
      · exact redirFile_length h

/-- Lexer registers. `segs`, `seg` and `tok` are reversed; `prev` is the previous raw byte. -/
structure St where
  segs : List (List Bytes)
  seg : List Bytes
  tok : Bytes
  inTok : Bool
  quoted : Bool
  expand : Bool
  prev : UInt8

/-- End the current token. -/
@[inline] def St.fin (s : St) : St :=
  if s.inTok then
    { s with seg := s.tok.reverse :: s.seg, tok := [], inTok := false, quoted := false }
  else s

/-- Errors are the wire code and its detail byte. -/
abbrev LexResult := Except (UInt8 × UInt8) (List (List Bytes))

def finish (s : St) : LexResult :=
  let s := s.fin
  match s.seg, s.segs with
  | [], _ :: _ => .error (0x0A, 0)
  | seg, segs =>
    if s.expand then .error (0x0B, 0)
    else .ok (if seg.isEmpty then segs else seg.reverse :: segs).reverse

def isControl (b : UInt8) : Bool :=
  b == 0x3C || b == 0x28 || b == 0x29 || b == 0x7B || b == 0x7D || b == 0x60 || b == 0x24
    || b == 0x5C || b == 0x0A || b == 0x0D

/-- Control bytes that the lexer refuses in every mode: C0 without TAB, LF, CR, and DEL. -/
def isForbidden (b : UInt8) : Bool :=
  if b < 0x20 then !(b == 0x09 || b == 0x0A || b == 0x0D) else b == 0x7F

mutual
/-- Outside quotes. -/
def lexPlain (s : St) (input : Bytes) : LexResult :=
  match input with
  | [] => finish s
  | b :: r =>
    if isForbidden b then .error (0x0C, b)
    else if b = 0x27 then lexSingle { s with inTok := true, quoted := true } r
    else if b = 0x22 then lexDouble { s with inTok := true, quoted := true } r
    else if isSpTab b then lexPlain { s.fin with prev := b } r
    else if b = 0x26 then
      match r with
      | [] => .error (0x03, 0)
      | g :: r' =>
        if g = 0x3E then
          match _h : redir false r' with
          | some r'' => lexPlain s.fin r''
          | none => .error (0x03, 0)
        else .error (0x03, 0)
    else if b = 0x3B then .error (0x04, 0)
    else if b = 0x7C then
      let s := s.fin
      if s.seg.isEmpty then .error (0x05, 0)
      else lexPlain { s with segs := s.seg.reverse :: s.segs, seg := [], prev := b } r
    else if b = 0x3E then
      if s.quoted || !s.tok.all isDigit then .error (0x06, 0)
      else match _h : redir true r with
        | some r' => lexPlain { s with tok := [], inTok := false } r'
        | none => .error (0x06, 0)
    else if b = 0x23 then
      if s.inTok then lexPlain { s with tok := b :: s.tok, prev := b } r else .error (0x07, 0)
    else if isControl b then .error (0x08, b)
    else
      let e := b == 0x2A || b == 0x3F || b == 0x5B || (b == 0x7E && (!s.inTok || s.prev == 0x3D))
      lexPlain { s with expand := s.expand || e, tok := b :: s.tok, inTok := true, prev := b } r
termination_by input.length
decreasing_by
  all_goals simp_wf
  all_goals first
    | omega
    | (have := redir_length _h; omega)

/-- Inside single quotes. -/
def lexSingle (s : St) (input : Bytes) : LexResult :=
  match input with
  | [] => .error (0x09, 0)
  | b :: r =>
    if isForbidden b then .error (0x0C, b)
    else if b = 0x27 then lexPlain { s with prev := b } r
    else lexSingle { s with tok := b :: s.tok } r
termination_by input.length

/-- Inside double quotes. -/
def lexDouble (s : St) (input : Bytes) : LexResult :=
  match input with
  | [] => .error (0x09, 0)
  | b :: r =>
    if isForbidden b then .error (0x0C, b)
    else if b = 0x22 then lexPlain { s with prev := b } r
    else if b = 0x5C then
      match r with
      | [] => lexDouble { s with tok := b :: s.tok } []
      | e :: r' =>
        if e = 0x22 then .error (0x01, 0)
        else if e = 0x5C then lexDouble { s with tok := b :: s.tok } r'
        else lexDouble { s with tok := b :: s.tok } (e :: r')
    else if b = 0x24 || b = 0x60 then .error (0x02, b)
    else lexDouble { s with tok := b :: s.tok } r
termination_by input.length
end

def lex (cmd : Bytes) : LexResult := lexPlain ⟨[], [], [], false, false, false, 0⟩ cmd

/-! ## Wire decoding -/

/-- Split off `n` bytes. -/
def splitAt (n : Nat) (acc : Bytes) (s : Bytes) : Option (Bytes × Bytes) :=
  match n, s with
  | 0, s => some (acc.reverse, s)
  | _ + 1, [] => none
  | n + 1, b :: r => splitAt n (b :: acc) r

def getBytes : Bytes → Option (Bytes × Bytes)
  | a :: b :: r => splitAt (a.toNat * 256 + b.toNat) [] r
  | _ => none

def getMany (n : Nat) (acc : List Bytes) (s : Bytes) : Option (List Bytes × Bytes) :=
  match n with
  | 0 => some (acc.reverse, s)
  | n + 1 => match getBytes s with
    | none => none
    | some (x, r) => getMany n (x :: acc) r

def getList : Bytes → Option (List Bytes × Bytes)
  | a :: b :: r => getMany (a.toNat * 256 + b.toNat) [] r
  | _ => none

def decodePath (s : Bytes) : Option (Bytes × Policy) :=
  match getBytes s with
  | none => none
  | some (p, s) => match getList s with
  | none => none
  | some (prot, s) => match getList s with
  | none => none
  | some (safe, s) => match getList s with
  | none => none
  | some (gd, s) => match getList s with
  | none => none
  | some (go, s) => match getList s with
  | none => none
  | some (al, s) => match getList s with
  | some (dn, []) => some (p, ⟨prot, safe, gd, go, al, dn⟩)
  | _ => none

def decodeAgg (s : Bytes) : Option (Bytes × Bool × Bytes) :=
  match getBytes s with
  | some (cmd, hit :: a :: b :: cls) =>
    if cls.length = a.toNat * 256 + b.toNat && hit ≤ 1 && cls.all (· ≤ 5) then
      some (cmd, hit == 1, cls)
    else none
  | _ => none

/-! ## Limits and policy validity -/

def globsWithin (n : Nat) (l : List Bytes) : Bool := l.all fun g => g.length ≤ n

def pathLimits (p : Bytes) (pol : Policy) : Bool :=
  p.length ≤ 4096 &&
  pol.prot.length + pol.globalDeny.length + pol.globalAllowOverride.length + pol.allow.length
    + pol.deny.length ≤ 256 &&
  pol.safe.length ≤ 32 && globsWithin 256 pol.prot && globsWithin 256 pol.safe &&
  globsWithin 256 pol.globalDeny && globsWithin 256 pol.globalAllowOverride &&
  globsWithin 256 pol.allow && globsWithin 256 pol.deny

def globsValid (l : List Bytes) : Bool := l.all fun g => (decode g).isSome

def safeByte (b : UInt8) : Bool := 0x20 ≤ b && b ≤ 0x7E && (b < 0x41 || 0x5A < b)

def policyValid (pol : Policy) : Bool :=
  globsValid pol.prot && globsValid pol.globalDeny && globsValid pol.globalAllowOverride &&
  globsValid pol.allow && globsValid pol.deny && pol.safe.all fun e => e.all safeByte

def lexLimits (segs : List (List Bytes)) : Bool :=
  segs.length ≤ 64 && segs.foldl (fun n s => n + s.length) 0 ≤ 512

/-! ## Pipeline verdict -/

/-- Index of the last write class, counting from `k`. -/
def lastWrite (k : Nat) (best : Option Nat) : Bytes → Option Nat
  | [] => best
  | c :: cs => lastWrite (k + 1) (if c == 1 || c == 2 then some k else best) cs

def hi (n : Nat) : UInt8 := UInt8.ofNat (n / 256)
def lo (n : Nat) : UInt8 := UInt8.ofNat (n % 256)

/-- The verdict over the classes, one rule after the other: secret, then the raw hit, then deny,
then approval. -/
def judge (hit : Bool) (cls : Bytes) : Bytes :=
  match cls.findIdx? (· == 5) with
  | some k => [0, 0, 3, 1, 0, 0, hi k, lo k]
  | none =>
    if hit then [0, 0, 3, 1, 0, 0, 0xFF, 0xFF]
    else match cls.findIdx? (fun c => c == 3 || c == 4) with
    | some k => [0, 0, 3, 2, 0, 0, hi k, lo k]
    | none => match lastWrite 0 none cls with
      | some k => [0, 1, if cls.any (· == 2) then 2 else 1, 0, 0, 0, hi k, lo k]
      | none => [0, 2, 0, 0, 0, 0, 0xFF, 0xFF]

/-- A deny that no segment decided. -/
def denied (kind cause code : UInt8) : Bytes := [0, 0, 3, kind, cause, code, 0xFF, 0xFF]

def aggregate (cmd : Bytes) (hit : Bool) (cls : Bytes) : Bytes :=
  match decode cmd with
  | none => denied (if hit then 1 else 2) 1 0
  | some cs =>
    if isBlank cs then denied (if hit then 1 else 2) 2 0
    else match lex cmd with
    | .error (code, _) => denied (if hit || code == 0x0B then 1 else 2) 3 code
    | .ok [] => denied (if hit then 1 else 2) 4 0
    | .ok (seg :: segs) =>
      if !lexLimits (seg :: segs) then [3]
      else if cls.length != (seg :: segs).length then [5]
      else judge hit cls

/-! ## Responses -/

def putBytes (s : Bytes) : Bytes := hi s.length :: lo s.length :: s

def putSeg (seg : List Bytes) : Bytes := hi seg.length :: lo seg.length :: seg.flatMap putBytes

def respondPath (payload : Bytes) : Bytes :=
  match decodePath payload with
  | none => [1]
  | some (p, pol) =>
    if !pathLimits p pol then [3]
    else if !policyValid pol then [4]
    else match evalPath p pol with
      | (v, c) => 0 :: v :: putBytes c

def respondLex (payload : Bytes) : Bytes :=
  match getBytes payload with
  | some (cmd, []) =>
    if cmd.length > 24576 then [3]
    else match lex cmd with
      | .error (code, detail) => [0, code, detail]
      | .ok segs =>
        if !lexLimits segs then [3]
        else 0 :: 0 :: 0 :: hi segs.length :: lo segs.length :: segs.flatMap putSeg
  | _ => [1]

def respondAgg (payload : Bytes) : Bytes :=
  match decodeAgg payload with
  | none => [1]
  | some (cmd, hit, cls) =>
    if cmd.length > 24576 || cls.length > 64 then [3] else aggregate cmd hit cls

def respond (body : Bytes) : Bytes :=
  match body with
  | [] => [1]
  | op :: payload =>
    if op = 1 then respondPath payload
    else if op = 2 then respondLex payload
    else if op = 3 then respondAgg payload
    else [2]

end Gate.Core

/-- The core: one frame body in, one response body out. -/
def Gate.gate (body : ByteArray) : ByteArray := ⟨(Core.respond body.data.toList).toArray⟩
