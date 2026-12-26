import Gate.UnicodeTable

namespace Gate.Core

/-- Binary search over a sorted (key, value) array of UTF-16 code units. -/
def bsearchLowerLoop (tbl : Array (UInt16 × UInt16)) (u : UInt16) (lo hi : Nat) : UInt16 :=
  if h : lo < hi then
    let mid := lo + (hi - lo) / 2
    if hm : mid < tbl.size then
      let p := tbl[mid]
      if u < p.1 then
        bsearchLowerLoop tbl u lo mid
      else if p.1 < u then
        bsearchLowerLoop tbl u (mid + 1) hi
      else
        p.2
    else
      u
  else
    u
termination_by hi - lo
decreasing_by
  all_goals omega

def bsearchLower (tbl : Array (UInt16 × UInt16)) (u : UInt16) : UInt16 :=
  bsearchLowerLoop tbl u 0 tbl.size

/-- Executable LOWER(u) using ASCII fast-path and binary search over the Unicode 15 table. -/
def execLower (u : UInt16) : UInt16 :=
  if u < 0x0080 then
    if 0x0041 ≤ u && u ≤ 0x005A then u + 32 else u
  else if u == 0x0130 || (0xD800 ≤ u && u ≤ 0xDFFF) then
    u
  else
    bsearchLower unicodeLowerTable u

end Gate.Core
