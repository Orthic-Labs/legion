# Frameworks: Jakob Nielsen

Frameworks he names or uses as a method, most-used first. Each entry gives what it is, its parts, when he uses it, a scoring note (labeled as guidance, drawn from his own thresholds), one verbatim quote with its source id, and the sources that use it. Built from the 16 sources in `sources.md`.

---

## 1. Ten usability heuristics
- **What it is:** Ten broad rules of thumb for interaction design, not specific guidelines. Developed with Rolf Molich in 1990 and refined in 1994 from a factor analysis of 249 usability problems.
- **Parts:** Visibility of system status; match between system and real world; user control and freedom; consistency and standards; error prevention; recognition rather than recall; flexibility and efficiency of use; aesthetic and minimalist design; help users recognize, diagnose and recover from errors; help and documentation.
- **When to use:** Heuristic evaluation of an interface, alternated with user testing.
- **Scoring guidance (guidance, not his rule):** Walk each screen against the ten and log each violation by heuristic. Use the heuristic number to rank the problems.
- **Quote:** "When something has remained true for 26 years, it will likely apply to future generations of user interfaces as well." (S001)
- **Used in:** S001, S008, S015, S018.

## 2. Jakob's Law of the Internet User Experience
- **What it is:** Users spend most of their time on other sites, so they expect your site to work like the ones they already know.
- **Parts:** The expectation comes from habit across many sites. A design that departs from it adds learning cost.
- **When to use:** Deciding whether to adopt a new pattern or keep the standard one.
- **Scoring guidance (guidance):** Ask whether the pattern is an established convention. If not, weigh the learning cost against the gain. He says a new design must be far better to justify the cost (S010).
- **Quote:** "Users spend most of their time on other websites, so they expect your site to work like all the other sites they already know." (S010)
- **Used in:** S001 (as consistency), S010, S015 (applies to new AI interaction styles, inferred).

## 3. Discount usability engineering
- **What it is:** A method for fast, cheap usability work, launched in 1989 as "Usability Engineering at a Discount."
- **Parts:** Simplified user testing with a few participants and thinking aloud; narrowed-down prototypes, usually paper; heuristic evaluation.
- **When to use:** When budget or time is tight, and for many early rounds of design.
- **Scoring guidance (guidance):** Count the rounds of test and redesign, not the size of one study. He values many small rounds over one large one.
- **Quote:** "Discount usability often gives better results than deluxe usability because its methods drive an emphasis on early and rapid iteration with frequent usability input." (S004)
- **Used in:** S002, S003, S004.

## 4. Five-user qualitative test, run in rounds
- **What it is:** Test with about five users, fix what you find, then test again with five more.
- **Parts:** Small test, fix, redesign, retest. Each round catches most of what the last one missed.
- **When to use:** Qualitative testing to find and fix problems.
- **Scoring guidance (guidance, from his own figures):** His model puts one user at about 31 percent of problems found and five users near 85 percent (S002). Use five per round; add a group only for a distinct user type.
- **Quote:** "The best results come from testing no more than 5 users and running as many small tests as you can afford." (S002)
- **Used in:** S002, S004.

## 5. Heuristic evaluation
- **What it is:** Expert inspection of an interface against usability guidelines or the ten heuristics.
- **Parts:** Several evaluators inspect the interface alone, then combine their findings (S003 costs a four-evaluator run).
- **When to use:** Early, cheap checks before testing with users.
- **Scoring guidance (guidance):** Count violations per heuristic. Heuristic checks catch obvious problems and do not replace user testing (S018).
- **Quote:** "my own 10 usability heuristics help human UX experts find usability problems in designs, but they are far from perfect." (S018)
- **Used in:** S001, S004, S018.

## 6. Response time limits (0.1, 1, 10 seconds)
- **What it is:** Three human perception limits for system response.
- **Parts:** 0.1 second feels instantaneous; 1 second keeps the flow of thought; 10 seconds holds attention.
- **When to use:** Setting performance targets and feedback design.
- **Scoring guidance (guidance, from his thresholds):** Under 0.1 s, no feedback needed. From 1 to 10 s, show that the system is working. Over 10 s, show a percent-done indicator and a way to interrupt.
- **Quote:** "10 seconds is about the limit for keeping the user's attention focused on the dialogue." (S007)
- **Used in:** S007, S009.

## 7. Percent-done progress indicators
- **What it is:** Progress feedback for operations longer than about 10 seconds.
- **Parts:** A percent-done bar where progress is known; running feedback where it is not; a spinner as a last resort.
- **When to use:** Any wait that runs beyond the attention limit.
- **Scoring guidance (guidance):** Use a graphic bar over a bare number. Include a clear way to interrupt.
- **Quote:** "As a rule of thumb, percent-done progress indicators should be used for operations taking more than about 10 seconds." (S007)
- **Used in:** S007.

## 8. Scannable writing for the web
- **What it is:** Writing that users can skim: highlighted keywords, one idea per paragraph, inverted pyramid, half the word count.
- **Parts:** Highlighted keywords; one idea per paragraph; conclusion first; about half the words of conventional text.
- **When to use:** Any page users read on screen.
- **Scoring guidance (guidance, from his test):** His test found a concise version 58 percent better, a scannable version 47 percent better, and all three combined 124 percent better (S006).
- **Quote:** "People rarely read Web pages word by word" (S006)
- **Used in:** S006.

