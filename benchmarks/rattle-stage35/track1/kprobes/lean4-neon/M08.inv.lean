import Gate.Spec.Predicates
import Gate.Core.Wire
/-! M08.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
def W : ByteArray := (ByteArray.mk #[3, 0, 16, 99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116, 0, 0, 1, 0])
def M : ByteArray := (ByteArray.mk #[0, 2, 0, 0, 0, 0, 255, 255])
def CMD : ByteArray := (ByteArray.mk #[99, 97, 116, 32, 97, 32, 62, 47, 100, 101, 109, 111, 47, 111, 117, 116])
def CLS : List SegClass := [.read]
theorem k_request : Core.decodeOp03 W = some (CMD, false, CLS) := by rfl
theorem k_lex : Spec.specLex CMD.data.toList = .error (.redirect, 0) := by rfl
theorem k_I3 : ∀ f, I3S f → f W ≠ M := by
  intro f h e
  obtain ⟨cmd, raw, cls, segs, hq, -, -, -, -, hlex, -, -, -, hr, -⟩ := h W (by decide +kernel) (by decide +kernel)
    (by decide +kernel) (by rw [e]; decide +kernel) (by rw [e]; decide +kernel)
  rw [k_request] at hq
  simp only [Option.some.injEq, Prod.mk.injEq] at hq
  obtain ⟨h1, -, h2⟩ := hq
  subst h1; subst h2
  rw [k_lex] at hlex
  exact absurd hlex (by simp)
end K
#print axioms K.k_I3
