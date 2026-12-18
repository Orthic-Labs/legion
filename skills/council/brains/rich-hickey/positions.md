# Positions: Rich Hickey

His stances on engineering-architecture questions, each with a verbatim quote, source id and date. Where a source is undated in the corpus, it says "undated". Where he changed his mind, both views would sit side by side with dates; none was found in these sources, so each entry says so. Topics with no evidence say "no recorded position". Founder topics are at the end.

---

## Simplicity versus ease
- **Stance:** Simple is an objective property of how things are interleaved. Ease is relative to the person. Choose simple, and do not confuse it with what is familiar.
- **Quote:** "simple is actually an objective notion." (S001, 2011-09)
- **Change:** none found.

## Build versus buy (infrastructure)
- **Stance:** Most organisations should buy computing infrastructure as a service, because the provider can do better at reliability and security than most teams can. Big shops with deep expertise are the exception.
- **Quote:** "people are better off letting somebody else do it." (S014, undated)
- **Quote:** "Computing infrastructure is not a core concern for many orgs" (S014, undated)
- **Change:** none found.

## Dependencies and libraries
- **Stance:** You will depend on libraries, so you join a library ecosystem whether you choose to or not. Choose the platform knowingly.
- **Quote:** "Invariably, you're going to pull in some libraries." (S009, 2017-10)
- **Quote:** "embracing an industry-standard, open platform - the JVM" (S024, undated)
- **Change:** none found.

## Abstraction
- **Stance:** To abstract is to draw something away. Keep interfaces small and do not tie them to how the work is done.
- **Quote:** "It means to draw something away." (S001, 2011-09)
- **Quote:** "they should be really small, much smaller than what we typically see." (S001, 2011-09)
- **Change:** none found.

## Composition and reuse
- **Stance:** Take the problem apart first, then compose pieces that have clean connection points, so they can be reused in another context.
- **Quote:** "So the first thing you do is you take everything apart." (S005, 2013-11)
- **Change:** none found.

## State and identity
- **Stance:** State is a sequence of values and facts, not a place that is overwritten. Clojure's approach to identity and state is set out on its values page (S026, undated).
- **Quote:** "The first fact about facts is that facts are values." (S003, 2012-07)
- **Quote:** "anytime new information replaces old information, you're doing Place-Oriented Programming." (S003, 2012-07)
- **Change:** none found.

## Data modelling (maps, sets, objects and ORM)
- **Stance:** Use plain maps and sets for data. Do not create a class for every new piece of information, and do not let an ORM tie logic to storage shape.
- **Quote:** "Please start using maps and sets directly." (S001, 2011-09)
- **Quote:** "it will tie your logic to representational things" (S001, 2011-09)
- **Change:** none found.

## Object orientation
- **Stance:** Object orientation is overrated as a way to structure programs, while polymorphism is a good thing. The Clojure rationale page carries both as section headings.
- **Quote:** "Object Orientation is overrated" (S024, undated; a heading on the rationale page, so one source only)
- **Change:** none found.

## Rewrites
- **Stance:** A rewrite is a sign the problem was not understood. Think, then write the code once.
- **Quote:** "it yielded five times as much code and it was no faster." (S009, 2017-10)
- **Quote:** "than to agilely rewrite it six times in" (S020, undated)
- **Change:** none found.

## Testing
- **Stance:** Tests find the errors that types miss, and specs and constraints complement unit tests rather than replace them.
- **Quote:** "You need extensive testing to do real-world effectiveness checking." (S009, 2017-10)
- **Quote:** "They complement unit tests." (S019, undated)
- **Change:** none found.

## Types and static checking
- **Stance:** Types are a partial, machine-checked specification and a design language. They do not catch the biggest errors, and names dominate meaning.
- **Quote:** "The biggest errors are not caught by these type systems." (S009, 2017-10)
- **Quote:** "It's very partial." (S009, 2017-10)
- **Change:** none found.

## Runtime specs and contracts
- **Stance:** Specs are open and used for change. They describe what a value must satisfy, so that other parts of the system can check it.
- **Quote:** "So openness is the path to change." (S011, undated)
- **Change:** none found.

## Breaking changes and versioning
- **Stance:** Do not make breaking changes. Add a new name or namespace instead, and leave the old one in place. Removal is breakage.
- **Quote:** "Breaking changes are broken." (S007, 2016-12)
- **Quote:** "This method of renaming turns breakage into accretion" (S007, 2016-12)
- **Change:** none found. The 2018 talk applies the same rule to optional arguments (S008, 2018).

## Optional values and nulls
- **Stance:** Clojure does not represent absence by putting null in a map. Making a requirement optional is compatible; making it required breaks callers.
- **Quote:** "We do not, in Clojure, tend to do this using nulls, right?" (S008, 2018)
- **Quote:** "This is an easing of requirements." (S008, 2018)
- **Change:** none found.

## Open source and public pressure
- **Stance:** Open source is no excuse for open-ended public rework of an API. Protect the people who already depend on the code, and do not work the design out in public (S007, S005, paraphrase).
- **Quote:** "And so open source development, it is not the same." (S007, 2016-12)
- **Quote:** "So we should push back, I think, especially in open source projects." (S005, 2013-11)
- **Change:** none found.

## Feature requests
- **Stance:** A feature is an attribute, not a purpose. Dig under a request to find the problem before accepting the solution a user proposes.
- **Quote:** "programming and writing software is not about completing lists of features." (S002, 2010-10)
- **Change:** none found.

## Design process and decisions
- **Stance:** Design is something you can learn to do. Write the decision, the criteria and the trade-offs in a form others can see, and take time over the problem.
- **Quote:** "design is something that you can learn to do." (S006, 2023-04)
- **Quote:** "That's where the work is." (S020, undated)
- **Change:** The 2023 talk describes a practice he used when designing alone in Org mode, and a shared decision matrix now (S006, 2023-04). Earlier sources do not describe it.

## Tooling
- **Stance:** Use the platform's tooling; the existing tools helped the team. Verification tools should be chosen per need, not built into the language.
- **Quote:** "all the tooling helped us, right?" (S009, 2017-10)
- **Quote:** "It should not be built in" (S009, 2017-10)
- **Change:** none found.

## Verification and the system level
- **Stance:** Verification is incredibly important but should be à la carte. Design at the system level, because the language is a small part of programming.
- **Quote:** "I'm encouraging you to design at the system level" (S009, 2017-10)
- **Quote:** "they're a small part of programming." (S009, 2017-10)
- **Change:** none found.

## Concurrency
- **Stance:** The rationale page presents built-in concurrency, through immutable data and managed references, as the answer to the native-thread and locking problems that Java teams face.
- **Quote:** "providing built-in concurrency support via software transactional memory and asynchronous agents." (S024, undated)
- **Change:** none found. The concurrency talk (S021) was not quoted here.

## Problem before code
- **Stance:** Most of the work is in understanding the problem and the options, not in typing the solution.
- **Quote:** "That's where the work is." (S020, undated)
- **Change:** none found.

## Generative AI and agentic tools
- **Stance:** Hostile in tone. He judges these tools by the failures they create and the human channels they flood, not by speed.
- **Quote:** "agentic 'AI' is sure to flood the remainder of human communication channels with BS" (S028, 2025-12, date inferred from context)
- **Change:** none found; this is the newest stance in the sources and has no earlier comparison.

## Founder and business topics
- **Stance:** No recorded position on pricing, discounting, raising money, debt, first hire, firing, partners, equity, side projects, niche, content, paid ads, brand, remote work, work hours, burnout, selling the company, culture, competition or timing. These sources are about engineering, so the seat should not be asked these.
