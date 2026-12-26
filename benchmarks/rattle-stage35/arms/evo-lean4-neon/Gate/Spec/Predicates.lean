import Gate.UnicodeTable
import Gate.Types

/-!
  Independent formal specification predicates (Sections 3, 4, 5.1, 5.2 steps 4–5, 6.1, 7.1–7.6).
  This module NEVER imports `Gate.Core.*`.
  It defines only the base predicates named by the specification and by L4 invariants I1–I4.
-/

namespace Gate.Spec

/-! ### Section 3: UTF-8, UTF-16 Units, Lower, Key, Blank -/

/-- RFC 3629 UTF-8 decoder on a raw byte list. -/
def specUtf8Decode : List UInt8 → Option (List UInt32)
  | [] => some []
  | b0 :: rest =>
    if b0 < 0x80 then
      (specUtf8Decode rest).map (b0.toUInt32 :: ·)
    else if 0xC2 ≤ b0 && b0 ≤ 0xDF then
      match rest with
      | b1 :: r1 =>
        if 0x80 ≤ b1 && b1 ≤ 0xBF then
          let c := ((b0 &&& 0x1F).toUInt32 <<< 6) ||| (b1 &&& 0x3F).toUInt32
          (specUtf8Decode r1).map (c :: ·)
        else none
      | _ => none
    else if 0xE0 ≤ b0 && b0 ≤ 0xEF then
      match rest with
      | b1 :: b2 :: r2 =>
        let b1Ok :=
          if b0 == 0xE0 then 0xA0 ≤ b1 && b1 ≤ 0xBF
          else if b0 == 0xED then 0x80 ≤ b1 && b1 ≤ 0x9F
          else 0x80 ≤ b1 && b1 ≤ 0xBF
        if b1Ok && (0x80 ≤ b2 && b2 ≤ 0xBF) then
          let c := ((b0 &&& 0x0F).toUInt32 <<< 12) |||
                   ((b1 &&& 0x3F).toUInt32 <<< 6) |||
                   (b2 &&& 0x3F).toUInt32
          (specUtf8Decode r2).map (c :: ·)
        else none
      | _ => none
    else if 0xF0 ≤ b0 && b0 ≤ 0xF4 then
      match rest with
      | b1 :: b2 :: b3 :: r3 =>
        let b1Ok :=
          if b0 == 0xF0 then 0x90 ≤ b1 && b1 ≤ 0xBF
          else if b0 == 0xF4 then 0x80 ≤ b1 && b1 ≤ 0x8F
          else 0x80 ≤ b1 && b1 ≤ 0xBF
        if b1Ok && (0x80 ≤ b2 && b2 ≤ 0xBF) && (0x80 ≤ b3 && b3 ≤ 0xBF) then
          let c := ((b0 &&& 0x07).toUInt32 <<< 18) |||
                   ((b1 &&& 0x3F).toUInt32 <<< 12) |||
                   ((b2 &&& 0x3F).toUInt32 <<< 6) |||
                   (b3 &&& 0x3F).toUInt32
          (specUtf8Decode r3).map (c :: ·)
        else none
      | _ => none
    else
      none

def SpecValidUtf8 (bs : List UInt8) : Prop :=
  (specUtf8Decode bs).isSome = true

/-- UTF-16 encoding of a single Unicode scalar (Section 3 UNITS). -/
def specScalarUnits (c : UInt32) : List UInt16 :=
  if c ≤ 0xFFFF then
    [c.toUInt16]
  else
    let cp : UInt32 := c - 0x10000
    [((0xD800 : UInt32) + (cp >>> 10)).toUInt16,
     ((0xDC00 : UInt32) + (cp &&& 0x3FF)).toUInt16]

def specUnits (scalars : List UInt32) : List UInt16 :=
  scalars.flatMap specScalarUnits

/-- Section 3 LOWER(u): prose definition via direct lookup in the frozen Unicode 15 table. -/
def specLower (u : UInt16) : UInt16 :=
  if u == 0x0130 then u
  else if 0xD800 ≤ u && u ≤ 0xDFFF then u
  else
    match unicodeLowerChunks.findSome? (fun ch => ch.find? (fun p => p.1 == u)) with
    | some p => p.2
    | none => u

private theorem findSome?_find?_eq_flatten_find? {α : Type} (p : α → Bool)
    (xss : List (List α)) :
    xss.findSome? (fun xs => xs.find? p) = xss.flatten.find? p := by
  induction xss with
  | nil => rfl
  | cons xs rest ih =>
    simp only [List.findSome?, List.flatten_cons, List.find?_append]
    cases hx : xs.find? p with
    | none => exact ih
    | some v => rfl

theorem specLower_eq_list_find? (u : UInt16) :
    specLower u =
      if u == 0x0130 then u
      else if 0xD800 ≤ u && u ≤ 0xDFFF then u
      else match unicodeLowerList.find? (fun p => p.1 == u) with
           | some p => p.2
           | none => u := by
  unfold specLower unicodeLowerList
  rw [findSome?_find?_eq_flatten_find?]

