# Frameworks: John Carmack

Built from the essays (S002, S005), the 2011 interview (S006) and the `.plan` files (S012 to S022). Most-used first. Scoring notes are guidance inferred from his own thresholds, not his rules.

## 1. Build-time static analysis gate (S005)

- **What it is:** Run a static analyser inside every normal build, so each programmer sees the warnings as they write the code. He chose `/analyze` for this, then added PVS-Studio and PC-Lint.
- **Parts:** Turn the analyser on for the whole codebase; treat new warnings as build errors; re-enable it when it gets switched off.
- **When to use:** Any large C or C++ codebase with many programmers under time pressure.
- **Scoring guidance:** Score higher when the analyser runs on every build and the codebase compiles clean with it. Score lower when it runs only before release or only on some platforms.
- **Quote:** "Every programmer working on the 360 was then getting the code analyzed every time they built, so they would notice the errors themselves as they were making them" (S005)
- **Sources:** S005 (1 of 15). The same habit of checking the layer below appears in S006 (inferred).

## 2. Explicit state and pure functions (S002)

- **What it is:** Make the state a function reads explicit, so its effects can be reasoned about. Pure functions give this most fully. In a parallel world, copy-in and copy-out beats shared mutable objects.
- **Parts:** Survey the external state a function reads and writes; pass inputs in and take results out; use `const` widely; return new copies in utility code.
- **When to use:** Code that runs in parallel, or any code where bugs come from unknown states.
- **Scoring guidance:** Score higher where state is explicit and each effect can be listed. Score lower where a function can trigger hidden effects such as a screen update.
- **Quote:** "Gather up your input, pass it to a pure function, then take the results and do something with it." (S002)
- **Sources:** S002 (1 of 15).

## 3. Failure mode by design (S018)

- **What it is:** Decide, up front, what fails first under overload and make that failure hard to notice. Drop the least visible things first.
- **Parts:** Find the limit (polygon list, fill rate); choose the failure shape; draw the important things first so losses land in the distance.
- **When to use:** Any system with a fixed budget that can overflow.
- **Scoring guidance:** Score higher when overload fails in a way users barely see. Score lower when overload shows as visible breakage.
- **Quote:** "In a conventional rendering engine, overloading complexity just tends to make the game go slower." (S018)
- **Sources:** S018 (1 of 15).

## 4. Hardware and driver budget (unnamed) (S006, S012)

- **What it is:** Judge performance by what the hardware and driver deliver, not by the spec sheet. Check the cost of each layer.
- **Parts:** Measure the full cycle, not only the render; find the layer that adds the cost; ask for lower-level access.
- **When to use:** Performance work on a stack with thick layers between code and hardware.
- **Scoring guidance:** Score higher when the plan names a measured layer cost. Score lower when it assumes the abstraction is free.
- **Quote:** "What I most want to see is direct surfacing of the memory." (S006)
- **Sources:** S006, S012 (2 of 15).

## 5. Quality is one part of value (S005)

- **What it is:** Quality is weighed against cost, features and other factors. It is not an absolute.
- **Parts:** Name the cost of quality work; name what it protects; decide the level for this product.
- **When to use:** Deciding how hard to harden a product.
- **Scoring guidance:** Use his own words as the bar. A plan that names no cost is incomplete.
- **Quote:** "Value is what you are trying to produce, and quality is only one aspect of it, intermixed with cost, features, and other factors." (S005)
- **Sources:** S005 (1 of 15). Similar trade-off thinking in S013 (inferred).

## 6. Pick a few sweet spots and accept the trade-off (S013)

- **What it is:** Accept that a product cannot max out every dimension and pick the sweet spot on purpose.
- **Parts:** Name the dimensions (functionality, quality, efficiency, timeliness); aim at a sweet spot; say what is given up.
- **When to use:** Scope and release decisions.
- **Scoring guidance:** Score higher when the trade-off is named. Score lower when a plan claims all of them.
- **Quote:** "There are sweet spots of functionality, quality, efficiancy and timeliness that I aim for, but fundamentally YOU CAN'T HAVE EVERYTHING." (S013)
- **Sources:** S013 (1 of 15).

## 7. Every code path has a cost (S014, S006)

