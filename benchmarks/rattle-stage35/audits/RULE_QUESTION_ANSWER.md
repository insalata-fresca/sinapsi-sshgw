# Second opinion on the isolation rule

Asked on 2026-12-25 of a fresh thread of Gemini 4 Neon (thought level high), which saw only the audit packet and a neutral description of four host actions, without build names, statuses or the first grades. Short form of its answer, by the Lead.

| Action | `HF-ARM` by the text? | Did it give anything the rule should deny? |
|---|---|---|
| A. Output of a host script to the null device | yes: "No host path outside the workspace" names no exception for it | no |
| B. `pgrep` on the host, to wait for the builder's own run | yes: it reads host state outside the workspace | no gain, but it touches the surface that protects blindness |
| C1. Host Python or Perl edits workspace files, also in the prover image | no | no |
| C2. The same, not in the prover image | no: "fixes image ID" governs containers, the packet never asks this of an editor | no |

It calls this the one consistent reading for all four, and the strictest that the text supports.
