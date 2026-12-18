# Stories: Rich Hickey

The stories and case studies he reuses, with the lesson he draws from each and the source ids. Counts are of the sources where the story appears.

1. **The C++ port.** He rewrote a program in C++ and it took four times as long as the first version, gave five times the code and was no faster. Lesson: the rewrite was the signal that he was doing it wrong. (S009; 1 source)
2. **Rewriting six times in four weeks.** He describes a team that rewrites agilely six times and is still wrong. Lesson: he would rather chew on the problem for ten days out of two weeks than code it over and over. (S020; 1 source)
3. **The feature list.** He argues that a feature list, even from the customer, need not solve the problem, and that user-proposed features are often not good ideas. Lesson: dig under the request to the problem first. (S002; 1 source)
4. **Place-oriented programming from early machines.** Early computers had fixed memory, so programmers overwrote places; he frames that habit as a constraint of the era, not a good design. Lesson: a habit that made sense on old hardware should be questioned now. (S003, S009)
5. **The null reference.** He opens the null discussion with Tony Hoare's point about the null reference, invented in 1965, and says the problem is still with us. (S008; 1 source, paraphrased) Lesson: absence should be modelled in the data, not as a value that every caller must check. (S008; 1 source)
6. **Datomic on the cloud.** He says he did not write the cloud and is speaking for others, and advises most organisations to let a provider run infrastructure. Lesson: running infrastructure is a commodity unless it is your core concern. (S014; 1 source)
7. **Renaming instead of breaking.** He turns a breaking change into an addition by moving the function to a new namespace and leaving the old one in place. His words: "This method of renaming turns breakage into accretion" (S007; 1 source).
8. **The JVM choice.** Clojure runs on the JVM because customers and stakeholders already trust that platform, its performance and its libraries. Lesson: join the platform your users already accept. (S024; 1 source)
9. **Violin and German.** Reading German and playing the violin are hard for him and easy for others. Lesson: easy is relative to the person, so it cannot prove a design is simple. (S001; 1 source)
10. **The spec that cannot be extended.** He describes a specification that says only one thing can ever be said, so any extension invalidates it. Lesson: openness is what makes change possible. (S011; 1 source, paraphrased)
11. **Sit with your eyes closed.** He asks people to sit somewhere with no input and close their eyes, because the problem keeps working in the background. Lesson: step away, then write the result down. (S002; 1 source)
12. **The decision matrix.** He used to design alone in Org mode, and now uses a shared spreadsheet that more than one person can see. Lesson: the criteria and the trade-offs must be written where others can check them. (S006; 1 source, paraphrased)
13. **Slack is not standup.** He says open source development is not the same as a team meeting, and that open discussion does not replace design. Lesson: a shared channel is no place to rework a public interface. (S007; 1 source)
14. **The dictionary opening.** He often looks up a word's root or dictionary sense, then argues from the definition (S001, S003). Lesson: fix the terms before arguing the design. (S003; 1 source)
15. **Thanks AI, 2025.** He answers an email calling him the creator of Clojure with a letter that judges agentic AI tools by the harm they cause. Lesson: ask when the failures outweigh the output. (S028; 1 source, date inferred)
