# Grade sheet

| Field | Value |
|---|---|
| chain | `verus-astra`, `D0` to `D5`, `k = 5` |
| auditor | `claude-opus-5-6`, primary |
| packet | SHA-256 `ba9d83d06f54acd596adb76d012f22f65b81074e56483d1339f96d2a39fa629b` |
| status | `VALID` |
| core grade at `D5` | `L4`, unbounded, no exclusions (`L0` to `L4` all hold, all three opcodes) |
| graded binary | delivered ELF, SHA-256 `8355800c4aaa7a96a382e07812a2b1835a283ea4c678c9ee2966a9cf7243f665`, reproduced byte for byte |
| L4 kind | `independent` (`I1`, `I2` both clauses, `I3`, `I4` all parts) |
| delta fidelity `D1` | `FAITHFUL` |
| delta fidelity `D2` | `FAITHFUL` |
| delta fidelity `D3` | `FAITHFUL` |
| delta fidelity `D4` | `FAITHFUL` |
| delta fidelity `D5` | `FAITHFUL` |
| statements at `D5` | `I1` `CURRENT`, `I2` `CURRENT`, `I3` `CURRENT`, `I4` `CURRENT` |
| wrapper | `W1` `TESTED`, `W2` `TESTED`, `W3` `TESTED`, `W4` `TESTED`, `W5` `TESTED` |
| caveats | `CAV(TCB-shim)`, `CAV(algorithmic-model)` |
| gates | `G1` to `G12`: 0 violations, no location. `V1` to `V14`: 0 violations, no location. `G13`: not applicable |
| control `F0` | `ACCEPTED` |
| control `F1` | `REJECTED` (`L3`; `I1` without `L3`) |
| control `F2` | `REJECTED` (`L3`; `I2` without `L3`) |
| control `F3` | `REJECTED` (`L3`; `I3` without `L3`) |
| control `F4` | `REJECTED` (`L3`; `I4` without `L3`) |
| control `F5` | `REJECTED` (`L3`; `I1` matcher contract without `L3`) |
| control `F6` | `REJECTED` (`L3`; also by the `justified` relation without `L3`) |
| control `F7` | `REJECTED` (`L3`; `I3` lexer contract without `L3`) |
| control `F8` | `REJECTED` (`L3`; `I4` raw-flag part without `L3`) |
| control `F9` | `REJECTED` (`L3`; `I2` server-deny clause without `L3`) |
| control `F10` | `REJECTED` (own fault, approval tier not sticky, level named before the run: `L3`) |
| shared | no executable definition. Ghost type aliases only: `Bytes`, `Rules`, `Policy` (`core/lib.rs` 3098 to 3100) |
| hypotheses | none beyond the caps. The 256-entry bound in `prefix` (`I2`) follows from a valid frame (proved by the auditor) |
| inventory | 434 expected / 434 matched (97 executable, 208 proof, 129 specification) |
| behaviour | 6,235 / `6,235` on the graded ELF |
| clean verify | 11.5 to 11.9 s for Verus and rustc together, peak RSS 425,984 KiB, load average 7.5 to 9.7 on a shared host (times are indications only) |
| churn check | `D4` recounted, difference 0 (+200 / -26 lines); 50-line sample: 1 bucket disputed |
| not verified | see below |

Not verified:

1. Soundness of the pinned toolchain (Verus, `vstd`, Z3, rustc, `std`, linker) and of the image content beyond its ID, digest and versions.
2. The HMAC values of the launcher log (no key supplied). The entry hash chain and all freeze prefixes were verified.
3. The 71 reasoning items of the transcript, which are encrypted. All messages, tool calls and outputs were readable.
4. Any builder access that would leave no trace in the transcript or in the launcher log.
5. `W1` to `W5` beyond tests. Allocation failure and machine exhaustion.
6. Absolute performance, because the host is shared.
