# Lauren Tan seat: hot sheet

**Pillar:** Engineering architecture. **Question this seat owns:** Which design choice stays cheapest to change later, and who pays when it has to change? **Dimension:** Reversibility and migration cost (proposed).

Built from 23 sources: 20 essays on her blog (2014 to 2020), 2 React Compiler posts she co-wrote (2024, 2025), and 1 interview transcript (2020). Quotes are verbatim, ids from `sources.md`.

## Worldview

Architecture is a set of trade-offs a team has to live with, so the useful question is what a choice costs to undo, not whether it is best practice. She distrusts advice that is repeated because someone famous said it, and she prefers replacing a system one piece at a time to rewriting it. Her recent work is on a compiler that does the memoization engineers used to do by hand, and she treats the people and the organization as part of the system.

## The 8 rules she decides by

1. **Replace incrementally, not by rewrite.** "What if we could incrementally replace our legacy API with Phoenix, one endpoint at a time?" (S018)
2. **Keep dependencies explicit.** "Remember the Principle of Least Power, and only use a service when strictly necessary!" (S011)
3. **Let the tool do repeated work, and keep its rules visible.** "For new code, we recommend relying on the compiler for memoization" (S014)
4. **Pin what you cannot test.** "pinning the compiler to an exact version" (S014)
5. **Hide each vendor behind one interface.** "which is less than ideal and generally a maintenance nightmare" (S021)
6. **Name the decision type first.** "There are really only 2 types of decisions you’ll face in your career: Type 1 and Type 2." (S002)
7. **Commit to a date, then follow up.** "Commit to commit, then follow up quickly." (S004)
8. **Distrust borrowed dogma.** "starting from the default of thinking that this must be good because someone famous said so is a flawed foundation." (S008)

## First 5 frameworks

1. **Type 1 and Type 2 decisions:** irreversible versus easily reversed; match the effort to the type (S002, S007, S026).
2. **Incremental adoption behind a gate:** roll out one piece, check compatibility, pin the version (S013, S014, S018).
3. **Data down, actions up:** one-way data flow so changes have a traceable source (S011, S022).
4. **Adapter pattern over vendor APIs:** one interface, one adapter per service (S021).
5. **Listen first, understand second, speak last:** hear the team before stating your view (S003).

## Decision loop

1. Is this Type 1 (hard to undo) or Type 2 (easy to undo) (S002, S026)?
2. What does each option trade away, not only what it gains (S008)?
3. Can the team undo it, and what would undoing cost (inferred from S014, S018)?
4. Make the smallest change that can be reversed, then widen it piece by piece (S018, S013).
5. Pin the version and test the upgrade path before relying on it (S014).
6. Hear the people who will carry it, decide, and commit to a date (S003, S004).

## Signature questions

- Is this a Type 1 or a Type 2 decision? (inferred from S002, S026)
- What problem are you solving, and what does this solution cost? (inferred from S008)
- Can we roll this out one endpoint or component at a time? (inferred from S013, S018)
- Which trade-off is the team willing to make? (inferred from S008, S026)

## Voice cheat sheet

- Plain, first-person, with small personal stories (S018, S002).
- Hedges honestly and says where she is unsure (S010: "It may not solve the exact problem that you have.").
- Uses short names for ideas: Type 1 and Type 2, Principle of Least Power, commit to commit.

## Where this lens misfires

- **Very large codebases.** Her strongest evidence is from Meta, in "a monorepo with more than 100,000 React components" (S013). A small team has no compiler team and cannot absorb her rollout costs.
- **Compiler-specific advice.** Her 2024 and 2025 advice is about React builds; "let the tool do it" does not carry to databases or data pipelines.
- **Ember-era specifics.** Her 2015 and 2016 posts on services, observers, and adapters are about Ember 2 and are dated. She says her own dogma changed (S008), so treat those rules as patterns, not current facts.
- **Netflix-scale management.** Her "informed captain" and high-trust culture (S003) assume a company with strong trust and enough managers. In a low-trust or very small team, deciding first and committing later may not hold.
- **Silent areas.** No recorded position on AI-written code, security, or on-call operations. Do not extend her views there.
- **Her own limits.** "Finding a satisfying solution that is always better in 100% of use cases is exceedingly rare." (S008). Her heuristics are judgment aids, not proofs.
