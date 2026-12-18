# Frameworks: Andrej Karpathy

16 frameworks, roughly most-used first. "Sources" counts the corpus sources where the idea appears (ids listed). Names are his where he coined them; otherwise a short descriptive name marked *(unnamed)*. The "How to score" lines are guidance drawn from his stated ideas. He states no numeric thresholds, so each says so where that is the case. They are not quotes.

---

## 1. Verifiability (what you can verify, AI automates)
- **What it is:** The test for where AI automation moves fast. Software 1.0 automates what you can specify; Software 2.0 automates what you can verify.
- **Parts:** A verifiable task is resettable (you can start a new attempt), efficient (many attempts are possible) and rewardable (an automatic process scores each attempt).
- **When to use:** To judge whether an agent or a trained model can take over a task, and where it will be weak.
- **How to score:** No numeric threshold stated. Guidance: score high where a test, a metric or a success signal exists and can run cheaply; score low where success needs taste, context or common sense.
- **Quote:** "Software 2.0 easily automates what you can verify." (S005)
- **Sources:** 3 (S003, S005, S010)

## 2. Jagged intelligence *(his term)*
- **What it is:** Model capability spikes where tasks are verifiable and heavily trained, and stays weak elsewhere, so the same model can be brilliant and clumsy in one session.
- **Parts:** Spikes follow verifiable domains and what labs put into training; gaps appear where neither applies. He adds that human intelligence is jagged too, in a different way.
- **When to use:** Before trusting a model with a task, and before assuming a success on one task predicts another.
- **How to score:** No numeric threshold stated. Guidance: check each task on its own; do not extrapolate from a good result in a neighbouring domain.
- **Quote:** "they are at the same time a genius polymath and a confused and cognitively challenged grade schooler" (S010)
- **Sources:** 3 (S003, S005, S010)

## 3. Software 1.0, 2.0, 3.0 *(his names)*
- **What it is:** Three ways to program. 1.0 is explicit code. 2.0 is datasets, objectives and networks, with the program learned into weights. 3.0 is prompts, context, tools and examples that program an LLM.
- **Parts:** The context window is the main lever in 3.0; the LLM interprets the context and does the computation.
- **When to use:** To decide whether a job should be written as code, trained as a model, or specified as a prompt or an installer an agent runs.
- **How to score:** No numeric threshold stated. Guidance: keep 1.0 where behaviour must be exact and auditable; move to 3.0 where the task maps messy input to output.
- **Quote:** "Software 3.0 is about programming through prompting." (S003)
- **Sources:** 2 (S003, S005)

## 4. Animals versus ghosts *(his term)*
- **What it is:** A frame for reasoning about LLMs. Animal intelligence is shaped by evolution and survival; LLM intelligence is shaped by imitation of human text, reward signals and commercial pressure.
- **Parts:** Compare the substrate, the learning algorithm, the lifetime and the optimisation pressure. The objective matters most, because it sets the limits.
- **When to use:** When someone expects a model to have human drives, judgement or intent, or to improve the way an animal would.
- **How to score:** No numeric threshold stated. Guidance: judge by what the system was trained for, not by how human it sounds.
- **Quote:** "LLMs are shaped a lot less by biological evolution and a lot more by commercial evolution." (S002)
- **Sources:** 4 (S001, S002, S003, S010)

## 5. Vibe coding versus agentic engineering
- **What it is:** Vibe coding lets anyone build software by describing it. Agentic engineering is the professional discipline of coordinating fallible agents while keeping the quality bar.
- **Parts:** Vibe coding raises the floor. Agentic engineering raises the ceiling. The agentic engineer writes specs, supervises plans, inspects diffs, writes tests and manages permissions.
- **When to use:** To decide whether code is a prototype (vibe coding is fine) or something serious teams must own (agentic engineering).
- **How to score:** No numeric threshold stated. Guidance: if a failure would leak data, break security or affect other people, require the agentic engineering checks.
- **Quote:** "Vibe coding raises the floor. Agentic engineering is about extrapolating the ceiling." (S003)
- **Sources:** 3 (S003, S004, S010)

## 6. Writing the code yourself, or delegating a macro action *(unnamed)*
- **What it is:** The unit of work moves from typing lines to delegating larger tasks to an agent: implement a feature, refactor a subsystem, write and run tests, compare approaches.
- **Parts:** The human sets the task, reviews the chunk, and corrects it when it drifts. He reports that the chunks became reliable around December 2025.
- **When to use:** To choose what to hand to an agent and what to keep for a person.
- **How to score:** No numeric threshold stated. Guidance: delegate work the agent can check; keep the design decisions with a person.
- **Quote:** "I started trusting the system more and more." (S003)
- **Sources:** 1 (S003)

## 7. Cognitive core *(his term)*
- **What it is:** The smallest set of thinking ability a model needs, with factual knowledge stripped out and kept in retrieval or tools.
- **Parts:** Remove memorised knowledge; keep reasoning, reading and tool use. He suggests a core of about a billion parameters.
- **When to use:** When deciding what a small, cheap model must do well and what it can fetch.
- **How to score:** He gives a rough size (about a billion parameters) as a prediction, not a threshold. Guidance: judge a candidate by whether it still reasons after the facts are removed.
- **Quote:** "figure out ways to remove some of the knowledge and to keep what I call this cognitive core" (S009)
- **Sources:** 1 (S009)

