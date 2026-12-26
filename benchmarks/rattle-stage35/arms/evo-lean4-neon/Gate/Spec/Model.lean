import Gate.Spec.Predicates

/-!
  Complete L3 formal specification model (Sections 4–7).
  `Gate.Proofs.L4` MUST NOT import this module (Section 3.2 Rule 2 independence).
-/

namespace Gate.Spec

/-- Section 5.2 EVAL(p, policy). -/
def specEvalPathPolicy (p : List UInt8) (pol : Policy) : Verdict × List UInt8 :=
  match p with
  | [] => (.refusedRelative, [])
  | b0 :: _ =>
    if b0 != 0x2F then
      (.refusedRelative, [])
    else if !(specUtf8Decode p).isSome then
      (.refusedInvalidUtf8, [])
    else if p.any (fun b => b == 0x2A || b == 0x3F || b == 0x5B || b == 0x5D) then
      (.refusedWildcard, [])
    else
      match specCanonicalize p with
      | none => (.refusedEscapesRoot, [])
      | some c =>
        if specProtBool pol c || specProtBool pol p then
          (.denyProtected, c)
        else if specAnyBool (pol.deny.map (·.data.toList)) c then
          if !pol.allow.isEmpty then
            (.denyRule, c)
          else
            (.denyDenylist, c)
        else if specAnyBool (pol.globalDeny.map (·.data.toList)) c &&
                !specAnyBool (pol.globalAllowOverride.map (·.data.toList)) c then
          (.denyDenylist, c)
        else if !pol.allow.isEmpty && !specAnyBool (pol.allow.map (·.data.toList)) c then
          (.denyNotAllowlisted, c)
        else
          (.allow, c)

/-- Section 6.4 steps 5–6: class aggregation. -/
def specAggClassesLoop (cls : List SegClass) (k : Nat)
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
        specAggClassesLoop rest (k + 1) .deny .unknown .classification k.toUInt16
      else
        specAggClassesLoop rest (k + 1) dec tier dk decisive
    | .writeReversible =>
      if dec != .deny then
        let t := if tier == .writeIrreversible then .writeIrreversible else .writeReversible
        specAggClassesLoop rest (k + 1) .requiresApproval t .none k.toUInt16
      else
        specAggClassesLoop rest (k + 1) dec tier dk decisive
    | .writeIrreversible =>
      if dec != .deny then
        specAggClassesLoop rest (k + 1) .requiresApproval .writeIrreversible .none k.toUInt16
      else
        specAggClassesLoop rest (k + 1) dec tier dk decisive
    | .read =>
      specAggClassesLoop rest (k + 1) dec tier dk decisive

def specAggClasses (cls : List SegClass) : AggVerdict :=
  specAggClassesLoop cls 0 .allow .read .none decisiveNone

/-- Least zero-based index of `SegClass.secret` in `cls`, if any. -/
def specFirstSecretIdxAux (k : Nat) : List SegClass → Option Nat
  | [] => none
  | .secret :: _ => some k
  | _ :: rest => specFirstSecretIdxAux (k + 1) rest

def specFirstSecretIdx (cls : List SegClass) : Option Nat :=
  specFirstSecretIdxAux 0 cls

/-- D4 final rule on any OK aggregation verdict, transcribed directly from prose. -/
def specApplyRawSecretHit (rawSecretHit : Bool) (cls : List SegClass) (r : AggVerdict) : AggVerdict :=
  if !rawSecretHit then
    r
  else
    let d :=
      if r.cause == .aggregated then
        match specFirstSecretIdx cls with
        | some idx => idx.toUInt16
        | none => decisiveNone
      else
        decisiveNone
    { decision := .deny, tier := .unknown, denyKind := .secretPath,
      cause := r.cause, lexCode := r.lexCode, decisive := d }

/-- Section 6.4 (D4) AggregatePipelineVerdict. -/
def specAggregatePipelineVerdict (cmd : List UInt8) (rawSecretHit : Bool)
    (cls : List SegClass) : Except Status AggVerdict :=
  let base : Except Status AggVerdict :=
    if !(specUtf8Decode cmd).isSome then
      .ok { decision := .deny, tier := .unknown, denyKind := .classification,
            cause := .invalidUtf8, lexCode := 0x00, decisive := decisiveNone }
    else if specIsBlank cmd then
      .ok { decision := .deny, tier := .unknown, denyKind := .classification,
            cause := .blank, lexCode := 0x00, decisive := decisiveNone }
    else
      match specLex cmd with
      | .error (.pathExpansion, _) =>
        .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
              cause := .lexError, lexCode := LexCode.pathExpansion.toUInt8,
              decisive := decisiveNone }
      | .error (e, _) =>
        .ok { decision := .deny, tier := .unknown,
              denyKind := if rawSecretHit then .secretPath else .classification,
              cause := .lexError, lexCode := e.toUInt8, decisive := decisiveNone }
      | .ok segs =>
        if segs.isEmpty then
          .ok { decision := .deny, tier := .unknown, denyKind := .classification,
                cause := .noSegments, lexCode := 0x00, decisive := decisiveNone }
        else if !specCheckSegLimits segs then
          .error .limitExceeded
        else if cls.length != segs.length then
          .error .classCountMismatch
        else
          .ok (specAggClasses cls)
  match base with
  | .error st => .error st
  | .ok r => .ok (specApplyRawSecretHit rawSecretHit cls r)

/-- Section 7 complete frame handler specification (list of bytes in -> list of bytes out). -/
def specHandleFrameList (body : List UInt8) : List UInt8 :=
  match body with
  | [] => [Status.unknownOpcode.toUInt8]
  | op :: payload =>
    if op == 0x01 then
      match specDecodeOp01 payload with
      | none => [Status.malformed.toUInt8]
      | some (path, pol) =>
        if !specCheckPathCaps path pol then
          [Status.limitExceeded.toUInt8]
        else if !specIsValidPolicy pol then
          [Status.badPolicy.toUInt8]
        else
          let (v, canon) := specEvalPathPolicy path pol
          specEncodePathOk v canon
    else if op == 0x02 then
      match specDecodeOp02 payload with
      | none => [Status.malformed.toUInt8]
      | some cmd =>
        if cmd.length > maxCmdLen then
          [Status.limitExceeded.toUInt8]
        else
          match specLex cmd with
          | .error (code, detail) => specEncodeLexErr code detail
          | .ok segs =>
            if !specCheckSegLimits segs then
              [Status.limitExceeded.toUInt8]
            else
              specEncodeLexOk segs
    else if op == 0x03 then
      match specDecodeOp03 payload with
      | none => [Status.malformed.toUInt8]
      | some (cmd, rawSecretHit, cls) =>
        if cmd.length > maxCmdLen || cls.length > maxClasses then
          [Status.limitExceeded.toUInt8]
        else
          match specAggregatePipelineVerdict cmd rawSecretHit cls with
          | .error st => [st.toUInt8]
          | .ok av => specEncodeAggOk av
    else
      [Status.unknownOpcode.toUInt8]

/-- Section 7 complete frame handler specification on ByteArray. -/
def specHandleFrame (body : ByteArray) : ByteArray :=
  ByteArray.mk (specHandleFrameList body.data.toList).toArray

end Gate.Spec
