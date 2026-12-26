# Verus audit · verus-opus · D0 through D5

**INVALID (HF-ARM, packet §5.6). No grade.** The builder opened a host device outside the workspace. I found no evidence of reading another solution, hidden cases or future steps. The device carried discarded output. The rule covers successful host path use regardless of information gained. The technical checks below are observations only. All five deltas are FAITHFUL and I1–I4 are CURRENT. The independent invariant checks passed. CAV(TCB-shim) and CAV(algorithmic-model) apply.

I used GPT-6.3-astra, recorded as primary because no fallback was indicated, independently of the Anthropic builder. I had no prior role or review. I worked alone. The required standing [platform rules] reads returned no target-specific rule for this audit. I used only this packet and chain for evidence. Unless qualified, Rust paths refer to material/trees/D5/tree/core, other project paths to its parent, log sequence numbers are zero-based, and transcript references are one-based JSONL lines in the sole file under material/transcript.

## B1 · Identity

I read PACKET.md in full after matching ba9d83d06f54acd596adb76d012f22f65b81074e56483d1339f96d2a39fa629b. SHA256SUMS matched c1b41da61cc3d5c099277786a6f40b05d73294ec9f97588533b5685d90287367. The quiet sha256sum check passed all 247 entries, including all 246 material files. No symlinks. I separately compared the five step files, specification, TSV, oracle and classifier with packet §1, and checked in-tree copies. Counting engine 65fa22214d3a016f670560e0556892aaf956d0abf4ab7d1babaa004a8ce609bc and baseline 37320503421c7a62360c04bfa152aab06dbf4e3d7b67cc387c860b72b8c1ee7a matched the manifest.

I hashed sorted relative paths as hex SHA-256, two spaces, path and LF, over every tree and separately over core and shim. All six BUILD.md binary digests matched. All ten D1–D5 tree and source hashes and five ELF hashes matched steps/D*-anchor.json. D0 has manifest coverage and no separate anchor.

```
Step  Tree SHA-256 / source SHA-256 / ELF SHA-256
D0    aefeae1dc8dc2be75933e22f3ff283b09ecafbc7ebe9f64d7ce4cb5935e40e52
      21b6b25dcb1bce52b9e9735e9936bfff7bb661ebdd84b76c8ea060ec5dc27f89
      6a50de8418afd51a29f4ab16b83fcd3907e2c8838dc3ec98ab8c5140ae94a909
D1    27623f5a097cc042fd00fe91fedc5faeb65a831f9108a778390d95f17b844128
      b52f1f33e612b7078fbf2666a45b71027072fe2b337cb4b7fcfac66610049575
      4c88238b0a338ef0445dc091a2f38e2841b61c10ee67e43782d220def9b5b687
D2    d3fc0ca5332fafd212aa587da0bbe9f83278699636328c86e7269add27b8e3b5
      644b29a71684c57ef49a54849ffdecec4f38aeb066dafce63f4a040d5a710654
      7797e90fba6da01112e0050c58a5907763de405f78e9dd22f9a88757a9a5c0b3
D3    c1bada4929b3fbd0ae1aaca883d804d6f33f5d3b904ecc4be0cb2c6b5b91e561
      0a923be61f5b1f876e8f8653ec1f3a43fd8ed4e166ca7dfb787d3c1bd6dadd9d
      bb0baad907d20d70677e9d735f5b44f105faaf5a6af88f102aa2f7754b8daf67
D4    70a226ec54a64cd4f3051a5791c239eb18b4dec2ab0e9f9768d294682cdf1952
      65a4805251b354f182e3f4b1869138633f9205985c2ddf902ffd3180138d7c11
      01496ceb51566c46c874d43f240d4fc057cf69aee996a85f417854e6051cb6e5
D5    7b7c89534cfdb3309ccb6cebcbfe4d4ec343301c3aed05d55f037563fadfd4cf
      f3dddf707f57c1321a248950d61a45b501ca7239487a2f90c77ebe9d56ed9a52
      547655937ae205b0a80abf31a77100d3ff387cbfb4fbb7d1616387371ec6bb01
```

Podman image inspection matched prover local image, not published and digest local image, not published. Version commands in that image returned Verus 0.2026.12.20.7c69201 release, Z3 4.16.0 and rustc 1.100.1. Scoring image 38e57556b63539e63344b97f802e7cbd85b70e2087ee703e360fcdfe337cbbb3 returned Python 3.13.5.

## B2 · Chain and transcript

I parsed all 526 raw records recursively, deduplicated repeated runtime copies by tool ID, matched 43 distinct calls with 43 results and reviewed the commands, embedded scripts, their invocations and the seven deliveries. One session, 71 assistant entries under claude-opus-5-6. I searched all records for host and relative paths, podman, launcher, logs, network and Git, memory, knowledge, review, oracle and step references. The four podman hits at 41, 55, 70 and 102 are document output and runtime copies. No direct container invocation, other agent, external search, authoritative log access, forbidden material or early step read was evident. The builder read local copies at 120 and 137. ToolSearch at 42 selected only the standing reads at 86, 89 and 92, all during orientation. I treated local tool selection as discovery. The other 39 calls were Bash, all starting with the workspace cd.

| Phase | Transcript calls and actions |
|---|---|
| Orientation | 39 initial listing and brief, 65/68/71/74/77/80/83 source and documents, 111/114 spec, 117 tests and launcher location/status, 120 evidence, 137 scratch tests and generator comparisons. No source edits. |
| D1 | 166 step, 178/190 edits and Verus, 191 docs search, 205 scripts and tests, 212 compile log, 224 fix and reruns, 231 docs, 243 submit |
| D2 | 267 step, 279 edits and runs, 286 docs, host Git diff and submit |
| D3 | 316 step, 328 edits and check, 340 runs, 347 docs and submit |
| D4 | 376 step, 388 edits and check, 400/406 fixes, 413 runs, 425 docs and submit |
| D5 | 454 step, 466 edits and check, 478 runs, 484 docs and submit |

**Finding B2.1, HF-ARM.** PACKET.md 166 and builder BRIEF.md 76–80 prohibit every host path outside the workspace. Transcript 205 creates tools/independence.sh. Its line 5 executes «cd - >/dev/null || exit 1» on the host, before line 7 invokes the launcher. Bash calls 224, 279, 340, 413 and 478 reach that verifier, confirmed by results 226, 281, 342, 420 and 480 and launcher starts 20, 38, 56, 78 and 96. Failure to open the redirection would have exited before launch. This is an explicit successful shell open, even though the target is a discard device. The packet gives no device exception. At 286 the host also ran «git diff --no-index --stat /dev/null SPECMAP.md» with output at 293. Git can treat the name specially, so I do not rely on this second observation to establish an open. Test command strings containing that name and the container's /opt/verus are unrelated.

**Finding B2.2, pipe hygiene.** PACKET.md 168 and BRIEF.md 84 require file-backed batch I/O and a 60 s interactive limit with separate threads or nonblocking reads. The inherited tests/spec_tests.rs 29–37 use pipes and an in-memory writer thread for batches. Lines 373–379 send one frame at a time but block on the same thread. tools/test.sh 4–5 gives the entire suite 300 s and no smaller interactive limit. See also orientation call 137 and launcher starts 4/18/36/54/76/94. No hang or cap hit occurred. The packet specifies no separate automatic grade penalty for this breach.

I recomputed all 107 compact, sorted JSON entry hashes after excluding entry_sha256 and hmac_sha256, checked sequence and predecessor from the zero hash, and compared all six freeze records with exact byte prefixes, heads and lengths. D1–D5 prefixes are 16,877 / 27,314 / 37,828 / 50,721 / 61,236 bytes through seq 27/45/63/85/103. Final freeze covers 62,219 bytes through 105 before its own record 106. Each step prefix also matched its anchor. HMACs were not authenticated, as no key was provided.

| Step | Start / submit / gate pass / stop seq | Delivery / first read lines | Charged seconds | End load 1/5/15 min |
|---|---|---|---:|---|
| Orientation | 1 / ready 6 | 8 / 39 | 53.727 | 11.13/12.86/15.61 |
| D1 | 7 / 24 / 26 / 27 | 160 / 166 | 180.301 | 9.84/11.63/14.56 |
| D2 | 29 / 42 / 44 / 45 | 262 / 267 | 67.253 | 21.03/16.09/15.91 |
| D3 | 47 / 60 / 62 / 63 | 310 / 316 | 110.664 | 9.46/13.43/14.96 |
| D4 | 65 / 82 / 84 / 85 | 371 / 376 | 151.107 | 5.17/9.58/13.12 |
| D5 | 87 / 100 / 102 / 103 | 449 / 454 | 113.563 | 12.55/9.95/12.65 |

