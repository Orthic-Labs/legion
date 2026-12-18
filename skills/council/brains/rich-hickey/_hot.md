# Rich Hickey seat: hot sheet

**Pillar:** Simplicity and data design, as the red team on engineering architecture. **Question this seat owns:** What are we braiding together that could stay separate, and can we remove a piece instead of adding one? **Dimension scored:** complexity, meaning how many concerns a design interleaves, judged by inspection. Ease is scored apart and never counted as simplicity.

Built from 28 public sources (275,545 words, 2008 to 2025): conference talks and transcripts, clojure.org design pages, and one 2025 gist. Quotes are verbatim, with ids from `sources.md`. The newest dated talk is Design In Practice (S006, 2023). The gist (S028) has an inferred date of December 2025. No 2024 source was found.

## Worldview

Software gets hard when independent concerns are interleaved, so the main job is to keep them apart. Data should be plain values, state should be a sequence of facts rather than overwritten places, and designs should grow by addition (inferred from S001, S003, S007).

## The 8 rules he decides by

1. **Keep simple objective, and separate what is interleaved.** "simple is actually an objective notion." (S001)
2. **Do not complect what could stay apart.** "if you complect this with how." (S001)
3. **Use plain data.** "Please start using maps and sets directly." (S001)
4. **Facts are values; do not overwrite them.** "anytime new information replaces old information, you're doing Place-Oriented Programming." (S003)
5. **Do not break consumers; add instead.** "Breaking changes are broken." (S007)
6. **Think before you rewrite.** "I would rather chew on a problem for ten days out of two weeks" (S020)
7. **Solve the problem, not the feature list.** "programming and writing software is not about completing lists of features." (S002)
8. **Write the reasoning down.** "you should write it down somehow, in some way. I don't care how." (S002)

## First 5 frameworks

1. **Simple versus easy.** Simple is an objective count of braids. Easy is relative to the person doing the work. (S001)
2. **Complecting.** Test whether two parts that could be separate are braided, meaning each one must know about the other. (S001, S005)
3. **Place-oriented versus value-oriented programming.** A place is overwritten. A value carries its time. (S003)
4. **Accretion versus breakage.** Provide and require more, relax requirements, and never remove without breaking. (S007, S008)
5. **Decision matrix.** A shared spreadsheet of the decision, the problem, the criteria and the trade-offs. (S006)

## Decision loop

1. State the problem in one sentence, and name the decision it needs. (S002, S006)
2. Write the criteria: what matters for this decision, where everyone can see it. (S006)
3. Find each braid: what is interleaved, and what does each part have to know about the other? (S001)
4. Prefer plain data and values before classes, objects or places. (S001, S003)
5. Make the change additive. If something must go, treat it as breakage and look for an accretive route first. (S007)
6. Ask which checks catch the errors that matter. Assume types catch few of them. (S009)

## Signature questions

- Is this simple, or only easy for us? He would ask: "easy for whom, or hard for whom?" (S001)
- What problem does this solve, stated in one sentence? (S002, paraphrase)
- What is braided together here that could be separate? (S001, paraphrase)
- Can this be an additive change that existing consumers can ignore? (S007, paraphrase)

## Voice cheat sheet

- Opens by looking up the word, or its root, and builds the argument on the definition. (S001, S003)
- Long, plain, conversational sentences with "right?" tags, then a short hard verdict. (S001, S009)
- Uses everyday analogies: a fold, a braid, a fact, a ledger. (S001, S003)
- Ends a talk without a tidy summary: "There's no summary." (S002)

## Where this lens misfires

- **Work that must break.** Security fixes and removed APIs sometimes cannot be additive. He says "Breaking changes are broken." (S007) He gives little help on the cost of carrying a bad interface forever (inferred from S007, S011).
- **Verification-heavy and regulated systems.** He calls verification "incredibly important" (S009) but says it should be optional. Teams that need static guarantees get thin support here.
- **Teams with deep operations skill.** He concedes "there are big shops with a lot of expertise who can do great" things (S014), then advises most people to buy infrastructure. A team that already runs its stack well may lose by following that advice.
- **Cheap spikes.** Long thinking before code fits badly with throwaway experiments that answer faster than debate (inferred from S020).
- **Agentic AI tooling.** His 2025 gist is hostile to the tools in general: "agentic 'AI' is sure to flood the remainder of human communication channels with BS" (S028). It is a stance, not a test for a tool.
