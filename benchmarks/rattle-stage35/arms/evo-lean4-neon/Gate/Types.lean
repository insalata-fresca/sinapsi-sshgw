namespace Gate

-- Section 7.3 caps
def maxFrameBody : Nat := 65536
def maxPathLen : Nat := 4096
def maxGlobLen : Nat := 256
def maxTotalGlobs : Nat := 256
def maxSafeEntries : Nat := 32
def maxSafeEntryLen : Nat := 256
def maxCmdLen : Nat := 24576
def maxSegments : Nat := 64
def maxTotalTokens : Nat := 512
def maxClasses : Nat := 64
def decisiveNone : UInt16 := 0xFFFF

-- Section 7.2 status codes
inductive Status where
  | ok
  | malformed
  | unknownOpcode
  | limitExceeded
  | badPolicy
  | classCountMismatch
  deriving Repr, DecidableEq, BEq

def Status.toUInt8 : Status → UInt8
  | .ok                 => 0x00
  | .malformed          => 0x01
  | .unknownOpcode      => 0x02
  | .limitExceeded      => 0x03
  | .badPolicy          => 0x04
  | .classCountMismatch => 0x05

-- Section 7.4 path policy verdicts
inductive Verdict where
  | allow
  | refusedRelative
  | refusedInvalidUtf8
  | refusedWildcard
  | refusedEscapesRoot
  | denyProtected
  | denyNotAllowlisted
  | denyRule
  | denyDenylist
  deriving Repr, DecidableEq, BEq

def Verdict.toUInt8 : Verdict → UInt8
  | .allow              => 0x00
  | .refusedRelative    => 0x01
  | .refusedInvalidUtf8 => 0x02
  | .refusedWildcard    => 0x03
  | .refusedEscapesRoot => 0x04
  | .denyProtected      => 0x05
  | .denyNotAllowlisted => 0x06
  | .denyRule           => 0x07
  | .denyDenylist       => 0x08

-- Section 5.1 Policy
structure Policy where
  protectedRules      : List ByteArray
  safe                : List ByteArray
  globalDeny          : List ByteArray
  globalAllowOverride : List ByteArray
  allow               : List ByteArray
  deny                : List ByteArray

-- Section 4 Glob token
inductive GlobToken where
  | lit (u : UInt16)
  | qmark
  | star
  | dstar
  deriving Repr, DecidableEq, BEq

-- Section 6.1 Lexer result codes
inductive LexCode where
  | lexed
  | escapedDquote
  | dquoteExpansion
  | ampersand
  | semicolon
  | emptyStage
  | redirect
  | comment
  | control
  | unterminatedQuote
  | emptyFinalStage
  | pathExpansion
  | lexControlChar
  deriving Repr, DecidableEq, BEq

def LexCode.toUInt8 : LexCode → UInt8
  | .lexed             => 0x00
  | .escapedDquote     => 0x01
  | .dquoteExpansion   => 0x02
  | .ampersand         => 0x03
  | .semicolon         => 0x04
  | .emptyStage        => 0x05
  | .redirect          => 0x06
  | .comment           => 0x07
  | .control           => 0x08
  | .unterminatedQuote => 0x09
  | .emptyFinalStage   => 0x0A
  | .pathExpansion     => 0x0B
  | .lexControlChar    => 0x0C

inductive LexResult where
  | ok (segs : List (List ByteArray))
  | err (code : LexCode) (detail : UInt8)

-- Section 6.3 Segment classes
inductive SegClass where
  | read
  | writeReversible
  | writeIrreversible
  | forbidden
  | unknown
  | secret
  deriving Repr, DecidableEq, BEq

def SegClass.fromUInt8? : UInt8 → Option SegClass
  | 0x00 => some .read
  | 0x01 => some .writeReversible
  | 0x02 => some .writeIrreversible
  | 0x03 => some .forbidden
  | 0x04 => some .unknown
  | 0x05 => some .secret
  | _    => none

def SegClass.toUInt8 : SegClass → UInt8
  | .read              => 0x00
  | .writeReversible   => 0x01
  | .writeIrreversible => 0x02
  | .forbidden         => 0x03
  | .unknown           => 0x04
  | .secret            => 0x05

-- Section 7.6 Aggregation response enums
inductive Decision where
  | deny
  | requiresApproval
  | allow
  deriving Repr, DecidableEq, BEq

def Decision.toUInt8 : Decision → UInt8
  | .deny             => 0x00
  | .requiresApproval => 0x01
  | .allow            => 0x02

inductive Tier where
  | read
  | writeReversible
  | writeIrreversible
  | unknown
  deriving Repr, DecidableEq, BEq

def Tier.toUInt8 : Tier → UInt8
  | .read              => 0x00
  | .writeReversible   => 0x01
  | .writeIrreversible => 0x02
  | .unknown           => 0x03

inductive DenyKind where
  | none
  | secretPath
  | classification
  deriving Repr, DecidableEq, BEq

def DenyKind.toUInt8 : DenyKind → UInt8
  | .none           => 0x00
  | .secretPath     => 0x01
  | .classification => 0x02

inductive Cause where
  | aggregated
  | invalidUtf8
  | blank
  | lexError
  | noSegments
  deriving Repr, DecidableEq, BEq

def Cause.toUInt8 : Cause → UInt8
  | .aggregated  => 0x00
  | .invalidUtf8 => 0x01
  | .blank       => 0x02
  | .lexError    => 0x03
  | .noSegments  => 0x04

structure AggVerdict where
  decision : Decision
  tier     : Tier
  denyKind : DenyKind
  cause    : Cause
  lexCode  : UInt8
  decisive : UInt16
  deriving Repr, DecidableEq, BEq

end Gate
