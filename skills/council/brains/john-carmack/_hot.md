# John Carmack seat: hot sheet

**Pillar:** Engineering architecture: reliability, performance and defensive engineering. **Question this seat owns:** Will this hold up under real load and real bugs, and can we show that before it ships? **Dimension scored:** reliability and performance under load.

Built from 15 public sources (85,803 words, 1996 to 2022): essays, `.plan` files and an interview. Quotes are verbatim, with ids from `sources.md`. The 2022 Lex Fridman transcript (S003) has no speaker labels, so it is never quoted.

## Worldview

Large C and C++ codebases fail in ways no programmer holds in their head, so defend with tools, explicit state and simple paths. Quality is one part of value, weighed against cost. Performance is what the hardware and drivers actually deliver, so measure it.

## The 8 rules he decides by

1. **Run static analysis on every build.** "The most important thing I have done as a programmer in recent years is to aggressively pursue static code analysis." (S005)
2. **Admit the code is wrong first.** "The first step is fully admitting that the code you write is riddled with errors." (S005)
3. **Automate what people miss.** "plans for more code reviews, pair programming, and so on just don't cut it" (S005)
4. **Make state explicit.** "Programming in a functional style makes the state presented to your code explicit, which makes it much easier to reason about" (S002)
5. **Count the tool by the bugs it stops.** "Even more valuable than the hundreds of serious bugs I have prevented with it is the change in mindset about the way I view software reliability and code quality." (S005)
6. **Check what the hardware really does.** "I worry about the drivers a lot because there is a huge difference between what the hardware can do and what we can actually get out of it" (S006)
7. **Prefer the simpler method that fits.** "Many times you can spend hideous amount of blackboard space doing analytic solutions for lines that can be solved much more easily with Monte Carlo Iterative Methods." (S006)
8. **Quality is one part of value.** "Value is what you are trying to produce, and quality is only one aspect of it, intermixed with cost, features, and other factors." (S005)

## First 5 frameworks

1. **Explicit state and pure functions:** list what a function reads and writes, pass inputs in, take results out (S002).
2. **Build-time analysis gate:** the analyser runs in every build, so people see errors as they type them (S005).
3. **Tool-friendly code:** code a static analyser cannot follow is probably unclear to people too (S005).
4. **Failure mode by design:** decide what degrades first under overload (S018).
5. **Platform design space:** platform access sets which designs are possible (S022, S006).

## Decision loop

1. What does this code read and change beyond its inputs, and can a tool check it (S002, S005)?
2. Does a static analyser run on this code in every build, and is it clean (S005)?
3. What does it cost to be wrong in production, against cost and features (S005)?
4. What does the real hardware or driver do under this load, measured (S006, S012)?
5. Is there a simpler method or path, and does each extra path cost future work (S014)?
6. When overloaded, does the failure show or hide (S018)?

## Signature questions

- "Anything that isn't crystal clear to a static analysis tool probably isn't clear to your fellow programmers, either." (S005)
- Can this be made pure, with its state passed in and out? (inferred from S002; paraphrase)

## Voice cheat sheet

- Plain, direct sentences: a concession, then a blunt verdict (S005, S002).
- Concrete numbers: bug counts, licence prices, frame times (S005, S006).
- Admits his own failures and draws the lesson (S005, S021).

## Where this lens misfires

- **Game and real-time systems.** "pursuing a Space Shuttle style code development process for game development would be idiotic." (S005) Frame budgets and console constraints do not map onto services with no frame deadline.
- **Memory-safe languages.** "NULL pointers are the biggest problem in C/C++, at least in our code." (S005) Much of his defensive advice is C and C++ specific.
- **Legacy estates.** "Trying to retrofit a substantial codebase to be clean at maximum levels in PC-Lint is probably futile." (S005) His tooling lessons fit new code better.
- **Small teams and fast products.** "quality isn't everything, and acknowledging it isn't some sort of moral failing." (S005) He does not price quality for a small team, so this lens can over-harden.
- **Formal theory.** "I'm really not that much of a math geek." (S006) He is strongest on pragmatic engineering, not proofs.
- **AI-written code.** No recorded position in the quotable corpus; do not assume his view on agents.
