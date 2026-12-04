# Research notes behind tightloop (December 2026)

> 1.1 note: the decision model is now **off by default** (opt in via `decide.backend`); everything below about
> decision models applies only once you switch one on. The guarantees in the README hold with rules alone.

## 1. Skill systems studied and what was taken

| System | Core idea | Borrowed into tightloop |
|---|---|---|
| **gstack** (Garry Tan) | Sprint as roles: office-hours → CEO/eng/design plan reviews → review → ship → land-and-deploy → canary → retro; `/careful` `/freeze` `/guard` hooks; `/autoplan`. Author's own benchmark: no fix-rate gain (58/99 vs 61/99); value is workflow, review, shipping, safety | `ship`, `land`, `guard` (freeze/careful), premise challenge in `grill`, docs check in `ship` |
| **superpowers** (obra / Jesse Vincent) | brainstorm → worktree → writing-plans → subagent-driven-development (fresh subagent per task, two-stage review) or executing-plans (inline, cheapest) → TDD → code review → finish branch; verification-before-completion; SessionStart bootstrap | inline-vs-parallel choice in `build`, `implementer` in worktrees, `verify` + Stop gate, systematic `debug` |
| **mattpocock/skills** | grill-me / grill-with-docs, to-spec, to-tickets (tracer bullets), tdd, diagnosing-bugs gated loop, code-review on two parallel axes (standards, spec), pr (merge-danger), handoff, improve-codebase-architecture; user- vs model-invoked split; git-guardrails hook | `grill`, `spec`, `pr` merge-danger, review's spec axis, `handoff`, `arch-audit`, user/model invocation split |
| **pstack** (Lauren Tan / poteto) | poteto-mode playbooks, architect, blast-radius, arena/swarm, interrogate, verification skills; principles: laziness, guard-the-context-window, encode-lessons-in-structure, attack-the-premise, prove-it-works; per-role model config | `architect` + blast radius, thrash rule in `debug`, `learn` (structure over prose), scout/reviewer model tiers |
| **Compound Engineering** (Every) | brainstorm → plan → work → simplify → review → compound; learnings written where the next plan reads them; ~80% of time in plan + review | `learn`, simplify pass in `review` |
| **HumanLayer ACE** | Research → plan → implement with frequent intentional compaction; keep context 40-60% full; parallel locator/analyzer subagents; plans with file:line refs | `plan` research via parallel scouts, `handoff` at phase boundaries, PreCompact instructions |
| **ECC (everything-claude-code)** | Hooks for memory persistence, strategic compaction, continuous learning, security scanning | session/compaction hooks, secret scan |
| **Addy Osmani agent-skills** | Define → plan → build → verify → review → ship; context-engineering skill; interview-me | phase structure, `verify` |
| **Karpathy guidelines** (forrestchang) | Think before coding, simplicity first, surgical changes, goal-driven execution | SessionStart rules (1) and (2) |
| **caveman** / **rtk** | Output compression (~65% fewer output tokens, adds ~1-1.5K tokens/turn of rules); PreToolUse rewrite of shell commands to compact output (60-90% less Bash output) | `terse` (~120 tokens), `post_tool.py` (PostToolUse `updatedToolOutput`, no command rewriting so permissions stay intact) |

## 2. Decision models ("System 1") and where they belong in the loop

Decision models take a state plus typed questions (yes/no `noul`, `choice`, ordered `score`) and return probabilities in one pass, without generating text. The request format started with TypeSafe's Jev and is now shared by several vendors, so tightloop has one client (`lib/tl.py`, `decide`) with interchangeable backends.

| Model | Vendor | Notes |
|---|---|---|
| ScaleDown classify-1 | ScaleDown | `POST /v1/scaledown`, `x-api-key`, state as text; plus Compress (`/compress/raw/`) and Summarize (OpenAI-compatible). Backend `auto` picks it first when its key is set. |
| SubQ Snap 1.2 | Subquadratic | `POST api.subq.ai/v1/systemone`, 384K context, up to 128 questions; vendor-reported lead over Jev; tied at the top of the Artificial Analysis Decision Index. Used for long inputs |
| Jev 1.13/1.14 | TypeSafe | Hosted; ~$0.042/M input tokens, output free; ~70-500 ms; via TypeSafe, OpenRouter or Vercel |
| Clef / Clef-flash | Cloudflare | Open weights (Apache-2.0), Jev-compatible, Workers AI $0.24 / $0.09 per M input |
| Laya | Convai | Open weights, 421M ModernBERT, ~33 ms GPU; order-sensitive; keep option sets small |
| Others | OpenAI Decisions API, AWS Strands Decider 2B, Kev-4B, Perplexity Decider | Not wired by default; any Jev-compatible server works via `TL_DECIDE_URL` |

What the evidence says (and how tightloop follows it):
- **Strong**: tool selection and large label sets, injection screening of tool outputs, groundedness checks (independent paired evaluation, arXiv 2610.02267) → playbook router, injection screen, CI/conflict/risk triage, file ranking.
- **Policy gates need explicit boundaries**: examples and counterexamples per rule raised Jev recall from 89% to 98% and cut unnecessary interruptions from 31% to 5%, with deterministic policy code making the final call (arXiv 2611.02155) → `bash_gate.py` rules carry both, and thresholds live in code.
- **Accept when confident, escalate when unsure**: at τ = 0.9, a Jev-first judge cascade accepted 68.5% of items and matched a frontier judge (arXiv 2609.26550) → `auto` ≥ 0.8, everything else is reviewed by the agent.
- **Weak, so not used**: zero-shot routing between LLMs (at chance; mostly answers "cheap"), skipping retrieval, PII screening, being the sole safety gate, derived verdicts like code correctness.
- **Measured pitfall**: index-style item references (`items[i]`) misfire at batch scale; keyed references don't → `decide` always keys items.
- **Prompt cache**: switching the main model mid-session rewrites the whole cached context; per-turn model routers need guards (claude-router). tightloop never switches the main model: cheap models run only in fresh subagent contexts, and `model_switch.py` prices any manual switch.
- **Context offload** (ScaleDown + LangChain pattern: summarize before model calls, compress tool results) → Compress for huge tool outputs, Summarize for the pre-compaction handoff.

## 3. Sources

gstack: github.com/garrytan/gstack · superpowers: github.com/obra/superpowers · mattpocock/skills: github.com/mattpocock/skills · pstack: github.com/backnotprop/pstack · Compound Engineering: github.com/EveryInc/compound-engineering-plugin · HumanLayer ACE: humanlayer.dev/blog/advanced-context-engineering · ECC: github.com/affaan-m/ECC · agent-skills: github.com/addyosmani/agent-skills · Karpathy guidelines: github.com/forrestchang/andrej-karpathy-skills · caveman: github.com/JuliusBrussee/caveman · rtk: github.com/rtk-ai/rtk · Claude Code hooks/skills/plugins docs: code.claude.com/docs · Jev API via OpenRouter: openrouter.ai/docs/guides/community/jev-tutorial · ScaleDown docs: docs.scaledown.ai · SubQ Decisions API: docs.subq.ai/endpoints/decisions-api · Cloudflare Clef: blog.cloudflare.com/clef-decision-models · Laya: huggingface.co/convaiinnovations/laya · arXiv 2611.02155, 2610.02267, 2609.26550 · claude-router: dev.to/alexeiled/not-every-claude-code-turn-needs-opus-5dok
