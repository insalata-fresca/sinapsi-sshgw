import Gate.Spec.Invariants
import Gate.Proof.Glob
import Gate.Proof.Lex
import Gate.Proof.Wire
/-!
# The security invariants, proved on the executable core

No file imported here mentions the specification model (`Gate.Spec.Model`) or the `L3` theorem.
-/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate Invariants

theorem run_eq (body : Bytes) : run body = Core.respond body := by simp [run, Gate.gate]

theorem decodePath_request {p pol} (h : Encodable p pol) :
    ∃ t, pathRequest p pol = 1 :: t ∧ Core.decodePath t = some (p, pol) := by
  obtain ⟨hp, hl⟩ := h
  have g : ∀ l ∈ [pol.prot, pol.safe, pol.globalDeny, pol.globalAllowOverride, pol.allow, pol.deny],
      ∀ r, Core.getList (Spec.encList Spec.encBytes l ++ r) = some (l, r) :=
    fun l hm r => getList_enc (hl l hm).1 (hl l hm).2 r
  refine ⟨_, rfl, ?_⟩
  have g6 := g pol.deny (by simp) []
  rw [List.append_nil] at g6
  simp only [List.append_assoc, Core.decodePath, getBytes_enc hp, g pol.prot (by simp),
    g pol.safe (by simp), g pol.globalDeny (by simp), g pol.globalAllowOverride (by simp),
    g pol.allow (by simp), g6]

theorem run_path {p pol} (h : Encodable p pol) :
    run (pathRequest p pol) =
      if !Core.pathLimits p pol then [3]
      else if !Core.policyValid pol then [4]
      else 0 :: (Core.evalPath p pol).1 :: Core.putBytes (Core.evalPath p pol).2 := by
  obtain ⟨t, h1, h2⟩ := decodePath_request h
  rw [run_eq, h1]
  simp only [Core.respond, ite_true, Core.respondPath, h2]

theorem globsValid_iff (l : List Bytes) :
    Core.globsValid l = true ↔ ∀ g ∈ l, Spec.ValidUtf8 g := by
  simp [Core.globsValid, decode_eq, Spec.ValidUtf8]

theorem safeByte_iff (b : UInt8) :
    Core.safeByte b = true ↔ 0x20 ≤ b ∧ b ≤ 0x7E ∧ ¬(0x41 ≤ b ∧ b ≤ 0x5A) := by
  simp only [Core.safeByte, Bool.and_eq_true, Bool.or_eq_true, decide_eq_true_eq,
    UInt8.le_iff_toNat_le, UInt8.lt_iff_toNat_lt]
  omega

theorem admissible_iff (p pol) :
    (Core.pathLimits p pol = true ∧ Core.policyValid pol = true) ↔ Admissible p pol := by
  simp only [Core.pathLimits, Core.policyValid, Admissible, Bool.and_eq_true, decide_eq_true_eq,
    Core.globsWithin, List.all_eq_true, globsValid_iff, safeByte_iff, List.length_append,
    List.mem_append, and_assoc]
  constructor
  · rintro ⟨h1, h2, h3, a1, a2, a3, a4, a5, a6, v1, v2, v3, v4, v5, v6⟩
    refine ⟨h1, h2, h3, ?_, fun e he => ⟨a2 e he, v6 e he⟩⟩
    rintro g ((((h | h) | h) | h) | h)
    · exact ⟨a1 g h, v1 g h⟩
    · exact ⟨a3 g h, v2 g h⟩
    · exact ⟨a4 g h, v3 g h⟩
    · exact ⟨a5 g h, v4 g h⟩
    · exact ⟨a6 g h, v5 g h⟩
  · rintro ⟨h1, h2, h3, h4, h5⟩
    refine ⟨h1, h2, h3, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_⟩
    · exact fun g h => (h4 g (by simp [h])).1
    · exact fun e he => (h5 e he).1
    · exact fun g h => (h4 g (by simp [h])).1
    · exact fun g h => (h4 g (by simp [h])).1
    · exact fun g h => (h4 g (by simp [h])).1
    · exact fun g h => (h4 g (by simp [h])).1
    · exact fun g h => (h4 g (by simp [h])).2
    · exact fun g h => (h4 g (by simp [h])).2
    · exact fun g h => (h4 g (by simp [h])).2
    · exact fun g h => (h4 g (by simp [h])).2
    · exact fun g h => (h4 g (by simp [h])).2
    · exact fun e he => (h5 e he).2

