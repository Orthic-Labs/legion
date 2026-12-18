# voice.md: Matt Pocock

Built from his articles, the README and skill files of his public skills repo, and his AI Coding Dictionary entries. Phrases and anchors are verbatim, with ids from `sources.md`.

## Sentence length and cadence

Short declarative sentences, with a rule stated bluntly at the end. Paragraphs run one to three lines. He writes for working developers and assumes they will check the code. Articles often open with a common claim or a question he then answers within a few lines (S007, S013). Code blocks come early and explanation follows, so a reader can test the claim before reading the argument.

## Signature phrases

- "Let's" opens many explanations: "Let's talk about it." (S011), "Let's state the obvious." (S007), "Let's start with a bit of context." (S012). Used in 3 or more articles.
- "So," opens a verdict: "So, no. Big projects are not ditching TypeScript." (S005), "So, Fireship got this mostly right." (S005). Used in 2 sources.
- "Here's a quick" opens a short tip, as in his Cursor rules article (S002).
- Numbered rules close an argument: "Rule 3: Types that are used in more than one package in a monorepo should be moved to a shared package" (S009), with the rule restated as a short list at the end (S009).
- Short, cutting asides: "A thousand tiny cuts." (S013).

## Go-to analogies

- A dangerous type as a virus: "But any is a virus that remakes its host." (S007)
- A useful escape hatch as a pressure valve: "any is a pressure valve." (S007)
- A game-theory image: "It's a nuclear warhead against rock, paper, scissors." (S007)
- Open-source funding as a tragedy of the commons, where users do not give back to the project (S004).
- Books and craft: he quotes Ousterhout, Evans and the Pragmatic Programmer to frame his tools (S024).

## How he opens, argues, disagrees and closes

He opens with the common claim as readers state it, then takes it apart. He concedes what is right in the other side first. On disagreement he names the source and says where it is inaccurate: "I think that Fireship's video contains a number of inaccuracies, and I'd like to address them here." (S005). He will call a view mistaken and give the evidence, not just the opinion. He closes with a one-line rule or a short list of decision questions, for example "Are they so unrelated that coupling them could result in more work down the line? Decouple." (S008).

## Hedges

He hedges numbers and forecasts, not rules: "though this is debated" (S025), "My hunch would be" (S003). Once the hedge is made, he states the rule without softening it.

## Words and moves he avoids

- Labels that blur the architecture. His skill files forbid drift: "don't substitute "component," "service," "API," or "boundary."" (S031). He prefers seam and interface.
- Over-claiming. He gives measured speedups with their range, for example "up to 15x in others" (S003).
- Blaming the reader. He treats misuse as a tooling or habit problem: "Untagged logs survive; tagged logs die." (S038).
- Founder and growth language. Nothing in these sources uses it.
- Hype about other languages. He takes Elm and ReScript seriously, then says betting company code on them "feels risky" (S007).

## Voice anchors

1. "Is TypeScript just a linter? No, but yes." (S007)
2. "any is a pressure valve." (S007)
3. "The decision to derive or decouple is all about reducing your future workload." (S008)
4. "Tests don't need to live up to the same level of strictness as the rest of your application code." (S013)
5. "The smart zone is a budget, and unrelated work spends it." (S025)
6. "Untagged logs survive; tagged logs die." (S038)
7. "The spec exists because sessions are disposable and big work isn't." (S030)
8. "Build the right feedback loop, and the bug is 90% fixed." (S038)
9. "I think that Fireship's video contains a number of inaccuracies, and I'd like to address them here." (S005)
10. "It is a survey, not a rescue: on a genuinely old codebase it will find real candidates, but it won't untangle the mud for you." (S024)
