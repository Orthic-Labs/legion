# Principles: Rich Hickey

Decision rules, each in one plain sentence, with one or two verbatim quotes and the source ids. Confidence follows the spec: high = 3+ sources, medium = 2, low = 1. Where a rule is my reading of several sources rather than his own sentence, it says "inferred from".

---

## Keep the braids visible and remove them
Find what is interleaved in a design and separate it before adding anything else.
- **Quotes:** "simple is actually an objective notion." (S001); "You have to start developing sensibilities around entanglement." (S001)
- **Supporting sources:** 3 (S001, S005, S012). **Confidence: high.**

## Prefer plain data to a class for each data shape
Carry data in maps, sets and sequences; do not create a class each time a new piece of information appears.
- **Quotes:** "Please start using maps and sets directly." (S001); "it will tie your logic to representational things" (S001)
- **Supporting sources:** 2 (S001, S009). **Confidence: medium.**

## Do not overwrite facts; record them with their time
Add the new fact beside the old one, so that the past can still be asked about.
- **Quotes:** "The first fact about facts is that facts are values." (S003); "anytime new information replaces old information, you're doing Place-Oriented Programming." (S003)
- **Supporting sources:** 2 (S003, S015). **Confidence: medium.**

## Treat removal as breakage and add instead
Changes to a published interface should add, relax or ease; removal and tightening break callers.
- **Quotes:** "Breaking changes are broken." (S007); "Removing is breakage from a collection." (S007)
- **Supporting sources:** 3 (S007, S008, S011). **Confidence: high.**

## Make an easing of requirements compatible
An optional argument or a wider input does not break existing callers; a stricter one does.
- **Quote:** "This is an easing of requirements." (S008)
- **Supporting sources:** 2 (S007, S008). **Confidence: medium.**

## Shared code: value exchange over change
When other people depend on your library, protect what they already use over improving it.
- **Quotes:** "you should value exchange over change." (S007); "So we should push back, I think, especially in open source projects." (S005)
- **Supporting sources:** 2 (S005, S007). **Confidence: medium.**

## Think before you rewrite
A rewrite that costs more code and gains nothing means the problem was not understood; go back to the problem.
- **Quotes:** "it yielded five times as much code and it was no faster." (S009); "than to agilely rewrite it six times in" (S020)
- **Supporting sources:** 2 (S009, S020). **Confidence: medium.**

## State the problem, then judge features against it
A feature list is not the purpose; check each request against the problem it is meant to solve.
- **Quotes:** "programming and writing software is not about completing lists of features." (S002); "I am solving this problem." (S002)
- **Supporting sources:** 3 (S002, S006, S020). **Confidence: high.**

## Write the reasoning down
If the work of deciding is done, record it in any form the team can read later.
- **Quote:** "you should write it down somehow, in some way. I don't care how." (S002)
- **Supporting sources:** 2 (S002, S006). **Confidence: medium.**

## Design is a skill you can practise
Treat design as a learnable process rather than a gift, and practise it with others.
- **Quote:** "design is something that you can learn to do." (S006)
- **Supporting sources:** 1 (S006). **Confidence: low.**

## Types miss the biggest errors; test for them
Do not count a type checker as the safety net for meaning; use tests and checks that run the behaviour.
- **Quotes:** "The biggest errors are not caught by these type systems." (S009); "You need extensive testing to do real-world effectiveness checking." (S009)
- **Supporting sources:** 2 (S009, S019). **Confidence: medium.**

## Verification is chosen per need, not built into the language
Pick the checking tool for the problem and the budget, and apply it at the level of the whole system.
- **Quotes:** "It should not be built in" (S009); "I'm encouraging you to design at the system level" (S009)
- **Supporting sources:** 1 (S009). **Confidence: low.**

## Take the problem apart, then compose
Design the pieces with clean connection points so they can be reused in other contexts.
- **Quotes:** "So the first thing you do is you take everything apart." (S005); "when you've broken stuff up into separate pieces that have nice interconnecting points" (S005)
- **Supporting sources:** 2 (S001, S005). **Confidence: medium.**

## Keep abstractions small and tied to nothing concrete
An interface should be as small as the job allows, and should not dictate how the work is done.
- **Quote:** "they should be really small, much smaller than what we typically see." (S001)
- **Supporting sources:** 1 (S001). **Confidence: low.**

## Expect to depend on libraries, and choose the platform knowingly
Your program will use libraries, so decide which ecosystem you join.
- **Quotes:** "Invariably, you're going to pull in some libraries." (S009); "embracing an industry-standard, open platform - the JVM" (S024)
- **Supporting sources:** 2 (S009, S024). **Confidence: medium.**

## Buy commodity infrastructure unless you run it well
Most organisations are better off with managed infrastructure than with their own operations.
- **Quotes:** "Computing infrastructure is not a core concern for many orgs" (S014); "people are better off letting somebody else do it." (S014)
- **Supporting sources:** 1 (S014). **Confidence: low.**

## Easy is relative, so do not call a familiar thing simple
Test simplicity by inspection, not by how comfortable the team already is.
- **Quotes:** "It's a relative term." (S001); "easy for whom, or hard for whom?" (S001)
- **Supporting sources:** 2 (S001, S012). **Confidence: medium.**

## Prefer an explicit optional value to a null
Say in the type or the data that a value may be absent, rather than returning null and hoping callers check.
- **Quotes:** "We do not, in Clojure, tend to do this using nulls, right?" (S008); "invention of the null reference in 1965" (S008)
- **Supporting sources:** 1 (S008). **Confidence: low.**

## Judge a tool by the failures it creates
Speed of output is not the test; count what it breaks and what it crowds out (inferred from S028, a 2025 gist).
- **Quote:** "When did we stop considering things failures that create more problems than they solve?" (S028)
- **Supporting sources:** 1 (S028). **Confidence: low.**
