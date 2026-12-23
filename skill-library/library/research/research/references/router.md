# Research router

The public skill resolves orthogonal axes rather than choosing among dozens of skills:

- **domain:** general | market | technical | scientific | medical | legal
  The `technical` domain loads `domains/technical/GUIDE.md`: capability states (documented, implemented, tested, released), pinned commits, traced paths, searched absences and codebase comparison.
- **operation:** discover | compare | verify | analyze | advise | review | draft | procedure | manage-corpus | generate-artifact
- **methods:** web | competitor | reddit | audience | trends | scholarly | document | authority
- **provider:** browser | local-corpus | notebooklm | domain-default
- **assurance:** quick | standard | verified
- **scale:** focused | broad | dossier

`scholarly` and `authority` remain methods on the frozen route. Their concrete runtime adapters
are selected inside `domain-default` after the route is frozen; they are not public provider values.
Customer/JTBD wording is normalized into the `audience` method instead of adding a separate route
method; outbound lead generation is outside this Research consolidation.

Source fitness for one specific claim (never a universal credibility score) is in
`references/methods/source-credibility.md`; load it whenever a source's authority for a claim is
in doubt. Official-position sources are in `references/methods/authority.md`.

## What ships: `legion research`

The host owns retrieval, semantic review and permissions. `legion research` owns typed intake and
deterministic checks of what the host hands it. The sequence is fixed:

1. **Scope first (host).** Decide domain and sensitivity and obtain any approval before reading
   private files, uploading, or sending an external request. The command cannot authorize an
   earlier call and records only what the host reports.
2. **Open sources (host).** Open authoritative sources with the host's own tools and write one
   source record per opened source.
3. **Check (`legion research`).** Validate records, cluster them by origin, count independent
   origins and report what was and was not checked.

`legion research --query ...` is offline: it reads the files you name and opens no connection.
The only command that may reach the network is `--step retraction` (below).

### Flags

`--query` (required unless `--step`), `--domain` (`general` default, `market`, `technical`,
`scientific`, `medical`, `legal`), `--sensitivity` (`public` default, `private`,
`highly-sensitive`), `--provider` (`local-corpus` default, `browser`, `notebooklm`,
`domain-default`), `--route-json <route.json>` (a complete ResearchRoute v2),
`--source-record <record.json>` (repeat the flag, or pass a comma-separated list),
`--max-hits N` (accept at most N records; the rest are reported as failures),
`--min-independent-providers N` (independent origins required), and
`--allow-self-declared-independence` (count URL-less local records, always labelled
`selfDeclared`). The CLI does not classify the query; the caller chooses the domain.

With `--domain medical` and no route file the command builds an anonymous route
(`subject.patient = {kind: anonymous, history_available: false}`, `subject.issue = query`) that
never grants `load-medical-history`. A legal route needs `subject.country` (ISO alpha-2),
`subject.area` and `subject.issue`, so it needs `--route-json`. Convenience flags that disagree
with `--route-json` are refused (exit 4). The route file must match `references/route-schema.json`:
`route_version` 2, no unknown keys, every enum valid, `browser` needs `fetch` in
`allowed_effects`, and its `subject.query` must equal `--query`.

How each assurance level is reached:

| Level | Route | What the command checks | What the host still does |
|---|---|---|---|
| `standard` | the flags | two origins | contrary search, disagreements |
| `quick` | `--route-json` with `"assurance": "quick"` | one origin | open the source |
| `verified` | `--route-json` with `"assurance": "verified"` | two origins | `semantic_review` per claim, then `--step ledger-check` and `--step citecheck`, and `--step retraction` for each cited DOI |

The `route` that a `standard` run prints is a valid route file: save it and change `assurance`. An
`ok` run on a `verified` route means only that the intake passed; the later steps are not implied.

### Result and exit codes

Every run prints JSON with a generated `runId` and a `receipt` (`route_digest`, `source_successes`,
`source_failures`, `checked`, `unverified`). `kind` is `legion-research`, or `legion-research-step`
for a `--step`. `status` is one of:

| status | exit | meaning |
|---|---|---|
| `ok` | 0 | enough independent origins and no rejected record |
| `partial` | 2 | enough origins, but at least one record was rejected (see `failures`) |
| `unproven` | 2 | too few independent origins, or no accepted record |
| `unavailable` | 2 | a valid route asks for something this command does not do: provider `notebooklm`, operation `manage-corpus` or `generate-artifact`, effect `upload-notebooklm`, `create-artifact`, `patch-sourced-draft` or `spawn-worker`, or a personal medical route (`patient.kind` `self` or `other-identified`). The domain, sensitivity and route are kept in the result |
| `failed` | 2 | a `--step` check found a blocking problem |

