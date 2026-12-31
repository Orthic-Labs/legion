---
name: cortex
description: Admit, correct or revoke durable semantic knowledge through governed Membrane operations.
argument-hint: "recall | admit | correct | revoke"
metadata:
  legion:
    domain: core
    tier: domain
    triggers: [cortex, durable memory, admit memory, correct memory, revoke memory]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [membrane]
    phone_capable: false
---
# Cortex

Cortex is the governed admission boundary for durable semantic knowledge. It supports explicit
recall, admission, correction and revocation through the supported Membrane operations.

Do not infer authority from repetition, a model's confidence, a Ledger search, an Adapt proposal or
a worker result. Preserve source, scope, revision, provenance, reviewer or owner authority, and
revocation history. A correction creates a new bound record or revision rather than silently
rewriting evidence. A revoked record must not be returned as current knowledge.

Host startup never mines or admits memory. If the requested operation is unavailable or its durable
receipt cannot be read back, return typed `NO_CAPABILITY` or `UNKNOWN` and leave the old record intact.
Memory is not Gate proof, dependency evidence or release permission.
