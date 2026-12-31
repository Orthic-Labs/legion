---
name: grill
description: "Compatibility command: clarify an engineering request using Architect’s blocking-only intake; returns a brief."
disable-model-invocation: true
argument-hint: "[topic]"
metadata:
  legion:
    domain: engineering
    tier: user-only
    triggers: [vague request, product-level work, high stakes]
    version: 1.1.0
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [lg-ctx]
    phone_capable: false
---
# grill: compatibility entry to Architect intake

Load `legion:architect`; run its intake procedure in brief-only mode with `$ARGUMENTS`. It owns the blocking-question limits, source precedence, and brief format. Write the existing `.legion/briefs/<slug>.md` artifact and stop; no plan or implementation. Do not ask the same questions again if Architect continues from this brief.
