# Method — scholarly

Loaded when `ResearchRoute.methods` contains `scholarly`.

## Mechanics

- `legion research` ships no search provider: the host searches (PubMed, Europe PMC, Crossref,
  OpenAlex, arXiv, SSRN, or a licensed index) and opens the landing pages with its own tools.
- A search result or abstract summary is a lead. The source must be opened and the supporting
  passage located before evidence admission.
- Every cited DOI in `verified` assurance is checked fresh with `legion research --step retraction`
  (OpenAlex and Crossref). Unknown status blocks unless the operator explicitly accepts it
  (`--allow-unknown`).
- Give each record of one paper its `metadata.doi`, `pmid` and `pmcid`, so the copies at PubMed,
  PMC and Europe PMC count as one origin.
- Primary studies, registrations, regulator documents, corrections, and retraction notices are
  proposition-fit evidence. Reviews are tagged as reviews and do not independently establish an
  effect size.
- If an OA or repository copy substitutes for the source URL, record
  `body_is_not_from_source=true`, the resolver, version, and substitution disclosure.

Each clinical/scientific claim records study design, population/sample, method, result, limitations,
and applicability where relevant. Vendor whitepapers and unattributed summaries may be leads but do
not become primary scholarly evidence.

For a requested systematic review, scoping review, or other systematic evidence synthesis, retain
an auditable study-level record: source and stable identifier; study design, population/sample,
intervention/comparator, outcome and timepoint; result and uncertainty; limitations; and publication
status. Link preprints to later published versions, describe material version changes, and count one
study once. Record each searched source/database, query or strategy, search date, eligibility rules,
deduplication, records found and screened, full-text exclusions with reasons, and any unavailable
full texts. Report the flow from search through inclusion so readers can see what was excluded and
why. Do not impose this accounting on ordinary scholarly questions that do not request a systematic
synthesis.
