import Gate.Proof.Lex
/-!
# Totality and the size of the response

`Gate.gate` is a total function: it is accepted by the kernel without `partial`, and the core holds
no panicking operation. The theorem below adds that the value is always a legal response body.
This file does not use the specification model.
-/
set_option linter.unusedSimpArgs false
namespace Gate.Proof
open Gate

/-! ### Canonical path length -/

def weight (st : List Bytes) : Nat := (st.map fun s => s.length + 1).sum

theorem pushSeg_weight {seg : Bytes} {st st' : List Bytes} (h : Core.pushSeg seg st = some st') :
    weight st' ≤ weight st + seg.length + 1 := by
  unfold Core.pushSeg at h
  split at h
  · simp at h; subst h; omega
  · simp at h; subst h; omega
  · split at h
    · simp at h
    · simp at h; subst h; simp [weight]; omega
  · simp at h; subst h; simp [weight]; omega

theorem canonGo_weight : ∀ (bs seg : Bytes) (st st' : List Bytes),
    Core.canonGo seg st bs = some st' → weight st' ≤ weight st + seg.length + 1 + bs.length
  | [], seg, st, st', h => by
    have := pushSeg_weight (by simpa [Core.canonGo] using h); simpa using this
  | b :: r, seg, st, st', h => by
    rw [Core.canonGo] at h
    split at h
    · split at h
      · simp at h
      · rename_i st1 h1
        have a1 := pushSeg_weight h1
        have a2 := canonGo_weight r [] st1 st' h
        simp only [List.length_cons, List.length_nil] at *; omega
    · have := canonGo_weight r (b :: seg) st st' h
      simp only [List.length_cons] at *; omega

theorem render_length : ∀ (st : List Bytes) (acc : Bytes),
    (Core.render acc st).length = weight st + acc.length
  | [], acc => by simp [Core.render, weight]
  | s :: st, acc => by
    rw [Core.render, render_length st]
    simp [weight, List.reverseAux_eq]; omega

theorem canon_length {p c : Bytes} (h : Core.canon p = some c) : c.length ≤ p.length + 1 := by
  unfold Core.canon at h
  split at h
  · simp at h
  · simp at h; subst h; simp
  · rename_i st _ hc
    simp only [Option.some.injEq] at h
    subst h
    have := canonGo_weight p [] [] st hc
    rw [render_length]
    simp [weight] at this ⊢; omega

theorem evalPath_length (p : Bytes) (pol : Policy) :
    (Core.evalPath p pol).2.length ≤ p.length + 1 := by
  unfold Core.evalPath
  split
  · simp
  · split
    · simp
    · split
      · simp
      · split
        · simp
        · split
          · simp
          · rename_i c hc
            exact canon_length hc

/-! ### Lexer output size -/

def segBytes (seg : List Bytes) : Nat := (seg.map List.length).sum
def segsBytes (segs : List (List Bytes)) : Nat := (segs.map segBytes).sum
def stateBytes (s : Spec.LexState) : Nat := segsBytes s.segs + segBytes s.seg + s.tok.length

theorem fin_bytes (s : Spec.LexState) : stateBytes s.fin = stateBytes s := by
  unfold Spec.LexState.fin
  split
  · simp [stateBytes, segBytes]; omega
  · rfl

theorem fin_bytes_seg (s : Spec.LexState) :
    segsBytes s.fin.segs + segBytes s.fin.seg + s.fin.tok.length = stateBytes s := fin_bytes s

theorem lexStep_bytes {c s b s'} (h : Spec.lexStep c s b = .ok s') :
    stateBytes s' ≤ stateBytes s + 1 := by
  have hf := fin_bytes_seg s
  unfold Spec.lexStep at h
  simp only at h
  repeat' split at h
  all_goals first
    | (simp at h; done)
    | skip
  all_goals
    simp only [Except.ok.injEq] at h
    subst h
    simp only [stateBytes, segsBytes, segBytes, List.map_append, List.sum_append, List.map_cons,
      List.map_nil, List.sum_cons, List.sum_nil, List.length_append, List.length_cons,
      List.length_nil] at *
    omega

theorem lexLoop_bytes (c : Bytes) : ∀ (n : Nat) (s s' : Spec.LexState),
    Spec.lexLoop c n s = .ok s' → stateBytes s' ≤ stateBytes s + n
  | 0, s, s', h => by simp [Spec.lexLoop] at h; subst h; omega
  | n + 1, s, s', h => by
    rw [Spec.lexLoop] at h
    split at h
    · simp at h; subst h; omega
    · cases hs : Spec.lexStep c s _ with
      | error e => rw [hs] at h; simp [Except.bind] at h
      | ok s1 =>
        rw [hs] at h
        have a1 := lexStep_bytes hs
        have a2 := lexLoop_bytes c n s1 s' h
        omega

theorem lex_bytes {c : Bytes} {segs} (h : Core.lex c = .ok segs) : segsBytes segs ≤ c.length := by
  rw [lex_eq] at h
  have h' : Spec.lex c = .ok segs := by
    revert h; cases Spec.lex c <;> simp [wire]
  unfold Spec.lex at h'
  cases hl : Spec.lexLoop c c.length {} with
  | error e => rw [hl] at h'; simp [Except.bind] at h'
  | ok s =>
    rw [hl] at h'
    have a1 := lexLoop_bytes c _ _ _ hl
    have a2 := fin_bytes_seg s
    simp only [stateBytes, segsBytes, segBytes, List.map_nil, List.sum_nil, List.length_nil] at a1
    simp only [Except.bind, Spec.lexEnd] at h'
    repeat' split at h'
    all_goals first
      | (simp at h'; done)
      | skip
    all_goals
      simp only [Except.ok.injEq] at h'
      subst h'
      simp only [stateBytes, segsBytes, segBytes, List.map_append, List.sum_append, List.map_cons,
        List.map_nil, List.sum_cons, List.sum_nil] at *
      omega

theorem putSeg_length (seg : List Bytes) :
    (Core.putSeg seg).length = 2 + 2 * seg.length + segBytes seg := by
  have : ∀ seg : List Bytes, (seg.flatMap Core.putBytes).length = 2 * seg.length + segBytes seg := by
    intro seg
    induction seg with
    | nil => rfl
    | cons t ts ih =>
      simp only [List.flatMap_cons, List.length_append, ih, Core.putBytes, List.length_cons,
        segBytes, List.map_cons, List.sum_cons]
      omega
  simp only [Core.putSeg, List.length_cons, this]; omega

theorem putSegs_length (segs : List (List Bytes)) : (segs.flatMap Core.putSeg).length =
    2 * segs.length + 2 * (segs.map List.length).sum + segsBytes segs := by
  induction segs with
  | nil => rfl
  | cons s ss ih =>
    simp only [List.flatMap_cons, List.length_append, ih, putSeg_length, List.length_cons,
      segsBytes, List.map_cons, List.sum_cons]
    omega

/-! ### Every response -/

theorem lexLimits_spec {segs : List (List Bytes)} (h : Core.lexLimits segs = true) :
    segs.length ≤ 64 ∧ (segs.map List.length).sum ≤ 512 := by
  have : ∀ (l : List (List Bytes)) (n : Nat),
      l.foldl (fun n s => n + s.length) n = n + (l.map List.length).sum := by
    intro l
    induction l with
    | nil => simp
    | cons a l ih => intro n; simp [ih, Nat.add_assoc]
  simpa [Core.lexLimits, this] using h

theorem judge_length (hit : Bool) (cls : Bytes) : (Core.judge hit cls).length = 8 := by
  unfold Core.judge
  repeat' split
  all_goals rfl

theorem aggregate_length (cmd : Bytes) (hit : Bool) (cls : Bytes) :
    1 ≤ (Core.aggregate cmd hit cls).length ∧ (Core.aggregate cmd hit cls).length ≤ 8 := by
  unfold Core.aggregate
  repeat' split
  all_goals simp [Core.denied, judge_length]

/-- **L2.** For every frame body the core returns a complete, legal response body: at least the
status byte and never more than 65,536 bytes. -/
theorem L2_response_bounds (body : ByteArray) :
    1 ≤ (Gate.gate body).size ∧ (Gate.gate body).size ≤ 65536 := by
  have hs : (Gate.gate body).size = (Core.respond body.data.toList).length := by
    simp [Gate.gate, ByteArray.size]
  rw [hs]
  generalize body.data.toList = b
  unfold Core.respond
  split
  · simp
  · split
    · unfold Core.respondPath
      split
      · simp
      · rename_i p pol _
        split
        · simp
        · rename_i hl
          split
          · simp
          · have h1 := evalPath_length p pol
            have h2 : p.length ≤ 4096 := by
              simp only [Core.pathLimits, Bool.not_eq_true', Bool.not_eq_false, Bool.and_eq_true,
                decide_eq_true_eq, and_assoc] at hl
              exact hl.1
            simp only [Core.putBytes, List.length_cons]; omega
    · split
      · unfold Core.respondLex
        split
        · split
          · simp
          · rename_i cmd _ hc
            split
            · simp
            · rename_i segs hx
              split
              · simp
              · rename_i hl
                have h1 := lex_bytes hx
                have h2 := lexLimits_spec (by simpa using hl)
                simp only [List.length_cons, putSegs_length]; omega
        · simp
      · split
        · unfold Core.respondAgg
          split
          · simp
          · split
            · simp
            · rename_i cmd hit cls _ _
              have := aggregate_length cmd hit cls
              omega
        · simp

end Gate.Proof
