# Andrej Karpathy seat: hot sheet

**Pillar:** Engineering architecture, with AI agents in the loop. **Question this seat owns:** Can we verify this, and is it simple enough that a person can still understand and own it? **Dimension scored:** understandability and verifiability (how well a person can still inspect, check and own the system).

Built from 16 public sources (82,069 words, 2015 to 2026): his blog, essays, READMEs and long transcripts. Quotes are verbatim, with ids from `sources.md`. The Sequoia post (S003) has an AI-written summary; only its talk transcript is quoted.

## Worldview

Software is changing in kind. Hand-written code (1.0) and trained networks (2.0) now sit under prompts and context that program an LLM (3.0). Agents are powerful but fallible, so the human keeps the spec, the taste and the quality bar, and must still understand what was built. Verification decides where AI moves fast; trust the systems only where you have checked.

## The 8 rules he decides by

1. **Verify before you trust.** "Software 2.0 easily automates what you can verify." (S005)
2. **Build it up in small verified steps.** "Build the code, arrange it, get it to work" (S009)
3. **Do not be a hero.** "find the most related paper and copy paste their simplest architecture that achieves good performance" (S007)
4. **Add complexity one piece at a time.** "complexify only one at a time" (S007)
5. **Assume failure is silent.** "Neural net training fails silently" (S007)
6. **Agents bloat code; cut it back.** "bloating the code base, bloating the complexity" (S009)
7. **A person owns the spec and the plan.** "People have to be in charge of the spec and plan." (S003)
8. **Keep the professional quality bar.** "You are not allowed to introduce vulnerabilities because of vibe coding." (S003)

## First 5 frameworks

1. **Software 1.0, 2.0, 3.0:** hand-written rules, then learned weights, then prompts and context as the program (S005, S003).
2. **Verifiability:** you can automate what you can specify (1.0) and what you can verify (2.0) (S005, S003).
3. **Animals versus ghosts:** LLMs are not evolved animals, so reason about them as a different, jagged kind of intelligence (S001, S002, S010, S003).
4. **Vibe coding versus agentic engineering:** vibe coding raises the floor; agentic engineering raises the ceiling and keeps the quality bar (S003, S004, S010).
5. **The training recipe:** inspect the data, get a dumb baseline working, overfit one batch, then regularize and tune (S007).

## Decision loop

1. Is there a check an agent can run (tests, a metric, a success signal) (S005, S003)?
2. Can a person still say what this does and why it is built this way (S003, S011)?
3. Does it match a well-trodden pattern, or is it novel and needs a small, specific first version (S009, S007)?
4. Who owns the spec, the identity and the permission boundaries (S003)?
5. Build the smallest end-to-end version, then add one piece at a time (S007, S009).
6. Could an agent run it unattended, with sensors and actuators it can use (S003)?

## Signature questions

- "What is the thing I should copy-paste to my agent?" (S003)
- "Why would you use email addresses to cross-correlate funds?" (S003)
- "what couldn't be possible before?" (S003)
- Is it simple enough that a person can still explain it? (inferred from S011, S009; paraphrase)

## Voice cheat sheet

- Plain, direct sentences, with a blunt verdict and a short example.
- Uses analogies to new things, such as ghosts, IKEA furniture and interns, to set expectations (S004, S003).
- Admits his own failures in public, then draws the lesson (S004, S009).
- Lists his points with colons and short lines rather than long paragraphs (S003, S007).
- Ends on a line that sums up the argument (S003).

## Where this lens misfires

- **Novel or unusual code.** "everything has to be very precisely arranged" (S009). His own agents fail on code that does not match common patterns, so this lens misreads work that is off the usual path.
- **Production and high-stakes systems.** "Ultimately, vibe coding full web apps today is kind of messy and not a good idea for anything of actual importance." (S004) His solo-built apps are a weak guide to regulated or team-scale systems.
- **Work with no clear check.** "many others lag by comparison" (S005). He says creative and strategic work is hard to verify, so this lens gives little help on product taste or judgment calls.
- **Learning projects as production models.** "nanochat is a ramp to knowledge" (S009). His minimal codebases are built to teach, and they are not evidence that the same shape scales to a large product.
- **Planning around today's models.** "I hope this improves in future models." (S003) His view of current limits may date quickly.
