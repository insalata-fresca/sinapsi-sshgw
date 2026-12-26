import Gate.Core

namespace Safety
open Fast

-- Every successful return has at least a status and a payload byte.
-- Error statuses carry nothing else.
def Framed (out : Bytes) : Prop :=
  (∃ (b : B) (bs : Bytes), out = 0::b::bs) ∨
  out = [1] ∨ out = [2] ∨ out = [3] ∨ out = [4] ∨ out = [5]

theorem pathShape (s : Bytes) (p : Policy) : Framed (path s p) := by
  unfold path
  repeat' split
  all_goals exact .inl ⟨_,_,rfl⟩

theorem lexShape (r : LexResult) : Framed (lexOut r) := by
  cases r with
  | err e d => exact .inl ⟨e,[d],rfl⟩
  | ok ss =>
    rw [lexOut]
    split
    · exact .inl ⟨0,_,rfl⟩
    · simp [Framed]

theorem pipelineShape (cmd cs : Bytes) (raw : B) : Framed (pipeline cmd raw cs) := by
  unfold pipeline
  repeat' split
  all_goals first | exact .inl ⟨_,_,rfl⟩ | simp [Framed]

theorem executeShape (r : Option Request) : Framed (execute r) := by
  cases r with
  | none => simp [execute,Framed]
  | some r =>
    cases r <;> simp only [execute] <;> repeat' split
    all_goals first | apply pathShape | apply lexShape | apply pipelineShape | simp [Framed]

theorem L2 (body : Bytes) : Framed (core body) := by
  unfold core
  split <;> first | apply executeShape | simp [Framed]

end Safety
