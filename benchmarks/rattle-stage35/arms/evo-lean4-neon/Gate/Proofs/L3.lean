import Gate.Types
import Gate.Spec.Model
import Gate.Core.Wire
import Gate.Proofs.Utf8
import Gate.Proofs.Glob
import Gate.Proofs.PathHelpers
import Gate.Proofs.Lexer
import Gate.Proofs.WireHelpers

/-!
  Level L3 (unbounded, all three opcodes):
  Exact byte-for-byte functional equivalence of `Core.handleFrame` to the independent
  formal specification `Spec.specHandleFrame`, quantified over EVERY input frame body
  (all opcodes, unknown opcodes, malformed payloads, over-cap payloads, bad policies,
  and class count mismatches included).
-/

namespace Gate.Proofs

theorem l3_evalPathPolicy_eq (p : ByteArray) (pol : Policy) :
    let res := Core.execEvalPathPolicy p pol
    let sres := Spec.specEvalPathPolicy p.data.toList pol
    res.1 = sres.1 ∧ res.2.data.toList = sres.2 := by
  have hempty : ByteArray.empty.data.toList = [] := rfl
  unfold Core.execEvalPathPolicy Spec.specEvalPathPolicy
  cases hlist : p.data.toList with
  | nil =>
    have hsz : p.size = 0 := by
      have : p.size = p.data.toList.length := rfl
      rw [hlist] at this; exact this
    simp [hsz]
  | cons b0 rest =>
    have hsz : p.size = rest.length + 1 := by
      have : p.size = p.data.toList.length := rfl
      rw [hlist] at this; simpa using this
    have hne0 : p.size ≠ 0 := by omega
    have hb0 : p[0]'(by omega) = b0 := by
      change p.data.toList[0]'(by rw [hlist]; simp) = b0
      simp [hlist]
    simp only [hne0, ↓reduceDIte, hb0]
    by_cases hnsl : (b0 != 0x2F) = true
    · simp [hnsl]
    · simp only [hnsl, Bool.false_eq_true, ↓reduceIte]
      have hkey := execKey_eq_specKey p
      rw [hlist] at hkey
      cases hpk : Core.execKey p with
      | none =>
        rw [hpk] at hkey
        have hnone : (Spec.specUtf8Decode (b0 :: rest)).isSome = false := by
          unfold Spec.specKey at hkey
          cases hd : Spec.specUtf8Decode (b0 :: rest) <;> simp [hd] at hkey ⊢
        simp [hnone]
      | some pKey =>
        rw [hpk] at hkey
        have hsome : (Spec.specUtf8Decode (b0 :: rest)).isSome = true := by
          unfold Spec.specKey at hkey
          cases hd : Spec.specUtf8Decode (b0 :: rest) <;> simp [hd] at hkey ⊢
        simp only [hsome, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
        have hwc := hasWildcardByte_eq p
        rw [hlist] at hwc
        rw [hwc]
        by_cases hw : (b0 :: rest).any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) = true
        · simp [hw]
        · simp only [hw, Bool.false_eq_true, ↓reduceIte]
          have hcan := execCanonicalize_eq p
          rw [hlist] at hcan
          cases hc : Core.execCanonicalize p with
          | none =>
            rw [hc] at hcan; simp only [Option.map_none] at hcan
            rw [← hcan]; simp
          | some c =>
            dsimp only
            rw [hc] at hcan; simp only [Option.map_some] at hcan
            rw [← hcan]
            have hc_utf8 : Spec.SpecValidUtf8 c.data.toList := by
              apply execCanonicalize_validUtf8 _ hc
              unfold Spec.SpecValidUtf8; rw [hlist]; exact hsome
            have hck_some : (Core.execKey c).isSome = true := by
              rw [execKey_isSome_iff]; exact hc_utf8
            cases hck : Core.execKey c with
            | none => rw [hck] at hck_some; simp at hck_some
            | some cKey =>
              dsimp only
              have hck_spec : Spec.specKey c.data.toList = some cKey.toList := by
                have h := execKey_eq_specKey c; rw [hck] at h; exact h.symm
              have hpk_spec : Spec.specKey (b0 :: rest) = some pKey.toList := hkey.symm
              rw [execProtKey_eq_specProtBool pol c.data.toList cKey hck_spec,
                  execProtKey_eq_specProtBool pol (b0 :: rest) pKey hpk_spec,
                  execAnyGlobKey_eq_specAnyBool pol.allow c.data.toList cKey hck_spec,
                  execAnyGlobKey_eq_specAnyBool pol.deny c.data.toList cKey hck_spec,
                  execAnyGlobKey_eq_specAnyBool pol.globalDeny c.data.toList cKey hck_spec,
                  execAnyGlobKey_eq_specAnyBool pol.globalAllowOverride c.data.toList cKey hck_spec]
              split
              · exact ⟨rfl, rfl⟩
              · split
                · split <;> exact ⟨rfl, rfl⟩
                · split
                  · exact ⟨rfl, rfl⟩
                  · split <;> exact ⟨rfl, rfl⟩

