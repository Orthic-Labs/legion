# Positions: Andrej Karpathy

Stances on engineering-architecture questions, each with a verbatim quote, source id and date. Where he changed his mind, both views sit side by side with dates, and the newer one is marked. Topics with no evidence say "no stated position". Founder topics are at the end.

---

## Build versus buy, and dependencies
- **Stance:** Prefers small code with no dependencies where it can be written cheaply, and will write his own component with agent help rather than adopt a library he does not need.
- **Quote:** "a single file of 200 lines of pure Python with no dependencies" (S006, 2026-02-12); "I vibe coded my own custom highly efficient BPE tokenizer in Rust instead of having to adopt existing libraries" (S010, 2025-12-19)

## Libraries, frameworks and their docs
- **Stance:** Docs are still written for humans, and he wants them written for agents: Markdown, copy-paste instructions, CLIs.
- **Quote:** "When I use frameworks or libraries, the docs are still written for humans." (S003, 2026-04-30); "The docs could be Markdown." (S004, 2025-04-27)

## Abstraction and configuration
- **Stance:** Avoids heavy configuration layers. One dial drives the rest, and the code has no framework-style machinery.
- **Quote:** "there are no giant configuration objects, model factories, or if-then-else monsters in the code base" (S011, undated README)
- **Note:** For neural nets he warns the abstraction leaks, so a clean API hides real failure modes (S007, 2019-04-25).

## Simplicity versus flexibility
- **Stance:** Simple, hackable code over an exhaustively configurable framework. Simplicity is the way to teach and to iterate.
- **Quote:** "minimal, readable, hackable, maximally-forkable" (S011, undated README)

## Rewrites and building from scratch
- **Stance:** Learns and owns systems by building them in chunks, and rebuilds a known component to understand it.
- **Quote:** "Build the code, arrange it, get it to work" (S009, 2025-10-17); "you go from chunks and you grow the chunks" (S009, 2025-10-17)

## Testing and verification of training
- **Stance:** Verify each stage with a check that must pass before moving on. Reproducibility and sanity checks come before tuning.
- **Quote:** "Overfit a single batch of only a few examples" (S007, 2019-04-25); "Always use a fixed random seed" (S007, 2019-04-25)
- **Note:** For AI-written application code, no stated position on test coverage beyond the checks above.

## AI-written code: quality
- **Stance (2026, newer):** Reviews agent code closely and accepts it only with the quality bar kept. The code is often poor even when it works.
- **Quote:** "When I look at the code, sometimes I get a heart attack." (S003, 2026-04-30)
- **Stance (2025, older):** Agent code bloats the codebase, and it is "not net useful" without a person cleaning it up.
- **Quote:** "bloating the code base, bloating the complexity" (S009, 2025-10-17)

## AI-written code: disclosure in contributions
- **Stance:** Contributors must disclose LLM-written parts they did not write or do not fully understand.
- **Quote:** "please declare any parts that had substantial LLM contribution and that you have not written or that you do not fully understand" (S011, undated README)

## Simplicity of the stack (monolith versus serverless or services)
- **Stance (2025):** Prefers a simpler backend over the serverless setup he found hard to deploy, and he treats the deployment chain as the real cost.
- **Quote:** "something a lot simpler than the serverless multiverse of" (S004, 2025-04-27)
- **Note:** He names the wiring of hosting, auth, payments and DNS as the hard part, and no stated position on monolith versus services for large systems.

## Deployment and platforms
- **Stance:** Wants platforms that come with the basics pre-built and an agent that can deploy the whole thing without manual clicking.
- **Quote:** "Some app development platform could come with all the batteries included." (S004, 2025-04-27); "I would hope I could prompt an LLM: build MenuGen." (S003, 2026-04-30)

## Local agents versus cloud agents
- **Stance:** Runs agents on the developer's own machine, with local environment, data and secrets, rather than in cloud containers.
- **Quote:** "it makes more sense to run the agents directly on the developer" (S010, 2025-12-19)

## Tooling and setup
- **Stance:** Invest in your own setup and use every feature of the tools available, as engineers always have with their editors.
- **Quote:** "You invest in your setup and use what is available." (S003, 2026-04-30); "Engineers have always done this with tools like Vim or VS Code." (S003, 2026-04-30)

## Speed versus correctness
- **Stance:** Speed is available, but the quality bar stays. Vibe coding is not allowed to lower it.
- **Quote:** "You are not allowed to introduce vulnerabilities because of vibe coding." (S003, 2026-04-30); "Spoiler: you can." (S003, 2026-04-30) on going faster

## Security
- **Stance:** Security mistakes are the main risk when code is released to users, so a coding agent must be held to that bar.
- **Quote:** "any kind of mistake leads to a security vulnerability or something like that" (S009, 2025-10-17)

