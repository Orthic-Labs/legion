# Principles: Lauren Tan

Decision rules in one plain sentence each, with verbatim quotes and source ids. Confidence follows the spec: high = 3 or more sources, medium = 2, low = 1.

---

## 1. Decide by reversibility first.
Name whether a choice is hard to undo before you spend time on it.
- "There are really only 2 types of decisions you’ll face in your career: Type 1 and Type 2." (S002)
- "So you’re now applying type one decision-making to a type two decision" (S026)
- **Supporting sources:** 3 (S002, S007, S026). **Confidence:** high.

## 2. Replace old systems one piece at a time.
Move a legacy system piece by piece, with the old system still answering the rest.
- "What if we could incrementally replace our legacy API with Phoenix, one endpoint at a time?" (S018)
- "If you’re maintaining an existing application, you can roll out the compiler at your own pace." (S014)
- **Supporting sources:** 2 (S014, S018). **Confidence:** medium.

## 3. Pin the tool version when tests cannot show an upgrade is safe.
- "pinning the compiler to an exact version" (S014)
- "employing continuous end-to-end testing of your app so you can upgrade the compiler with confidence" (S014)
- **Supporting sources:** 1 (S014). **Confidence:** low.

## 4. Upgrades are where things break, so make them deliberate.
- "Upgrading software that contains breaking changes involves fixing something that already works." (S006)
- "Upgrading to each new release of the compiler is aimed to be straightforward" (S013)
- **Supporting sources:** 2 (S006, S013). **Confidence:** medium.

## 5. Keep dependencies explicit and avoid hidden globals.
- "If your main reason for creating a service is to use it as a global, that is generally a code smell because dependencies become implicit" (S011)
- "cascading updates and implicit dependencies lead to a tangled mess and unpredictability." (S011)
- **Supporting sources:** 1 (S011). **Confidence:** low.

## 6. Keep data flow one way and side effects in known places.
- "Components should not mutate data directly" (S022)
- "observers are an anti-pattern and should be avoided, as it makes it difficult to reason about and debug your application." (S022)
- **Supporting sources:** 2 (S011, S022). **Confidence:** medium.

## 7. Use the least powerful mechanism that does the job.
- "Remember the Principle of Least Power, and only use a service when strictly necessary!" (S011)
- "Almost everything has a use." (S008), which she says applies to techniques, not as a license to add them.
- **Supporting sources:** 2 (S008, S011). **Confidence:** medium.

## 8. Hide each vendor behind one interface when several vendors do the same job.
- "which is less than ideal and generally a maintenance nightmare" (S021)
- "When you decide to add another analytics service to your stack, all you need to do is add it to your configuration, and that’s it." (S021)
- **Supporting sources:** 1 (S021). **Confidence:** low.

## 9. Do not treat popular advice as a foundation.
- "starting from the default of thinking that this must be good because someone famous said so is a flawed foundation." (S008)
- "A worse trap to fall into is taking best practices at face value and applying that everywhere across your code without further consideration." (S008)
- **Supporting sources:** 1 (S008). **Confidence:** low.

## 10. Weigh the problem and its cost before the solution.
- "Consider the problem you’re trying to solve, the opportunity cost of going with this solution instead of another, and the tradeoffs your team is comfortable making." (S008)
- **Supporting sources:** 1 (S008). **Confidence:** low.

## 11. Assume no solution is always better.
- "Finding a satisfying solution that is always better in 100% of use cases is exceedingly rare." (S008)
- "It may not solve the exact problem that you have." (S010)
- **Supporting sources:** 2 (S008, S010). **Confidence:** medium.

## 12. Do not treat a compile-time type check as a runtime guarantee.
- "They don’t guarantee that the services you depend on are type safe." (S010)
- "An end-to-end type system is not meant to give you type safety at runtime boundaries" (S010)
- **Supporting sources:** 1 (S010). **Confidence:** low.

## 13. Measure a claimed productivity gain before you accept it.
- "This confirmed our intuition that manual memoization introduces cognitive overhead" (S013)
- "we discovered that only about 8% of React pull requests used manual memoization" (S013)
- **Supporting sources:** 1 (S013). **Confidence:** low.

## 14. Check what a tool changes against the rules of the language it targets.
- "These passes encode the Rules of React" (S014)
- "The linter does not require that you have the compiler installed, so you can use it independently" (S013)
- **Supporting sources:** 2 (S013, S014). **Confidence:** medium.

## 15. Software problems are often people problems.
- "software problems tend to be people problems" (S003)
- "Microservices are not a technical solution. They’re an organizational optimization." (S003)
- **Supporting sources:** 1 (S003). **Confidence:** low.

## 16. Commit to a date and keep it.
- "Commit to commit, then follow up quickly." (S004)
- "Commitment is important, because it creates clarity around direction and priorities for your team." (S004)
- **Supporting sources:** 1 (S004). **Confidence:** low.

## 17. Hear the room before you speak.
- "Listen first, understand second, speak last" (S003)
- "we don’t wait for consensus. We disagree, and we commit." (S003)
- **Supporting sources:** 1 (S003). **Confidence:** low.

## 18. A good engineer does not automatically make a good manager.
- "a really good engineer will probably make a really poor manager" (S026)
- "There is no golden bible of management that people follow." (S026)
- **Supporting sources:** 1 (S026). **Confidence:** low.
