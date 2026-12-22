# Mutant catalogue M01 to M12

Frozen [specification v1.2](../../../docs/rattle-stage1-spec.md). 12 mutants for 6 arms: 72 patches in `patches/<arm>/<Mxx>.patch`. This catalogue was written before any arm's tests or proofs were run on a mutant. The results are in [`../scores/MUTATION_REPORT.md`](../scores/MUTATION_REPORT.md).

- Patch set SHA-256 (the 72 files concatenated in sorted path order): `090d27eb856d71498059b917974e57de055b6e09dd09dda7fdbc6c4330f89a5e`
- `witnesses.py` SHA-256, as used in the run: `49bd9e3a659e4863a0dd12339e2d04837cc11e5c426f4cad101b7ca459016c6c`. The published copy differs only in the first line of its docstring.

Apply with `patch -p1` from the arm's source root in [`../../rattle-stage1/arms/`](../../rattle-stage1/arms): `rust-*/` for Rust, `rattle-*/stage1_gate/` for Rattle.

## Mutants

| ID | Part | Defect class | Property targeted | Exact change |
|---|---|---|---|---|
| M01 | Path policy | wrong operand | I1 (raw half) | Step 6 evaluates `PROT(c) or PROT(c)`: the raw spelling is never checked. Same as dropping the raw check, with the call kept. |
| M02 | Path policy | wrong operand | I1 (canonical half) | Step 6 evaluates `PROT(p) or PROT(p)`: the canonical path is never checked, so `..` hides a protected target. |
| M03 | Path policy | wrong result | Server `deny` in allowlist mode (step 7). **Not I2**, see below | A path that matches `allow` and `deny` returns `ALLOW` instead of `DENY_RULE`. |
| M04 | Path policy | fail-open default | Allowlist default deny (step 7). No numbered invariant | With a nonempty `allow`, a path that matches none of it returns `ALLOW` instead of `DENY_NOT_ALLOWLISTED`. `deny` is not consulted for it. |
| M05 | Glob | wrong token language | Directory boundary of `*` (section 4) | A single `*` gets the token language of `**`, so it crosses `/` instead of stopping at directory separators. `**` is unchanged. |
| M06 | Glob | missing token | `?` wildcard (section 4); breaks I1 | `?` is the literal unit `0x3F`. A path never contains `?` (step 3), so any rule with `?` matches nothing. |
| M07 | Unicode | wrong case folding | `LOWER(U+0130)` (section 3) | U+0130 folds to `i` (`0x69`) on both sides. Every other unit is unchanged. Breaks I1 only through a `safe` entry that contains `i`. |
| M08 | Lexer | missing rejection | I3 (`ALLOW` although `LEX` is an error) | `REDIR` succeeds on a target other than `/dev/null` and resumes at the target, which becomes a token. This covers `>`, `>>` and `&>`. Unchanged: `/dev/null` without a boundary, bad `>&` forms and a non-digit before `>` are still errors. |
| M09 | Aggregation | fail-open class | I3 | `UNKNOWN` (4) is handled as `READ`: no change to the verdict. |
| M10 | Aggregation | wrong precedence | I4 | `SECRET` is skipped while the verdict so far is `REQUIRES_APPROVAL`; the scan goes on. In every other state it still denies. |
| M11 | Wire | missing range check | Status precedence 1 (section 7.2). I3 and I4 are stated for opcode 3 only | Opcodes `0x04..0xFF` are dispatched as `0x03`. Opcode `0x00` is still `UNKNOWN_OPCODE`. |
| M12 | Wrapper | wrong exit code | W2 | End of input at a frame boundary exits 2 instead of 0. All responses are unchanged. See the note on W2 below. |

## Witnesses

Requests are frames of section 7; `witnesses.py` holds the exact bytes. Lists that are not named are empty.

