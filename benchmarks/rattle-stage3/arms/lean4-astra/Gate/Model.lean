import Gate.Lexer
import Gate.Wire

namespace Model

def eval (s : Bytes) (p : Policy) : B × Bytes :=
  if s.head? != some 47 then (1,[])
  else if !valid s then (2,[])
  else if wild s then (3,[])
  else match canonical s with
  | none => (4,[])
  | some c =>
    let hit := fun rs => anyRule rs (key c)
    let v : B :=
      if prot p c || prot p s then 5
      else if !p.allow.isEmpty then
        if !(hit p.allow) then 6 else if hit p.deny then 7 else 0
      else if (hit p.globalDeny || hit p.deny) && !hit p.override then 8
      else 0
    (v,c)

def classify (v : Vote) (ci : B × Nat) : Vote :=
  let (c,i) := ci
  if v.kind == 1 then v
  else if c == 5 then ⟨0,3,1,i⟩
  else if v.decision == 0 then v
  else if c == 3 || c == 4 then ⟨0,3,2,i⟩
  else if c == 1 || c == 2 then ⟨1,if v.tier == 2 then 2 else c,0,i⟩
  else v

def aggregate (cmd : Bytes) (raw : B) (cs : Bytes) : Bytes :=
  if !valid cmd then reject 1
  else if blank cmd then reject 2
  else match lex cmd with
  | .err e _ => reject 3 (if e == 11 || raw == 1 then 1 else 2) e
  | .ok ss =>
    if ss.isEmpty then reject 4
    else if !fits ss then [3]
    else if cs.length != ss.length then [5]
    else pipeOut (cs.zipIdx.foldl classify {})

def answer : Request → Bytes
  | .path s p =>
    if !inputOK s p then [3]
    else if !wellFormed p then [4]
    else let (v,c) := eval s p; pathOut v c
  | .tokens cmd => if cmd.length > 24576 then [3] else lexOut (lex cmd)
  | .pipeline cmd raw cs =>
    if cmd.length > 24576 || cs.length > 64 then [3] else aggregate cmd raw cs

def response (body : Bytes) : Bytes :=
  let decode := fun r : Option Request => (r.map answer).getD [1]
  match body with
  | 1::xs => decode (pathGrammar (groupOf fields) xs)
  | 2::xs => decode (tokenGrammar xs)
  | 3::xs => decode (pipeGrammar xs)
  | _ => [2]

end Model
