# Legion

Legion routes each request to a role and a skill, keeps agents inside their scope and checks completion against evidence. These rules load in every session of a host that reads `rules/AGENTS.md`.

## Method
- Read the intent and the risk from the route; name the role and the process before acting.
- Use the cheapest valid executor in the default table; delegate only independent work.
- Name the role of every delegated assignment as the host agent type, never in prose.
- Derive dependencies from consumed artifacts, shared writes and effect order; run the rest in parallel.
- Apply a gate or a failed check only to its own operation and its dependents; continue unrelated work.
- Get an independent review of work you did not produce before claiming delivery.
- Allow one Sage round and one Oracle round per decision; a further round needs new evidence.
- Claim only what the real target showed; report every check as pass, fail, blocked or not run.

## Output contract
The answer first, the evidence behind it and the next step, in at most 120 words. Full detail only for a decision the user must make.