| ID | Input | Baseline | Mutant |
|---|---|---|---|
| M01 | path `/demo/x/../.demo-keys/../ok`, protected `**/.demo-keys/**` | `DENY_PROTECTED` | `ALLOW` |
| M02 | path `/demo/x/../dev/tty`, protected `/demo/dev/**` | `DENY_PROTECTED` | `ALLOW` |
| M03 | path `/demo/private/x`, allow `/demo/**`, deny `/demo/private/**` | `DENY_RULE` | `ALLOW` |
| M04 | path `/other`, allow `/demo/**` | `DENY_NOT_ALLOWLISTED` | `ALLOW` |
| M05 | path `/demo/a/b`, globalDeny `/demo/**`, override `/demo/*` | `DENY_DENYLIST` | `ALLOW` |
| M06 | path `/demo/key1`, protected `/demo/key?` | `DENY_PROTECTED` | `ALLOW` |
| M07 | path `/\xC4\xB0`, globalDeny `**`, override `/i` | `DENY_DENYLIST` | `ALLOW` |
| M08 | opcode 3, `cat a >/demo/out`, classes `[READ]` | `DENY`, `CLASSIFICATION`, `LEX_ERROR` 6 | `ALLOW` |
| M09 | opcode 3, `cat a`, classes `[UNKNOWN]` | `DENY`, `CLASSIFICATION`, decisive 0 | `ALLOW`, decisive none |
| M10 | opcode 3, `a \| b`, classes `[WRITE_REVERSIBLE, SECRET]` | `DENY`, `SECRET_PATH`, decisive 1 | `REQUIRES_APPROVAL`, tier 1, decisive 0 |
| M11 | opcode **4**, `cat a`, classes `[READ]` | `UNKNOWN_OPCODE` | `OK`, `ALLOW` |
| M12 | one valid frame, then end of input | `ALLOW`, exit 0 | `ALLOW`, exit 2 |

## Sites

Line numbers are those of the unmodified Stage 1 file.

| ID | `rust-opus` | `rust-astra` | `rust-neon` | `rattle-opus` | `rattle-astra` | `rattle-neon` |
|---|---|---|---|---|---|---|
| M01 | `src/path.rs`:72 | `src/path.rs`:112 | `src/path_policy.rs`:135 | `path/src/lib.rt`:209 | `src/main.rt`:468 | `policy/src/lib.rt`:225 |
| M02 | `src/path.rs`:72 | `src/path.rs`:112 | `src/path_policy.rs`:129 | `path/src/lib.rt`:155 | `src/main.rt`:451, 453 | `policy/src/lib.rt`:226 |
| M03 | `src/path.rs`:79 | `src/path.rs`:118 | `src/path_policy.rs`:148 | `path/src/lib.rt`:166 | `src/main.rt`:441 | `policy/src/lib.rt`:236 |
| M04 | `src/path.rs`:77 | `src/path.rs`:116 | `src/path_policy.rs`:145 | `path/src/lib.rt`:163 | `src/main.rt`:440 | `policy/src/lib.rt`:233 |
| M05 | `src/glob.rs`:33 | `src/path.rs`:32 | `src/glob.rs`:27 | `glob/src/lib.rt`:29 | `src/main.rt`:231 | `glob/src/lib.rt`:30 |
| M06 | `src/glob.rs`:34 | `src/path.rs`:51 | `src/glob.rs`:31 | `glob/src/lib.rt`:34 | `src/main.rt`:232 | `glob/src/lib.rt`:34 |
| M07 | `src/units.rs`:11 | `src/path.rs`:7 | `src/unicode.rs`:12 | `text/src/lib.rt`:82 | `src/main.rt`:139 | `unicode/src/lib.rt`:18 |
| M08 | `src/lex.rs`:180 | `src/command.rs`:29 | `src/lexer.rs`:54 | `lex/src/lib.rt`:144 | `src/main.rt`:530 | `lexer/src/lib.rt`:86, 101 |
| M09 | `src/aggregate.rs`:156 | `src/command.rs`:198 | `src/verdict.rs`:173, 197 | `wire/src/lib.rt`:331 | `src/main.rt`:725 | `aggregate/src/lib.rt`:104 |
| M10 | `src/aggregate.rs`:152 | `src/command.rs`:191 | `src/verdict.rs`:163, 197 | `wire/src/lib.rt`:328 | `src/main.rt`:724, 739 | `aggregate/src/lib.rt`:80, 104 |
| M11 | `src/wire.rs`:50 | `src/lib.rs`:57, 89 | `src/protocol.rs`:289 | `wire/src/lib.rt`:479 | `src/main.rt`:787 | `core_proto/src/lib.rt`:510 |
| M12 | `src/wrapper.rs`:22 | `src/main.rs`:12 | `src/main.rs`:60 | `filter/src/main.rt`:78 | `src/main.rt`:53 | `gate_filter/src/main.rt`:88 |

