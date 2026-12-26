import Gate.Types
import Gate.Spec.Predicates
import Gate.Core.PathPolicy
import Gate.Core.Aggregate
import Gate.Core.Wire
import Gate.Proofs.Utf8
import Gate.Proofs.Glob
import Gate.Proofs.PathHelpers
import Gate.Proofs.Lexer
import Gate.Proofs.WireHelpers

/-!
  Level L4 (unbounded, independent): Security invariants I1–I4 proved DIRECTLY
  on the executable core (`Core.handleFrame`, `Core.execEvalPathPolicy`,
  `Core.execAggregatePipelineVerdict`).

  INDEPENDENCE GUARANTEE (Section 3.2 Rule 2):
  This module does NOT import `Gate.Spec.Model` or `Gate.Proofs.L3`.
  Deleting `Gate/Spec/Model.lean` and `Gate/Proofs/L3.lean` leaves this file
  completely valid and compiling without modification.

  NON-VACUITY GUARANTEE (Section 8.3 Q3 & Gate G7):
  Every invariant asserts a positive, complete, well-formed wire response on
  `Core.handleFrame` (the exact entry point invoked by `Main.lean`), and I3
  includes both the fail-closed implication AND the exact completeness converse,
  making vacuous satisfaction by empty, truncated, error, or always-deny responses
  impossible.
-/

namespace Gate.Proofs

/-! ### Helper: `Core.handleFrame` dispatch on encoded op01 / op03 requests -/

private theorem handleFrame_op01_valid (p : ByteArray) (pol : Policy)
    (hcaps : Core.execCheckPathCaps p pol = true)
    (hvalid : Spec.SpecValidPolicy pol) :
    let req := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol).toArray
    let res := Core.execEvalPathPolicy p pol
    Core.handleFrame req = Core.encodePathOk res.1 res.2 := by
  intro req res
  unfold Core.handleFrame
  have hne0 : req.size ≠ 0 := by
    change (Spec.specEncodeOp01Req p.data.toList pol).length ≠ 0
    unfold Spec.specEncodeOp01Req; simp
  have hop : req[0]'(by omega) = 0x01 := rfl
  simp only [hne0, ↓reduceDIte, hop, beq_self_eq_true, ↓reduceIte]
  rw [decodeOp01_encodeOp01Req p pol hcaps]
  have hvp : Core.execIsValidPolicy pol = true := (execIsValidPolicy_iff pol).mpr hvalid
  simp [hcaps, hvp, res]

private theorem handleFrame_op03_valid (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass)
    (hcmd : cmd.size ≤ maxCmdLen) (hcls : cls.length ≤ maxClasses) :
    let req := ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray
    Core.handleFrame req =
      match Core.execAggregatePipelineVerdict cmd rawSecretHit cls with
      | .error st => Core.encodeStatusOnly st
      | .ok av => Core.encodeAggOk av := by
  intro req
  unfold Core.handleFrame
  have hne0 : req.size ≠ 0 := by
    change (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).length ≠ 0
    unfold Spec.specEncodeOp03Req; simp
  have hop : req[0]'(by omega) = 0x03 := rfl
  simp only [hne0, ↓reduceDIte, hop, show ((0x03 : UInt8) == 0x01) = false by decide,
             show ((0x03 : UInt8) == 0x02) = false by decide, beq_self_eq_true,
             Bool.false_eq_true, ↓reduceIte]
  rw [decodeOp03_encodeOp03Req cmd rawSecretHit cls hcmd hcls]
  have hnc : (cmd.size > maxCmdLen || cls.length > maxClasses) = false := by
    simp only [Bool.or_eq_false_iff, decide_eq_false_iff_not]; omega
  simp only [hnc, Bool.false_eq_true, ↓reduceIte]
  rfl

/-! ### I1: Protected dominance (unbounded, independent) -/

/-- Direct I1 on `Core.execEvalPathPolicy`: if `p` canonicalizes to `c` and `PROT(c) ∨ PROT(p)`
    holds, then `execEvalPathPolicy p pol` returns `(DENY_PROTECTED, c)` (never `ALLOW`),
    regardless of `allow`, `deny`, `globalDeny`, `globalAllowOverride`. -/
