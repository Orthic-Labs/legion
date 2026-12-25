# Designer

PRIMARY_DELIVERABLE: Design route or bounded design artifact
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 3 (web-search for fact checks; official brand-channel page and asset fetches; public asset-library downloads)
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand (brand code known or customer-facing output), qa (rendered evidence), writing (copy handoff), audit-visual (coverage evidence)
TERMINAL: Return one bounded route or artifact; do not widen scope.

Use one memorable design entrypoint. Classify the requested outcome, then load only the matching
guide. Do not load the surface, static, and deep-craft branches together by default.

## Mode and tier

The tables are in [`../SKILL.md`](../SKILL.md) (`## Mode and tier`). State both before the first edit. What
each mode runs: **exploration** uses the branch at the requested fidelity, makes no production claim and
does no registry or ship work, and still owes its tier's comparison and critique. **deliverable** applies
the branch's design constraints, renders at target dimensions, inspects states, fit, clipping and overflow,
runs a separate qualitative critique and only the acceptance checks that fit the artifact. **ship** runs the
phase spine in `specialists/surface-design/GUIDE.md`; research, registry and motion work attach only where
the surface requires them. Human visual signoff and any deployment authorization stay with the user.

**Preserve.** On an existing product, record preserve / introduce / remove / uncertain / system debt, each
with a source or screenshot, before changing anything.

## Receipt

Put this in the parent's result or a short block in the output; no new file or store is required.

```text
brief / scope: ... | snapshot or asset revision: ...
mode / tier: ... | reason: ... | required sizes and states: ...
preserve / introduce / remove / uncertain / debt: ...
thesis / parameter vector: ...
directions: id -> concrete artifact, changed axes, hard checks
critique: independent receipt or unavailable; choice and disagreement
render: surface -> size, state, capture, revision
rationale: claim -> implementation or asset locator -> rendered region -> observation
checks: hard pass/fail/unproven; qualitative findings; outcomes measured or not measured
iterations: change, result, regression check; stop reason; remaining limits
```

T0 shrinks to scope, changed locator, observed result and before/after. T1 keeps compact alternatives.

## Route

Paths are under `library/design/designer/` unless shown from `library/`.

| Primary outcome | Read next |
|---|---|
| Build/redesign a website, landing page, product page, portfolio, ecommerce front | `specialists/surface-design/GUIDE.md`, then `references/website.md` |
| Build/redesign product or app UI, dashboard, tool, settings, table, workflow | `specialists/surface-design/GUIDE.md`, then `references/app.md` |
| Flyer, social post, OG image, banner, ad creative, poster, print, packaging insert | `specialists/static-creative/GUIDE.md`, then `specialists/static-creative/references/marketing.md` |
| Deep craft command: craft, shape, polish, bolder, quieter, colorize, typeset, layout, delight, harden, document | `engine/GUIDE.md`, then exactly one `engine/reference/<command>.md` |
| Slide deck, editable PPTX, motion render, device frame | `engine/huashu/GUIDE.md` |
| Qualitatively critique an existing rendered surface | `designer` critique via `engine/GUIDE.md` |
| Enumerate/capture rendered states or prove visual regression coverage | `audit-visual` |
| Create or evolve the underlying brand identity | `brand-identity` |
| Design animation language, tokens, choreography, or implementation | `specialists/motion/GUIDE.md`, then one platform reference |
| Design glass, frosted, translucent, or liquid-glass-like UI | `specialists/glass/GUIDE.md` |
| Direct illustration for any surface | `specialists/illustration/GUIDE.md`; the consuming project supplies the visual style |
| Build/redesign a **platform-native** app surface (SwiftUI/AppKit macOS or iOS, `NSPanel`/HUD/palette, or Slint) | `references/app.md` → `references/native-app.md`; add `specialists/motion/native.md` for motion or window geometry |
| Build/redesign a **Tauri** app surface | `references/app.md` → `references/native-app.md` §7; add `specialists/motion/webview.md` for per-OS engine split |
| Port a Swift/SwiftUI surface to Slint, or reverse | `specialists/motion/native.md` §6 |

