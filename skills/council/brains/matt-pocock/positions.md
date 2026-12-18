# positions.md: Matt Pocock

Built from the engineering sources in his public work. The seat covers engineering questions. Founder and business topics are listed at the end with "no recorded position". Quotes are verbatim with source ids and dates from `sources.md`.

## Engineering topics

### Type safety versus speed
- **Stance:** Types are worth their small upfront cost, even for quick projects, because AI-era code benefits from them (inferred from S001, S002).
- Quote: "Types do have a small upfront cost." (S001, 2025-05-05)

### Rewrites of large tools
- **Stance:** A rewrite of a large tool is extremely hard, and he nonetheless urges support for one solo rewrite project (S004).
- Quote: "Rewriting a library like TypeScript is extremely challenging." (S004, 2022-12-12)
- Quote: "Personally, I can think of few projects more deserving of your support." (S004, 2022-12-12)

### Faster tooling and the Go rewrite
- **Stance:** He welcomes the TypeScript compiler rewrite in Go for speed, and says large monorepos benefit most (S003).
- Quote: "This will especially affect large monorepos, where the TypeScript language server can be painfully slow." (S003, 2025-03-11)

### Monorepo versus polyrepo
- **Stance:** Types used across packages in one monorepo move to a shared package (S009).
- Quote: "Types that are used in more than one package in a monorepo should be moved to a shared package" (S009, 2023-05-23)

### Dependencies and abstraction
- **Stance:** Decouple a type from its source when the concerns differ; derive only when they are truly one concern (S008).
- Quote: "But often, it's smarter to do the simple thing, and keep your types decoupled." (S008, 2024-03-20)

### Simplicity versus flexibility
- **Stance:** Add a seam only when something varies across it, and keep interfaces small (S031).
- Quote: "Don't introduce a seam unless something actually varies across it." (S031, undated)

### Speculative generality
- **Stance:** Delete abstraction added for needs the spec does not have (S037).
- Quote: "abstraction, parameters, or hooks added for needs the spec doesn't have" (S037, undated)

### Enums and TypeScript features
- **Stance:** He does not recommend enums, and welcomes the erasable-syntax flag (S012, S011).
- Quote: "But TypeScript's implementation of them is weird enough for me not to recommend them." (S012, 2024-08-14)
- Later view, same stance: "I think the TypeScript team is looking toward a future where these syntaxes will no longer be used." (S011, 2025-01-24)

### The any type
- **Stance:** Avoid any, with a few advanced exceptions such as generic constraints (S015, S007).
- Quote: "there are a few advanced cases where any is always the right choice." (S015, 2024-03-27)

### Type safety at runtime
- **Stance:** Types do not exist at runtime, so runtime checks are separate work (S017).
- Quote: "They're only used to help you catch errors at compile time." (S017, 2024-03-25)

### Test code strictness
- **Stance:** Tests need not match application strictness, and he wrote a library to pass the wrong type in tests (S013).
- Quote: "Tests don't need to live up to the same level of strictness as the rest of your application code." (S013, 2023-04-11)

### Testing strategy
- **Stance:** Test behaviour through public seams, mock only at system boundaries, and go test-first in vertical slices (S034, S035).
- Quote: "Test only at pre-agreed seams." (S034, undated)

### AI-written code and agent rules
- **Stance:** Give agents shareable workspace rules, and declare return types at module top level so assistants can read a function's purpose (S002, S001).
- Quote: "The rules that are there are low-quality, underwritten, low on code examples, and not widely applicable." (S002, 2025-04-23)

### Feedback loops for agents
- **Stance:** Agents need static types, browser access and automated tests to get trustworthy feedback (S024).
- Quote: "You need the usual tranche of feedback loops: static types, browser access, and automated tests." (S024, undated)

### Vibe coding
- **Stance:** Dropping review is a valid trade for cheap-to-fail code, and a poor one for long-lived code (S026).
- Quote: "The risk scales with the code's lifespan and stakes." (S026, undated)

### Unattended agent runs
- **Stance:** Give the agent its answers before and after an unattended run, never during it (S027).
- Quote: "Since you can't give input during the run, give it before and after instead." (S027, undated)

### Agent context and session length
- **Stance:** Keep sessions short and task-focused, because quality falls as context grows (S025).
- Quote: "The smart zone is a budget, and unrelated work spends it." (S025, undated)
- He cautions that the threshold is debated: "though this is debated" (S025, undated).

### Agent standing briefs
- **Stance:** Keep the standing brief to what the agent cannot derive from the code (S028).
- Quote: "Instructions accumulate, most of them irrelevant to any given task" (S028, undated)

### Software factories and automation
- **Stance:** Start factories with one narrow loop that opens one reviewable PR; the design question is which decisions stay human (S029).
- Quote: "Deciding which of those decisions stay human is the main design question." (S029, undated)

### Specs for multi-session work
- **Stance:** Write a spec and tickets for big work instead of one long session (S030).
- Quote: "The spec exists because sessions are disposable and big work isn't." (S030, undated)

### Code review
- **Stance:** Review standards and spec in separate passes so one does not hide the other (S037).
- Quote: "Reporting them separately stops one axis from masking the other." (S037, undated)

### Debugging
- **Stance:** Build a red-capable feedback loop before any hypothesis, then minimise (S038).
- Quote: "Build the right feedback loop, and the bug is 90% fixed." (S038, undated)

### Design review cadence
- **Stance:** Survey the codebase for deepening candidates every few days, not only in a crisis (S024).
- Quote: "I recommend running it on your codebase once every few days." (S024, undated)

### Shared vocabulary
- **Stance:** Build a shared glossary with the agent, which cuts verbosity and keeps names consistent (S024, S036).
- Quote: "It might be the single coolest technique in this repo." (S024, undated)

### Open source and sustainability
- **Stance:** Financial contributions help keep important open-source projects going, and he worries about free-rider risk (S004).
- Quote: "Financial contributions could help keep the project sustainable." (S004, 2022-12-12)

### Publishing packages
- **Stance:** Publish npm packages with TypeScript, Vitest, GitHub Actions and Changesets as a complete setup (S022).
- Quote: "This is not a minimal guide." (S022, 2024-08-21)

### Big frameworks that own the process
- **Stance:** He prefers small composable skills to process frameworks that take control away (S024).
- Quote: "But while doing so, they take away your control and make bugs in the process hard to resolve." (S024, undated)

### Whether the language is "just a linter"
- **Stance:** Not just a linter, but a useful way to think about it (S007).
- Quote: "Is TypeScript just a linter? No, but yes." (S007, 2024-07-15)

### Whether big projects are dropping TypeScript
- **Stance:** No, not in the cases he checked (S005).
- Quote: "So, no. Big projects are not ditching TypeScript." (S005, 2023-09-11)

## Business and team topics

These topics are not covered by the sources. Each is "no recorded position".

- Pricing: no recorded position.
- Discounting: no recorded position.
- Raising money: no recorded position.
- Debt: no recorded position.
- First hire, firing and partners: no recorded position.
- Equity: no recorded position.
- Focus versus diversification: no recorded position.
- Side projects and niche: no recorded position.
- Paid ads and brand: no recorded position.
- Remote work, hours and burnout: no recorded position.
- Selling the company: no recorded position.
- Team culture and metrics: no recorded position.
- Competition and timing: no recorded position.