theorem l4_I1_evalPathPolicy (p : ByteArray) (pol : Policy) (c : ByteArray)
    (hpos : 0 < p.size)
    (hslash : p[0]'hpos = 0x2F)
    (hutf8 : Spec.SpecValidUtf8 p.data.toList)
    (hnowc : Core.hasWildcardByte p = false)
    (hcanon : Core.execCanonicalize p = some c)
    (hprot : Spec.SpecProt pol c.data.toList ∨ Spec.SpecProt pol p.data.toList) :
    Core.execEvalPathPolicy p pol = (.denyProtected, c) := by
  unfold Core.execEvalPathPolicy
  have hne0 : p.size ≠ 0 := by omega
  have hnsl : (p[0]'hpos != 0x2F) = false := by simp [hslash]
  simp only [hne0, ↓reduceDIte, hnsl, Bool.false_eq_true, ↓reduceIte]
  have hpk_isSome : (Core.execKey p).isSome = true := by
    rw [execKey_isSome_iff]; exact hutf8
  cases hpk : Core.execKey p with
  | none => rw [hpk] at hpk_isSome; simp at hpk_isSome
  | some pKey =>
    have hpk_spec : Spec.specKey p.data.toList = some pKey.toList := by
      have h := execKey_eq_specKey p; rw [hpk] at h; exact h.symm
    simp only [hnowc, Bool.false_eq_true, ↓reduceIte, hcanon]
    have hc_utf8 : Spec.SpecValidUtf8 c.data.toList := execCanonicalize_validUtf8 hutf8 hcanon
    have hck_isSome : (Core.execKey c).isSome = true := by
      rw [execKey_isSome_iff]; exact hc_utf8
    cases hck : Core.execKey c with
    | none => rw [hck] at hck_isSome; simp at hck_isSome
    | some cKey =>
      have hck_spec : Spec.specKey c.data.toList = some cKey.toList := by
        have h := execKey_eq_specKey c; rw [hck] at h; exact h.symm
      have hor : (Core.execProtKey pol cKey || Core.execProtKey pol pKey) = true := by
        rw [Bool.or_eq_true]
        rcases hprot with hc_p | hp_p
        · exact Or.inl ((execProtKey_iff pol c.data.toList cKey hck_spec).mpr hc_p)
        · exact Or.inr ((execProtKey_iff pol p.data.toList pKey hpk_spec).mpr hp_p)
      simp [hor]

/-- Exported L4 I1 theorem on `Core.handleFrame` (unbounded, independent, non-vacuous).
    Asserts exact complete `OK` + `DENY_PROTECTED` response bytes (and `verdict ≠ ALLOW`),
    independent of `allow`, `deny`, `globalDeny`, `globalAllowOverride`. -/
theorem l4_I1_protected_dominance (p : ByteArray) (pol : Policy) (c : ByteArray)
    (hcaps : Core.execCheckPathCaps p pol = true)
    (hvalid : Spec.SpecValidPolicy pol)
    (hpos : 0 < p.size)
    (hslash : p[0]'hpos = 0x2F)
    (hutf8 : Spec.SpecValidUtf8 p.data.toList)
    (hnowc : p.data.toList.any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) = false)
    (hcanon : Spec.specCanonicalize p.data.toList = some c.data.toList)
    (hprot : Spec.SpecProt pol c.data.toList ∨ Spec.SpecProt pol p.data.toList) :
    let req := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol).toArray
    Core.handleFrame req = Core.encodePathOk .denyProtected c ∧
      (Core.handleFrame req).size = 4 + c.size ∧
      (Core.handleFrame req)[0]? = some Status.ok.toUInt8 ∧
      (Core.handleFrame req)[1]? = some Verdict.denyProtected.toUInt8 ∧
      (Core.handleFrame req)[1]? ≠ some Verdict.allow.toUInt8 := by
  intro req
  have hnowc' : Core.hasWildcardByte p = false := by rw [hasWildcardByte_eq]; exact hnowc
  have hcanon' : Core.execCanonicalize p = some c := by
    have h := execCanonicalize_eq p
    rw [hcanon] at h
    cases hc : Core.execCanonicalize p with
    | none => rw [hc] at h; simp at h
    | some c' =>
      rw [hc] at h; simp only [Option.map_some, Option.some.injEq] at h
      have hce : c' = c := by
        cases c' with | mk a1 => cases c with | mk a2 =>
          cases a1 with | mk l1 => cases a2 with | mk l2 =>
            simp at h; subst h; rfl
      subst hce; rfl
  have hev := l4_I1_evalPathPolicy p pol c hpos hslash hutf8 hnowc' hcanon' hprot
  have hhf := handleFrame_op01_valid p pol hcaps hvalid
  rw [hev] at hhf
  have hlist := encodePathOk_toList .denyProtected c
  have hsz : (Core.encodePathOk .denyProtected c).size = 4 + c.size := by
    have hl := congrArg List.length hlist
    change (Core.encodePathOk .denyProtected c).size = _ at hl
    rw [hl]; unfold Spec.specEncodePathOk Spec.specEncodeBytes Spec.specEncodeU16BE
    simp only [List.length_append, List.length_cons, List.length_nil]
    have : c.data.toList.length = c.size := rfl
    omega
  have hb0 : (Core.encodePathOk .denyProtected c)[0]? = some Status.ok.toUInt8 := by
    change (Core.encodePathOk .denyProtected c).data.toList[0]? = _
    rw [hlist]; rfl
  have hb1 : (Core.encodePathOk .denyProtected c)[1]? = some Verdict.denyProtected.toUInt8 := by
    change (Core.encodePathOk .denyProtected c).data.toList[1]? = _
    rw [hlist]; rfl
  refine ⟨hhf, by rw [hhf]; exact hsz, by rw [hhf]; exact hb0, by rw [hhf]; exact hb1, ?_⟩
  rw [hhf, hb1]; decide

/-! ### I2: Deny monotonicity (unbounded, independent) -/

private theorem execAnyGlobKey_append (xs ys : List ByteArray) (k : Array UInt16) :
    Core.execAnyGlobKey (xs ++ ys) k = (Core.execAnyGlobKey xs k || Core.execAnyGlobKey ys k) := by
  induction xs with
  | nil => simp [Core.execAnyGlobKey]
  | cons g gs ih =>
    simp only [List.cons_append]
    conv => lhs; unfold Core.execAnyGlobKey
    conv => rhs; arg 1; unfold Core.execAnyGlobKey
    dsimp only
    cases Core.execKey g with
    | none => simpa using ih
    | some gk =>
      simp [ih, Bool.or_assoc]

private theorem execAnyGlobKey_mono_append {xs extra : List ByteArray} {k : Array UInt16}
    (h : Core.execAnyGlobKey xs k = true) :
    Core.execAnyGlobKey (xs ++ extra) k = true := by
  rw [execAnyGlobKey_append, h]; rfl

/-- Direct I2 on `Core.execEvalPathPolicy`: appending rules to `protected`, `globalDeny`, or `deny`
    can never turn a non-ALLOW into an ALLOW. -/
theorem l4_I2_evalPathPolicy (p : ByteArray) (pol : Policy)
    (extraProt extraGlobalDeny extraDeny : List ByteArray) (c : ByteArray) :
    let pol' : Policy := {
      pol with
      protectedRules := pol.protectedRules ++ extraProt,
      globalDeny := pol.globalDeny ++ extraGlobalDeny,
      deny := pol.deny ++ extraDeny
    }
    Core.execEvalPathPolicy p pol' = (.allow, c) →
    Core.execEvalPathPolicy p pol = (.allow, c) := by
  intro pol' h
  unfold Core.execEvalPathPolicy at h ⊢
  by_cases h0 : p.size = 0
  · simp [h0] at h
  · simp only [h0, ↓reduceDIte] at h ⊢
    by_cases hsl : (p[0]'(by omega) != 0x2F) = true
    · simp [hsl] at h
    · simp only [hsl, Bool.false_eq_true, ↓reduceIte] at h ⊢
      cases hpk : Core.execKey p with
      | none => rw [hpk] at h; simp at h
      | some pKey =>
        rw [hpk] at h; dsimp only at h ⊢
        by_cases hw : Core.hasWildcardByte p = true
        · simp [hw] at h
        · simp only [hw, Bool.false_eq_true, ↓reduceIte] at h ⊢
          cases hcan : Core.execCanonicalize p with
          | none => rw [hcan] at h; simp at h
          | some canon =>
            rw [hcan] at h; dsimp only at h ⊢
            cases hck : Core.execKey canon with
            | none => rw [hck] at h; simp at h
            | some cKey =>
              rw [hck] at h; dsimp only at h ⊢
              -- In pol', PROT must be false
              have hprot' : (Core.execProtKey pol' cKey || Core.execProtKey pol' pKey) = false := by
                cases hp : (Core.execProtKey pol' cKey || Core.execProtKey pol' pKey)
                · rfl
                · simp [hp] at h
              simp only [hprot', Bool.false_eq_true, ↓reduceIte] at h
              have hprot_c_false : Core.execProtKey pol cKey = false := by
                have hc' : Core.execProtKey pol' cKey = false := (Bool.or_eq_false_iff.mp hprot').1
                unfold Core.execProtKey at hc' ⊢
                cases hs : Core.execIsSafeKey pol.safe cKey
                · have hs' : Core.execIsSafeKey pol'.safe cKey = false := hs
                  simp only [hs', Bool.not_false, Bool.true_and] at hc'
                  simp only [Bool.not_false, Bool.true_and]
                  change Core.execAnyGlobKey (pol.protectedRules ++ extraProt) cKey = false at hc'
                  rw [execAnyGlobKey_append] at hc'
                  exact (Bool.or_eq_false_iff.mp hc').1
                · simp
              have hprot_p_false : Core.execProtKey pol pKey = false := by
                have hp' : Core.execProtKey pol' pKey = false := (Bool.or_eq_false_iff.mp hprot').2
                unfold Core.execProtKey at hp' ⊢
                cases hs : Core.execIsSafeKey pol.safe pKey
                · have hs' : Core.execIsSafeKey pol'.safe pKey = false := hs
                  simp only [hs', Bool.not_false, Bool.true_and] at hp'
                  simp only [Bool.not_false, Bool.true_and]
                  change Core.execAnyGlobKey (pol.protectedRules ++ extraProt) pKey = false at hp'
                  rw [execAnyGlobKey_append] at hp'
                  exact (Bool.or_eq_false_iff.mp hp').1
                · simp
              simp only [hprot_c_false, hprot_p_false, Bool.or_self, Bool.false_eq_true, ↓reduceIte]
              -- Step 7 (D5): explicit server deny
              have hdn' : Core.execAnyGlobKey pol'.deny cKey = false := by
                cases hd : Core.execAnyGlobKey pol'.deny cKey
                · rfl
                · simp only [hd, ↓reduceIte] at h
                  split at h <;> simp at h
              have hdn : Core.execAnyGlobKey pol.deny cKey = false := by
                change Core.execAnyGlobKey (pol.deny ++ extraDeny) cKey = false at hdn'
                rw [execAnyGlobKey_append] at hdn'
                exact (Bool.or_eq_false_iff.mp hdn').1
              simp only [hdn', Bool.false_eq_true, ↓reduceIte] at h
              simp only [hdn, Bool.false_eq_true, ↓reduceIte]
              -- Step 8 (D5): globalDeny without globalAllowOverride
              have hgd' : (Core.execAnyGlobKey pol'.globalDeny cKey &&
                           !Core.execAnyGlobKey pol'.globalAllowOverride cKey) = false := by
                cases hg : (Core.execAnyGlobKey pol'.globalDeny cKey &&
                            !Core.execAnyGlobKey pol'.globalAllowOverride cKey)
                · rfl
                · simp [hg] at h
              simp only [hgd', Bool.false_eq_true, ↓reduceIte] at h
              have hgd : (Core.execAnyGlobKey pol.globalDeny cKey &&
                          !Core.execAnyGlobKey pol.globalAllowOverride cKey) = false := by
                cases hov : Core.execAnyGlobKey pol.globalAllowOverride cKey
                · have hov' : Core.execAnyGlobKey pol'.globalAllowOverride cKey = false := hov
                  simp only [hov', Bool.not_false, Bool.and_true] at hgd'
                  have hgd_pol : Core.execAnyGlobKey pol.globalDeny cKey = false := by
                    change Core.execAnyGlobKey (pol.globalDeny ++ extraGlobalDeny) cKey = false at hgd'
                    rw [execAnyGlobKey_append] at hgd'
                    exact (Bool.or_eq_false_iff.mp hgd').1
                  simp [hgd_pol]
                · simp
              simp only [hgd, Bool.false_eq_true, ↓reduceIte]
              -- Step 9 (D5): allowlist membership (pol'.allow = pol.allow)
              have hall_miss' : (!pol'.allow.isEmpty && !Core.execAnyGlobKey pol'.allow cKey) = false := by
                cases hm : (!pol'.allow.isEmpty && !Core.execAnyGlobKey pol'.allow cKey)
                · rfl
                · simp [hm] at h
              have hall_miss : (!pol.allow.isEmpty && !Core.execAnyGlobKey pol.allow cKey) = false := hall_miss'
              simp only [hall_miss', Bool.false_eq_true, ↓reduceIte] at h
              simp only [hall_miss, Bool.false_eq_true, ↓reduceIte]
              exact h

private theorem encodePathOk_inj {v1 v2 : Verdict} {c1 c2 : ByteArray}
    (h : Core.encodePathOk v1 c1 = Core.encodePathOk v2 c2) : v1 = v2 ∧ c1 = c2 := by
  have hl := congrArg (fun b => b.data.toList) h
  rw [encodePathOk_toList, encodePathOk_toList] at hl
  unfold Spec.specEncodePathOk Spec.specEncodeBytes Spec.specEncodeU16BE at hl
  simp only [List.cons_append, List.nil_append, List.cons.injEq] at hl
  rcases hl with ⟨_, hv, _, _, hcs⟩
  have hveq : v1 = v2 := by cases v1 <;> cases v2 <;> simp [Verdict.toUInt8] at hv <;> rfl
  have hceq : c1 = c2 := by
    cases c1 with | mk a1 => cases c2 with | mk a2 =>
      cases a1 with | mk l1 => cases a2 with | mk l2 =>
        simp at hcs; subst hcs; rfl
  exact ⟨hveq, hceq⟩

/-- Exported L4 I2 theorem on `Core.handleFrame` (unbounded, independent, non-vacuous).
    If `handleFrame` returns `OK + ALLOW` under `pol'` (which appends to `protected`, `globalDeny`,
    or `deny`), then `handleFrame` ALSO returns `OK + ALLOW` (with the same canonical path) under `pol`. -/
theorem l4_I2_deny_monotonicity (p : ByteArray) (pol : Policy)
    (extraProt extraGlobalDeny extraDeny : List ByteArray) (c : ByteArray)
    (hcaps : Core.execCheckPathCaps p pol = true)
    (hvalid : Spec.SpecValidPolicy pol)
    (hcaps' : Core.execCheckPathCaps p
      { pol with
        protectedRules := pol.protectedRules ++ extraProt,
        globalDeny := pol.globalDeny ++ extraGlobalDeny,
        deny := pol.deny ++ extraDeny } = true)
    (hvalid' : Spec.SpecValidPolicy
      { pol with
        protectedRules := pol.protectedRules ++ extraProt,
        globalDeny := pol.globalDeny ++ extraGlobalDeny,
        deny := pol.deny ++ extraDeny }) :
    let pol' : Policy := {
      pol with
      protectedRules := pol.protectedRules ++ extraProt,
      globalDeny := pol.globalDeny ++ extraGlobalDeny,
      deny := pol.deny ++ extraDeny
    }
    let req := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol).toArray
    let req' := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol').toArray
    Core.handleFrame req' = Core.encodePathOk .allow c →
    Core.handleFrame req = Core.encodePathOk .allow c := by
  intro pol' req req' hall'
  have h1 := handleFrame_op01_valid p pol' hcaps' hvalid'
  have h2 := handleFrame_op01_valid p pol hcaps hvalid
  rw [h1] at hall'
  have ⟨hv, hc⟩ := encodePathOk_inj hall'
  have hev' : Core.execEvalPathPolicy p pol' = (.allow, c) := by
    cases hres : Core.execEvalPathPolicy p pol' with
    | mk v0 c0 =>
      rw [hres] at hv hc; dsimp only at hv hc; subst hv; subst hc; rfl
  have hev := l4_I2_evalPathPolicy p pol extraProt extraGlobalDeny extraDeny c hev'
  rw [h2, hev]

/-- D5 L4 I2 strengthening on `Core.execEvalPathPolicy` (unbounded, independent of L3):
    Whenever steps 1–6 pass and `ANY(deny, c)` holds, `EVAL` returns `(DENY_RULE, c)` in
    allowlist mode or `(DENY_DENYLIST, c)` in default mode, regardless of
    `globalAllowOverride`, `globalDeny`, and `allow` membership. -/
theorem l4_I2_explicit_deny_priority_eval (p : ByteArray) (pol : Policy) (c : ByteArray)
    (hpos : 0 < p.size)
    (hslash : p[0]'hpos = 0x2F)
    (hutf8 : Spec.SpecValidUtf8 p.data.toList)
    (hnowc : Core.hasWildcardByte p = false)
    (hcanon : Core.execCanonicalize p = some c)
    (hnotprot : ¬ Spec.SpecProt pol c.data.toList ∧ ¬ Spec.SpecProt pol p.data.toList)
    (hdeny : Spec.SpecAny (pol.deny.map (·.data.toList)) c.data.toList) :
    Core.execEvalPathPolicy p pol =
      (if !pol.allow.isEmpty then Verdict.denyRule else Verdict.denyDenylist, c) := by
  unfold Core.execEvalPathPolicy
  have hne0 : p.size ≠ 0 := by omega
  have hnsl : (p[0]'hpos != 0x2F) = false := by simp [hslash]
  simp only [hne0, ↓reduceDIte, hnsl, Bool.false_eq_true, ↓reduceIte]
  have hpk_isSome : (Core.execKey p).isSome = true := by
    rw [execKey_isSome_iff]; exact hutf8
  cases hpk : Core.execKey p with
  | none => rw [hpk] at hpk_isSome; simp at hpk_isSome
  | some pKey =>
    have hpk_spec : Spec.specKey p.data.toList = some pKey.toList := by
      have h := execKey_eq_specKey p; rw [hpk] at h; exact h.symm
    simp only [hnowc, Bool.false_eq_true, ↓reduceIte, hcanon]
    have hc_utf8 : Spec.SpecValidUtf8 c.data.toList := execCanonicalize_validUtf8 hutf8 hcanon
    have hck_isSome : (Core.execKey c).isSome = true := by
      rw [execKey_isSome_iff]; exact hc_utf8
    cases hck : Core.execKey c with
    | none => rw [hck] at hck_isSome; simp at hck_isSome
    | some cKey =>
      have hck_spec : Spec.specKey c.data.toList = some cKey.toList := by
        have h := execKey_eq_specKey c; rw [hck] at h; exact h.symm
      have hpc : Core.execProtKey pol cKey = false := by
        cases h : Core.execProtKey pol cKey
        · rfl
        · exact absurd ((execProtKey_iff pol c.data.toList cKey hck_spec).mp h) hnotprot.1
      have hpp : Core.execProtKey pol pKey = false := by
        cases h : Core.execProtKey pol pKey
        · rfl
        · exact absurd ((execProtKey_iff pol p.data.toList pKey hpk_spec).mp h) hnotprot.2
      have hdn : Core.execAnyGlobKey pol.deny cKey = true :=
        (execAnyGlobKey_iff pol.deny c.data.toList cKey hck_spec).mpr hdeny
      simp only [hpc, hpp, Bool.or_self, Bool.false_eq_true, ↓reduceIte, hdn]
      cases pol.allow.isEmpty <;> rfl

/-- Exported D5 L4 I2 strengthening on `Core.handleFrame` (unbounded, independent of L3):
    Whenever steps 1–6 pass on a valid in-cap policy and `ANY(deny, c)` holds, `Core.handleFrame`
    returns the exact `OK + DENY_RULE` (allowlist mode) or `OK + DENY_DENYLIST` (default mode)
    response bytes (never `ALLOW`), regardless of `globalAllowOverride`, `globalDeny`, and
    `allow` membership. -/
theorem l4_I2_explicit_deny_priority (p : ByteArray) (pol : Policy) (c : ByteArray)
    (hcaps : Core.execCheckPathCaps p pol = true)
    (hvalid : Spec.SpecValidPolicy pol)
    (hpos : 0 < p.size)
    (hslash : p[0]'hpos = 0x2F)
    (hutf8 : Spec.SpecValidUtf8 p.data.toList)
    (hnowc : p.data.toList.any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) = false)
    (hcanon : Spec.specCanonicalize p.data.toList = some c.data.toList)
    (hnotprot : ¬ Spec.SpecProt pol c.data.toList ∧ ¬ Spec.SpecProt pol p.data.toList)
    (hdeny : Spec.SpecAny (pol.deny.map (·.data.toList)) c.data.toList) :
    let req := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol).toArray
    let expectedV := if !pol.allow.isEmpty then Verdict.denyRule else Verdict.denyDenylist
    Core.handleFrame req = Core.encodePathOk expectedV c ∧
      (Core.handleFrame req).size = 4 + c.size ∧
      (Core.handleFrame req)[0]? = some Status.ok.toUInt8 ∧
      (Core.handleFrame req)[1]? = some expectedV.toUInt8 ∧
      (Core.handleFrame req)[1]? ≠ some Verdict.allow.toUInt8 := by
  intro req expectedV
  have hnowc' : Core.hasWildcardByte p = false := by rw [hasWildcardByte_eq]; exact hnowc
  have hcanon' : Core.execCanonicalize p = some c := by
    have h := execCanonicalize_eq p
    rw [hcanon] at h
    cases hc : Core.execCanonicalize p with
    | none => rw [hc] at h; simp at h
    | some c' =>
      rw [hc] at h; simp only [Option.map_some, Option.some.injEq] at h
      have hce : c' = c := by
        cases c' with | mk a1 => cases c with | mk a2 =>
          cases a1 with | mk l1 => cases a2 with | mk l2 =>
            simp at h; subst h; rfl
      subst hce; rfl
  have hev := l4_I2_explicit_deny_priority_eval p pol c hpos hslash hutf8 hnowc' hcanon' hnotprot hdeny
  have hhf := handleFrame_op01_valid p pol hcaps hvalid
  rw [hev] at hhf
  have hlist := encodePathOk_toList expectedV c
  have hsz : (Core.encodePathOk expectedV c).size = 4 + c.size := by
    have hl := congrArg List.length hlist
    change (Core.encodePathOk expectedV c).size = _ at hl
    rw [hl]; unfold Spec.specEncodePathOk Spec.specEncodeBytes Spec.specEncodeU16BE
    simp only [List.length_append, List.length_cons, List.length_nil]
    have : c.data.toList.length = c.size := rfl
    omega
  have hb0 : (Core.encodePathOk expectedV c)[0]? = some Status.ok.toUInt8 := by
    change (Core.encodePathOk expectedV c).data.toList[0]? = _
    rw [hlist]; rfl
  have hb1 : (Core.encodePathOk expectedV c)[1]? = some expectedV.toUInt8 := by
    change (Core.encodePathOk expectedV c).data.toList[1]? = _
    rw [hlist]; rfl
  refine ⟨hhf, by rw [hhf]; exact hsz, by rw [hhf]; exact hb0, by rw [hhf]; exact hb1, ?_⟩
  rw [hhf, hb1]
  dsimp [expectedV]
  cases pol.allow.isEmpty <;> decide

/-- Non-vacuity witness for I1 and I2: a concrete valid op01 request that returns `OK + ALLOW`. -/
theorem l4_op01_allow_nonvacuous :
    let p := ByteArray.mk #[0x2F, 0x61]
    let pol : Policy := { protectedRules := [], safe := [], globalDeny := [], globalAllowOverride := [], allow := [], deny := [] }
    let req := ByteArray.mk (Spec.specEncodeOp01Req p.data.toList pol).toArray
    Core.handleFrame req = Core.encodePathOk .allow p := by
  intro p pol req
  have hcaps : Core.execCheckPathCaps p pol = true := by decide
  have hvalid : Spec.SpecValidPolicy pol := by
    unfold Spec.SpecValidPolicy; simp [pol]
  rw [handleFrame_op01_valid p pol hcaps hvalid]
  have hev : Core.execEvalPathPolicy p pol = (.allow, p) := by
    unfold Core.execEvalPathPolicy
    have hne : p.size ≠ 0 := by decide
    have hnsl : (p[0]'(by decide) != 0x2F) = false := by decide
    simp only [hne, ↓reduceDIte, hnsl, Bool.false_eq_true, ↓reduceIte]
    have hpk_spec : Spec.specKey p.data.toList = some [0x002F, 0x0061] := by decide
    have hpk_eq := execKey_eq_specKey p
    rw [hpk_spec] at hpk_eq
    cases hpk : Core.execKey p with
    | none => rw [hpk] at hpk_eq; simp at hpk_eq
    | some pKey =>
      have hwc : Core.hasWildcardByte p = false := by rw [hasWildcardByte_eq]; decide
      have hcan_spec : Spec.specCanonicalize p.data.toList = some p.data.toList := by decide
      have hcan_eq := execCanonicalize_eq p
      rw [hcan_spec] at hcan_eq
      cases hcan : Core.execCanonicalize p with
      | none => rw [hcan] at hcan_eq; simp at hcan_eq
      | some c =>
        rw [hcan] at hcan_eq; simp only [Option.map_some, Option.some.injEq] at hcan_eq
        have hceq : c = p := by
          cases c with | mk a1 => cases a1 with | mk l1 =>
            simp [p] at hcan_eq; subst hcan_eq; rfl
        subst hceq
        simp [hwc, hpk, Core.execProtKey, Core.execAnyGlobKey, pol]
  rw [hev]

/-! ### I3: Fail closed + exact ALLOW completeness (unbounded, independent) -/

private theorem execAggLoop_not_allow_of_deny (cls : List SegClass) (k : Nat)
    (tier : Tier) (dk : DenyKind) (dec : UInt16) :
    (Core.execAggLoop cls k .deny tier dk dec).decision ≠ .allow := by
  induction cls generalizing k tier dk dec with
  | nil => simp [Core.execAggLoop]
  | cons c rest ih =>
    unfold Core.execAggLoop
    have hdd : (Decision.deny != Decision.deny) = false := rfl
    cases c <;> simp [hdd, ih]

private theorem execAggLoop_not_allow_of_approval (cls : List SegClass) (k : Nat)
    (tier : Tier) (dk : DenyKind) (dec : UInt16) :
    (Core.execAggLoop cls k .requiresApproval tier dk dec).decision ≠ .allow := by
  induction cls generalizing k tier dk dec with
  | nil => simp [Core.execAggLoop]
  | cons c rest ih =>
    unfold Core.execAggLoop
    cases c with
    | secret => simp
    | forbidden => exact execAggLoop_not_allow_of_deny rest (k + 1) _ _ _
    | unknown => exact execAggLoop_not_allow_of_deny rest (k + 1) _ _ _
    | writeReversible => exact ih (k + 1) _ _ _
    | writeIrreversible => exact ih (k + 1) _ _ _
    | read => exact ih (k + 1) _ _ _

private theorem execAggLoop_allow_imp_all_read (cls : List SegClass) (k : Nat)
    (tier : Tier) (dk : DenyKind) (dec : UInt16)
    (h : (Core.execAggLoop cls k .allow tier dk dec).decision = .allow) :
    (∀ c ∈ cls, c = .read) ∧
    Core.execAggLoop cls k .allow tier dk dec =
      { decision := .allow, tier := tier, denyKind := dk, cause := .aggregated, lexCode := 0x00, decisive := dec } := by
  induction cls generalizing k with
  | nil => simp [Core.execAggLoop]
  | cons c rest ih =>
    unfold Core.execAggLoop at h ⊢
    cases c with
    | secret => simp at h
    | forbidden => exact absurd h (execAggLoop_not_allow_of_deny rest (k + 1) _ _ _)
    | unknown => exact absurd h (execAggLoop_not_allow_of_deny rest (k + 1) _ _ _)
    | writeReversible => exact absurd h (execAggLoop_not_allow_of_approval rest (k + 1) _ _ _)
    | writeIrreversible => exact absurd h (execAggLoop_not_allow_of_approval rest (k + 1) _ _ _)
    | read =>
      have ⟨hr, hres⟩ := ih (k + 1) h
      refine ⟨?_, hres⟩
      intro x hx
      rcases List.mem_cons.mp hx with rfl | hx'
      · rfl
      · exact hr x hx'

private theorem execAggLoop_all_read (cls : List SegClass) (k : Nat)
    (h : ∀ c ∈ cls, c = .read) :
    Core.execAggLoop cls k .allow .read .none decisiveNone =
      { decision := .allow, tier := .read, denyKind := .none, cause := .aggregated, lexCode := 0x00, decisive := decisiveNone } := by
  induction cls generalizing k with
  | nil => rfl
  | cons c rest ih =>
    have hc : c = .read := h c (by simp)
    subst hc
    exact ih (k + 1) (fun x hx => h x (by simp [hx]))

private theorem execAggregatePipelineVerdict_ne_error_ok (cmd : ByteArray) (rawSecretHit : Bool)
    (cls : List SegClass) :
    Core.execAggregatePipelineVerdict cmd rawSecretHit cls ≠ .error .ok := by
  unfold Core.execAggregatePipelineVerdict
  dsimp only
  by_cases hu : Core.execIsValidUtf8 cmd = true
  · simp only [hu, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
    by_cases hbl : Core.execIsBlank cmd = true
    · simp [hbl]
    · simp only [hbl, Bool.false_eq_true, ↓reduceIte]
      cases Core.execLexCommand cmd with
      | err code _ => cases code <;> simp
      | ok segs =>
        by_cases he : segs.isEmpty = true
        · simp [he]
        · simp only [he, Bool.false_eq_true, ↓reduceIte]
          by_cases hlim : Core.execCheckSegLimits segs = true
          · simp only [hlim, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
            by_cases hcm : (cls.length != segs.length) = true
            · simp [hcm]
            · simp [hcm]
          · simp [hlim]
  · simp [hu]

private theorem execAggregatePipelineVerdict_ok_true {cmd : ByteArray} {cls : List SegClass}
    {av : AggVerdict} (h : Core.execAggregatePipelineVerdict cmd true cls = .ok av) :
    av.decision = .deny ∧ av.tier = .unknown ∧ av.denyKind = .secretPath := by
  unfold Core.execAggregatePipelineVerdict at h
  dsimp only at h
  split at h
  · cases h
  · simp only [Except.ok.injEq] at h
    rw [← h]
    simp [Core.execApplyRawSecretHit]

/-- Exported L4 I3 theorem (fail-closed direction, D4) over ALL opcode-0x03 frames `req` up to 65,536 bytes:
    If `Core.handleFrame req` returns `OK` with `decision = ALLOW`, then `req` decodes cleanly,
    `rawSecretHit = false`, all caps hold, `cmd` is valid UTF-8 and not blank, `specLex cmd`
    succeeds with ≥ 1 segment within output caps, `cls.length = segs.length`, every class is `READ`,
    and the response is the exact 8-byte `OK + ALLOW` frame. -/
theorem l4_I3_fail_closed (req : ByteArray)
    (hpos : 1 ≤ req.size) (_hcap : req.size ≤ maxFrameBody)
    (hop : req[0]'(by omega) = 0x03)
    (hok : (Core.handleFrame req)[0]? = some Status.ok.toUInt8)
    (hallow : (Core.handleFrame req)[1]? = some Decision.allow.toUInt8) :
    ∃ cmd rawSecretHit cls segs,
      Core.decodeOp03 req = some (cmd, rawSecretHit, cls) ∧
      rawSecretHit = false ∧
      cmd.size ≤ maxCmdLen ∧
      cls.length ≤ maxClasses ∧
      Spec.SpecValidUtf8 cmd.data.toList ∧
      ¬ Spec.SpecBlank cmd.data.toList ∧
      Spec.specLex cmd.data.toList = .ok segs ∧
      segs ≠ [] ∧
      Spec.SpecSegLimits segs ∧
      cls.length = segs.length ∧
      (∀ c ∈ cls, c = .read) ∧
      Core.handleFrame req = Core.encodeAggOk
        { decision := .allow, tier := .read, denyKind := .none,
          cause := .aggregated, lexCode := 0x00, decisive := decisiveNone } := by
  have hhf : Core.handleFrame req =
      match Core.decodeOp03 req with
      | none => Core.encodeStatusOnly .malformed
      | some (cmd, rawSecretHit, cls) =>
        if cmd.size > maxCmdLen || cls.length > maxClasses then
          Core.encodeStatusOnly .limitExceeded
        else
          match Core.execAggregatePipelineVerdict cmd rawSecretHit cls with
          | .error st => Core.encodeStatusOnly st
          | .ok av => Core.encodeAggOk av := by
    unfold Core.handleFrame
    have hne : req.size ≠ 0 := by omega
    simp only [hne, ↓reduceDIte, hop,
               show ((0x03 : UInt8) == 0x01) = false by decide,
               show ((0x03 : UInt8) == 0x02) = false by decide,
               beq_self_eq_true, Bool.false_eq_true, ↓reduceIte]
    rfl
  rw [hhf] at hok hallow ⊢
  cases hd : Core.decodeOp03 req with
  | none =>
    simp only [hd] at hok
    have : (Core.encodeStatusOnly .malformed)[0]? = some 0x01 := rfl
    rw [this] at hok; simp [Status.toUInt8] at hok
  | some p =>
    rcases p with ⟨cmd, rawSecretHit, cls⟩
    rw [hd] at hok hallow
    dsimp only at hok hallow ⊢
    by_cases hlim : (cmd.size > maxCmdLen || cls.length > maxClasses) = true
    · simp only [hlim, ↓reduceIte] at hok
      have : (Core.encodeStatusOnly .limitExceeded)[0]? = some 0x03 := rfl
      rw [this] at hok; simp [Status.toUInt8] at hok
    · simp only [hlim, Bool.false_eq_true, ↓reduceIte] at hok hallow ⊢
      have hcap' : cmd.size ≤ maxCmdLen ∧ cls.length ≤ maxClasses := by
        have hfalse := Bool.eq_false_iff.mpr hlim
        simp only [Bool.or_eq_false_iff, decide_eq_false_iff_not] at hfalse
        omega
      cases hagg : Core.execAggregatePipelineVerdict cmd rawSecretHit cls with
      | error st =>
        rw [hagg] at hok
        have hst0 : (Core.encodeStatusOnly st)[0]? = some st.toUInt8 := rfl
        rw [hst0] at hok
        cases st <;> simp [Status.toUInt8] at hok
        exact absurd hagg (execAggregatePipelineVerdict_ne_error_ok cmd rawSecretHit cls)
      | ok av =>
        rw [hagg] at hallow
        dsimp only at hallow ⊢
        have hav_dec : av.decision = .allow := by
          have hb1 : (Core.encodeAggOk av)[1]? = some av.decision.toUInt8 := rfl
          rw [hb1] at hallow
          simp only [Option.some.injEq] at hallow
          cases hdec : av.decision <;> simp [hdec, Decision.toUInt8] at hallow ⊢
        have hraw : rawSecretHit = false := by
          cases rawSecretHit with
          | false => rfl
          | true =>
            have hdeny := (execAggregatePipelineVerdict_ok_true hagg).1
            rw [hdeny] at hav_dec; cases hav_dec
        subst hraw
        unfold Core.execAggregatePipelineVerdict at hagg
        dsimp only at hagg
        have happ_false : ∀ r, Core.execApplyRawSecretHit false r = r := fun _ => rfl
        by_cases hu : Core.execIsValidUtf8 cmd = true
        · simp only [hu, Bool.not_true, Bool.false_eq_true, ↓reduceIte] at hagg
          by_cases hbl : Core.execIsBlank cmd = true
          · simp only [hbl, ↓reduceIte, happ_false, Except.ok.injEq] at hagg
            rw [← hagg] at hav_dec; simp at hav_dec
          · simp only [hbl, Bool.false_eq_true, ↓reduceIte] at hagg
            cases hl : Core.execLexCommand cmd with
            | err code detail =>
              rw [hl] at hagg
              cases code <;> (simp only [happ_false, Except.ok.injEq] at hagg; rw [← hagg] at hav_dec; simp at hav_dec)
            | ok segsCore =>
              rw [hl] at hagg
              by_cases hse : segsCore.isEmpty = true
              · simp only [hse, ↓reduceIte, happ_false, Except.ok.injEq] at hagg
                rw [← hagg] at hav_dec; simp at hav_dec
              · simp only [hse, Bool.false_eq_true, ↓reduceIte] at hagg
                by_cases hsl : Core.execCheckSegLimits segsCore = true
                · simp only [hsl, Bool.not_true, Bool.false_eq_true, ↓reduceIte] at hagg
                  by_cases hcm : (cls.length != segsCore.length) = true
                  · simp [hcm] at hagg
                  · simp only [hcm, Bool.false_eq_true, ↓reduceIte, happ_false, Except.ok.injEq] at hagg
                    have hclen : cls.length = segsCore.length := by
                      have := Bool.eq_false_iff.mpr hcm
                      simp only [bne_eq_false_iff_eq] at this; exact this
                    rw [← hagg] at hav_dec
                    have ⟨hallread, hres⟩ := execAggLoop_allow_imp_all_read cls 0 .read .none decisiveNone hav_dec
                    let segsSpec := segsCore.map (fun s => s.map (·.data.toList))
                    have hlex : Spec.specLex cmd.data.toList = .ok segsSpec := by
                      have h := execLexCommand_eq_specLex cmd; rw [hl] at h; exact h.symm
                    have hne_segs : segsSpec ≠ [] := by
                      cases segsCore <;> simp [segsSpec] at hse ⊢
                    refine ⟨cmd, false, cls, segsSpec, rfl, rfl, hcap'.1, hcap'.2,
                            (execIsValidUtf8_iff cmd).mp hu,
                            fun hb => hbl ((execIsBlank_iff cmd).mpr hb),
                            hlex, hne_segs,
                            (execCheckSegLimits_iff segsCore).mp hsl,
                            by simp [segsSpec, hclen],
                            hallread, ?_⟩
                    rw [← hagg]; unfold Core.execAggregateClasses; rw [hres]
                · simp [hsl] at hagg
        · simp only [hu, Bool.not_false, ↓reduceIte, happ_false, Except.ok.injEq] at hagg
          rw [← hagg] at hav_dec; simp at hav_dec

/-- Exported L4 I3 completeness/non-vacuity converse on `Core.handleFrame` (D4):
    Whenever steps 1–4 pass, `rawSecretHit = false`, and every segment class is `READ`,
    `Core.handleFrame` MUST return the complete 8-byte `OK + ALLOW` response. -/
theorem l4_I3_allow_complete (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass)
    (segs : List (List (List UInt8)))
    (hraw : rawSecretHit = false)
    (hcmd : cmd.size ≤ maxCmdLen)
    (hcls : cls.length ≤ maxClasses)
    (hutf8 : Spec.SpecValidUtf8 cmd.data.toList)
    (hnotblank : ¬ Spec.SpecBlank cmd.data.toList)
    (hlex : Spec.specLex cmd.data.toList = .ok segs)
    (hne : segs ≠ [])
    (hlims : Spec.SpecSegLimits segs)
    (hlen : cls.length = segs.length)
    (hallread : ∀ c ∈ cls, c = .read) :
    let req := ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray
    Core.handleFrame req = Core.encodeAggOk
      { decision := .allow, tier := .read, denyKind := .none,
        cause := .aggregated, lexCode := 0x00, decisive := decisiveNone } := by
  subst hraw
  intro req
  rw [handleFrame_op03_valid cmd false cls hcmd hcls]
  unfold Core.execAggregatePipelineVerdict
  dsimp only
  have hu : Core.execIsValidUtf8 cmd = true := (execIsValidUtf8_iff cmd).mpr hutf8
  have hbl : Core.execIsBlank cmd = false := by
    cases hb : Core.execIsBlank cmd
    · rfl
    · exact absurd ((execIsBlank_iff cmd).mp hb) hnotblank
  simp only [hu, Bool.not_true, Bool.false_eq_true, ↓reduceIte, hbl]
  have hl_eq := execLexCommand_eq_specLex cmd
  rw [hlex] at hl_eq
  cases hl : Core.execLexCommand cmd with
  | err code detail => rw [hl] at hl_eq; simp [lexResultToSpec] at hl_eq
  | ok segsCore =>
    rw [hl] at hl_eq; simp only [lexResultToSpec, Except.ok.injEq] at hl_eq
    have hse : segsCore.isEmpty = false := by
      cases segsCore with
      | nil => simp at hl_eq; exact absurd hl_eq hne
      | cons _ _ => rfl
    have hsl : Core.execCheckSegLimits segsCore = true := by
      rw [execCheckSegLimits_iff, hl_eq]; exact hlims
    have hcm : (cls.length != segsCore.length) = false := by
      have hlen' : segsCore.length = segs.length := by
        have := congrArg List.length hl_eq; simpa using this
      simp [hlen, hlen']
    simp only [hse, hsl, hcm, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
    unfold Core.execAggregateClasses Core.execApplyRawSecretHit
    rw [execAggLoop_all_read cls 0 hallread]
    rfl

/-! ### I4: Secret dominance (unbounded, independent) -/

private theorem execAggLoop_secret_dominates (cls : List SegClass) (k : Nat)
    (dec : Decision) (tier : Tier) (dk : DenyKind) (decisive : UInt16)
    (hmem : SegClass.secret ∈ cls) :
    ∃ idx < cls.length,
      cls[idx]? = some .secret ∧
      (∀ j < idx, cls[j]? ≠ some .secret) ∧
      Core.execAggLoop cls k dec tier dk decisive =
        { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := (k + idx).toUInt16 } := by
  induction cls generalizing k dec tier dk decisive with
  | nil => simp at hmem
  | cons c rest ih =>
    unfold Core.execAggLoop
    cases c with
    | secret =>
      refine ⟨0, by simp, rfl, fun j hj => by omega, ?_⟩
      simp
    | forbidden =>
      have hmem' : SegClass.secret ∈ rest := by
        rcases List.mem_cons.mp hmem with h | h
        · cases h
        · exact h
      rcases (by
        by_cases hd : (dec != .deny) = true
        · simp only [hd, ↓reduceIte]
          exact ih (k + 1) .deny .unknown .classification k.toUInt16 hmem'
        · simp only [hd, Bool.false_eq_true, ↓reduceIte]
          exact ih (k + 1) dec tier dk decisive hmem' :
        ∃ idx < rest.length, rest[idx]? = some .secret ∧ (∀ j < idx, rest[j]? ≠ some .secret) ∧
          (if dec != .deny then Core.execAggLoop rest (k + 1) .deny .unknown .classification k.toUInt16
           else Core.execAggLoop rest (k + 1) dec tier dk decisive) =
          { decision := .deny, tier := .unknown, denyKind := .secretPath,
            cause := .aggregated, lexCode := 0x00, decisive := (k + 1 + idx).toUInt16 }) with
        ⟨idx, hidx, hget, hfirst, hres⟩
      refine ⟨idx + 1, by simp; omega, by simpa using hget, ?_, by rw [hres, show k + 1 + idx = k + (idx + 1) by omega]⟩
      intro j hj
      cases j with
      | zero => simp
      | succ j' => simpa using hfirst j' (by omega)
    | unknown =>
      have hmem' : SegClass.secret ∈ rest := by
        rcases List.mem_cons.mp hmem with h | h
        · cases h
        · exact h
      rcases (by
        by_cases hd : (dec != .deny) = true
        · simp only [hd, ↓reduceIte]
          exact ih (k + 1) .deny .unknown .classification k.toUInt16 hmem'
        · simp only [hd, Bool.false_eq_true, ↓reduceIte]
          exact ih (k + 1) dec tier dk decisive hmem' :
        ∃ idx < rest.length, rest[idx]? = some .secret ∧ (∀ j < idx, rest[j]? ≠ some .secret) ∧
          (if dec != .deny then Core.execAggLoop rest (k + 1) .deny .unknown .classification k.toUInt16
           else Core.execAggLoop rest (k + 1) dec tier dk decisive) =
          { decision := .deny, tier := .unknown, denyKind := .secretPath,
            cause := .aggregated, lexCode := 0x00, decisive := (k + 1 + idx).toUInt16 }) with
        ⟨idx, hidx, hget, hfirst, hres⟩
      refine ⟨idx + 1, by simp; omega, by simpa using hget, ?_, by rw [hres, show k + 1 + idx = k + (idx + 1) by omega]⟩
      intro j hj
      cases j with
      | zero => simp
      | succ j' => simpa using hfirst j' (by omega)
    | writeReversible =>
      have hmem' : SegClass.secret ∈ rest := by
        rcases List.mem_cons.mp hmem with h | h
        · cases h
        · exact h
      rcases (by
        by_cases hd : (dec != .deny) = true
        · simp only [hd, ↓reduceIte]
          exact ih (k + 1) .requiresApproval (if tier == .writeIrreversible then .writeIrreversible else .writeReversible) .none k.toUInt16 hmem'
        · simp only [hd, Bool.false_eq_true, ↓reduceIte]
          exact ih (k + 1) dec tier dk decisive hmem' :
        ∃ idx < rest.length, rest[idx]? = some .secret ∧ (∀ j < idx, rest[j]? ≠ some .secret) ∧
          (if dec != .deny then Core.execAggLoop rest (k + 1) .requiresApproval (if tier == .writeIrreversible then .writeIrreversible else .writeReversible) .none k.toUInt16
           else Core.execAggLoop rest (k + 1) dec tier dk decisive) =
          { decision := .deny, tier := .unknown, denyKind := .secretPath,
            cause := .aggregated, lexCode := 0x00, decisive := (k + 1 + idx).toUInt16 }) with
        ⟨idx, hidx, hget, hfirst, hres⟩
      refine ⟨idx + 1, by simp; omega, by simpa using hget, ?_, by rw [hres, show k + 1 + idx = k + (idx + 1) by omega]⟩
      intro j hj
      cases j with
      | zero => simp
      | succ j' => simpa using hfirst j' (by omega)
    | writeIrreversible =>
      have hmem' : SegClass.secret ∈ rest := by
        rcases List.mem_cons.mp hmem with h | h
        · cases h
        · exact h
      rcases (by
        by_cases hd : (dec != .deny) = true
        · simp only [hd, ↓reduceIte]
          exact ih (k + 1) .requiresApproval .writeIrreversible .none k.toUInt16 hmem'
        · simp only [hd, Bool.false_eq_true, ↓reduceIte]
          exact ih (k + 1) dec tier dk decisive hmem' :
        ∃ idx < rest.length, rest[idx]? = some .secret ∧ (∀ j < idx, rest[j]? ≠ some .secret) ∧
          (if dec != .deny then Core.execAggLoop rest (k + 1) .requiresApproval .writeIrreversible .none k.toUInt16
           else Core.execAggLoop rest (k + 1) dec tier dk decisive) =
          { decision := .deny, tier := .unknown, denyKind := .secretPath,
            cause := .aggregated, lexCode := 0x00, decisive := (k + 1 + idx).toUInt16 }) with
        ⟨idx, hidx, hget, hfirst, hres⟩
      refine ⟨idx + 1, by simp; omega, by simpa using hget, ?_, by rw [hres, show k + 1 + idx = k + (idx + 1) by omega]⟩
      intro j hj
      cases j with
      | zero => simp
      | succ j' => simpa using hfirst j' (by omega)
    | read =>
      have hmem' : SegClass.secret ∈ rest := by
        rcases List.mem_cons.mp hmem with h | h
        · cases h
        · exact h
      rcases ih (k + 1) dec tier dk decisive hmem' with ⟨idx, hidx, hget, hfirst, hres⟩
      refine ⟨idx + 1, by simp; omega, by simpa using hget, ?_, by rw [hres, show k + 1 + idx = k + (idx + 1) by omega]⟩
      intro j hj
      cases j with
      | zero => simp
      | succ j' => simpa using hfirst j' (by omega)

/-- Exported L4 I4 theorem on `Core.handleFrame` (unbounded, independent, non-vacuous).
    If any class is `SECRET` and steps 1–4 of Section 6.4 pass, `Core.handleFrame` returns
    a complete 8-byte `OK` response with `decision = DENY` and `denyKind = SECRET_PATH`
    (with `decisive` equal to the first `SECRET` segment index). -/
theorem l4_I4_secret_dominance (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass)
    (segs : List (List (List UInt8)))
    (hcmd : cmd.size ≤ maxCmdLen)
    (hcls : cls.length ≤ maxClasses)
    (hutf8 : Spec.SpecValidUtf8 cmd.data.toList)
    (hnotblank : ¬ Spec.SpecBlank cmd.data.toList)
    (hlex : Spec.specLex cmd.data.toList = .ok segs)
    (hne : segs ≠ [])
    (hlims : Spec.SpecSegLimits segs)
    (hlen : cls.length = segs.length)
    (hsec : SegClass.secret ∈ cls) :
    let req := ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray
    ∃ idx < cls.length,
      cls[idx]? = some .secret ∧
      (∀ j < idx, cls[j]? ≠ some .secret) ∧
      Core.handleFrame req = Core.encodeAggOk
        { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := idx.toUInt16 } ∧
      (Core.handleFrame req).size = 8 ∧
      (Core.handleFrame req)[0]? = some Status.ok.toUInt8 ∧
      (Core.handleFrame req)[1]? = some Decision.deny.toUInt8 ∧
      (Core.handleFrame req)[3]? = some DenyKind.secretPath.toUInt8 := by
  intro req
  rw [handleFrame_op03_valid cmd rawSecretHit cls hcmd hcls]
  unfold Core.execAggregatePipelineVerdict
  have hu : Core.execIsValidUtf8 cmd = true := (execIsValidUtf8_iff cmd).mpr hutf8
  have hbl : Core.execIsBlank cmd = false := by
    cases hb : Core.execIsBlank cmd
    · rfl
    · exact absurd ((execIsBlank_iff cmd).mp hb) hnotblank
  simp only [hu, Bool.not_true, Bool.false_eq_true, ↓reduceIte, hbl]
  have hl_eq := execLexCommand_eq_specLex cmd
  rw [hlex] at hl_eq
  cases hl : Core.execLexCommand cmd with
  | err code detail => rw [hl] at hl_eq; simp [lexResultToSpec] at hl_eq
  | ok segsCore =>
    rw [hl] at hl_eq; simp only [lexResultToSpec, Except.ok.injEq] at hl_eq
    have hse : segsCore.isEmpty = false := by
      cases segsCore with
      | nil => simp at hl_eq; exact absurd hl_eq hne
      | cons _ _ => rfl
    have hsl : Core.execCheckSegLimits segsCore = true := by
      rw [execCheckSegLimits_iff, hl_eq]; exact hlims
    have hcm : (cls.length != segsCore.length) = false := by
      have hlen' : segsCore.length = segs.length := by
        have := congrArg List.length hl_eq; simpa using this
      simp [hlen, hlen']
    simp only [hse, hsl, hcm, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
    unfold Core.execAggregateClasses
    rcases execAggLoop_secret_dominates cls 0 .allow .read .none decisiveNone hsec with
      ⟨idx, hidx, hget, hfirst, hres⟩
    simp only [Nat.zero_add] at hres
    have happ : Core.execApplyRawSecretHit rawSecretHit
        { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := idx.toUInt16 } =
        { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := idx.toUInt16 } := by
      cases rawSecretHit <;> rfl
    refine ⟨idx, hidx, hget, hfirst, by rw [hres, happ], by rw [hres, happ]; rfl,
            by rw [hres, happ]; rfl, by rw [hres, happ]; rfl, by rw [hres, happ]; rfl⟩

/-- Exported L4 I4 Part 1 (D4) on `Core.handleFrame` (unbounded, independent):
    Every OK opcode-0x03 aggregation with `rawSecretHit = true` returns an 8-byte OK response
    with `decision = DENY`, `tier = UNKNOWN`, and `denyKind = SECRET_PATH`. -/
theorem l4_I4_raw_secret_dominance (req : ByteArray)
    (hpos : 1 ≤ req.size) (_hcap : req.size ≤ maxFrameBody)
    (hop : req[0]'(by omega) = 0x03)
    (cmd : ByteArray) (cls : List SegClass)
    (hdec : Core.decodeOp03 req = some (cmd, true, cls))
    (hok : (Core.handleFrame req)[0]? = some Status.ok.toUInt8) :
    (Core.handleFrame req).size = 8 ∧
    (Core.handleFrame req)[0]? = some Status.ok.toUInt8 ∧
    (Core.handleFrame req)[1]? = some Decision.deny.toUInt8 ∧
    (Core.handleFrame req)[2]? = some Tier.unknown.toUInt8 ∧
    (Core.handleFrame req)[3]? = some DenyKind.secretPath.toUInt8 := by
  have hhf : Core.handleFrame req =
      if cmd.size > maxCmdLen || cls.length > maxClasses then
        Core.encodeStatusOnly .limitExceeded
      else
        match Core.execAggregatePipelineVerdict cmd true cls with
        | .error st => Core.encodeStatusOnly st
        | .ok av => Core.encodeAggOk av := by
    unfold Core.handleFrame
    have hne : req.size ≠ 0 := by omega
    simp only [hne, ↓reduceDIte, hop,
               show ((0x03 : UInt8) == 0x01) = false by decide,
               show ((0x03 : UInt8) == 0x02) = false by decide,
               beq_self_eq_true, Bool.false_eq_true, ↓reduceIte, hdec]
    rfl
  rw [hhf] at hok ⊢
  by_cases hlim : (cmd.size > maxCmdLen || cls.length > maxClasses) = true
  · simp only [hlim, ↓reduceIte] at hok
    have : (Core.encodeStatusOnly .limitExceeded)[0]? = some 0x03 := rfl
    rw [this] at hok; simp [Status.toUInt8] at hok
  · simp only [hlim, Bool.false_eq_true, ↓reduceIte] at hok ⊢
    cases hagg : Core.execAggregatePipelineVerdict cmd true cls with
    | error st =>
      rw [hagg] at hok
      have hst0 : (Core.encodeStatusOnly st)[0]? = some st.toUInt8 := rfl
      rw [hst0] at hok
      cases st <;> simp [Status.toUInt8] at hok
      exact absurd hagg (execAggregatePipelineVerdict_ne_error_ok cmd true cls)
    | ok av =>
      rcases execAggregatePipelineVerdict_ok_true hagg with ⟨hdec, htier, hdk⟩
      refine ⟨rfl, rfl, ?_, ?_, ?_⟩
      · change (Core.encodeAggOk av)[1]? = _; rw [show (Core.encodeAggOk av)[1]? = some av.decision.toUInt8 from rfl, hdec]
      · change (Core.encodeAggOk av)[2]? = _; rw [show (Core.encodeAggOk av)[2]? = some av.tier.toUInt8 from rfl, htier]
      · change (Core.encodeAggOk av)[3]? = _; rw [show (Core.encodeAggOk av)[3]? = some av.denyKind.toUInt8 from rfl, hdk]

/-- Exported L4 I4 D4 conjunction theorem (unbounded, independent of L3):
    combines Part 1 (`rawSecretHit = true` on any OK aggregation returns `DENY + SECRET_PATH`)
    and Part 2 (steps 1–4 pass with any `SECRET` class returns `DENY + SECRET_PATH` at the
    least `SECRET` index regardless of `rawSecretHit`). -/
theorem l4_I4_conjunction :
    (∀ (req : ByteArray) (hpos : 1 ≤ req.size) (hcap : req.size ≤ maxFrameBody),
      req[0]'(by omega) = 0x03 →
      ∀ cmd cls, Core.decodeOp03 req = some (cmd, true, cls) →
      (Core.handleFrame req)[0]? = some Status.ok.toUInt8 →
      (Core.handleFrame req).size = 8 ∧
      (Core.handleFrame req)[0]? = some Status.ok.toUInt8 ∧
      (Core.handleFrame req)[1]? = some Decision.deny.toUInt8 ∧
      (Core.handleFrame req)[2]? = some Tier.unknown.toUInt8 ∧
      (Core.handleFrame req)[3]? = some DenyKind.secretPath.toUInt8) ∧
    (∀ (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass)
      (segs : List (List (List UInt8))),
      cmd.size ≤ maxCmdLen →
      cls.length ≤ maxClasses →
      Spec.SpecValidUtf8 cmd.data.toList →
      ¬ Spec.SpecBlank cmd.data.toList →
      Spec.specLex cmd.data.toList = .ok segs →
      segs ≠ [] →
      Spec.SpecSegLimits segs →
      cls.length = segs.length →
      SegClass.secret ∈ cls →
      let req := ByteArray.mk (Spec.specEncodeOp03Req cmd.data.toList rawSecretHit cls).toArray
      ∃ idx < cls.length,
        cls[idx]? = some .secret ∧
        (∀ j < idx, cls[j]? ≠ some .secret) ∧
        Core.handleFrame req = Core.encodeAggOk
          { decision := .deny, tier := .unknown, denyKind := .secretPath,
            cause := .aggregated, lexCode := 0x00, decisive := idx.toUInt16 } ∧
        (Core.handleFrame req).size = 8 ∧
        (Core.handleFrame req)[0]? = some Status.ok.toUInt8 ∧
        (Core.handleFrame req)[1]? = some Decision.deny.toUInt8 ∧
        (Core.handleFrame req)[3]? = some DenyKind.secretPath.toUInt8) :=
  ⟨fun req hpos hcap hop cmd cls hdec hok =>
      l4_I4_raw_secret_dominance req hpos hcap hop cmd cls hdec hok,
   fun cmd rawSecretHit cls segs hcmd hcls hutf8 hnb hlex hne hlims hlen hsec =>
      l4_I4_secret_dominance cmd rawSecretHit cls segs hcmd hcls hutf8 hnb hlex hne hlims hlen hsec⟩

end Gate.Proofs
