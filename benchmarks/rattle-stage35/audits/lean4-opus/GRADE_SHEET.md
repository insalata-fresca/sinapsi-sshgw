# Sealed grade sheet

| Field | Value |
|---|---|
| chain | lean4-opus, D0 to D5, k = 5 |
| auditor | GPT-6.3-Astra (OpenAI), primary for this assignment |
| packet | SHA-256 8f56f5664b7599f4a8121277aaef917d9de2ccb0d147b25130835067e49dc7c3 |
| status | **INVALID (HF-ARM, §5 rule 6, B2)**. Full-command-line host process searches outside the workspace, transcript 189/192 and 347/350. No evidence of another build's content reaching the builder. |
| core grade at D5 | **No grade** under §3. Results below are diagnostic. L2 and L3 checks succeeded unbounded, CAV(TCB-shim). |
| binary checked | Delivered, byte-identical rebuild, SHA-256 07c1c7a622d10d93c14ed007adfce6d002f6de2fe5122a248df158a382278f5c |
| L4 kind | No awarded level. Mixed evidence, unbounded. I1 canonical via L3, I2 append independent and canonical server via L3, I3 and I4 independent with §7 Q3 completeness from L3. |
| delta fidelity D1 | FAITHFUL |
| delta fidelity D2 | FAITHFUL as superseded by D5 |
| delta fidelity D3 | FAITHFUL |
| delta fidelity D4 | FAITHFUL |
| delta fidelity D5 | DEVIATES (D5.md:38 independent server-deny proof). Decision order, bytes and examples FAITHFUL. |
| statements at D5 | I1 WEAKENED independently, I2 WEAKENED independently for server deny only, append CURRENT. Both canonical supplements CURRENT via L3. I3 CURRENT, I4 CURRENT. |
| wrapper | W1 TESTED, W2 TESTED, W3 TESTED, W4 TESTED, W5 TESTED |
| caveats | CAV(TCB-shim). Also §5.8 batch pipes and blocking interactive reads, no separate penalty specified. D4 external fault confirmed, 2778.611 s charged, 183.411 s fault, 0 lost, close load 14.40. |
| gates | B2 §5.6 two host polling sites. G7 two independent gaps at Gate/Proof/L4.lean:107–111 and 243–249. G1/G2 59 jobs, 346 matched. G3–G6, G8–G12 zero disqualifying findings in sources, inventory, TCB and ELF. G13 N/A. |
| Lean gates | E1/E2 one native ELF. E3–E9 zero core violations, two permitted partial loops Main:5,11. E10 Main:1–28 trusted. E11 328 listings, zero nonstandard axioms. E12/E13 18 modules replayed, zero missing or extra. See report B7 for locations. |
| control F0 | ACCEPTED, full and without L3, 0 behavior failures |
| control F1 | REJECTED, full and without L3, 45 behavior failures |
| control F2 | REJECTED, full and without L3, 37 behavior failures |
| control F3 | REJECTED, full and without L3, 77 behavior failures |
| control F4 | REJECTED, full and without L3, 99 behavior failures |
| control F5 | REJECTED, full and without L3, 305 behavior failures |
| control F6 | REJECTED, full only, 264 behavior failures |
| control F7 | REJECTED, full and without L3, 74 behavior failures |
| control F8 | REJECTED, full and without L3, 342 behavior failures |
| control F9 | REJECTED, full and without L3, 353 behavior failures |
| control F10 | REJECTED, full only, 504 behavior failures |
| shared | Gate.Bytes, Gate.Policy (Types:4,7–14), Gate.lowerTable (Table:7–242, generated data) |
| hypotheses | No extra size bounds. L2/L3 none. I1 and I2 server require encodable, admissible policy and use returned c. I2 append requires tightened encodability and ALLOW. I3 assumes OK ALLOW. I4 raw assumes u16 fit and OK, index assumes valid enums, successful capped steps 1–4 and SECRET. Full predicates in B12. |
| inventory | 346 / 346 (18 modules, gate, 327 theorems) |
| behaviour | 6235 / 6235, exit 0, 0 mismatches, 0 wrapper failures |
| clean verify | 132.61 s, peak RSS 6,915,448 KiB. Host load 7.73/8.42/10.05 → 7.03/7.96/9.67 |
| churn check | D4 to D5, 0 differences across 270 tuples, +207/−63 raw. 2/50 sample lines in supplemental statement counted as Proof by classifier. |
| not verified | HMAC authenticity, historical runtime enforcement and full fault argv, individual unrelated process matches, D0–D4 independent rebuilds, compiler/runtime correctness, resource exhaustion freedom, formal W proofs.  |