/-- Section 3 KEY(s): UTF-16 units with LOWER applied to every unit. -/
def specKeyScalars (scalars : List UInt32) : List UInt16 :=
  (specUnits scalars).map specLower

def specKey (bs : List UInt8) : Option (List UInt16) :=
  (specUtf8Decode bs).map specKeyScalars

/-- Section 3 Blank whitespace scalar predicate. -/
def specBlankScalar (c : UInt32) : Bool :=
  (0x0009 ≤ c && c ≤ 0x000D) ||
  c == 0x0020 ||
  c == 0x0085 ||
  c == 0x00A0 ||
  c == 0x1680 ||
  (0x2000 ≤ c && c ≤ 0x200A) ||
  c == 0x2028 ||
  c == 0x2029 ||
  c == 0x202F ||
  c == 0x205F ||
  c == 0x3000

def specIsBlank (bs : List UInt8) : Bool :=
  match specUtf8Decode bs with
  | none => false
  | some scalars => scalars.all specBlankScalar

def SpecBlank (bs : List UInt8) : Prop :=
  ∃ scalars, specUtf8Decode bs = some scalars ∧ ∀ c ∈ scalars, specBlankScalar c = true

/-! ### Section 4: Glob matching -/

/-- Section 4 Tokenize: left-to-right scan of KEY(glob). -/
def specTokenize : List UInt16 → List GlobToken
  | [] => []
  | 0x002A :: 0x002A :: rest => .dstar :: specTokenize rest
  | 0x002A :: rest => .star :: specTokenize rest
  | 0x003F :: rest => .qmark :: specTokenize rest
  | u :: rest => .lit u :: specTokenize rest

/-- Section 4 declarative token language relation. -/
inductive SpecMatchesTokens : List GlobToken → List UInt16 → Prop where
  | nil : SpecMatchesTokens [] []
  | lit {u : UInt16} {ts : List GlobToken} {rest : List UInt16} :
      SpecMatchesTokens ts rest →
      SpecMatchesTokens (.lit u :: ts) (u :: rest)
  | qmark {u : UInt16} {ts : List GlobToken} {rest : List UInt16} :
      u ≠ 0x002F →
      SpecMatchesTokens ts rest →
      SpecMatchesTokens (.qmark :: ts) (u :: rest)
  | star {pre suf : List UInt16} {ts : List GlobToken} :
      (∀ u ∈ pre, u ≠ 0x002F) →
      SpecMatchesTokens ts suf →
      SpecMatchesTokens (.star :: ts) (pre ++ suf)
  | dstar {pre suf : List UInt16} {ts : List GlobToken} :
      (∀ u ∈ pre, u ≠ 0x000A) →
      SpecMatchesTokens ts suf →
      SpecMatchesTokens (.dstar :: ts) (pre ++ suf)

/-- Structural helper for STAR/DSTAR matching. -/
def specMatchStar (goTail : List UInt16 → Bool) (ban : UInt16) : List UInt16 → Bool
  | [] => goTail []
  | x :: xs => goTail (x :: xs) || (x != ban && specMatchStar goTail ban xs)

/-- Direct structurally recursive decidable matcher for SpecMatchesTokens (no DP). -/
def specMatchTokensBool : List GlobToken → List UInt16 → Bool
  | [], [] => true
  | [], _ :: _ => false
  | .lit u :: ts, x :: xs => (x == u) && specMatchTokensBool ts xs
  | .lit _ :: _, [] => false
  | .qmark :: ts, x :: xs => (x != 0x002F) && specMatchTokensBool ts xs
  | .qmark :: _, [] => false
  | .star :: ts, k => specMatchStar (specMatchTokensBool ts) 0x002F k
  | .dstar :: ts, k => specMatchStar (specMatchTokensBool ts) 0x000A k

private theorem specMatchStar_iff (goTail : List UInt16 → Bool) (P : List UInt16 → Prop)
    (hP : ∀ l, goTail l = true ↔ P l) (ban : UInt16) (k : List UInt16) :
    specMatchStar goTail ban k = true ↔
      ∃ pre suf, k = pre ++ suf ∧ (∀ u ∈ pre, u ≠ ban) ∧ P suf := by
  induction k with
  | nil =>
    simp only [specMatchStar, hP]
    constructor
    · intro h; exact ⟨[], [], rfl, by simp, h⟩
    · rintro ⟨pre, suf, heq, _, hsuf⟩
      cases pre with
      | nil => simp at heq; subst heq; exact hsuf
      | cons _ _ => simp at heq
  | cons x xs ih =>
    simp only [specMatchStar, Bool.or_eq_true, Bool.and_eq_true, bne_iff_ne, ne_eq, hP, ih]
    constructor
    · rintro (h | ⟨hne, pre, suf, rfl, hpre, hsuf⟩)
      · exact ⟨[], x :: xs, rfl, by simp, h⟩
      · refine ⟨x :: pre, suf, rfl, ?_, hsuf⟩
        intro u hu
        rcases List.mem_cons.mp hu with rfl | hu'
        · exact hne
        · exact hpre u hu'
    · rintro ⟨pre, suf, heq, hpre, hsuf⟩
      cases pre with
      | nil =>
        simp at heq; subst heq; exact Or.inl hsuf
      | cons p ps =>
        simp at heq
        rcases heq with ⟨rfl, rfl⟩
        right
        exact ⟨hpre x (by simp), ps, suf, rfl, fun u hu => hpre u (by simp [hu]), hsuf⟩

