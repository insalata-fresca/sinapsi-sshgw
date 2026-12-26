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
      else if hit p.deny then
        if !p.allow.isEmpty then 7 else 8
      else if hit p.globalDeny && !(hit p.override) then 8
      else if !p.allow.isEmpty && !(hit p.allow) then 6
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

def original (cmd : Bytes) (raw : B) (cs : Bytes) : Bytes :=
  if !valid cmd then reject 1
  else if blank cmd then reject 2
  else match lex cmd with
  | .err e _ => reject 3 (if e == 11 || raw == 1 then 1 else 2) e
  | .ok ss =>
    if ss.isEmpty then reject 4
    else if !fits ss then [3]
    else if cs.length != ss.length then [5]
    else pipeOut (cs.zipIdx.foldl classify {})

-- Transform only complete OK results, preserving the original cause and lexer code.
def applyRaw (raw : B) (cs r : Bytes) : Bytes :=
  if raw == 1 then
    match r with
    | [0,_,_,_,cause,code,_,_] =>
      let d := if cause = 0 ∧ 5 ∈ cs then cs.idxOf 5 else 65535
      pipeOut ⟨0,3,1,d⟩ cause code
    | _ => r
  else r

def aggregate (cmd : Bytes) (raw : B) (cs : Bytes) : Bytes :=
  applyRaw raw cs (original cmd raw cs)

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
