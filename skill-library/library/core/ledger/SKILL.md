---
name: ledger
description: Retrieve exact authorized historical documents, transcript spans and run evidence with provenance.
argument-hint: "<scoped historical query>"
metadata:
  legion:
    domain: core
    tier: domain
    triggers: [ledger, historical evidence, provenance, prior receipt]
    version: 1.0.1
    effects: [source-read]
    host_requirements: [membrane]
    phone_capable: false
---
# Ledger

Ledger retrieves history. It is not runtime state, a dependency graph, a Gate receipt authority, or
a license to read all transcripts.

Require an explicit scope, source or repository, date or revision when relevant, and authorization
for the requested history. Return stable identity, provenance, availability and revocation state.
Distinguish missing, unavailable, redacted and empty results. Preserve exact document or receipt
references so another agent can inspect the same evidence. Ranking does not turn an observation into
proof.

Ledger history cannot grant execution, release, memory admission or downstream eligibility. Gate's
typed receipt remains authoritative for qualification. Cortex owns durable semantic admission. If
Membrane is unavailable, return typed `NO_CAPABILITY` and do not fabricate a local result.