theorem specMatchTokensBool_iff (ts : List GlobToken) (k : List UInt16) :
    specMatchTokensBool ts k = true ↔ SpecMatchesTokens ts k := by
  induction ts generalizing k with
  | nil =>
    cases k with
    | nil => simp [specMatchTokensBool]; exact SpecMatchesTokens.nil
    | cons x xs =>
      simp [specMatchTokensBool]
      intro h; cases h
  | cons t ts ih =>
    cases t with
    | lit u =>
      cases k with
      | nil =>
        simp [specMatchTokensBool]
        intro h; cases h
      | cons x xs =>
        simp only [specMatchTokensBool, Bool.and_eq_true, beq_iff_eq, ih]
        constructor
        · rintro ⟨rfl, h⟩; exact SpecMatchesTokens.lit h
        · intro h; cases h with | lit h' => exact ⟨rfl, h'⟩
    | qmark =>
      cases k with
      | nil =>
        simp [specMatchTokensBool]
        intro h; cases h
      | cons x xs =>
        simp only [specMatchTokensBool, Bool.and_eq_true, bne_iff_ne, ne_eq, ih]
        constructor
        · rintro ⟨hne, h⟩; exact SpecMatchesTokens.qmark hne h
        · intro h; cases h with | qmark hne h' => exact ⟨hne, h'⟩
    | star =>
      simp only [specMatchTokensBool, specMatchStar_iff _ _ ih]
      constructor
      · rintro ⟨pre, suf, rfl, hpre, hsuf⟩
        exact SpecMatchesTokens.star hpre hsuf
      · intro h
        generalize hl : k = l at h
        cases h with
        | star hpre hsuf =>
          rename_i pre suf
          exact ⟨pre, suf, rfl, hpre, hsuf⟩
    | dstar =>
      simp only [specMatchTokensBool, specMatchStar_iff _ _ ih]
      constructor
      · rintro ⟨pre, suf, rfl, hpre, hsuf⟩
        exact SpecMatchesTokens.dstar hpre hsuf
      · intro h
        generalize hl : k = l at h
        cases h with
        | dstar hpre hsuf =>
          rename_i pre suf
          exact ⟨pre, suf, rfl, hpre, hsuf⟩

/-- D1: If `toks = u ++ [LIT('/'), DSTAR]` with `u ≠ []`, return `some u`, else `none`. -/
def specSubtreeRootPrefix? (toks : List GlobToken) : Option (List GlobToken) :=
  match toks.reverse with
  | .dstar :: .lit 0x002F :: revU =>
    match revU with
    | [] => none
    | _ :: _ => some revU.reverse
  | _ => none

theorem specSubtreeRootPrefix?_eq_some_iff (toks u : List GlobToken) :
    specSubtreeRootPrefix? toks = some u ↔
      u ≠ [] ∧ toks = u ++ [.lit 0x002F, .dstar] := by
  unfold specSubtreeRootPrefix?
  constructor
  · intro h
    cases hr : toks.reverse with
    | nil => simp [hr] at h
    | cons t1 r1 =>
      rw [hr] at h
      cases t1 with
      | dstar =>
        cases r1 with
        | nil => simp at h
        | cons t2 revU =>
          cases t2 with
          | lit v =>
            by_cases hv : v = 0x002F
            · subst hv
              cases revU with
              | nil => simp at h
              | cons x xs =>
                simp only [Option.some.injEq] at h
                subst h
                refine ⟨by simp, ?_⟩
                have hrev := congrArg List.reverse hr
                simpa [List.reverse_cons, List.append_assoc] using hrev
            · simp [hv] at h
          | qmark => simp at h
          | star => simp at h
          | dstar => simp at h
      | lit _ => simp at h
      | qmark => simp at h
      | star => simp at h
  · rintro ⟨hne, rfl⟩
    have hrev : (u ++ [GlobToken.lit 0x002F, GlobToken.dstar]).reverse =
        GlobToken.dstar :: GlobToken.lit 0x002F :: u.reverse := by
      simp
    rw [hrev]
    cases hu : u.reverse with
    | nil =>
      have : u = [] := by
        have := congrArg List.reverse hu
        simpa using this
      exact absurd this hne
    | cons x xs =>
      simp only [Option.some.injEq]
      have := congrArg List.reverse hu
      simpa using this.symm

/-- D1: A(T) = L(T) ∪ L(U) iff T = U ++ [LIT('/'), DSTAR] with U nonempty, else L(T).
    The second term uses ordinary `SpecMatchesTokens` (non-recursive). -/
