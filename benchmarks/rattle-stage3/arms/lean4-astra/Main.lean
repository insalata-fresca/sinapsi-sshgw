import Gate

def readN (h : IO.FS.Stream) (n : Nat) : IO ByteArray := do
  let mut data := ByteArray.empty
  for _ in [:n] do
    let part ← h.read (n - data.size).toUSize
    if part.isEmpty then break
    data := data ++ part
    if data.size == n then break
  return data

def frame (xs : Bytes) := (be16 (xs.length / 65536) ++ be16 xs.length ++ xs).toByteArray

def main : IO UInt32 := do
  let input ← IO.getStdin
  let output ← IO.getStdout
  repeat
    let header ← readN input 4
    if header.isEmpty then return 0
    if header.size != 4 then return 2
    let n := header.foldl (fun n b => 256*n + b.toNat) 0
    if n == 0 || n > 65536 then return 2
    let data ← readN input n
    if data.size != n then return 2
    output.write (frame (core data.toList))
    output.flush
  return 0
