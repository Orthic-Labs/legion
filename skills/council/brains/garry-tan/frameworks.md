# Frameworks: Garry Tan

Built from the named rules in his gstack ETHOS and README, his GBrain documents, his essays and talks, and his interviews. Most-used first. Counts are the number of sources that name or use the framework.

## 1. Boil the Ocean (named)

- **What it is:** Cover the whole requirement with the least code. Completeness is measured in coverage, not in lines.
- **Parts:** Lakes first. Each lake is a boilable unit (full tests for a module, the full feature, the reachable edge cases, the real error paths). Flag unrelated multi-quarter work as separate scope.
- **Use when:** The complete version costs minutes more than the shortcut.
- **Score it (guidance from his text):** Full coverage of the requirement scores high. A shortcut that covers 90% of the requirement scores lower than a complete version of similar size.
- **Quote:** "Boil everything else." (S009)
- **Sources:** 2 (S009 names it; S013 mentions it)

## 2. Search Before Building (named)

- **What it is:** Know what exists before you decide what to build.
- **Use when:** Before any build-or-skip call.
- **Score it (guidance):** A one-liner that already does the job means the build case is weak. A complete version of something nobody has built is the strong case.
- **Quote:** "Search Before Building says: know what exists before you decide what to build." (S009)
- **Sources:** 1 (S009)

## 3. Subtract before adding (named: Clear Thinking, Fewer Moving Parts)

- **What it is:** Write the thesis plainly first, subtract, then choose the simplest mechanism that covers the requirement.
- **Use when:** A design is growing parts faster than it is solving problems.
- **Score it (guidance):** Count moving parts per requirement covered. Fewer parts for the same coverage is better.
- **Quote:** "Clear Thinking, Fewer Moving Parts says: write the thesis plainly first, subtract before adding, and choose the simplest mechanism that covers the requirement." (S009)
- **Sources:** 1 (S009)

## 4. Earn Its Place (named)

- **What it is:** Every part must show it helps, or have a dated plan to show it.
- **Use when:** Reviewing a feature, a skill, or a dependency.
- **Score it (guidance):** A part with neither evidence nor a dated plan is a removal candidate.
- **Quote:** "Earn Its Place says: every part shows it helps, or has a dated plan to." (S009)
- **Sources:** 1 (S009)

## 5. Thin harness, fat skill files

- **What it is:** Keep the code layer thin and deterministic. Put the intent and judgment in markdown skill files that agents run.
- **Parts:** A thin CLI or harness. Skill files with clear responsibilities. A library the agent reads. Tests on the skill as well as the code.
- **Use when:** Building agent workflows that must change without breaking.
- **Score it (guidance):** Share of logic in markdown versus code, and whether each skill has checks that let it change safely.
- **Quote:** "Thin CLI harness, fat skill files." (S015)
- **Sources:** 3 (S015, S017, S013 describe skills and the thin layer)

## 6. Skill packs ("skillify it")

- **What it is:** After a workflow works, capture the corrections as a reusable skill pack, so the next run starts with those lessons.
- **Use when:** A task has been done by hand or by an agent once and will recur.
- **Score it (guidance):** A capability that was a software project becomes markdown plus a little code. Count how many repeat uses the pack covers.
- **Quote:** "A skill pack has tests." (S017)
- **Sources:** 2 (S017, S013)

## 7. Complexity ratchet

- **What it is:** Agents write tests and documentation with the code. Each session leaves the system no worse than before.
- **Parts:** Automated tests, documented decisions, and eval scores, loaded into the next session's context.
- **Use when:** Adding agent-written code to a system that must stay reliable.
- **Score it (guidance from his number):** He sets the bar at 90% test coverage: "The unlock is 90% test coverage" (S016). Below that bar, the ratchet does not hold.
- **Quote:** "The result is what I call the complexity ratchet: a system that can only get better, never worse." (S016)
- **Sources:** 1 (S016)

## 8. Move fast where recovery is real

- **What it is:** Ship faster on bounded, detectable, reversible changes. Prevent irreversible user harm before shipping.
- **Parts:** First ask whether the damage can be undone. Then decide the speed.
- **Use when:** Choosing between a fast ship and a gated ship.
- **Score it (guidance):** Reversible and detectable: move fast. Irreversible: gate first. Unknown reversibility counts as irreversible.
- **Quote:** "Move faster when recovery is real." (S009)
- **Sources:** 1 (S009)

## 9. Evals as the moat

- **What it is:** For AI products, the ability to evaluate which models and prompts work across scenarios is the defensible part.
- **Use when:** Choosing a model, a prompt, or a product bet that depends on model behaviour.
- **Score it (guidance):** Does the team have a repeatable check that says the thing works for each scenario it claims?
- **Quote:** "That's actually turning out to be the moat for many startups." (S014)
- **Sources:** 1 (S014)

## 10. Demand before technology

- **What it is:** Engineering is rarely what kills a startup. Not making something people want does.
- **Use when:** Deciding what to build first.
- **Score it (guidance):** Evidence of demand from users outranks a technical plan.
- **Quote:** "the reason why the startup doesn't work is they don't make something people want." (S014)
- **Sources:** 2 (S014, S005)

## 11. Build a good but not perfect version yourself

- **What it is:** Learn the craft by building something rough and releasing it to users.
- **Parts:** Build it. Release it. Talk to users. Ask why they did or did not take to it.
- **Use when:** A founder without the technical skill needs to get a first version out.
- **Score it (guidance):** Users who stick with a rough version are the signal to keep going.
- **Quote:** "Build something and release it, release it to users and see if they stick with it." (S005)
- **Sources:** 2 (S005, S014)

## 12. Founders as product managers

- **What it is:** Everyone building now has to understand the product, because building is cheap.
- **Use when:** Deciding who owns the product call.
- **Score it (guidance):** Can the builder name the customer's goal and what would make them pay?
- **Quote:** "everyone's a PM now." (S014)
- **Sources:** 2 (S014, S005)

## 13. Do it later, do it by hand first

- **What it is:** Do the unscalable step now, to learn; automate or scale it later.
- **Use when:** A step seems to need a process or a team before it can start.
- **Score it (guidance):** Count how many reasons the team has for not starting. Each one is a candidate for a manual first run.
- **Quote:** "just do it later." (S014)
- **Sources:** 1 (S014)

## 14. Revenue per head

- **What it is:** Measure a team by output per person, and hire the few strong builders over functional layers.
- **Use when:** Sizing a team for a product or a function.
- **Score it (guidance):** The headcount he cites is 10 to 20 people for ten to twenty million dollars of revenue, from accelerator batches (S002). Use it as a benchmark for software businesses, not a rule.
- **Quote:** "instead of hiring an entire team of a thousand people just to do that one function" (S014)
- **Sources:** 2 (S014, S002)
