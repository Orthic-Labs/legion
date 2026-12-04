# Legion Stage 5 gap handoff

> 1.0.1 note: this record is kept as written. Its paths and names (`legion-hook`, `skills/<name>/`, `doctrine/`, `src/roster/`) are the 0.3.23 layout at `ee742afb` as of 2026-08-31. Retired and moved paths are mapped in `docs/legion-1.0/MIGRATION.md` and `docs/provenance/retirements.md`.

| Atom ID | Deficit | Scope / promotion | Recommended behavior | Evidence | Reuse disposition | Acceptance / qualification boundary |
|---|---|---|---|---|---|---|
| LEG-021 | Current canon is `UNKNOWN`/`LOCAL`; frozen current surface proves no executor-action normalizer or malformed-output correction consumer. | Existing `COMMITTED` atom; no new atom. | Parse → normalize → validate before effects; return parser-specific correction guidance; cap correction attempts; terminate malformed output explicitly; pass valid normalized action once. | `legion-stage3-reconciliation.md` SHA-256 `26cfa6026810abd213a17189008d50aeea825871116ca8608ae183ff571c4be1`; donor `swe-agent__swe-agent/sweagent/agent/agents.py#DefaultAgent.forward/forward_with_handling`. | `BEHAVIORAL_REIMPLEMENT` under MIT evidence in Stage 4 ledger. | Zero effects for malformed output; correction includes parser error + prior output; valid action reaches handler once; bounded limit yields explicit terminal failure; executor-neutral contract; focused tests + PUSHED qualification. |
