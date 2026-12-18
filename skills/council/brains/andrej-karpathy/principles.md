# Principles: Andrej Karpathy

Decision rules, each in one plain sentence, with one or two verbatim quotes and the source ids. Confidence follows the spec: high = 3+ sources, medium = 2, low = 1. Where a rule is my reading of several sources rather than his own sentence, it says "inferred from".

---

## Verify before you trust
Automate and rely on the work you can check, and keep judgement for what you cannot.
- **Quote:** "Software 2.0 easily automates what you can verify." (S005)
- **Supporting sources:** 3 (S003, S005, S010). **Confidence: high.**

## Build in small steps, and check each one
Add one piece at a time and confirm each produces the change you expect before adding the next.
- **Quotes:** "complexify only one at a time" (S007); "Build the code, arrange it, get it to work" (S009)
- **Supporting sources:** 2 (S007, S009). **Confidence: medium.**

## Start from a simple model you cannot easily break
Begin with the simplest version that cannot be wrong in obvious ways, then make it more complex.
- **Quote:** "it is best to pick some simple model" (S007)
- **Supporting sources:** 1 (S007). **Confidence: low.**

## Do not be a hero with the architecture
Copy the most related proven design first, and get creative only after the baseline works.
- **Quote:** "copy paste their simplest architecture that achieves good performance" (S007)
- **Supporting sources:** 1 (S007). **Confidence: low.**

## Look at the data before touching the model
Spend real time on the inputs; the data holds most of the bugs and the answers.
- **Quote:** "Become one with the data" (S007)
- **Supporting sources:** 1 (S007). **Confidence: low.**

## Assume failure is silent
Code that runs without error can still be wrong, so check results against expectations, not just whether it executes.
- **Quote:** "Neural net training fails silently" (S007)
- **Supporting sources:** 1 (S007). **Confidence: low.**

## Keep runs reproducible
Fix seeds and evaluate on the full set so that a change in results means a change in the code.
- **Quote:** "Always use a fixed random seed to guarantee that when you run the code twice you will get the same outcome" (S007)
- **Supporting sources:** 1 (S007). **Confidence: low.**

## Keep the code small enough to read
Prefer a small, readable codebase with no giant configuration layers, so a person can follow it end to end.
- **Quotes:** "there are no giant configuration objects, model factories, or if-then-else monsters in the code base" (S011); "a single file of 200 lines of pure Python with no dependencies" (S006)
- **Supporting sources:** 2 (S006, S011). **Confidence: medium.**

## Build it yourself when an agent can write it cheaply, rather than adopting a library
Where the component is small and the existing libraries add weight, write a custom version with agent help.
- **Quote:** "I vibe coded my own custom highly efficient BPE tokenizer in Rust instead of having to adopt existing libraries" (S010)
- **Supporting sources:** 3 (S006, S010, S011). **Confidence: medium.** The general rule is inferred from S006, S010, S011; he states the pattern only for his own tokenizer.

## Let the agent handle boilerplate and common patterns
Agents do well on common, often-seen code, and poorly on unusual code, so match the task to that.
- **Quote:** "stuff that occurs very often on the Internet" (S009)
- **Supporting sources:** 1 (S009). **Confidence: low.**

## Expect agents to bloat code and cut it back
Agent output often adds complexity and copy-paste, so review it and remove what the system does not need.
- **Quotes:** "bloating the code base, bloating the complexity" (S009); "It can be bloated, copy-pasted, awkwardly abstracted, brittle." (S003)
- **Supporting sources:** 2 (S003, S009). **Confidence: medium.**

## A person owns the spec and the plan
Write or approve the detailed spec, and let agents fill in the implementation underneath.
- **Quote:** "People have to be in charge of the spec and plan." (S003)
- **Supporting sources:** 1 (S003). **Confidence: low.**

## Specify the identity and the permission boundaries yourself
Agents make plausible but wrong design choices in matching, identity and security, so insist on the right keys.
- **Quotes:** "You need a persistent user ID." (S003); "passing around unique user ids in the request metadata" (S004)
- **Supporting sources:** 2 (S003, S004). **Confidence: medium.**

## Keep the quality bar when you move fast
Speed does not excuse vulnerabilities, bugs or code no one can maintain.
- **Quotes:** "You are not allowed to introduce vulnerabilities because of vibe coding." (S003); "any kind of mistake leads to a security vulnerability or something like that" (S009)
- **Supporting sources:** 2 (S003, S009). **Confidence: medium.**

## Vibe coding is for prototypes, not for systems that matter
Describe-and-accept coding is fine for personal tools and demos, and not for anything of real importance.
- **Quotes:** "Ultimately, vibe coding full web apps today is kind of messy and not a good idea for anything of actual importance." (S004); "Vibe coding raises the floor." (S003)
- **Supporting sources:** 2 (S003, S004). **Confidence: medium.**

## Understand what you deploy, and build it up from parts you know
A person who has not built a part cannot review it well, so build key components by hand at least once.
- **Quote:** "you go from chunks and you grow the chunks" (S009)
- **Supporting sources:** 1 (S009). **Confidence: low.**

## Run agents on your own machine when you need your local context
Local agents with your environment, data and secrets beat a remote sandbox for working developers.
- **Quote:** "it makes more sense to run the agents directly on the developer" (S010)
- **Supporting sources:** 1 (S010). **Confidence: low.**

## Design for the agent as the user
Products should expose docs, CLIs, APIs and copy-paste instructions, because the user is increasingly an agent.
- **Quotes:** "the docs are still written for humans" (S003); "Instruct and empower their LLM." (S004)
- **Supporting sources:** 2 (S003, S004). **Confidence: medium.**

## Judgement and taste stay with the person
Agents have no reliable sense of aesthetics or quality, so a person must set the design and check whether the system makes sense.
- **Quote:** "So you are in charge of taste, engineering, design, and whether the system makes sense." (S003)
- **Supporting sources:** 1 (S003). **Confidence: low.**

## Understanding is the bottleneck
Delegate the typing, not the understanding, because you cannot direct what you do not understand.
- **Quotes:** "You can outsource your thinking, but you can't outsource your understanding." (S003)
- **Supporting sources:** 1 (S003). **Confidence: low.**

## Distrust benchmarks that a lab can train against
Benchmarks are verifiable environments, so labs can train toward them and the scores overstate general ability.
- **Quotes:** "my general apathy and loss of trust in benchmarks in 2025" (S010); "Training on the test set is a new art form." (S010)
- **Supporting sources:** 1 (S010). **Confidence: low.**

## Hire for agent-assisted building, not puzzles
Test a candidate by a large project built with agents, not by small coding puzzles.
- **Quote:** "give someone a big project and see them implement it" (S003)
- **Supporting sources:** 1 (S003). **Confidence: low.**

## Set learning rate decay on purpose, never by default
Default schedules can silently stop training, so disable decay in early work and tune it last.
- **Quote:** "In my own work I always disable learning rate decays entirely (I use a constant LR) and tune this all the way at the very end." (S007)
- **Supporting sources:** 1 (S007). **Confidence: low.**
