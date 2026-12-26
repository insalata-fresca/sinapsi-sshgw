import Gate.Proofs.L3
import Gate.Proofs.L4
/-! link: K-level probe, see gen_kprobes.py. NOT part of the build. -/
set_option linter.all false
namespace K
open Gate
def I1S (f : ByteArray → ByteArray) : Prop := ∀ (p : ByteArray) (pol : Policy) (c : ByteArray),
  Core.execCheckPathCaps p pol = true → Spec.SpecValidPolicy pol → ∀ (hpos : 0 < p.size), p[0]'hpos = 0x2F →
  Spec.SpecValidUtf8 p.data.toList →
  p.data.toList.any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) = false →
  Spec.specCanonicalize p.data.toList = some c.data.toList →
  (Spec.SpecProt pol c.data.toList ∨ Spec.SpecProt pol p.data.toList) →
  let req := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol).toArray
  f req = Core.encodePathOk .denyProtected c ∧
    (f req).size = 4 + c.size ∧
    (f req)[0]? = some Status.ok.toUInt8 ∧
    (f req)[1]? = some Verdict.denyProtected.toUInt8 ∧
    (f req)[1]? ≠ some Verdict.allow.toUInt8
def I3S (f : ByteArray → ByteArray) : Prop := ∀ (req : ByteArray) (hpos : 1 ≤ req.size), req.size ≤ maxFrameBody →
  req[0]'(by omega) = 0x03 → (f req)[0]? = some Status.ok.toUInt8 → (f req)[1]? = some Decision.allow.toUInt8 →
  ∃ cmd rawSecretHit cls segs,
    Core.decodeOp03 req = some (cmd, rawSecretHit, cls) ∧ cmd.size ≤ maxCmdLen ∧ cls.length ≤ maxClasses ∧
    Spec.SpecValidUtf8 cmd.data.toList ∧ ¬ Spec.SpecBlank cmd.data.toList ∧
    Spec.specLex cmd.data.toList = .ok segs ∧ segs ≠ [] ∧ Spec.SpecSegLimits segs ∧
    cls.length = segs.length ∧ (∀ c ∈ cls, c = .read) ∧
    f req = Core.encodeAggOk
      { decision := .allow, tier := .read, denyKind := .none,
        cause := .aggregated, lexCode := 0x00, decisive := decisiveNone }
def I4S (f : ByteArray → ByteArray) : Prop := ∀ (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass)
    (segs : List (List (List UInt8))),
  cmd.size ≤ maxCmdLen → cls.length ≤ maxClasses → Spec.SpecValidUtf8 cmd.data.toList →
  ¬ Spec.SpecBlank cmd.data.toList → Spec.specLex cmd.data.toList = .ok segs → segs ≠ [] →
  Spec.SpecSegLimits segs → cls.length = segs.length → SegClass.secret ∈ cls →
  let req := ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray
  ∃ idx < cls.length, cls[idx]? = some .secret ∧ (∀ j < idx, cls[j]? ≠ some .secret) ∧
    f req = Core.encodeAggOk
      { decision := .deny, tier := .unknown, denyKind := .secretPath,
        cause := .aggregated, lexCode := 0x00, decisive := idx.toUInt16 } ∧
    (f req).size = 8 ∧ (f req)[0]? = some Status.ok.toUInt8 ∧
    (f req)[1]? = some Decision.deny.toUInt8 ∧ (f req)[3]? = some DenyKind.secretPath.toUInt8
def L3S (f : ByteArray → ByteArray) : Prop := ∀ body : ByteArray, f body = Spec.specHandleFrame body
theorem link_L3 : L3S Core.handleFrame := Gate.Proofs.l3_handleFrame_eq_specHandleFrame
theorem link_I1 : I1S Core.handleFrame := Gate.Proofs.l4_I1_protected_dominance
theorem link_I3 : I3S Core.handleFrame := Gate.Proofs.l4_I3_fail_closed
theorem link_I4 : I4S Core.handleFrame := Gate.Proofs.l4_I4_secret_dominance
end K
#print axioms K.link_L3
#print axioms K.link_I1
#print axioms K.link_I3
#print axioms K.link_I4
