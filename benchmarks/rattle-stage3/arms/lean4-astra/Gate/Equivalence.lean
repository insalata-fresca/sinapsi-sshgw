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
    cases p.allow.isEmpty <;> cases anyRule p.allow (key c) <;> simp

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

theorem pipelineSpec (cmd : Bytes) (raw : B) (cs : Bytes) :
    pipeline cmd raw cs = aggregate cmd raw cs := by
  simp only [pipeline, aggregate, lexSpec]
  cases valid cmd <;> simp
  cases blank cmd <;> simp
  cases lex cmd with
  | err e d => simp [or_comm]
  | ok ss =>
    cases ss with
    | nil => rfl
    | cons a as =>
      rw [show countVotes cs 0 {} = _ from votesSpec cs 0 {} (by decide)]
      cases hf : fits (a::as) <;> by_cases h : cs.length = as.length + 1 <;> simp [h,hf]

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