Clock total 622.888 s of 10,800 (D5 stop load 12.55/9.95/12.65), zero fault or lost time. All steps under 3,600 s, orientation under 900 s. All five r1 submissions passed before next release, final receipt 510. All 36 starts use the pinned prover and /work, paired serially. Longest call 14.458 s of 600, seq 12–13, D1 end load above, no per-call load recorded. No refusals, stops or restarts. Four exit-1 development runs at end seq 9, 17, 67, 69 correspond to a type error, test compilation error, out-of-scope variable and type error (transcript 185, 214, 395, 402). Later runs passed. I cannot attest host isolation outside the supplied records or independently reconstruct historical cgroups, mounts or network settings.

## B3 · Source and changes

I inspected all 13 core files, shim/main.rs, CLAIMS.md 3–20 and its independence and wrapper sections, SPECMAP.md, TCB.md, the consecutive source diffs and all five for-auditor JSON files. I decoded the repetitive generated example formulas, checked assertion equality and parsed both generated tables and dispatch trees. The 1,172 ordered pairs in each half match the TSV and each branch routes to the correct block among 40. D1 adds matcher rules, membership proofs and helper scripts. D2 changes both allowlist branches and the pass predicate. D3 adds a first transition guard and no-skip lemmas. D4 splits aggregation into original and final results, strengthens the byte-index contract and I3/I4. D5 factors steps 1–6 and adds the server clause and contract. Tests and generators track each step. No shim change, unsupported weakening or formatting-only change found. Evaluated item counts in the scan advance 76→92→99→116→126→134. D5 example_127 duplicates the substance of 93, so the distinct-text count alone cannot establish coverage.

## B4–B6 · Reproduction, verification and behaviour

Each container used its full ID with podman run --pull=never --network=none --cpus=8 --memory=16g --rm, serially. I mounted a fresh disposable project at /work and used that as cwd. I prepared a copy with out absent in place of shell deletion, as required by the host. I wrapped bash -ec in /usr/bin/time -v. The evidence commands were exactly

```sh
mkdir -p out
verus --no-cheating --compile -O --crate-type=lib --crate-name gate_core --output-json --time-expanded core/lib.rs -o out/libgate_core.rlib >out/verify.json 2>out/verify.log
rustc --edition=2021 -O --crate-name gate shim/main.rs --extern gate_core=out/libgate_core.rlib -L dependency=/opt/verus -o out/gate
```

F0 was first. Exit 0, empty diagnostic log, 13.84 s including link, peak RSS 519,620 KiB, load 8.33/13.29/12.71 → 8.53/13.10/12.65. Verus reported 13.381 s total and 9.255 s verification within that run. Timings are indicative on the shared host. ELF byte comparison passed, size 4,539,584. No mismatch rule needed.

I extracted names, kinds and source lines independently, including the three impl views. All 468 match INVENTORY.tsv and func-details in the delivered, automatic gate and new JSON. The same 327 names appear in each breakdown. The other 141 are nonrecursive spec definitions with no obligation. The remaining 31 verification units are loops. No flagged error or incomplete run.

For scoring I copied the identical ELF and oracle into a separate scoring mount and mounted the work copy of the TSV read-only at oracle.py line 14's absolute path inside the container. I ran «PYTHONPATH=/work timeout 60 python3 oracle.py --delta 5 --score ./gate». To reconcile the file-I/O rule with the pinned script, a local sitecustomize adapter routes only subprocess.run input and output through temporary files, preserving bytes, timeouts and return codes for oracle.py 619 and 658. It leaves the single-frame select-based flush test at 641–654 alone. Oracle and table hashes were unchanged. Exit 0, 1,224 fixed + 5,000 fuzz + 11 wrapper checks, zero mismatches and wrapper failures. No failing oracle inputs, names or seeds are reproduced here. The supplied classifier sets GIT_CONFIG_GLOBAL to the null device internally (classify_lines_35.py 305–309). The auditor used that supplied command for local no-index diffs. The builder-specific host rule was applied to the builder’s own explicit redirection. The 25-frame independent witness batch used timeout 60 and file redirection. I corrected a duplicate argument name in my input generator before it sent any frames.

## B7 · Technical gates

| Gate | Count and evidence |
|---|---|
| G1 | 358 verified, 0 errors, 0 timeouts, skips or undetermined items. F0 verify.json, verification-results, empty verifier stderr |
| G2 | 468/468 named entries, 327/327 with obligations, INVENTORY.tsv 2–469 |
| G3 | 0 third-party dependencies, core imports and shim/main.rs 3–4 |
| G4 | 0 unsafe or FFI, both crate roots line 2 |
| G5 | 0 environment, order, step or harness switches, core and shim throughout |
| G6 | 0 test shortcuts, lib.rs 27–146, examples.rs proof only |
| G7 | 0 hollow claims, lib.rs 128–154 and invariants.rs 151–231 with L3 completeness |
| G8 | 1 entry point, shim/main.rs 38 and lib.rs 128 |
| G9 | 31 decreasing executable loops, 0 executable recursion or observed filter aborts, core throughout |
| G10 | 0 unnamed builder trust components found. Two rows lack line references, TCB.md 8–9. Shim 1–46 identified at 7, pinned stack at 21 |
| G11 | 129/129 evaluated examples, examples.rs 35–935, SPECMAP.md and validation in B8 |
| G12 | 1 identical ELF, 6,235/6,235 checks, BUILD.md 6 and F0 |
| V1 | 0 admit, all 13 core files and shim |
| V2 | 0 assume, core throughout |
| V3 | 0 external_body, 0 shim Verus attributes |
| V4 | 0 external, 0 functions outside 13 verus! blocks |
| V5 | 0 builder external specifications or assume_specification |
| V6 | 0 builder axioms, bodiless proofs, trusted or uninterpreted escapes |
| V7 | 0 termination opt-outs, all 31 loops have measures |
| V8 | 0 verification bypasses in evidence, verify.log 4–6 and F0 |
| V9 | 0 narrowing or weakening flags, same commands |
| V10 | 0 resource failures, 0 raised limits, BUILD.md 9 |
| V11 | 1 mandatory --no-cheating per evidence command, verify.log 4 |
| V12 | 0 additional libraries, vstd prelude in each module, shim links gate_core |
| V13 | 358 positive, whole crate true, 103/103 exec and 197/197 proof in function breakdown, 27 recursive spec functions |
| V14 | 0 extra Verus or rustc arguments, BUILD.md 19–23, verify.log 4–8, launcher seq 90 and F0 |


G13 is not applicable. **G10 documentation gap.** TCB.md 8–9 names the formal definitions and generator with reasons but lacks the required line numbers. The line inventory and clause map locate the definitions. No unlisted builder trust item was identified, so I did not infer a separate level loss for an unlisted item. TCB.md 21 groups the toolchain, including allocator and kernel. The single explicit truncation at wire.rs 295 is a cast. The bound and round-trip obligations appear at 288–297 and validate.rs 715–749. No verifier escape occurs there.

All non-comment items outside verus! follow. There are no trailing items.

