import Gate.Proof.L3
import Gate.Proof.L4
import Gate.Spec.Examples
/-!
# The claims are not vacuous

Concrete requests that satisfy the hypotheses of `I1` to `I4`, with the complete response of the
core, and `I1` restated on the canonical path of section 5.2. This file uses `L3` for evaluation;
the invariants in `Gate.Proof.L4` do not depend on it.
-/
namespace Gate.Witness
open Gate Spec Invariants Proof

theorem run_model (body : Bytes) : run body = respond body := by rw [run_eq, respond_eq]

def samplePolicy : Policy := Examples.pol

theorem encodable_of_small {p : Bytes} {pol : Policy} (h : decide (p.length < 65536 ∧
    ∀ l ∈ [pol.prot, pol.safe, pol.globalDeny, pol.globalAllowOverride, pol.allow, pol.deny],
      l.length < 65536 ∧ ∀ x ∈ l, x.length < 65536) = true) : Encodable p pol := by
  have h := of_decide_eq_true h
  exact h

/-- Hypotheses of `I1` hold together and the answer is `DENY_PROTECTED`. -/
theorem I1_witness :
    Encodable (ascii "/demo/dev/tty") samplePolicy ∧ Admissible (ascii "/demo/dev/tty") samplePolicy ∧
    PROT samplePolicy (ascii "/demo/dev/tty") = true ∧
    run (pathRequest (ascii "/demo/dev/tty") samplePolicy) =
      0x00 :: 0x05 :: encBytes (ascii "/demo/dev/tty") := by
  refine ⟨encodable_of_small (by decide +kernel), (admissible_iff _ _).1 ⟨?_, ?_⟩,
    by decide +kernel, by rw [run_model]; decide +kernel⟩
  · rw [pathLimits_iff]; decide +kernel
  · rw [policyValid_iff]; decide +kernel

/-- A tightened policy can still answer `ALLOW`: the hypothesis of `I2` is satisfiable. -/
theorem I2_witness :
    Encodable (ascii "/a//b/./c/") (tighten samplePolicy [ascii "/x"] [ascii "/y"] [ascii "/z"]) ∧
    run (pathRequest (ascii "/a//b/./c/")
      (tighten samplePolicy [ascii "/x"] [ascii "/y"] [ascii "/z"])) =
      0x00 :: 0x00 :: encBytes (ascii "/a/b/c") :=
  ⟨encodable_of_small (by decide +kernel), by rw [run_model]; decide +kernel⟩

/-- The core does answer `ALLOW` to a pipeline of `READ` segments. -/
theorem I3_witness : run (aggRequest (ascii "cat f | wc") 0 [0, 0]) =
    [0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF] := by
  rw [run_model]; decide +kernel

/-- `SECRET` after `FORBIDDEN` still decides, with `rawSecretHit` clear. -/
theorem I4_witness : run (aggRequest (ascii "a|b|c") 0 [3, 1, 5]) =
    [0x00, 0x00, 0x03, 0x01, 0x00, 0x00, 0x00, 0x02] := by
  rw [run_model]; decide +kernel

/-- `I1` on the canonical path as section 5.2 defines it (via `L3`): when steps 1 to 4 pass with
stack `st` and `PROT(c)` or `PROT(p)` holds, the complete response is `DENY_PROTECTED` with `c`. -/
theorem I1_canonical_via_L3 (p : Bytes) (pol : Policy) (st : List Bytes) (henc : Encodable p pol)
    (hadm : Admissible p pol) (hslash : p.head? = some 0x2F) (hutf : ValidUtf8 p)
    (hwild : p.any (fun b => b ∈ [0x2A, 0x3F, 0x5B, 0x5D]) = false)
    (hstack : resolve [] (split p) = some st)
    (hprot : PROT pol (joinPath st) = true ∨ PROT pol p = true) :
    run (pathRequest p pol) = 0x00 :: 0x05 :: encBytes (joinPath st) := by
  have ha := (admissible_iff p pol).2 hadm
  have hv := (policyValid_iff pol).1 ha.2
  rw [run_path henc, evalPath_eq p pol hv.1]
  have : eval p pol = (0x05, joinPath st) := by
    unfold eval
    simp only [hslash, hutf, hwild, hstack, hprot]; rfl
  simp only [ha.1, ha.2, this]; rfl

end Gate.Witness
