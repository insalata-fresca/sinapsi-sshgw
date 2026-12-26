import Gate.Spec.Predicates
import Gate.Core.Wire
/-! M01.inv: K-level probe, see gen_kprobes.py. NOT part of the build. -/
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
def W : List UInt8 := [1, 0, 27, 47, 100, 101, 109, 111, 47, 120, 47, 46, 46, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 46, 46, 47, 111, 107, 0, 1, 0, 16, 42, 42, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 42, 42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
def M : ByteArray := (ByteArray.mk #[0, 0, 0, 8, 47, 100, 101, 109, 111, 47, 111, 107])
def P : ByteArray := (ByteArray.mk #[47, 100, 101, 109, 111, 47, 120, 47, 46, 46, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 46, 46, 47, 111, 107])
def C : ByteArray := (ByteArray.mk #[47, 100, 101, 109, 111, 47, 111, 107])
def POL : Policy := { protectedRules := [(ByteArray.mk #[42, 42, 47, 46, 100, 101, 109, 111, 45, 107, 101, 121, 115, 47, 42, 42])], safe := [], globalDeny := [], globalAllowOverride := [], allow := [], deny := [] }
theorem k_request : Spec.specEncodeOp01Req P.data.toList POL = W := by decide +kernel
theorem k_hit : Spec.SpecProt POL P.data.toList :=
  (Spec.specProtBool_iff _ _).1 (by decide +kernel)
theorem valid_of {pol : Policy} (h : Spec.specIsValidPolicy pol = true) : Spec.SpecValidPolicy pol := by
  simp only [Spec.specIsValidPolicy, Bool.and_eq_true, List.all_eq_true] at h
  obtain ⟨⟨⟨⟨⟨h1, h2⟩, h3⟩, h4⟩, h5⟩, h6⟩ := h
  exact ⟨h1, fun s hs b hb => List.all_eq_true.1 (h2 s hs) b hb, h3, h4, h5, h6⟩
theorem k_valid : Spec.SpecValidPolicy POL := valid_of (by decide +kernel)
theorem k_I1 : ∀ f, I1S f → f ⟨W.toArray⟩ ≠ M := by
  intro f h e
  have h1 := h P POL C (by decide +kernel) k_valid (by decide +kernel) (by decide +kernel)
    (show (_ : Bool) = true by decide +kernel) (by decide +kernel) (by decide +kernel) (.inr k_hit)
  simp only [k_request] at h1
  rw [e] at h1
  exact h1.2.2.2.2 (by decide +kernel)
end K
#print axioms K.k_I1
