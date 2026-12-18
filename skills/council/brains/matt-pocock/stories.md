# stories.md: Matt Pocock

Stories and case studies he reuses, with the lesson he draws. Built from his articles, README and skill files. Ids are from `sources.md`.

1. **Sentry's slow React app.** A component-props pattern that extended HTML types made the TypeScript language server slow in a large monorepo. Switching to interfaces fixed it. Lesson: a common pattern can wreck performance, so measure before blaming the codebase size (S019).

2. **Turbo, Svelte and Drizzle and the "big projects ditching TypeScript" video.** Turbo dropped TypeScript, Svelte moved types into JSDoc and still runs tsc, and Drizzle was joking. Lesson: check each claim before you accept a trend (S005).

3. **Donny's solo rewrite of tsc (stc).** A single developer rewrote the type checker, inferring behaviour from test cases. Lesson: a rewrite of a huge, unspecified tool is an enormous ask for one person, and open-source work needs funding (S004).

4. **Vercel hiring the swc author.** Donny's open-source work on swc led to a job, which he cites as a reason to keep going. Lesson: open-source work can be rewarded when a company depends on it (S004).

5. **TypeScript's Go rewrite.** A 10x speedup for the compiler and language server, with no code changes needed. Lesson: type-checking speed matters most in large monorepos and in CI (S003).

6. **Deriving AvatarImageProps from User.** A component type derived from a database type became coupled to the file that held it. Decoupling let either move without touching the other. Lesson: decouple types that have different reasons to change (S008).

7. **Numeric enums with six keys.** A numeric enum produced both value-to-key and key-to-value entries, so Object.keys returned six keys for three members. Lesson: enums carry surprises that plain unions avoid (S012).

8. **Testing with a wrong type.** A test needed to pass a number to a function that expects a string, which forced a double assertion. He wrote shoehorn for that case. Lesson: tests need a first-class way to pass the wrong type (S013).

9. **Node 23 and erasable syntax.** Node's default TypeScript support only accepts erasable syntax, so the 5.8 flag disables enums and namespaces. Lesson: the team is moving TypeScript toward syntax that bundlers can erase (S011).

10. **Materialization cascade.** A glossary entry turned a long sentence about lessons in a course into a two-word term the agent could use. Lesson: a shared glossary cuts verbosity and keeps names consistent (S024).

11. **Dozens of requests for his Cursor rules.** Community rules were low quality, so he published his own set and asked for discussion. Lesson: shareable workspace rules and personal global rules should be kept apart (S002).

12. **Smart zone split.** An agent "nailed the first three components and just butchered the fourth." The fix was to compact and reload the plan, then let the next component land. Lesson: split the work across sessions at a natural boundary (S025).

13. **Vibe coding a login change.** A user ships a change, checks only that login still works, and misses what the diff does to logs or secrets. Lesson: behaviour checks miss what behaviour does not surface (S026).

14. **A cron job that fixes one lint rule a night.** The factory opens one reviewable PR each morning. Lesson: start a factory with one narrow loop and widen it once the PRs can be trusted (S029).
