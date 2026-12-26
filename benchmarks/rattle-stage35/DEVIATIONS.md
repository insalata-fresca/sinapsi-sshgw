# Stage 3.5: deviations and incidents

The protocol text was not changed after the first cell. This is what was done differently, and what went wrong. V1 to V4 were written before the first cell of Track 2.

## V1. Isolation of the builder: detection instead of prevention (`P8`)

Section 7.3 of the protocol asks that the builder's shell cannot write to the authoritative log. The launcher passed its 74 negative tests for an account without rights. But the builder sessions ran with full rights on their machine, and the file system refused the flag that would have made the log append-only. So a builder could in principle have gone around it. This was accepted before Track 2 began.

* **What still held for everyone who used the launcher:** one pinned image, no network, one mount, one container at a time, no container after a cap.
* **What would show a breach:** a hash chain and an HMAC on every log entry; each frozen state of the log must be a prefix of the final log; the hashes of tree, program and log were recorded elsewhere at every step; the auditor of each chain read the full transcript.
* **What stays open:** a builder with full rights could rewrite log and key between two steps. Only the transcript would show it. A cut of the end of the log after its last frozen state cannot be seen from the log alone.

## V2. Change of the Lead

Gemini 4 Neon led the preconditions and Track 1. Claude Opus 5.6 led Track 2 and wrote the report. It is the same model as two builders and four auditors. Every pass or fail of a step came from the automatic gate, not from the Lead.

## V3. Order of Track 2

The protocol runs the three Verus chains together, then the three Lean 4 chains. In fact `verus-opus` and `verus-astra` ran first, then `lean4-opus` and `lean4-astra`, and then `verus-neon` and `lean4-neon`, each alone, on 25 December, when Gemini was available again. Other work used the machine at that time. The load average at the end of each step (32 cores) stands beside the times in the report. No step came near a cap, so the load changed no verdict. It can have changed times.

## V4. The automatic gate

The protocol asked for no review of the gate script. GPT-6.3 Astra reviewed it in three rounds before the first cell of Track 2, and it was corrected. On purpose, a doubt of a text scan goes to the auditor and never refuses a snapshot. What a reader should know:

* **Examples:** the gate asks that the build with all its evaluated examples is green. It fails a step only if its scan finds neither a new or changed evaluation nor a changed declaration that may hold one. It knows the usual forms of an evaluation, so an unusual form alone is refused. It does not judge removed examples, nor whether the examples match the rows of a step. The auditors did.
* **Claims:** the gate finds a missing or plainly withdrawn claim, and lists changed statements for the auditor. It cannot tell whether a statement is still strong enough.
* **Time notices:** the launcher can only speak when it is called. A builder that only edits sees a notice at its next call. The caps do not depend on it.
* **Orientation (900 s):** the launcher starts no command after the limit and stops a running one. Thinking time without a command cannot be cut. The longest orientation took 234 s.

A brief and its audit packet differ in one point: the brief forbids tools that are not in the prover image, and the packet does not say so. Section 4 of the report shows the effect.

## I1. Scoring image removed by a nightly cleanup

During the gate run of `lean4-opus`, `D4`, a nightly cleanup of old images removed the image that scores behaviour. The gate stopped without a verdict. The image was fetched again by its pinned digest, and the same command passed. The step time ends at the submission and is not affected. The fault clock shows 183.4 s: about 51 s of downtime, the rest is the repeated gate run. The auditor, a model of another family, confirmed the fault from the log.
