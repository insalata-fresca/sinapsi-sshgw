import Gate.Types
import Gate.Core.Utf8
import Gate.Core.Glob

namespace Gate.Core

/-- Check whether `b` is a path wildcard byte `{ '*', '?', '[', ']' }`. -/
@[inline] def isPathWildcardByte (b : UInt8) : Bool :=
  b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D

def hasWildcardByteLoop (p : ByteArray) (i : Nat) : Bool :=
  if hi : i < p.size then
    if isPathWildcardByte p[i] then true
    else hasWildcardByteLoop p (i + 1)
  else
    false
termination_by p.size - i

def hasWildcardByte (p : ByteArray) : Bool :=
  hasWildcardByteLoop p 0

/-- Check whether `b` is a valid byte for a `safe` entry: 0x20..0x7E excluding A..Z. -/
@[inline] def isValidSafeByte (b : UInt8) : Bool :=
  0x20 ≤ b && b ≤ 0x7E && !(0x41 ≤ b && b ≤ 0x5A)

def isValidSafeEntryLoop (s : ByteArray) (i : Nat) : Bool :=
  if hi : i < s.size then
    if isValidSafeByte s[i] then isValidSafeEntryLoop s (i + 1)
    else false
  else
    true
termination_by s.size - i

def isValidSafeEntry (s : ByteArray) : Bool :=
  isValidSafeEntryLoop s 0

/-- Section 5.1 policy validity check (`BAD_POLICY`). -/
def execIsValidPolicy (pol : Policy) : Bool :=
  pol.protectedRules.all execIsValidUtf8 &&
  pol.safe.all isValidSafeEntry &&
  pol.globalDeny.all execIsValidUtf8 &&
  pol.globalAllowOverride.all execIsValidUtf8 &&
  pol.allow.all execIsValidUtf8 &&
  pol.deny.all execIsValidUtf8

/-- Section 7.3 input cap check for opcode 0x01 (`LIMIT_EXCEEDED`). -/
def execCheckPathCaps (p : ByteArray) (pol : Policy) : Bool :=
  let totalGlobs :=
    pol.protectedRules.length +
    pol.globalDeny.length +
    pol.globalAllowOverride.length +
    pol.allow.length +
    pol.deny.length
  p.size ≤ maxPathLen &&
  totalGlobs ≤ maxTotalGlobs &&
  pol.safe.length ≤ maxSafeEntries &&
  pol.protectedRules.all (·.size ≤ maxGlobLen) &&
  pol.globalDeny.all (·.size ≤ maxGlobLen) &&
  pol.globalAllowOverride.all (·.size ≤ maxGlobLen) &&
  pol.allow.all (·.size ≤ maxGlobLen) &&
  pol.deny.all (·.size ≤ maxGlobLen) &&
  pol.safe.all (·.size ≤ maxSafeEntryLen)

/-- Process one path segment in the stack canonicalizer (Section 5.2 step 4). -/
def canonStepSeg (seg : ByteArray) (stack : List ByteArray) : Option (List ByteArray) :=
  if seg.size = 0 then
    some stack
  else if h1 : seg.size = 1 then
    if seg[0]'(by omega) == 0x2E then some stack
    else some (seg :: stack)
  else if h2 : seg.size = 2 then
    if seg[0]'(by omega) == 0x2E && seg[1]'(by omega) == 0x2E then
      match stack with
      | [] => none
      | _ :: rest => some rest
    else
      some (seg :: stack)
  else
    some (seg :: stack)

/-- Split `p` on 0x2F ('/') keeping empty fields and run the stack canonicalizer. -/
def execCanonSplitLoop (p : ByteArray) (segStart i : Nat) (stack : List ByteArray) :
    Option (List ByteArray) :=
  if hi : i < p.size then
    if p[i] == 0x2F then
      match canonStepSeg (p.extract segStart i) stack with
      | none => none
      | some stack' => execCanonSplitLoop p (i + 1) (i + 1) stack'
    else
      execCanonSplitLoop p segStart (i + 1) stack
  else
    canonStepSeg (p.extract segStart p.size) stack
termination_by p.size - i

/-- Join non-empty segment list as "/" ++ JOIN(segs, "/"), or "/" when empty. -/
def joinCanonSegments (segs : List ByteArray) : ByteArray :=
  match segs with
  | [] => ByteArray.mk #[0x2F]
  | _ => go segs (ByteArray.emptyWithCapacity 64)
where
  go : List ByteArray → ByteArray → ByteArray
    | [], acc => acc
    | s :: rest, acc => go rest ((acc.push 0x2F) ++ s)

/-- Section 5.2 steps 4–5: stack canonicalizer. Returns `none` on root escape. -/
def execCanonicalize (p : ByteArray) : Option ByteArray :=
  match execCanonSplitLoop p 0 0 [] with
  | none => none
  | some stackRev => some (joinCanonSegments stackRev.reverse)

/-- Compare a folded UTF-16 key against an ASCII `safe` entry. -/
def keyEqAsciiLoop (k : Array UInt16) (s : ByteArray) (i : Nat) : Bool :=
  if hi : i < s.size then
    if hk : i < k.size then
      if k[i] == s[i].toUInt16 then keyEqAsciiLoop k s (i + 1)
      else false
    else false
  else
    true
termination_by s.size - i

def keyEqAscii (k : Array UInt16) (s : ByteArray) : Bool :=
  k.size == s.size && keyEqAsciiLoop k s 0

def execIsSafeKey (safe : List ByteArray) (k : Array UInt16) : Bool :=
  safe.any (fun s => keyEqAscii k s)

/-- Section 5.2 PROT(s) evaluated on pre-computed folded key `k`. -/
def execProtKey (pol : Policy) (k : Array UInt16) : Bool :=
  !execIsSafeKey pol.safe k && execAnyGlobKey pol.protectedRules k

/-- Section 5.2 EVAL(p, policy). -/
def execEvalPathPolicy (p : ByteArray) (pol : Policy) : Verdict × ByteArray :=
  if h0 : p.size = 0 then
    (.refusedRelative, ByteArray.empty)
  else if p[0]'(by omega) != 0x2F then
    (.refusedRelative, ByteArray.empty)
  else
    match execKey p with
    | none => (.refusedInvalidUtf8, ByteArray.empty)
    | some pKey =>
      if hasWildcardByte p then
        (.refusedWildcard, ByteArray.empty)
      else
        match execCanonicalize p with
        | none => (.refusedEscapesRoot, ByteArray.empty)
        | some c =>
          match execKey c with
          | none => (.refusedInvalidUtf8, ByteArray.empty)
          | some cKey =>
            if execProtKey pol cKey || execProtKey pol pKey then
              (.denyProtected, c)
            else if !pol.allow.isEmpty then
              if !execAnyGlobKey pol.allow cKey then
                (.denyNotAllowlisted, c)
              else if execAnyGlobKey pol.deny cKey then
                (.denyRule, c)
              else
                (.allow, c)
            else if (execAnyGlobKey pol.globalDeny cKey || execAnyGlobKey pol.deny cKey) &&
                    !execAnyGlobKey pol.globalAllowOverride cKey then
              (.denyDenylist, c)
            else
              (.allow, c)

end Gate.Core