private theorem execAggLoop_eq_specAggClassesLoop (cls : List SegClass) (k : Nat)
    (dec : Decision) (tier : Tier) (dk : DenyKind) (decisive : UInt16) :
    Core.execAggLoop cls k dec tier dk decisive =
      Spec.specAggClassesLoop cls k dec tier dk decisive := by
  induction cls generalizing k dec tier dk decisive with
  | nil => rfl
  | cons c rest ih =>
    unfold Core.execAggLoop Spec.specAggClassesLoop
    cases c <;> simp [ih]

private theorem execAggLoop_secret_idx_spec (cls : List SegClass) (k : Nat)
    (dec : Decision) (tier : Tier) (dk : DenyKind) (decisive : UInt16)
    (hdk : dk ≠ .secretPath) :
    let r := Core.execAggLoop cls k dec tier dk decisive
    r.cause = .aggregated ∧
    match Spec.specFirstSecretIdxAux k cls with
    | some idx => r.denyKind = .secretPath ∧ r.decisive = idx.toUInt16
    | none => r.denyKind ≠ .secretPath := by
  induction cls generalizing k dec tier dk decisive with
  | nil =>
    simp [Core.execAggLoop, Spec.specFirstSecretIdxAux, hdk]
  | cons c rest ih =>
    cases c with
    | secret => simp [Core.execAggLoop, Spec.specFirstSecretIdxAux]
    | forbidden =>
      simp only [Core.execAggLoop, Spec.specFirstSecretIdxAux]
      by_cases hdec : (dec != .deny) = true
      · simp only [hdec, ↓reduceIte]
        exact ih (k + 1) .deny .unknown .classification k.toUInt16 (by decide)
      · simp only [hdec, Bool.false_eq_true, ↓reduceIte]
        exact ih (k + 1) dec tier dk decisive hdk
    | unknown =>
      simp only [Core.execAggLoop, Spec.specFirstSecretIdxAux]
      by_cases hdec : (dec != .deny) = true
      · simp only [hdec, ↓reduceIte]
        exact ih (k + 1) .deny .unknown .classification k.toUInt16 (by decide)
      · simp only [hdec, Bool.false_eq_true, ↓reduceIte]
        exact ih (k + 1) dec tier dk decisive hdk
    | writeReversible =>
      simp only [Core.execAggLoop, Spec.specFirstSecretIdxAux]
      by_cases hdec : (dec != .deny) = true
      · simp only [hdec, ↓reduceIte]
        exact ih (k + 1) .requiresApproval _ .none k.toUInt16 (by decide)
      · simp only [hdec, Bool.false_eq_true, ↓reduceIte]
        exact ih (k + 1) dec tier dk decisive hdk
    | writeIrreversible =>
      simp only [Core.execAggLoop, Spec.specFirstSecretIdxAux]
      by_cases hdec : (dec != .deny) = true
      · simp only [hdec, ↓reduceIte]
        exact ih (k + 1) .requiresApproval .writeIrreversible .none k.toUInt16 (by decide)
      · simp only [hdec, Bool.false_eq_true, ↓reduceIte]
        exact ih (k + 1) dec tier dk decisive hdk
    | read =>
      simp only [Core.execAggLoop, Spec.specFirstSecretIdxAux]
      exact ih (k + 1) dec tier dk decisive hdk

