# Frameworks: Rich Hickey

15 frameworks, most-used first. "Sources" counts the corpus sources where the idea appears. Names are his where he coined or used them; otherwise a short descriptive name marked *(unnamed)*. The "How to score" lines are guidance drawn from his stated ideas. He states no numeric thresholds, so each says so. They are not quotes.

---

## 1. Simple versus easy
- **What it is:** Simple means not interleaved: one role, one concern, one braid. Easy means near to hand and familiar. Simple is objective, easy is relative.
- **Parts:** Simple is the opposite of complex, which means braided or folded together. Easy is judged against a person, which is why he asks, "easy for whom, or hard for whom?" (S001)
- **When to use:** Any design choice that someone calls simple because it is familiar to them.
- **How to score:** No numeric threshold stated. Guidance: count the concerns each component touches; a familiar tool that touches many concerns scores complex, however easy it feels.
- **Quote:** "simple is actually an objective notion." (S001)
- **Sources:** 2 (S001, S012).

## 2. Complecting *(his term)*
- **What it is:** Braiding two things together so that one cannot be understood or changed without the other.
- **Parts:** Look for interleaving: a function that dictates the semantics of another, or code that calls a component directly so that each must know where the other lives.
- **When to use:** Before merging two concerns, and when a change in one part forces a change in another.
- **How to score:** No numeric threshold stated. Guidance: each braid found is one point against a design; a design with no braids the team can name scores well.
- **Quote:** "if you complect this with how." (S001)
- **Sources:** 2 (S001, S005).

## 3. Place-oriented programming (PLOP) *(his term)*
- **What it is:** Writing programs in which new information overwrites old information in a place, so the past is lost.
- **Parts:** A place is a memory cell, a record or an object field. When a value replaces another, the old fact is gone.
- **When to use:** When someone proposes updating a record in place and the history matters.
- **How to score:** No numeric threshold stated. Guidance: any design where history matters and an update discards it scores high on place-oriented risk.
- **Quote:** "anytime new information replaces old information, you're doing Place-Oriented Programming." (S003)
- **Sources:** 2 (S003, S009).

## 4. Facts are values *(unnamed)*
- **What it is:** A fact incorporates time, so a past fact does not change. A later fact is added beside it, not written over it (S003).
- **Parts:** A value is immutable and carries its time. A system built from facts can answer "what was true then" as well as "what is true now".
- **When to use:** When designing stored data that must be audited, shared or reasoned about later.
- **How to score:** No numeric threshold stated. Guidance: prefer a design that can answer a question about the past without extra work.
- **Quote:** "The first fact about facts is that facts are values." (S003)
- **Sources:** 2 (S003, S015).

## 5. Accretion versus breakage *(his term, from the spec talk)*
- **What it is:** Changes that only add (provide more, or require less) are accretion. Removing or tightening is breakage.
- **Parts:** Provide, require, relax. Accretion: give more. Relaxation: need less. Breakage: remove or make a requirement stricter.
- **When to use:** Any change to a published interface, library or data format.
- **How to score:** No numeric threshold stated. Guidance: an additive change to a published interface scores low risk; a removal scores breakage, however it is labelled.
- **Quote:** "Removing is breakage from a collection." (S007)
- **Sources:** 3 (S007, S008, S011).

## 6. Easing and tightening requirements *(unnamed)*
- **What it is:** Making an argument optional or accepting a wider input is an easing and should be compatible. Making a requirement stricter breaks existing callers.
- **Parts:** Old callers keep working after an easing. A stricter requirement breaks them. An optional argument is an easing.
- **When to use:** When changing a function signature or a data schema.
- **How to score:** No numeric threshold stated. Guidance: a change is safe for existing callers only if it is an easing.
- **Quote:** "This is an easing of requirements." (S008)
- **Sources:** 2 (S007, S008).

## 7. Decision matrix *(his term, from the 2023 talk)*
- **What it is:** A shared spreadsheet that more than one person can see, recording the decision, the problem, the criteria and the trade-offs of each approach.
- **Parts:** The decision and the problem it answers. The criteria, stated as what matters. The approaches, each with its benefits and trade-offs.
- **When to use:** When the team must choose between approaches and the reasons must survive the meeting.
- **How to score:** No numeric threshold stated. Guidance: a decision with no written criteria is not finished.
- **Quote:** "what decision are you trying to make, for which problem?" (S006)
- **Sources:** 1 (S006).