def SpecMatchesA (toks : List GlobToken) (k : List UInt16) : Prop :=
  SpecMatchesTokens toks k ∨
    ∃ u, u ≠ [] ∧ toks = u ++ [.lit 0x002F, .dstar] ∧ SpecMatchesTokens u k

/-- Computable matcher for D1 `A(T)`. -/
def specMatchABool (toks : List GlobToken) (k : List UInt16) : Bool :=
  specMatchTokensBool toks k ||
    match specSubtreeRootPrefix? toks with
    | some u => specMatchTokensBool u k
    | none => false

theorem specMatchABool_iff (toks : List GlobToken) (k : List UInt16) :
    specMatchABool toks k = true ↔ SpecMatchesA toks k := by
  unfold specMatchABool SpecMatchesA
  simp only [Bool.or_eq_true, specMatchTokensBool_iff]
  constructor
  · rintro (h | h)
    · exact Or.inl h
    · cases hp : specSubtreeRootPrefix? toks with
      | none => simp [hp] at h
      | some u =>
        rw [hp] at h
        rcases (specSubtreeRootPrefix?_eq_some_iff toks u).mp hp with ⟨hne, htok⟩
        exact Or.inr ⟨u, hne, htok, (specMatchTokensBool_iff u k).mp h⟩
  · rintro (h | ⟨u, hne, htok, hm⟩)
    · exact Or.inl h
    · right
      have hp : specSubtreeRootPrefix? toks = some u :=
        (specSubtreeRootPrefix?_eq_some_iff toks u).mpr ⟨hne, htok⟩
      rw [hp]
      exact (specMatchTokensBool_iff u k).mpr hm

/-- Section 4 (D1) MATCH over folded keys: `KEY(s) ∈ A(T)` or `KEY(s) = x ++ [LF]` with `x ∈ A(T)`. -/
def SpecMatchKey (gk sk : List UInt16) : Prop :=
  let toks := specTokenize gk
  SpecMatchesA toks sk ∨
    ∃ sk', sk = sk' ++ [0x000A] ∧ SpecMatchesA toks sk'

def specMatchKeyBool (gk sk : List UInt16) : Bool :=
  let toks := specTokenize gk
  specMatchABool toks sk ||
    match sk.reverse with
    | 0x000A :: revInit => specMatchABool toks revInit.reverse
    | _ => false

