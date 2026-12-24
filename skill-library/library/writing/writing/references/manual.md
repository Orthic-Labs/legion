# Writing

Budget and route table: [`../SKILL.md`](../SKILL.md) (`## Route`). This manual holds the quality gates for
mixed campaigns and full rubrics. A project's brand rules file, when it has one, wins over these gates.

## Writing contract

1. Load `/brand` when branded.
2. Establish audience, purpose, desired action, source/proof constraints, and format before drafting.
3. Never fabricate quotes, statistics, testimonials, founder stories, experience, or product proof.
4. Use research and citations when factual depth matters; distinguish sourced fact from editorial
   judgment.
5. Run the selected guide's anti-slop and quality gate before delivery.
6. If copy will be judged inside a rendered page or app, flag that Designer owns qualitative
   hierarchy, Audit Visual owns rendered-state evidence, & QA owns functional/browser checks;
   text alone cannot prove layout or behavior.
7. **Hard-constraint verification.** When the brief sets a strict length (X-word caption, thread limit,
   meta description ≤ ~155 chars) — LLMs routinely overshoot — count the final output and trim to fit
   before delivery. A piece that violates a hard platform limit is not done.

## Quality gates

- **Anti-slop pass (mandatory).** Every prose deliverable — copy, captions, blog posts, scripts,
  emails, microcopy — passes `../../../_shared/anti-slop.md` before shipping: edit mode when drafting,
  detect mode when reviewing someone else's draft. Brand card precedence stands: brand voice rules
  in the project's brand rules file win over the anti-slop list where they conflict.
- **Parametric contract (mandatory).** Follow `../../../_shared/parametric-design.md`: parametrize tone,
  structure, hook, and evidence-density axes before drafting. For any non-trivial piece, generate
  ≥3 meaningfully different directions (divergent phase) before converging on one. Treat a later
  revision as an axis mutation ("make it bolder" -> `copy_tone ↑`), not a fresh redraft.

## Boundaries

- Commercial direction, launch strategy, positioning process, growth, or CRO decision -> `marketing`.
- Paid-media setup, targeting, bids, budgets, performance audit -> `ads`.
- Social calendar, platform strategy, distribution, cadence -> `social`.
- Website/app implementation or static graphic composition -> `designer`. **Landing-page copy** is
  design-coupled: once approved, offer to route it to `designer` to build the layout — don't leave copy
  in a text file for the user to wire up. Landing copy also gets a search pass: align H1/subheads/meta
  with intent (`/seo`) before finalising, not just persuasion.
- Operational procedures (moved from SKILL.md): do not infer them from audience roles. Include procedures in factual drafts only when supplied or authorized; label optional recommendations as suggestions outside the draft; provide staff or customer script guidance when explicitly requested.
