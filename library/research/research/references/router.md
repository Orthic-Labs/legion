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

## What actually ships: `legion research`

The two-stage route/approve/grant flow and the medical/legal/scientific/technical/market
domain classifier described below were built as a Python prototype
(`src/lib/research-core/`) that is **not part of the installed plugin** — it never leaves
the source checkout and `SKILL.md` calls it retired. The only thing that ships and runs is
the native `legion research` command (`legion-research` crate). Its flags
are: `--query`, `--provider`, `--max-hits`,
`--source-record <record.json>` (host-opened evidence you supply), `--min-independent-providers`
(counted by source domain; `--allow-self-declared-independence` admits URL-less records by label),
`--domain`, and `--sensitivity` (defined in `engine/bins/legion/src/commands/research.rs`). A
complete ResearchRoute v2 can be supplied with `--route-json <route.json>`; its `subject.query`
must exactly match `--query`. Explicit `--domain` or `--sensitivity` values must agree with route
JSON. Route JSON is validated before source records are admitted.

**Domain and sensitivity flags:** `--domain` defaults to `general` and accepts `general`,
`market`, `technical`, `scientific`, `medical`, `legal`. `--sensitivity` defaults to `public`
and accepts `public`, `private`, `highly-sensitive`. The route is built with the values given
and validated (`ResearchRoute::host_injected_with` in
`engine/crates/legion-research/src/workflow.rs`); an undeclared value is refused. The CLI has
no query classifier, so the caller chooses the domain.

**Medical and legal routes require complete typed context.** Route JSON can supply an anonymous
medical subject with an issue, or a legal subject with ISO alpha-2 country, recognized area, and
issue. Personal medical routes still require their existing gate/history conditions. The native
command consumes host-opened source records and returns an evidence report; accepting a typed
route does not create approvals or perform its declared external/stateful effects. Unsupported
providers, corpus-management/artifact operations, and upload/artifact/patch/worker effects return
`unavailable` with the requested route retained in output. NotebookLM answers remain leads, not
evidence.

The sections below describe the prototype's query classifier and approval flow. The native CLI
does not classify queries or create approval receipts; callers provide typed context directly.

## Stage 1 — route only (prototype design, not shipped)

Resolve a typed route with `allowed_effects: []`. Stage 1:

- performs no sensitive read, search, fetch, upload, write, or worker spawn;
- never guesses a legal country, legal area, or missing issue;
- defaults generic medical questions to `patient.kind=anonymous`;
- records pending human gates and route-specific forbidden resources.

When context is missing, pass a small context JSON or ask one material clarifying question.
The frozen route is persisted in the run manifest.

## Stage 2 — approval resume and effect grant (prototype design, not shipped)

Approvals are separate receipts stored in the run manifest. Stage 2 reloads the frozen route;
it does not reclassify the prompt. Every pending gate must have an approval receipt and every
deterministic domain gate must pass before effects are granted.

## Medical context (prototype design, not shipped)

Medical requires `patient + issue`:

- `anonymous`: no personal history may be read;
- `self` or `other-identified`: explicit route approval plus a readable, project-configured history source;
- generic evidence questions never load the personal history source;
- personal questions may load the configured history only after the route freezes, and the route
  blocks rather than infers if no history source is configured.

## Legal context (prototype design, not shipped)

Legal requires `country + area + issue` before jurisdictional conclusions. Country is inferred
only from explicit jurisdiction markers such as India, IPC/BNS, e-Jagriti, US federal law, or
GDPR/EU law. Otherwise the route asks.

India criminal research is permitted but carries hard forbidden-resource patterns for every
consumer/e-Jagriti path. India consumer drafting additionally requires pecuniary value,
cause-of-action date, and notice status.

## NotebookLM

