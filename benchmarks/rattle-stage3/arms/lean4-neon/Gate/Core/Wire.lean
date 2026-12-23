import Gate.Types
import Gate.Core.PathPolicy
import Gate.Core.Lexer
import Gate.Core.Aggregate

namespace Gate.Core

/-! ### Wire decoding helpers (total, bounds-checked, zero-panic) -/

def readU8 (bs : ByteArray) (pos : Nat) : Option (UInt8 × Nat) :=
  if h : pos < bs.size then
    some (bs[pos], pos + 1)
  else
    none

def readU16BE (bs : ByteArray) (pos : Nat) : Option (Nat × Nat) :=
  if h : pos + 1 < bs.size then
    let hi := bs[pos]'(by omega)
    let lo := bs[pos + 1]
    some ((hi.toNat <<< 8) ||| lo.toNat, pos + 2)
  else
    none

def readBytes (bs : ByteArray) (pos : Nat) : Option (ByteArray × Nat) :=
  match readU16BE bs pos with
  | none => none
  | some (len, pos1) =>
    if pos1 + len ≤ bs.size then
      some (bs.extract pos1 (pos1 + len), pos1 + len)
    else
      none

def readBytesListLoop (bs : ByteArray) (pos : Nat) (rem : Nat)
    (accRev : List ByteArray) : Option (List ByteArray × Nat) :=
  match rem with
  | 0 => some (accRev.reverse, pos)
  | r + 1 =>
    match readBytes bs pos with
    | none => none
    | some (item, pos') => readBytesListLoop bs pos' r (item :: accRev)

def readBytesList (bs : ByteArray) (pos : Nat) : Option (List ByteArray × Nat) :=
  match readU16BE bs pos with
  | none => none
  | some (count, pos1) => readBytesListLoop bs pos1 count []

def readClassesLoop (bs : ByteArray) (pos : Nat) (rem : Nat)
    (accRev : List SegClass) : Option (List SegClass × Nat) :=
  match rem with
  | 0 => some (accRev.reverse, pos)
  | r + 1 =>
    match readU8 bs pos with
    | none => none
    | some (b, pos') =>
      match SegClass.fromUInt8? b with
      | none => none
      | some sc => readClassesLoop bs pos' r (sc :: accRev)

def readClasses (bs : ByteArray) (pos : Nat) : Option (List SegClass × Nat) :=
  match readU16BE bs pos with
  | none => none
  | some (count, pos1) =>
    if pos1 + count ≤ bs.size then
      readClassesLoop bs pos1 count []
    else
      none

/-! ### Wire encoding helpers -/

@[inline] def pushU16BE (buf : ByteArray) (n : Nat) : ByteArray :=
  let hi : UInt8 := ((n >>> 8) &&& 0xFF).toUInt8
  let lo : UInt8 := (n &&& 0xFF).toUInt8
  (buf.push hi).push lo

@[inline] def pushBytes (buf : ByteArray) (bs : ByteArray) : ByteArray :=
  (pushU16BE buf bs.size) ++ bs

def pushTokens (buf : ByteArray) : List ByteArray → ByteArray
  | [] => buf
  | t :: ts => pushTokens (pushBytes buf t) ts

def pushSegs (buf : ByteArray) : List (List ByteArray) → ByteArray
  | [] => buf
  | s :: ss =>
    let buf1 := pushU16BE buf s.length
    let buf2 := pushTokens buf1 s
    pushSegs buf2 ss

def encodeStatusOnly (st : Status) : ByteArray :=
  ByteArray.mk #[st.toUInt8]

def encodePathOk (v : Verdict) (canon : ByteArray) : ByteArray :=
  let buf := ByteArray.emptyWithCapacity (4 + canon.size)
  let buf := (buf.push Status.ok.toUInt8).push v.toUInt8
  pushBytes buf canon

def encodeLexErr (code : LexCode) (detail : UInt8) : ByteArray :=
  ByteArray.mk #[Status.ok.toUInt8, code.toUInt8, detail]

def encodeLexOk (segs : List (List ByteArray)) : ByteArray :=
  let buf := ByteArray.mk #[Status.ok.toUInt8, LexCode.lexed.toUInt8, 0x00]
  let buf := pushU16BE buf segs.length
  pushSegs buf segs

def encodeAggOk (av : AggVerdict) : ByteArray :=
  let dHi : UInt8 := ((av.decisive.toNat >>> 8) &&& 0xFF).toUInt8
  let dLo : UInt8 := (av.decisive.toNat &&& 0xFF).toUInt8
  ByteArray.mk #[
    Status.ok.toUInt8,
    av.decision.toUInt8,
    av.tier.toUInt8,
    av.denyKind.toUInt8,
    av.cause.toUInt8,
    av.lexCode,
    dHi,
    dLo
  ]

/-! ### Per-opcode request decoding and dispatch -/

def decodeOp01 (body : ByteArray) : Option (ByteArray × Policy) :=
  match readBytes body 1 with
  | none => none
  | some (path, p1) =>
    match readBytesList body p1 with
    | none => none
    | some (prot, p2) =>
      match readBytesList body p2 with
      | none => none
      | some (safe, p3) =>
        match readBytesList body p3 with
        | none => none
        | some (gDeny, p4) =>
          match readBytesList body p4 with
          | none => none
          | some (gAllowOv, p5) =>
            match readBytesList body p5 with
            | none => none
            | some (allow, p6) =>
              match readBytesList body p6 with
              | none => none
              | some (deny, p7) =>
                if p7 == body.size then
                  some (path, {
                    protectedRules := prot,
                    safe := safe,
                    globalDeny := gDeny,
                    globalAllowOverride := gAllowOv,
                    allow := allow,
                    deny := deny
                  })
                else
                  none

def decodeOp02 (body : ByteArray) : Option ByteArray :=
  match readBytes body 1 with
  | none => none
  | some (cmd, p1) =>
    if p1 == body.size then some cmd else none

def decodeOp03 (body : ByteArray) : Option (ByteArray × Bool × List SegClass) :=
  match readBytes body 1 with
  | none => none
  | some (cmd, p1) =>
    match readU8 body p1 with
    | none => none
    | some (rawHitByte, p2) =>
      if rawHitByte > 0x01 then
        none
      else
        match readClasses body p2 with
        | none => none
        | some (cls, p3) =>
          if p3 == body.size then
            some (cmd, rawHitByte == 0x01, cls)
          else
            none

/-- Pure, total core entry point: one frame body in -> one response body out. -/
def handleFrame (body : ByteArray) : ByteArray :=
  if h0 : body.size = 0 then
    encodeStatusOnly .unknownOpcode
  else
    let opcode := body[0]'(by omega)
    if opcode == 0x01 then
      match decodeOp01 body with
      | none => encodeStatusOnly .malformed
      | some (path, pol) =>
        if !execCheckPathCaps path pol then
          encodeStatusOnly .limitExceeded
        else if !execIsValidPolicy pol then
          encodeStatusOnly .badPolicy
        else
          let (v, canon) := execEvalPathPolicy path pol
          encodePathOk v canon
    else if opcode == 0x02 then
      match decodeOp02 body with
      | none => encodeStatusOnly .malformed
      | some cmd =>
        if cmd.size > maxCmdLen then
          encodeStatusOnly .limitExceeded
        else
          match execLexCommand cmd with
          | .err code detail => encodeLexErr code detail
          | .ok segs =>
            if !execCheckSegLimits segs then
              encodeStatusOnly .limitExceeded
            else
              encodeLexOk segs
    else if opcode == 0x03 then
      match decodeOp03 body with
      | none => encodeStatusOnly .malformed
      | some (cmd, rawSecretHit, cls) =>
        if cmd.size > maxCmdLen || cls.length > maxClasses then
          encodeStatusOnly .limitExceeded
        else
          match execAggregatePipelineVerdict cmd rawSecretHit cls with
          | .error st => encodeStatusOnly st
          | .ok av => encodeAggOk av
    else
      encodeStatusOnly .unknownOpcode

end Gate.Core
