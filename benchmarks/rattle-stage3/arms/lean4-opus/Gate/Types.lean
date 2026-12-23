/-! Plain data types shared by the specification and the core. No logic. -/
namespace Gate

abbrev Bytes := List UInt8

/-- The six rule lists of section 5.1. -/
structure Policy where
  prot : List Bytes
  safe : List Bytes
  globalDeny : List Bytes
  globalAllowOverride : List Bytes
  allow : List Bytes
  deny : List Bytes
deriving DecidableEq

end Gate