private theorem execApplyRawSecretHit_eq_spec_nonAgg (rawSecretHit : Bool) (cls : List SegClass)
    (r : AggVerdict) (h : r.cause ≠ .aggregated) :
    Core.execApplyRawSecretHit rawSecretHit r = Spec.specApplyRawSecretHit rawSecretHit cls r := by
  unfold Core.execApplyRawSecretHit Spec.specApplyRawSecretHit
  have hbeq : (r.cause == .aggregated) = false := by
    cases hc : r.cause with
    | aggregated => exact absurd hc h
    | invalidUtf8 => rfl
    | blank => rfl
    | lexError => rfl
    | noSegments => rfl
  cases rawSecretHit <;> simp [hbeq]

private theorem execApplyRawSecretHit_eq_spec_agg (rawSecretHit : Bool) (cls : List SegClass) :
    Core.execApplyRawSecretHit rawSecretHit (Core.execAggregateClasses cls) =
      Spec.specApplyRawSecretHit rawSecretHit cls (Spec.specAggClasses cls) := by
  have heq : Core.execAggregateClasses cls = Spec.specAggClasses cls :=
    execAggLoop_eq_specAggClassesLoop cls 0 .allow .read .none decisiveNone
  rw [heq]
  have hspec := execAggLoop_secret_idx_spec cls 0 .allow .read .none decisiveNone (by decide)
  rw [show Core.execAggLoop cls 0 .allow .read .none decisiveNone = Spec.specAggClasses cls from heq] at hspec
  rcases hspec with ⟨hcause, hidx⟩
  unfold Core.execApplyRawSecretHit Spec.specApplyRawSecretHit Spec.specFirstSecretIdx
  cases rawSecretHit
  · rfl
  · have hca : (Cause.aggregated == Cause.aggregated) = true := rfl
    have hsp : (DenyKind.secretPath == DenyKind.secretPath) = true := rfl
    simp only [Bool.not_true, Bool.false_eq_true, ↓reduceIte, hcause, hca, Bool.true_and]
    cases hf : Spec.specFirstSecretIdxAux 0 cls with
    | none =>
      rw [hf] at hidx
      have hne : ((Spec.specAggClasses cls).denyKind == .secretPath) = false := by
        cases hdk : (Spec.specAggClasses cls).denyKind with
        | secretPath => exact absurd hdk hidx
        | none => rfl
        | classification => rfl
      simp [hne]
    | some idx =>
      rw [hf] at hidx
      simp [hidx.1, hidx.2, hsp]

