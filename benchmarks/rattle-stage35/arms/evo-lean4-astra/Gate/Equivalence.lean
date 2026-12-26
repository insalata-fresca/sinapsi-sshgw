import Gate.Bridge
import Gate.Model

namespace Proof
open Fast Model

theorem pathSpec (s : Bytes) (p : Policy) :
    path s p = pathOut (eval s p).1 (eval s p).2 := by
  simp only [path, normalizeSpec, eval]
  split
  · rfl
  split
  · rfl
  split
  · rfl
  cases canonical s with
  | none => rfl
  | some c =>
    simp only [decideKey, protSpec]
    simp only [keySpec, hitSpec]
    cases p.allow.isEmpty <;> by_cases ha : anyRule p.allow (key c) = true <;> simp [ha]

theorem frozen (xs : List (B × Nat)) (v : Vote) (h : v.kind = 1) :
    xs.foldl classify v = v := by
  induction xs with
  | nil => rfl
  | cons a xs ih =>
    rw [List.foldl_cons, show classify v a = v by simp [classify,h], ih]

theorem votesSpec (cs : Bytes) (i : Nat) (v : Vote) (h : v.kind ≠ 1) :
    countVotes cs i v = (cs.zipIdx i).foldl classify v := by
  induction cs generalizing i v with
  | nil => rfl
  | cons c cs ih =>
    rw [List.zipIdx_cons, List.foldl_cons, countVotes]
    simp only [classify, beq_iff_eq, h, ite_false]
    split
    · exact (frozen _ _ rfl).symm
    · apply ih
      split
      · exact h
      split
      · exact of_decide_eq_true rfl
      split
      · exact of_decide_eq_true rfl
      exact h

theorem rawIndexSpec (cs : Bytes) (i : Nat) (v : Vote) (h : v.kind ≠ 1) :
    (if (countVotes cs i v).kind == 1 then (countVotes cs i v).index else 65535) =
    (if 5 ∈ cs then i + cs.idxOf 5 else 65535) := by
  induction cs generalizing i v with
  | nil => simp [countVotes,h]
  | cons c cs ih =>
    by_cases hc : c = 5
    · subst c; simp [countVotes]
    simp only [countVotes, beq_iff_eq, hc, ite_false]
    generalize hw : (if v.decision = 0 then _ else _) = w
    have hk : w.kind ≠ 1 := by
      rw [← hw]
      split
      · exact h
      split
      · exact of_decide_eq_true rfl
      split
      · exact of_decide_eq_true rfl
      exact h
    have recEq := ih (i+1) w hk
    simp only [beq_iff_eq] at recEq
    rw [recEq]
    simp [List.idxOf_cons, hc, Ne.symm hc, Nat.add_assoc, Nat.add_comm 1]

theorem rawCountSpec (raw : B) (cs : Bytes) :
    pipeOut (rawVote raw (countVotes cs 0 {})) =
      applyRaw raw cs (pipeOut (cs.zipIdx.foldl classify {})) := by
  rw [← votesSpec cs 0 {} (by decide)]
  unfold rawVote applyRaw
  split
  · rw [rawIndexSpec cs 0 {} (by decide)]
    simp [pipeOut, be16]
  · rfl

theorem pipelineSpec (cmd : Bytes) (raw : B) (cs : Bytes) :
    pipeline cmd raw cs = aggregate cmd raw cs := by
  simp only [pipeline, aggregate, original, lexSpec]
  cases valid cmd
  · cases hr : raw == 1 <;> simp [applyRaw,hr] <;> rfl
  cases blank cmd
  case true => cases hr : raw == 1 <;> simp [applyRaw,hr] <;> rfl
  cases lex cmd with
  | err e d => cases hr : raw == 1 <;> simp [applyRaw,hr] <;> rfl
  | ok ss =>
    cases ss with
    | nil => cases hr : raw == 1 <;> simp [applyRaw,hr] <;> rfl
    | cons a as =>
      rw [rawCountSpec]
      cases hf : fits (a::as) <;> by_cases h : cs.length = as.length + 1 <;> simp [h,hf]
      all_goals unfold applyRaw; split <;> rfl

theorem executeSpec (r : Option Request) :
    execute r = (r.map answer).getD [1] := by
  cases r with
  | none => rfl
  | some req =>
    cases req with
    | path s p =>
      cases hi : inputOK s p <;> cases hw : wellFormed p <;> simp [execute, answer, pathSpec, *]
    | tokens s =>
      simp only [execute, Option.map_some, Option.getD_some, answer, lexSpec]
      split <;> split <;> first | rfl | omega
    | pipeline s b cs =>
      simp only [execute, Option.map_some, Option.getD_some, answer, pipelineSpec]
      simp only [Bool.and_eq_true, Bool.or_eq_true, decide_eq_true_eq]
      split <;> split <;> first | rfl | omega

theorem L3 (body : Bytes) : core body = Model.response body := by
  simp only [core, Model.response, executeSpec, decodeSpec]
  rfl

end Proof
