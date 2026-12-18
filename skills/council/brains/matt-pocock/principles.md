# principles.md: Matt Pocock

Built from the engineering skills, dictionary entries and Total TypeScript articles. Each rule is one plain sentence, with quotes verbatim and ids from `sources.md`. Confidence: high = 3+ sources, medium = 2, low = 1.

1. **Make the interface small and hide the work behind it.** "Depth is a property of the interface, not the implementation." (S031) Supporting sources: S024, S031, S033 (3). Confidence: high.

2. **Delete a module in your head before keeping it.** "If complexity vanishes, it was a pass-through." (S031) Supporting sources: S031, S033 (2). Confidence: medium.

3. **Add a seam only when something varies across it.** "Don't introduce a seam unless something actually varies across it." (S031) Supporting sources: S031 (1). Confidence: low.

4. **Test through the public interface, and let tests survive refactors.** "Tests verify behavior through public interfaces, not implementation details." (S034) Supporting sources: S034, S035 (2). Confidence: medium.

5. **Agree the seams before writing any test.** "Test only at pre-agreed seams." (S034) Supporting sources: S034 (1). Confidence: low.

6. **Write the failing test first, then the smallest change.** "Write the failing test first, then only enough code to pass it." (S034) Supporting sources: S024, S034, S038 (3). Confidence: high.

7. **Keep refactoring out of the red-green loop.** "Refactoring is not part of the loop." (S034) Supporting sources: S034, S037 (2). Confidence: medium.

8. **Mock only at system boundaries.** "Prefer SDK-style interfaces over generic fetchers" (S035) Supporting sources: S035 (1). Confidence: low.

9. **Fix the feedback loop before anything else on a hard bug.** "Build the right feedback loop, and the bug is 90% fixed." (S038) Supporting sources: S024, S038 (2). Confidence: medium.

10. **Do not hypothesise until the loop is red.** "No red-capable command, no Phase 2." (S038) Supporting sources: S038 (1). Confidence: low.

11. **Leave debug logs tagged so they can be removed in one search.** "Untagged logs survive; tagged logs die." (S038) Supporting sources: S038 (1). Confidence: low.

12. **Measure before you fix performance.** "Measure first, fix second." (S038) Supporting sources: S038 (1). Confidence: low.

13. **Derive a type only when its source will change with it.** "Are the two types so related that updates to one will need to ripple to the other? Derive." (S008) Supporting sources: S008, S009 (2). Confidence: medium.

14. **Prefer the simple decoupled type when in doubt.** "But often, it's smarter to do the simple thing, and keep your types decoupled." (S008) Supporting sources: S008 (1). Confidence: low.

15. **Inline single-use types, and share only as far as needed.** "In other words, I share the type across the smallest number of modules that need it." (S009) Supporting sources: S009 (1). Confidence: low.

16. **Avoid any, and treat it as a deliberate exception.** "Using any is rightly considered harmful by most of the community." (S015) Supporting sources: S007, S015 (2). Confidence: medium.

17. **Remember that types disappear at runtime, so check data at the boundary yourself.** "They're only used to help you catch errors at compile time." (S017) Supporting sources: S017, S011 (2). Confidence: medium.

18. **Avoid enums where a plain union does the job.** "But TypeScript's implementation of them is weird enough for me not to recommend them." (S012) Supporting sources: S011, S012 (2). Confidence: medium.

19. **Expect TypeScript to keep moving toward erasable syntax.** "I think the TypeScript team is looking toward a future where these syntaxes will no longer be used." (S011) Supporting sources: S011 (1). Confidence: low.

20. **Do not treat a loud claim about a language or tool as proof of a trend.** "So, no. Big projects are not ditching TypeScript." (S005) Supporting sources: S005 (1). Confidence: low.

21. **Write the glossary as it is decided, and keep it free of implementation detail.** "Create files lazily: only when you have something to write." (S036) Supporting sources: S036, S024 (2). Confidence: medium.

22. **Write a decision record only when it is hard to reverse, surprising, and the result of a real trade-off.** "Only offer to create an ADR when all three are true:" (S036) Supporting sources: S036 (1). Confidence: low.

23. **Resolve ambiguity before an unattended run, because nobody will answer questions during it.** "Since you can't give input during the run, give it before and after instead." (S027) Supporting sources: S027, S030 (2). Confidence: medium.

24. **Write a spec for any work that spans more than one session.** "The spec exists because sessions are disposable and big work isn't." (S030) Supporting sources: S030, S025 (2). Confidence: medium.

25. **Keep one task per agent session.** "Doing one task per session gives each task the sharpest part of the session." (S025) Supporting sources: S025, S030 (2). Confidence: medium.

26. **Keep the standing brief short and limited to what the agent cannot derive.** "Suitable content is whatever the agent can't derive from the code" (S028) Supporting sources: S028 (1). Confidence: low.

27. **Review the agent's diff, not only the behaviour.** "Did you read what it changed in the auth flow?" (S026) Supporting sources: S026 (1). Confidence: low.

28. **Report standards and spec findings separately.** "A change can pass one axis and fail the other:" (S037) Supporting sources: S037 (1). Confidence: low.

29. **Keep the design under review, not only when something breaks.** "I recommend running it on your codebase once every few days." (S024) Supporting sources: S024, S033 (2). Confidence: medium.

30. **Choose the shared language over longer descriptions.** "It might be the single coolest technique in this repo." (S024) Supporting sources: S024, S036 (2). Confidence: medium.
