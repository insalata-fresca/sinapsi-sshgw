import Gate.Types
import Gate.Core.Wire
import Gate.Proofs.PathHelpers
import Gate.Proofs.Lexer
import Gate.Proofs.WireHelpers

/-!
  Level L2 (unbounded): Termination, panic-freedom, and response framing size bounds
  (`1 ≤ (Core.handleFrame body).size ≤ 65536`) for every frame body up to 65,536 bytes
  (in fact for all `ByteArray` inputs).

  Termination and panic-freedom of every core function are established directly by Lean's
  kernel totality checker (zero `partial`, zero `panic!`/`[i]!`, zero `unsafe`/`extern`).
  This module additionally proves that the core response ALWAYS obeys the Section 7.1
  framing size invariant `1 ≤ resp.size ≤ 65536`.
-/

namespace Gate.Proofs

private theorem pushTokens_size (buf : ByteArray) (toks : List ByteArray) :
    (Core.pushTokens buf toks).size = buf.size + 2 * toks.length + segBytesSum toks := by
  induction toks generalizing buf with
  | nil => simp [Core.pushTokens, segBytesSum]
  | cons t ts ih =>
    simp only [Core.pushTokens, List.length_cons]
    rw [ih, segBytesSum_cons]
    have hpb : (Core.pushBytes buf t).size = buf.size + 2 + t.size := by
      unfold Core.pushBytes Core.pushU16BE
      rw [ByteArray.size_append, ByteArray.size_push, ByteArray.size_push]
    rw [hpb]
    omega

private theorem countTotalTokens_cons (s : List ByteArray) (ss : List (List ByteArray)) :
    Core.countTotalTokens (s :: ss) = s.length + Core.countTotalTokens ss := by
  unfold Core.countTotalTokens
  have hgen : ∀ (l : List (List ByteArray)) (init : Nat),
      l.foldl (fun acc x => acc + x.length) init = init + l.foldl (fun acc x => acc + x.length) 0 := by
    intro l; induction l with
    | nil => intro _; simp
    | cons x rest ih =>
      intro init; simp only [List.foldl_cons]; rw [ih (init + x.length), ih (0 + x.length)]; omega
  simpa using hgen ss (0 + s.length)

private theorem pushSegs_size (buf : ByteArray) (segs : List (List ByteArray)) :
    (Core.pushSegs buf segs).size =
      buf.size + 2 * segs.length + 2 * Core.countTotalTokens segs + segsBytesSum segs := by
  induction segs generalizing buf with
  | nil => simp [Core.pushSegs, Core.countTotalTokens, segsBytesSum]
  | cons s ss ih =>
    simp only [Core.pushSegs, List.length_cons]
    rw [ih, pushTokens_size, countTotalTokens_cons, segsBytesSum_cons]
    have hu16 : (Core.pushU16BE buf s.length).size = buf.size + 2 := by
      unfold Core.pushU16BE
      rw [ByteArray.size_push, ByteArray.size_push]
    rw [hu16]
    omega

private theorem encodePathOk_size (v : Verdict) (canon : ByteArray) :
    (Core.encodePathOk v canon).size = 4 + canon.size := by
  have h := congrArg List.length (encodePathOk_toList v canon)
  change (Core.encodePathOk v canon).size = (Spec.specEncodePathOk v canon.data.toList).length at h
  rw [h]
  unfold Spec.specEncodePathOk Spec.specEncodeBytes Spec.specEncodeU16BE
  simp only [List.length_append, List.length_cons, List.length_nil]
  have : canon.data.toList.length = canon.size := rfl
  omega

