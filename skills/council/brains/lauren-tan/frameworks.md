# Frameworks: Lauren Tan

16 frameworks, roughly most-used first. "Sources" counts distinct sources where the idea appears (ids listed). Names are hers where she named them; otherwise a short descriptive name marked *(unnamed)*. The how-to-score lines are guidance built from her stated rules, not quotes.

---

## 1. Type 1 and Type 2 decisions
- **What it is:** A split of decisions by reversibility. Type 1 is hard or impossible to undo; Type 2 is easy to undo.
- **Parts:** Type 1 examples: quitting a job, selling a company. Type 2 examples: a new language, a talk, a promotion. Ask the manager which type a decision is.
- **When to use:** Any choice where the team is hesitating. Match the time spent to the type.
- **How to score (guidance):** Type 2 decisions get a fast yes or no with a review date. Type 1 decisions get written trade-offs and a second opinion. Using Type 1 effort on a Type 2 decision is a named failure mode (S026).
- **Quote:** "Type 1 decisions are usually irreversible (or at least extremely difficult to reverse)." (S002)
- **Sources:** 3 (S002, S007, S026)

## 2. Incremental replacement behind a gate *(unnamed; she calls the plug "terraforming")*
- **What it is:** Replace a legacy system one endpoint or component at a time, forwarding the rest to the old system.
- **Parts:** A router or plug handles the endpoints you have moved; everything else goes to the legacy API. Benchmark the new piece against the old before moving more.
- **When to use:** The old system must keep working and a full rewrite is not affordable.
- **How to score (guidance):** High if one endpoint can move and be measured in isolation; low if the change needs everything to move at once.
- **Quote:** "With Terraform, trying out Phoenix on your current API is almost risk-free." (S018)
- **Sources:** 1 (S018)

## 3. Incremental adoption with compatibility checks and rollout tooling
- **What it is:** Turn a compiler or tool on in an existing codebase at the owner's pace, checking compatibility first.
- **Parts:** Gating strategy, compatibility checks, rollout tooling, then a stated target version.
- **When to use:** Any upgrade to a build tool or compiler that changes generated code.
- **How to score (guidance):** Strong when there is a gate and a pinned version; weak when the change ships everywhere at once.
- **Quote:** "If you’re maintaining an existing application, you can roll out the compiler at your own pace." (S014)
- **Sources:** 2 (S013, S014)

## 4. Pin the version without test coverage *(unnamed)*
- **What it is:** Pin an exact tool version when tests cannot show that an upgrade is safe, and upgrade by hand.
- **Parts:** Exact version pin, manual upgrade, a check that the app still works, and end-to-end tests before each upgrade.
- **When to use:** Any tool whose output can change behaviour in ways the type system or linter cannot see.
- **How to score (guidance):** Pin when test coverage is thin; a semver range is acceptable only with strong end-to-end coverage (S014).
- **Quote:** "pinning the compiler to an exact version" (S014)
- **Sources:** 1 (S014)

## 5. Data down, actions up
- **What it is:** One-way data flow: parents pass data down, children send actions up, and components do not mutate data they receive.
- **Parts:** One-way bindings by default; explicit closure actions; no mutation in components; side effects isolated in known places.
- **When to use:** Any UI where changes cascade or the source of a change is unclear.
- **How to score (guidance):** High if every state change has one traceable source; low if components write to shared state directly.
- **Quote:** "Components should not mutate data directly" (S022)
- **Sources:** 2 (S011, S022)

## 6. Principle of Least Power
- **What it is:** Use the least powerful mechanism that does the job. In Ember, a shared service is a global, so use one only when a single instance is required.
- **Parts:** Ask whether a service is needed; if it is only a global, expose data and actions through interfaces; keep dependencies explicit.
- **When to use:** Any time a shared singleton or global is proposed.
- **How to score (guidance):** Single instance required (cart, flash messages, activity feed) means a service fits. A convenience global means it does not.
- **Quote:** "Remember the Principle of Least Power, and only use a service when strictly necessary!" (S011)
- **Sources:** 1 (S011)

## 7. Adapter pattern over vendor APIs
- **What it is:** One client API for several analytics or service vendors, with a small adapter per vendor that translates calls.
- **Parts:** Client (the service), adapter (per vendor), adaptee (the vendor library); a standard contract for adapters; lookup by name; each adapter implements init and teardown.
- **When to use:** Three or more vendors with similar intent but different APIs.
- **How to score (guidance):** Strong when the same event goes to several vendors; weak for a single vendor.
- **Quote:** "which is less than ideal and generally a maintenance nightmare" (S021)
- **Sources:** 1 (S021)

