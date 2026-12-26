import Gate.Types
import Gate.Core.Utf8
import Gate.Core.Lexer

namespace Gate.Core

/-- Section 6.4 steps 5–6: aggregate segment classes into a verdict. -/
def execAggLoop (cls : List SegClass) (k : Nat)
    (dec : Decision) (tier : Tier) (dk : DenyKind) (decisive : UInt16) : AggVerdict :=
  match cls with
  | [] =>
    { decision := dec, tier := tier, denyKind := dk,
      cause := .aggregated, lexCode := 0x00, decisive := decisive }
  | c :: rest =>
    match c with
    | .secret =>
      { decision := .deny, tier := .unknown, denyKind := .secretPath,
        cause := .aggregated, lexCode := 0x00, decisive := k.toUInt16 }
    | .forbidden | .unknown =>
      if dec != .deny then
        execAggLoop rest (k + 1) .deny .unknown .classification k.toUInt16
      else
        execAggLoop rest (k + 1) dec tier dk decisive
    | .writeReversible =>
      if dec != .deny then
        let t := if tier == .writeIrreversible then .writeIrreversible else .writeReversible
        execAggLoop rest (k + 1) .requiresApproval t .none k.toUInt16
      else
        execAggLoop rest (k + 1) dec tier dk decisive
    | .writeIrreversible =>
      if dec != .deny then
        execAggLoop rest (k + 1) .requiresApproval .writeIrreversible .none k.toUInt16
      else
        execAggLoop rest (k + 1) dec tier dk decisive
    | .read =>
      execAggLoop rest (k + 1) dec tier dk decisive

def execAggregateClasses (cls : List SegClass) : AggVerdict :=
  execAggLoop cls 0 .allow .read .none decisiveNone

/-- D4 final rule on any OK aggregation verdict: if `rawSecretHit` is true, override
    to `(DENY, UNKNOWN, SECRET_PATH, r.cause, r.lexCode, d)`, preserving the least
    `SECRET` segment index only when `r.cause = AGGREGATED` and a `SECRET` class was hit. -/
def execApplyRawSecretHit (rawSecretHit : Bool) (r : AggVerdict) : AggVerdict :=
  if !rawSecretHit then
    r
  else
    let d :=
      if r.cause == .aggregated && r.denyKind == .secretPath then r.decisive
      else decisiveNone
    { decision := .deny, tier := .unknown, denyKind := .secretPath,
      cause := r.cause, lexCode := r.lexCode, decisive := d }

/-- Section 6.4 (D4) AggregatePipelineVerdict. -/
def execAggregatePipelineVerdict (cmd : ByteArray) (rawSecretHit : Bool)
    (cls : List SegClass) : Except Status AggVerdict :=
  let base : Except Status AggVerdict :=
    if !execIsValidUtf8 cmd then
      .ok { decision := .deny, tier := .unknown, denyKind := .classification,
            cause := .invalidUtf8, lexCode := 0x00, decisive := decisiveNone }
    else if execIsBlank cmd then
      .ok { decision := .deny, tier := .unknown, denyKind := .classification,
            cause := .blank, lexCode := 0x00, decisive := decisiveNone }
    else
      match execLexCommand cmd with
      | .err .pathExpansion _ =>
        .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
              cause := .lexError, lexCode := LexCode.pathExpansion.toUInt8,
              decisive := decisiveNone }
      | .err e _ =>
        let dk := if rawSecretHit then DenyKind.secretPath else DenyKind.classification
        .ok { decision := .deny, tier := .unknown, denyKind := dk,
              cause := .lexError, lexCode := e.toUInt8, decisive := decisiveNone }
      | .ok segs =>
        if segs.isEmpty then
          .ok { decision := .deny, tier := .unknown, denyKind := .classification,
                cause := .noSegments, lexCode := 0x00, decisive := decisiveNone }
        else if !execCheckSegLimits segs then
          .error .limitExceeded
        else if cls.length != segs.length then
          .error .classCountMismatch
        else
          .ok (execAggregateClasses cls)
  match base with
  | .error st => .error st
  | .ok r => .ok (execApplyRawSecretHit rawSecretHit r)

end Gate.Core