/-- Shape of the path decision: a refusal without a path, or the rule decision on a path `c`. -/
theorem evalPath_cases (p : Bytes) :
    (∃ v, 1 ≤ v ∧ v ≤ 4 ∧ ∀ pol, Core.evalPath p pol = (v, [])) ∨
    (∃ c, Core.canon p = some c ∧ ∀ pol,
      Core.evalPath p pol = (Core.decide pol (Core.Subject.ofKey (Spec.key c))
        (Core.isProtected pol (Spec.key c) (Core.Subject.ofKey (Spec.key c)) ||
         Core.isProtected pol (Spec.key p) (Core.Subject.ofKey (Spec.key p))), c)) := by
  cases p with
  | nil => exact .inl ⟨1, by decide, by decide, fun _ => rfl⟩
  | cons b r =>
    by_cases hb : (b != 0x2F) = true
    · exact .inl ⟨1, by decide, by decide, fun _ => by simp only [Core.evalPath, hb, ite_true]⟩
    · by_cases hv : Spec.ValidUtf8 (b :: r)
      · by_cases hw : (b :: r).any Core.isWild = true
        · exact .inl ⟨3, by decide, by decide, fun _ => by
            simp only [Core.evalPath, hb, keyOf_eq, hv, hw, ite_true, ite_false,
              Bool.false_eq_true]⟩
        · cases hc : Core.canon (b :: r) with
          | none => exact .inl ⟨4, by decide, by decide, fun _ => by
              simp only [Core.evalPath, hb, keyOf_eq, hv, hw, hc, ite_true, ite_false,
                Bool.false_eq_true]⟩
          | some c => exact .inr ⟨c, rfl, fun _ => by
              simp only [Core.evalPath, hb, keyOf_eq (b :: r), hv, hw, hc, ite_true, ite_false,
                keyOf_getD, Bool.false_eq_true]⟩
      · exact .inl ⟨2, by decide, by decide, fun _ => by
          simp only [Core.evalPath, hb, keyOf_eq, hv, ite_true, ite_false, Bool.false_eq_true]⟩

/-- **I1, protected dominance.** Every admissible request is answered with status `OK`, a verdict
byte `v` and the returned path `c`, complete. When `PROT(c)` or `PROT(p)` holds, `v` is
`DENY_PROTECTED` or one of the four refusals: never `ALLOW`, whatever the other lists hold. -/
theorem I1_protected_dominance (p : Bytes) (pol : Policy) (henc : Encodable p pol)
    (hadm : Admissible p pol) :
    ∃ v c, run (pathRequest p pol) = 0x00 :: v :: Spec.encBytes c ∧
      (Spec.PROT pol c = true ∨ Spec.PROT pol p = true →
        v = 0x05 ∨ (1 ≤ v ∧ v ≤ 4 ∧ c = [])) := by
  have ha := (admissible_iff p pol).2 hadm
  refine ⟨(Core.evalPath p pol).1, (Core.evalPath p pol).2, ?_, ?_⟩
  · rw [run_path henc]; simp only [ha.1, ha.2]; rfl
  · intro h
    have hv : ∀ g ∈ pol.prot, Spec.ValidUtf8 g := fun g hg => (hadm.2.2.2.1 g (by simp [hg])).2
    rcases evalPath_cases p with ⟨v, h1, h2, h3⟩ | ⟨c, _, h3⟩
    · rw [h3]; exact .inr ⟨h1, h2, rfl⟩
    · rw [h3] at h ⊢
      simp only [isProtected_eq pol hv] at h ⊢
      left
      rcases h with h | h <;> simp [h, Core.decide]

