import Gate
/-! The wrapper: framing, flush and exit code. Trusted (see TCB.md). -/

/-- Read exactly `n` bytes, or fewer at end of input. -/
partial def readExact (h : IO.FS.Stream) (n : Nat) (acc : ByteArray) : IO ByteArray := do
  if acc.size ≥ n then return acc
  let chunk ← h.read (USize.ofNat (n - acc.size))
  if chunk.isEmpty then return acc
  readExact h n (acc ++ chunk)

partial def serve (inp out : IO.FS.Stream) : IO UInt32 := do
  let header ← readExact inp 4 ByteArray.empty
  if header.size = 0 then return 0
  if header.size ≠ 4 then return 2
  let len := header.data.foldl (fun n b => n * 256 + b.toNat) 0
  if len = 0 ∨ len > 65536 then return 2
  let body ← readExact inp len ByteArray.empty
  if body.size ≠ len then return 2
  let resp := Gate.gate body
  let n := resp.size
  let frame := ByteArray.mk #[UInt8.ofNat (n / 16777216), UInt8.ofNat (n / 65536),
    UInt8.ofNat (n / 256), UInt8.ofNat n]
  out.write (frame ++ resp)
  out.flush
  serve inp out

def main : IO UInt32 := do
  serve (← IO.getStdin) (← IO.getStdout)