private theorem execEvalPathPolicy_canon_size_le (p : ByteArray) (pol : Policy) :
    (Core.execEvalPathPolicy p pol).2.size ≤ p.size := by
  unfold Core.execEvalPathPolicy
  by_cases h0 : p.size = 0
  · simp [h0, ByteArray.size_empty]
  · simp only [h0, ↓reduceDIte]
    by_cases hsl : (p[0]'(by omega) != 0x2F) = true
    · simp [hsl, ByteArray.size_empty]
    · simp only [hsl, Bool.false_eq_true, ↓reduceIte]
      have hslEq : p[0]'(by omega) = 0x2F := by
        have hne : (p[0]'(by omega) == 0x2F) = true := by
          cases hb : (p[0]'(by omega) == 0x2F) <;> simp [bne, hb] at hsl ⊢
        exact beq_iff_eq.mp hne
      cases Core.execKey p with
      | none => simp [ByteArray.size_empty]
      | some pKey =>
        by_cases hw : Core.hasWildcardByte p = true
        · simp [hw, ByteArray.size_empty]
        · simp only [hw, Bool.false_eq_true, ↓reduceIte]
          cases hc : Core.execCanonicalize p with
          | none => simp [ByteArray.size_empty]
          | some c =>
            dsimp only
            have hle := execCanonicalize_size_le (by omega) hslEq hc
            cases Core.execKey c with
            | none => simp [ByteArray.size_empty]
            | some cKey =>
              dsimp only
              split
              · exact hle
              · split
                · split
                  · exact hle
                  · split <;> exact hle
                · split <;> exact hle

/-- Unbounded L2 theorem: `Core.handleFrame` is total, panic-free, and for EVERY input
    `ByteArray` returns a non-empty response within the 65,536-byte wire framing cap. -/
theorem l2_handleFrame_unrestricted (body : ByteArray) :
    1 ≤ (Core.handleFrame body).size ∧ (Core.handleFrame body).size ≤ maxFrameBody := by
  unfold Core.handleFrame
  have hst : ∀ st : Status, (Core.encodeStatusOnly st).size = 1 := fun _ => rfl
  by_cases h0 : body.size = 0
  · simp [h0, hst, maxFrameBody]
  · simp only [h0, ↓reduceDIte]
    by_cases hop1 : (body[0]'(by omega) == 0x01) = true
    · simp only [hop1, ↓reduceIte]
      cases hd : Core.decodeOp01 body with
      | none => simp [hst, maxFrameBody]
      | some p =>
        rcases p with ⟨path, pol⟩
        dsimp only
        by_cases hcaps : Core.execCheckPathCaps path pol = true
        · simp only [hcaps, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
          by_cases hvp : Core.execIsValidPolicy pol = true
          · simp only [hvp, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
            rw [encodePathOk_size]
            have hple : path.size ≤ maxPathLen := by
              unfold Core.execCheckPathCaps at hcaps
              simp only [Bool.and_eq_true] at hcaps
              exact decide_eq_true_eq.mp hcaps.1.1.1.1.1.1.1.1
            have hcle := execEvalPathPolicy_canon_size_le path pol
            unfold maxPathLen maxFrameBody at *
            omega
          · simp [hvp, hst, maxFrameBody]
        · simp [hcaps, hst, maxFrameBody]
    · simp only [hop1, Bool.false_eq_true, ↓reduceIte]
      by_cases hop2 : (body[0]'(by omega) == 0x02) = true
      · simp only [hop2, ↓reduceIte]
        cases hd : Core.decodeOp02 body with
        | none => simp [hst, maxFrameBody]
        | some cmd =>
          by_cases hcl : cmd.size > maxCmdLen
          · simp [hcl, hst, maxFrameBody]
          · simp only [hcl, ↓reduceIte]
            cases hl : Core.execLexCommand cmd with
            | err code detail =>
              have hsz : (Core.encodeLexErr code detail).size = 3 := rfl
              rw [hsz]; unfold maxFrameBody; omega
            | ok segs =>
              by_cases hlim : Core.execCheckSegLimits segs = true
              · simp only [hlim, Bool.not_true, Bool.false_eq_true, ↓reduceIte]
                unfold Core.encodeLexOk
                rw [pushSegs_size]
                have hu16 : (Core.pushU16BE (ByteArray.mk #[Status.ok.toUInt8, LexCode.lexed.toUInt8, 0x00]) segs.length).size = 5 := rfl
                rw [hu16]
                unfold Core.execCheckSegLimits at hlim
                simp only [Bool.and_eq_true, decide_eq_true_eq] at hlim
                have hbytes := execLexCommand_bytes_le hl
                unfold maxSegments maxTotalTokens maxCmdLen maxFrameBody at *
                omega
              · simp [hlim, hst, maxFrameBody]
      · simp only [hop2, Bool.false_eq_true, ↓reduceIte]
        by_cases hop3 : (body[0]'(by omega) == 0x03) = true
        · simp only [hop3, ↓reduceIte]
          cases hd : Core.decodeOp03 body with
          | none => simp [hst, maxFrameBody]
          | some p =>
            rcases p with ⟨cmd, rh, cls⟩
            dsimp only
            by_cases hcap : (cmd.size > maxCmdLen || cls.length > maxClasses) = true
            · simp [hcap, hst, maxFrameBody]
            · simp only [hcap, Bool.false_eq_true, ↓reduceIte]
              cases Core.execAggregatePipelineVerdict cmd rh cls with
              | error st => simp [hst, maxFrameBody]
              | ok av =>
                have hsz : (Core.encodeAggOk av).size = 8 := rfl
                rw [hsz]; unfold maxFrameBody; omega
        · simp [hop3, hst, maxFrameBody]

/-- Exported L2 theorem restricted to the Section 7.3 frame cap `1 ≤ body.size ≤ 65536`. -/
theorem l2_handleFrame_bounded (body : ByteArray) (_hlo : 1 ≤ body.size) (_hhi : body.size ≤ maxFrameBody) :
    1 ≤ (Core.handleFrame body).size ∧ (Core.handleFrame body).size ≤ maxFrameBody :=
  l2_handleFrame_unrestricted body

end Gate.Proofs
