import Gate.Spec.Base
/-!
# Formal specification, part 2: `EVAL`, aggregation and the complete response

Sections 5.1, 5.2, 6.4 and 7. Nothing here refers to the executable core (`Gate.Core`).
-/
namespace Gate.Spec

/-! ## Section 5.2: path policy -/

/-- `SPLIT(p, '/')`: split on every 0x2F, keep empty fields. -/
def split : Bytes → List Bytes
  | [] => [[]]
  | b :: r =>
    if b = 0x2F then [] :: split r
    else match split r with
      | f :: fs => (b :: f) :: fs
      | [] => [[b]]

/-- Step 4. The top of the stack is the end of the list. `none` when a `..` meets an empty stack. -/
def resolve (stack : List Bytes) : List Bytes → Option (List Bytes)
  | [] => some stack
  | seg :: rest =>
    if seg = [] ∨ seg = [0x2E] then resolve stack rest
    else if seg = [0x2E, 0x2E] then
      if stack = [] then none else resolve stack.dropLast rest
    else resolve (stack ++ [seg]) rest

/-- Step 5: `"/" ++ JOIN(stack, "/")` -/
def joinPath (stack : List Bytes) : Bytes := 0x2F :: [0x2F].intercalate stack

/-! Verdict bytes of section 7.4. -/
abbrev ALLOW : UInt8 := 0x00
abbrev REFUSED_RELATIVE : UInt8 := 0x01
abbrev REFUSED_INVALID_UTF8 : UInt8 := 0x02
abbrev REFUSED_WILDCARD : UInt8 := 0x03
abbrev REFUSED_ESCAPES_ROOT : UInt8 := 0x04
abbrev DENY_PROTECTED : UInt8 := 0x05
abbrev DENY_NOT_ALLOWLISTED : UInt8 := 0x06
abbrev DENY_RULE : UInt8 := 0x07
abbrev DENY_DENYLIST : UInt8 := 0x08

/-- `EVAL(p, policy)`, with steps 7 to 9 as replaced by step D5. -/
def eval (p : Bytes) (pol : Policy) : UInt8 × Bytes :=
  if p.head? ≠ some 0x2F then (REFUSED_RELATIVE, [])
  else if ¬ ValidUtf8 p then (REFUSED_INVALID_UTF8, [])
  else if p.any (fun b => b ∈ [0x2A, 0x3F, 0x5B, 0x5D]) then (REFUSED_WILDCARD, [])
  else match resolve [] (split p) with
    | none => (REFUSED_ESCAPES_ROOT, [])
    | some stack =>
      let c := joinPath stack
      if PROT pol c ∨ PROT pol p then (DENY_PROTECTED, c)
      else if any pol.deny c then
        if pol.allow ≠ [] then (DENY_RULE, c) else (DENY_DENYLIST, c)
      else if any pol.globalDeny c ∧ ¬ any pol.globalAllowOverride c then (DENY_DENYLIST, c)
      else if pol.allow ≠ [] ∧ ¬ any pol.allow c then (DENY_NOT_ALLOWLISTED, c)
      else (ALLOW, c)

/-! ## Section 7.1: wire grammar -/

/-- A parser returns the value and the bytes left. -/
abbrev Parser (α : Type) := Bytes → Option (α × Bytes)

def pU8 : Parser UInt8
  | a :: r => some (a, r)
  | [] => none

def pU16 : Parser Nat
  | a :: b :: r => some (a.toNat * 256 + b.toNat, r)
  | _ => none

/-- `bytes := len:u16 raw[len]` -/
def pBytes : Parser Bytes := fun s => do
  let (n, r) ← pU16 s
  if n ≤ r.length then some (r.take n, r.drop n) else none

def pMany {α} (p : Parser α) : Nat → Parser (List α)
  | 0, s => some ([], s)
  | n + 1, s => do
    let (x, r) ← p s
    let (xs, r) ← pMany p n r
    some (x :: xs, r)

/-- `list(T) := count:u16 T[count]` -/
def pList {α} (p : Parser α) : Parser (List α) := fun s => do
  let (n, r) ← pU16 s
  pMany p n r

/-! ## Sections 7.2 to 7.4: opcode 0x01 -/

