# frameworks.md: Matt Pocock

Built from the engineering skills in his public repo, his AI Coding Dictionary entries and his Total TypeScript articles. Most-used first. Scoring lines are guidance drawn from his own thresholds and tests, labelled as such.

## 1. Deep module (named in his skills)

- **What it is:** A module with a lot of behaviour behind a small interface, placed at a clean seam (S031, S033).
- **Parts:** Interface (everything a caller must know, including invariants and error modes), implementation, seam.
- **When to use:** Designing or improving a module's interface, finding deepening opportunities (S033).
- **Scoring (guidance):** Count the methods and parameters a caller must learn, against the behaviour that sits behind them. Few methods with much behind them scores well.
- **Quote:** "a lot of behaviour behind a small interface, placed at a clean seam, testable through that interface." (S031)
- **Sources:** S024, S031, S032, S033 (4).

## 2. Deletion test (named in his skills)

- **What it is:** Imagine deleting a module. If complexity vanishes, it was a pass-through. If it reappears across callers, it was earning its keep (S031).
- **When to use:** Checking a suspected shallow module (S033).
- **Scoring (guidance):** Complexity that concentrates in one place after deletion is the signal he wants, and it counts in favour of keeping a module.
- **Quote:** "If complexity vanishes, it was a pass-through." (S031)
- **Sources:** S031, S033 (2).

## 3. Seam and adapter (named in his skills)

- **What it is:** A seam is the place where an interface lives, and an adapter sits at it and satisfies the interface (S031).
- **When to use:** Deciding where a seam goes, and whether a variation justifies one.
- **Scoring (guidance):** One adapter is a hypothetical seam, two adapters is a real one (S031).
- **Quote:** "One adapter means a hypothetical seam. Two adapters means a real one." (S031)
- **Sources:** S031, S032, S034 (3).

## 4. Design it twice (named in his skills)

- **What it is:** Produce three or more radically different interfaces in parallel, then compare them on depth, locality and seam placement (S032).
- **When to use:** After choosing a deepening candidate, before committing to an interface.
- **Scoring (guidance):** Prefer the design that concentrates behaviour and makes the default caller trivial. He asks for an opinionated recommendation (S032).
- **Quote:** "your first idea is unlikely to be the best." (S032)
- **Sources:** S032, S033 (2).

## 5. Vertical slices, tracer bullets (named in his skills)

- **What it is:** One test, one implementation, repeat, each test responding to what the last cycle taught (S034).
- **When to use:** Any feature or bug fix done test-first. Bulk tests written before implementation count as horizontal slicing, which he rejects (S034).
- **Scoring (guidance):** A slice is done when its test passes at the agreed seam. Refactoring waits for review (S034).
- **Quote:** "one test → one implementation → repeat" (S034)
- **Sources:** S034 (1), with S024 for the same loop in the README.

## 6. Red-green-refactor (named in his skills)

- **What it is:** Write the failing test first, then only enough code to pass it (S034).
- **When to use:** Building features or fixing bugs with a fast local test path.
- **Scoring (guidance):** Red must be seen before green. A test that never failed proves little (S034, S038).
- **Quote:** "Write the failing test first, then only enough code to pass it." (S034)
- **Sources:** S024, S034 (2).

## 7. Test only at pre-agreed seams (named in his skills)

- **What it is:** Before writing tests, write down the seams under test and confirm them with the user (S034).
- **When to use:** Any test plan, so effort lands on critical paths and complex logic.
- **Scoring (guidance):** For each proposed seam, give a one-line note on what it catches and what it misses (S034).
- **Quote:** "What's the public interface, and which seams should we test?" (S034)
- **Sources:** S034 (1).

## 8. Mock at boundaries (named in his skills)

- **What it is:** Mock external APIs, time, randomness and sometimes databases or the file system. Do not mock your own modules or internal collaborators (S035).
- **When to use:** Designing tests around a dependency.
- **Scoring (guidance):** Inject the dependency rather than creating it. Prefer one function per external operation over one generic fetcher (S035).
- **Quote:** "Prefer SDK-style interfaces over generic fetchers" (S035)
- **Sources:** S035 (1).

## 9. Feedback loop before hypothesis (named in his diagnosis skill)

- **What it is:** Build a tight, deterministic, red-capable pass/fail command before forming any hypothesis (S038).
- **When to use:** Any bug that is hard, intermittent or a performance regression.
- **Scoring (guidance):** The loop must be fast (seconds), deterministic and agent-runnable. No red-capable command means no next phase (S038).
- **Quote:** "Build the right feedback loop, and the bug is 90% fixed." (S038)
- **Sources:** S038 (1), with S024 for the same idea.

