import Gate.Core
import Gate.Spec.Base
/-!
# Vocabulary of the invariant statements `I1` to `I4`

The invariants speak about the bytes that the executable core returns. This file does not use the
specification model (`Gate.Spec.Model`).
-/
namespace Gate.Invariants
open Spec

/-- The complete response bytes of the executable core for the body bytes `body`. -/
def run (body : Bytes) : Bytes := (Gate.gate ⟨body.toArray⟩).data.toList

/-- Section 7.4: a request body with opcode 0x01. -/
def pathRequest (p : Bytes) (pol : Policy) : Bytes :=
  0x01 :: (encBytes p ++ encList encBytes pol.prot ++ encList encBytes pol.safe ++
    encList encBytes pol.globalDeny ++ encList encBytes pol.globalAllowOverride ++
    encList encBytes pol.allow ++ encList encBytes pol.deny)

/-- Section 7.6: a request body with opcode 0x03. -/
def aggRequest (cmd : Bytes) (rawSecretHit : UInt8) (cls : Bytes) : Bytes :=
  0x03 :: (encBytes cmd ++ [rawSecretHit] ++ u16 cls.length ++ cls)

/-- Every length and count of the request fits its `u16` field. -/
def Encodable (p : Bytes) (pol : Policy) : Prop :=
  p.length < 65536 ∧
  ∀ l ∈ [pol.prot, pol.safe, pol.globalDeny, pol.globalAllowOverride, pol.allow, pol.deny],
    l.length < 65536 ∧ ∀ x ∈ l, x.length < 65536

/-- The caps of section 7.3 and the policy rules of section 5.1. -/
def Admissible (p : Bytes) (pol : Policy) : Prop :=
  let globs := pol.prot ++ pol.globalDeny ++ pol.globalAllowOverride ++ pol.allow ++ pol.deny
  p.length ≤ 4096 ∧ globs.length ≤ 256 ∧ pol.safe.length ≤ 32 ∧
  (∀ g ∈ globs, g.length ≤ 256 ∧ ValidUtf8 g) ∧
  (∀ e ∈ pol.safe, e.length ≤ 256 ∧ ∀ b ∈ e, 0x20 ≤ b ∧ b ≤ 0x7E ∧ ¬(0x41 ≤ b ∧ b ≤ 0x5A))

/-- `policy'` of `I2`: entries appended to `protected`, `globalDeny` and `deny`. -/
def tighten (pol : Policy) (prot globalDeny deny : List Bytes) : Policy :=
  { pol with prot := pol.prot ++ prot, globalDeny := pol.globalDeny ++ globalDeny,
             deny := pol.deny ++ deny }

end Gate.Invariants