## 8. State the problem before you design
- **What it is:** Say the problem in one sentence before any solution, then check whether the proposed feature solves it.
- **Parts:** State the problem. Say it out loud to someone. Check that the features on the list solve it; a feature is an attribute, not the purpose.
- **When to use:** At the start of any design, and when a feature request arrives.
- **How to score:** No numeric threshold stated. Guidance: a design that cannot be stated as the solution to a named problem scores weak.
- **Quote:** "I am solving this problem." (S002)
- **Sources:** 3 (S002, S006, S020).

## 9. Hammock-driven development *(his term)*
- **What it is:** Step away from the computer, sit with no input, and let the problem work in the background, then write the result down.
- **Parts:** Think, step away, come back, write down the reasoning in any form.
- **When to use:** When the team is stuck on a design choice, or before an irreversible one.
- **How to score:** No numeric threshold stated. Guidance: time spent on the problem before code is part of the work, not wasted time.
- **Quote:** "go and sit somewhere and have no input" (S002)
- **Sources:** 2 (S002, S020).

## 10. Think before you rewrite *(unnamed)*
- **What it is:** A rewrite is a sign that the problem was not understood. He would rather spend most of the time on the problem than rewrite it repeatedly.
- **Parts:** Understand the problem, enumerate possible answers and their trade-offs, then code once.
- **When to use:** When a team proposes rewriting a component in another language or in another shape.
- **How to score:** No numeric threshold stated. Guidance: a rewrite that yields more code and no speed gain is a signal to revisit the problem.
- **Quote:** "than to agilely rewrite it six times in" (S020)
- **Sources:** 2 (S009, S020).

## 11. Types as a partial specification *(unnamed)*
- **What it is:** Static types are a partial, machine-checked specification and a design language. He does not treat them as the main source of correctness.
- **Parts:** Types check some properties, help thinking and support tooling. They do not check meaning, and he says names dominate semantics (S009).
- **When to use:** When choosing how much to rely on a type system for a given component.
- **How to score:** No numeric threshold stated. Guidance: count the errors a type system would catch against the errors that matter; he expects the biggest errors to escape it.
- **Quote:** "They serve as a partial machine-checked specification" (S009)
- **Sources:** 2 (S009, S011).

## 12. Verification off the shelf *(unnamed)*
- **What it is:** Verification should be optional and chosen per need, not built into the language.
- **Parts:** Pick the verification technology for the problem and the budget, and apply it to the system level where possible.
- **When to use:** When someone wants a language or a tool to enforce a guarantee for the whole team.
- **How to score:** No numeric threshold stated. Guidance: match the check to the risk and the cost; do not build it in for every component.
- **Quote:** "It should not be built in" (S009)
- **Sources:** 1 (S009).

## 13. Take apart, then compose *(unnamed)*
- **What it is:** Design starts by taking the problem apart into pieces that can be recombined in other contexts.
- **Parts:** Take everything apart, define the interconnecting points, then compose the pieces to solve the problem.
- **When to use:** When a design is one large unit that should be reusable.
- **How to score:** No numeric threshold stated. Guidance: reuse depends on clean interconnecting points; a piece that cannot be pulled out of its context is not reusable.
- **Quote:** "So the first thing you do is you take everything apart." (S005)
- **Sources:** 2 (S005, S010).

## 14. Abstraction as drawing away *(his definition)*
- **What it is:** To abstract is to draw something away, leaving the essence and dropping the detail. Interfaces should be small.
- **Parts:** Keep the abstraction small and tied to nothing concrete. Avoid implying how in the semantics.
- **When to use:** When adding an interface or a generic layer.
- **How to score:** No numeric threshold stated. Guidance: a big interface that exists only to satisfy one implementation scores complex.
- **Quote:** "It means to draw something away." (S001)
- **Sources:** 2 (S001, S005).

## 15. Object-relational mapping as tying logic to representation *(his critique)*
- **What it is:** Mapping data to classes ties program logic to its storage shape, so a change in one forces a change in the other.
- **Parts:** The mapping, the class, the logic. Plain maps and sets carry the data without the tie.
- **When to use:** When a team proposes a class or an ORM for each new piece of data.
- **How to score:** No numeric threshold stated. Guidance: each class created for a data shape is a braid to inspect.
- **Quote:** "it will tie your logic to representational things" (S001)
- **Sources:** 1 (S001).