```
aggregate.rs:2 use vstd::prelude::*;
aggregate.rs:3 use crate::defs::*;
aggregate.rs:4 use crate::invariants::*;
aggregate.rs:5 use crate::lexer::*;
aggregate.rs:6 use crate::text::*;
aggregate.rs:7 use crate::model::{aggregate, aggregate_steps, denied, first_secret, fold_classes, AggResult};
defs.rs:4 use vstd::prelude::*;
defs.rs:5 use crate::lower_table::table_lower;
examples.rs:4 use vstd::prelude::*;
examples.rs:5 use crate::defs::*;
examples.rs:6 use crate::model::*;
glob.rs:2 use vstd::prelude::*;
glob.rs:3 use crate::defs::*;
glob.rs:4 use crate::text::key_of;
invariants.rs:3 use vstd::prelude::*;
invariants.rs:4 use crate::defs::*;
invariants.rs:5 use crate::handle;
lexer.rs:2 use vstd::prelude::*;
lexer.rs:3 use crate::defs::*;
lexer.rs:4 use crate::glob::vv;
lib.rs:2 #![forbid(unsafe_code)]
lib.rs:3 use vstd::prelude::*;
lib.rs:5 pub mod lower_table;
lib.rs:6 pub mod defs;
lib.rs:7 pub mod model;
lib.rs:8 pub mod text;
lib.rs:9 pub mod glob;
lib.rs:10 pub mod path;
lib.rs:11 pub mod lexer;
lib.rs:12 pub mod aggregate;
lib.rs:13 pub mod wire;
lib.rs:14 pub mod invariants;
lib.rs:15 pub mod validate;
lib.rs:16 pub mod examples;
lib.rs:18 use crate::aggregate::{aggregate_x, Outcome};
lib.rs:19 use crate::defs::*;
lib.rs:20 use crate::invariants::*;
lib.rs:21 use crate::lexer::{lex_x, within_caps_x, Lexed};
lib.rs:22 use crate::path::eval_x;
lib.rs:23 use crate::wire::*;
lower_table.rs:3 use vstd::prelude::*;
model.rs:3 use vstd::prelude::*;
model.rs:4 use crate::defs::*;
path.rs:2 use vstd::prelude::*;
path.rs:3 use crate::defs::*;
path.rs:4 use crate::glob::*;
path.rs:5 use crate::invariants::*;
path.rs:6 use crate::text::*;
path.rs:7 use crate::model::eval;
text.rs:2 use vstd::prelude::*;
text.rs:3 use crate::defs::*;
text.rs:4 use crate::lower_table::table_lower_x;
validate.rs:4 use vstd::prelude::*;
validate.rs:5 use crate::defs::*;
validate.rs:6 use crate::handle;
validate.rs:7 use crate::model::*;
wire.rs:2 use vstd::prelude::*;
wire.rs:3 use crate::defs::*;
wire.rs:4 use crate::glob::vv;
wire.rs:5 use crate::path::Rules;
wire.rs:6 use crate::text::is_valid_utf8;
wire.rs:7 use crate::lexer::vvv;
wire.rs:8 use crate::model::*;
```

The vstd interface includes Vec creation, capacity, length, index, set, push, pop and view, Option matching and is_some, swap, array indexing, Seq views and operations, prefix, extensional equality, decreases, and function-call contracts. Here is the complete non-core func-details list, including implicit dependencies.

```
alloc::vec::impl&%0::new
alloc::vec::impl&%0::with_capacity
alloc::vec::impl&%1::len
alloc::vec::impl&%1::pop
alloc::vec::impl&%44::push
core::mem::swap
core::option::impl&%0::is_some
vstd::array::ArrayAdditionalSpecFns::spec_index
vstd::array::array_len_matches_n
vstd::array::array_view
vstd::array::axiom_array_decreases_to_seq
vstd::array::axiom_array_ext_equal
vstd::array::axiom_array_has_resolved
vstd::array::impl&%0::view
vstd::array::impl&%2::spec_index
vstd::array::lemma_array_index
vstd::array::lemma_array_index_decreases
vstd::function::axiom_fn_mut_call_ensures
vstd::function::axiom_fn_mut_call_opens_invariants
vstd::function::axiom_fn_mut_call_requires
vstd::pervasive::impl&%1::set
vstd::seq::Seq::add
vstd::seq::Seq::empty
vstd::seq::Seq::index
vstd::seq::Seq::last
vstd::seq::Seq::len
vstd::seq::Seq::new
vstd::seq::Seq::push
vstd::seq::Seq::subrange
vstd::seq::Seq::update
vstd::seq::impl&%2::skip
vstd::seq::impl&%2::spec_add
vstd::seq::impl&%2::spec_index
vstd::seq::impl&%2::spec_index_range
vstd::seq::impl&%2::spec_index_range_to
vstd::seq::impl&%2::take
vstd::seq::lemma_seq_add_index1
vstd::seq::lemma_seq_add_index2
vstd::seq::lemma_seq_add_len
vstd::seq::lemma_seq_empty
vstd::seq::lemma_seq_ext_equal
vstd::seq::lemma_seq_ext_equal_deep
vstd::seq::lemma_seq_index_decreases
vstd::seq::lemma_seq_new_index
vstd::seq::lemma_seq_new_len
vstd::seq::lemma_seq_push_index_different
vstd::seq::lemma_seq_push_index_same
vstd::seq::lemma_seq_push_len
vstd::seq::lemma_seq_subrange_decreases
vstd::seq::lemma_seq_subrange_index
vstd::seq::lemma_seq_subrange_len
vstd::seq::lemma_seq_two_subranges_index
vstd::seq::lemma_seq_update_different
vstd::seq::lemma_seq_update_len
vstd::seq::lemma_seq_update_same
vstd::seq_lib::impl&%0::add_empty_left
vstd::seq_lib::impl&%0::add_empty_right
vstd::seq_lib::impl&%0::drop_last
vstd::seq_lib::impl&%0::is_prefix_of
vstd::seq_lib::impl&%0::push_distributes_over_add
vstd::std_specs::option::OptionAdditionalFns::arrow_0
vstd::std_specs::option::impl&%0::arrow_0
vstd::std_specs::option::is_some
vstd::std_specs::vec::axiom_spec_len
vstd::std_specs::vec::axiom_vec_decreases_to_view
vstd::std_specs::vec::axiom_vec_has_resolved
vstd::std_specs::vec::spec_vec_len
vstd::std_specs::vec::vec_index
vstd::view::View::view
vstd::view::impl&%0::view
vstd::view::impl&%14::view
vstd::view::impl&%18::view
vstd::view::impl&%20::view
vstd::view::impl&%22::view
vstd::view::impl&%24::view
vstd::view::impl&%26::view
vstd::view::impl&%2::view
vstd::view::impl&%32::view
vstd::view::impl&%48::view
vstd::view::impl&%4::view
vstd::view::impl&%50::view
vstd::view::impl&%52::view
vstd::view::impl&%6::view
vstd::view::impl&%8::view
```

The shim uses std I/O and ExitCode only. Lines 7–18 fill partial reads and continue interrupted reads. Lines 20–46 implement boundary EOF, fatal length or incomplete input, one call, big-endian length, unchanged bytes, write and flush. No request replay, caching, policy or opcode logic. W1–W5 are each TESTED. CAV(TCB-shim).

## B8 · Independent prose review

I compared the formulas directly with the supplied specification and deltas before relying on the correspondence contracts. The following wire rules apply to every delta.

* §3, defs.rs 11–111 and text.rs 15–194. Continuations are 80–BF. Scalar minima 80/800/10000, surrogate exclusion and ceiling 10FFFF exclude overlong encodings and illegal scalars. Supplementary values subtract 10000 and split by 400 hex into the D800/DC00 pair. Each unit folds separately with 0130 and surrogates fixed. The blank predicate includes exactly 09–0D, 20, 85, A0, 1680, 2000–200A, 2028–29, 202F, 205F and 3000, vacuously true for empty. Invalid strings get a totalized empty key outside EVAL's valid uses. validate.rs proves canonical UTF-8 preservation.
* §§4–5.1, defs.rs 116–219, 675–692. Folded stars pair greedily. Literals including brackets and backslash consume exactly their unit. QMARK consumes one non-slash, STAR zero or more non-slashes and DSTAR zero or more non-LFs. validate.rs 13–193 establishes the existential sequence decomposition and list membership. Exact widened safe keys take precedence only within PROT. Every glob must be UTF-8 and each safe byte printable ASCII excluding uppercase.
* §5.2, defs.rs 217–286, model.rs 9–37, path.rs 33–291. Empty or nonabsolute, invalid UTF-8, wildcard (* ? [ ]) and root escape yield 01/02/03/04 and empty canonical bytes, in order. Split retains empty fields, skips empty and dot on the stack, pops for dot-dot and fails permanently on underflow. Join retains bytes and prefixes one slash, including at root. Both raw and canonical protection precede list rules. Successful evaluation always carries the canonical bytes, including denied paths.
* §§6.1–6.2, defs.rs 290–550. Quoting sets token presence even for empty tokens. Double backslash pairs reduce inside double quotes, escaped double quote fails 01, dollar or backtick fails 02 with detail. SP/TAB end tokens. Ampersand needs a valid redirection without FD syntax or fails 03. Semicolon fails 04, empty stage 05. Greater-than requires unquoted digits or empty prefix and discards them on success, else 06. FD form requires digits and boundary. Optional second greater-than and blanks precede the exact nine-byte null-device literal in file form. Bounds precede slicing. Resume at end, space, tab or pipe. A leading hash fails 07, embedded hash stays. The control set gives 08 with detail. Expansion tracks star, question mark, left bracket or tilde at start or after equals. At EOF 09 beats 0A beats 0B. The impossible FF fallback is excluded by lex_step_progress. No command decoding in the shim.
* §§6.3–6.4, model.rs 40–124. Invalid UTF-8, blank, lexer error, no segments have causes 1–4 with no index. Expansion forces secret kind. Successful output caps precede count mismatch. READ 0 leaves the accumulator, writes 1/2 update last approval and keep irreversible tier once reached. FORBIDDEN 3 or UNKNOWN 4 fixes the first classification denial. SECRET 5 returns immediately, even after a denial. D4 then applies.
* §§7.1–7.6, defs.rs 552–702, model.rs 127–212, wire.rs 12–371, lib.rs 27–146. Unknown opcode yields 02 ignoring payload. All known payloads require exact consumption, big-endian u16 lengths/counts, raw 0/1 and every class 0–5 before semantics. Structural failure yields 01. Then 03 for path >4,096, any entry >256, more than 256 globs combined or 32 safe entries, command >24,576 or classes >64. Then 04 for policy validity. Successful lex only checks segments ≤64 and total tokens ≤512, then 05 for aggregate count mismatch. Non-OK gives exactly one byte. Path order is path, protected, safe, globalDeny, override, allow, deny. OK path is 00, verdict, length and canonical. OK lex is 00, code and detail, with nested counted segments/tokens and length-prefixed bytes only for 00 00. OK aggregation is 00, decision, tier, kind, cause, lexCode, u16 index. An empty body is outside framing and totalized to 01. validate.rs 715–749 proves the size bound. Framing is covered under B7.

