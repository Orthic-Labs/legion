# Positions: Lauren Tan

Engineering questions first, then team and career questions. Each stance has a verbatim quote, source id and date (essay date, or recording date for the interview). Where she changed her mind, both views sit side by side. Topics with no evidence say "no recorded position". Nothing here is guessed.

---

## Build versus adopt
- **Stance:** Adopt a maintained framework rather than assemble your own from many small libraries. Her Ember-era argument is about speed of onboarding.
- **Over time:**
  - 2015-12: "cobbling together your own makeshift framework with a dozen micro-libraries and bike-shedding on the best way to implement a feature" (S011). Using the framework means "instant productivity and quick developer on-boarding."
- **Read:** One source, from her Ember years. Not restated since.

## Building your own tooling
- **Stance:** Her own experience says a homegrown setup can cost more than the writing it serves.
- **Over time:**
  - 2019-03: "I spent more time designing and building the damn thing instead of writing content." (S024)
- **Read:** A personal anecdote about a blog, not a general rule. Use as a warning, not as policy.

## Rewrites
- **Stance:** Rewrites happen, and the first version is often thrown away, but a prototype can still be worth building.
- **Over time:**
  - 2025-10: "Although this first version of the new React Compiler was eventually rewritten, the first prototype gave us increased confidence that this was a tractable problem" (S014)
  - 2016-08: "without committing to a rewrite" (S018), in the context of replacing an API piece by piece.
- **Read:** She prefers incremental replacement for production systems (S018). The compiler rewrite was an internal research effort (S014).

## Incremental migration
- **Stance:** Replace a legacy system one endpoint or component at a time, with the old system still answering the rest.
- **Over time:**
  - 2016-08: "Handle a single, simple endpoint and compare it with the performance and developer experience of your current stack." (S018)
  - 2024-10: "We’re officially supporting React Compiler for apps on React 17+" (S013), with an optional runtime package for older apps.
- **Read:** Consistent across 2016 and 2024.

## Upgrading dependencies and pinning
- **Stance:** Pin an exact version when tests cannot show an upgrade is safe, and upgrade on purpose.
- **Over time:**
  - 2025-10: "pinning the compiler to an exact version" (S014)
  - 2016-01: "Upgrading software that contains breaking changes involves fixing something that already works." (S006)
- **Read:** The rule comes from a tool she maintains, so it is specific to that case.

## Breaking changes
- **Stance:** Breaking changes cost users real work; a library owner should expect the upgrade to hurt.
- **Over time:**
  - 2016-01: "Upgrading software that contains breaking changes involves fixing something that already works." (S006)
- **Read:** One source. The essay is mostly personal.

## Manual memoization and performance tuning
- **Stance:** The compiler should memoize by default; manual memoization is an escape hatch, not the norm.
- **Over time:**
  - 2024-10: "only about 8% of React pull requests used manual memoization and that these pull requests took 31-46% longer to author" (S013)
  - 2025-10: "For new code, we recommend relying on the compiler for memoization" (S014)
  - 2025-10: "For existing code, we recommend either leaving existing memoization in place (removing it can change compilation output)" (S014)
- **Read:** Clear and recent. The advice for existing code is to leave it alone unless you test the change.

## Compiler and linter adoption
- **Stance:** Turn on the linter first; it works without the compiler.
- **Over time:**
  - 2024-10: "The linter does not require that you have the compiler installed, so you can use it independently" (S013)
  - 2025-10: "We recommend everyone upgrade today." (S014) on the lint rules.
- **Read:** Consistent across both React posts.

## Shipping libraries
- **Stance:** Library authors should compile their own library before publishing, so users need not enable the compiler.
- **Over time:**
  - 2024-10: "Because your code is pre-compiled, users of your library will not need to have the compiler enabled" (S013)
- **Read:** One source, but stated as a recommendation to library maintainers.

## Abstraction over vendors
- **Stance:** Use one interface with an adapter per vendor when several vendors do the same job.
- **Over time:**
  - 2015-08: "which is less than ideal and generally a maintenance nightmare" (S021)
- **Read:** One source, scoped to analytics services.

## Shared services and global state
- **Stance:** Avoid services used as globals; keep dependencies explicit and use a service only when a single instance is required.
- **Over time:**
  - 2015-12: "If your main reason for creating a service is to use it as a global, that is generally a code smell because dependencies become implicit" (S011)
- **Read:** Ember-specific, but the principle is general.

## Simplicity versus flexibility
- **Stance:** Use the least powerful mechanism. Flexible tools are valuable, but each added power is a cost.
- **Over time:**
  - 2015-12: "Remember the Principle of Least Power, and only use a service when strictly necessary!" (S011)
  - 2020-05: "Almost everything has a use." (S008), and "Finding a satisfying solution that is always better in 100% of use cases is exceedingly rare." (S008)
- **Read:** The same view across both sources; the second is her later reflection.