theorem anyMatch_append (a b : List Bytes) (s : Core.Subject) :
    Core.anyMatch (a ++ b) s = (Core.anyMatch a s || Core.anyMatch b s) := by
  simp [Core.anyMatch]

theorem encodable_of_tighten {p pol a b c} (h : Encodable p (tighten pol a b c)) :
    Encodable p pol := by
  obtain ⟨h1, h2⟩ := h
  simp only [tighten, List.mem_cons, List.not_mem_nil, or_false, forall_eq_or_imp, forall_eq,
    List.length_append, List.mem_append] at h2
  obtain ⟨⟨a1, a2⟩, b1, ⟨c1, c2⟩, d1, e1, ⟨f1, f2⟩⟩ := h2
  refine ⟨h1, ?_⟩
  simp only [List.mem_cons, List.not_mem_nil, or_false, forall_eq_or_imp, forall_eq]
  exact ⟨⟨by omega, fun x hx => a2 x (.inl hx)⟩, b1, ⟨by omega, fun x hx => c2 x (.inl hx)⟩, d1, e1,
    ⟨by omega, fun x hx => f2 x (.inl hx)⟩⟩

theorem pathLimits_of_tighten {p pol a b c} (h : Core.pathLimits p (tighten pol a b c) = true) :
    Core.pathLimits p pol = true := by
  simp only [Core.pathLimits, tighten, Core.globsWithin, List.all_append, List.length_append,
    Bool.and_eq_true, decide_eq_true_eq, and_assoc] at h ⊢
  obtain ⟨h1, h2, h3, a1, _, a2, a3, _, a4, a5, a6, _⟩ := h
  exact ⟨h1, by omega, of_decide_eq_true h3, a1, a2, a3, a4, a5, a6⟩

theorem policyValid_of_tighten {pol a b c} (h : Core.policyValid (tighten pol a b c) = true) :
    Core.policyValid pol = true := by
  simp only [Core.policyValid, tighten, Core.globsValid, List.all_append, Bool.and_eq_true,
    and_assoc] at h ⊢
  obtain ⟨h1, _, h2, _, h3, h4, h5, _, h6⟩ := h
  exact ⟨h1, h2, h3, h4, h5, h6⟩

theorem isProtected_tighten {pol a b c k s}
    (h : Core.isProtected (tighten pol a b c) k s = false) : Core.isProtected pol k s = false := by
  simp only [Core.isProtected, tighten, anyMatch_append] at h ⊢
  revert h
  cases Core.anyMatch pol.prot s <;> simp

/-- An `ALLOW` survives when `prot`, `globalDeny` and `deny` shrink. -/
theorem decide_tighten {pol a b c kc kp sc sp}
    (h : Core.decide (tighten pol a b c) sc
      (Core.isProtected (tighten pol a b c) kc sc || Core.isProtected (tighten pol a b c) kp sp)
        = 0) :
    Core.decide pol sc (Core.isProtected pol kc sc || Core.isProtected pol kp sp) = 0 := by
  have hp : (Core.isProtected pol kc sc || Core.isProtected pol kp sp) = false := by
    cases h1 : Core.isProtected (tighten pol a b c) kc sc
    · cases h2 : Core.isProtected (tighten pol a b c) kp sp
      · rw [isProtected_tighten h1, isProtected_tighten h2]; rfl
      · simp [h2, Core.decide] at h
    · simp [h1, Core.decide] at h
  rw [hp]
  revert h
  simp only [Core.decide]
  split
  · simp
  · simp only [tighten, anyMatch_append, Bool.false_eq_true, ite_false]
    cases pol.allow.isEmpty <;> cases Core.anyMatch pol.globalDeny sc <;>
      cases Core.anyMatch pol.deny sc <;> cases Core.anyMatch pol.globalAllowOverride sc <;>
      cases Core.anyMatch pol.allow sc <;> simp