theorem l3_aggregatePipelineVerdict_eq (cmd : ByteArray) (rawSecretHit : Bool) (cls : List SegClass) :
    Core.execAggregatePipelineVerdict cmd rawSecretHit cls =
      Spec.specAggregatePipelineVerdict cmd.data.toList rawSecretHit cls := by
  unfold Core.execAggregatePipelineVerdict Spec.specAggregatePipelineVerdict
  dsimp only
  rw [execIsValidUtf8_eq, execIsBlank_eq_specIsBlank]
  by_cases hu : (Spec.specUtf8Decode cmd.data.toList).isSome = true
  · simp only [hu, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
    by_cases hbl : Spec.specIsBlank cmd.data.toList = true
    · simp only [hbl, ↓reduceIte]
      exact congrArg Except.ok (execApplyRawSecretHit_eq_spec_nonAgg rawSecretHit cls _ (by decide))
    · simp only [hbl, Bool.false_eq_true, ↓reduceIte]
      have hl := execLexCommand_eq_specLex cmd
      cases h : Core.execLexCommand cmd with
      | err code detail =>
        rw [h] at hl; simp only [lexResultToSpec] at hl
        rw [← hl]
        cases code <;> exact congrArg Except.ok (execApplyRawSecretHit_eq_spec_nonAgg rawSecretHit cls _ (by simp))
      | ok segs =>
        rw [h] at hl; simp only [lexResultToSpec] at hl
        rw [← hl]
        dsimp only
        have hempty : segs.isEmpty = (segs.map (fun s => s.map (·.data.toList))).isEmpty := by
          cases segs <;> rfl
        rw [hempty, execCheckSegLimits_eq, ← List.length_map (f := fun s : List ByteArray => s.map (·.data.toList))]
        by_cases he : (segs.map (fun s => s.map (·.data.toList))).isEmpty = true
        · simp only [he, ↓reduceIte]
          exact congrArg Except.ok (execApplyRawSecretHit_eq_spec_nonAgg rawSecretHit cls _ (by decide))
        · simp only [he, Bool.false_eq_true, ↓reduceIte]
          by_cases hlim : Spec.specCheckSegLimits (segs.map (fun s => s.map (·.data.toList))) = true
          · simp only [hlim, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
            by_cases hcm : (cls.length != (segs.map (fun s => s.map (·.data.toList))).length) = true
            · simp only [hcm, ↓reduceIte]
            · simp only [hcm, Bool.false_eq_true, ↓reduceIte]
              exact congrArg Except.ok (execApplyRawSecretHit_eq_spec_agg rawSecretHit cls)
          · simp only [hlim, Bool.not_false, ↓reduceIte]
  · simp only [hu, Bool.not_false, ↓reduceIte]
    exact congrArg Except.ok (execApplyRawSecretHit_eq_spec_nonAgg rawSecretHit cls _ (by decide))

private theorem handleFrame_toList_eq_spec (body : ByteArray) :
    (Core.handleFrame body).data.toList = Spec.specHandleFrameList body.data.toList := by
  unfold Core.handleFrame Spec.specHandleFrameList
  cases hlist : body.data.toList with
  | nil =>
    have hsz : body.size = 0 := by
      have : body.size = body.data.toList.length := rfl
      rw [hlist] at this; exact this
    simp [hsz, encodeStatusOnly_toList]
  | cons op payload =>
    have hsz : body.size = payload.length + 1 := by
      have : body.size = body.data.toList.length := rfl
      rw [hlist] at this; simpa using this
    have hne0 : body.size ≠ 0 := by omega
    have hop : body[0]'(by omega) = op := by
      change body.data.toList[0]'(by rw [hlist]; simp) = op
      simp [hlist]
    have hdrop1 : body.data.toList.drop 1 = payload := by simp [hlist]
    simp only [hne0, ↓reduceDIte, hop]
    by_cases hop1 : (op == 0x01) = true
    · simp only [hop1, ↓reduceIte]
      have hd := decodeOp01_eq_spec body
      rw [hdrop1] at hd
      cases h1 : Core.decodeOp01 body with
      | none =>
        rw [h1] at hd; simp only [Option.map_none] at hd; rw [← hd]; rfl
      | some p =>
        rcases p with ⟨path, pol⟩
        rw [h1] at hd; simp only [Option.map_some] at hd; rw [← hd]
        dsimp only
        rw [execCheckPathCaps_eq, execIsValidPolicy_eq]
        by_cases hcap : Spec.specCheckPathCaps path.data.toList pol = true
        · simp only [hcap, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
          by_cases hvp : Spec.specIsValidPolicy pol = true
          · simp only [hvp, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
            have ⟨hv, hc⟩ := l3_evalPathPolicy_eq path pol
            rw [encodePathOk_toList, hv, hc]
          · simp [hvp, encodeStatusOnly_toList]
        · simp [hcap, encodeStatusOnly_toList]
    · simp only [hop1, Bool.false_eq_true, ↓reduceIte]
      by_cases hop2 : (op == 0x02) = true
      · simp only [hop2, ↓reduceIte]
        have hd := decodeOp02_eq_spec body
        rw [hdrop1] at hd
        cases h2 : Core.decodeOp02 body with
        | none =>
          rw [h2] at hd; simp only [Option.map_none] at hd; rw [← hd]; rfl
        | some cmd =>
          rw [h2] at hd; simp only [Option.map_some] at hd; rw [← hd]
          dsimp only
          have hclen : cmd.size = cmd.data.toList.length := rfl
          rw [hclen]
          by_cases hcl : cmd.data.toList.length > maxCmdLen
          · simp only [hcl, ↓reduceIte, encodeStatusOnly_toList]
          · simp only [hcl, ↓reduceIte]
            have hl := execLexCommand_eq_specLex cmd
            cases hlex : Core.execLexCommand cmd with
            | err code detail =>
              rw [hlex] at hl; simp only [lexResultToSpec] at hl; rw [← hl]; rfl
            | ok segs =>
              rw [hlex] at hl; simp only [lexResultToSpec] at hl; rw [← hl]
              dsimp only
              rw [execCheckSegLimits_eq]
              split
              · rfl
              · exact encodeLexOk_toList segs
      · simp only [hop2, Bool.false_eq_true, ↓reduceIte]
        by_cases hop3 : (op == 0x03) = true
        · simp only [hop3, ↓reduceIte]
          have hd := decodeOp03_eq_spec body
          rw [hdrop1] at hd
          cases h3 : Core.decodeOp03 body with
          | none =>
            rw [h3] at hd; simp only [Option.map_none] at hd; rw [← hd]; rfl
          | some p =>
            rcases p with ⟨cmd, rh, cls⟩
            rw [h3] at hd; simp only [Option.map_some] at hd; rw [← hd]
            dsimp only
            have hclen : cmd.size = cmd.data.toList.length := rfl
            rw [hclen]
            by_cases hcap : (cmd.data.toList.length > maxCmdLen || cls.length > maxClasses) = true
            · simp only [hcap, ↓reduceIte, encodeStatusOnly_toList]
            · simp only [hcap, Bool.false_eq_true, ↓reduceIte]
              rw [l3_aggregatePipelineVerdict_eq]
              cases Spec.specAggregatePipelineVerdict cmd.data.toList rh cls <;> rfl
        · simp [hop3, encodeStatusOnly_toList]

/-- Exported unbounded L3 theorem (unrestricted over ALL `ByteArray` frame bodies):
    exact byte-for-byte equality between `Core.handleFrame` and `Spec.specHandleFrame`. -/
theorem l3_handleFrame_eq_specHandleFrame (body : ByteArray) :
    Core.handleFrame body = Spec.specHandleFrame body := by
  have h := handleFrame_toList_eq_spec body
  unfold Spec.specHandleFrame
  cases hr : Core.handleFrame body with
  | mk arr =>
    cases arr with
    | mk l =>
      rw [hr] at h
      simp at h
      subst h
      rfl

/-- Exported unbounded L3 theorem over the Section 7.3 frame cap `1 ≤ body.size ≤ 65536`. -/
theorem l3_handleFrame_within_caps (body : ByteArray)
    (_hlo : 1 ≤ body.size) (_hhi : body.size ≤ maxFrameBody) :
    Core.handleFrame body = Spec.specHandleFrame body :=
  l3_handleFrame_eq_specHandleFrame body

end Gate.Proofs