## Vibe coding versus agentic engineering (changed term and view)
- **Stance (2025-04, older):** Full vibe-coded web apps are "messy and not a good idea for anything of actual importance."
- **Quote:** "Ultimately, vibe coding full web apps today is kind of messy and not a good idea for anything of actual importance." (S004, 2025-04-27)
- **Stance (2026-04, newer):** Vibe coding raises the floor; agentic engineering is the professional discipline that keeps the quality bar and is what serious teams need.
- **Quote:** "Vibe coding raises the floor. Agentic engineering is about extrapolating the ceiling." (S003, 2026-04-30)

## Trust in coding agents (changed view)
- **Stance (2025, before December):** Agents were useful but needed frequent correction.
- **Quote:** "Claude kept hallucinating deprecated APIs, model names, and input/output conventions" (S004, 2025-04-27)
- **Stance (December 2025 onward, newer):** A step change; the generated code became reliable enough that he trusted it more.
- **Quote:** "I started trusting the system more and more." (S003, 2026-04-30)

## Agents as junior staff
- **Stance:** Agents are capable but need supervision, taste and oversight from a person.
- **Quote:** "Right now the agents are like interns." (S003, 2026-04-30); "My Claude Code or Codex, they still feel like this elementary-grade student." (S009, 2025-10-17)

## Build the design, then let agents fill the detail
- **Stance:** The person designs the spec and the top-level categories; agents do the work underneath.
- **Quote:** "design a detailed spec, maybe basically the docs, and get agents to write them" (S003, 2026-04-30)

## Verifiability and where AI improves fastest
- **Stance:** Tasks that can be checked get improved fastest, and labs decide which domains are trained.
- **Quote:** "Verifiability makes something tractable in the current paradigm because you can throw a huge amount of reinforcement learning at it." (S003, 2026-04-30)

## Benchmarks
- **Stance:** Distrusts benchmark scores, because labs train against verifiable environments near the benchmarks.
- **Quote:** "my general apathy and loss of trust in benchmarks in 2025" (S010, 2025-12-19)

## Hiring engineers
- **Stance:** Puzzles are the old paradigm. Test a candidate with a large project built with agents, then try to break it.
- **Quote:** "give someone a big project and see them implement it" (S003, 2026-04-30)

## Documentation for agents
- **Stance:** Write for the agent first. The user is increasingly the human's agent.
- **Quote:** "the docs are still written for humans" (S003, 2026-04-30); "Instruct and empower their LLM." (S004, 2025-04-27)

## Hyperparameter search and learning rate
- **Stance:** Random sampling over grid search. Disable learning rate decay by default and tune it last.
- **Quote:** "it is best to use random search instead" (S007, 2019-04-25); "In my own work I always disable learning rate decays entirely" (S007, 2019-04-25)

## Model size and capability
- **Stance:** A small reasoning core, perhaps about a billion parameters, with knowledge kept outside the weights.
- **Quote:** "cognitive cores that are very good at even a billion parameters" (S009, 2025-10-17)

## Reinforcement learning and compute spend
- **Stance:** Verifiable reinforcement learning gives high capability per dollar and absorbed much of the 2025 compute.
- **Quote:** "Running RLVR turned out to offer high capability" (S010, 2025-12-19)

## Cost of training
- **Stance:** Training to a GPT-2 level is now cheap enough to be a teaching and iteration tool.
- **Quote:** "accessible to work with end to end on budgets of" (S011, undated README)

## Data quality
- **Stance:** Look at the data, because outliers almost always reveal bugs in quality or preprocessing.
- **Quote:** "The outliers especially almost always uncover some bugs in data quality or preprocessing." (S007, 2019-04-25)

## Education and understanding
- **Stance:** Education is building ramps to knowledge; the person must keep their own understanding, even when agents do the work.
- **Quote:** "education is the very difficult technical process of building ramps to knowledge" (S009, 2025-10-17); "You can outsource your thinking, but you can't outsource your understanding." (S003, 2026-04-30)

## Monetising his own apps
- **Stance:** Charges a small markup on credits for his own app.
- **Quote:** "I pocket some good and honest 10% markup" (S004, 2025-04-27)

## Founder topics: no stated position
Pricing strategy, discounting, raising money, debt, first hire, firing, partners, equity, focus versus diversification, niche, content, paid ads, brand, remote work, work hours, burnout, selling the company, culture, metrics, competition and timing. No recorded position in this corpus.
- **Partial, inferred only:** he runs many side projects and says "My side-projects folder is extremely full with random things." (S003, 2026-04-30). That describes his habit, not a view on focus.
