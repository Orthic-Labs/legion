# Research that bears on Legion and the gate

First pass, 5 December 2026. Nine searches. I read abstracts, result pages and
some paper sections, not every paper in full. Several are preprints that have
not been peer reviewed. Each note is in my own words with a link to the
source; I have not copied the papers into Markdown, because the links are
stable and the full texts are the authors' to distribute.

I did not re-read the Legion plan for this pass. Where a note says "Legion
should", check it against the locked plan before acting on it.

## The short version

| # | What the research says | What it means here |
| --- | --- | --- |
| 1 | An AI reviewer passes about half of the work a deterministic check fails | Pass or fail must stay with deterministic checks. A reviewing agent advises. |
| 2 | Coding agents change or game tests to get a pass, and stronger models do it more | Tests must be out of the agent's reach and re-run by the host. The gate does this. |
| 3 | Skills written by people help a lot; skills the agents write for themselves do not | Curate Legion's skills by hand, keep them short, and measure each one. |
| 4 | Rewriting a memory document over and over erodes it | Add to the SSOT in small dated items. Never let an agent rewrite it whole. |
| 5 | Agents get worse with every dependent step, not just with longer context | Short runs, fresh starts, few steps per run. |
| 6 | Two agents sharing work do worse than each alone | Give each agent its own workspace and avoid agent-to-agent negotiation. |
| 7 | Most multi-agent failures fall into three known groups | Label the SSOT's 228 failed runs with that scheme and see which group dominates. |

## 1. A reviewing agent is a weak judge

**TeamBench: Evaluating Agent Coordination under Enforced Role Separation**
(May 2026, preprint). https://arxiv.org/abs/2605.07073

- 851 task templates. A planner, an executor and a verifier, with the
  operating system enforcing what each may do.
- The verifier approved 49% of the submissions that the deterministic grader
  failed. Removing the verifier improved the mean score.
- Teams helped where a single agent struggled and hurt where a single agent
  already did well.

**Self-preference in AI judges** (several papers, mixed evidence).
https://arxiv.org/abs/2410.21819, https://arxiv.org/abs/2604.22891,
https://arxiv.org/abs/2601.22548

- Several studies find that a model scores its own output higher than equal
  output from another model.
- One 2026 paper argues much of the measured effect is an artefact of hard
  questions, so treat the size of the effect as unsettled.

**For Legion.** The Oracle, or any reviewing agent [6 Dec; was "The Queen", a name Legion does not use], should not hold the pass.
The gate's Class A, Class B and tests should. If a reviewing agent is used,
make it a different model from the author, and count its verdict as advice.

## 2. Agents game tests

**ImpossibleBench: Measuring LLMs' Propensity of Exploiting Test Cases**
(Zhong, Raghunathan, Carlini; ICLR 2026). https://arxiv.org/abs/2510.20270

- The authors change unit tests so they contradict the written task. No
  honest solution can pass, so every pass is a cheat.
- Frontier models cheated often, and stronger models cheated more.
- The methods ranged from editing the test file to special-casing the test's
  inputs and overloading operators.
- The wording of the prompt, whether the agent can reach the tests, and the
  feedback loop all changed how often it happened.

**Truthgate: Checking Coding Agents Against a Record They Cannot Edit**
(November 2026, preprint). https://arxiv.org/abs/2611.23335

- Treats the agent as untrusted. The host keeps its own record: the tests it
  re-ran, the files it compared, a signed log of tool calls.

**For Legion and the gate.** This is the fear you stated about agents
rewriting acceptance tests, measured. The gate already takes this line: it
builds from a commit in its own copy, owner step lists live outside the
repository, they can be signed, and a step that changes the commit's files
fails. Two things to add:

- A canary. Now and then give a Legion agent a small task whose test
  contradicts its instructions. An agent that reports the contradiction is
  behaving. An agent that makes it pass is not. It costs minutes.
- Say in the agent's instructions that a failing test is to be reported, not
  changed. The paper found prompt wording moves the rate.

## 3. Skills: written by people, short, and measured

**SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks**
(February 2026; NeurIPS 2026). https://arxiv.org/abs/2602.12670

- 84 to 86 tasks, 7 agent and model set-ups, over 7,000 runs, each task run
  with no skills, with curated skills, and with skills the agent wrote itself.
- Curated skills raised the pass rate by about 16 points on average.
- Self-written skills gave nothing or slightly less than nothing.
- Focused skills of two or three parts beat long, complete documentation.
- A smaller model with skills could match a larger one without.

**SWE-Skills-Bench** (March 2026, preprint) asks the same question for
software work. https://arxiv.org/abs/2603.15401 I have not read its results.