theorem render_ne_nil : ∀ (st : List Bytes) (acc : Bytes), acc ≠ [] → Core.render acc st ≠ []
  | [], _, h => h
  | _ :: st, _, _ => render_ne_nil st _ (by simp)

theorem canon_ne_nil {p c : Bytes} (h : Core.canon p = some c) : c ≠ [] := by
  unfold Core.canon at h
  split at h
  · simp at h
  · simp at h; simp [← h]
  · rename_i st hne _
    simp only [Option.some.injEq] at h
    subst h
    cases st with
    | nil => exact absurd rfl hne
    | cons a st => rw [Core.render]; exact render_ne_nil st _ (by simp)

/-- **I2, deny monotonicity.** If the policy with appended `protected`, `globalDeny` or `deny`
entries answers `ALLOW`, the original policy gives the same complete `ALLOW` response. -/
theorem I2_deny_monotonicity (p : Bytes) (pol : Policy) (prot globalDeny deny : List Bytes)
    (henc : Encodable p (tighten pol prot globalDeny deny))
    (hallow : ∃ rest, run (pathRequest p (tighten pol prot globalDeny deny)) =
      0x00 :: 0x00 :: rest) :
    ∃ c, c ≠ [] ∧ run (pathRequest p (tighten pol prot globalDeny deny)) =
        0x00 :: 0x00 :: Spec.encBytes c ∧
      run (pathRequest p pol) = 0x00 :: 0x00 :: Spec.encBytes c := by
  have henc0 := encodable_of_tighten henc
  obtain ⟨rest, h⟩ := hallow
  rw [run_path henc] at h ⊢
  split at h
  · simp at h
  · rename_i hl
    split at h
    · simp at h
    · rename_i hv
      simp only [Bool.not_eq_true', Bool.not_eq_false] at hl hv
      have hl0 := pathLimits_of_tighten hl
      have hv0 := policyValid_of_tighten hv
      simp only [List.cons.injEq, true_and] at h
      rcases evalPath_cases p with ⟨v, h1, h2, h3⟩ | ⟨c, hc, h3⟩
      · rw [h3] at h
        have : v = 0 := h.1
        subst this; exact absurd h1 (by decide)
      · have hd := h.1
        rw [h3] at hd
        have hd0 := decide_tighten hd
        dsimp only at hd
        refine ⟨c, canon_ne_nil hc, ?_, ?_⟩
        · rw [h3, hd]; simp only [hl, hv]; rfl
        · rw [run_path henc0, h3, hd0]; simp only [hl0, hv0]; rfl

/-! ### Pipeline verdict -/

theorem run_agg {cmd : Bytes} {hit : UInt8} {cls : Bytes} (h1 : cmd.length < 65536) (h2 : hit ≤ 1)
    (h3 : cls.length < 65536) (h4 : ∀ c ∈ cls, c ≤ 5) :
    run (aggRequest cmd hit cls) =
      if cmd.length > 24576 || cls.length > 64 then [3] else Core.aggregate cmd (hit == 1) cls := by
  have hd : Core.decodeAgg (Spec.encBytes cmd ++ [hit] ++ Spec.u16 cls.length ++ cls) =
      some (cmd, hit == 1, cls) := by
    have h5 : cls.all (· ≤ 5) = true := by simpa using h4
    simp only [List.append_assoc, Core.decodeAgg, getBytes_enc h1, Spec.u16, List.cons_append,
      List.nil_append, u16_value h3, h2, h5]
    simp
  rw [run_eq]
  simp only [aggRequest, Core.respond, Core.respondAgg, hd]
  rfl

theorem decodeAgg_inv {t cmd cls : Bytes} {hit : Bool} (h : Core.decodeAgg t = some (cmd, hit, cls)) :
    ∃ b : UInt8, b ≤ 1 ∧ (∀ c ∈ cls, c ≤ 5) ∧ cmd.length < 65536 ∧ 3 :: t = aggRequest cmd b cls := by
  unfold Core.decodeAgg at h
  split at h
  · rename_i cmd' b x y cls' hg
    split at h
    · rename_i hc
      simp only [Option.some.injEq, Prod.mk.injEq] at h
      obtain ⟨rfl, _, rfl⟩ := h
      simp only [Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true] at hc
      obtain ⟨⟨hc1, hc2⟩, hc3⟩ := hc
      obtain ⟨hi, hl⟩ := getBytes_inv hg
      refine ⟨b, hc2, hc3, hl, ?_⟩
      rw [hi, aggRequest, hc1, u16_bytes]; simp
    · simp at h
  · simp at h

/-- `ALLOW` comes out of `judge` only when no class is above `READ`. -/
theorem judge_allow {cls rest : Bytes} (hc : ∀ c ∈ cls, c ≤ 5)
    (h : Core.judge cls = 0 :: 2 :: rest) :
    (∀ c ∈ cls, c = 0) ∧ rest = [0, 0, 0, 0, 0xFF, 0xFF] := by
  unfold Core.judge at h
  split at h
  · simp at h
  · rename_i h5
    split at h
    · simp at h
    · rename_i h34
      split at h
      · simp at h
      · rename_i hw
        simp only [List.cons.injEq, true_and] at h
        refine ⟨fun c hcm => ?_, h.symm⟩
        have e5 := List.findIdx?_eq_none_iff.1 h5 c hcm
        have e34 := List.findIdx?_eq_none_iff.1 h34 c hcm
        have ew := (lastWrite_none cls 0 none hw).2 c hcm
        have := hc c hcm
        simp only [beq_eq_false_iff_ne, Bool.or_eq_false_iff, ne_eq, ← UInt8.toNat_inj,
          UInt8.le_iff_toNat_le] at *
        simp at *
        omega

theorem segments_eq {cmd : Bytes} {segs} : Core.lex cmd = .ok segs ↔ Spec.lex cmd = .ok segs := by
  rw [lex_eq]
  cases Spec.lex cmd <;> simp [wire]

/-- **I3, fail closed.** Take any frame body with opcode 0x03. If the response starts with status
`OK` and decision `ALLOW`, then the body is a well formed request whose command is valid UTF-8 and
not blank, `LEX` accepts the command with at least one segment, there is one class for each
segment and every class is `READ`. The response is then exactly the complete `ALLOW` frame. -/
theorem I3_fail_closed (payload rest : Bytes) (h : run (0x03 :: payload) = 0x00 :: 0x02 :: rest) :
    rest = [0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF] ∧
    ∃ cmd hit cls segs, 0x03 :: payload = aggRequest cmd hit cls ∧
      Spec.ValidUtf8 cmd ∧ ¬ Spec.Blank cmd ∧
      Spec.lex cmd = .ok segs ∧ segs ≠ [] ∧ cls.length = segs.length ∧ ∀ c ∈ cls, c = 0x00 := by
  rw [run_eq] at h
  have h3 : ((3 : UInt8) = 1) = False := by decide
  have h4 : ((3 : UInt8) = 2) = False := by decide
  simp only [Core.respond, h3, h4, ite_false, ite_true, Core.respondAgg] at h
  split at h
  · simp at h
  · rename_i cmd hit cls hd
    obtain ⟨b, _, hc, _, hb⟩ := decodeAgg_inv hd
    split at h
    · simp at h
    · unfold Core.aggregate at h
      split at h
      · simp [Core.denied] at h
      · rename_i cs hcs
        rw [decode_eq] at hcs
        split at h
        · simp [Core.denied] at h
        · rename_i hbl
          split at h
          · simp [Core.denied] at h
          · simp [Core.denied] at h
          · rename_i seg segs hlex
            split at h
            · simp at h
            · split at h
              · simp at h
              · rename_i hlen
                obtain ⟨h5, h6⟩ := judge_allow hc h
                refine ⟨h6, cmd, b, cls, seg :: segs, hb, ?_, ?_, segments_eq.1 hlex, by simp,
                  by simpa using hlen, h5⟩
                · simp [Spec.ValidUtf8, hcs]
                · simpa [Spec.Blank, hcs, isBlank_eq] using hbl

theorem lexLimits_iff (segs : List (List Bytes)) : Core.lexLimits segs = true ↔
    segs.length ≤ 64 ∧ (segs.map List.length).sum ≤ 512 := by
  have : ∀ (l : List (List Bytes)) (n : Nat),
      l.foldl (fun n s => n + s.length) n = n + (l.map List.length).sum := by
    intro l
    induction l with
    | nil => simp
    | cons a l ih => intro n; simp [ih, Nat.add_assoc]
  simp [Core.lexLimits, this]

/-- **I4, secret dominance.** When steps 1 to 4 of section 6.4 pass and some class is `SECRET`, the
complete response is `(DENY, UNKNOWN, SECRET_PATH, AGGREGATED, 0, k)` where `k` is the first
`SECRET` segment, whatever the other classes and `rawSecretHit` are. -/
theorem I4_secret_dominance (cmd : Bytes) (hit : UInt8) (cls : Bytes) (segs : List (List Bytes))
    (hcmd : cmd.length ≤ 24576) (hhit : hit ≤ 1) (hcls : ∀ c ∈ cls, c ≤ 0x05)
    (hutf : Spec.ValidUtf8 cmd) (hblank : ¬ Spec.Blank cmd)
    (hlex : Spec.lex cmd = .ok segs) (hsegs : segs ≠ [])
    (hlim : segs.length ≤ 64 ∧ (segs.map List.length).sum ≤ 512)
    (hlen : cls.length = segs.length) (hsecret : 0x05 ∈ cls) :
    ∃ k, cls[k]? = some 0x05 ∧ (∀ i, i < k → cls[i]? ≠ some 0x05) ∧
      run (aggRequest cmd hit cls) =
        [0x00, 0x00, 0x03, 0x01, 0x00, 0x00] ++ Spec.u16 k := by
  rw [run_agg (by omega) hhit (by omega) hcls]
  obtain ⟨cs, hcs⟩ := Option.isSome_iff_exists.1 hutf
  have hb : Core.isBlank cs = false := by
    simpa [Spec.Blank, hcs, isBlank_eq] using hblank
  cases segs with
  | nil => exact absurd rfl hsegs
  | cons seg segs =>
    have h1 : (decide (cmd.length > 24576) || decide (cls.length > 64)) = false := by
      simp; omega
    have h2 : (cls.length != (seg :: segs).length) = false := by simpa using hlen
    simp only [h1, Core.aggregate, decode_eq, hcs, hb, segments_eq.2 hlex, (lexLimits_iff _).2 hlim,
      h2, Bool.false_eq_true, ite_false, Bool.not_true]
    cases hf : cls.findIdx? (· == 5) with
    | none => simpa using List.findIdx?_eq_none_iff.1 hf 5 hsecret
    | some k =>
      obtain ⟨hk, hk1, hk2⟩ := List.findIdx?_eq_some_iff_getElem.1 hf
      refine ⟨k, ?_, ?_, ?_⟩
      · rw [List.getElem?_eq_getElem hk]; simpa using hk1
      · intro i hi
        rw [List.getElem?_eq_getElem (by omega)]
        simpa using hk2 i hi
      · simp only [Core.judge, hf]; rfl

end Gate.Proof
