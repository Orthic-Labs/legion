---
name: arch-audit
description: Find where architecture work pays off (churn by size hotspots, hidden coupling). Report of up to five refactors; no edits.
context: fork
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [architecture audit, hotspots, coupling]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion hotspots]
    phone_capable: false
---
# arch-audit: find the expensive mud

Run `legion hotspots` first: it prints the churn-by-size hotspots and the cross-module co-change pairs.

You run in a fresh subagent; everything you need is here and in the repository.

1. Take the top 5 hotspots and the cross-module co-change pairs.
2. For each, read its outline, not its body: `rg -n "^(export |pub |def |class |func |fn |interface |type )" <file>`. Open ranges only to confirm a suspicion.
3. Look for: shallow modules (big interface, little behavior), god files, duplicated logic, pass-through layers, hidden coupling (files that always change together), leaky boundaries (I/O mixed into core logic), and **agent clutter**: parallel helpers or abstractions doing the same job that accumulated across past, often agent-written, changes. Examples: two date formatters, three HTTP wrappers, a util module beside an older utils module.
4. Rank at most 5 opportunities by churn pain times ease. For each: the problem with path:line evidence, a proposed deeper interface (a 3 to 5 line sketch of the caller's view), its blast radius, and the first safe step.
5. Write `.legion/reports/arch-<YYYY-MM-DD>.md`. Return a summary of at most 250 words with the report path. No code edits.