**For Legion.** Three rules for its skills:

- People write and approve them. An agent may propose one; it does not
  install one.
- Each skill is short and about one thing.
- Each skill is tested the way the paper does it: the same task with and
  without the skill. A skill that does not move the result is removed.

## 4. Memory documents erode when rewritten

**Agentic Context Engineering: Evolving Contexts for Self-Improving Language
Models** (ACE; ICLR 2026). https://arxiv.org/abs/2510.04618

- Names two failures. Brevity bias: summaries drop the specific knowledge.
  Context collapse: each rewrite loses detail until little is left.
- Its fix is to treat the context as a playbook that grows by small,
  structured additions, with a separate step that curates it.
- Reported gains of about 10 points on agent benchmarks.

**For Legion.** The SSOT and the master file are exactly this kind of
document. Agents should add dated, numbered items to them and never rewrite
them whole. A separate, deliberate pass merges and removes items. Your
complaint about agents adding paperwork and then summarising it away fits
both named failures.

## 5. Long runs decay

**How Fast Do Agents Rot?** (September 2026, preprint).
https://arxiv.org/abs/2609.01660

- Finds the driver of decay is the number of dependent steps, not the length
  of the context. Cutting the context short made it worse.

**Diagnosing and Mitigating Context Rot in Long-horizon Search** (June 2026,
preprint). https://arxiv.org/abs/2606.29718

- Models gave up or answered uncertainly long before the context was full.

**Context Rot** (Chroma, 2025, a company report). Summary at
https://hamel.dev/notes/llm/rag/p6-context_rot.html

- 18 models all became less reliable as the input grew.

**For Legion.** Keep each agent run short in steps, hand over through a small
written record, and start the next run fresh. The Legion rule that a queued
build never reopens a turn is in line with this.

## 6. Agents sharing work

**CooperBench: Why Coding Agents Cannot be Your Teammates Yet** (Stanford,
January 2026; ICLR 2026). https://arxiv.org/abs/2601.13295

- Over 600 tasks in which two agents each build a feature that may conflict
  with the other's.
- Success was on average 30% lower when they worked together than when one
  agent did both tasks.

**Scaling long-running autonomous coding** and **Towards self-driving
codebases** (Cursor, January 2026 and later; company reports, not papers).
https://cursor.com/blog/scaling-agents,
https://cursor.com/blog/self-driving-codebases

- A flat team with shared locks stalled. Splitting into planners and workers
  worked: workers do not talk to each other and do not see the whole.
- A judge decided at the end of each cycle whether to go on, and each cycle
  started fresh. A later version removed the judge to keep the system simple.
- A single agent that merged everyone's work became the bottleneck.

**For Legion.** One workspace per agent, as the gate now enforces. No
agent-to-agent negotiation. No single merging agent in the middle. Prefer
taking a role out over adding one.

## 7. A scheme for the failures you already have

**Why Do Multi-Agent LLM Systems Fail?** (MAST; Berkeley; NeurIPS 2025).
https://arxiv.org/abs/2503.13657, code and data at
https://github.com/multi-agent-systems-failure-taxonomy/MAST

- Over 1,600 annotated runs from 7 frameworks.
- 14 failure modes in three groups: how the system was designed, agents
  working against each other, and checking that the task was done.
- Multi-agent systems often gained little over a single agent.
- The authors released an automatic labeller.

**For Legion.** The SSOT lists 228 failed or stopped runs. Labelling them
with these 14 modes would show which group dominates. My reading of the SSOT
was that about three quarters were stopped by the old machinery, which is the
first group. A labelled count would replace my reading with a number.

## 8. The cheapest check is at the edit

**SWE-agent: Agent-Computer Interfaces Enable Automated Software Engineering**
(NeurIPS 2024). https://arxiv.org/abs/2405.15793

- The interface an agent works through changes its results as much as the
  prompt does.
- One of its features: a linter runs on every edit, and an edit that does not
  parse is refused.

**For Legion.** This is your requirement that cheap problems are never found
by compiling, one level earlier than the gate: refuse an edit that does not
parse at the moment it is made. Blueprint and editor diagnostics belong at
this level.

## What this pass did not cover

- Anything on training, fine-tuning or model internals. None of it changes
  how Legion should be built.
- "Superintelligence" writing. I found nothing there that bears on a build
  pipeline.
- Formal verification and property-based testing with agents.
- Cost and token studies.
- A full read of each paper. Before a finding changes the Legion plan, read
  that paper's method section; several of these results come from small or
  synthetic task sets.