/-- Section 7.4 request payload; `none` is `MALFORMED` (trailing bytes included). -/
def parsePath (s : Bytes) : Option (Bytes × Policy) := do
  let (p, s) ← pBytes s
  let (prot, s) ← pList pBytes s
  let (safe, s) ← pList pBytes s
  let (gd, s) ← pList pBytes s
  let (go, s) ← pList pBytes s
  let (al, s) ← pList pBytes s
  let (dn, s) ← pList pBytes s
  if s = [] then some (p, ⟨prot, safe, gd, go, al, dn⟩) else none

def globs (pol : Policy) : List Bytes :=
  pol.prot ++ pol.globalDeny ++ pol.globalAllowOverride ++ pol.allow ++ pol.deny

/-- Caps of section 7.3 for opcode 0x01. -/
def PathLimits (p : Bytes) (pol : Policy) : Prop :=
  p.length ≤ 4096 ∧ (globs pol).length ≤ 256 ∧ (∀ g ∈ globs pol, g.length ≤ 256) ∧
  pol.safe.length ≤ 32 ∧ (∀ e ∈ pol.safe, e.length ≤ 256)
instance (p pol) : Decidable (PathLimits p pol) := by unfold PathLimits; infer_instance

/-- Section 5.1 validity. -/
def PolicyValid (pol : Policy) : Prop :=
  (∀ g ∈ globs pol, ValidUtf8 g) ∧
  (∀ e ∈ pol.safe, ∀ b ∈ e, 0x20 ≤ b ∧ b ≤ 0x7E ∧ ¬(0x41 ≤ b ∧ b ≤ 0x5A))
instance (pol) : Decidable (PolicyValid pol) := by unfold PolicyValid; infer_instance

/-! Status bytes of section 7.2. -/
abbrev OK : UInt8 := 0x00
abbrev MALFORMED : UInt8 := 0x01
abbrev UNKNOWN_OPCODE : UInt8 := 0x02
abbrev LIMIT_EXCEEDED : UInt8 := 0x03
abbrev BAD_POLICY : UInt8 := 0x04
abbrev CLASS_COUNT_MISMATCH : UInt8 := 0x05

def respondPath (payload : Bytes) : Bytes :=
  match parsePath payload with
  | none => [MALFORMED]
  | some (p, pol) =>
    if ¬ PathLimits p pol then [LIMIT_EXCEEDED]
    else if ¬ PolicyValid pol then [BAD_POLICY]
    else let (v, c) := eval p pol; [OK, v] ++ encBytes c

/-! ## Section 7.5: opcode 0x02 -/

/-- Output caps on a successful lex. -/
def LexLimits (segs : List (List Bytes)) : Prop :=
  segs.length ≤ 64 ∧ (segs.map List.length).sum ≤ 512
instance (segs) : Decidable (LexLimits segs) := by unfold LexLimits; infer_instance

def respondLex (payload : Bytes) : Bytes :=
  match pBytes payload with
  | some (cmd, []) =>
    if cmd.length > 24576 then [LIMIT_EXCEEDED]
    else match lex cmd with
      | .error e => [OK, e.wire.1, e.wire.2]
      | .ok segs =>
        if ¬ LexLimits segs then [LIMIT_EXCEEDED]
        else [OK, 0x00, 0x00] ++ encList (encList encBytes) segs
  | _ => [MALFORMED]

/-! ## Sections 6.3, 6.4 and 7.6: opcode 0x03 -/

/-- `(decision, tier, denyKind, cause, lexCode, decisive)` as bytes; `none` is 0xFFFF. -/
def verdict (decision tier denyKind cause lexCode : UInt8) (decisive : Option Nat) : Bytes :=
  [decision, tier, denyKind, cause, lexCode] ++ u16 (decisive.getD 0xFFFF)