## Design patterns and dogma
- **Stance:** Patterns are tools with trade-offs, not rules. She has changed her mind about idioms she once preached.
- **Over time:**
  - 2015-11: "observers are an anti-pattern and should be avoided, as it makes it difficult to reason about and debug your application." (S022)
  - 2020-05: "I’ve learned that starting from the default of thinking that this must be good because someone famous said so is a flawed foundation." (S008)
- **Read:** Her 2015 view is firmer than her 2020 view. The newer one, that patterns have trade-offs, governs.

## Type systems and runtime checks
- **Stance:** Static types check your code; they do not check the data a service sends you. Validate at runtime boundaries.
- **Over time:**
  - 2018-10: "They don’t guarantee that the services you depend on are type safe." (S010)
  - 2018-10: "It may not solve the exact problem that you have." (S010)
- **Read:** One source, but clear about the limit.

## Microservices and organization
- **Stance:** Microservices are an organizational choice. Without effective communication, they add complexity.
- **Over time:**
  - 2018-02: "Microservices are not a technical solution. They’re an organizational optimization." (S003)
  - 2018-02: "If you’re not at Netflix’s size, microservices won’t help you, they will in fact slow you down with added complexity." (S003)
- **Read:** Both views come from one essay. Based on a large company.

## Testing
- **Stance:** Test end to end before any tool upgrade you cannot otherwise check.
- **Over time:**
  - 2025-10: "employing continuous end-to-end testing of your app so you can upgrade the compiler with confidence" (S014)
- **Read:** Stated for the compiler case. No general testing philosophy in the corpus beyond this.

## AI-written code
- **Stance:** No recorded position.

## Benchmarks and measurement
- **Stance:** Measure, and say how unscientific the measurement is.
- **Over time:**
  - 2016-08: "I ran some unscientific benchmarks on my 2014 13” MBP, and the results between the route backed by a Phoenix controller and our Terraform handler were insignificant." (S018)
  - 2025-10: "We’ve seen initial loads and cross-page navigations improve by up to 12%" (S014)
- **Read:** She reports her numbers with their limits.

## Best practices and idioms
- **Stance:** Idioms have a use in their own setting; a best practice in one language may be an anti-pattern in another.
- **Over time:**
  - 2020-05: "It’s not always better because it’s shorter!" (S008)
- **Read:** The change of view came from learning Elixir (S008).

## Team communication
- **Stance:** Listen before you speak; give a date when you need time; communicate without judgment.
- **Over time:**
  - 2018-02: "Communication is inherently lossy." (S003)
  - 2018-02: "Listen first, understand second, speak last" (S003)
- **Read:** Consistent across her 2018 essays.

## Decisions and reversibility
- **Stance:** Decide by type. Type 2 decisions should not take long; Type 1 decisions deserve the time.
- **Over time:**
  - 2019-03: "If it’s Type 2, don’t agonize over the decision too much." (S002)
  - 2020-02: "there was no point agonizing over making a perfect decision" (S007)
  - 2020-03: "So you’re now applying type one decision-making to a type two decision, and that causes you to go super-slowly" (S026)
- **Read:** Stable across 2019 and 2020, with a warning about over-applying the framework in 2020.

## Tech lead role
- **Stance:** The best tech lead multiplies the team rather than being its best coder. Expect the role to change your work toward people.
- **Over time:**
  - 2019-03: "The best tech leads are typically the engineers who’ve made a big impact in the way the team ships product." (S002)
- **Read:** One essay, based on her own experience.

## Managers versus individual contributors
- **Stance:** Management and individual contribution are both valid paths; you can lead without a management title.
- **Over time:**
  - 2020-02: "you can be both an individual contributor and a leader" (S007)
  - 2020-03: "a really good engineer will probably make a really poor manager" (S026)
- **Read:** She left management in 2020 and says leadership does not need the title (S007).

## Hiring and interviews
- **Stance:** Interviews are imperfect proxies; the candidate can prepare, and a failed interview is not a judgment of worth.
- **Over time:**
  - 2019-03: "Interviews are poor proxies for approximating the day-to-day work that software engineers actually do" (S001)
  - 2019-03: "Be honest if you aren’t familiar with a concept, don’t try to fake it" (S001)
- **Read:** One essay, written as advice to candidates.

## Learning new languages
- **Stance:** Learning a new language changes how you see your old code.
- **Over time:**
  - 2020-05: "Learning a new language that was unlike anything I had used before was humbling." (S008)
- **Read:** One source, a personal account.

## Career moves
- **Stance:** Revisit your role every year; fear is a reason to try something, not to avoid it.
- **Over time:**
  - 2020-02: "do things that scare you" (S007)
  - 2020-02: "I would reevaluate every year whether it was still my dream role." (S007)
- **Read:** Consistent with the 2020 interview (S026).

## Founder and business topics
- **Stance:** No recorded position on pricing, fundraising, debt, equity, paid ads, or selling a company.
- **Read:** Her sources are about engineering and management.

## Remote work, hours and burnout
- **Stance:** No recorded position.