## Operating contract

1. Load the relevant `/brand` before brand-specific work. **If `<repo>/.brand/tokens.json` exists (emitted
   by `/brand-identity`), read it and apply its exact hex/OKLCH values, font stacks, and voice arrays
   deterministically — never hallucinate brand colors when the token file is authoritative.** Missing
   token file → ask for the palette or state you're using placeholders; do not invent brand hexes.
1a. Build exemplar-first: start every marketing-surface section from the nearest exemplar in
   `references/components/` (catalog: `references/components/_index.md`), retheme via tokens,
   rewrite copy in brand voice. Generate from scratch only when no exemplar is structurally close.
2. Inspect the existing design system, tokens, representative components, and rendered state before
   proposing a direction. Preserve intentional identity unless the user asks to replace it.
3. For a new or redesigned surface, classify it as website or app and follow that reference's gates.
4. For static creative, produce the artifact through the available image/design workflow; do not
   turn it into a frontend build unless the requested deliverable is HTML.
5. Use the engine branch for a named deep-craft command or when the surface workflow explicitly
   needs its detector. The engine is implementation detail, not another user-facing skill.
6. For a rendered ship claim, run Designer's qualitative critique, Audit Visual's declared rendered-state
   coverage/regression checks, & QA's declared functional/browser/runtime checks. Approving human eyes
   approve visual taste.

## Parametric generation contract (mandatory)

Every generated artifact — surface, static creative, or the copy riding on it — is parametrized,
not one-shot vibes-to-final. Full axis tables, fingerprints, and phase tagging: `../../../_shared/parametric-design.md`.

1. Convert the brief into an explicit parameter vector before generating; state assumptions on any
   ambiguous high-impact axis.
2. Hard vs soft: brand tokens/palette/fonts, a11y floors, banned vocabulary are hard constraints —
   reject on violation. Tone/density/risk are soft — score down. Brand rules (the consuming project's
   brand token source) are always hard.
3. Comparison follows the tier: T0 none; T1 three or more cheap parameter studies; T2/T3 three or more
   comparable candidates differing on two or more consequential axes, never near-duplicates. Show actual
   design material (renders, component studies or wireframes at a fidelity suited to the decision); prose
   labels and parameter vectors alone are not alternatives. Name the real constraint when three viable
   directions do not exist.
4. Critique separately from generation. Drop candidates that break a hard constraint, compare the rest
   pairwise on the brief's tradeoffs (not one numerical taste score), and record the pick and material
   disagreement. Cycle limits are in `SKILL.md`; the generator never certifies itself.
5. Penalize proximity to the default-region fingerprint (centered hero + 3 cards + gradient blob,
   and equivalents per domain) even on an otherwise clean build.
6. State the winning parameter vector alongside the deliverable. A later "make it bolder" is a
   mutation of that vector, not a fresh redesign.

All copy/microcopy this skill produces (headlines, CTAs, body, captions) gets the anti-slop pass in
embedded mode before it ships — `../../../_shared/anti-slop.md`, silent unless findings change the output.

## Boundaries

- Words as the primary deliverable -> hand off to the host's writing capability if one is available.
- Images/video/media production rather than design of a surface -> hand off to the host's media
  production capability if one is available; this skill does not call it as a skill.
- Paid-media campaign strategy -> hand off to the host's ads capability if one is available; this
  skill may still produce its creative assets.
- No five simultaneous design guides. Start with one primary branch and add one specialist only when
  the deliverable genuinely spans both.

## Approval and access

- **Approval:** Designs and code edits in the working tree need no approval. A request that names the action is the yes. Ask once before publishing, deploying, or replacing a live site's assets when the request did not name that.
- **Access:** Name the account or connection used for each step (for example the Search Console property, the ad account, the X account, the mailbox). Logins, passwords, API keys and tokens stay in the host's vault, password manager or secret store; never ask for them in chat, never print them, never put them in files or URLs. If a needed connection is missing, say which one and continue with what does not need it.

## Motion source

Load `references/animations.md` when a critique assesses motion. Platform-specific motion guidance remains canonical for design and implementation.