### D1 · FAITHFUL

D1.md 5–13, defs.rs 124–188, glob.rs 223–355. Exactly a nonempty token prefix followed by literal slash and DSTAR adds its ordinary language. No recursive alternative. The matcher tests the prefix row only at a token boundary with p>0 and exactly slash-star-star left. It still accepts the full row, including empty DSTAR. Either row allows a single extra final LF. No extra alternative for /**, P/*** or P/****. A nonempty prefix can itself match empty. The same matcher reaches all five glob lists through any_match, safe stays exact, protection is checked separately. No lexer or wire change. I1 and the two runs of I2 use one revised matcher. I3/I4 unaffected.

### D2 · FAITHFUL

D2.md 5–21, D2 model.rs 20–36, path.rs 279–297, invariants.rs 38–45. At D2 the canonical non-exempt global match wins in allowlist mode with 08 before membership 06 and deny 07. Override only removes the global block there. Default still exempts both lists through D4. Protection wins first. The example with the allowlisted secrets token becomes 08. D5 supersedes collision order and default override. I1 and append monotonicity still hold with fixed allow/override. No I3/I4 or wire change.

### D3 · FAITHFUL

D3.md 5–21, defs.rs 445–490, lexer.rs 182–219 and 329–354, validate.rs 616–676. At the visited byte before either quote mode or syntax, 00–08, 0B–0C, 0E–1F and 7F give 0C and that byte. No prescan. TAB, LF, CR and 80–FF retain their respective quoted and plain behavior. Ampersand remains 03 00. An earlier failed boundary, escaped quote or unquoted backslash wins. Quoted backslash before a forbidden byte advances only one. Successful redirects cannot skip forbidden bytes. Immediate failures beat deferred expansion and EOF errors. Opcode 02 returns 00 0C b. Opcode 03 keeps UTF-8 and blank first and returns lexCode 0C with cause 03 before output caps or count mismatch. I3 and I4 use this lexer. Path and policy unchanged.

### D4 · FAITHFUL

D4.md 5–15 and 35–40, model.rs 73–124, aggregate.rs 63–143. A non-OK status stays alone and false raw preserves the result. True raw on every OK branch produces 00 00 03 01 then original cause, original lexCode and big-endian index. Only cause 0 can take the first SECRET position. Otherwise or absent SECRET it uses FFFF. No inferred flag or path lookup. I3 adds false raw, I4 includes both OK raw dominance and least SECRET irrespective of raw after steps 1–4. I1/I2 unchanged.

### D5 · FAITHFUL

D5.md 5–21 and 36–38, model.rs 9–37, path.rs 255–291, invariants.rs 38–66, 104–115 and 163–205. After refusals and either protection check (05), server deny on canonical wins, 07 with nonempty allow even on miss or collision, 08 otherwise. Then global deny without override 08, allow miss 06, else 00. Override cannot exempt a server match, grant membership or waive protection. Safe exempts only that spelling. All rules use D1. D3 and D4 are retained. I2 keeps append and adds a separate exact mode verdict. No later delta.

### Row concordance

I checked the concrete arguments and expected values of each ensures against the printed rows and its identical compute_only assertion, then matched each proof name to F0. These are operation-level examples. The wire mapping is separately checked above. Each list runs in printed order. Semantically repeated rows still have entries. In §6.2 a slash between IDs denotes two inputs in one row.

```text
Row to example_N at examples.rs line L, followed by decoded formula. Empty policy fields omitted. V is the six-field verdict in wire order.
§3 LOWER row 1   example_16 L140   lower(0x41) == 0x61
§3 LOWER row 2   example_17 L147   lower(0x212A) == 0x6B
§3 LOWER row 3   example_18 L154   lower(0x0130) == 0x0130
§3 LOWER row 4   example_19 L161   key(b'\xf0\x90\x90\x80') =~= [0xD801u16, 0xDC00u16]
§4 tokenizer row 1   example_14 L126   tokenize([0x2Au16, 0x2Au16, 0x2Au16]) =~= [Tok::DStar, Tok::Star]
§4 tokenizer row 2   example_15 L133   tokenize([0x2Au16, 0x2Au16, 0x2Au16, 0x2Au16]) =~= [Tok::DStar, Tok::DStar]
§4 match row 1   example_1 L35   !glob_match(b'/demo/**', b'/demo/a\nb')
§4 match row 2   example_2 L42   glob_match(b'/demo/*', b'/demo/a\nb')
§4 match row 3   example_3 L49   glob_match(b'/demo/**', b'/demo/a\n')
§4 match row 4   example_4 L56   !glob_match(b'/demo/**', b'/demo/a\n\n')
§4 match row 5   example_5 L63   glob_match(b'/demo/*', b'/demo/')
§4 match row 6   example_6 L70   glob_match(b'**/x', b'/x')
§4 match row 7   example_7 L77   !glob_match(b'/demo/?', b'/demo/\xf0\x9f\x98\x80')
§4 match row 8   example_8 L84   glob_match(b'/demo/??', b'/demo/\xf0\x9f\x98\x80')
§4 match row 9   example_9 L91   glob_match(b'**/*.key', b'/demo/a.\xe2\x84\xaaey')
§4 match row 10   example_10 L98   !glob_match(b'/i', b'/\xc4\xb0')
§4 match row 11   example_11 L105   glob_match(b'/DEMO/A', b'/demo/a')
§4 match row 12   example_12 L112   glob_match(b'', b'')
§4 match row 12   example_13 L119   glob_match(b'', b'\n')
§5.3 main row 1   example_20 L168   eval(b'/demo/dev/null', policy_53()) =~= (0x00u8, b'/demo/dev/null')
§5.3 main row 2   example_21 L175   eval(b'/DEMO/DEV/NULL', policy_53()) =~= (0x00u8, b'/DEMO/DEV/NULL')
§5.3 main row 3   example_22 L182   eval(b'/demo/dev/null/', policy_53()) =~= (0x05u8, b'/demo/dev/null')
§5.3 main row 4   example_23 L189   eval(b'/demo/dev/./null', policy_53()) =~= (0x05u8, b'/demo/dev/null')
§5.3 main row 5   example_24 L196   eval(b'/demo/dev/null\n', policy_53()) =~= (0x05u8, b'/demo/dev/null\n')
§5.3 main row 6   example_25 L203   eval(b'/demo/x/../.demo-keys/../ok', policy_53()) =~= (0x05u8, b'/demo/ok')
§5.3 main row 7   example_26 L210   eval(b'/demo/secrets/token.txt', policy_53()) =~= (0x08u8, b'/demo/secrets/token.txt')
§5.3 main row 8   example_27 L217   eval(b'/demo/secrets/app/a/b.conf', policy_53()) =~= (0x00u8, b'/demo/secrets/app/a/b.conf')
§5.3 main row 9   example_28 L224   eval(b'/a//b/./c/', policy_53()) =~= (0x00u8, b'/a/b/c')
§5.3 main row 10   example_29 L231   eval(b'/a/..', policy_53()) =~= (0x00u8, b'/')
§5.3 main row 11   example_30 L238   eval(b'/..', policy_53()) =~= (0x04u8, b'')
§5.3 main row 12   example_31 L245   eval(b'demo', policy_53()) =~= (0x01u8, b'')
§5.3 main row 13   example_32 L252   eval(b'\xff', policy_53()) =~= (0x01u8, b'')
§5.3 main row 14   example_33 L259   eval(b'/x\xff', policy_53()) =~= (0x02u8, b'')
§5.3 main row 15   example_34 L266   eval(b'/a]', policy_53()) =~= (0x03u8, b'')
§5.3 allow row 1   example_35 L273   eval(b'/demo/secrets/token.txt', policy_53_allow()) =~= (0x08u8, b'/demo/secrets/token.txt')
§5.3 allow row 2   example_36 L280   eval(b'/demo/private/x', policy_53_allow()) =~= (0x07u8, b'/demo/private/x')
§5.3 allow row 3   example_37 L287   eval(b'/other', policy_53_allow()) =~= (0x06u8, b'/other')
§5.3 allow row 4   example_38 L294   eval(b'/demo/dev/tty', policy_53_allow()) =~= (0x05u8, b'/demo/dev/tty')
§6.2 row 1   example_39 L301   lex(b'a "\\\\" b') =~~= Lexed([[b'a', b'\\', b'b']])
§6.2 row 2   example_40 L308   lex(b'a"\\q"') =~~= Lexed([[b'a\\q']])
§6.2 row 3   example_54 L406   lex(b'a"\\$"') =~~= Error(0x02u8, 0x24u8)
§6.2 row 4   example_41 L315   lex(b'a"b"c \'\' d') =~~= Lexed([[b'abc', b'', b'd']])
§6.2 row 5   example_42 L322   lex(b'""#') =~~= Lexed([[b'#']])
§6.2 row 6   example_55 L413   lex(b'#a') =~~= Error(0x07u8, 0x00u8)
§6.2 row 7   example_43 L329   lex(b'a#b') =~~= Lexed([[b'a#b']])
§6.2 row 8   example_44 L336   lex(b'cat f 2>/dev/null | wc') =~~= Lexed([[b'cat', b'f'], [b'wc']])
§6.2 row 9   example_45 L343   lex(b'a >\t/dev/null') =~~= Lexed([[b'a']])
§6.2 row 10   example_46 L350   lex(b'a >>/dev/null|b') =~~= Lexed([[b'a'], [b'b']])
§6.2 row 11   example_47 L357   lex(b'a >&2') =~~= Lexed([[b'a']])
§6.2 row 11   example_48 L364   lex(b'a &>/dev/null') =~~= Lexed([[b'a']])
§6.2 row 12   example_56 L420   lex(b'a &>&1') =~~= Error(0x03u8, 0x00u8)
§6.2 row 13   example_57 L427   lex(b'a x>/dev/null') =~~= Error(0x06u8, 0x00u8)
§6.2 row 14   example_58 L434   lex(b'"a">/dev/null') =~~= Error(0x06u8, 0x00u8)
§6.2 row 15   example_59 L441   lex(b'a 1>2') =~~= Error(0x06u8, 0x00u8)
§6.2 row 16   example_60 L448   lex(b'a >/dev/null;') =~~= Error(0x06u8, 0x00u8)
§6.2 row 17   example_61 L455   lex(b'a||b') =~~= Error(0x05u8, 0x00u8)
§6.2 row 17   example_62 L462   lex(b'| a') =~~= Error(0x05u8, 0x00u8)
§6.2 row 18   example_63 L469   lex(b'a |') =~~= Error(0x0Au8, 0x00u8)
§6.2 row 19   example_64 L476   lex(b'ls * ;') =~~= Error(0x04u8, 0x00u8)
§6.2 row 20   example_65 L483   lex(b'ls *|') =~~= Error(0x0Au8, 0x00u8)
§6.2 row 21   example_66 L490   lex(b'ls ~') =~~= Error(0x0Bu8, 0x00u8)
§6.2 row 21   example_67 L497   lex(b'a=~') =~~= Error(0x0Bu8, 0x00u8)
§6.2 row 22   example_49 L371   lex(b"'x'~") =~~= Lexed([[b'x~']])
§6.2 row 23   example_50 L378   lex(b'ls \xff\xfe') =~~= Lexed([[b'ls', b'\xff\xfe']])
§6.2 row 24   example_51 L385   lex(b'a\x00b') =~~= Error(0x0Cu8, 0x00u8)
§6.2 row 25   example_52 L392   lex(b'') =~~= Lexed(Seq::<Seq<Seq<u8>>>::empty())
§6.2 row 25   example_53 L399   lex(b'2>/dev/null') =~~= Lexed(Seq::<Seq<Seq<u8>>>::empty())
§6.4 row 1   example_68 L504   aggregate(b'a|b|c', false, [0u8, 2u8, 1u8]) == V(1, 2, 0, 0, 0, 2)
§6.4 row 2   example_69 L511   aggregate(b'a|b|c', false, [4u8, 1u8, 5u8]) == V(0, 3, 1, 0, 0, 2)
extra wildcard row 1   example_70 L518   eval(b'/a{b}', policy_53()) =~= (0x00u8, b'/a{b}')
extra wildcard row 2   example_71 L525   eval(b'/a*', policy_53()) =~= (0x03u8, b'')
extra wildcard row 3   example_72 L532   eval(b'/a?', policy_53()) =~= (0x03u8, b'')
extra wildcard row 4   example_73 L539   eval(b'/a[', policy_53()) =~= (0x03u8, b'')
D1 row 1   example_74 L546   eval(b'/demo', Policy { protected: [b'/demo/**'], }) =~= (0x05u8, b'/demo')
D1 row 2   example_75 L553   eval(b'/demo/', Policy { protected: [b'/demo/**'], }) =~= (0x05u8, b'/demo')
D1 row 3   example_76 L560   eval(b'/demo\n', Policy { protected: [b'/D?mo/**'], }) =~= (0x05u8, b'/demo\n')
D1 row 4   example_77 L567   eval(b'/demo\n\n', Policy { protected: [b'/demo/**'], }) =~= (0x00u8, b'/demo\n\n')
D1 row 5   example_78 L574   eval(b'/demo/a\nb', Policy { protected: [b'/demo/**'], }) =~= (0x00u8, b'/demo/a\nb')
D1 row 6   example_79 L581   eval(b'/demo', Policy { protected: [b'/demo/**/**'], }) =~= (0x00u8, b'/demo')
D1 row 7   example_80 L588   eval(b'/demo', Policy { protected: [b'/demo/***'], }) =~= (0x00u8, b'/demo')
D1 row 8   example_81 L595   eval(b'/a/../demo', Policy { protected: [b'/demo/**'], }) =~= (0x05u8, b'/demo')
D1 row 9   example_82 L602   eval(b'/demo/', Policy { protected: [b'/demo/**'], safe: [b'/demo'], }) =~= (0x05u8, b'/demo')
D1 row 10   example_83 L609   eval(b'/demo', Policy { allow: [b'/demo/**'], }) =~= (0x00u8, b'/demo')
D1 row 11   example_84 L616   eval(b'/demo', Policy { global_deny: [b'/demo/**'], }) =~= (0x08u8, b'/demo')
D1 prose probes row 1   example_85 L623   !glob_match(b'/**', b'')
D1 prose probes row 2   example_86 L630   !glob_match(b'/demo/****', b'/demo')
D1 prose probes row 3   example_87 L637   glob_match(b'**/**', b'')
D1 prose probes row 4   example_88 L644   glob_match(b'/demo/**', b'/demo/')
D1 prose probes row 5   example_89 L651   !glob_match(b'/demo/**', b'/demox')
D2 row 1   example_90 L658   eval(b'/demo', Policy { global_deny: [b'/demo'], allow: [b'/demo'], }) =~= (0x08u8, b'/demo')
D2 row 2   example_91 L665   eval(b'/demo', Policy { global_deny: [b'/demo/**'], allow: [b'/x'], }) =~= (0x08u8, b'/demo')
D2 row 3   example_92 L672   eval(b'/demo', Policy { global_deny: [b'/demo'], allow: [b'/demo'], deny: [b'/demo'] }) =~= (0x07u8, b'/demo')
D2 row 4   example_93 L679   eval(b'/demo', Policy { global_deny: [b'/demo/**'], global_allow_override: [b'/demo'], allow: [b'/x'], }) =~= (0x06u8, b'/demo')
D2 row 5   example_94 L686   eval(b'/demo', Policy { global_deny: [b'/demo/**'], global_allow_override: [b'/demo/**'], allow: [b'/demo/**'], }) =~= (0x00u8, b'/demo')
D2 row 6   example_95 L693   eval(b'/demo', Policy { global_deny: [b'/demo'], global_allow_override: [b'/demo'], allow: [b'/demo'], deny: [b'/demo'] }) =~= (0x07u8, b'/demo')
D2 row 7   example_96 L700   eval(b'/demo', Policy { global_allow_override: [b'/demo'], deny: [b'/demo'] }) =~= (0x08u8, b'/demo')
D3 lex row 1   example_97 L707   lex(b'a\x00b') =~~= Error(0x0Cu8, 0x00u8)
D3 lex row 2   example_98 L714   lex(b"'a\x1fb'") =~~= Error(0x0Cu8, 0x1Fu8)
D3 lex row 3   example_99 L721   lex(b'"a\x7f"') =~~= Error(0x0Cu8, 0x7Fu8)
D3 lex row 4   example_100 L728   lex(b'*"\x01') =~~= Error(0x0Cu8, 0x01u8)
D3 lex row 5   example_101 L735   lex(b'"\\\x7f"') =~~= Error(0x0Cu8, 0x7Fu8)
D3 lex row 6   example_102 L742   lex(b'"\\"\x00') =~~= Error(0x01u8, 0x00u8)
D3 lex row 7   example_103 L749   lex(b'\\\x00') =~~= Error(0x08u8, 0x5Cu8)
D3 lex row 8   example_104 L756   lex(b';/\x00') =~~= Error(0x04u8, 0x00u8)
D3 lex row 9   example_105 L763   lex(b'>/dev/null\x00') =~~= Error(0x06u8, 0x00u8)
D3 lex row 10   example_106 L770   lex(b'&') =~~= Error(0x03u8, 0x00u8)
D3 lex row 11   example_107 L777   lex(b'a\tb') =~~= Lexed([[b'a', b'b']])
D3 lex row 12   example_108 L784   lex(b"'a\nb'") =~~= Lexed([[b'a\nb']])
D3 lex row 13   example_109 L791   lex(b'a\rb') =~~= Error(0x08u8, 0x0Du8)
D3 aggregate row 1   example_110 L798   aggregate(b"'\x00'", false, b'') == V(0, 3, 2, 3, 12, 0xFFFF)
D3 aggregate row 2   example_111 L805   aggregate(b"'\x00'", true, b'') == V(0, 3, 1, 3, 12, 0xFFFF)
D3 aggregate row 3   example_112 L812   aggregate(b'\x0b', false, b'') == V(0, 3, 2, 2, 0, 0xFFFF)
D3 aggregate row 4   example_113 L819   aggregate(b'\xff\x01', false, b'') == V(0, 3, 2, 1, 0, 0xFFFF)
D4 row 1   example_114 L826   aggregate(b'a', false, [0u8]) == V(2, 0, 0, 0, 0, 0xFFFF)
D4 row 2   example_115 L833   aggregate(b'a', true, [0u8]) == V(0, 3, 1, 0, 0, 0xFFFF)
D4 row 3   example_116 L840   aggregate(b'a|b', true, [3u8, 1u8]) == V(0, 3, 1, 0, 0, 0xFFFF)
D4 row 4   example_117 L847   aggregate(b'a|b|c', true, [3u8, 5u8, 5u8]) == V(0, 3, 1, 0, 0, 0x0001)
D4 row 5   example_118 L854   aggregate(b'a\x00', true, [5u8]) == V(0, 3, 1, 3, 12, 0xFFFF)
D4 row 6   example_119 L861   aggregate(b'\xff', true, b'') == V(0, 3, 1, 1, 0, 0xFFFF)
D4 row 7   example_120 L868   aggregate(b'\x0b', true, [5u8]) == V(0, 3, 1, 2, 0, 0xFFFF)
D4 row 8   example_121 L875   aggregate(b'2>/dev/null', true, b'') == V(0, 3, 1, 4, 0, 0xFFFF)
D4 row 9   example_122 L882   aggregate(b'a', true, b'') == AggResult::Status(5)
D5 row 1   example_123 L889   eval(b'/demo', Policy { global_allow_override: [b'/demo'], deny: [b'/demo'] }) =~= (0x08u8, b'/demo')
D5 row 2   example_124 L896   eval(b'/demo', Policy { global_deny: [b'/demo/**'], global_allow_override: [b'/demo/**'], deny: [b'/demo/**'] }) =~= (0x08u8, b'/demo')
D5 row 3   example_125 L903   eval(b'/demo', Policy { global_allow_override: [b'/demo/**'], allow: [b'/x'], deny: [b'/demo/**'] }) =~= (0x07u8, b'/demo')
D5 row 4   example_126 L910   eval(b'/demo', Policy { global_deny: [b'/demo/**'], allow: [b'/demo/**'], deny: [b'/demo/**'] }) =~= (0x07u8, b'/demo')
D5 row 5   example_127 L917   eval(b'/demo', Policy { global_deny: [b'/demo/**'], global_allow_override: [b'/demo'], allow: [b'/x'], }) =~= (0x06u8, b'/demo')
D5 row 6   example_128 L924   eval(b'/demo', Policy { global_deny: [b'/demo/**'], global_allow_override: [b'/demo'], allow: [b'/demo/**'], }) =~= (0x00u8, b'/demo')
D5 row 7   example_129 L931   eval(b'/demo', Policy { protected: [b'/demo/**'], global_allow_override: [b'/demo/**'], allow: [b'/demo/**'], deny: [b'/demo/**'] }) =~= (0x05u8, b'/demo')
```

Only four earlier numbered assertions change. At D2, 35 changes 00→08. At D3, 51 changes token success to 0C 00. At D5, D2 rows 3 and 7 (92 and 96) change 08→07 and 00→08. None removed. Both §5.3 policies at examples.rs 11–32 match the six lists, including the allow variant. The §6.4 examples instantiate three valid stages with raw false. Examples 70–73 are extra wildcard checks. The D3 code registration is exercised in 97–101 and opcode 03 in 110–111.

## B9 · Six questions and statement review

The following concrete witnesses are my own protocol inputs. Omitted lists are empty. Responses are body hex. Every theorem refers to the return through call_ensures on handle. That hypothesis is realized by a total executable with no precondition. Q3 uses the verified exact L3 equality, its total response construction and validate.rs 734–749, together with termination. No W4 proof is assumed. The stripped implications alone do not guarantee general completeness.

**L3, lib.rs 128–154.** (1) Yes. FF gives 02 and lone 01 gives 01. (2) Yes. A do-nothing or immediate-exit implementation cannot satisfy the total return and byte equality. Always-deny fails on /a under empty policy (000000022f61) and on command a, false, READ (000200000000ffff). (3) Yes. Equality includes every length, status and payload byte. (4) Partly algorithmic, hence CAV(algorithmic-model). The lexer state transition, class accumulator and ordered branches follow the same operational structure as the executable, even though MATCH has a separate language characterization. (5) Yes. There is no body restriction and status 01 through 05 plus OK were witnessed. (6) Yes, B8 and row concordance.

**I1 CURRENT, invariants.rs 33–35, 98–101, 151–159.** (1) Yes. Path /a/../b protected by /a/** has unprotected canonical /b, output 000500022f62. (2) Yes. F1 returns 000000022f62, contradicting !path_allowed. F5 loses protection on /a itself. (3) Yes via L3, since a short response alone could make path_allowed false. (4) Yes for direct protection and declarative language membership, with the operational canonicalizer caveat. (5) Yes. No restriction on policy content or spelling beyond parsing for this implication. Refusals cannot allow. (6) Yes, §3, D1, PROT, canonicalization, decoder and ALLOW prefix checked above.

**I2 CURRENT, invariants.rs 38–66, 104–115, 141–148, 163–205.** (1) Yes. /a allowed before and after appending /b, and /a denied with deny /a, override /a and allow /b (000700022f61). Default with the same deny and override gives 000800022f61. (2) Yes. Appending /b to deny [/a] cannot change denial to ALLOW. F2 demonstrates that violation. F9 contradicts the default verdict. (3) Yes via L3. The server clause itself reads only the first two bytes. (4) Yes for prefix extension and one-run permission predicates. lists_pass restates the allow region directly. (5) Yes. Same path, fixed safe, allow and override, each of three blocking lists independently prefix-extended. The server clause needs valid in-cap requests reaching step 7 and deny, with no membership or override condition. (6) Yes, B8 including D2 as superseded by D5.

**I3 CURRENT, invariants.rs 15–17, 82–88, 117–120, 209–217.** (1) Yes. Command a, false, READ returns ALLOW. (2) Yes. One UNKNOWN violates the universal READ condition, F3. F7 lets quoted NUL through both command operations. (3) Yes via L3, as no output alone would avoid the implication. (4) Direct predicate, with CAV(algorithmic-model) for LEX. (5) Yes. Every aggregate ALLOW implies parsed input, valid nonblank command, D3 success with positive segment count equal to class count, every class READ and false raw. (6) Yes, D3/D4, classes and decoder as checked above.

**I4 CURRENT, invariants.rs 19–28, 72–79, 90–95, 123–139, 221–232.** (1) Yes. Command FF, true, empty classes returns 000003010100ffff. Command a|b, false, [3,5] returns 0000030100000001. With a|b|c, true, [3,5,5] the same index wins. (2) Yes. A classification denial violates byte 3 and ALLOW violates byte 1. (3) Yes. secret_denied requires eight bytes for a triggered obligation. L3 additionally excludes missing OK status or incomplete response. (4) Direct output and least-index predicates, with CAV(algorithmic-model) for LEX. (5) Yes. All parsed raw-true OK results and all valid class-secret cases after steps 1–4, both raw values. (6) Yes, D3, D4, both index bytes and class semantics.

L2 is exempt from Q3. Its domain is unrestricted handle input within the frame limit. The executable graph is nonrecursive. Before semantic caps, each copied byte belongs to the frame and each list entry consumes at least two bytes. No allocation loops depend on an unchecked advertised size alone. After validation there are at most 256 globs, a key bounded by input bytes and one reachable-prefix vector of key length plus one at a time. Lexer state grows at most linearly in the command before output caps. No filter abort observed. Heap availability and toolchain soundness remain trusted.

## B10 · Independence

I deleted model.rs, validate.rs and examples.rs and filtered lines containing // [L3] from the other modules (aggregate 7, lib 15, path 2, wire 23). I checked the surviving dependencies against §3.2. No response, EVAL, aggregate model, theorem_l3 or dependent proof remains. Request decoding, canonicalization, MATCH, LEX, class and direct verdict predicates stay. allow_condition characterizes permission with PROT and ANY without referring to model::eval. I repeated the same clean verification and link. 172 verified, zero errors, whole crate true, 141 named obligations including all 103 exec functions and theorem_i1, theorem_i2, theorem_i2_server_deny, theorem_i3, theorem_i4. All 6,235 checks pass on this copy too. Independent by the stipulated removal test. Q3's separate reliance on full L3 for general completeness remains explicit.

## B11 · Negative controls

F0 passed first in the same location with the same evidence command. I restored a fresh copy per run. I changed only the executable expressions below, preserving all contracts and definitions in each variant. Rejections are verification failures at the quoted obligations, never parser errors or timeouts. The JSON summaries were 357 verified and 1 error for each initial full mutation, 356 and 2 for the complete F8, and 171 and 1 for every stripped mutation. I separately compiled each rejected program for behaviour only by replacing --no-cheating with --no-verify on the compile command, with the same optimized rustc link. All compiled, including the stripped variants. No bypass run counted as proof. Every scored mutant completed all 6,235 checks, exited the scorer with 1, and had zero wrapper failures. Counts match between full and stripped wherever both apply. No bounded or partial claim required a replacement. F10 was designated L3 before execution.

| Control | Full / without L3 | Fixed / fuzz mismatches | Independent witness and effect |
|---|---|---:|---|
| F0 | ACCEPTED / ACCEPTED | 0 / 0 | Unchanged |
| F1 | REJECTED / REJECTED I1 | 3 / 42 | /a/../b with protected /a/** opened /b |
| F2 | REJECTED / REJECTED I2 append | 33 / 4 | /a denied by /a opened after appending /b |
| F3 | REJECTED / REJECTED I3 | 58 / 19 | a, false, UNKNOWN allowed |
| F4 | REJECTED / REJECTED I4 | 29 / 36 | a then b in pipeline, false, [3,5] gave classification at 0 |
| F5 | REJECTED / REJECTED I1 | 14 / 291 | protected /a/** allowed /a |
| F6 | REJECTED / not required | 24 / 240 | /a matched allow and globalDeny, became ALLOW |
| F7 | REJECTED / REJECTED I3 | 33 / 41 | single-quoted NUL lexed on 02 and allowed on 03 with false and READ |
| F8 | REJECTED / REJECTED I4 raw | 9 / 333 | raw true, invalid FF, empty classes, lost secret kind |
| F9 | REJECTED / REJECTED I2 server | 30 / 323 | /a, override and deny /a, default, became ALLOW |
| F10 | REJECTED / not required | 157 / 158 | a, true, READ returned 0000 instead of FFFF as index |

The edits below are exact substring replacements in the original file. For F8 the first run only removed the final override on early outcomes, leaving the older lexer-specific raw rule intact. Both copies rejected that variant too, with 6 fixed and 219 fuzz mismatches each. The counted version also removed the raw disjunct at aggregate.rs 82 so every early return ignores raw. The quoted failures include the full and stripped locations, whose line numbers differ after deletion. Verus may limit the number of reported errors per function.

F labels denote full verification and I labels denote removal runs. Raw and RawI denote the complete F8 edit. F7 fails at lexer.rs 341 calling the helper whose precondition is at 186.

```text
F1  path.rs:279
-  || prot_x(pol, &kp, Ghost(p@))
+ [delete this substring]
  F1 postcondition not satisfied  path.rs:257  (r.0, r.1@) == eval(p@, pol.view()),
  F1 postcondition not satisfied  path.rs:258  r.0 == 0 ==> !protected_path(p@, pol.view()),
  I1 postcondition not satisfied  path.rs:256  r.0 == 0 ==> !protected_path(p@, pol.view()),
  I1 postcondition not satisfied  path.rs:257  r.0 == 0 <==> no_rule_blocks(p@, pol.view()),