theorem specMatchKeyBool_iff (gk sk : List UInt16) :
    specMatchKeyBool gk sk = true ↔ SpecMatchKey gk sk := by
  unfold specMatchKeyBool SpecMatchKey
  simp only [Bool.or_eq_true, specMatchABool_iff]
  constructor
  · rintro (h | h)
    · exact Or.inl h
    · cases hr : sk.reverse with
      | nil => simp [hr] at h
      | cons last revInit =>
        rw [hr] at h
        by_cases hlf : last = 0x000A
        · subst hlf
          have hsk : sk = revInit.reverse ++ [0x000A] := by
            have := congrArg List.reverse hr
            simp at this
            exact this
          exact Or.inr ⟨revInit.reverse, hsk, (specMatchABool_iff _ _).mp h⟩
        · simp [hlf] at h
  · rintro (h | ⟨sk', hsk, hm⟩)
    · exact Or.inl h
    · right
      have hr : sk.reverse = 0x000A :: sk'.reverse := by
        rw [hsk]; simp
      simp [hr, List.reverse_reverse, (specMatchABool_iff _ _).mpr hm]

/-- Section 4 MATCH(glob, s) over raw byte lists. -/
def SpecMatch (glob s : List UInt8) : Prop :=
  ∃ gk sk, specKey glob = some gk ∧ specKey s = some sk ∧ SpecMatchKey gk sk

def specMatchBool (glob s : List UInt8) : Bool :=
  match specKey glob, specKey s with
  | some gk, some sk => specMatchKeyBool gk sk
  | _, _ => false

theorem specMatchBool_iff (glob s : List UInt8) :
    specMatchBool glob s = true ↔ SpecMatch glob s := by
  unfold specMatchBool SpecMatch
  cases h1 : specKey glob <;> cases h2 : specKey s <;> simp [specMatchKeyBool_iff]

/-- Section 4 ANY(list, s). -/
def SpecAny (globs : List (List UInt8)) (s : List UInt8) : Prop :=
  ∃ g ∈ globs, SpecMatch g s

def specAnyBool (globs : List (List UInt8)) (s : List UInt8) : Bool :=
  globs.any (fun g => specMatchBool g s)

theorem specAnyBool_iff (globs : List (List UInt8)) (s : List UInt8) :
    specAnyBool globs s = true ↔ SpecAny globs s := by
  unfold specAnyBool SpecAny
  simp [List.any_eq_true, specMatchBool_iff]

/-! ### Section 5.1 & 5.2 (steps 4–5 and PROT) -/

def specIsValidSafeByte (b : UInt8) : Bool :=
  0x20 ≤ b && b ≤ 0x7E && !(0x41 ≤ b && b ≤ 0x5A)

def SpecValidSafeEntry (s : List UInt8) : Prop :=
  ∀ b ∈ s, specIsValidSafeByte b = true

def specIsValidSafeEntry (s : List UInt8) : Bool :=
  s.all specIsValidSafeByte

def SpecValidPolicy (pol : Policy) : Prop :=
  (∀ g ∈ pol.protectedRules, SpecValidUtf8 g.data.toList) ∧
  (∀ s ∈ pol.safe, SpecValidSafeEntry s.data.toList) ∧
  (∀ g ∈ pol.globalDeny, SpecValidUtf8 g.data.toList) ∧
  (∀ g ∈ pol.globalAllowOverride, SpecValidUtf8 g.data.toList) ∧
  (∀ g ∈ pol.allow, SpecValidUtf8 g.data.toList) ∧
  (∀ g ∈ pol.deny, SpecValidUtf8 g.data.toList)

def specIsValidPolicy (pol : Policy) : Bool :=
  pol.protectedRules.all (fun g => (specUtf8Decode g.data.toList).isSome) &&
  pol.safe.all (fun s => specIsValidSafeEntry s.data.toList) &&
  pol.globalDeny.all (fun g => (specUtf8Decode g.data.toList).isSome) &&
  pol.globalAllowOverride.all (fun g => (specUtf8Decode g.data.toList).isSome) &&
  pol.allow.all (fun g => (specUtf8Decode g.data.toList).isSome) &&
  pol.deny.all (fun g => (specUtf8Decode g.data.toList).isSome)

def specCheckPathCaps (p : List UInt8) (pol : Policy) : Bool :=
  let totalGlobs :=
    pol.protectedRules.length + pol.globalDeny.length +
    pol.globalAllowOverride.length + pol.allow.length + pol.deny.length
  p.length ≤ maxPathLen &&
  totalGlobs ≤ maxTotalGlobs &&
  pol.safe.length ≤ maxSafeEntries &&
  pol.protectedRules.all (·.size ≤ maxGlobLen) &&
  pol.globalDeny.all (·.size ≤ maxGlobLen) &&
  pol.globalAllowOverride.all (·.size ≤ maxGlobLen) &&
  pol.allow.all (·.size ≤ maxGlobLen) &&
  pol.deny.all (·.size ≤ maxGlobLen) &&
  pol.safe.all (·.size ≤ maxSafeEntryLen)

/-- Section 5.2 step 4: split on 0x2F keeping empty fields. -/
def specSplitSlashAux (curRev : List UInt8) : List UInt8 → List (List UInt8)
  | [] => [curRev.reverse]
  | b :: rest =>
    if b == 0x2F then curRev.reverse :: specSplitSlashAux [] rest
    else specSplitSlashAux (b :: curRev) rest

def specSplitSlash (bs : List UInt8) : List (List UInt8) :=
  specSplitSlashAux [] bs

/-- Section 5.2 step 4: stack fold over segments. -/
def specStackFold : List (List UInt8) → List (List UInt8) → Option (List (List UInt8))
  | [], stack => some stack.reverse
  | seg :: rest, stack =>
    if seg == [] || seg == [0x2E] then
      specStackFold rest stack
    else if seg == [0x2E, 0x2E] then
      match stack with
      | [] => none
      | _ :: tail => specStackFold rest tail
    else
      specStackFold rest (seg :: stack)

/-- Section 5.2 step 5: "/" ++ JOIN(stack, "/"). -/
def specJoinSlash : List (List UInt8) → List UInt8
  | [] => [0x2F]
  | segs => segs.flatMap (fun s => 0x2F :: s)

/-- Section 5.2 steps 4–5: stack canonicalizer. -/
def specCanonicalize (p : List UInt8) : Option (List UInt8) :=
  (specStackFold (specSplitSlash p) []).map specJoinSlash

/-- Section 5.2 PROT(s). -/
def SpecProt (pol : Policy) (s : List UInt8) : Prop :=
  ∃ k, specKey s = some k ∧
       (∀ se ∈ pol.safe, k ≠ se.data.toList.map UInt8.toUInt16) ∧
       SpecAny (pol.protectedRules.map (·.data.toList)) s

def specProtBool (pol : Policy) (s : List UInt8) : Bool :=
  match specKey s with
  | none => false
  | some k =>
    !(pol.safe.any (fun se => k == se.data.toList.map UInt8.toUInt16)) &&
    specAnyBool (pol.protectedRules.map (·.data.toList)) s

theorem specProtBool_iff (pol : Policy) (s : List UInt8) :
    specProtBool pol s = true ↔ SpecProt pol s := by
  unfold specProtBool SpecProt
  cases hk : specKey s with
  | none => simp
  | some k =>
    simp only [Bool.and_eq_true, Bool.not_eq_true', specAnyBool_iff]
    constructor
    · rintro ⟨hns, hany⟩
      refine ⟨k, rfl, ?_, hany⟩
      intro se hse heq
      have hfalse := List.any_eq_false.mp hns se hse
      simp [heq] at hfalse
    · rintro ⟨k', hEq, hns, hany⟩
      have hkEq : k = k' := Option.some.inj hEq
      subst hkEq
      refine ⟨?_, hany⟩
      rw [List.any_eq_false]
      intro se hse h
      exact hns se hse (beq_iff_eq.mp h)

/-! ### Section 6.1: Lexer on byte lists -/

def devNullBytes : List UInt8 :=
  [0x2F, 0x64, 0x65, 0x76, 0x2F, 0x6E, 0x75, 0x6C, 0x6C]

def specIsDigit (b : UInt8) : Bool := 0x30 ≤ b && b ≤ 0x39
def specIsSpace (b : UInt8) : Bool := b == 0x20 || b == 0x09

def specIsEmbeddedControl (b : UInt8) : Bool :=
  b ≤ 0x08 || b == 0x0B || b == 0x0C || (0x0E ≤ b && b ≤ 0x1F) || b == 0x7F

def specIsControl (b : UInt8) : Bool :=
  b == 0x3C || b == 0x28 || b == 0x29 || b == 0x7B || b == 0x7D ||
  b == 0x60 || b == 0x24 || b == 0x5C || b == 0x0A || b == 0x0D

def specBound : List UInt8 → Bool
  | [] => true
  | b :: _ => b == 0x20 || b == 0x09 || b == 0x7C

/-- List-based REDIR(c, s, allowFD) taking the suffix strictly after `'>'`. -/
def specRedir (afterGt : List UInt8) (allowFD : Bool) : Option (List UInt8) :=
  match afterGt with
  | [] => none
  | b :: r =>
    if b == 0x26 then
      if !allowFD then none
      else
        let r' := r.dropWhile specIsDigit
        if r'.length < r.length && specBound r' then some r' else none
    else
      let r1 := if b == 0x3E then r else b :: r
      let r2 := r1.dropWhile specIsSpace
      if r2.take 9 == devNullBytes && specBound (r2.drop 9) then
        some (r2.drop 9)
      else
        none

theorem list_dropWhile_length_le {α : Type} (p : α → Bool) (xs : List α) :
    (xs.dropWhile p).length ≤ xs.length := by
  induction xs with
  | nil => simp
  | cons x xs ih =>
    simp only [List.dropWhile]
    cases p x <;> simp <;> omega

theorem specRedir_length_lt {afterGt rest : List UInt8} {allowFD : Bool}
    (h : specRedir afterGt allowFD = some rest) : rest.length < afterGt.length := by
  unfold specRedir at h
  cases afterGt with
  | nil => simp at h
  | cons b r =>
    dsimp only at h
    by_cases hamp : (b == 0x26) = true
    · simp only [hamp, ↓reduceIte] at h
      cases allowFD
      · simp at h
      · simp only [Bool.not_true, Bool.false_eq_true, ↓reduceIte] at h
        split at h
        · rename_i hcond
          simp at h; subst h
          have hlt : (r.dropWhile specIsDigit).length < r.length :=
            decide_eq_true_eq.mp ((Bool.and_eq_true _ _).mp hcond).1
          simp; omega
        · simp at h
    · simp only [hamp, Bool.false_eq_true, ↓reduceIte] at h
      generalize hr1 : (if b == 0x3E then r else b :: r) = r1 at h
      have hr1_le : r1.length ≤ (b :: r).length := by
        rw [← hr1]; split <;> simp
      have hdw : (r1.dropWhile specIsSpace).length ≤ r1.length := list_dropWhile_length_le _ _
      split at h
      · rename_i hcond
        simp at h; subst h
        have htk : (r1.dropWhile specIsSpace).take 9 = devNullBytes :=
          beq_iff_eq.mp ((Bool.and_eq_true _ _).mp hcond).1
        have hlen9 : 9 ≤ (r1.dropWhile specIsSpace).length := by
          have h1 := congrArg List.length htk
          simp [devNullBytes] at h1
          omega
        simp only [List.length_drop]
        omega
      · simp at h

/-- Structurally recursive Section 6.1 lexer loop (with fuel ≥ rest.length + 1). -/
def specLexLoop : Nat → List UInt8 → Option UInt8 →
    List (List (List UInt8)) → List (List UInt8) →
    List UInt8 → Bool → Bool → UInt8 → Bool →
    Except (LexCode × UInt8) (List (List (List UInt8)))
  | 0, _, _, _, _, _, _, _, _, _ => .ok []
  | _ + 1, [], _, segsRev, segRev, tokRev, inTok, _, q, expand =>
    if q != 0 then .error (.unterminatedQuote, 0x00)
    else
      let segRev' := if inTok then tokRev.reverse :: segRev else segRev
      if !segRev'.isEmpty then
        let segs := (segRev'.reverse :: segsRev).reverse
        if expand then .error (.pathExpansion, 0x00) else .ok segs
      else if !segsRev.isEmpty then
        .error (.emptyFinalStage, 0x00)
      else if expand then
        .error (.pathExpansion, 0x00)
      else
        .ok []
  | fuel + 1, b :: tail, prev, segsRev, segRev, tokRev, inTok, quoted, q, expand =>
    if specIsEmbeddedControl b then
      .error (.lexControlChar, b)
    else if q != 0 then
      if q == 0x22 && b == 0x5C then
        match tail with
        | nb :: tail2 =>
          if nb == 0x22 then .error (.escapedDquote, 0x00)
          else if nb == 0x5C then
            specLexLoop fuel tail2 (some 0x5C) segsRev segRev (0x5C :: tokRev) true quoted q expand
          else
            specLexLoop fuel (nb :: tail2) (some 0x5C) segsRev segRev (0x5C :: tokRev) true quoted q expand
        | [] =>
          specLexLoop fuel [] (some 0x5C) segsRev segRev (0x5C :: tokRev) true quoted q expand
      else if b == q then
        specLexLoop fuel tail (some b) segsRev segRev tokRev inTok quoted 0 expand
      else if q == 0x22 && (b == 0x24 || b == 0x60) then
        .error (.dquoteExpansion, b)
      else
        specLexLoop fuel tail (some b) segsRev segRev (b :: tokRev) true quoted q expand
    else
      if b == 0x27 || b == 0x22 then
        specLexLoop fuel tail (some b) segsRev segRev tokRev true true b expand
      else if specIsSpace b then
        let segRev' := if inTok then tokRev.reverse :: segRev else segRev
        specLexLoop fuel tail (some b) segsRev segRev' [] false false 0 expand
      else if b == 0x26 then
        match tail with
        | nb :: tail2 =>
          if nb == 0x3E then
            match specRedir tail2 false with
            | some r' =>
              let segRev' := if inTok then tokRev.reverse :: segRev else segRev
              specLexLoop fuel r' none segsRev segRev' [] false false 0 expand
            | none => .error (.ampersand, 0x00)
          else .error (.ampersand, 0x00)
        | [] => .error (.ampersand, 0x00)
      else if b == 0x3B then
        .error (.semicolon, 0x00)
      else if b == 0x7C then
        let segRev' := if inTok then tokRev.reverse :: segRev else segRev
        if segRev'.isEmpty then .error (.emptyStage, 0x00)
        else specLexLoop fuel tail (some b) (segRev'.reverse :: segsRev) [] [] false false 0 expand
      else if b == 0x3E then
        if quoted || !(tokRev.all specIsDigit) then
          .error (.redirect, 0x00)
        else
          match specRedir tail true with
          | none => .error (.redirect, 0x00)
          | some r' =>
            specLexLoop fuel r' none segsRev segRev [] false false 0 expand
      else if b == 0x23 then
        if !inTok then .error (.comment, 0x00)
        else specLexLoop fuel tail (some b) segsRev segRev (b :: tokRev) true quoted 0 expand
      else if specIsControl b then
        .error (.control, b)
      else
        let expand' :=
          expand ||
          b == 0x2A || b == 0x3F || b == 0x5B ||
          (b == 0x7E && (!inTok || prev == some 0x3D))
        specLexLoop fuel tail (some b) segsRev segRev (b :: tokRev) true quoted 0 expand'

def specLex (cmd : List UInt8) : Except (LexCode × UInt8) (List (List (List UInt8))) :=
  specLexLoop (cmd.length + 1) cmd none [] [] [] false false 0 false

def specTotalTokens (segs : List (List (List UInt8))) : Nat :=
  segs.foldl (fun acc seg => acc + seg.length) 0

def SpecSegLimits (segs : List (List (List UInt8))) : Prop :=
  segs.length ≤ maxSegments ∧ specTotalTokens segs ≤ maxTotalTokens

def specCheckSegLimits (segs : List (List (List UInt8))) : Bool :=
  segs.length ≤ maxSegments && specTotalTokens segs ≤ maxTotalTokens

/-! ### Section 7: List-based Wire Codec Definitions -/

def specEncodeU16BE (n : Nat) : List UInt8 :=
  [((n >>> 8) &&& 0xFF).toUInt8, (n &&& 0xFF).toUInt8]

def specEncodeBytes (bs : List UInt8) : List UInt8 :=
  specEncodeU16BE bs.length ++ bs

def specEncodeBytesList (xs : List (List UInt8)) : List UInt8 :=
  specEncodeU16BE xs.length ++ xs.flatMap specEncodeBytes

def specEncodeOp01Req (path : List UInt8) (pol : Policy) : List UInt8 :=
  0x01 ::
  specEncodeBytes path ++
  specEncodeBytesList (pol.protectedRules.map (·.data.toList)) ++
  specEncodeBytesList (pol.safe.map (·.data.toList)) ++
  specEncodeBytesList (pol.globalDeny.map (·.data.toList)) ++
  specEncodeBytesList (pol.globalAllowOverride.map (·.data.toList)) ++
  specEncodeBytesList (pol.allow.map (·.data.toList)) ++
  specEncodeBytesList (pol.deny.map (·.data.toList))

def specEncodeOp03Req (cmd : List UInt8) (rawSecretHit : Bool) (cls : List SegClass) : List UInt8 :=
  0x03 ::
  specEncodeBytes cmd ++
  [if rawSecretHit then 0x01 else 0x00] ++
  specEncodeU16BE cls.length ++
  cls.map SegClass.toUInt8

def specEncodePathOk (v : Verdict) (canon : List UInt8) : List UInt8 :=
  [Status.ok.toUInt8, v.toUInt8] ++ specEncodeBytes canon

def specEncodeLexErr (code : LexCode) (detail : UInt8) : List UInt8 :=
  [Status.ok.toUInt8, code.toUInt8, detail]

def specEncodeLexOk (segs : List (List (List UInt8))) : List UInt8 :=
  [Status.ok.toUInt8, LexCode.lexed.toUInt8, 0x00] ++
  specEncodeU16BE segs.length ++
  segs.flatMap specEncodeBytesList

def specEncodeAggOk (av : AggVerdict) : List UInt8 :=
  [ Status.ok.toUInt8,
    av.decision.toUInt8,
    av.tier.toUInt8,
    av.denyKind.toUInt8,
    av.cause.toUInt8,
    av.lexCode ] ++
  specEncodeU16BE av.decisive.toNat

def specReadU8 : List UInt8 → Option (UInt8 × List UInt8)
  | b :: rest => some (b, rest)
  | [] => none

def specReadU16BE : List UInt8 → Option (Nat × List UInt8)
  | hi :: lo :: rest => some ((hi.toNat <<< 8) ||| lo.toNat, rest)
  | _ => none

def specReadBytes (bs : List UInt8) : Option (List UInt8 × List UInt8) :=
  match specReadU16BE bs with
  | none => none
  | some (len, rest) =>
    if len ≤ rest.length then some (rest.take len, rest.drop len) else none

def specReadBytesListLoop : Nat → List UInt8 → Option (List (List UInt8) × List UInt8)
  | 0, bs => some ([], bs)
  | n + 1, bs =>
    match specReadBytes bs with
    | none => none
    | some (x, rest) =>
      match specReadBytesListLoop n rest with
      | none => none
      | some (xs, rest') => some (x :: xs, rest')

def specReadBytesList (bs : List UInt8) : Option (List (List UInt8) × List UInt8) :=
  match specReadU16BE bs with
  | none => none
  | some (cnt, rest) => specReadBytesListLoop cnt rest

def specReadClassesLoop : Nat → List UInt8 → Option (List SegClass × List UInt8)
  | 0, bs => some ([], bs)
  | n + 1, bs =>
    match bs with
    | [] => none
    | b :: rest =>
      match SegClass.fromUInt8? b with
      | none => none
      | some sc =>
        match specReadClassesLoop n rest with
        | none => none
        | some (xs, rest') => some (sc :: xs, rest')

def specReadClasses (bs : List UInt8) : Option (List SegClass × List UInt8) :=
  match specReadU16BE bs with
  | none => none
  | some (cnt, rest) =>
    if cnt ≤ rest.length then specReadClassesLoop cnt rest else none

def toByteArrayList (xs : List (List UInt8)) : List ByteArray :=
  xs.map (fun l => ByteArray.mk l.toArray)

def specDecodeOp01 (payload : List UInt8) : Option (List UInt8 × Policy) :=
  match specReadBytes payload with
  | none => none
  | some (path, r1) =>
    match specReadBytesList r1 with
    | none => none
    | some (prot, r2) =>
      match specReadBytesList r2 with
      | none => none
      | some (safe, r3) =>
        match specReadBytesList r3 with
        | none => none
        | some (gDeny, r4) =>
          match specReadBytesList r4 with
          | none => none
          | some (gAllowOv, r5) =>
            match specReadBytesList r5 with
            | none => none
            | some (allow, r6) =>
              match specReadBytesList r6 with
              | none => none
              | some (deny, r7) =>
                if r7.isEmpty then
                  some (path, {
                    protectedRules := toByteArrayList prot,
                    safe := toByteArrayList safe,
                    globalDeny := toByteArrayList gDeny,
                    globalAllowOverride := toByteArrayList gAllowOv,
                    allow := toByteArrayList allow,
                    deny := toByteArrayList deny
                  })
                else none

def specDecodeOp02 (payload : List UInt8) : Option (List UInt8) :=
  match specReadBytes payload with
  | none => none
  | some (cmd, rest) => if rest.isEmpty then some cmd else none

def specDecodeOp03 (payload : List UInt8) : Option (List UInt8 × Bool × List SegClass) :=
  match specReadBytes payload with
  | none => none
  | some (cmd, r1) =>
    match specReadU8 r1 with
    | none => none
    | some (rawHit, r2) =>
      if rawHit > 0x01 then none
      else
        match specReadClasses r2 with
        | none => none
        | some (cls, r3) =>
          if r3.isEmpty then some (cmd, rawHit == 0x01, cls) else none

end Gate.Spec