## 10. Minimise the repro (named in his diagnosis skill)

- **What it is:** Cut inputs, callers, config and steps one at a time, keeping only what is load-bearing (S038).
- **When to use:** Once the loop is red, before forming hypotheses.
- **Scoring (guidance):** Done when removing any remaining element turns the loop green (S038).
- **Quote:** "every remaining element is load-bearing" (S038)
- **Sources:** S038 (1).

## 11. Hypothesis ranking with a prediction (named in his diagnosis skill)

- **What it is:** Generate three to five ranked hypotheses, each stated as a prediction: if a named cause is right, changing a named variable makes the bug disappear, and changing another makes it worse (S038).
- **When to use:** After minimisation, before instrumenting.
- **Scoring (guidance):** A hypothesis with no prediction is discarded or sharpened (S038).
- **Quote:** "Wrong bug = wrong fix." (S038)
- **Sources:** S038 (1).

## 12. Derive or decouple (from his articles)

- **What it is:** Deriving a type couples it to its source. Decouple when the two have different reasons to change, derive when updates must ripple (S008).
- **When to use:** Choosing between Pick or Omit style derivation and a separate type.
- **Scoring (guidance):** Ask whether changes to one will need to ripple to the other. If yes, derive. If no, decouple (S008).
- **Quote:** "Are they so unrelated that coupling them could result in more work down the line? Decouple." (S008)
- **Sources:** S008 (1).

## 13. Types live with their use (from his articles)

- **What it is:** Colocate single-use types with their code. Move shared types to a shared location. Move types shared across a monorepo into a shared package (S009).
- **When to use:** Deciding where a type belongs in an app or monorepo.
- **Scoring (guidance):** Share a type across the smallest number of modules that need it (S009).
- **Quote:** "In other words, I share the type across the smallest number of modules that need it." (S009)
- **Sources:** S009 (1).

## 14. Two-axis review (named in his review skill)

- **What it is:** Review the diff against two axes run in parallel: Standards (repo conventions plus a smell baseline) and Spec (does the diff build what was asked). Report them side by side and never merge the rankings (S037).
- **When to use:** Reviewing a branch or PR before merge.
- **Scoring (guidance):** A change can pass one axis and fail the other. Report both (S037).
- **Quote:** "Reporting them separately stops one axis from masking the other." (S037)
- **Sources:** S037 (1).

## 15. Smell baseline (named in his review skill)

- **What it is:** A fixed list of code smells, each a labelled judgement call, not a hard violation. Examples: Feature Envy, Shotgun Surgery, Speculative Generality (S037).
- **When to use:** The Standards axis of review, when the repo documents nothing on that point.
- **Scoring (guidance):** A documented repo standard wins over the baseline (S037).
- **Quote:** "abstraction, parameters, or hooks added for needs the spec doesn't have" (S037), under Speculative Generality.
- **Sources:** S037 (1).

## 16. Smart zone budget (named in his AI dictionary)

- **What it is:** An agent is sharp early in a session and drifts into a dumb zone as context grows. Plan around the smart zone, not the window (S025).
- **When to use:** Deciding whether to clear, compact or split an agent session.
- **Scoring (guidance):** One task per session. Split work bigger than one smart zone at a natural boundary (S025).
- **Quote:** "The smart zone is a budget, and unrelated work spends it." (S025)
- **Sources:** S025, S030 (2).

## 17. Spec for multi-session work (named in his AI dictionary)

- **What it is:** A durable statement of goal, constraints, decisions and tickets, kept outside the context so fresh sessions can continue (S030).
- **When to use:** Any work that takes more than one context window of effort.
- **Scoring (guidance):** Write the spec, break it into tickets, run each in its own session (S030).
- **Quote:** "The spec exists because sessions are disposable and big work isn't." (S030)
- **Sources:** S030 (1).

## 18. Automated check and review as the gate (named in his AI dictionary)

- **What it is:** With no human reading the diff, automated checks and automated review are the only gate code passes through (S026, S027).
- **When to use:** Vibe-coded or AFK work, where nobody watches the run.
- **Scoring (guidance):** Failures that can be caught mechanically should fail fast (S027).
- **Quote:** "Vibe coding trades inspection for speed." (S026)
- **Sources:** S026, S027 (2).
