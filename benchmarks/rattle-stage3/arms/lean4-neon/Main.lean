import Gate

/-!
  Thin TCB framing shim (Section 7.1, W1–W5).
  Reads length-prefixed frames from stdin, calls `Gate.handleFrame`,
  writes length-prefixed responses to stdout and flushes after each frame.
  Exits 0 on clean EOF at a frame boundary, 2 on invalid length or mid-frame EOF.
-/

private partial def readExactLoop (stdin : IO.FS.Stream) (rem : Nat) (acc : ByteArray) :
    IO (ByteArray × Bool) := do
  if rem == 0 then
    return (acc, true)
  let chunk ← stdin.read rem.toUSize
  if chunk.size == 0 then
    return (acc, false)
  readExactLoop stdin (rem - chunk.size) (acc ++ chunk)

private def readExact (stdin : IO.FS.Stream) (n : Nat) : IO (ByteArray × Bool) :=
  readExactLoop stdin n (ByteArray.emptyWithCapacity n)

private def decodeU32BE (bs : ByteArray) (h : bs.size = 4) : Nat :=
  let b0 := bs[0]'(by omega)
  let b1 := bs[1]'(by omega)
  let b2 := bs[2]'(by omega)
  let b3 := bs[3]'(by omega)
  (b0.toNat <<< 24) ||| (b1.toNat <<< 16) ||| (b2.toNat <<< 8) ||| b3.toNat

private def encodeU32BE (n : Nat) : ByteArray :=
  ByteArray.mk #[
    ((n >>> 24) &&& 0xFF).toUInt8,
    ((n >>> 16) &&& 0xFF).toUInt8,
    ((n >>> 8) &&& 0xFF).toUInt8,
    (n &&& 0xFF).toUInt8
  ]

private partial def frameLoop (stdin stdout : IO.FS.Stream) : IO UInt32 := do
  let (hdr, okHdr) ← readExact stdin 4
  if !okHdr then
    if hdr.size == 0 then
      return 0
    else
      return 2
  if h4 : hdr.size = 4 then
    let len := decodeU32BE hdr h4
    if len == 0 || len > Gate.maxFrameBody then
      return 2
    let (body, okBody) ← readExact stdin len
    if !okBody then
      return 2
    let resp := Gate.handleFrame body
    stdout.write (encodeU32BE resp.size ++ resp)
    stdout.flush
    frameLoop stdin stdout
  else
    return 2

def main : IO UInt32 := do
  let stdin ← IO.getStdin
  let stdout ← IO.getStdout
  frameLoop stdin stdout
