import Gate.Bits
import Gate.Wire

namespace Fast

def lookupUnit (n : Nat) : List (Nat × Nat) → Nat
  | [] => n
  | (a,b)::rest => if a == n then b else lookupUnit n rest

def foldUnit (n : Nat) := lookupUnit n (pages[n/256]?.getD [])

def makeKey (s : Bytes) : Key :=
  ((utf s).getD "").toList.flatMap fun c => (units c).map foldUnit

def testGlob (t : Prepared) (g : Bytes) := accepts t (tokenize (makeKey g))

def hit (rs : Rules) (k : Key) :=
  if rs.isEmpty then false else rs.eraseDups.any (testGlob (prepare k))

def protectedKey (p : Policy) (k : Key) := !exempt p k && hit p.protect k

def decideKey (p : Policy) (s c : Bytes) : B :=
  let k := makeKey c
  if protectedKey p k || protectedKey p (makeKey s) then 5
  else if hit p.deny k then if p.allow.isEmpty then 8 else 7
  else if hit p.globalDeny k && !hit p.override k then 8
  else if p.allow.isEmpty || hit p.allow k then 0 else 6

def resolve : Rules → Rules → Option Bytes
  | [], stack => some (47 :: List.intercalate [47] stack.reverse)
  | seg::segs, stack =>
    if seg == [] || seg == [46] then resolve segs stack
    else if seg == [46,46] then
      match stack with
      | [] => none
      | _::rest => resolve segs rest
    else resolve segs (seg::stack)

def normalize (s : Bytes) := resolve (s.splitOn 47) []

def path (s : Bytes) (p : Policy) : Bytes :=
  if s.head? != some 47 then pathOut 1 []
  else if !valid s then pathOut 2 []
  else if wild s then pathOut 3 []
  else match normalize s with
  | none => pathOut 4 []
  | some c => pathOut (decideKey p s c) c

def scanStep (s : Cursor) (b : B) (xs : Bytes) : Scan :=
  if (b < 32 && b != 9 && b != 10 && b != 13) || b == 127 then .error (12,b)
  else syntaxStep s b xs

def scan : Nat → Scan → LexResult
  | 0, st => result st
  | _+1, .error e => .err e.1 e.2
  | _+1, .ok (s,[]) => finish s
  | n+1, .ok (s,b::bs) => scan n (scanStep s b bs)

def tokenizeCmd (cmd : Bytes) := scan cmd.length (.ok ({},cmd))

def countVotes : Bytes → Nat → Vote → Vote
  | [], _, v => v
  | c::cs, i, v =>
    if c == 5 then ⟨0,3,1,i⟩
    else
      let w : Vote :=
        if v.decision == 0 then v
        else if c == 3 || c == 4 then ⟨0,3,2,i⟩
        else if c == 1 || c == 2 then ⟨1,if v.tier == 2 then 2 else c,0,i⟩
        else v
      countVotes cs (i+1) w

-- Only a SECRET vote has an index that survives a raw hit.
def rawVote (raw : B) (v : Vote) : Vote :=
  if raw == 1 then ⟨0,3,1,if v.kind == 1 then v.index else 65535⟩ else v

def pipeline (cmd : Bytes) (raw : B) (cs : Bytes) : Bytes :=
  if valid cmd then
    if blank cmd then reject 2 (if raw == 1 then 1 else 2)
    else match tokenizeCmd cmd with
    | .err e _ => reject 3 (if raw == 1 || e == 11 then 1 else 2) e
    | .ok [] => reject 4 (if raw == 1 then 1 else 2)
    | .ok (a::as) =>
      if fits (a::as) then
        if cs.length == as.length+1 then pipeOut (rawVote raw (countVotes cs 0 {})) else [5]
      else [3]
  else reject 1 (if raw == 1 then 1 else 2)

def collect : Nat → Bytes → Rules → Option (Rules × Bytes)
  | 0, xs, acc => some (acc.reverse,xs)
  | n+1, xs, acc =>
    match field xs with
    | none => none
    | some (a,ys) => collect n ys (a::acc)

def decode (n : Nat) (xs : Bytes) := collect n xs []

def execute : Option Request → Bytes
  | none => [1]
  | some (.path s p) =>
    if inputOK s p then if wellFormed p then path s p else [4] else [3]
  | some (.tokens cmd) =>
    if cmd.length ≤ 24576 then lexOut (tokenizeCmd cmd) else [3]
  | some (.pipeline cmd raw cs) =>
    if cmd.length ≤ 24576 && cs.length ≤ 64 then pipeline cmd raw cs else [3]

end Fast

def core : Bytes → Bytes
  | 1::xs => Fast.execute (pathGrammar (groupOf Fast.decode) xs)
  | 2::xs => Fast.execute (tokenGrammar xs)
  | 3::xs => Fast.execute (pipeGrammar xs)
  | _ => [2]