NotebookLM is a provider/artifact route. The supported stateful execution path is the callable
`notebooklm` host adapter, when that adapter is actually exposed by the current host; use only its
published operations. The installed native CLI accepts host-opened source records but does not
execute NotebookLM search, create, upload, generate, or download operations. For evidence
processing, open the underlying source and locate its supporting passage; submit it only as a
`--source-record` that passes current `legion-research` validation. Records labeled with provider
`notebooklm` and NotebookLM answers are lead-only. Private or medical uploads require a per-run
approval receipt. If no callable adapter is exposed, return the retained NotebookLM route as
`unavailable`, name the missing host capability, and make no execution claim.

## Route procedure (moved from SKILL.md)

- Flags: `--query` (required); `--domain` (`general` default, `market`, `technical`, `scientific`, `medical`, `legal`); `--sensitivity` (`public` default, `private`, `highly-sensitive`). The CLI does not classify the query; the caller chooses the domain. For complete typed medical or legal subject context, pass `--route-json <route.json>`; the route JSON must bind the same query, and explicit convenience flags must agree. Anonymous medical and jurisdiction-complete legal routes are reachable. Personal medical routes keep their history and approval gates; typed input grants no approvals and performs no stateful or external effects. See `references/route-schema.json`.
- Fetch order (fixed): (a) open the two or three most authoritative sources from distinct domains, at most three fetches in total; an unreadable fetch counts, so take the next source instead of retrying; (b) write one record per file with Edit (replace an empty `{}` stub after Reading it), or Write for a new file; (c) run the route as the very next call. Search or fetch more only after the route returns, and only to close the gaps it reports.
- Record rules: a record must contain the opened page's text, never a fetch error. Shape: `references/source-record.example.json`; unknown keys are rejected. Put the real page URL in `uri`; independence is counted from its domain, not from `provider`. Records without an http(s) URL are reported self-declared and do not meet the default requirement. `content_digest` (`sha256:` plus hex of `text`) and `byte_length` (UTF-8 byte count of `text`) are optional: omit both and the route computes them and flags `digestComputedByRoute`. Never invent either value; a present value that does not match `text` is rejected.
- Command form: run ONE plain command, binary path and flags exactly as the request or plan gives them: `legion research --query '<query>' --source-record <f1> [--source-record <f2> ...]`. Do not chain (`;` `&&` `|`), prefix `cat`, `ls` or `echo`, or add `--help`; hosts that permit the route often permit only that exact command. The command runs even when records are incomplete and returns a typed result (`unproven` with per-record rejection reasons); report it verbatim. `legion research --help` lists flags only, not record fields; do not run it to learn them.
- Execution: only through installed `legion research`; the Python product runtime is retired. Do not instruct a reader to run any `src/lib/research-core/**` script; it does not ship.
- NotebookLM: write a route JSON (`provider: notebooklm`, matching operation and effects) and run `legion research --query <q> --route-json <route.json>`; the typed `unavailable` result is the evidence. See `references/providers/notebooklm.md`.
- Verified assurance: domain verification, citation-support and DOI retraction checks. Corrections use native `issue-patch` and `apply-patch` steps; the run ID, canonical draft path and source hash are HMAC-bound to an existing key file, with an exact Read+Edit grant and bounded hunks. Create the key file from OS cryptographic randomness before invoking the CLI. This receipt is CLI integrity evidence, not hook attestation.

## Without the legion program (moved from SKILL.md)

When `legion research` is not installed on this host (for example a Linux bot computer before the Linux release), the evidence rules still apply and the route record is skipped, not the research:

1. Search with the host's web search; a search result is a lead, never evidence.
2. Open the two or three most authoritative sources from different domains (official docs, primary data, peer-reviewed or regulator pages before blogs and aggregators).
3. For every claim, quote the located passage (under 15 words), the URL, the page's date or "undated", and today's date.
4. Keep contradictions and scope limits; a claim with one source is marked single-source, a claim with none is marked unverified.
5. Say in the answer that the route was not validated by `legion research` on this host.
