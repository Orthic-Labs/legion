# Stories: Andrej Karpathy

The stories and case studies he reuses, with the lesson he draws from each and the source ids. Counts are of the sources where the story appears.

1. **MenuGen, a vibe-coded app.** A hackathon prototype became a deployed, paid app. The code was quick; hosting, auth, payments, DNS and keys took most of the work. Lesson: the infrastructure around an app is the real cost, and it was not built for agents. (S004, S003; 2 sources)
2. **The Stripe email bug.** The agent matched purchases to users by email, which fails when the two emails differ. The fix was a persistent user ID. Lesson: agents write plausible code with bad system design, so a person must insist on identity. (S004, S003; 2 sources)
3. **The Vercel deploy.** Pushing a private repo auto-deployed it to a public, guessable URL, and secrets in an ignored local file were missing in production. Lesson: deployment defaults surprise, and they need checking. (S004; 1 source)
4. **MenuGen in Software 3.0.** A photo sent to an image model returns the menu with dishes drawn on it, so the app's machinery is unnecessary. Lesson: some apps should stop existing as apps, and the question is what can now be done that was not possible before. (S003; 1 source)
5. **The OpenClaw installer.** A block of text pasted into an agent replaced a brittle, multi-platform shell script. Lesson: the installer becomes a prompt, and the agent adapts to the machine. (S003; 1 source)
6. **The Sutton interview.** Sutton's "bitter lesson" is used by LLM researchers as a test of their ideas, but Sutton doubts LLMs fit it. Lesson: LLMs are trained on finite human data and optimised for different things, so model them as a different kind of intelligence. (S001, S002; 2 sources)
7. **The December 2025 step change.** Agent code arrived in larger, more coherent chunks, and he stopped correcting it. Lesson: trust in agents rose in a step, and he treats it as a change in the workflow. (S003; 1 source)
8. **nanochat built by hand.** He built the repository over more than a month, with agents giving little help, because the code was unusual. Lesson: agents bloat code and misread non-standard code, so the builder must arrange it. (S009; 1 source)
9. **Left training over winter break.** A model he forgot about came back state of the art. Lesson: networks keep training for longer than intuition suggests. (S007; 1 source)
10. **The silent label bug.** A flipped image without flipped labels can still train well, because the network learns to undo the flip. Lesson: neural training fails silently, so check with visualisation. (S007; 1 source)
11. **The gradient clipping mistake.** Clipping the loss instead of the gradients silently ignored outliers. Lesson: a fast, unverified change can make a model worse without an error. (S007; 1 source)
12. **Chess in GPT-4.** Chess improved a lot from GPT-3.5 to GPT-4 because much chess data entered the pretraining set. Lesson: capability spikes follow what labs put into training. (S003; 1 source)
13. **The car wash question.** A model that refactors a 100,000-line codebase may still advise walking to a car wash that is 50 meters away. Lesson: jagged intelligence means keeping a person in the loop. (S003; 1 source)
14. **The 1989 network, redone.** He reran a 1989 digit-classification network with modern choices, then checked each change. Lesson: measure each change, and keep simple optimisers when they are enough. (S014; 1 source)
15. **micrograd.** About 100 lines of Python show backpropagation. Lesson: the core of a system should fit in code a person can hold in their head. (S009; 1 source)
16. **microgpt.** A GPT trainer and inference loop in a single dependency-free file. Lesson: the algorithmic content of a model fits in one file that a person can inspect, and simplifying it is hard even for agents. (S006, S003; 2 sources)
17. **The hiring test.** Give a candidate a large project, such as a secure Twitter clone for agents, then have agents try to break it. Lesson: test agent-assisted building, not puzzles. (S003; 1 source)