## 8. Strongly typed graph (end-to-end type coverage)
- **What it is:** A proposal to carry types from backend services through the client, so a field change shows up in the editor. She calls it an exploration.
- **Parts:** gRPC or Thrift, GraphQL, and TypeScript or Flow across the stack; a schema the editor can subscribe to.
- **When to use:** Large microservice organizations where data must agree across teams.
- **How to score (guidance):** Useful for compile-time agreement; not a runtime guarantee. Pair with runtime validation at the boundary.
- **Quote:** "They don’t guarantee that the services you depend on are type safe." (S010)
- **Sources:** 1 (S010)

## 9. Listen first, understand second, speak last
- **What it is:** A meeting rule: let others speak first so you hear every view before you state your own.
- **Parts:** Listen, then ask to understand the reasons, then speak last.
- **When to use:** Design reviews and any decision where the team must commit to it.
- **How to score (guidance):** Use when you will decide later and need buy-in; skip when a single captain must decide in minutes.
- **Quote:** "Listen first, understand second, speak last" (S003)
- **Sources:** 1 (S003)

## 10. Informed captain and disagree-and-commit
- **What it is:** In a high-trust team, one person decides when the decision is theirs, after listening; the team then commits.
- **Parts:** Gather views; the informed captain decides; everyone commits; no waiting for consensus.
- **When to use:** Decisions that must not stall; teams where trust is high.
- **How to score (guidance):** Strong when trust is high and the captain is confident; weak when it is not.
- **Quote:** "we don’t wait for consensus. We disagree, and we commit." (S003)
- **Sources:** 1 (S003)

## 11. Non-violent communication (her four-step frame)
- **What it is:** A way to raise a concern without judging the person. Observation, feeling, need, request.
- **Parts:** State the observed fact; state how you feel; state the need; make a specific request.
- **When to use:** Code review or feedback where judgment is about to leak in.
- **How to score (guidance):** Use when the concern is a fact about work; the request should be specific and open to new information.
- **Quote:** "It’s a simple framework" (S003)
- **Sources:** 1 (S003)

## 12. Commit to commit
- **What it is:** When you need time to decide, say so and give a specific date for the answer.
- **Parts:** Acknowledge the request; give a specific date; follow up on that date; keep the window short.
- **When to use:** Any request you cannot answer immediately, from a customer, a peer, or your manager.
- **How to score (guidance):** Strong whenever a date can be kept; a vague "I’ll get back to you" fails.
- **Quote:** "Commit to commit, then follow up quickly." (S004)
- **Sources:** 1 (S004)

## 13. Force multiplier (tech lead)
- **What it is:** The best tech lead makes the people around them better, not just writes more code.
- **Parts:** Organizational and leadership skill; tooling that helps other engineers; a hybrid role with little formal authority.
- **When to use:** Deciding whether a strong engineer should take the tech lead role.
- **How to score (guidance):** Test for a force multiplier by asking whether the team ships faster with this person present (inferred from S002).
- **Quote:** "You’re a hybrid engineer and leader who has to manage a small team, without much authority." (S002)
- **Sources:** 1 (S002)

## 14. Trade-off balancing (engineering to management)
- **What it is:** The engineering habit of weighing trade-offs carries over to management decisions, such as hiring and letting someone go.
- **Parts:** Name the trade-offs on both sides; accept that there is no perfect answer; match the framework to the decision type.
- **When to use:** Hiring, firing, team design.
- **How to score (guidance):** Use the decision type first; then list the trade-offs (S026).
- **Quote:** "I think one of them, in my mind, that is the most useful, is balancing trade-offs." (S026)
- **Sources:** 1 (S026)

## 15. Rules of React as the contract for memoization *(unnamed)*
- **What it is:** The compiler checks code against the Rules of React and memoizes only what those rules let it safely memoize.
- **Parts:** Validation passes that flag rule breaks; automatic memoization after the checks; the linter can be used without the compiler.
- **When to use:** Any codebase where the compiler is adopted.
- **How to score (guidance):** Fix rule violations first; they often expose latent bugs (S014).
- **Quote:** "These passes encode the Rules of React" (S014)
- **Sources:** 2 (S013, S014)

## 16. Measure manual memoization cost *(unnamed)*
- **What it is:** Her team measured whether hand-written memoization helped or hurt productivity before they built the compiler.
- **Parts:** Count pull requests that use manual memoization; compare authoring time with a statistical control.
- **When to use:** Evaluating a tool that claims to remove hand work.
- **How to score (guidance):** Count the rate and the cost; do not assume it.
- **Quote:** "This confirmed our intuition that manual memoization introduces cognitive overhead" (S013)
- **Sources:** 1 (S013)