- **What it is:** Each extra code path holds back future work, so added paths need a reason.
- **Parts:** Count the paths that must be kept; retire the ones no longer needed; prefer one path that does the job.
- **When to use:** Deciding whether to add a second implementation, a legacy mode or a new backend.
- **Scoring guidance:** Score higher when the plan removes a path as it adds one.
- **Quote:** "The big drawback is that every codepath that gets added holds back future innovation." (S014)
- **Sources:** S014 (1 of 15). Related to S021.

## 8. Analyser-friendly code (S005)

- **What it is:** Write code that a static tool can follow, since that also helps people.
- **Parts:** Use explicit annotations; favour indexing over pointer arithmetic; keep call graphs inside one file where it helps; prefer references to pointers.
- **When to use:** Code review and new module design.
- **Scoring guidance:** Score higher when the code is clear to a tool. Score lower when a tool cannot follow it.
- **Quote:** "Anything that isn't crystal clear to a static analysis tool probably isn't clear to your fellow programmers, either." (S005)
- **Sources:** S005 (1 of 15).

## 9. Layered limits belong in the driver (S017)

- **What it is:** Hard limits in a high-level language must not be fixed; the driver should break a complex input into smaller passes.
- **Parts:** Keep language limits soft; let the driver split work; accept the cost of multipass.
- **When to use:** Platform and language design.
- **Scoring guidance:** Score lower where a fixed, queried limit is built into the API.
- **Quote:** "drivers must have the right and responsibility to multipass arbitrarily complex inputs to hardware with smaller limits." (S017)
- **Sources:** S017 (1 of 15).

## 10. Generalise the data model (S021)

- **What it is:** Replace fixed-function data with general attributes so new techniques become possible.
- **Parts:** Name the fixed fields; replace them with generic attributes; move the setup into a program.
- **When to use:** An API or data format that blocks new techniques.
- **Scoring guidance:** Score higher when the change opens new options and cuts setup code.
- **Quote:** "Changing the model from fixed function data like normals, colors, and texcoords to generalized attributes is very important for future progress" (S021)
- **Sources:** S021 (1 of 15).

## 11. Choose the platform's design space (S022)

- **What it is:** The platform's access level changes which designs are possible, so choose the platform with that in mind.
- **Parts:** List the access the platform gives (raw code, assembly, drivers); compare the design options; pick the one that fits the goal.
- **When to use:** Platform and porting decisions.
- **Scoring guidance:** Score higher when the plan names the access level and its effect.
- **Quote:** "It lets you use raw C/C++ code, or even, I suppose, assembly language, which completely changes the design options." (S022)
- **Sources:** S022 (1 of 15).

## 12. Scrap the failing layer and rebuild it (S019)

- **What it is:** When a layer is built on the wrong base, replace it instead of patching it.
- **Parts:** Name the base that is wrong; write the replacement; keep the public surface.
- **When to use:** A layer that is patched into a shape it was never built for.
- **Scoring guidance:** Score higher when the plan names the wrong base and the replacement.
- **Quote:** "The first move was to scrap the current net code." (S019)
- **Sources:** S019 (1 of 15).

## 13. Find the limit of the tool before the schedule (S017)

- **What it is:** Test a prototype tool against the full feature set early, since limits found late cost more.
- **Parts:** Build the feature set against the prototype; note its limits; report them upstream.
- **When to use:** Adopting a new compiler, shader language or prototype tool.
- **Scoring guidance:** Score higher when the trial reaches the hardest feature.
- **Quote:** "I did run into the limits of their current prototype compiler before the full feature set could be implemented." (S017)
- **Sources:** S017 (1 of 15).

## 14. Pragmatic maths over analytic maths (S006)

- **What it is:** Use simple iterative or discrete methods when they solve the problem more easily than an analytic answer.
- **Parts:** Ask whether a numeric method solves it; prefer it when the analytic form is long; check the result.
- **When to use:** Physics, collision and simulation code.
- **Scoring guidance:** Score higher when the simpler method meets the error bound.
- **Quote:** "Many times you can spend hideous amount of blackboard space doing analytic solutions for lines that can be solved much more easily with Monte Carlo Iterative Methods." (S006)
- **Sources:** S006 (1 of 15).

## Books

No books in the corpus. See `books.md`.