/-- Step 5 and 6: `v = (dec, tier, kind)`, `d` the decisive index so far, `k` the loop index.
Class bytes: 0 READ, 1 WRITE_REVERSIBLE, 2 WRITE_IRREVERSIBLE, 3 FORBIDDEN, 4 UNKNOWN, 5 SECRET.
Decisions: 0 DENY, 1 REQUIRES_APPROVAL, 2 ALLOW. Tiers: 0 READ, 1 reversible, 2 irreversible,
3 UNKNOWN. Kinds: 0 NONE, 1 SECRET_PATH, 2 CLASSIFICATION. -/
def aggLoop (dec tier kind : UInt8) (d : Option Nat) (k : Nat) : Bytes → Bytes
  | [] => verdict dec tier kind 0 0 d
  | c :: cs =>
    if c = 5 then verdict 0 3 1 0 0 (some k)
    else if c = 3 ∨ c = 4 then
      if dec ≠ 0 then aggLoop 0 3 2 (some k) (k + 1) cs else aggLoop dec tier kind d (k + 1) cs
    else if c = 1 ∨ c = 2 then
      if dec ≠ 0 then
        let t := if tier = 2 then 2 else c     -- the tier byte of a write class is its class byte
        aggLoop 1 t 0 (some k) (k + 1) cs
      else aggLoop dec tier kind d (k + 1) cs
    else aggLoop dec tier kind d (k + 1) cs

/-- The result `r` of section 6.4 before the final rule of step D4, as status and payload.
Causes: 0 AGGREGATED, 1 INVALID_UTF8, 2 BLANK, 3 LEX_ERROR, 4 NO_SEGMENTS. -/
def aggregateBase (cmd : Bytes) (rawSecretHit : UInt8) (cls : Bytes) : Bytes :=
  if ¬ ValidUtf8 cmd then OK :: verdict 0 3 2 1 0 none
  else if Blank cmd then OK :: verdict 0 3 2 2 0 none
  else match lex cmd with
    | .error e =>
      if e = .pathExpansion then OK :: verdict 0 3 1 3 0x0B none
      else if rawSecretHit = 1 then OK :: verdict 0 3 1 3 e.wire.1 none
      else OK :: verdict 0 3 2 3 e.wire.1 none
    | .ok segs =>
      if segs = [] then OK :: verdict 0 3 2 4 0 none
      else if ¬ LexLimits segs then [LIMIT_EXCEEDED]
      else if cls.length ≠ segs.length then [CLASS_COUNT_MISMATCH]
      else OK :: aggLoop 2 0 0 none 0 cls

/-- The final rule of step D4 on a result `r`: with a raw hit every `OK` payload becomes
`(DENY, UNKNOWN, SECRET_PATH, r.cause, r.lexCode, d)`, where `d` is the least `SECRET` index if the
cause is `AGGREGATED` and there is one, else none. Any other status stays. -/
def rawHitRule (rawSecretHit : UInt8) (cls r : Bytes) : Bytes :=
  if rawSecretHit = 0 then r
  else match r with
    | 0x00 :: _ :: _ :: _ :: cause :: lexCode :: _ =>
      OK :: verdict 0 3 1 cause lexCode (if cause = 0 then cls.findIdx? (· == 5) else none)
    | _ => r

/-- Section 6.4 with step D4: the final rule applies to every return. -/
def aggregate (cmd : Bytes) (rawSecretHit : UInt8) (cls : Bytes) : Bytes :=
  rawHitRule rawSecretHit cls (aggregateBase cmd rawSecretHit cls)

/-- Section 7.6 request payload; enum bytes out of range are `MALFORMED`. -/
def parseAgg (s : Bytes) : Option (Bytes × UInt8 × Bytes) := do
  let (cmd, s) ← pBytes s
  let (hit, s) ← pU8 s
  let (cls, s) ← pList pU8 s
  if s = [] ∧ hit ≤ 1 ∧ ∀ c ∈ cls, c ≤ 5 then some (cmd, hit, cls) else none

def respondAgg (payload : Bytes) : Bytes :=
  match parseAgg payload with
  | none => [MALFORMED]
  | some (cmd, hit, cls) =>
    if cmd.length > 24576 ∨ cls.length > 64 then [LIMIT_EXCEEDED]
    else aggregate cmd hit cls

/-! ## Section 7.2: the complete response to one frame body -/

/-- The wrapper never passes an empty body (`length >= 1`); it is given `MALFORMED` here. -/
def respond : Bytes → Bytes
  | [] => [MALFORMED]
  | op :: payload =>
    if op = 1 then respondPath payload
    else if op = 2 then respondLex payload
    else if op = 3 then respondAgg payload
    else [UNKNOWN_OPCODE]

end Gate.Spec
