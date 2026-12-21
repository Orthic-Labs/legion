# Reasoning runtime

The host supplies fresh contexts. The CLI freezes assignments, validates results against source, groups findings, checks disproofs & reconstructs the report. Use [the host protocol](lens-subagents.md) for each stage.

Keep one assignment per lens & unit, one challenge per file & cause, and a separate reviewer for dependent observations. Record host capabilities & measured input limits. Never use a direct model endpoint, project command, persistent queue or lease as a substitute for an unavailable host. Keep a missing reviewer visible as a gap.

After interruption, inspect `review.json`, `reviews/`, `legion audit candidates <run>` & `legion audit groups <run>`. Complete missing assignments before starting a challenge. A stored response is immutable. After a source or scope change start a new ordinary run & use `legion audit units <new-run> --resume <old-run>`. Review newly planned assignments that have no matching record. Rechallenge the new groups. See [the manual](manual.md) for exact reuse conditions.