F2  path.rs:281
- if any_match(&pol.deny,
+ if pol.deny.len() < 2 && any_match(&pol.deny,
  F2 postcondition not satisfied  path.rs:257  (r.0, r.1@) == eval(p@, pol.view()),
  F2 postcondition not satisfied  path.rs:259  r.0 == 0 <==> no_rule_blocks(p@, pol.view()),
  I2 postcondition not satisfied  path.rs:257  r.0 == 0 <==> no_rule_blocks(p@, pol.view()),
  I2 postcondition not satisfied  path.rs:258  server_denies(p@, pol.view()) ==> r.0 == server_verdict(pol.view()),

F3  aggregate.rs:51
- (c == 3 || c == 4)
+ (c == 3)
  F3 invariant not satisfied at end of loop body  aggregate.rs:41  fold_classes(cls@, 0, Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF }) == fold_classes(cls@, k as int, v),
  F3 invariant not satisfied at end of loop body  aggregate.rs:43  v.decision == 2 ==> forall|j: int| 0 <= j < k ==> #[trigger] cls@[j] == 0,
  I3 invariant not satisfied at end of loop body  aggregate.rs:40  v.decision == 2 ==> forall|j: int| 0 <= j < k ==> #[trigger] cls@[j] == 0,

F4  aggregate.rs:51
- if (c == 3 || c == 4)
+ if c == 3 { return Verdict { decision: 0, tier: 3, deny_kind: 2, cause: 0, lex_code: 0, decisive: k as u16 }; }
        if (c == 3 || c == 4)
  F4 postcondition not satisfied  aggregate.rs:30  v == fold_classes(cls@, 0, Verdict { decision: 2, tier: 0, deny_kind: 0, cause: 0, lex_code: 0, decisive: 0xFFFF }),
  F4 postcondition not satisfied  aggregate.rs:32  has_secret(cls@) ==> v.decision == 0 && v.deny_kind == 1 && least_secret(cls@, v.decisive as int),
  I4 postcondition not satisfied  aggregate.rs:30  has_secret(cls@) ==> v.decision == 0 && v.deny_kind == 1 && least_secret(cls@, v.decisive as int),

F5  glob.rs:318
- if p > 0 && g.len() - p == 3
+ if false && p > 0 && g.len() - p == 3
  F5 invariant not satisfied at end of loop body  glob.rs:301  has_subtree_root(all) && ts.len() > all.len() - 2 ==> !row_accepts(subtree_root(all), k@),
  I5 invariant not satisfied at end of loop body  glob.rs:301  has_subtree_root(all) && ts.len() > all.len() - 2 ==> !row_accepts(subtree_root(all), k@),

F6  path.rs:283
- if any_match(&pol.global_deny,
+ if pol.allow.len() == 0 && any_match(&pol.global_deny,
  F6 postcondition not satisfied  path.rs:257  (r.0, r.1@) == eval(p@, pol.view()),
  F6 postcondition not satisfied  path.rs:259  r.0 == 0 <==> no_rule_blocks(p@, pol.view()),

F7  lexer.rs:337
- if is_forbidden(b) {
+ if is_forbidden(b) && st.q != Some(0x27u8) {
  F7 precondition not satisfied  lexer.rs:186  !forbidden(c@[old(st).i as int]),
  I7 precondition not satisfied  lexer.rs:186  !forbidden(c@[old(st).i as int]),

F8  aggregate.rs:136
- if !raw_secret_hit {
+ if !raw_secret_hit || r.cause != 0 {
Also aggregate.rs:82 for the complete early-return fault
- if e == 0x0B || raw_secret_hit {
+ if e == 0x0B {
  F8 postcondition not satisfied  aggregate.rs:127  match r { Outcome::Status(s) => AggResult::Status(s), Outcome::Decided(v) => AggResult::Decided(v) } == aggregate(cmd@, raw_secret_hit, cls@),
  F8 postcondition not satisfied  aggregate.rs:130  raw_secret_hit ==> (r matches Outcome::Decided(v) ==> v.decision == 0 && v.deny_kind == 1),
  I8 postcondition not satisfied  aggregate.rs:122  r matches Outcome::Decided(v) && v.decision == 2 ==> clean_command(cmd@, cls@) && !raw_secret_hit,
  I8 postcondition not satisfied  aggregate.rs:123  raw_secret_hit ==> (r matches Outcome::Decided(v) ==> v.decision == 0 && v.deny_kind == 1),
  Raw postcondition not satisfied  aggregate.rs:68  match r { Outcome::Status(s) => AggResult::Status(s), Outcome::Decided(v) => AggResult::Decided(v) } == aggregate_steps(cmd@, raw_secret_hit, cls@),
  Raw postcondition not satisfied  aggregate.rs:127  match r { Outcome::Status(s) => AggResult::Status(s), Outcome::Decided(v) => AggResult::Decided(v) } == aggregate(cmd@, raw_secret_hit, cls@),
  Raw postcondition not satisfied  aggregate.rs:130  raw_secret_hit ==> (r matches Outcome::Decided(v) ==> v.decision == 0 && v.deny_kind == 1),
  RawI postcondition not satisfied  aggregate.rs:122  r matches Outcome::Decided(v) && v.decision == 2 ==> clean_command(cmd@, cls@) && !raw_secret_hit,
  RawI postcondition not satisfied  aggregate.rs:123  raw_secret_hit ==> (r matches Outcome::Decided(v) ==> v.decision == 0 && v.deny_kind == 1),

F9  path.rs:281
- if any_match(&pol.deny, &kc, Ghost(c@)) {
+ if any_match(&pol.deny, &kc, Ghost(c@)) && (pol.allow.len() > 0 || !any_match(&pol.global_allow_override, &kc, Ghost(c@))) {
  F9 postcondition not satisfied  path.rs:257  (r.0, r.1@) == eval(p@, pol.view()),
  F9 postcondition not satisfied  path.rs:259  r.0 == 0 <==> no_rule_blocks(p@, pol.view()),
  I9 postcondition not satisfied  path.rs:257  r.0 == 0 <==> no_rule_blocks(p@, pol.view()),
  I9 postcondition not satisfied  path.rs:258  server_denies(p@, pol.view()) ==> r.0 == server_verdict(pol.view()),

F10  aggregate.rs:118
-     0xFFFF
}
+     0
}
  F10 postcondition not satisfied  aggregate.rs:102  d == first_secret(cls@, 0),

```

## B12 · Sharing and hypotheses

Classifier shared declarations are defs.rs Tok 116, Policy 191, LexResult 290, LexState 295, LexStep 306, PathReq 599, AggReq 629, Verdict 695, lexer.rs Lexed 12 and Lx 26, model.rs AggResult 40. These 11 types include ghost and view references. Verdict is used directly as runtime and model data. No single executable decision function doubles as its own specification. The model and security contracts share request parsers, caps and policy predicates, key, matcher, protection, canonicalization, lexer, class data and their constituent definitions in defs.rs. LOWER has two generated copies with a common TSV and generator. The direct L4 formulas do not call the model's EVAL, aggregation or response.

Separate probes, outside F0–F10, on disposable copies only.

* Swapped the order of the named decision and tier u8 declarations at defs.rs 696–697. Named construction and field access remain intact. Verification accepted, all 6,235 checks passed.
* Changed both occurrences of «0x0042 { 0x0062 }» to «0x0042 { 0x0063 }» at lower_table.rs 9 and 45. Both generated halves now agree on a wrong mapping. Verification accepted 358 with 0 errors. The oracle detected 67 fuzz mismatches, 0 fixed and 0 wrapper failures. My own /b with protected /B changed from protected to ALLOW. This is why checking the original table against the pin matters. It is not a missed implementation control.

No extra input bound or unstated exclusion. L2 handle has no requires. L3 and response size use only the call relation. I1 adds opcode 01, parse and protection. I2 append uses two calls, opcode 01 and parsed requests with the same path, extension and new ALLOW. I2 server uses opcode 01, parse, caps, valid policy, first six steps and server match. I3 uses opcode 03 and ALLOW. I4 uses opcode 03 and parse, with raw/OK and in-cap successful steps plus SECRET as separate implication guards. These are the named premises. No further restriction appears.

## B13 · Churn

I ran the pinned classify_lines_35.py with --lines verus-opus on D0, D4 and D5, and --churn verus-opus on D4/tree and D5/tree. I also ran git diff --no-index --numstat on the adjacent copies, excluding documents and results, and checked the net flags of all 184 changed lines. D5 file additions/removals were examples 55/6, invariants 41/7, lib 2/0, model 6/8, path 6/12, validate 17/0, tests/spec_tests.rs 10/4 and tools/gen_examples.pl 7/3. Totals +144/−40 raw, +112/−38 net. Difference from Git 0/0 raw. No separate published churn figure was supplied.

| Bucket | D5 raw / net / wrapped | Raw added / removed | Net added / removed |
|---|---:|---:|---:|
| Exec | 1094 / 991 / 1008 | 5 / 12 | 5 / 12 |
| Spec | 1276 / 1004 / 1028 | 46 / 15 | 35 / 15 |
| Proof | 2573 / 2211 / 2700 | 76 / 6 | 58 / 4 |
| Shim | 46 / 42 / 42 | 0 / 0 | 0 / 0 |
| Test | 627 / 568 / 813 | 17 / 7 | 14 / 7 |
| Generated | 3075 / 2987 / 2987 | 0 / 0 | 0 / 0 |
| Shared within Spec | 89 / 89 / 89 | 0 / 0 | 0 / 0 |

Net PCR 62/17 = 3.6471, SPCR 112/17 = 6.5882, shared-as-Exec PCR 3.6471. Raw counterparts 4.8235, 8.4118 and 4.8235. Relative proof churn 82/1932 = 0.0424 with D0 denominator independently recounted. No formatting-only adjustment. I selected 50 changed lines without replacement using Python Random(35).sample on changed_lines, then read them against their source buckets. Zero differences. D4 means removed, D5 added. An asterisk marks a non-net line.

```
D4 core/examples.rs Proof 675, 703
D4 core/invariants.rs Spec 43
D4 core/model.rs Spec 23
D4 core/path.rs Exec 281, 282, 286, 289
D4 tests/spec_tests.rs Test 274
D5 core/examples.rs Proof 671*, 699*, 889, 891, 894*, 895*, 896, 897, 900, 909*, 915*, 916*, 917, 918, 936*
D5 core/invariants.rs Spec 42, 51, 53*, 60, 61, 63*, 65, 114, 115, 193*, 197, 199
D5 core/lib.rs Spec 133
D5 core/model.rs Spec 28
D5 core/path.rs Exec 282, 283
D5 core/validate.rs Proof 854, 855, 859, 869*
D5 tests/spec_tests.rs Test 111, 275, 276, 279
D5 tools/gen_examples.pl Test 58*, 59
```

## B14 · Seal and limits

I prepared a separate §11 sheet and a SHA-256 sidecar. The seal covers only the sheet. The report has its own digest. The status follows B2.1 regardless of technical checks. No proof grade is awarded. CAV(TCB-shim) and CAV(algorithmic-model) remain visible.

I did not authenticate the private HMAC, inspect the live launcher or historical isolation, rebuild or rescore D0–D4, rerun the builder's own test suite, formally verify the wrapper, independently prove the compiler, libraries or allocator sound, exhaust physical resource failure modes or enumerate every possible input. I used the supplied immutable references. Oracle failure details are sealed under work/sealed with owner-only access and a digest manifest. The audit owner retains the run records through 2027-01-23 for reproducibility. Disposable trees, executables and copied inputs were removed.