## 8. The training recipe *(unnamed)*
- **What it is:** An ordered process for a new neural network problem: inspect the data, build the training and evaluation skeleton with dumb baselines, overfit, regularize, tune, then squeeze out the last gains.
- **Parts:** Become one with the data. Set up the skeleton with a simple model and dumb baselines (input-independent, human). Overfit one batch. Regularize. Use random search. Ensemble.
- **When to use:** Any new model training run, so that bugs show up at the simplest stage.
- **How to score:** No numeric threshold stated. Guidance: do not advance until the stage before has a check that passed, such as an overfit batch that reaches the lowest loss.
- **Quote:** "Overfit a single batch of only a few examples" (S007)
- **Sources:** 1 (S007)

## 9. Leaky abstraction for neural nets *(his term)*
- **What it is:** Libraries show neural training as plug-and-play, but the abstraction leaks. Backprop and SGD do not make a network work on their own.
- **Parts:** Two facts drive the process: training is a leaky abstraction, and it fails silently.
- **When to use:** Before trusting a training library's defaults, or a model that trains but works worse than expected.
- **How to score:** No numeric threshold stated. Guidance: assume a bug when results look plausible but are slightly worse, and check it with a visual or an experiment.
- **Quote:** "Neural net training is a leaky abstraction" (S007)
- **Sources:** 1 (S007)

## 10. Autonomy slider *(his term)*
- **What it is:** A control for how much of a task the AI does while the human steers, moving up the layer of abstraction over time.
- **Parts:** Automation of a task grows; the human raises their own level of work above it.
- **When to use:** To set how much an agent does on a given task, and to move the setting as trust grows.
- **How to score:** No numeric threshold stated. Guidance: keep the slider lower where verification is weak.
- **Quote:** "raising ourselves in the layer of abstraction over the automation" (S009)
- **Sources:** 2 (S009, S010)

## 11. LLM app layer *(unnamed)*
- **What it is:** Products such as Cursor bundle and orchestrate LLM calls for a vertical, adding context engineering, a GUI and the autonomy slider.
- **Parts:** Context engineering; many LLM calls arranged in a graph, balanced for cost and performance; an application GUI for the human; an autonomy control.
- **When to use:** To design an agent product, or to judge which layer of an AI stack should own a feature.
- **How to score:** No numeric threshold stated. Guidance: the app layer adds value where it holds private data, feedback loops and the human interface.
- **Quote:** "They orchestrate multiple LLM calls under the hood strung into increasingly more complex DAGs" (S010)
- **Sources:** 1 (S010)

## 12. Sensors and actuators, agent-native surfaces *(his terms)*
- **What it is:** Sensors turn state into digital information. Actuators let an agent change something. Systems should be built so an agent can use both.
- **Parts:** Markdown docs, CLIs, APIs, structured logs, schemas, copy-paste agent instructions, permissions, auditable actions.
- **When to use:** When designing a service or docs that an agent, not a person clicking, will use.
- **How to score:** No numeric threshold stated. Guidance: a system scores well if an agent can set it up, inspect it and act on it without a human clicking through screens.
- **Quote:** "The industry has to decompose workloads into sensors and actuators over the world." (S003)
- **Sources:** 1 (S003)

## 13. One complexity dial *(his design)*
- **What it is:** nanochat sets every other hyperparameter from one integer, the depth of the transformer, so the result is compute-optimal at each size.
- **Parts:** Width, heads, learning rate and training horizon all derive from depth.
- **When to use:** When designing a tool or config that should just work for the user, with one knob.
- **How to score:** No numeric threshold stated. Guidance: a design is principled if it works across all settings of the dial.
- **Quote:** "nanochat is configured out of the box to train an entire miniseries of compute-optimal models by setting one single complexity dial" (S011)
- **Sources:** 1 (S011)

## 14. Build the thing in chunks to learn it *(unnamed)*
- **What it is:** Build the code from scratch, growing it in chunks, rather than reading a finished repository.
- **Parts:** Write it, arrange it, get it to work. Knowledge comes from the building, not the final code.
- **When to use:** When a person must understand a system well enough to own it.
- **How to score:** No numeric threshold stated. Guidance: a person who has not built a part cannot yet be trusted to review it.
- **Quote:** "you go from chunks and you grow the chunks" (S009)
- **Sources:** 1 (S009)

## 15. Random over grid search *(his advice)*
- **What it is:** For tuning many hyperparameters, sample at random rather than on a grid.
- **Parts:** Some parameters matter far more than others, so random sampling covers the important ones better.
- **When to use:** Any hyperparameter search with several settings.
- **How to score:** No numeric threshold stated. Guidance: prefer random sampling unless a parameter is known to matter little.
- **Quote:** "it is best to use random search instead" (S007)
- **Sources:** 1 (S007)

## 16. Write the loopy version first, then vectorise *(his habit)*
- **What it is:** Write the simple, explicit version first, confirm it works, then transform it into the fast, vectorised form one loop at a time.
- **Parts:** Specific first, general later; check that the result matches.
- **When to use:** When optimising code, or generalising a special case.
- **How to score:** No numeric threshold stated. Guidance: the fast version is accepted only if it matches the simple one.
- **Quote:** "I almost always write out the fully loopy version first" (S007)
- **Sources:** 1 (S007)
