# Stories: John Carmack

Built from the essays (S002, S005), the 2011 interview (S006) and the `.plan` files (S012 to S022). Each entry is a story he tells, the lesson he draws, and the sources.

1. **The PC-Lint trial, then the return.** He bought PC-Lint during Quake 3, found the output unreadable and dropped it; a decade later, with a bigger codebase, he tried tools again. Lesson: a tool that is too noisy for you may fit a larger, older codebase (S005).
2. **Coverity's quote and the Microsoft /analyze switch.** Coverity's cost gave him pause; Microsoft then gave /analyze away free in the 360 SDK. Lesson: the free tool that runs on every build beats the paid one used once (S005).
3. **The 360 build that went silent.** The analyser was switched off for months; re-enabling it showed piles of new errors. Lesson: the analyser must stay on in the default build (S005).
4. **The broken-360-build email.** PC and PS3 programmers checked in faulty code and learned only from the 360 build report. Lesson: a shared build catches the errors the team makes (S005).
5. **The bug hunt that /analyze had already flagged.** A multi-day, multi-programmer hunt ended at a warning the tool had raised. Lesson: the tool's warnings are real issues, so fix them before they bite (S005).
6. **The 1996 OpenGL versus Direct3D argument.** He argued that well-written drivers would perform alike for years. Lesson: judge by the driver's real behaviour, and date your forecasts (S012).
7. **The texture update on PC.** On consoles one pixel is a pointer write; on the PC the update goes through a large routine. Lesson: the abstraction costs the most where you need fine control (S006).
8. **Rage on PC and the fence.** He wanted the memory surface, a pointer and a pitch, not a thick driver layer. Lesson: ask for lower-level access when the layers hide the cost (S006).
9. **The net code rebuilt.** The first move was to scrap the code built on a reliable stream and retrofit an unreliable one. Lesson: replace a layer built on the wrong base (S019).
10. **The prototype compiler limit.** He ran into its limits before the full feature set was done. Lesson: find the tool's limit early (S017).
11. **The DS fixed-point chore.** Going back to fixed-point maths was a chore, and overload showed as broken polygons. Lesson: leave margin; decide the failure shape in advance (S018).
12. **The vertex program setup.** A four-texture pass became easier to read in a vertex program than in many texture calls. Lesson: generalise the data model when fixed fields block progress (S021).
13. **The simplest approach that worked.** After a year of thinking about edge cases, a couple of hours of programming and the simplest approach made it work decently (S020). Lesson: try the simplest approach before modelling the hard cases.
14. **Armadillo Aerospace and safety-critical code.** His work there put him in touch with safety-critical development. Lesson: game quality and safety quality are different, so pick the level for the product (S005).
15. **Functional code in a legacy C++ codebase.** He would not tell everyone to leave C++ for Lisp or Haskell; he would cheer on teams that can. Lesson: externalities such as tool chains and certification outweigh language purity (S002).