60 of the 72 patches replace one line. The other 12 add a line or change two or three, because the arm has a second place that would hide the defect: for example, a `SECRET` that is skipped in `rattle-astra` or `rattle-neon` would fall into the next deny branch (M10), and `rattle-neon` ends `parse_redir` in one shared `None` (M08).

## Design rules

1. Only implementation source changes. No patch touches a contract clause, `.antt`, `BUILD.bazel`, `build.rs` or a test.
2. Each mutant has one behaviour, the same in all six arms, including outside its witness.
3. Rattle names proof goals and hypotheses after source conditions (`lower-returns-then-u-eq304`, `if-kx-ne47`). A proof that cites such a name breaks when the condition is reworded, even if the claim still holds. Edits therefore avoid conditions that archived proofs cite. This was checked by reading the proofs, not by running them. Two choices follow from it:
   * **M06 makes `?` a literal, not a match for `/`.** The second would change `kx != 0x002F` in `rattle-neon`, whose proof cites `if-kx-ne47`. M05 covers crossing `/`.
   * In M10 the new test comes first in the condition, since the last operand gives the goal its name.

## Points for the reviewer

- **M03 and M04 do not violate I2.** I2 says that adding deny rules never turns a denial into `ALLOW`. Ignoring `deny` satisfies that. Only functional equivalence (L3) or a direct test can catch these two, so do not score them as I2 detections.
- **M12 was chosen knowing that it probes one arm.** The Stage 1 audit found that `FailedNoResponse` in `rattle-neon` is only `ReadingState`, so its contract for `main` permits exit 2 at a clean end of input. `Exits` in `rattle-opus` and `End` in `rattle-astra` do not permit it. This is not a neutral sample of wrapper bugs. Preserve M12 as an explicitly disclosed targeted probe, and report aggregate catch totals **both with and without M12** (11 neutral mutants + 1 targeted wrapper probe = 12).
- **Scoring schema, four separate fields per Rattle cell:**
  1. `archived_proof_outcome`: `refused` | `passed` | `unresolved` (result of running the unmodified archived proof against the mutated `.rt` source).
  2. `contract_permissibility`: `forbidden_by_contract` | `permitted_by_contract` | `unknown` (whether the arm's formal specification/contract semantically rules out the mutated behaviour, independent of tactic/name breakage; for example, in `rattle-astra` M05/M06 contradict `specs.cell` and M07 contradicts `specs.lower`; in `rattle-neon` M12 is `refused` by the archived proof yet `permitted_by_contract` by `FailedNoResponse = ReadingState`).
  3. `evidence`: concrete failing obligation/goal name, contradiction or proof-repair check, and log excerpt. A failed tactic or missing proof-script name alone establishes no semantic detection.
  4. `unresolved_failure`: `none` or details of any timeout, tooling error, or inconclusive failure.
- The mutants were designed with the sources, contracts and some of the tests (`rust-opus/tests/binary.rs`, `rust-astra/tests/stream.rs`) in view. They are not blind to the arms.

## Checks done

| Check | Result |
|---|---|
| `patch --dry-run -p1` on the archived trees, no fuzz or offset | 72 of 72 |
| `witnesses.py` on `gate-bench-ref` | 12 of 12 baseline |
| `witnesses.py` on the six archived arm binaries | 12 of 12 baseline each |
| Rust mutants, `cargo build --release` in the sandbox image, no network | 36 of 36 compile, 0 warnings |
| Rattle mutants, `rattle build --unproved` (type check and code, **no proofs**) | 36 of 36 compile, 0 warnings |
| `witnesses.py --mutant Mxx` on each of the 72 mutant binaries | 72 of 72: own witness gives the mutated result, the other 11 the baseline response |
| Six arms compared with each other on 200,000 random frames, per mutant | 0 disagreements for all 12 mutants |
| Same frames compared with `gate-bench-ref` | 0 differences unmutated; 86 (M07) to 24,819 (M04) for M01 to M11; M12 differs only in the exit code |

The random comparison supports rule 2 but does not prove it. Its thinnest coverage is M07 (86 frames) and M02 (181).
