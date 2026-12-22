---
name: research-claim-ledger
description: Current durable evidence and atomic-claim contract checked by `legion research --step ledger-check` and `ledger-render`.
---

# Evidence and claim ledger

The durable truth for a run is `evidence.jsonl` plus `claims.jsonl`; the brief is rendered from those
records. Validation runs inside `legion research` (`--step ledger-check`, `ledger-render`); there is
no separate script to invoke.

Every evidence record must identify its source, retrieval date, locator, bounded quote or explicit
paraphrase, discovery provenance (`suggested_by` and a non-empty `seed_chain`), source role
(`source_role: primary` where a claim type needs a primary source), and `instructionPolicy:
data_only`. OA-recovered or substituted text must carry `body_is_not_from_source` plus a
`body_substitution` disclosure. Lead-only rows (`lead`, `search-hit`, `search-snippet`,
`ai-summary`, `provider-answer`, `notebooklm`) never enter the ledger.

Every claim is atomic and includes `claim_type` (one of 18), `source_ids`, `confidence`, `as_of`,
and status (`supported|contested|unresolved|superseded`). Observations, inferences, and
recommendations are separate claim types. A recommendation lists `supporting_claim_ids` and cannot
exceed the weakest of them. Confidence ceilings are applied and reported as
`confidence_effective`. A host semantic review is attached as `semantic_review` with the
`source_id`, `source_sha256` and `claim_text_sha256` it was made against; editing the claim or the
source makes it stale and blocks the claim until the review is redone.

Domain extensions are mandatory when applicable:

- Legal: authority type, jurisdiction/forum, precedential status, negative treatment, and
  `current_as_of`.
- Medical: study design, PICO, applicability, and regulator/guideline metadata where relevant.

Origin clustering and contradiction views (`views`, from claims that share a `topic` and differ in
`stance`) are derived by the same step. `--step citecheck` checks the final draft against the
ledger lexically (spans, numbers, units, negation); whether a passage supports a claim is the host's
semantic review.
