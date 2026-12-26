import Gate.Types
import Gate.Core.Utf8

namespace Gate.Core

/-- Tail-recursive left-to-right glob tokenizer over KEY(glob) (Section 4). -/
def execTokenizeLoop (units : Array UInt16) (i : Nat) (acc : Array GlobToken) : Array GlobToken :=
  if hi : i < units.size then
    let u := units[i]
    if u == 0x002A then
      if h2 : i + 1 < units.size then
        if units[i + 1] == 0x002A then
          execTokenizeLoop units (i + 2) (acc.push .dstar)
        else
          execTokenizeLoop units (i + 1) (acc.push .star)
      else
        execTokenizeLoop units (i + 1) (acc.push .star)
    else if u == 0x003F then
      execTokenizeLoop units (i + 1) (acc.push .qmark)
    else
      execTokenizeLoop units (i + 1) (acc.push (.lit u))
  else
    acc
termination_by units.size - i

def execTokenize (units : Array UInt16) : Array GlobToken :=
  execTokenizeLoop units 0 (Array.mkEmpty units.size)

/-- In-place left-to-right DP step for LIT(u) or QMARK. -/
def dpStepSingle (k : Array UInt16) (pred : UInt16 → Bool) (i : Nat)
    (dp : Array Bool) (hdp : dp.size = k.size + 1) : { a : Array Bool // a.size = k.size + 1 } :=
  if hi : i < k.size then
    let v := pred k[i] && dp[i + 1]'(by omega)
    let dp' := dp.set i v (by omega)
    dpStepSingle k pred (i + 1) dp' (by simp [dp', hdp])
  else
    let dp' := dp.set k.size false (by omega)
    ⟨dp', by simp [dp', hdp]⟩
termination_by k.size - i

/-- In-place right-to-left DP step for STAR (ban = '/') or DSTAR (ban = '\n'). -/
def dpStepMany (k : Array UInt16) (ban : UInt16) (rem : Nat) (hrem : rem ≤ k.size)
    (dp : Array Bool) (hdp : dp.size = k.size + 1) : { a : Array Bool // a.size = k.size + 1 } :=
  match rem with
  | 0 => ⟨dp, hdp⟩
  | idx + 1 =>
    let v := dp[idx]'(by omega) || (k[idx]'(by omega) != ban && dp[idx + 1]'(by omega))
    let dp' := dp.set idx v (by omega)
    dpStepMany k ban idx (by omega) dp' (by simp [dp', hdp])

/-- Apply tokens from right to left across the DP array. -/
def dpRunTokens (toks : Array GlobToken) (k : Array UInt16) (rem : Nat) (hrem : rem ≤ toks.size)
    (dp : Array Bool) (hdp : dp.size = k.size + 1) : { a : Array Bool // a.size = k.size + 1 } :=
  match rem with
  | 0 => ⟨dp, hdp⟩
  | ti + 1 =>
    let t := toks[ti]'(by omega)
    let next :=
      match t with
      | .lit u => dpStepSingle k (· == u) 0 dp hdp
      | .qmark => dpStepSingle k (· != 0x002F) 0 dp hdp
      | .star  => dpStepMany k 0x002F k.size (Nat.le_refl _) dp hdp
      | .dstar => dpStepMany k 0x000A k.size (Nat.le_refl _) dp hdp
    dpRunTokens toks k ti (by omega) next.val next.property

/-- Exact (rule 1) match of tokenized glob against folded key `k`. -/
def execMatchTokensExact (toks : Array GlobToken) (k : Array UInt16) : Bool :=
  let init0 := Array.replicate (k.size + 1) false
  have h0 : init0.size = k.size + 1 := by simp [init0]
  let init := init0.set k.size true (by omega)
  have h1 : init.size = k.size + 1 := by simp [init, h0]
  let res := dpRunTokens toks k toks.size (Nat.le_refl _) init h1
  res.val[0]'(by have := res.property; omega)

/-- D1: Check whether `toks = U ++ [LIT('/'), DSTAR]` with nonempty `U` (`toks.size ≥ 3`). -/
def execHasSubtreeRootSuffix (toks : Array GlobToken) : Bool :=
  if h : 3 ≤ toks.size then
    toks[toks.size - 2]'(by omega) == .lit 0x002F &&
    toks[toks.size - 1]'(by omega) == .dstar
  else
    false

/-- D1: Match tokenized glob against folded key `k` under `A(T)` (accepts row `|T|` or,
    when eligible, row `|T|-2` via `toks.pop.pop`). -/
def execMatchTokens (toks : Array GlobToken) (k : Array UInt16) : Bool :=
  execMatchTokensExact toks k ||
    (execHasSubtreeRootSuffix toks && execMatchTokensExact toks.pop.pop k)

/-- Section 4 (D1) MATCH(glob, s) over already-folded keys `globKey` and `sKey`. -/
def execMatchKey (globKey : Array UInt16) (sKey : Array UInt16) : Bool :=
  let toks := execTokenize globKey
  if execMatchTokens toks sKey then
    true
  else if h : 0 < sKey.size then
    if sKey[sKey.size - 1] == 0x000A then
      execMatchTokens toks sKey.pop
    else
      false
  else
    false

/-- Section 4 MATCH(glob, s) over raw UTF-8 byte strings. -/
def execMatchBytes (glob : ByteArray) (s : ByteArray) : Bool :=
  match execKey glob, execKey s with
  | some gk, some sk => execMatchKey gk sk
  | _, _ => false

/-- Check whether any glob in `globs` matches `sKey`. -/
def execAnyGlobKey (globs : List ByteArray) (sKey : Array UInt16) : Bool :=
  match globs with
  | [] => false
  | g :: gs =>
    let matched :=
      match execKey g with
      | some gk => execMatchKey gk sKey
      | none => false
    if matched then true else execAnyGlobKey gs sKey

end Gate.Core
