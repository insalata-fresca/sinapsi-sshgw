import Gate.Table

abbrev B := UInt8
abbrev Bytes := List B
abbrev Rules := List Bytes
abbrev Segs := List Rules
abbrev Key := List Nat

def utf (s : Bytes) := String.fromUTF8? s.toByteArray
def valid (s : Bytes) := (utf s).isSome

def white (n : Nat) : Bool :=
  (9 ≤ n && n ≤ 13) || (8192 ≤ n && n ≤ 8202) ||
  [32,133,160,0x1680,8232,8233,8239,8287,12288].contains n

def blank (s : Bytes) : Bool :=
  ((utf s).getD "").toList.all fun c => white c.toNat

def units (c : Char) : Key :=
  let n := c.toNat
  if n ≤ 65535 then [n] else [55296 + (n-65536)/1024, 56320 + (n-65536)%1024]

def lower (n : Nat) := ((pages[n/256]?.getD []).lookup n).getD n
def key (s : Bytes) := (((utf s).getD "").toList.flatMap units).map lower

inductive Atom where
  | lit (u : Nat)
  | one
  | many (exceptUnit : Nat)
  deriving Repr

def tokenize : Key → List Atom
  | [] => []
  | 42::42::xs => .many 10 :: tokenize xs
  | 42::xs => .many 47 :: tokenize xs
  | 63::xs => .one :: tokenize xs
  | u::xs => .lit u :: tokenize xs

-- The predicate at position i says exactly the first i units can be
-- decomposed among the tokens so far. Repetition takes zero units or
-- extends a shorter such prefix by one permitted unit.
def repeatEnd (text : Key) (p : Nat → Bool) (x : Nat) : Nat → Bool
  | 0 => p 0
  | i+1 => p (i+1) || (repeatEnd text p x i && text[i]?.any (· != x))

def extend (text : Key) (p : Nat → Bool) : Atom → Nat → Bool
  | .lit x, i+1 => p i && text[i]? == some x
  | .one, i+1 => p i && text[i]?.any (· != 47)
  | .many x, i => repeatEnd text p x i
  | _, 0 => false

-- Only a nonempty U followed by literal slash and DSTAR contributes a second row.
def rootPrefix (ts : List Atom) : Option (List Atom) :=
  match ts.reverse with
  | .many 10 :: .lit 47 :: a :: rest => some (a :: rest).reverse
  | _ => none

def acceptedEnd (text : Key) (ts : List Atom) (i : Nat) : Bool :=
  let row := fun us : List Atom => us.foldl (extend text) (· == 0) i
  row ts || (rootPrefix ts).any row

def matchKey (glob text : Key) : Bool :=
  let ends := acceptedEnd text (tokenize glob)
  let n := text.length
  ends n || (text[n-1]? == some 10 && ends (n-1))

def anyRule (rs : Rules) (k : Key) := rs.any fun g => matchKey (key g) k

structure Policy where
  protect : Rules
  safe : Rules
  globalDeny : Rules
  override : Rules
  allow : Rules
  deny : Rules
  deriving Repr

def exempt (p : Policy) (k : Key) := p.safe.any fun s => s.map UInt8.toNat == k
def prot (p : Policy) (s : Bytes) := !exempt p (key s) && anyRule p.protect (key s)

def wild (s : Bytes) := s.any fun b => [42,63,91,93].contains b

def pushSeg (stack : Rules) (seg : Bytes) : Option Rules :=
  if seg == [] || seg == [46] then some stack
  else if seg == [46,46] then
    if stack.isEmpty then none else some stack.tail
  else some (seg :: stack)

def canonical (s : Bytes) : Option Bytes := do
  let stack ← (s.splitOn 47).foldlM pushSeg []
  return 47 :: (List.intercalate [47] stack.reverse)

inductive LexResult where
  | err (code detail : B)
  | ok (ss : Segs)
  deriving Repr, BEq

structure Cursor where
  segs : Segs := []
  seg : Rules := []
  tok : Bytes := []
  active : Bool := false
  quoted : Bool := false
  quote : B := 0
  expand : Bool := false
  prev : B := 0

def endToken (s : Cursor) : Cursor :=
  if s.active then {s with seg := s.tok.reverse :: s.seg, tok := [], active := false, quoted := false}
  else s

def endStage (s : Cursor) : Cursor := {s with segs := s.seg.reverse :: s.segs, seg := []}

def finish (s : Cursor) : LexResult :=
  if s.quote != 0 then .err 9 0 else
  let t := endToken s
  if t.seg.isEmpty && !t.segs.isEmpty then .err 10 0
  else if t.expand then .err 11 0
  else .ok (if t.seg.isEmpty then [] else (endStage t).segs.reverse)

def digit (x : B) := x >= 48 && x <= 57
def space (x : B) := x == 32 || x == 9
def boundary (xs : Bytes) := xs.isEmpty || xs.head?.any fun b => space b || b == 124

def redir (xs : Bytes) (fd : Bool) : Option Bytes :=
  if xs.head? == some 38 then
    let rest := xs.tail.dropWhile digit
    if fd && xs.tail.head?.any digit && boundary rest then some rest else none
  else
    let ys := (if xs.head? == some 62 then xs.tail else xs).dropWhile space
    if ys.take 9 == [47,100,101,118,47,110,117,108,108] && boundary (ys.drop 9)
    then some (ys.drop 9) else none

abbrev Scan := Except (B × B) (Cursor × Bytes)

def syntaxStep (s : Cursor) (b : B) (xs : Bytes) : Scan :=
  let t := {s with prev := b}
  let add := {t with tok := b::s.tok, active := true}
  if s.quote != 0 then
    if s.quote == 34 && b == 92 && xs.head? == some 34 then .error (1,0)
    else if s.quote == 34 && b == 92 && xs.head? == some 92 then .ok (add,xs.tail)
    else if s.quote == b then .ok ({t with quote := 0},xs)
    else if s.quote == 34 && (b == 36 || b == 96) then .error (2,b)
    else .ok (add,xs)
  else if b == 39 || b == 34 then .ok ({t with quote := b, active := true, quoted := true},xs)
  else if space b then .ok (endToken t,xs)
  else if b == 38 then
    match if xs.head? == some 62 then redir xs.tail false else none with
    | some rest => .ok (endToken t,rest)
    | none => .error (3,0)
  else if b == 59 then .error (4,0)
  else if b == 124 then
    let y := endToken t
    if y.seg.isEmpty then .error (5,0) else .ok (endStage y,xs)
  else if b == 62 then
    match if !s.quoted && s.tok.all digit then redir xs true else none with
    | some rest => .ok ({t with tok := [], active := false},rest)
    | none => .error (6,0)
  else if b == 35 then if s.active then .ok (add,xs) else .error (7,0)
  else if [60,40,41,123,125,96,36,92,10,13].contains b then .error (8,b)
  else
    let expand := s.expand || [42,63,91].contains b || (b == 126 && (!s.active || s.prev == 61))
    .ok ({add with expand},xs)

def lexControl (b : B) : Bool :=
  b ≤ 0x08 || (0x0B ≤ b && b ≤ 0x0C) || (0x0E ≤ b && b ≤ 0x1F) || b == 0x7F

def step (s : Cursor) (b : B) (xs : Bytes) : Scan :=
  if lexControl b then .error (0x0C,b) else syntaxStep s b xs

def result : Scan → LexResult
  | .error e => .err e.1 e.2
  | .ok (s,_) => finish s

