import Gate.Language

abbrev Parser (α : Type) := Bytes → Option (α × Bytes)

def read16 : Parser Nat
  | a::b::xs => some (256*a.toNat+b.toNat,xs)
  | _ => none

def field (xs : Bytes) : Option (Bytes × Bytes) := do
  let (n,ys) ← read16 xs
  let data := ys.take n
  guard (data.length == n)
  return (data,ys.drop n)

def fields : Nat → Parser Rules
  | 0, xs => some ([],xs)
  | n+1, xs => do
    let (item,ys) ← field xs
    let (items,zs) ← fields n ys
    return (item::items,zs)

def groupOf (manyFields : Nat → Parser Rules) (xs : Bytes) : Option (Rules × Bytes) := do
  let (n,ys) ← read16 xs
  manyFields n ys

inductive Request where
  | path (s : Bytes) (p : Policy)
  | tokens (cmd : Bytes)
  | pipeline (cmd : Bytes) (raw : B) (cls : Bytes)
  deriving Repr

def pathGrammar (group : Parser Rules) (xs : Bytes) : Option Request := do
  let (s,r) ← field xs
  let (a,r) ← group r
  let (b,r) ← group r
  let (c,r) ← group r
  let (d,r) ← group r
  let (e,r) ← group r
  let (f,r) ← group r
  guard r.isEmpty
  return .path s ⟨a,b,c,d,e,f⟩

def tokenGrammar (xs : Bytes) : Option Request := do
  let (s,r) ← field xs
  guard r.isEmpty
  return .tokens s

def pipeGrammar (xs : Bytes) : Option Request := do
  let (s,raw::r) ← field xs | none
  let (cs,z) ← field r
  guard (z.isEmpty && raw <= 1 && cs.all (· <= 5))
  return .pipeline s raw cs

def globs (p : Policy) := [p.protect,p.globalDeny,p.override,p.allow,p.deny].flatten
def inputOK (s : Bytes) (p : Policy) : Bool :=
  s.length <= 4096 && (globs p).length <= 256 && p.safe.length <= 32 &&
  (globs p ++ p.safe).all (fun g => g.length <= 256)

def safeEntry (s : Bytes) := s.all fun b => 32 <= b && b <= 126 && !(65 <= b && b <= 90)
def wellFormed (p : Policy) := (globs p).all valid && p.safe.all safeEntry
def fits (ss : Segs) : Bool := ss.length <= 64 && (ss.map List.length).sum <= 512

def be16 (n : Nat) : Bytes := [(n/256).toUInt8,n.toUInt8]
def counted {α} (put : α → Bytes) (xs : List α) := be16 xs.length ++ xs.flatMap put
def blob (s : Bytes) := be16 s.length ++ s

def pathOut (v : B) (c : Bytes) : Bytes := 0 :: v :: blob c

def lexOut : LexResult → Bytes
  | .err c d => [0,c,d]
  | .ok ss => if fits ss then [0,0,0] ++ counted (counted blob) ss else [3]

structure Vote where
  decision : B := 2
  tier : B := 0
  kind : B := 0
  index : Nat := 65535
  deriving Repr, BEq

def pipeOut (v : Vote) (cause code : B := 0) : Bytes :=
  [0,v.decision,v.tier,v.kind,cause,code] ++ be16 v.index

def reject (cause : B) (kind : B := 2) (code : B := 0) :=
  pipeOut ⟨0,3,kind,65535⟩ cause code
