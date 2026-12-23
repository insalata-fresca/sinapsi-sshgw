import Gate.Language
import Std.Data.HashMap.Lemmas

namespace Fast
abbrev Index := Std.HashMap Nat Nat

def mask (m : Index) (x : Nat) := m[x]?.getD 0

def indexText : Key → Nat → Index → Index
  | [], _, m => m
  | x::xs, i, m => indexText xs (i+1) (m.insert x (mask m x ||| (1 <<< i)))

def allowed (m : Index) (full x : Nat) := full ^^^ mask m x

def spread (p a : Nat) :=
  let seeds := p &&& a
  p ||| ((seeds + a) ^^^ seeds ^^^ a)

def move (m : Index) (full p : Nat) (atom : Atom) : Nat :=
  match atom with
  | .lit x => (p &&& mask m x) <<< 1
  | .one => (p &&& allowed m full 47) <<< 1
  | .many x => spread p (allowed m full x)

structure Prepared where
  m : Index
  n : Nat
  full : Nat
  lf : Bool

def prepare (k : Key) : Prepared :=
  let n := k.length
  ⟨indexText k 0 ∅, n, (1 <<< n) - 1, k[n-1]? == some 10⟩

def accepts (t : Prepared) (as : List Atom) :=
  let endBits := as.foldl (move t.m t.full) 1
  endBits.testBit t.n || (t.lf && endBits.testBit (t.n-1))

end Fast
