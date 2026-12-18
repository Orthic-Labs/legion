# Stories: Lauren Tan

Stories and case studies she reuses, one or two lines each, with the lesson she draws and source ids.

1. **Meta's manual-memoization study.** Before building the compiler, her team found about 8% of React pull requests used manual memoization and took 31 to 46% longer to author. Lesson: measure the cost of the hand work before you celebrate the tool. (S013)
2. **Compiler rewrites.** Prepack (2017) was shut down, but it shaped Hooks; a 2021 prototype and a later rewrite into a control-flow-graph IR gave the team confidence. Lesson: a failed first attempt can still set the design. (S014)
3. **Terraforming the Phoenix API.** A plug forwards unhandled routes to the legacy API, so one endpoint can move at a time. Her benchmarks showed no meaningful performance gap. Lesson: move one endpoint and compare before moving more. (S018)
4. **Analytics in five vendors.** DockYard apps often used three to five analytics services with different APIs. The adapter pattern in ember-metrics gave one call site. Lesson: hide vendor differences behind one interface when the intent is the same. (S021)
5. **Service-backed checkboxes.** A selection state persisted across routes in a singleton service, with the component kept pure. Lesson: use a service only for state that must be single, and inject it explicitly. (S011)
6. **Learning Elixir.** Pattern matching humbled her after years of Ruby and JavaScript, and she found that a for loop sometimes beats recursion. Lesson: a best practice in one language may be a trap in another. (S008)
7. **Becoming a tech lead.** She took the role early and learned that the best tech lead is a force multiplier, not the best coder. Lesson: a role change is usually a Type 2 decision; decide and learn. (S002, S007)
8. **Leaving management for IC work.** After about two years as an engineering manager at Netflix she resigned to return to coding. Her manager had asked her what brought her ultimate joy, and that question shaped the decision. Lesson: revisit the role every year. (S007, S026)
9. **The Netflix informed captain.** In a high-trust team, one person decides after listening, and the team commits without waiting for consensus. Lesson: listen first, then decide and commit. (S003)
10. **Microservices at scale.** Netflix's size is why microservices suit it; she argues that at a smaller size they add complexity. Lesson: microservices are an organizational choice. (S003)
11. **Entertainment production as a graph.** Her organization ran thousands of shows a year across silo applications that did not share data. Lesson: connect sub-domains with explicit types, and accept the tension with team autonomy. (S010)
12. **Commit to a date.** A promise to get back later, with no follow-up, loses the trust customers place in the team. Lesson: give a specific date and keep it. (S004)
13. **Advice to interview candidates.** Her 2019 guide came from one-to-one sessions with people new to tech. It covers the technical, team-fit and culture questions interviewers ask. Lesson: interviews are poor proxies, so prepare and be honest. (S001)
14. **Breaking changes in an upgrade.** Upgrading software with breaking changes means fixing something that already works. Lesson: plan upgrades as work, not as a free update. (S006)
