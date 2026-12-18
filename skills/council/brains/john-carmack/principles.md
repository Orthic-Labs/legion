# Principles: John Carmack

Built from the essays (S002, S005), the 2011 interview (S006) and the `.plan` files (S012 to S022). Confidence: high = 3+ sources, medium = 2, low = 1.

1. **Run analysis on every build, not only before release.** Quote: "The value in catching even the small subset of errors that are tractable to static analysis every single time is huge." (S005). Sources: 1. Confidence: low.
2. **Assume the codebase is full of errors until a tool says otherwise.** Quote: "The first step is fully admitting that the code you write is riddled with errors." (S005). Sources: 1. Confidence: low.
3. **Do not rely on exhortation to fix quality.** Quote: "plans for more code reviews, pair programming, and so on just don't cut it" (S005). Sources: 1. Confidence: low.
4. **Keep code clear enough for a tool to follow.** Quote: "Anything that isn't crystal clear to a static analysis tool probably isn't clear to your fellow programmers, either." (S005). Sources: 1. Confidence: low.
5. **Make state explicit so the code can be reasoned about.** Quote: "Programming in a functional style makes the state presented to your code explicit, which makes it much easier to reason about" (S002). Sources: 1. Confidence: low.
6. **Prefer pure functions for parallel work, and accept the copying cost.** Quote: "the penalty is smaller, while the complexity reduction and correctness benefits are correspondingly larger." (S002). Sources: 1. Confidence: low.
7. **Do not abandon the mainstream language for a fringe one without a strong reason.** Quote: "it would be irresponsible to exhort everyone to abandon their C++ compilers and start coding in Lisp , Haskell , or, to be blunt, any other fringe language." (S002). Sources: 1. Confidence: low.
8. **Quality is one part of value, weighed against cost.** Quote: "Value is what you are trying to produce, and quality is only one aspect of it, intermixed with cost, features, and other factors." (S005). Sources: S005, S013 (inferred). Confidence: medium.
9. **Accept that you cannot have every dimension.** Quote: "fundamentally YOU CAN'T HAVE EVERYTHING." (S013). Sources: 1 quoted; inferred from S005 (weighing quality). Confidence: low.
10. **Each extra code path costs future work.** Quote: "The big drawback is that every codepath that gets added holds back future innovation." (S014). Sources: S014, S021 (inferred). Confidence: medium.
11. **Measure the real hardware and driver, not the spec.** Quote: "I worry about the drivers a lot because there is a huge difference between what the hardware can do and what we can actually get out of it" (S006). Sources: S006, S012. Confidence: medium.
12. **Do not assume two mature drivers differ much in speed.** Quote: "there is not going to be any significant performance difference (< 10%) between properly written OpenGL and D3D drivers for several years at least." (S012). Sources: 1. Confidence: low. Note: a 1996 forecast, not a current claim.
13. **Decide the overload failure in advance.** Quote: "In a conventional rendering engine, overloading complexity just tends to make the game go slower." (S018). Sources: 1. Confidence: low.
14. **Make overload failures hard to see.** Quote: "This can be mediated by drawing the nearby and important things first, so if anything disappears it is hopefully in the distance where it isn't very noticeable." (S018). Sources: 1. Confidence: low.
15. **Leave margin for the target platform's limits.** Quote: "This means that you need to leave yourself a lot more margin" (S018). Sources: 1. Confidence: low.
16. **Hard limits belong in the driver, not in the language contract.** Quote: "drivers must have the right and responsibility to multipass arbitrarily complex inputs to hardware with smaller limits." (S017). Sources: 1. Confidence: low.
17. **Generalise the data model when fixed fields block progress.** Quote: "Changing the model from fixed function data like normals, colors, and texcoords to generalized attributes is very important for future progress" (S021). Sources: 1. Confidence: low.
18. **Pick the platform for the design space it allows.** Quote: "It lets you use raw C/C++ code, or even, I suppose, assembly language, which completely changes the design options." (S022). Sources: 1. Confidence: low.
19. **Replace a layer built on the wrong base.** Quote: "The first move was to scrap the current net code." (S019). Sources: 1. Confidence: low.
20. **Test a new tool against the hardest feature early.** Quote: "I did run into the limits of their current prototype compiler before the full feature set could be implemented." (S017). Sources: 1. Confidence: low.
21. **Prefer a simpler numeric method when it does the job more easily.** Quote: "lines that can be solved much more easily with Monte Carlo Iterative Methods." (S006). Sources: 1. Confidence: low.
22. **Hire for applied depth, not credentials.** Quote: "When we do get people applying for jobs, an advanced math background does say a lot about a person" (S006). Sources: 1. Confidence: low.
23. **Analysis catches the errors that are tractable to it; humans still need review.** Inferred from S005 and S006 (automation versus people). Sources: 2. Confidence: medium. Paraphrase, no quote.
24. **Expect the error classes to be in the codebase if they are legal.** Quote: "any class of error that is syntactically legal probably exists there." (S005). Sources: 1. Confidence: low.
25. **Use a static analyser's findings to change the process, not only the code.** Inferred from S005 (the 360 build change). Sources: 1. Confidence: low. Paraphrase, no quote.

## Changed views

- **PC-Lint:** Tried around 1999 and dropped: "I abandoned it fairly quickly." (S005, dated 2011). Returned to it in 2011 with a five-pack of licences, but found it hard to make clean. Newer view: useful for specific classes of warning, costly to retrofit (S005). Newer view marked.