## 9. Intent-based outcome specification
- **What it is:** The user states the result wanted, and the system works out the procedure (his account of AI as the fourth interaction paradigm).
- **Parts:** An intent has at least three parts: the desired outcome, the constraints, and the delegation boundary.
- **When to use:** Designing AI features that act for the user.
- **Scoring guidance (guidance):** Test the intent capture: how accurately the system turns a vague request into the right action.
- **Quote:** "AI changes computing from command-based interaction to intent-based outcome specification" (S015)
- **Used in:** S015, S019 (as a claim the study tested).

## 10. Three layers of AI user experience
- **What it is:** An architecture for AI products: the intent surface, the orchestration surface, and the direct-manipulation surface.
- **Parts:** The intent surface takes the goal; the orchestration surface shows the plan, the data and the consent; direct manipulation covers edits and overrides.
- **When to use:** Deciding where an AI feature's control and review live.
- **Scoring guidance (guidance):** A feature with no orchestration layer, where the user cannot see the plan before it acts, scores low on transparency.
- **Quote:** "The Orchestration Surface: This is the critical negotiation layer." (S015)
- **Used in:** S015.

## 11. Articulation barrier
- **What it is:** The difficulty users have writing the prose that a chat interface demands.
- **Parts:** Low literacy, vagueness of intent, and the memory of past preferences. Remedies: prompt augmentation, style galleries, a visible user model.
- **When to use:** Judging why a chat-based AI feature fails users.
- **Scoring guidance (guidance):** Count the prompts a user needs to reach the result. Many repeated prompts signal the barrier.
- **Quote:** "The articulation barrier is also a memory problem." (S015)
- **Used in:** S015, S019.

## 12. Accordion editing and apple picking
- **What it is:** Two behaviors seen in user tests of chatbots. Accordion editing is repeated shrinking or expanding of output. Apple picking is quoting earlier responses in the next prompt.
- **Parts:** Accordion: forced ranking, word-count cuts, expansion of an idea, adding missing content. Apple picking: referring to earlier text.
- **When to use:** Designing iteration support in text AI tools.
- **Scoring guidance (guidance, from 8 participants):** Count how often a session needs a second prompt to fix length or content. The study used 8 participants (S019), so treat counts as qualitative.
- **Quote:** "Users frequently engage in iterations where they refine AI-generated output through additional prompts." (S019)
- **Used in:** S019.

## 13. Jagged frontier (AI capability unevenness)
- **What it is:** AI performs at expert level on some hard tasks and fails at some easy ones. He cites the Stanford AI Index for this.
- **Parts:** Uneven capability; variance matters more than the average.
- **When to use:** Setting user trust and guardrails.
- **Scoring guidance (guidance):** Judge AI by variance: how strange the failures are, how quickly a person notices them, whether they can be reversed.
- **Quote:** "AI systems have to be judged by variance" (S012)
- **Used in:** S012.

## 14. Centaur evaluation
- **What it is:** Test the human and the AI as one working system. He cites the Stanford phrase and keeps the name "user testing."
- **Parts:** Test the joint system; check for curation fatigue when people rubber-stamp AI output.
- **When to use:** Evaluating agent or AI-assisted products.
- **Scoring guidance (guidance):** Add comprehension checks where a user is likely to stop reviewing.
- **Quote:** "Human psychology is notoriously poor at sustained vigilance" (S012)
- **Used in:** S012.

## 15. Run contract for slow AI
- **What it is:** A run contract states the expected time window, cost cap, the definition of done, and hard limits before a long AI task starts.
- **Parts:** Clarify first; show the time window, cost cap, definition of done and boundaries; then report breadcrumbs, a resumption summary and salvage value.
- **When to use:** Tasks that run for minutes to days.
- **Scoring guidance (guidance):** A long task with no contract, or with no salvage value shown after a stop, scores low.
- **Quote:** "A slow AI should never guess" (S015)
- **Used in:** S015.

## 16. Intentional cognitive friction
- **What it is:** Slowing the user down on high-stakes AI actions so that the human stays responsible.
- **Parts:** Granular authorization; short delays; provenance highlights; friction that varies with stakes, reversibility and role.
- **When to use:** Financial, medical, or external actions.
- **Scoring guidance (guidance):** Apply friction in proportion to stakes. Routine low-stakes tasks stay frictionless.
- **Quote:** "friction is not a design failure" (S015)
- **Used in:** S015.

## 17. Usability scaling law (speculative)
- **What it is:** His prediction that AI trained on usability data will predict interface quality better over time, shifting the balance from observation to prediction.
- **Parts:** Predictive methods (heuristics, guidelines, AI) against observational methods (user tests, field studies). His timeline: observation still leads in 2025, prediction leads for common tasks by 2035 (S018).
- **When to use:** Only as a forecast. He says the point is uncertain.
- **Scoring guidance (guidance):** Do not discount user testing on the strength of this forecast. He keeps observation at a minimum of about 10 percent of quality (S018).
- **Quote:** "Usability observation still beats usability prediction." (S018)
- **Used in:** S018.