Exit 3 is an internal I/O error and exit 4 a usage error (bad flag, malformed JSON, invalid route).
Only `ok` exits 0. Report the typed result verbatim.

### Source records

Shape: `references/source-record.example.json`; unknown keys are rejected. The record holds the
opened page's text, never a fetch error. Put the real page URL in `uri`. `content_digest`
(`sha256:` plus hex of `text`) and `byte_length` (UTF-8 byte count of `text`) are optional: omit
both and the command computes them and sets `digestComputedByRoute`; never invent either, because a
present value that does not match `text` rejects the record. `retrieved_at` is an ISO date or
time. Records are rejected, one by one, and the rest are kept, for: a missing field, an unknown key,
a provider, `kind`, `source_type` or `evidence_status` of `lead`, `search-hit`, `search-snippet`,
`ai-summary`, `provider-answer` or `notebooklm`, a mismatched digest, an unsupported URL scheme, a
duplicate `source_id`, and a text that looks like `403 Forbidden`, `404 Not Found`, a challenge page
or an empty body.

Optional `metadata` keys the command reads: `doi`, `pmid`, `pmcid` (identity, see below),
`authority` (one of `statute`, `regulator`, `court`, `official-guideline`, `vendor-official`,
`publisher-of-record`), `controls` (`{"claim_type", "text"}`, the one documentary claim that
authority settles, with `text` quoted from the record's text), `locator`, and `request_receipt`. A `request_receipt` is the host's own
note: it is kept as unverified host metadata, and `externalRequests` stays 0 because this command
makes no request for records.

### Origins and independence

Records are clustered into origins before domains are counted. Two records are the same origin if
they share a normalised DOI, PMID, PMCID or canonical URL, share a registrable domain (eTLD+1),
or have near-duplicate bodies. A paper opened at doi.org, PubMed, PMC or Europe PMC counts by
its identifier and not by the index's domain, so two papers on PubMed are two origins. Two papers on
one publisher's site are two origins when their URLs or texts show different DOIs; a DOI given only in
`metadata` can join records but never separates them. Papers that share no kind of identifier (one has
only a PMID, the other only a DOI) may be one study: one is counted and the other is listed in
`independence.unresolvedKeys` until both records carry the DOI. A paper opened at PubMed, PMC and Europe PMC is therefore one
origin when the records carry the same DOI (or PMID or PMCID, in the URL or in `metadata`), and two
syndicated copies of one wire story are one origin. Give each record of one paper its `metadata.doi`.
`independence` lists `originKeys`, `sourceIdentityKeys`, `selfDeclaredKeys` and each cluster. A
`provider` label never creates independence. A record without an http(s) URL is self-declared and
counts only with `--allow-self-declared-independence`.

Required origins: 1 for `quick` assurance, or when every accepted record is a controlling authority
bound by `metadata.controls` to the claim it settles; otherwise 2. A statute or regulator settles
`legal` and `regulatory` claims (a regulator also `guideline`), a court `legal` and `case-law`, an
official guideline `guideline`, a vendor page `price` and `feature`. No label settles an empirical
claim, and an `authority` without `controls` changes nothing.
`--min-independent-providers` overrides both. `requiredBasis` says which rule applied. The
`authority` label is the host's claim and is reported with `authority_verified: false`.

## Steps

- `ledger-check` and `ledger-render` share one validator. Evidence rows need `id`, `url`,
  `publisher`, `retrieved_at`, `locator`, `suggested_by`, a non-empty `seed_chain`,
  `instructionPolicy: data_only` and passage text; claims need an ISO `as_of`, one of the 18 claim
  types and cited `source_ids`. Duplicate ids, lead-only rows and undisclosed body substitutions
  block. Price, feature, legal, case-law, benchmark, regulatory and guideline claims need a source
  with `source_role: primary`. Confidence is capped, never raised: mechanistic claims and claims
  whose sources share one origin at `medium`; case-law without `current_as_of` or with `overruled`
  or `doubted` `negative_treatment` at `low`; medical `high` needs two independent primary
  studies; a recommendation cannot exceed its `supporting_claim_ids`. A claim's
  `semantic_review` (`verdict`, `source_id`, `source_sha256`, `claim_text_sha256`, `passage`,
  `locator`) is valid only while the claim text and the source text still hash to those values, the
  passage is still in the source, is one of the row's `supporting_span` values when it names any, and
  the locator is the source's; an edit makes it stale and blocks until the review is redone. `support` per claim is `supported` only with a current review; else it
  is `unreviewed`, and `unreviewed_claims` lists them. A source with `primary_for` is primary only for
  those claim types. A rendered brief gives the day it was rendered and each claim's own `as_of`.
- `citecheck` splits the draft into sentences outside `Sources` and `References`. A factual
  sentence with no `[+id]` is `unbound`, an unknown id is `dangling`. For cited sentences it checks
  that numbers, their units and comparators, and negation and direction words agree with the cited
  passage, and that a `supporting_span` (one or a list) on the evidence row occurs verbatim. The
  passage is the named span, or the closest sentence when none is named; the same number elsewhere in
  the source does not rescue it. Table rows and short cited assertions are checked too. Lines with
  words that are not judged (code, notes in italics, short uncited lines) are in `not_checked`. Labels are
  `span_matched` and `lexically_consistent` for passes and `suspicious` and `needs_review`
  otherwise. These are lexical labels: whether a passage supports a claim, including reversed
  direction beyond a negation word and the wrong population, is the `verified` host review.
- `retraction --dois <file>` makes live lookups to `api.openalex.org` and `api.crossref.org` (https,
  port 443, no redirects, 5 s a request, 30 s for the sweep, 2 MiB a response, the DOI in the answer
  must match) unless `--offline` or `--retraction-fixture` is given, in which case it opens no
  connection. `fetch_mode` is `live`, `fixture-offline` or `offline`. Each row's `disposition` is
  `retracted`, `retraction_notice` (the DOI is itself the notice; `notice_about` names the paper),
  `no_notice_found` or `unknown`; the first two block unless disclosed. One provider can establish
  either. `verified` with `retracted: false` needs a usable answer from both and says only that no
  notice was found there at that time (`scope`). One answer alone is `partial`, none is `unknown`, a
  prepared answer is `fixture`; in all three `retracted` is not a clear and the step is `unavailable`
  (exit 2) unless `--allow-unknown`.
- `meter` computes the next budget usage and persists nothing.
- `issue-patch` and `apply-patch`: the run ID (no whitespace), canonical draft path and source hash
  are HMAC-bound to an existing key file; the receipt's signed `max_hunks` and `max_hunk_bytes` bound
  the patch. Create the key file from OS cryptographic randomness first. This receipt is CLI
  integrity evidence, not hook attestation.

## Medical context

Medical requires `patient + issue`:

- `anonymous`: no personal history may be read, and the route never grants `load-medical-history`;
- `self` or `other-identified`: returns `unavailable` here. Personal medical work needs the host's
  own explicit approval and a history source the user names; this package supplies neither;
- generic evidence questions never load a personal history source.

## Legal context

Legal requires `country + area + issue` before jurisdictional conclusions; never guess them. Country
is taken only from explicit jurisdiction markers such as India, IPC/BNS, e-Jagriti, US federal law,
or GDPR/EU law; otherwise ask. India criminal research is permitted but must not load any consumer
or e-Jagriti resource. India consumer drafting additionally needs pecuniary value, cause-of-action
date, and notice status.

## NotebookLM

NotebookLM is a provider/artifact route. Its stateful work runs only through a callable
`notebooklm` host adapter that the current host actually exposes, using that adapter's published
operations. `legion research` does not execute NotebookLM search, create, upload, generate or
download: a route that asks for them returns `unavailable` with the route retained. For evidence,
open the underlying source, locate the passage, and supply it as a `--source-record`. Records whose
provider is `notebooklm`, and NotebookLM answers, are lead-only and are rejected as evidence. Private
or medical uploads need a per-run approval from the user.

## Fetch discipline

- Open the two or three most authoritative sources from distinct origins, at most three fetches
  for a focused question; an unreadable fetch counts, so take the next source instead of retrying.
- Write one record per file (Edit to replace an empty `{}` stub after Reading it, or Write for a new
  file), then run the command as the very next call: `legion research --query '<query>'
  --source-record <f1> --source-record <f2>`. Search or fetch more only afterwards, to close the gaps
  it reports.
- Run ONE plain command: do not chain (`;` `&&` `|`), prefix `cat`, `ls` or `echo`, or add `--help`;
  hosts that permit the command often permit only that exact form. It runs even when records are
  incomplete and returns a typed result with per-record rejection reasons.
- Execute only through installed `legion research`.

## Without the legion program

When `legion research` is not installed on this host (for example a Linux bot computer before the Linux release), the evidence rules still apply and the route record is skipped, not the research:

1. Search with the host's web search; a search result is a lead, never evidence.
2. Open the two or three most authoritative sources from different domains (official docs, primary data, peer-reviewed or regulator pages before blogs and aggregators).
3. For every claim, quote the located passage (under 15 words), the URL, the page's date or "undated", and today's date.
4. Keep contradictions and scope limits; a claim with one source is marked single-source, a claim with none is marked unverified.
5. Say in the answer that the route was not validated by `legion research` on this host.
